// Package sample applies sample workspaces, such as the Circle Space
// event-management test company, to freshly created workspace databases.
// The definitions live in sample/<name>/ and are embedded here; the applier
// saves them only through the kernel's own entry points (the Record Type,
// lifetime and ledger services OpenKernel hands out), never direct SQL.
// Until C3 Pack install lands this package is the sample's only route in;
// converting it to an installable Pack is a recorded follow-up.
package sample

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/server"
	sampledata "athena-erp/sample"

	"google.golang.org/protobuf/encoding/protojson"
)

// EventManagement is the Circle Space event-management sample workspace.
const EventManagement = "event-management"

// Known lists the samples athena new --sample accepts.
func Known() []string { return []string{EventManagement} }

// Pack is a sample's metadata: its key, name and modules. It mirrors what
// C3 Pack install will carry; nothing stores it in the database yet.
type Pack struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Modules     []Module `json:"modules"`
	// ViewScope is the Record Type the Workspace uses as its view scope
	// (ADR-0036); empty leaves it unset.
	ViewScope string `json:"viewScope"`
}

// Module is one functional area of a Pack with its Record Type keys.
type Module struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	RecordTypes []string `json:"recordTypes"`
}

// LifetimeBlock is one Record Type's Z4 retention block as the lifetimes
// manifest carries it. Field names match the stored definition keys.
type LifetimeBlock struct {
	Profile          string   `json:"profile"`
	RetentionTrigger string   `json:"retentionTrigger"`
	RetentionClass   string   `json:"retentionClass"`
	DisposalAction   string   `json:"disposalAction"`
	ArchiveReaders   []string `json:"archiveReaders"`
	Hold             bool     `json:"hold"`
}

// serverLifetime converts the manifest block to the kernel's block.
func (b LifetimeBlock) serverLifetime() server.Lifetime {
	return server.Lifetime{
		Profile:          b.Profile,
		RetentionTrigger: b.RetentionTrigger,
		RetentionClass:   b.RetentionClass,
		DisposalAction:   b.DisposalAction,
		ArchiveReaders:   append([]string{}, b.ArchiveReaders...),
		Hold:             b.Hold,
	}
}

// Sample is one loaded sample: its Pack metadata, Record Types in save
// order, lifetime blocks by type key, and ledger masters.
type Sample struct {
	Name      string
	Pack      Pack
	Types     map[string]*athenav1.RecordType
	Order     []string
	Lifetimes map[string]server.Lifetime
	Masters   Masters
	Rules     RuleSet
	Lists     []ListEntry
	Seed      *Seed
}

// Load reads the named sample from the embedded definitions.
func Load(name string) (*Sample, error) {
	known := false
	for _, k := range Known() {
		if name == k {
			known = true
		}
	}
	if !known {
		return nil, fmt.Errorf("unknown sample %q; known samples: %s", name, strings.Join(Known(), ", "))
	}
	sub, err := sampledata.Sub(name)
	if err != nil {
		return nil, fmt.Errorf("read sample %q: %w", name, err)
	}
	return loadFrom(sub, ".", name)
}

// loadFrom reads the named sample from dir below root. Tests pass a memory
// filesystem rooted above sample/ with dir sample/<name>; production
// passes the embedded sample directory itself with dir ".".
func loadFrom(root fs.FS, dir, name string) (*Sample, error) {
	packBytes, err := fs.ReadFile(root, path.Join(dir, "pack.json"))
	if err != nil {
		return nil, fmt.Errorf("read sample %q: %w", name, err)
	}
	var pack Pack
	if err := json.Unmarshal(packBytes, &pack); err != nil {
		return nil, fmt.Errorf("read sample %q pack: %w", name, err)
	}
	if pack.Key != name {
		return nil, fmt.Errorf("sample %q pack key is %q", name, pack.Key)
	}
	sample := &Sample{Name: name, Pack: pack, Types: map[string]*athenav1.RecordType{}, Lifetimes: map[string]server.Lifetime{}}
	var keys []string
	for _, module := range pack.Modules {
		for _, key := range module.RecordTypes {
			if sample.Types[key] != nil {
				return nil, fmt.Errorf("sample %q lists Record Type %q twice", name, key)
			}
			raw, err := fs.ReadFile(root, path.Join(dir, "record-types", key+".json"))
			if err != nil {
				return nil, fmt.Errorf("read Record Type %q: %w", key, err)
			}
			var recordType athenav1.RecordType
			if err := protojson.Unmarshal(raw, &recordType); err != nil {
				return nil, fmt.Errorf("read Record Type %q: %w", key, err)
			}
			if recordType.GetKey() != key {
				return nil, fmt.Errorf("Record Type file %q holds key %q", key, recordType.GetKey())
			}
			// The server owns the revision; a stale one in the file must not matter.
			recordType.Revision = 0
			sample.Types[key] = &recordType
			keys = append(keys, key)
		}
	}
	if pack.ViewScope != "" && sample.Types[pack.ViewScope] == nil {
		return nil, fmt.Errorf("sample %q view scope %q is not one of its Record Types", name, pack.ViewScope)
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("sample %q lists no Record Types", name)
	}
	lifetimes, err := loadLifetimes(root, dir, name, sample.Types)
	if err != nil {
		return nil, err
	}
	sample.Lifetimes = lifetimes
	masters, err := loadMasters(root, dir, name)
	if err != nil {
		return nil, err
	}
	sample.Masters = masters
	if sample.Rules, err = loadRules(root, dir, name, sample.Types); err != nil {
		return nil, err
	}
	if sample.Lists, err = loadLists(root, dir, name, sample.Types); err != nil {
		return nil, err
	}
	if sample.Seed, err = loadSeed(root, dir); err != nil {
		return nil, fmt.Errorf("sample %q: %w", name, err)
	}
	order, err := saveOrder(keys, func(key string) []string {
		return append(append([]string{}, linkTargets(sample.Types[key])...), parentOf(sample.Types[key])...)
	})
	if err != nil {
		return nil, fmt.Errorf("order Record Types: %w", err)
	}
	// Every dependency must be another sample type: the kernel refuses
	// links and parents it has not saved yet.
	for _, key := range order {
		for _, dep := range linkTargets(sample.Types[key]) {
			if sample.Types[dep] == nil {
				return nil, fmt.Errorf("Record Type %q links to %q, which the sample does not define", key, dep)
			}
		}
		if parent := sample.Types[key].GetParentRecordTypeKey(); parent != "" && sample.Types[parent] == nil {
			return nil, fmt.Errorf("Record Type %q has parent %q, which the sample does not define", key, parent)
		}
	}
	sample.Order = order
	return sample, nil
}

