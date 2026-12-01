package server

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/lifecycle"
	"athena-erp/internal/types"
	"connectrpc.com/connect/v2"
)

// Rollup fields (ADR-0037, Proposed). A rollup is a stored total the kernel
// keeps: the sum of one measure over the submitted Records of another Record
// Type that link to this Record. The kernel moves it inside the transaction of
// the submit or cancel that changes it, under a row lock on the target, so two
// writers cannot lose an update and a cap cannot be passed by a race.

// rollupZero is the value a new Record holds in a rollup field.
func rollupZero(field recordTypeField) any {
	if field.Type == "Money" {
		return int64(0)
	}
	return "0"
}

// rollupTarget is one rollup field that reads a given source Record Type.
type rollupTarget struct {
	def   recordTypeDefinition
	field recordTypeField
}

// rollupTargets lists the rollup fields, over all Record Types, that add up
// the submitted Records of source.
func rollupTargets(ctx context.Context, q querier, source string) ([]rollupTarget, error) {
	all, err := allRecordTypes(ctx, q)
	if err != nil {
		return nil, err
	}
	var out []rollupTarget
	for _, d := range all {
		for _, f := range d.Fields {
			if f.Rollup != nil && f.Rollup.Source == source {
				out = append(out, rollupTarget{def: d, field: f})
			}
		}
	}
	return out, nil
}

// decimalText reads a stored value as an exact decimal; empty is zero.
func decimalText(value *athenav1.FieldValue) (types.Decimal, error) {
	text := value.GetStringValue()
	if text == "" {
		return types.MustDecimal("0"), nil
	}
	return types.ParseDecimal(text)
}

// maintainRollups moves every rollup that reads the transitioning Record. It
// runs in the transition's transaction after the state changed, and a refusal
// (the cap) rolls the whole transition back.
func (s recordService) maintainRollups(ctx context.Context, tx *sql.Tx, source recordTypeDefinition, id string, action lifecycle.Action, requestID string) error {
	targets, err := rollupTargets(ctx, tx, source.Name)
	if err != nil || len(targets) == 0 {
		return err
	}
	record, err := loadRecord(ctx, tx, source, id, "")
	if err != nil {
		return err
	}
	for _, t := range targets {
		targetID := record.GetValues()[t.field.Rollup.Link].GetStringValue()
		if targetID == "" {
			continue
		}
		delta, err := decimalText(record.GetValues()[t.field.Rollup.Measure])
		if err != nil {
			return internalError("read "+t.field.Label, err)
		}
		if action == lifecycle.Cancel {
			delta = delta.Neg()
		}
		if err := s.moveRollup(ctx, tx, source, record, t, targetID, delta, action, requestID); err != nil {
			return err
		}
	}
	return nil
}

// moveRollup adds delta to one target's rollup under a row lock.
func (s recordService) moveRollup(ctx context.Context, tx *sql.Tx, source recordTypeDefinition, from *athenav1.Record, t rollupTarget, targetID string, delta types.Decimal, action lifecycle.Action, requestID string) error {
	current, err := loadRecord(ctx, tx, t.def, targetID, dialect.ForUpdate())
	if err != nil {
		return err
	}
	before, err := decimalText(current.GetValues()[t.field.Name])
	if err != nil {
		return internalError("read "+t.field.Label, err)
	}
	total := before.Add(delta)
	if action == lifecycle.Submit && t.field.Rollup.Cap != "" {
		limit, err := decimalText(current.GetValues()[t.field.Rollup.Cap])
		if err != nil {
			return internalError("read "+t.field.Rollup.Cap, err)
		}
		if total.Cmp(limit) > 0 {
			room := limit.Sub(before)
			if room.Sign() < 0 {
				room = types.MustDecimal("0")
			}
			capLabel := t.field.Rollup.Cap
			if f, ok := fieldsByKey(t.def)[t.field.Rollup.Cap]; ok {
				capLabel = f.Label
			}
			return connect.NewError(connect.CodeFailedPrecondition, fmt.Sprintf("cannot submit: this %s is %s, but only %s is left of the %s on the %s", strings.ToLower(source.Label), trimDecimal(delta.String()), trimDecimal(room.String()), strings.ToLower(capLabel), strings.ToLower(t.def.Label)))
		}
	}
	arg, err := formulaArg(t.field, total)
	if err != nil {
		return invalid(fmt.Sprintf("%s cannot hold %s: %s", t.field.Label, trimDecimal(total.String()), err))
	}
	statement := fmt.Sprintf("UPDATE %s SET %s = ?, `revision` = `revision` + 1, `modified_by` = ?, `request_id` = ? WHERE `id` = ?", dialect.QuoteIdent(recordTypeTableName(t.def.Name)), dialect.QuoteIdent(t.field.Name))
	if _, err := tx.ExecContext(ctx, statement, arg, actorName(ctx), requestID, targetID); err != nil {
		return writeError("update "+t.field.Label, err)
	}
	updated, err := loadRecord(ctx, tx, t.def, targetID, "")
	if err != nil {
		return err
	}
	if err := writeAudit(ctx, tx, t.def.Name, targetID, updated.GetRevision(), "recalculated", fieldChanges([]string{t.field.Name}, current, updated)); err != nil {
		return err
	}
	event := map[lifecycle.Action]string{lifecycle.Submit: "total_added", lifecycle.Cancel: "total_removed"}[action]
	if err := writeActivity(ctx, tx, activityRow{recordType: t.def.Name, recordID: targetID, event: event, requestID: requestID, related: from.GetId(), changed: []string{t.field.Name}}); err != nil {
		return err
	}
	if !t.def.hasExpressions() {
		return nil
	}
	plan, err := compilePlan(ctx, tx, t.def, nil)
	if err != nil {
		return err
	}
	_, err = recalculate(ctx, tx, plan, targetID)
	return err
}

