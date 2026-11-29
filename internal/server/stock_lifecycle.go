package server

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"athena-erp/internal/posting"
	"athena-erp/internal/rules"
	"athena-erp/internal/stock"
	"athena-erp/internal/types"

	"connectrpc.com/connect/v2"
)

// postWithStock posts one voucher plan together with the stock movements its
// Rule declared (batch-2 G11, ADR-0032), all in the submit transaction. Each
// movement is planned first, which locks its bin and refuses negative stock
// for valued items (Z3); the value legs join the Rule's lines and post once
// through the G6 engine; then the stock rows are written under that posting
// group. A refusal anywhere rolls the whole transition back. When every
// movement already has rows for this voucher key the submit is a replay and
// nothing is written again.
func (s recordService) postWithStock(ctx context.Context, tx *sql.Tx, engine *posting.Engine, named *namedPlan, opts posting.PostOptions) error {
	if len(named.stock) == 0 {
		if _, err := engine.PostInTx(ctx, tx, named.plan, opts); err != nil {
			return postingError(named.rule, err)
		}
		return nil
	}
	svc := &stock.Service{DB: s.db, Dialect: dialect}
	planned := make([]stock.PlannedMovement, len(named.stock))
	replayed := 0
	bins := map[string]bool{}
	for i, move := range named.stock {
		key := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s\x00%s", move.Company, move.Owner, move.ItemID, move.Location, move.LotNo, move.SerialNo)
		if bins[key] {
			return connect.NewError(connect.CodeFailedPrecondition, fmt.Sprintf("The Rule %s moves the same item, place and lot twice; merge the moves into one", named.rule))
		}
		bins[key] = true
		movement := stockMovement(named.plan, move, i+1)
		p, err := svc.PlanMovement(ctx, tx, movement)
		if err != nil {
			return stockLifecycleError(named.rule, err)
		}
		planned[i] = p
		if p.Replayed {
			replayed++
			continue
		}
		named.plan.Lines = append(named.plan.Lines, p.Legs...)
	}
	if replayed == len(planned) {
		return nil
	}
	if replayed > 0 {
		return internalError("post voucher", fmt.Errorf("%w: some stock moves of %s are already written", stock.ErrIntegrity, named.plan.VoucherID))
	}
	groupID := ""
	if len(named.plan.Lines) > 0 {
		result, err := engine.PostInTx(ctx, tx, named.plan, opts)
		if err != nil {
			return postingError(named.rule, err)
		}
		groupID = result.PostingGroupID
	}
	for _, p := range planned {
		if _, err := svc.ApplyMovement(ctx, tx, p, groupID); err != nil {
			return stockLifecycleError(named.rule, err)
		}
	}
	return nil
}

// stockMovement turns a Rule's stock move into the stock service's movement
// for one voucher line. The movement date defaults to the posting date.
func stockMovement(plan posting.Plan, move rules.StockMove, line int) stock.Movement {
	movementDate := move.MovementDate
	if movementDate == "" {
		movementDate = plan.PostingDate
	}
	return stock.Movement{
		Company: move.Company, Book: plan.Book, Owner: move.Owner,
		ItemType: move.ItemType, ItemID: move.ItemID,
		ControlAccount: move.ControlAccount, OffsetAccount: move.OffsetAccount,
		Location: move.Location, LotNo: move.LotNo, SerialNo: move.SerialNo,
		Quantity: types.Quantity{Value: move.Quantity, UoM: move.QuantityUOM},
		UnitCost: move.UnitCost, Valued: move.Valued,
		MovementDate: movementDate, PostingDate: plan.PostingDate,
		Dimensions:  move.Dimensions,
		VoucherType: plan.VoucherType, VoucherID: plan.VoucherID, Revision: plan.Revision,
		SourceLineNo: line, ReversesRowID: move.ReversesRow,
	}
}

