package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	v1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/auth"

	"connectrpc.com/connect/v2"
)

// The view scope (ADR-0036, Proposed) lets a Workspace name one Record Type
// whose Records the Desk switches between. With one of those Records chosen,
// every other Record Type that reaches it through Link fields (or a child's
// parent) within viewScopeMaxHops is limited to the Records that do. It is a
// view filter: it never widens a Grant or a row Scope, it only adds to them.
// The word Scope belongs to Grants, so code says "view scope".

const (
	viewScopeOption   = "view_scope_type"
	viewScopeMaxHops  = 3
	viewScopeMaxPaths = 4

	scopeReachSelf   = "self"
	scopeReachScoped = "scoped"
	scopeReachShared = "shared"
)

// scopeHop is one step toward the scope Record: Column on the current table
// holds the ID of a Record of Target.
type scopeHop struct {
	Column string
	Target string
}

// viewScopePaths returns every route from Record Type from to the scope type
// over Link fields and a child's parent_id, at most maxHops steps long and at
// most viewScopeMaxPaths routes. A route never passes through the scope type
// or visits a type twice. No routes means from is shared.
func viewScopePaths(types map[string]recordTypeDefinition, from, scopeKey string, maxHops int) [][]scopeHop {
	var found [][]scopeHop
	var walk func(current string, path []scopeHop, seen map[string]bool)
	walk = func(current string, path []scopeHop, seen map[string]bool) {
		if len(path) >= maxHops || len(found) >= viewScopeMaxPaths {
			return
		}
		d, ok := types[current]
		if !ok {
			return
		}
		var edges []scopeHop
		for _, field := range d.Fields {
			if field.Type == "Link" && field.TargetRecordType != "" {
				edges = append(edges, scopeHop{Column: field.Name, Target: field.TargetRecordType})
			}
		}
		if d.kind() == kindChild && d.ParentRecordType != "" {
			edges = append(edges, scopeHop{Column: "parent_id", Target: d.ParentRecordType})
		}
		for _, edge := range edges {
			if len(found) >= viewScopeMaxPaths {
				return
			}
			if _, known := types[edge.Target]; !known {
				continue
			}
			next := append(append([]scopeHop(nil), path...), edge)
			if edge.Target == scopeKey {
				found = append(found, next)
				continue
			}
			if seen[edge.Target] {
				continue
			}
			seen[edge.Target] = true
			walk(edge.Target, next, seen)
			delete(seen, edge.Target)
		}
	}
	if from == scopeKey {
		return nil
	}
	walk(from, nil, map[string]bool{from: true})
	return found
}

// viewScope is a resolved scope: the scope type, the chosen Record and every
// Record Type definition, which the path search reads.
type viewScope struct {
	typeKey  string
	recordID string
	types    map[string]recordTypeDefinition
}

// reach reports how a Record Type relates to the scope.
func (v *viewScope) reach(key string) string {
	if v == nil {
		return ""
	}
	if key == v.typeKey {
		return scopeReachSelf
	}
	if len(viewScopePaths(v.types, key, v.typeKey, viewScopeMaxHops)) == 0 {
		return scopeReachShared
	}
	return scopeReachScoped
}

// definition returns the saved definition for key, or a bare one carrying the
// name when the scope has none (a nil scope never filters either way).
func (v *viewScope) definition(key string) recordTypeDefinition {
	if v != nil {
		if d, ok := v.types[key]; ok {
			return d
		}
	}
	return recordTypeDefinition{Name: key}
}

// predicate returns the SQL that keeps the Records of d that reach the scope
// Record. ok is false for the scope type itself and for shared types, which
// stay unfiltered. A nil scope never filters.
func (v *viewScope) predicate(d recordTypeDefinition) (where string, args []any, ok bool) {
	if v == nil {
		return "", nil, false
	}
	paths := viewScopePaths(v.types, d.Name, v.typeKey, viewScopeMaxHops)
	if len(paths) == 0 {
		return "", nil, false
	}
	parts := make([]string, 0, len(paths))
	for _, path := range paths {
		last := path[len(path)-1]
		expr := dialect.QuoteIdent(last.Column) + " = ?"
		args = append(args, v.recordID)
		for i := len(path) - 2; i >= 0; i-- {
			// path[i].Target holds the column that path[i+1] named.
			target := v.types[path[i].Target]
			inner := expr
			if live := liveClause(dialect, target); live != "" {
				inner = live + " AND " + inner
			}
			expr = dialect.QuoteIdent(path[i].Column) + " IN (SELECT " + dialect.QuoteIdent("id") + " FROM " +
				dialect.QuoteIdent(recordTypeTableName(path[i].Target)) + " WHERE " + inner + ")"
		}
		parts = append(parts, expr)
	}
	return "(" + strings.Join(parts, " OR ") + ")", args, true
}

// getViewScopeType reads the Workspace's scope Record Type key; empty means
// the Workspace has none.
func getViewScopeType(ctx context.Context, db querier) (string, error) {
	rows, err := db.QueryContext(ctx, "SELECT value_json FROM athena_workspace_options WHERE name = ?", viewScopeOption)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	if !rows.Next() {
		return "", rows.Err()
	}
	var raw []byte
	if err := rows.Scan(&raw); err != nil {
		return "", err
	}
	var key string
	if err := json.Unmarshal(raw, &key); err != nil {
		return "", err
	}
	return key, nil
}

