package expr

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func treeVars() map[string]Variable {
	return map[string]Variable{
		"doc.name":     {Name: "doc.name", Kind: String},
		"doc.qty":      {Name: "doc.qty", Kind: Decimal},
		"doc.total":    {Name: "doc.total", Kind: Money, Currency: "USD", Scale: 2},
		"doc.due":      {Name: "doc.due", Kind: Date},
		"doc.paid":     {Name: "doc.paid", Kind: Bool},
		"doc.docstate": {Name: "doc.docstate", Kind: Int},
	}
}

func TestTreeRoundTrip(t *testing.T) {
	cond := func(field string, op Operator, values ...string) Condition {
		return Condition{Field: field, Op: op, Values: values}
	}
	cases := []struct {
		name string
		tree Tree
		want string
	}{
		{"string is", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.name", OpIs, "Acme")}}}, `doc.name == 'Acme'`},
		{"string is not", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.name", OpIsNot, "Acme")}}}, `doc.name != 'Acme'`},
		{"quote escape", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.name", OpIs, `o'clock\side`)}}}, `doc.name == 'o\'clock\\side'`},
		{"contains", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.name", OpContains, "ac.me")}}}, `doc.name.matches('(?s).*ac\\.me.*')`},
		{"not contains", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.name", OpNotContains, "x")}}}, `!(doc.name.matches('(?s).*x.*'))`},
		{"starts with", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.name", OpStartsWith, "Ac")}}}, `doc.name.startsWith('Ac')`},
		{"string empty", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.name", OpIsEmpty)}}}, `doc.name == null`},
		{"string not empty", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.name", OpIsNotEmpty)}}}, `doc.name != null`},
		{"any of", Tree{Root: Group{All: false, Conditions: []Condition{cond("doc.name", OpIsAnyOf, "a", "b")}}}, `(doc.name == 'a' || doc.name == 'b')`},
		{"none of", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.name", OpIsNoneOf, "a", "b")}}}, `(doc.name != 'a' && doc.name != 'b')`},
		{"decimal gt", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.qty", OpGT, "1.50")}}}, `doc.qty > dec('1.50')`},
		{"decimal empty", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.qty", OpIsEmpty)}}}, `doc.qty == null`},
		{"money lte", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.total", OpLTE, "10.50")}}}, `doc.total <= money(dec('10.50'), 'USD', 2)`},
		{"date before", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.due", OpBefore, "2026-12-01")}}}, `doc.due < date('2026-12-01')`},
		{"date before today", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.due", OpBefore, "today")}}}, `doc.due < today()`},
		{"date on or after", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.due", OpOnOrAfter, "2026-01-01")}}}, `doc.due >= date('2026-01-01')`},
		{"last n days", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.due", OpLastNDays, "30")}}}, `(doc.due >= add_days(today(), -30) && doc.due <= today())`},
		{"next n days", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.due", OpNextNDays, "7")}}}, `(doc.due >= today() && doc.due <= add_days(today(), 7))`},
		{"checked", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.paid", OpIsChecked)}}}, `doc.paid == true`},
		{"not checked", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.paid", OpIsNotChecked)}}}, `doc.paid == false`},
		{"docstate is", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.docstate", OpIs, "1")}}}, `doc.docstate == 1`},
		{"int negative", Tree{Root: Group{All: true, Conditions: []Condition{cond("doc.docstate", OpGTE, "-2")}}}, `doc.docstate >= -2`},
		{
			"nested groups",
			Tree{Root: Group{All: true,
				Conditions: []Condition{cond("doc.paid", OpIsChecked)},
				Groups: []Group{{All: false, Conditions: []Condition{
					cond("doc.name", OpIs, "a"),
					cond("doc.qty", OpGT, "2"),
				}}},
			}},
			`(doc.paid == true && (doc.name == 'a' || doc.qty > dec('2')))`,
		},
	}
	vars := treeVars()
	for _, tc := range cases {
		src, err := CompileTree(tc.tree, vars)
		if err != nil {
			t.Fatalf("%s: compile: %v", tc.name, err)
		}
		if src != tc.want {
			t.Fatalf("%s: source = %q, want %q", tc.name, src, tc.want)
		}
		back, err := ParseTree(src, vars)
		if err != nil {
			t.Fatalf("%s: parse back: %v", tc.name, err)
		}
		// Normalize the single-condition root the parser always builds.
		if !reflect.DeepEqual(back, tc.tree) {
			t.Fatalf("%s: round trip:\n%#v\nwant:\n%#v", tc.name, back, tc.tree)
		}
		raw, err := json.Marshal(tc.tree)
		if err != nil {
			t.Fatal(err)
		}
		var stored Tree
		if err := json.Unmarshal(raw, &stored); err != nil {
			t.Fatal(err)
		}
		resrc, err := CompileTree(stored, vars)
		if err != nil || resrc != src {
			t.Fatalf("%s: JSON round trip = %q, %v", tc.name, resrc, err)
		}
	}
}

func TestTreeSingleChoiceNormalizes(t *testing.T) {
	vars := treeVars()
	src, err := CompileTree(Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.name", Op: OpIsAnyOf, Values: []string{"a"}}}}}, vars)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseTree(src, vars)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Root.Conditions) != 1 || back.Root.Conditions[0].Op != OpIs {
		t.Fatalf("single any_of parsed as %#v, want is", back.Root.Conditions)
	}
}

func TestTreeCompileErrors(t *testing.T) {
	vars := treeVars()
	cases := []struct {
		name string
		tree Tree
		want string
	}{
		{"empty root", Tree{}, "at least one condition"},
		{"nested single", Tree{Root: Group{All: true,
			Conditions: []Condition{
				{Field: "doc.name", Op: OpIs, Values: []string{"a"}},
				{Field: "doc.name", Op: OpIsNot, Values: []string{"b"}},
			},
			Groups: []Group{
				{All: true, Conditions: []Condition{
					{Field: "doc.name", Op: OpIs, Values: []string{"c"}},
				}},
			},
		}}, "nested group needs at least two"},
		{"unknown field", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.nope", Op: OpIs, Values: []string{"a"}}}}}, `unknown field "doc.nope"`},
		{"op on kind", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.qty", Op: OpContains, Values: []string{"a"}}}}}, "cannot be used"},
		{"bad decimal", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.qty", Op: OpGT, Values: []string{"abc"}}}}}, "not a number"},
		{"bad date", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.due", Op: OpBefore, Values: []string{"yesterday"}}}}}, "not a YYYY-MM-DD date"},
		{"bad days", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.due", Op: OpLastNDays, Values: []string{"-1"}}}}}, "not a day count"},
		{"bad int", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.docstate", Op: OpIs, Values: []string{"1.5"}}}}}, "not a whole number"},
		{"money fit", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.total", Op: OpIs, Values: []string{"1.234"}}}}}, "does not fit USD"},
		{"value count", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.name", Op: OpIs}}}}, "exactly one value"},
	}
	for _, tc := range cases {
		_, err := CompileTree(tc.tree, vars)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestTreeParseRefusals(t *testing.T) {
	vars := treeVars()
	for _, src := range []string{
		`'Acme' == doc.name`,                        // field on the right
		`lower(doc.name) == 'a'`,                    // non-canonical call
		`doc.qty + dec('1') > dec('2')`,             // arithmetic
		`doc.name == 'a' && lower(doc.name) == 'a'`, // one bad conjunct
		`doc.qty > 1`,                               // bare int on a decimal
		`doc.paid != true`,                          // non-canonical bool form
		`doc.due > add_days(today(), 3)`,            // lone bound, no pair
		`doc.name`,                                  // not boolean
		`doc.nope == 'a'`,                           // unknown field
	} {
		if _, err := ParseTree(src, vars); err == nil || !strings.Contains(err.Error(), "not a builder expression") {
			t.Errorf("%q: err = %v, want not-a-builder refusal", src, err)
		}
	}
}

func compareVars() map[string]Variable {
	vars := treeVars()
	vars["doc.nickname"] = Variable{Name: "doc.nickname", Kind: String}
	vars["doc.min_qty"] = Variable{Name: "doc.min_qty", Kind: Decimal}
	vars["doc.starts_at"] = Variable{Name: "doc.starts_at", Kind: Date}
	vars["doc.ends_at"] = Variable{Name: "doc.ends_at", Kind: Date}
	vars["doc.budget"] = Variable{Name: "doc.budget", Kind: Money, Currency: "USD", Scale: 2}
	vars["doc.euro"] = Variable{Name: "doc.euro", Kind: Money, Currency: "EUR", Scale: 2}
	vars["doc.seq"] = Variable{Name: "doc.seq", Kind: Int}
	return vars
}

func TestTreeFieldCompareRoundTrip(t *testing.T) {
	ref := func(field string, op Operator, ref string) Condition {
		return Condition{Field: field, Op: op, Fields: []string{ref}}
	}
	cases := []struct {
		name string
		tree Tree
		want string
	}{
		{"string is field", Tree{Root: Group{All: true, Conditions: []Condition{ref("doc.name", OpIs, "doc.nickname")}}}, `doc.name == doc.nickname`},
		{"string is not field", Tree{Root: Group{All: true, Conditions: []Condition{ref("doc.name", OpIsNot, "doc.nickname")}}}, `doc.name != doc.nickname`},
		{"decimal gt field", Tree{Root: Group{All: true, Conditions: []Condition{ref("doc.qty", OpGT, "doc.min_qty")}}}, `doc.qty > doc.min_qty`},
		{"money lte field", Tree{Root: Group{All: true, Conditions: []Condition{ref("doc.total", OpLTE, "doc.budget")}}}, `doc.total <= doc.budget`},
		{"date after field", Tree{Root: Group{All: true, Conditions: []Condition{ref("doc.ends_at", OpAfter, "doc.starts_at")}}}, `doc.ends_at > doc.starts_at`},
		{"date on or before field", Tree{Root: Group{All: true, Conditions: []Condition{ref("doc.starts_at", OpOnOrBefore, "doc.ends_at")}}}, `doc.starts_at <= doc.ends_at`},
		{"int gte field", Tree{Root: Group{All: true, Conditions: []Condition{ref("doc.docstate", OpGTE, "doc.seq")}}}, `doc.docstate >= doc.seq`},
		{"mixed literal and ref", Tree{Root: Group{All: true, Conditions: []Condition{
			{Field: "doc.name", Op: OpIs, Values: []string{"Acme"}},
			ref("doc.qty", OpGT, "doc.min_qty"),
		}}}, `(doc.name == 'Acme' && doc.qty > doc.min_qty)`},
	}
	vars := compareVars()
	for _, tc := range cases {
		src, err := CompileTree(tc.tree, vars)
		if err != nil {
			t.Fatalf("%s: compile: %v", tc.name, err)
		}
		if src != tc.want {
			t.Fatalf("%s: source = %q, want %q", tc.name, src, tc.want)
		}
		back, err := ParseTree(src, vars)
		if err != nil {
			t.Fatalf("%s: parse back: %v", tc.name, err)
		}
		if !reflect.DeepEqual(back, tc.tree) {
			t.Fatalf("%s: round trip:\n%#v\nwant:\n%#v", tc.name, back, tc.tree)
		}
		raw, err := json.Marshal(tc.tree)
		if err != nil {
			t.Fatal(err)
		}
		var stored Tree
		if err := json.Unmarshal(raw, &stored); err != nil {
			t.Fatal(err)
		}
		resrc, err := CompileTree(stored, vars)
		if err != nil || resrc != src {
			t.Fatalf("%s: JSON round trip = %q, %v", tc.name, resrc, err)
		}
	}
}

func compareLinks() map[string]*Hop {
	return map[string]*Hop{
		"doc.event": {
			Vars: map[string]Variable{
				"doc.title":     {Name: "doc.title", Kind: String},
				"doc.starts_at": {Name: "doc.starts_at", Kind: Date},
			},
			Links: map[string]*Hop{
				"doc.venue": {
					Vars: map[string]Variable{
						"doc.name":     {Name: "doc.name", Kind: String},
						"doc.capacity": {Name: "doc.capacity", Kind: Int},
					},
				},
			},
		},
	}
}

func TestTreeHopRoundTrip(t *testing.T) {
	vars := compareVars()
	vars["doc.event"] = Variable{Name: "doc.event", Kind: String}
	links := compareLinks()
	cases := []struct {
		name string
		tree Tree
		want string
	}{
		{"one hop literal", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.event.title", Op: OpIs, Values: []string{"Gala"}}}}}, `doc.event.title == 'Gala'`},
		{"two hops literal", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.event.venue.capacity", Op: OpGTE, Values: []string{"100"}}}}}, `doc.event.venue.capacity >= 100`},
		{"hop on the right", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.name", Op: OpIs, Fields: []string{"doc.event.title"}}}}}, `doc.name == doc.event.title`},
		{"hop against hop", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.event.title", Op: OpIsNot, Fields: []string{"doc.event.venue.name"}}}}}, `doc.event.title != doc.event.venue.name`},
		{"hop date compare", Tree{Root: Group{All: true, Conditions: []Condition{{Field: "doc.ends_at", Op: OpAfter, Fields: []string{"doc.event.starts_at"}}}}}, `doc.ends_at > doc.event.starts_at`},
	}
	for _, tc := range cases {
		src, err := CompileTreeLinks(tc.tree, vars, links)
		if err != nil {
			t.Fatalf("%s: compile: %v", tc.name, err)
		}
		if src != tc.want {
			t.Fatalf("%s: source = %q, want %q", tc.name, src, tc.want)
		}
		back, err := ParseTreeLinks(src, vars, links)
		if err != nil {
			t.Fatalf("%s: parse back: %v", tc.name, err)
		}
		if !reflect.DeepEqual(back, tc.tree) {
			t.Fatalf("%s: round trip:\n%#v\nwant:\n%#v", tc.name, back, tc.tree)
		}
		raw, err := json.Marshal(tc.tree)
		if err != nil {
			t.Fatal(err)
		}
		var stored Tree
		if err := json.Unmarshal(raw, &stored); err != nil {
			t.Fatal(err)
		}
		resrc, err := CompileTreeLinks(stored, vars, links)
		if err != nil || resrc != src {
			t.Fatalf("%s: JSON round trip = %q, %v", tc.name, resrc, err)
		}
	}
}

func TestTreeCompareErrors(t *testing.T) {
	vars := compareVars()
	vars["doc.event"] = Variable{Name: "doc.event", Kind: String}
	links := compareLinks()
	one := func(c Condition) Tree { return Tree{Root: Group{All: true, Conditions: []Condition{c}}} }
	cases := []struct {
		name  string
		tree  Tree
		links map[string]*Hop
		want  string
	}{
		{"kind mismatch", one(Condition{Field: "doc.name", Op: OpIs, Fields: []string{"doc.qty"}}), nil, "cannot compare"},
		{"int decimal strict", one(Condition{Field: "doc.docstate", Op: OpGT, Fields: []string{"doc.qty"}}), nil, "cannot compare"},
		{"currency mismatch", one(Condition{Field: "doc.total", Op: OpIs, Fields: []string{"doc.euro"}}), nil, "USD and EUR differ"},
		{"both sides", one(Condition{Field: "doc.name", Op: OpIs, Values: []string{"a"}, Fields: []string{"doc.nickname"}}), nil, "one field or one value, not both"},
		{"two fields", one(Condition{Field: "doc.name", Op: OpIs, Fields: []string{"doc.nickname", "doc.name"}}), nil, "exactly one field"},
		{"contains takes literal", one(Condition{Field: "doc.name", Op: OpContains, Fields: []string{"doc.nickname"}}), nil, "takes literal values"},
		{"any of takes literal", one(Condition{Field: "doc.name", Op: OpIsAnyOf, Fields: []string{"doc.nickname"}}), nil, "takes literal values"},
		{"empty takes none", one(Condition{Field: "doc.name", Op: OpIsEmpty, Fields: []string{"doc.nickname"}}), nil, "takes no value"},
		{"checked takes none", one(Condition{Field: "doc.paid", Op: OpIsChecked, Fields: []string{"doc.nickname"}}), nil, "takes no value"},
		{"day count takes count", one(Condition{Field: "doc.due", Op: OpLastNDays, Fields: []string{"doc.starts_at"}}), nil, "takes a day count"},
		{"compare on bool", one(Condition{Field: "doc.paid", Op: OpIs, Fields: []string{"doc.paid"}}), nil, "cannot be used"},
		{"unknown ref", one(Condition{Field: "doc.name", Op: OpIs, Fields: []string{"doc.nope"}}), nil, `unknown field "doc.nope"`},
		{"hop without links", one(Condition{Field: "doc.event.title", Op: OpIs, Values: []string{"a"}}), nil, `"doc.event" is not a link`},
		{"hop through plain field", one(Condition{Field: "doc.name.first", Op: OpIs, Values: []string{"a"}}), links, `"doc.name" is not a link`},
		{"unknown hop leaf", one(Condition{Field: "doc.event.nope", Op: OpIs, Values: []string{"a"}}), links, `unknown field "doc.event.nope"`},
		{"three hops rejected", one(Condition{Field: "doc.event.venue.name.first", Op: OpIs, Values: []string{"a"}}), links, "more than two links"},
	}
	for _, tc := range cases {
		_, err := CompileTreeLinks(tc.tree, vars, tc.links)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestTreeRefParseRefusals(t *testing.T) {
	vars := compareVars()
	for _, src := range []string{
		`doc.name == doc.qty`,           // kinds differ
		`doc.total == doc.euro`,         // currencies differ
		`doc.name == doc.nope`,          // unknown ref
		`doc.qty.contains(doc.min_qty)`, // contains takes a literal
		`doc.paid == doc.paid`,          // bool has no ref compare
	} {
		if _, err := ParseTree(src, vars); err == nil || !strings.Contains(err.Error(), "not a builder expression") {
			t.Errorf("%q: err = %v, want not-a-builder refusal", src, err)
		}
	}
}

func TestDottedVariableChecksWithoutEngineChange(t *testing.T) {
	env, err := NewEnv(Variable{Name: "doc.event.venue", Kind: String})
	if err != nil {
		t.Fatal(err)
	}
	program, err := env.Compile(`doc.event.venue == 'hall'`)
	if err != nil {
		t.Fatalf("dotted variable refused: %v", err)
	}
	if len(program.Deps) != 1 || program.Deps[0] != "doc.event.venue" {
		t.Fatalf("deps = %v, want the dotted name", program.Deps)
	}
	out, err := program.Eval(Scope{Values: map[string]any{"doc.event.venue": "hall"}})
	if err != nil || out != true {
		t.Fatalf("eval = %v, %v; want true", out, err)
	}
}

func TestMissingLinkCompares(t *testing.T) {
	env, err := NewEnv(
		Variable{Name: "doc.name", Kind: String},
		Variable{Name: "doc.event.venue", Kind: String},
		Variable{Name: "doc.event.capacity", Kind: Int},
	)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		src  string
		want any
	}{
		{`doc.event.venue == 'hall'`, false}, // missing link: equal only to null
		{`doc.event.venue != 'hall'`, true},  // missing link: unequal to a value
		{`doc.event.capacity > 10`, false},   // ordering with null is false
		{`doc.name == doc.event.venue`, false},
	}
	for _, tc := range cases {
		program, err := env.Compile(tc.src)
		if err != nil {
			t.Fatalf("%s: compile: %v", tc.src, err)
		}
		// The scope carries no hop value: the link is missing (or dangling,
		// which the fetch layer also maps to absent).
		out, err := program.Eval(Scope{Values: map[string]any{"doc.name": "hall"}})
		if err != nil || out != tc.want {
			t.Errorf("%s: eval = %v, %v; want %v", tc.src, out, err, tc.want)
		}
	}
	present, err := env.Compile(`doc.event.venue == 'hall'`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := present.Eval(Scope{Values: map[string]any{"doc.event.venue": "hall"}})
	if err != nil || out != true {
		t.Fatalf("present link: eval = %v, %v; want true", out, err)
	}
}
