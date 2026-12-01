package sample

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/server"
	"google.golang.org/protobuf/proto"
)

// UpdateReport says what Update did, or with DryRun what it would do.
type UpdateReport struct {
	DryRun bool
	// Created, Changed and Unchanged are Record Type keys.
	Created, Changed, Unchanged []string
	// Steps are the table changes the saves make, as "type: description".
	Steps []string
	// Rules and Lists are what was (or would be) added.
	Rules, Lists []string
	// ViewScope is the Record Type the update set as the view scope, if any.
	ViewScope string
	// Notes explain what the update left alone and why.
	Notes []string
}

// ErrDataLoss is returned when an update would need confirm_data_loss or a
// backfill. Nothing is written in that case.
var ErrDataLoss = errors.New("the update would delete stored values or needs values for existing records; nothing was changed")

// Update brings an existing Workspace up to the sample's current
// definitions without touching its records: it saves the sample's Record
// Types through the journaled publisher (new fields are optional, fields
// the sample does not know are kept), adds the Rules and lists the
// Workspace lacks and sets the view scope when none is set. It plans every
// save first and refuses the whole update when any step would delete values
// or need a backfill. A new rollup field fills from existing submitted
// Records inside its own save (ADR-0037, Proposed).
func Update(ctx context.Context, k *server.Kernel, s *Sample, dryRun bool) (UpdateReport, error) {
	report := UpdateReport{DryRun: dryRun}
	listed, err := k.RecordTypes.ListRecordTypes(ctx, &athenav1.ListRecordTypesRequest{})
	if err != nil {
		return report, fmt.Errorf("list Record Types: %w", err)
	}
	existing := map[string]*athenav1.RecordType{}
	for _, rt := range listed.GetRecordTypes() {
		existing[rt.GetKey()] = rt
	}
	var missing []string
	for _, key := range s.Order {
		if existing[key] == nil {
			missing = append(missing, key)
		}
	}

	// Plan everything before writing anything.
	var refused []string
	for _, key := range s.Order {
		current := existing[key]
		if current == nil {
			report.Created = append(report.Created, key)
			continue
		}
		desired := mergeType(current, s.Types[key])
		if proto.Equal(desired, forSave(current)) {
			report.Unchanged = append(report.Unchanged, key)
			continue
		}
		report.Changed = append(report.Changed, key)
		plan, err := k.RecordTypes.PlanRecordTypeSave(ctx, &athenav1.PlanRecordTypeSaveRequest{RecordType: desired, ExpectedRevision: current.GetRevision()})
		if err != nil {
			if len(missing) > 0 {
				report.Notes = append(report.Notes, fmt.Sprintf("%s: checked when it is saved, after the new Record Types exist (%s)", key, err))
				continue
			}
			return report, fmt.Errorf("plan %s: %w", key, err)
		}
		for _, step := range plan.GetSteps() {
			report.Steps = append(report.Steps, key+": "+step.GetDescription())
			if step.GetDestructive() || step.GetNeedsBackfill() {
				refused = append(refused, key+": "+step.GetDescription())
			}
		}
	}
	if len(refused) > 0 {
		return report, fmt.Errorf("%w:\n  %s", ErrDataLoss, strings.Join(refused, "\n  "))
	}
	if dryRun {
		return report, planExtras(ctx, k, s, &report)
	}

	// New types first as their base, so the types they point at exist.
	revisions := map[string]int64{}
	for _, key := range report.Created {
		req := &athenav1.SaveRecordTypeRequest{RecordType: baseDefinition(s.Types[key])}
		var res *athenav1.SaveRecordTypeResponse
		var err error
		if block, ok := s.Lifetimes[key]; ok {
			res, err = k.SaveRecordTypeWithLifetime(ctx, req, block)
		} else {
			res, err = k.RecordTypes.SaveRecordType(ctx, req)
		}
		if err != nil {
			return report, fmt.Errorf("save Record Type %q: %w", key, err)
		}
		existing[key] = res.GetRecordType()
		revisions[key] = res.GetRecordType().GetRevision()
	}
	for _, key := range s.Order {
		current := existing[key]
		desired := mergeType(current, s.Types[key])
		if proto.Equal(desired, forSave(current)) {
			continue
		}
		if _, err := k.RecordTypes.SaveRecordType(ctx, &athenav1.SaveRecordTypeRequest{RecordType: desired, ExpectedRevision: current.GetRevision()}); err != nil {
			return report, fmt.Errorf("save Record Type %q: %w", key, err)
		}
	}
	return report, applyExtras(ctx, k, s, &report)
}

