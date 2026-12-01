package server

import (
	"context"
	"database/sql"
	"errors"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/auth"
	"athena-erp/internal/stock"
	"athena-erp/internal/types"

	"connectrpc.com/connect/v2"
)

// stockService implements athena.v1.StockService over internal/stock. The
// gate checks stock:read or stock:write; the handlers check again so a call
// that bypasses the gate is still refused.
type stockService struct {
	db *sql.DB
}

func newStockService(db *sql.DB) stockService { return stockService{db: db} }

func (s stockService) ready() error {
	if s.db == nil {
		return connect.NewError(connect.CodeUnavailable, "the database is not configured")
	}
	return nil
}

func (s stockService) svc() *stock.Service {
	return &stock.Service{DB: s.db, Dialect: dialect}
}

func stockError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, stock.ErrInvalid):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, stock.ErrDuplicateHold), errors.Is(err, stock.ErrDuplicateSerial):
		return connect.NewError(connect.CodeAlreadyExists, err.Error())
	case errors.Is(err, stock.ErrNegativeStock), errors.Is(err, stock.ErrOverReturn),
		errors.Is(err, stock.ErrCancelBlocked), errors.Is(err, stock.ErrReservationState),
		errors.Is(err, stock.ErrSerialState), errors.Is(err, stock.ErrInsufficientAvailable):
		return connect.NewError(connect.CodeFailedPrecondition, err.Error())
	case errors.Is(err, stock.ErrNoSubmit):
		return connect.NewError(connect.CodeNotFound, err.Error())
	default:
		return internalError("stock", err)
	}
}

func (s stockService) withTx(ctx context.Context, write func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return internalError("stock", err)
	}
	defer tx.Rollback()
	if err := write(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return internalError("stock", err)
	}
	return nil
}

const (
	defaultStockPage = 50
	maxStockPage     = 200
)

func stockPageSize(want int32) int {
	size := int(want)
	if size <= 0 {
		size = defaultStockPage
	}
	return min(size, maxStockPage)
}

func (s stockService) ListBins(ctx context.Context, req *athenav1.ListBinsRequest) (*athenav1.ListBinsResponse, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if _, err := requireSystem(ctx, auth.PermissionStockRead); err != nil {
		return nil, err
	}
	if len(req.GetItemIds()) > 500 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "item_ids holds at most 500 items")
	}
	after := ""
	if req.GetPageToken() != "" {
		decoded, err := decodeCursor(req.GetPageToken(), "stock_bins")
		if err != nil {
			return nil, err
		}
		after = decoded
	}
	bins, next, err := s.svc().ListBins(ctx, s.db, stock.BinFilter{
		Company: req.GetCompany(), Book: req.GetBook(), Owner: req.GetOwner(), ItemID: req.GetItemId(), ItemIDs: req.GetItemIds(),
		Location: req.GetLocation(), LotNo: req.GetLotNo(), SerialNo: req.GetSerialNo(),
	}, stockPageSize(req.GetPageSize()), after)
	if err != nil {
		if errors.Is(err, stock.ErrBadCursor) {
			return nil, connect.NewError(connect.CodeInvalidArgument, "bad page token")
		}
		return nil, internalError("read bins", err)
	}
	res := &athenav1.ListBinsResponse{}
	for _, bin := range bins {
		res.Bins = append(res.Bins, &athenav1.StockBin{
			Company: bin.Key.Company, Book: bin.Key.Book, Owner: bin.Key.Owner,
			ItemType: bin.ItemType, ItemId: bin.Key.ItemID,
			Location: bin.Key.Location, LotNo: bin.Key.LotNo, SerialNo: bin.Key.SerialNo,
			BaseUom: bin.State.UoM, OnHand: bin.State.Qty.String(), Reserved: bin.State.Reserved.String(),
			Available:   bin.State.Qty.Sub(bin.State.Reserved).String(),
			ValueOnHand: bin.State.Value.String(), BaseCurrency: bin.State.Currency,
		})
	}
	if next != "" {
		res.NextPageToken = encodeCursor("stock_bins", next)
	}
	return res, nil
}