// rollupsChanged reports whether saving d adds or edits a rollup field.
func rollupsChanged(d recordTypeDefinition, previous *recordTypeDefinition) bool {
	if previous == nil {
		return false
	}
	old := fieldsByKey(*previous)
	for _, field := range d.Fields {
		if field.Rollup == nil {
			continue
		}
		before, existed := old[field.Name]
		if !existed || before.Rollup == nil || *before.Rollup != *field.Rollup || before.Type != field.Type || before.Currency != field.Currency {
			return true
		}
	}
	return false
}

// backfillRollups fills every rollup field of d that a save added or changed
// with the total of the submitted Records that exist now. Each target Record
// is its own transaction, so an interrupted save resumes safely: the total is
// recomputed from the source rows, not added to.
func backfillRollups(ctx context.Context, conn sqlConn, d recordTypeDefinition, previous *recordTypeDefinition) error {
	if !rollupsChanged(d, previous) {
		return nil
	}
	old := fieldsByKey(*previous)
	var fields []recordTypeField
	for _, f := range d.Fields {
		if f.Rollup == nil {
			continue
		}
		if before, existed := old[f.Name]; existed && before.Rollup != nil && *before.Rollup == *f.Rollup && before.Type == f.Type && before.Currency == f.Currency {
			continue
		}
		fields = append(fields, f)
	}
	table := dialect.QuoteIdent(recordTypeTableName(d.Name))
	after := ""
	for {
		rows, err := conn.QueryContext(ctx, "SELECT `id` FROM "+table+" WHERE `id` > ? ORDER BY `id` LIMIT 200", after)
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if len(ids) == 0 {
			return nil
		}
		for _, id := range ids {
			if err := backfillRollupRow(ctx, conn, d, fields, id); err != nil {
				return fmt.Errorf("fill %s %s: %s", d.Name, id, connectMessage(err))
			}
		}
		after = ids[len(ids)-1]
	}
}

func backfillRollupRow(ctx context.Context, conn sqlConn, d recordTypeDefinition, fields []recordTypeField, id string) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := loadRecord(ctx, tx, d, id, dialect.ForUpdate()); err != nil {
		return err
	}
	var assignments []string
	var params []any
	for _, f := range fields {
		total, err := submittedTotal(ctx, tx, f, id)
		if err != nil {
			return err
		}
		arg, err := formulaArg(f, total)
		if err != nil {
			return invalid(fmt.Sprintf("%s cannot hold %s: %s", f.Label, trimDecimal(total.String()), err))
		}
		assignments = append(assignments, dialect.QuoteIdent(f.Name)+" = ?")
		params = append(params, arg)
	}
	if len(assignments) > 0 {
		statement := fmt.Sprintf("UPDATE %s SET %s WHERE `id` = ?", dialect.QuoteIdent(recordTypeTableName(d.Name)), strings.Join(assignments, ", "))
		if _, err := tx.ExecContext(ctx, statement, append(params, id)...); err != nil {
			return writeError("fill rollup", err)
		}
	}
	if d.hasExpressions() {
		plan, err := compilePlan(ctx, tx, d, nil)
		if err != nil {
			return err
		}
		if _, err := recalculate(ctx, tx, plan, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// submittedTotal adds the measure of the submitted source Records that link
// to id.
func submittedTotal(ctx context.Context, q *sql.Tx, f recordTypeField, id string) (types.Decimal, error) {
	total := types.MustDecimal("0")
	source, _, err := loadRecordType(ctx, q, f.Rollup.Source)
	if err != nil || source == nil {
		return total, internalError("load rollup source", fmt.Errorf("%q: %v", f.Rollup.Source, err))
	}
	query := fmt.Sprintf("SELECT %s FROM %s WHERE %s = ? AND `docstate` = ?", dialect.QuoteIdent(f.Rollup.Measure), dialect.QuoteIdent(recordTypeTableName(source.Name)), dialect.QuoteIdent(f.Rollup.Link))
	rows, err := q.QueryContext(ctx, query, id, int32(lifecycle.Submitted))
	if err != nil {
		return total, internalError("add up "+f.Label, err)
	}
	defer rows.Close()
	measure := fieldsByKey(*source)[f.Rollup.Measure]
	for rows.Next() {
		var raw any
		if err := rows.Scan(&raw); err != nil {
			return total, internalError("add up "+f.Label, err)
		}
		if raw == nil {
			continue
		}
		var text string
		switch v := raw.(type) {
		case int64:
			text = moneyText(measure, v)
		case []byte:
			text = string(v)
		case string:
			text = v
		default:
			text = fmt.Sprint(v)
		}
		d, err := types.ParseDecimal(text)
		if err != nil {
			return total, internalError("add up "+f.Label, err)
		}
		total = total.Add(d)
	}
	return total, rows.Err()
}