// reverseWithStock unwinds one posted submit group of a cancelled voucher:
// the general-ledger mirror through the G6 engine and the stock mirrors
// through the stock service, in the cancel transaction. Stock is planned
// first so a cancel that downstream issues block refuses before anything is
// written. Groups with stock rows but no ledger legs (quantity-only moves)
// skip the engine; groups without stock rows reverse as before.
func (s recordService) reverseWithStock(ctx context.Context, tx *sql.Tx, engine *posting.Engine, recordType, id string, group submitGroup, opts posting.ReverseOptions) error {
	var movementDate, postingDate time.Time
	err := tx.QueryRowContext(ctx, `SELECT movement_date, posting_date FROM l_stock WHERE voucher_type = ? AND voucher_id = ? AND voucher_revision = ? AND book = ? AND event = ? ORDER BY id LIMIT 1`,
		recordType, id, group.revision, group.book, posting.EventSubmit).Scan(&movementDate, &postingDate)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return internalError("read stock rows", err)
	}
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := engine.ReverseInTx(ctx, tx, recordType, id, group.revision, group.book, opts); err != nil {
			return postingError("", err)
		}
		return nil
	}
	svc := &stock.Service{DB: s.db, Dialect: dialect}
	planned, err := svc.PlanCancel(ctx, tx, recordType, id, group.revision, group.book,
		movementDate.Format(time.DateOnly), postingDate.Format(time.DateOnly))
	if err != nil {
		return stockLifecycleError("", err)
	}
	var hasLegs bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM l_gl g JOIN athena_posting_groups pg ON pg.id = g.posting_group_id WHERE pg.voucher_type = ? AND pg.voucher_id = ? AND pg.voucher_revision = ? AND pg.event = ? AND pg.book = ?)`,
		recordType, id, group.revision, posting.EventSubmit, group.book).Scan(&hasLegs); err != nil {
		return internalError("read posted vouchers", err)
	}
	groupID := ""
	if hasLegs {
		result, err := engine.ReverseInTx(ctx, tx, recordType, id, group.revision, group.book, opts)
		if err != nil {
			return postingError("", err)
		}
		groupID = result.PostingGroupID
	}
	if _, err := svc.ApplyCancel(ctx, tx, planned, groupID); err != nil {
		return stockLifecycleError("", err)
	}
	return nil
}

// stockLifecycleError maps a stock refusal to the transition error the user
// sees: mechanical problems and refusals (negative stock, a cancel blocked
// by later issues) are failed preconditions that name the Rule; anything
// else stays a generic internal error.
func stockLifecycleError(rule string, err error) error {
	prefix := ""
	if rule != "" {
		prefix = "The Rule " + rule + " cannot move stock: "
	}
	switch {
	case errors.Is(err, stock.ErrInvalid), errors.Is(err, stock.ErrNegativeStock),
		errors.Is(err, stock.ErrOverReturn), errors.Is(err, stock.ErrCancelBlocked),
		errors.Is(err, stock.ErrNoSubmit):
		return connect.NewError(connect.CodeFailedPrecondition, prefix+err.Error())
	case errors.Is(err, posting.ErrInvalid), errors.Is(err, posting.ErrBookPolicyOpen), errors.Is(err, posting.ErrCorrectionWindowOpen):
		return postingError(rule, err)
	}
	return internalError("move stock", err)
}

// hashNamedPlans is the approval hash of a voucher's plans. It covers the
// ledger plans (posting.HashPlans) and every stock move the Rules declared,
// so a change to the movements between preview and submit refuses the
// approval like a change to the legs does. Plans without stock hash exactly
// as before.
func hashNamedPlans(plans []namedPlan) (string, error) {
	bare := make([]posting.Plan, len(plans))
	moves := make([][]canonicalMove, len(plans))
	hasStock := false
	for i, named := range plans {
		bare[i] = named.plan
		for _, m := range named.stock {
			moves[i] = append(moves[i], canonicalizeMove(m))
		}
		hasStock = hasStock || len(named.stock) > 0
	}
	hash, err := posting.HashPlans(bare)
	if err != nil || !hasStock {
		return hash, err
	}
	// Maps marshal with sorted keys, so the bytes are stable.
	raw, err := json.Marshal(moves)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(append([]byte(hash+"\n"), raw...))
	return hex.EncodeToString(sum[:]), nil
}

// canonicalMove is a StockMove with amounts as trimmed decimal text, so 5.0
// and 5 hash alike.
type canonicalMove struct {
	Company, Owner, ItemType, ItemID, ControlAccount, OffsetAccount string
	Location, LotNo, SerialNo, Quantity, QuantityUOM, UnitCost      string
	Valued                                                          bool
	MovementDate, ReversesRow                                       string
	Dimensions                                                      map[string]string
}

func canonicalizeMove(m rules.StockMove) canonicalMove {
	return canonicalMove{
		Company: m.Company, Owner: m.Owner, ItemType: m.ItemType, ItemID: m.ItemID,
		ControlAccount: m.ControlAccount, OffsetAccount: m.OffsetAccount,
		Location: m.Location, LotNo: m.LotNo, SerialNo: m.SerialNo,
		Quantity: trimDecimal(m.Quantity.String()), QuantityUOM: m.QuantityUOM,
		UnitCost: trimDecimal(m.UnitCost.String()), Valued: m.Valued,
		MovementDate: m.MovementDate, ReversesRow: m.ReversesRow, Dimensions: m.Dimensions,
	}
}