func (s stockService) ListStockRows(ctx context.Context, req *athenav1.ListStockRowsRequest) (*athenav1.ListStockRowsResponse, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if _, err := requireSystem(ctx, auth.PermissionStockRead); err != nil {
		return nil, err
	}
	after := ""
	if req.GetPageToken() != "" {
		decoded, err := decodeCursor(req.GetPageToken(), "stock_rows")
		if err != nil {
			return nil, err
		}
		after = decoded
	}
	rows, next, err := s.svc().ListStockRows(ctx, s.db, stock.RowFilter{
		Company: req.GetCompany(), Book: req.GetBook(), ItemID: req.GetItemId(),
		Location: req.GetLocation(), FromDate: req.GetFromDate(), ToDate: req.GetToDate(),
	}, stockPageSize(req.GetPageSize()), after)
	if err != nil {
		return nil, internalError("read stock rows", err)
	}
	res := &athenav1.ListStockRowsResponse{}
	for _, row := range rows {
		dimensions, err := stock.DimensionsJSON(row.Dimensions)
		if err != nil {
			return nil, internalError("read stock rows", err)
		}
		res.Rows = append(res.Rows, &athenav1.StockRow{
			Id: row.ID, Company: row.Bin.Company, Book: row.Bin.Book, Owner: row.Bin.Owner,
			ItemType: row.ItemType, ItemId: row.Bin.ItemID, ControlAccount: row.Control,
			Location: row.Bin.Location, LotNo: row.Bin.LotNo, SerialNo: row.Bin.SerialNo,
			BaseUom: row.UoM, QtyBase: row.Qty.String(), ValueBase: row.Value.String(),
			BaseCurrency: row.Currency, MovementDate: row.MovementDate,
			PostingDate: row.PostingDate, Dimensions: dimensions,
			VoucherType: row.VoucherType, VoucherId: row.VoucherID, VoucherRevision: row.VoucherRevision,
			SourceLineNo: int32(row.SourceLine), Event: row.Event, PostingGroupId: row.GroupID,
			IsReversal: row.Reversal, ReversedRowId: row.Reversed,
		})
	}
	if next != "" {
		res.NextPageToken = encodeCursor("stock_rows", next)
	}
	return res, nil
}

func (s stockService) Reserve(ctx context.Context, req *athenav1.ReserveRequest) (*athenav1.ReserveResponse, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if _, err := requireSystem(ctx, auth.PermissionStockWrite); err != nil {
		return nil, err
	}
	quantity, err := types.ParseDecimal(req.GetQuantity())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "quantity is not a decimal")
	}
	r := stock.Reservation{
		Company: req.GetCompany(), Book: req.GetBook(), Owner: req.GetOwner(),
		ItemType: req.GetItemType(), ItemID: req.GetItemId(), Location: req.GetLocation(),
		LotNo: req.GetLotNo(), SerialNo: req.GetSerialNo(),
		Quantity:   types.Quantity{Value: quantity, UoM: req.GetUom()},
		HolderType: req.GetHolderType(), HolderID: req.GetHolderId(), ExpiresAt: req.GetExpiresAt(),
	}
	var held stock.HeldReservation
	if err := s.withTx(ctx, func(tx *sql.Tx) error {
		var err error
		held, err = s.svc().Reserve(ctx, tx, r)
		return stockError(err)
	}); err != nil {
		return nil, err
	}
	avail, err := s.svc().Available(ctx, s.db, stock.BinKey{
		Company: r.Company, Book: r.Book, Owner: r.Owner, ItemID: r.ItemID,
		Location: r.Location, LotNo: r.LotNo, SerialNo: r.SerialNo,
	})
	if err != nil {
		return nil, stockError(err)
	}
	return &athenav1.ReserveResponse{ReservationId: held.ID, Available: avail.Available.String()}, nil
}