// forSave strips what the server fills in, so a listed Record Type compares
// with a definition about to be saved.
func forSave(recordType *athenav1.RecordType) *athenav1.RecordType {
	out := proto.Clone(recordType).(*athenav1.RecordType)
	out.Revision, out.Access, out.RecordCount, out.CountHidden = 0, nil, 0, false
	out.UpdatedAt, out.UpdatedBy, out.PackKey, out.ScopeReach = "", "", "", ""
	return out
}

// mergeType returns current with the sample's fields and actions added or
// replaced. A field the sample does not know stays; a new field is optional
// and an existing field keeps whether it is required, so no backfill is
// needed.
func mergeType(current, sample *athenav1.RecordType) *athenav1.RecordType {
	out := forSave(current)
	at := map[string]int{}
	for i, f := range out.Fields {
		at[f.GetKey()] = i
	}
	for _, f := range sample.GetFields() {
		next := proto.Clone(f).(*athenav1.RecordTypeField)
		if i, ok := at[f.GetKey()]; ok {
			next.Required = out.Fields[i].GetRequired()
			out.Fields[i] = next
			continue
		}
		next.Required = false
		at[f.GetKey()] = len(out.Fields)
		out.Fields = append(out.Fields, next)
	}
	actionAt := map[string]int{}
	for i, a := range out.Actions {
		actionAt[a.GetKey()] = i
	}
	for _, a := range sample.GetActions() {
		if i, ok := actionAt[a.GetKey()]; ok {
			out.Actions[i] = proto.Clone(a).(*athenav1.RecordAction)
			continue
		}
		out.Actions = append(out.Actions, proto.Clone(a).(*athenav1.RecordAction))
	}
	return out
}

// planExtras fills the dry-run report with the Rules, lists and view scope
// an update would add.
func planExtras(ctx context.Context, k *server.Kernel, s *Sample, report *UpdateReport) error {
	have, err := existingRules(ctx, k)
	if err != nil {
		return err
	}
	for _, entry := range s.Rules.Builder {
		if have[entry.Key] == nil {
			report.Rules = append(report.Rules, entry.Key)
		}
	}
	names, err := existingLists(ctx, k)
	if err != nil {
		return err
	}
	for _, entry := range s.Lists {
		if !names[entry.Name] {
			report.Lists = append(report.Lists, entry.Name)
		}
	}
	scope, err := k.Workspace.GetViewScope(ctx, &athenav1.GetViewScopeRequest{})
	if err != nil {
		return err
	}
	if s.Pack.ViewScope != "" && scope.GetRecordTypeKey() == "" {
		report.ViewScope = s.Pack.ViewScope
	}
	for _, entry := range s.Rules.Posting {
		if rule := have[entry.Key]; rule != nil {
			if source, ok := withExistingFixtures(entry.Source, s.Rules.FixtureLinks, rule.GetDefinition().GetSource()); ok && source != rule.GetDefinition().GetSource() {
				report.Notes = append(report.Notes, fmt.Sprintf("posting Rule %s would be saved with the sample's source", entry.Key))
			}
		}
	}
	return nil
}

