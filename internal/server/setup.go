package server

import (
	"context"
	"fmt"

	"athena-erp/internal/auth"
	"athena-erp/internal/store"
	"athena-erp/internal/workspace"
)

// SetupWorkspace prepares a new Workspace database for its first sign-in: it
// applies the system migrations, seeds the system Roles and creates the root
// administrator with adminPassword. athena init and athena new call it before
// the Workspace folder moves into place, so the server's own start-up
// EnsureRoot finds the account and changes nothing. The password must meet
// the password policy; it is hashed and never stored in plain text.
func SetupWorkspace(ctx context.Context, endpoint *workspace.DBEndpoint, svc Workspace, adminPassword string) error {
	if err := auth.CheckPassword(auth.RootUsername, adminPassword); err != nil {
		return fmt.Errorf("administrator password: %w", err)
	}
	db, err := openMigrationDB(ctx, endpoint, &svc)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := store.Up(ctx, db, dialect, SystemMigrations(), store.UpOptions{}); err != nil {
		return fmt.Errorf("apply system migrations: %w", err)
	}
	users := &auth.Service{DB: db}
	if err := users.EnsureSystemRoles(ctx); err != nil {
		return fmt.Errorf("seed system roles: %w", err)
	}
	if _, err := users.EnsureRoot(ctx, adminPassword); err != nil {
		return fmt.Errorf("seed root administrator: %w", err)
	}
	return nil
}
