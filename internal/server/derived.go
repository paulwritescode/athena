package server

import (
	"context"
	"fmt"

	"athena-erp/internal/expr"
)

// validateDerived checks the rollup fields, live fields and actions of d at
// save time (ADR-0037, Proposed). Every refusal names the field or action.
func validateDerived(ctx context.Context, conn sqlConn, d recordTypeDefinition) error {
	own := fieldsByKey(d)
	for _, f := range d.Fields {
		if f.Live {
			switch {
			case f.Formula == "":
				return invalid(fmt.Sprintf("%s: a live field needs a formula", f.Label))
			case f.Required:
				return invalid(fmt.Sprintf("%s: a live field is worked out when read, so it cannot be required", f.Label))
			case f.Rollup != nil:
				return invalid(fmt.Sprintf("%s: a field is either a rollup or live, not both", f.Label))
			case f.Unique || f.Index:
				return invalid(fmt.Sprintf("%s: a live field is never stored, so it cannot be unique or indexed", f.Label))
			}
		}
		if f.Rollup != nil {
			if err := validateRollup(ctx, conn, d, f, own); err != nil {
				return err
			}
		}
	}
	if err := validateRollupSources(ctx, conn, d); err != nil {
		return err
	}
	return validateActions(ctx, conn, d, own)
}

func validateRollup(ctx context.Context, conn sqlConn, d recordTypeDefinition, f recordTypeField, own map[string]recordTypeField) error {
	r := f.Rollup
	switch {
	case f.Formula != "":
		return invalid(fmt.Sprintf("%s: a rollup is kept by the kernel, so it cannot also have a formula", f.Label))
	case f.Required || f.Default != "" || f.Unique || f.SetOnce:
		return invalid(fmt.Sprintf("%s: a rollup is kept by the kernel, so it cannot be required, unique, set once or have a default", f.Label))
	}
	switch f.Type {
	case "Number", "Currency", "Quantity", "Money":
	default:
		return invalid(fmt.Sprintf("%s: a rollup must be a Number, Currency, Quantity or Money field", f.Label))
	}
	if r.Source == d.Name {
		return invalid(fmt.Sprintf("%s: a rollup cannot add up its own Record Type", f.Label))
	}
	source, _, err := loadRecordType(ctx, conn, r.Source)
	if err != nil {
		return internalError("load rollup source", err)
	}
	if source == nil {
		return invalid(fmt.Sprintf("%s: %q is not a saved Record Type", f.Label, r.Source))
	}
	if !source.Submittable {
		return invalid(fmt.Sprintf("%s: %s is not submittable, so it has no submitted Records to add up", f.Label, source.Label))
	}
	fields := fieldsByKey(*source)
	link, ok := fields[r.Link]
	if !ok || link.Type != "Link" || link.TargetRecordType != d.Name {
		return invalid(fmt.Sprintf("%s: %s needs a Link field to %s", f.Label, source.Label, d.Label))
	}
	measure, ok := fields[r.Measure]
	if !ok {
		return invalid(fmt.Sprintf("%s: %s has no field %q to add up", f.Label, source.Label, r.Measure))
	}
	if err := sameAmountType(f, measure); err != nil {
		return invalid(fmt.Sprintf("%s: %s: %s", f.Label, measure.Label, err))
	}
	if link.AllowOnSubmit || measure.AllowOnSubmit || measure.Live {
		return invalid(fmt.Sprintf("%s: %s and %s must not change after a %s is submitted", f.Label, link.Label, measure.Label, source.Label))
	}
	if r.Cap != "" {
		limit, ok := own[r.Cap]
		if !ok || r.Cap == f.Name {
			return invalid(fmt.Sprintf("%s: the cap field %q is not another field of %s", f.Label, r.Cap, d.Label))
		}
		if err := sameAmountType(f, limit); err != nil {
			return invalid(fmt.Sprintf("%s: %s: %s", f.Label, limit.Label, err))
		}
		if limit.Live {
			return invalid(fmt.Sprintf("%s: the cap field cannot be live", f.Label))
		}
	}
	all, err := allRecordTypes(ctx, conn)
	if err != nil {
		return err
	}
	for _, other := range all {
		if other.Name != r.Source {
			continue
		}
		for _, of := range other.Fields {
			if of.Rollup != nil && of.Rollup.Source == d.Name {
				return invalid(fmt.Sprintf("%s: %s already adds up %s, so the two rollups would feed each other", f.Label, source.Label, d.Label))
			}
		}
	}
	return nil
}

// sameAmountType refuses a measure or cap that is not the same kind of
// amount as the rollup, so a total never mixes currencies or units.
func sameAmountType(rollup, other recordTypeField) error {
	if rollup.Type != other.Type {
		return fmt.Errorf("it must be a %s field like the rollup", rollup.Type)
	}
	if rollup.Type == "Money" {
		sameScale := rollup.Scale != nil && other.Scale != nil && *rollup.Scale == *other.Scale
		if rollup.Currency != other.Currency || !sameScale {
			return fmt.Errorf("it must use the same currency and decimals as the rollup")
		}
	}
	if rollup.Type == "Quantity" && rollup.UoM != other.UoM {
		return fmt.Errorf("it must use the same unit as the rollup")
	}
	return nil
}