// applyExtras saves the Rules and lists the Workspace lacks, updates posting
// Rules whose source changed, and sets the view scope.
func applyExtras(ctx context.Context, k *server.Kernel, s *Sample, report *UpdateReport) error {
	have, err := existingRules(ctx, k)
	if err != nil {
		return err
	}
	for _, entry := range s.Rules.Builder {
		if have[entry.Key] != nil {
			continue
		}
		_, err := k.Rules.SaveRule(ctx, &athenav1.SaveRuleRequest{Definition: &athenav1.RuleDefinition{
			Key: entry.Key, Label: entry.Label, RuleType: "validation", RecordTypeKey: entry.RecordType, Event: entry.Event,
			Priority: entry.Priority, Enabled: true, ConditionTree: string(entry.Tree), Message: entry.Message,
		}})
		if err != nil {
			return fmt.Errorf("save Rule %q: %w", entry.Key, err)
		}
		report.Rules = append(report.Rules, entry.Key)
	}
	for _, entry := range s.Rules.Posting {
		rule := have[entry.Key]
		if rule == nil {
			continue
		}
		source, ok := withExistingFixtures(entry.Source, s.Rules.FixtureLinks, rule.GetDefinition().GetSource())
		if !ok {
			report.Notes = append(report.Notes, fmt.Sprintf("posting Rule %s was left alone: its fixtures name records this Workspace does not have", entry.Key))
			continue
		}
		if source == rule.GetDefinition().GetSource() {
			continue
		}
		def := rule.GetDefinition()
		def.Source, def.Enabled = source, true
		if _, err := k.Rules.SaveRule(ctx, &athenav1.SaveRuleRequest{Definition: def}); err != nil {
			report.Notes = append(report.Notes, fmt.Sprintf("posting Rule %s was left alone: %s", entry.Key, err))
			continue
		}
		report.Notes = append(report.Notes, fmt.Sprintf("posting Rule %s was updated", entry.Key))
	}
	names, err := existingLists(ctx, k)
	if err != nil {
		return err
	}
	for _, entry := range s.Lists {
		if names[entry.Name] {
			continue
		}
		if seedRefPattern.Match(entry.Tree) {
			report.Notes = append(report.Notes, fmt.Sprintf("list %q was not added: it names seeded records", entry.Name))
			continue
		}
		if _, err := k.Lists.SaveList(ctx, &athenav1.SaveListRequest{Name: entry.Name, RecordTypeKey: entry.RecordType, ConditionTree: string(entry.Tree), Columns: entry.Columns, ShowOnHome: entry.ShowOnHome}); err != nil {
			return fmt.Errorf("save list %q: %w", entry.Name, err)
		}
		report.Lists = append(report.Lists, entry.Name)
	}
	scope, err := k.Workspace.GetViewScope(ctx, &athenav1.GetViewScopeRequest{})
	if err != nil {
		return err
	}
	if s.Pack.ViewScope != "" && scope.GetRecordTypeKey() == "" {
		if _, err := k.Workspace.SetViewScope(ctx, &athenav1.SetViewScopeRequest{RecordTypeKey: s.Pack.ViewScope}); err != nil {
			return fmt.Errorf("set the view scope: %w", err)
		}
		report.ViewScope = s.Pack.ViewScope
	}
	return nil
}

func existingRules(ctx context.Context, k *server.Kernel) (map[string]*athenav1.Rule, error) {
	res, err := k.Rules.ListRules(ctx, &athenav1.ListRulesRequest{})
	if err != nil {
		return nil, fmt.Errorf("list Rules: %w", err)
	}
	out := map[string]*athenav1.Rule{}
	for _, r := range res.GetRules() {
		out[r.GetDefinition().GetKey()] = r
	}
	return out, nil
}

func existingLists(ctx context.Context, k *server.Kernel) (map[string]bool, error) {
	out := map[string]bool{}
	token := ""
	for {
		res, err := k.Lists.ListLists(ctx, &athenav1.ListListsRequest{PageToken: token, PageSize: 200})
		if err != nil {
			return nil, fmt.Errorf("list saved lists: %w", err)
		}
		for _, l := range res.GetLists() {
			out[l.GetName()] = true
		}
		if token = res.GetNextPageToken(); token == "" {
			return out, nil
		}
	}
}

var recordID = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`

// withExistingFixtures swaps each FIXTURE_ token of the sample's source for
// the record id the Workspace's own copy of the Rule already holds under the
// same key, so the fixtures keep pointing at records that exist. It reports
// false when the Workspace's copy has no id for a token.
func withExistingFixtures(source string, links map[string]string, current string) (string, bool) {
	for token := range links {
		if !strings.Contains(source, token) {
			continue
		}
		for _, match := range regexp.MustCompile(`"(\w+)":\s*"`+regexp.QuoteMeta(token)+`"`).FindAllStringSubmatch(source, -1) {
			found := regexp.MustCompile(`"` + regexp.QuoteMeta(match[1]) + `":\s*"(` + recordID + `)"`).FindStringSubmatch(current)
			if found == nil {
				return "", false
			}
			source = strings.Replace(source, `"`+match[1]+`": "`+token+`"`, `"`+match[1]+`": "`+found[1]+`"`, -1)
		}
	}
	return source, true
}
