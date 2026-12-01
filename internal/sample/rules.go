package sample

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"

	athenav1 "athena-erp/gen/athena/v1"
)

// RuleEntry is one Rule the sample ships. Posting Rules carry a Starlark
// file; builder Rules carry a condition tree and a message.
type RuleEntry struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	RecordType string `json:"recordType"`
	File       string `json:"file"`
	Source     string `json:"-"`
}

// RuleSet is rules/rules.json.
type RuleSet struct {
	FixtureLinks map[string]string `json:"fixtureLinks"`
	Posting      []RuleEntry       `json:"posting"`
	Builder      []BuilderRule     `json:"builder"`
}

// BuilderRule is a Rule authored in the condition builder (ADR-0034): a
// condition tree and the message a failed validation shows. The tree is
// stored as JSON text exactly as the Desk builder would save it. A
// validation passes when its condition holds.
type BuilderRule struct {
	Key        string          `json:"key"`
	Label      string          `json:"label"`
	RecordType string          `json:"recordType"`
	Event      string          `json:"event"`
	Priority   int32           `json:"priority"`
	Message    string          `json:"message"`
	Tree       json.RawMessage `json:"tree"`
}

func loadRules(root fs.FS, dir, name string, types map[string]*athenav1.RecordType) (RuleSet, error) {
	raw, err := fs.ReadFile(root, path.Join(dir, "rules", "rules.json"))
	if err != nil {
		return RuleSet{}, fmt.Errorf("read sample %q rules: %w", name, err)
	}
	var set RuleSet
	if err := json.Unmarshal(raw, &set); err != nil {
		return RuleSet{}, fmt.Errorf("read sample %q rules: %w", name, err)
	}
	for _, entry := range set.Builder {
		if types[entry.RecordType] == nil {
			return RuleSet{}, fmt.Errorf("sample %q Rule %q names Record Type %q, which the sample does not define", name, entry.Key, entry.RecordType)
		}
		if len(entry.Tree) == 0 || entry.Message == "" {
			return RuleSet{}, fmt.Errorf("sample %q builder Rule %q needs a tree and a message", name, entry.Key)
		}
	}
	for i, entry := range set.Posting {
		if types[entry.RecordType] == nil {
			return RuleSet{}, fmt.Errorf("sample %q Rule %q names Record Type %q, which the sample does not define", name, entry.Key, entry.RecordType)
		}
		source, err := fs.ReadFile(root, path.Join(dir, "rules", entry.File))
		if err != nil {
			return RuleSet{}, fmt.Errorf("read sample %q Rule %q: %w", name, entry.Key, err)
		}
		set.Posting[i].Source = string(source)
	}
	return set, nil
}

// saveRules saves and enables the sample's posting Rules. A Rule's fixtures
// link to real records, so each FIXTURE_ token in its source becomes the id
// of the seeded record fixtureLinks names. Saving replays the fixtures
// against the masters, so a Rule the masters cannot satisfy fails here,
// before any voucher depends on it.
func (s *seeder) saveRules(set RuleSet) error {
	for _, entry := range set.Posting {
		source := entry.Source
		for token, ref := range set.FixtureLinks {
			id, ok := s.ids[ref]
			if !ok {
				return fmt.Errorf("Rule fixture link %s names %s, which the seed has not created yet", token, ref)
			}
			source = strings.ReplaceAll(source, token, id)
		}
		_, err := s.k.Rules.SaveRule(s.ctx, &athenav1.SaveRuleRequest{Definition: &athenav1.RuleDefinition{
			Key: entry.Key, Label: entry.Label, RuleType: "posting", RecordTypeKey: entry.RecordType, Event: "on_submit", Enabled: true, Source: source,
		}})
		if err != nil {
			return fmt.Errorf("save posting Rule %q: %w", entry.Key, err)
		}
		s.rules++
	}
	return nil
}

// saveBuilderRules saves the builder Rules enabled. They run after the seed
// so the seed's own records are not held to them: the guests who answered
// yes without a dietary answer exist precisely so the "details missing"
// list has something to show.
func (s *seeder) saveBuilderRules(set RuleSet) error {
	for _, entry := range set.Builder {
		_, err := s.k.Rules.SaveRule(s.ctx, &athenav1.SaveRuleRequest{Definition: &athenav1.RuleDefinition{
			Key: entry.Key, Label: entry.Label, RuleType: "validation", RecordTypeKey: entry.RecordType, Event: entry.Event,
			Priority: entry.Priority, Enabled: true, ConditionTree: string(entry.Tree), Message: entry.Message,
		}})
		if err != nil {
			return fmt.Errorf("save Rule %q: %w", entry.Key, err)
		}
		s.rules++
	}
	return nil
}
