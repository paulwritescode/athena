package server

import (
	"context"

	"athena-erp/internal/auth"
	"athena-erp/internal/ledger"
	"connectrpc.com/connect/v2"
)

// SaveUoMFamily saves a unit-of-measure family through the ledger service,
// the entry point the ledger CLI uses. LedgerService has no UoM procedures
// yet, so the sample applier (its only caller) reaches the master here; the
// procedure set and its policy entries belong to the C4 Desk follow-up. It
// has no RPC surface and needs the ledger write permission like the other
// masters.
func (k *Kernel) SaveUoMFamily(ctx context.Context, family ledger.UoMFamily) error {
	if k.db == nil {
		return connect.NewError(connect.CodeUnavailable, "the database is not configured")
	}
	if _, err := requireSystem(ctx, auth.PermissionLedgerWrite); err != nil {
		return err
	}
	_, err := (&ledger.Service{DB: k.db, Dialect: dialect}).SaveUoMFamily(ctx, family, 0)
	return ledgerError(err)
}