// linkTargets lists the Record Types a type's Link fields point at.
func linkTargets(recordType *athenav1.RecordType) []string {
	var out []string
	for _, field := range recordType.GetFields() {
		if field.GetType() == "Link" && field.GetTargetRecordTypeKey() != "" {
			out = append(out, field.GetTargetRecordTypeKey())
		}
	}
	return out
}

// parentOf names a child type's parent, or nothing for other kinds.
func parentOf(recordType *athenav1.RecordType) []string {
	if parent := recordType.GetParentRecordTypeKey(); parent != "" {
		return []string{parent}
	}
	return nil
}

// loadLifetimes reads the sample's Z4 retention blocks. Every block must
// name a sample Record Type; types without a block save without one.
func loadLifetimes(root fs.FS, dir, name string, types map[string]*athenav1.RecordType) (map[string]server.Lifetime, error) {
	raw, err := fs.ReadFile(root, path.Join(dir, "record-types/lifetimes.json"))
	if err != nil {
		return nil, fmt.Errorf("read sample %q lifetimes: %w", name, err)
	}
	var manifest struct {
		Lifetimes map[string]LifetimeBlock `json:"lifetimes"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("read sample %q lifetimes: %w", name, err)
	}
	out := map[string]server.Lifetime{}
	for key, block := range manifest.Lifetimes {
		if types[key] == nil {
			return nil, fmt.Errorf("sample %q sets a lifetime on %q, which is not a sample Record Type", name, key)
		}
		out[key] = block.serverLifetime()
	}
	return out, nil
}

// saveOrder topologically sorts keys so every dependency saves before its
// user. Ties keep input order, so the Pack's listing order decides among
// independent types and the output is deterministic.
func saveOrder(keys []string, deps func(string) []string) ([]string, error) {
	pending := map[string]int{}
	users := map[string][]string{}
	for _, key := range keys {
		seen := map[string]bool{}
		for _, dep := range deps(key) {
			if dep == key {
				return nil, fmt.Errorf("Record Type %q depends on itself", key)
			}
			if seen[dep] {
				continue
			}
			seen[dep] = true
			pending[key]++
			users[dep] = append(users[dep], key)
		}
	}
	var ready []string
	for _, key := range keys {
		if pending[key] == 0 {
			ready = append(ready, key)
		}
	}
	var order []string
	for len(ready) > 0 {
		key := ready[0]
		ready = ready[1:]
		order = append(order, key)
		next := users[key]
		sort.Strings(next)
		for _, user := range next {
			pending[user]--
			if pending[user] == 0 {
				ready = append(ready, user)
			}
		}
		// Keep ready in input order so ties stay deterministic.
		sort.SliceStable(ready, func(i, j int) bool {
			return indexOf(keys, ready[i]) < indexOf(keys, ready[j])
		})
	}
	if len(order) != len(keys) {
		var stuck []string
		for _, key := range keys {
			if pending[key] > 0 {
				stuck = append(stuck, key)
			}
		}
		return nil, fmt.Errorf("dependency cycle among %s", strings.Join(stuck, ", "))
	}
	return order, nil
}

func indexOf(keys []string, key string) int {
	for i, k := range keys {
		if k == key {
			return i
		}
	}
	return len(keys)
}
