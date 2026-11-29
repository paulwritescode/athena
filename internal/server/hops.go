package server

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/expr"
	"athena-erp/internal/rules"

	"connectrpc.com/connect"
)

// Link-hop support for builder conditions (F4 slice 4): link metadata for
// compiling hop paths, hop variable declarations for running them, and the
// linked-record fetch behind Rule evaluation. Missing or dangling links
// map to absent (null at eval); lists refuse hop trees at save because the
// list path has no join.

type hopQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// linkHops loads hop metadata for a record type: each Link field maps to
// its target's variables plus the target's own links (two levels, like the
// compiler bound). A target that no longer exists fails: the type itself
// references it.
func linkHops(ctx context.Context, q hopQuerier, d recordTypeDefinition) (map[string]*expr.Hop, error) {
	out := map[string]*expr.Hop{}
	for _, f := range d.Fields {
		if f.Type != "Link" || f.TargetRecordType == "" {
			continue
		}
		target, err := loadRecordTypeFrom(ctx, q, f.TargetRecordType)
		if err != nil {
			return nil, err
		}
		hop := &expr.Hop{Vars: hopVars(target), Links: map[string]*expr.Hop{}}
		for _, g := range target.Fields {
			if g.Type != "Link" || g.TargetRecordType == "" {
				continue
			}
			nested, err := loadRecordTypeFrom(ctx, q, g.TargetRecordType)
			if err != nil {
				return nil, err
			}
			hop.Links["doc."+g.Name] = &expr.Hop{Vars: hopVars(nested), Links: map[string]*expr.Hop{}}
		}
		out["doc."+f.Name] = hop
	}
	return out, nil
}

func hopVars(d recordTypeDefinition) map[string]expr.Variable {
	vars := make(map[string]expr.Variable, len(d.Fields))
	for _, f := range d.Fields {
		v := expr.Variable{Name: "doc." + f.Name, Kind: exprKind(f)}
		if f.Type == "Money" {
			v.Currency = f.Currency
			if f.Scale != nil {
				v.Scale = *f.Scale
			}
		}
		vars[v.Name] = v
	}
	return vars
}

var hopPathPattern = regexp.MustCompile(`doc\.[A-Za-z0-9_]+(?:\.[A-Za-z0-9_]+)+`)

