package server

import (
	"context"
	"fmt"
	"strings"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/auth"
	"athena-erp/internal/lifecycle"
	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
)

// RunRecordAction creates the Record an action describes (ADR-0037,
// Proposed). The create and the submit each own a transaction, so a refused
// submit deletes the draft this call made. Both carry operation_id as their
// request ID, which makes a repeat find the first result instead of writing
// a second Record.
func (s recordService) RunRecordAction(ctx context.Context, req *athenav1.RunRecordActionRequest) (res *athenav1.RunRecordActionResponse, err error) {
	if req.GetOperationId() != "" {
		parsed, perr := uuid.Parse(req.GetOperationId())
		if perr != nil {
			return nil, invalid("operation_id must be a UUID")
		}
		_, source := requestFrom(ctx)
		ctx = context.WithValue(ctx, requestKey{}, requestInfo{id: parsed.String(), source: source})
	}
	ctx, requestID, end := startKernelSpan(ctx, "run_record_action", req.GetRecordTypeKey())
	defer func() { end(err) }()
	owner, err := s.recordType(ctx, req.GetRecordTypeKey())
	if err != nil {
		return nil, err
	}
	var action *recordAction
	for i := range owner.Actions {
		if owner.Actions[i].Key == req.GetActionKey() {
			action = &owner.Actions[i]
		}
	}
	if action == nil {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Sprintf("%s has no action %q", owner.Label, req.GetActionKey()))
	}
	created, err := s.recordType(ctx, action.Creates)
	if err != nil {
		return nil, err
	}
	p, err := accessFor(ctx)
	if err != nil {
		return nil, err
	}
	if p != nil {
		if !p.Can(created.Name, auth.ActionCreate) || (action.Submit && !p.Can(created.Name, auth.ActionSubmit)) {
			return nil, connect.NewError(connect.CodePermissionDenied, fmt.Sprintf("you do not have permission to %s", strings.ToLower(action.Label)))
		}
		if err := authorizeRecord(ctx, s.db, p, owner, req.GetId(), auth.ActionRead); err != nil {
			return nil, err
		}
	}
	source, err := s.load(ctx, owner, req.GetId())
	if err != nil {
		return nil, err
	}
	if err := fillLive(ctx, s.db, owner, source); err != nil {
		return nil, err
	}
	environment, err := newExprEnvironment(ctx, s.db, owner, nil)
	if err != nil {
		return nil, err
	}
	compiled, err := compileAction(environment, owner, created, *action)
	if err != nil {
		return nil, err
	}
	plan, err := compilePlan(ctx, s.db, owner, nil)
	if err != nil {
		return nil, err
	}
	args, err := recordArgs(owner, source)
	if err != nil {
		return nil, err
	}
	e, err := newEvaluation(plan, args, systemValues(source, owner), nil)
	if err != nil {
		return nil, err
	}
	if compiled.visible != nil {
		if ok, err := e.runBool(compiled.visible); err != nil || !ok {
			return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Sprintf("%s is not available for this %s", action.Label, strings.ToLower(owner.Label)))
		}
	}
	if compiled.disabled != nil {
		if off, err := e.runBool(compiled.disabled); err != nil || off {
			return nil, connect.NewError(connect.CodeFailedPrecondition, action.DisabledReason)
		}
	}

	if existing, err := s.actionResult(ctx, created, *action, req.GetId(), requestID); err != nil {
		return nil, err
	} else if existing != nil {
		return s.finishAction(ctx, p, created, *action, existing, requestID, true)
	}

	values, err := actionValues(compiled, e, req)
	if err != nil {
		return nil, err
	}
	values[action.LinkField] = &athenav1.FieldValue{Kind: &athenav1.FieldValue_StringValue{StringValue: req.GetId()}}
	made, err := s.CreateRecord(ctx, &athenav1.CreateRecordRequest{RecordTypeKey: created.Name, Values: values})
	if err != nil {
		return nil, err
	}
	return s.finishAction(ctx, p, created, *action, made.GetRecord(), requestID, false)
}