// validateRollupSources keeps a saved source Record Type usable by the
// rollups that read it.
func validateRollupSources(ctx context.Context, conn sqlConn, d recordTypeDefinition) error {
	targets, err := rollupTargets(ctx, conn, d.Name)
	if err != nil {
		return err
	}
	fields := fieldsByKey(d)
	for _, t := range targets {
		link, okLink := fields[t.field.Rollup.Link]
		measure, okMeasure := fields[t.field.Rollup.Measure]
		if !d.Submittable || !okLink || !okMeasure || link.Type != "Link" || link.TargetRecordType != t.def.Name || link.AllowOnSubmit || measure.AllowOnSubmit || sameAmountType(t.field, measure) != nil {
			return invalid(fmt.Sprintf("this change breaks %s on %s, which adds up submitted %s Records", t.field.Label, t.def.Label, d.Label))
		}
	}
	return nil
}

// compiledAction holds an action's expressions, checked against its owner.
type compiledAction struct {
	action            recordAction
	visible, disabled *expr.Program
	defaults          map[string]*expr.Program // by target field
	created           recordTypeDefinition
}

// compileAction type-checks one action of d. created is the Record Type the
// action creates.
func compileAction(environment *exprEnvironment, d recordTypeDefinition, created recordTypeDefinition, a recordAction) (*compiledAction, error) {
	out := &compiledAction{action: a, created: created, defaults: map[string]*expr.Program{}}
	condition := func(attribute, source string) (*expr.Program, error) {
		if source == "" {
			return nil, nil
		}
		program, err := environment.env.Compile(source)
		if err != nil {
			return nil, invalid(fmt.Sprintf("action %s: %s: %v", a.Label, attribute, err))
		}
		if program.Result != expr.Bool {
			return nil, invalid(fmt.Sprintf("action %s: %s must return true or false, not %s", a.Label, attribute, program.Result))
		}
		return program, nil
	}
	var err error
	if out.visible, err = condition("visible_if", a.VisibleIf); err != nil {
		return nil, err
	}
	if out.disabled, err = condition("disabled_if", a.DisabledIf); err != nil {
		return nil, err
	}
	target := fieldsByKey(created)
	for _, f := range a.Fields {
		field := target[f.Target]
		if f.Default == "" {
			continue
		}
		program, err := environment.env.Compile(f.Default)
		if err != nil {
			return nil, invalid(fmt.Sprintf("action %s: %s: default: %v", a.Label, field.Label, err))
		}
		// A Link takes the ID another field holds, so a text result fits it.
		fits := formulaResultFits(field, program.Result) || (field.Type == "Link" && program.Result == expr.String)
		if !fits {
			return nil, invalid(fmt.Sprintf("action %s: the default of %s returns %s, which a %s field cannot hold", a.Label, field.Label, program.Result, field.Type))
		}
		out.defaults[f.Target] = program
	}
	return out, nil
}

func validateActions(ctx context.Context, conn sqlConn, d recordTypeDefinition, own map[string]recordTypeField) error {
	if len(d.Actions) == 0 {
		return nil
	}
	environment, err := newExprEnvironment(ctx, conn, d, nil)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, a := range d.Actions {
		if !fieldKeyPattern.MatchString(a.Key) || a.Label == "" {
			return invalid("every action needs a label and a key that starts with a letter and uses lowercase letters, digits or underscores")
		}
		if seen[a.Key] {
			return invalid(fmt.Sprintf("action key %q is used twice", a.Key))
		}
		seen[a.Key] = true
		if a.DisabledIf != "" && a.DisabledReason == "" {
			return invalid(fmt.Sprintf("action %s: say why it is disabled", a.Label))
		}
		created, _, err := loadRecordType(ctx, conn, a.Creates)
		if err != nil {
			return internalError("load action target", err)
		}
		if created == nil {
			return invalid(fmt.Sprintf("action %s: %q is not a saved Record Type", a.Label, a.Creates))
		}
		if created.kind() == kindChild || created.kind() == kindSetting {
			return invalid(fmt.Sprintf("action %s: it cannot create a %s Record Type", a.Label, created.kind()))
		}
		if a.Submit && !created.Submittable {
			return invalid(fmt.Sprintf("action %s: %s cannot be submitted", a.Label, created.Label))
		}
		target := fieldsByKey(*created)
		link, ok := target[a.LinkField]
		if !ok || link.Type != "Link" || link.TargetRecordType != d.Name {
			return invalid(fmt.Sprintf("action %s: %s needs a Link field to %s", a.Label, created.Label, d.Label))
		}
		used := map[string]bool{}
		for _, f := range a.Fields {
			field, ok := target[f.Target]
			switch {
			case !ok:
				return invalid(fmt.Sprintf("action %s: %s has no field %q", a.Label, created.Label, f.Target))
			case used[f.Target]:
				return invalid(fmt.Sprintf("action %s: %s appears twice", a.Label, field.Label))
			case f.Target == a.LinkField:
				return invalid(fmt.Sprintf("action %s: the kernel fills %s", a.Label, field.Label))
			case field.Formula != "" || field.Rollup != nil:
				return invalid(fmt.Sprintf("action %s: %s is calculated and cannot be filled", a.Label, field.Label))
			case f.Fixed && f.Default == "":
				return invalid(fmt.Sprintf("action %s: %s is fixed, so it needs a default", a.Label, field.Label))
			}
			used[f.Target] = true
		}
		if _, err := compileAction(environment, d, *created, a); err != nil {
			return err
		}
	}
	return nil
}