// hopDecls declares the hop variables a stored builder expression reads, so
// Rules evaluate hop conditions. It runs only when the expression mentions
// a dotted path; over-matching inside string literals is harmless (unused
// declarations never evaluate). A path the links cannot resolve fails: the
// schema drifted since the Rule saved.
func hopDecls(ctx context.Context, q hopQuerier, d recordTypeDefinition, source string) ([]expr.Variable, error) {
	var candidates []string
	seen := map[string]bool{}
	for _, path := range hopPathPattern.FindAllString(source, -1) {
		if len(strings.Split(path, ".")) < 3 || seen[path] {
			continue
		}
		seen[path] = true
		candidates = append(candidates, path)
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	links, err := linkHops(ctx, q, d)
	if err != nil {
		return nil, err
	}
	flat := hopVars(d)
	decls := make([]expr.Variable, 0, len(candidates))
	for _, path := range candidates {
		v, err := resolveHopVar(path, flat, links)
		if err != nil {
			return nil, err
		}
		decls = append(decls, v)
	}
	return decls, nil
}

// resolveHopVar resolves one dotted path against flat variables plus links,
// mirroring the compiler: each intermediate segment must be a link, at most
// two deep, and the leaf must exist.
func resolveHopVar(path string, vars map[string]expr.Variable, links map[string]*expr.Hop) (expr.Variable, error) {
	if v, ok := vars[path]; ok {
		return v, nil
	}
	segs := strings.Split(path, ".")
	if len(segs) < 3 || segs[0] != "doc" {
		return expr.Variable{}, fmt.Errorf("unknown field %q", path)
	}
	if len(segs)-2 > 2 {
		return expr.Variable{}, fmt.Errorf("%q crosses more than two links", path)
	}
	hop, ok := links["doc."+segs[1]]
	if !ok {
		return expr.Variable{}, fmt.Errorf("%q is not a link", "doc."+segs[1])
	}
	for _, seg := range segs[2 : len(segs)-1] {
		next, ok := hop.Links["doc."+seg]
		if !ok {
			return expr.Variable{}, fmt.Errorf("%q is not a link", "doc."+seg)
		}
		hop = next
	}
	v, ok := hop.Vars["doc."+segs[len(segs)-1]]
	if !ok {
		return expr.Variable{}, fmt.Errorf("unknown field %q", path)
	}
	v.Name = path
	return v, nil
}

// hopScopeValues loads the linked records a builder condition reads and
// returns their leaf values by full path, plus the rows read. Each record
// loads once per run no matter how many paths cross it. Missing or dangling
// links map to absent (null at eval); reads past the Starlark row limit
// fail the run like a Starlark over-read.
func hopScopeValues(ctx context.Context, q hopQuerier, d recordTypeDefinition, base map[string]any, deps []string) (map[string]any, int, error) {
	out := map[string]any{}
	loaded := map[string]loadedHopRecord{}
	reads := 0
	for _, path := range deps {
		segs := strings.Split(path, ".")
		if len(segs) < 3 || segs[0] != "doc" {
			continue
		}
		value, ok, err := followHop(ctx, q, d, base, loaded, &reads, segs[1:])
		if err != nil {
			return nil, 0, err
		}
		if ok {
			out[path] = value
		}
	}
	return out, reads, nil
}

type loadedHopRecord struct {
	def    recordTypeDefinition
	values map[string]*athenav1.FieldValue
}

// followHop walks one dotted path from the document's values, loading each
// linked record once. It reports the leaf value, or absent when a link is
// missing or dangling. Conversions mirror the rollup path exactly.
func followHop(ctx context.Context, q hopQuerier, d recordTypeDefinition, base map[string]any, loaded map[string]loadedHopRecord, reads *int, segs []string) (any, bool, error) {
	def := d
	var linked map[string]*athenav1.FieldValue
	for i, seg := range segs[:len(segs)-1] {
		var id string
		if i == 0 {
			raw, present := base[seg]
			if !present || raw == nil {
				return nil, false, nil
			}
			var ok bool
			if id, ok = raw.(string); !ok || id == "" {
				if !ok {
					return nil, false, fmt.Errorf("link %q holds no record id", seg)
				}
				return nil, false, nil
			}
		} else {
			id = linked[seg].GetStringValue()
			if id == "" {
				return nil, false, nil
			}
		}
		field, ok := fieldsByKey(def)[seg]
		if !ok || field.Type != "Link" || field.TargetRecordType == "" {
			return nil, false, fmt.Errorf("link %q is not declared", seg)
		}
		key := field.TargetRecordType + "\x00" + id
		rec, cached := loaded[key]
		if !cached {
			target, err := loadRecordTypeFrom(ctx, q, field.TargetRecordType)
			if err != nil {
				if connect.CodeOf(err) == connect.CodeNotFound {
					return nil, false, nil
				}
				return nil, false, err
			}
			record, err := loadRecord(ctx, q, target, id, "")
			if err != nil {
				if connect.CodeOf(err) == connect.CodeNotFound {
					return nil, false, nil
				}
				return nil, false, err
			}
			*reads++
			if *reads > rules.DefaultLimits.MaxReads {
				return nil, false, &rules.HostError{Code: rules.CodeRowLimit, Err: fmt.Errorf("the Rule read more than %d rows", rules.DefaultLimits.MaxReads)}
			}
			rec = loadedHopRecord{def: target, values: record.GetValues()}
			loaded[key] = rec
		}
		def, linked = rec.def, rec.values
	}
	leaf := segs[len(segs)-1]
	field, ok := fieldsByKey(def)[leaf]
	if !ok {
		return nil, false, fmt.Errorf("unknown field %q", leaf)
	}
	arg, err := storedArg(field, linked[leaf])
	if err != nil {
		return nil, false, err
	}
	value, err := argValue(field, arg)
	if err != nil {
		return nil, false, err
	}
	return value, true, nil
}
