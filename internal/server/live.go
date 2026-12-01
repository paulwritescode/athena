package server

import (
	"context"
	"fmt"
	"strings"

	athenav1 "athena-erp/gen/athena/v1"
)

// Live fields (ADR-0037, Proposed) are formula fields worked out when Records
// are read, so they may use today(). They keep an empty column: the value is
// never stored, written or filtered on.

// hasLive reports whether d has a live field.
func (d recordTypeDefinition) hasLive() bool {
	for _, f := range d.Fields {
		if f.Live {
			return true
		}
	}
	return false
}

// calculateLive evaluates the live formulas in order over the values already
// in the evaluation. A formula that cannot run leaves its field empty, so a
// read never fails because of one.
func (e *evaluation) calculateLive() map[string]any {
	out := map[string]any{}
	for _, f := range e.plan.live {
		var arg any
		if value, err := f.program.Eval(e.scope); err == nil {
			if arg, err = formulaArg(f.field, value); err != nil {
				arg = nil
			}
		}
		e.values[f.field.Name], out[f.field.Name] = arg, arg
		if err := e.set(f.field); err != nil {
			e.values[f.field.Name], out[f.field.Name] = nil, nil
		}
	}
	return out
}

// fillLive sets the live fields of records to their value for today. Call it
// before masking, because masking removes values the formulas may read.
func fillLive(ctx context.Context, q querier, d recordTypeDefinition, records ...*athenav1.Record) error {
	if !d.hasLive() || len(records) == 0 {
		return nil
	}
	plan, err := compilePlan(ctx, q, d, nil)
	if err != nil {
		return err
	}
	for _, record := range records {
		values, err := recordArgs(d, record)
		if err != nil {
			return err
		}
		e, err := newEvaluation(plan, values, systemValues(record, d), nil)
		if err != nil {
			return err
		}
		for key, arg := range e.calculateLive() {
			if record.Values == nil {
				record.Values = map[string]*athenav1.FieldValue{}
			}
			record.Values[key] = fieldValueOf(fieldsByKey(d)[key], arg)
		}
	}
	return nil
}

// refuseLiveFilter stops a filter that reads a live field: the database holds
// no value for it.
func refuseLiveFilter(d recordTypeDefinition, deps []string) error {
	fields := fieldsByKey(d)
	for _, dep := range deps {
		if f, ok := fields[strings.TrimPrefix(dep, "doc.")]; ok && f.Live {
			return invalid(fmt.Sprintf("filter: %s is worked out when records are read, so it cannot be filtered on; filter on the stored fields it reads", f.Label))
		}
	}
	return nil
}