func (s stockService) ReleaseReservation(ctx context.Context, req *athenav1.ReleaseReservationRequest) (*athenav1.ReleaseReservationResponse, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if _, err := requireSystem(ctx, auth.PermissionStockWrite); err != nil {
		return nil, err
	}
	if req.GetReservationId() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "reservation id is required")
	}
	quantity := types.Decimal{}
	if req.GetQuantity() != "" {
		parsed, err := types.ParseDecimal(req.GetQuantity())
		if err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "quantity is not a decimal")
		}
		quantity = parsed
	}
	var key stock.BinKey
	if err := s.db.QueryRowContext(ctx, `SELECT company_name, book, owner, item_id, location_name, lot_no, serial_no FROM athena_reservations WHERE id = ?`, req.GetReservationId()).Scan(
		&key.Company, &key.Book, &key.Owner, &key.ItemID, &key.Location, &key.LotNo, &key.SerialNo); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, connect.NewError(connect.CodeInvalidArgument, "reservation not found")
		}
		return nil, internalError("stock", err)
	}
	if err := s.withTx(ctx, func(tx *sql.Tx) error {
		return stockError(s.svc().ReleaseReservation(ctx, tx, req.GetReservationId(), quantity))
	}); err != nil {
		return nil, err
	}
	avail, err := s.svc().Available(ctx, s.db, key)
	if err != nil {
		return nil, stockError(err)
	}
	return &athenav1.ReleaseReservationResponse{Available: avail.Available.String()}, nil
}

func (s stockService) RebuildBins(ctx context.Context, req *athenav1.RebuildBinsRequest) (*athenav1.RebuildBinsResponse, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if _, err := requireSystem(ctx, auth.PermissionStockWrite); err != nil {
		return nil, err
	}
	if req.GetCompany() == "" || req.GetBook() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "company and book are required")
	}
	count, err := s.svc().RebuildBins(ctx, s.db, req.GetCompany(), req.GetBook())
	if err != nil {
		return nil, stockError(err)
	}
	return &athenav1.RebuildBinsResponse{Bins: int32(count)}, nil
}

func (s stockService) RunStockCheck(ctx context.Context, req *athenav1.RunStockCheckRequest) (*athenav1.RunStockCheckResponse, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	principal, err := requireSystem(ctx, auth.PermissionStockWrite)
	if err != nil {
		return nil, err
	}
	owner := req.GetOwner()
	if owner == "" && principal != nil {
		owner = principal.Username
	}
	report, err := s.svc().CheckStockToGL(ctx, s.db, req.GetCompany(), req.GetBook(), req.GetCutoff(), owner)
	if err != nil {
		return nil, stockError(err)
	}
	res := &athenav1.RunStockCheckResponse{Matched: report.Matched()}
	for _, account := range report.Accounts {
		res.Accounts = append(res.Accounts, &athenav1.AccountCheck{
			ControlAccount: account.Control, Expected: account.Expected, Observed: account.Observed,
			Difference: account.Difference, Match: account.Match, LogId: account.LogID,
		})
	}
	return res, nil
}

func (s stockService) ListIntegrityLog(ctx context.Context, req *athenav1.ListIntegrityLogRequest) (*athenav1.ListIntegrityLogResponse, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if _, err := requireSystem(ctx, auth.PermissionStockRead); err != nil {
		return nil, err
	}
	after := ""
	if req.GetPageToken() != "" {
		decoded, err := decodeCursor(req.GetPageToken(), "integrity_log")
		if err != nil {
			return nil, err
		}
		after = decoded
	}
	rows, next, err := s.svc().ListIntegrityLog(ctx, s.db, stock.IntegrityFilter{
		Company: req.GetCompany(), Book: req.GetBook(), Status: req.GetStatus(),
	}, stockPageSize(req.GetPageSize()), after)
	if err != nil {
		return nil, internalError("read integrity log", err)
	}
	res := &athenav1.ListIntegrityLogResponse{}
	for _, row := range rows {
		res.Rows = append(res.Rows, &athenav1.IntegrityLogRow{
			Id: row.ID, CheckName: row.CheckName, ControlAccount: row.Control, CutoffDate: row.Cutoff,
			Expected: row.Expected.String(), Observed: row.Observed.String(), BaseCurrency: row.Currency,
			Owner: row.Owner, Status: row.Status, Detail: row.Detail, CreatedAt: row.CreatedAt,
		})
	}
	if next != "" {
		res.NextPageToken = encodeCursor("integrity_log", next)
	}
	return res, nil
}