// setViewScopeType stores the scope type key, or clears it when key is empty.
// The Record Type must exist and must not be a kernel kind.
func setViewScopeType(ctx context.Context, db *sql.DB, key, actor string) error {
	if key == "" {
		_, err := db.ExecContext(ctx, "DELETE FROM athena_workspace_options WHERE name = ?", viewScopeOption)
		return err
	}
	d, err := loadRecordTypeFrom(ctx, db, key)
	if err != nil {
		return err
	}
	if err := refuseKernelKind(d.kind()); err != nil {
		return err
	}
	raw, err := json.Marshal(key)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, dialect.Upsert("athena_workspace_options", []string{"name", "value_json", "updated_by"}, "name", []string{"value_json", "updated_by"}), viewScopeOption, string(raw), actor)
	return err
}

// resolveViewScope builds the scope for one request. An empty recordID, or a
// Workspace with no scope type, gives nil (no filter). A Record that is not
// of the scope type, or no longer exists, is refused so the Desk can reset.
func resolveViewScope(ctx context.Context, db *sql.DB, recordID string) (*viewScope, error) {
	if recordID == "" || db == nil {
		return nil, nil
	}
	key, err := getViewScopeType(ctx, db)
	if err != nil {
		return nil, internalError("read the view scope", err)
	}
	if key == "" {
		return nil, nil
	}
	scopeType, err := loadRecordTypeFrom(ctx, db, key)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return nil, nil
		}
		return nil, err
	}
	query := "SELECT 1 FROM " + dialect.QuoteIdent(recordTypeTableName(key)) + " WHERE `id` = ?"
	if live := liveClause(dialect, scopeType); live != "" {
		query += " AND " + live
	}
	rows, err := db.QueryContext(ctx, query+" LIMIT 1", recordID)
	if err != nil {
		return nil, internalError("check the view scope Record", err)
	}
	found := rows.Next()
	rows.Close()
	if !found {
		return nil, invalid("the view scope Record does not exist")
	}
	types, err := recordTypesByKey(ctx, db)
	if err != nil {
		return nil, err
	}
	return &viewScope{typeKey: key, recordID: recordID, types: types}, nil
}

// recordTypesByKey loads every saved definition by key.
func recordTypesByKey(ctx context.Context, db querier) (map[string]recordTypeDefinition, error) {
	rows, err := db.QueryContext(ctx, "SELECT definition FROM athena_record_types")
	if err != nil {
		return nil, internalError("read Record Types", err)
	}
	defer rows.Close()
	types := map[string]recordTypeDefinition{}
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, internalError("read Record Type", err)
		}
		var d recordTypeDefinition
		if err := json.Unmarshal(payload, &d); err != nil {
			return nil, internalError("decode Record Type", err)
		}
		types[d.Name] = d
	}
	if err := rows.Err(); err != nil {
		return nil, internalError("read Record Types", err)
	}
	return types, nil
}

// scopeReaches sets scope_reach on listed Record Types. With no scope type
// in the Workspace the field stays empty.
func scopeReaches(ctx context.Context, db *sql.DB, items []*v1.RecordType) error {
	key, err := getViewScopeType(ctx, db)
	if err != nil {
		return internalError("read the view scope", err)
	}
	if key == "" {
		return nil
	}
	types, err := recordTypesByKey(ctx, db)
	if err != nil {
		return err
	}
	v := &viewScope{typeKey: key, types: types}
	for _, item := range items {
		item.ScopeReach = v.reach(item.GetKey())
	}
	return nil
}

func (s workspaceService) GetViewScope(ctx context.Context, _ *v1.GetViewScopeRequest) (*v1.GetViewScopeResponse, error) {
	if s.db == nil {
		return nil, connect.NewError(connect.CodeUnavailable, "the database is not configured")
	}
	key, err := getViewScopeType(ctx, s.db)
	if err != nil {
		return nil, internalError("read the view scope", err)
	}
	return &v1.GetViewScopeResponse{RecordTypeKey: key}, nil
}

func (s workspaceService) SetViewScope(ctx context.Context, req *v1.SetViewScopeRequest) (_ *v1.SetViewScopeResponse, err error) {
	ctx, _, end := startKernelSpan(ctx, "set_view_scope", "")
	defer func() { end(err) }()
	if s.db == nil {
		return nil, connect.NewError(connect.CodeUnavailable, "the database is not configured")
	}
	if _, err := requireSystem(ctx, auth.PermissionWorkspace); err != nil {
		return nil, err
	}
	key := strings.TrimSpace(req.GetRecordTypeKey())
	if err := setViewScopeType(ctx, s.db, key, actorName(ctx)); err != nil {
		var ce *connect.Error
		if errors.As(err, &ce) {
			return nil, err
		}
		return nil, internalError("save the view scope", err)
	}
	return &v1.SetViewScopeResponse{RecordTypeKey: key}, nil
}
