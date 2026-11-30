package sample

import (
	"regexp"

	athenav1 "athena-erp/gen/athena/v1"
	"google.golang.org/protobuf/proto"
)

// A rollup reads another Record Type that links back, and an action creates
// one, so a pair like invoice and payment cannot both be saved complete as
// the first of the two. baseDefinition is the type without those parts and
// without every field that reads them; saving it first and the full
// definition second breaks the cycle.

// baseDefinition returns recordType without its rollup fields, its actions
// and the fields whose formulas read a removed field.
func baseDefinition(recordType *athenav1.RecordType) *athenav1.RecordType {
	out := proto.Clone(recordType).(*athenav1.RecordType)
	out.Actions = nil
	removed := map[string]bool{}
	for _, f := range out.GetFields() {
		if f.GetRollup() != nil {
			removed[f.GetKey()] = true
		}
	}
	for grew := true; grew; {
		grew = false
		for _, f := range out.GetFields() {
			if removed[f.GetKey()] || f.GetFormula() == "" {
				continue
			}
			for key := range removed {
				if regexp.MustCompile(`\bdoc\.` + regexp.QuoteMeta(key) + `\b`).MatchString(f.GetFormula()) {
					removed[f.GetKey()], grew = true, true
					break
				}
			}
		}
	}
	kept := out.Fields[:0]
	for _, f := range out.GetFields() {
		if !removed[f.GetKey()] {
			kept = append(kept, f)
		}
	}
	out.Fields = kept
	return out
}

// hasDerived reports whether the full definition differs from its base.
func hasDerived(recordType *athenav1.RecordType) bool {
	return len(recordType.GetActions()) > 0 || len(baseDefinition(recordType).GetFields()) != len(recordType.GetFields())
}