// finishAction submits the created Record when the action says so, and deletes
// the draft again when that submit is refused.
func (s recordService) finishAction(ctx context.Context, p *auth.Principal, created recordTypeDefinition, action recordAction, record *athenav1.Record, requestID string, replayed bool) (*athenav1.RunRecordActionResponse, error) {
	if action.Submit && record.GetDocstate() == int32(lifecycle.Draft) {
		submitted, err := s.transition(ctx, requestID, lifecycle.Submit, created.Name, record.GetId(), record.GetRevision(), "")
		if err != nil {
			if cleanup := s.discardDraft(ctx, created, record); cleanup != nil {
				return nil, connect.NewError(connect.CodeInternal, fmt.Sprintf("%s; the draft %s could not be removed: %s", connectMessage(err), record.GetId(), connectMessage(cleanup)))
			}
			return nil, err
		}
		record = submitted
	} else {
		reread, err := s.load(ctx, created, record.GetId())
		if err != nil {
			return nil, err
		}
		record = reread
	}
	maskRecord(hiddenFields(p, created), record)
	return &athenav1.RunRecordActionResponse{Record: record, Replayed: replayed}, nil
}

// actionResult finds the Record an earlier run of this operation created.
func (s recordService) actionResult(ctx context.Context, created recordTypeDefinition, action recordAction, ownerID, requestID string) (*athenav1.Record, error) {
	query := fmt.Sprintf("SELECT `id` FROM %s WHERE `request_id` = ? AND %s = ? LIMIT 1", dialect.QuoteIdent(recordTypeTableName(created.Name)), dialect.QuoteIdent(action.LinkField))
	rows, err := s.db.QueryContext(ctx, query, requestID, ownerID)
	if err != nil {
		return nil, internalError("find action result", err)
	}
	var id string
	found := rows.Next()
	if found {
		err = rows.Scan(&id)
	}
	rows.Close()
	if err != nil {
		return nil, internalError("find action result", err)
	}
	if !found {
		return nil, nil
	}
	return s.load(ctx, created, id)
}

// discardDraft removes a draft the failed action made, with an Audit Log row.
func (s recordService) discardDraft(ctx context.Context, created recordTypeDefinition, record *athenav1.Record) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	statement := fmt.Sprintf("DELETE FROM %s WHERE `id` = ? AND `docstate` = ?", dialect.QuoteIdent(recordTypeTableName(created.Name)))
	if _, err := tx.ExecContext(ctx, statement, record.GetId(), int32(lifecycle.Draft)); err != nil {
		return err
	}
	if err := writeAudit(ctx, tx, created.Name, record.GetId(), record.GetRevision()+1, "deleted", nil); err != nil {
		return err
	}
	return tx.Commit()
}

// actionValues fills the created Record: the user's value for a field, else
// its default expression. A fixed field always takes its default.
func actionValues(compiled *compiledAction, e *evaluation, req *athenav1.RunRecordActionRequest) (map[string]*athenav1.FieldValue, error) {
	target := fieldsByKey(compiled.created)
	allowed := map[string]recordActionField{}
	for _, f := range compiled.action.Fields {
		allowed[f.Target] = f
	}
	for key := range req.GetValues() {
		if _, ok := allowed[key]; !ok {
			return nil, invalid(fmt.Sprintf("%s does not ask for %q", compiled.action.Label, key))
		}
	}
	values := map[string]*athenav1.FieldValue{}
	for _, f := range compiled.action.Fields {
		field := target[f.Target]
		if given, ok := req.GetValues()[f.Target]; ok && !f.Fixed {
			values[f.Target] = given
			continue
		}
		program := compiled.defaults[f.Target]
		if program == nil {
			continue
		}
		result, err := program.Eval(e.scope)
		if err != nil {
			return nil, invalid(fmt.Sprintf("%s could not be filled in: %s", field.Label, connectMessage(err)))
		}
		arg, err := formulaArg(field, result)
		if err != nil {
			return nil, invalid(fmt.Sprintf("%s could not be filled in: %s", field.Label, err))
		}
		if arg != nil {
			values[f.Target] = fieldValueOf(field, arg)
		}
	}
	return values, nil
}
