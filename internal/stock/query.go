package stock

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"athena-erp/internal/ledger"
	"athena-erp/internal/types"
)

// BinFilter narrows a bin listing. Empty fields match everything.
type BinFilter struct {
	Company  string
	Book     string
	Owner    string
	ItemID   string
	ItemIDs  []string
	Location string
	LotNo    string
	SerialNo string
}

// ListedBin is one bin balance row with its grain key.
type ListedBin struct {
	Key      binKey
	ItemType string
	State    binState
}

// BinKeyOf returns the bin's exported grain key.
func (b ListedBin) BinKeyOf() BinKey { return b.Key }

// ListBins lists bin balances in grain-key order with keyset paging: after
// is the previous page's last key, encoded. It returns the rows and the
// next key, or "" when exhausted. Reserved totals come from the bins'
// maintained cache; takes always recompute live.
func (s *Service) ListBins(ctx context.Context, db ledger.DB, filter BinFilter, limit int, after string) ([]ListedBin, string, error) {
	var where []string
	var args []any
	addFilter := func(column, value string) {
		if value != "" {
			where = append(where, column+" = ?")
			args = append(args, value)
		}
	}
	addFilter("company_name", filter.Company)
	addFilter("book", filter.Book)
	addFilter("owner", filter.Owner)
	addFilter("item_id", filter.ItemID)
	if len(filter.ItemIDs) > 0 {
		where = append(where, "item_id IN ("+strings.TrimSuffix(strings.Repeat("?,", len(filter.ItemIDs)), ",")+")")
		for _, id := range filter.ItemIDs {
			args = append(args, id)
		}
	}
	addFilter("location_name", filter.Location)
	addFilter("lot_no", filter.LotNo)
	addFilter("serial_no", filter.SerialNo)
	if after != "" {
		key := strings.Split(after, "\x1f")
		if len(key) != 7 {
			return nil, "", ErrBadCursor
		}
		where = append(where, "(company_name, book, owner, item_id, location_name, lot_no, serial_no) > (?, ?, ?, ?, ?, ?, ?)")
		for _, part := range key {
			args = append(args, part)
		}
	}
	query := `SELECT company_name, book, owner, item_type, item_id, location_name, lot_no, serial_no, base_uom, on_hand, reserved_qty, value_on_hand, base_currency, revision FROM athena_stock_bins`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY company_name, book, owner, item_id, location_name, lot_no, serial_no ASC LIMIT ?"
	args = append(args, limit+1)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var out []ListedBin
	for rows.Next() {
		var bin ListedBin
		var qty, reserved, value string
		if err := rows.Scan(&bin.Key.Company, &bin.Key.Book, &bin.Key.Owner, &bin.ItemType, &bin.Key.ItemID, &bin.Key.Location, &bin.Key.LotNo, &bin.Key.SerialNo,
			&bin.State.UoM, &qty, &reserved, &value, &bin.State.Currency, &bin.State.Revision); err != nil {
			return nil, "", err
		}
		if bin.State.Qty, err = scanDecimal(qty); err != nil {
			return nil, "", err
		}
		if bin.State.Reserved, err = scanDecimal(reserved); err != nil {
			return nil, "", err
		}
		if bin.State.Value, err = scanDecimal(value); err != nil {
			return nil, "", err
		}
		bin.State.ItemType = bin.ItemType
		out = append(out, bin)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(out) <= limit {
		return out, "", nil
	}
	last := out[limit-1].Key
	next := strings.Join([]string{last.Company, last.Book, last.Owner, last.ItemID, last.Location, last.LotNo, last.SerialNo}, "\x1f")
	return out[:limit], next, nil
}

// RowFilter narrows a stock-row listing. Empty fields match everything;
// dates bound the posting date.
type RowFilter struct {
	Company  string
	Book     string
	ItemID   string
	Location string
	FromDate string
	ToDate   string
}

// ListStockRows lists stock ledger rows in id order with keyset paging.
func (s *Service) ListStockRows(ctx context.Context, db ledger.DB, filter RowFilter, limit int, after string) ([]*StockRow, string, error) {
	var where []string
	var args []any
	if filter.Company != "" {
		where = append(where, "company_name = ?")
		args = append(args, filter.Company)
	}
	if filter.Book != "" {
		where = append(where, "book = ?")
		args = append(args, filter.Book)
	}
	if filter.ItemID != "" {
		where = append(where, "item_id = ?")
		args = append(args, filter.ItemID)
	}
	if filter.Location != "" {
		where = append(where, "location_name = ?")
		args = append(args, filter.Location)
	}
	if filter.FromDate != "" {
		where = append(where, "posting_date >= ?")
		args = append(args, filter.FromDate)
	}
	if filter.ToDate != "" {
		where = append(where, "posting_date <= ?")
		args = append(args, filter.ToDate)
	}
	if after != "" {
		where = append(where, "id > ?")
		args = append(args, after)
	}
	query := `SELECT id FROM l_stock`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY id ASC LIMIT ?"
	args = append(args, limit+1)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, "", err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, "", err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(ids) > limit {
		next = ids[limit-1]
		ids = ids[:limit]
	}
	var out []*StockRow
	for _, id := range ids {
		row, err := peekStockRow(ctx, db, id)
		if err != nil {
			return nil, "", err
		}
		out = append(out, row)
	}
	return out, next, nil
}

// IntegrityFilter narrows an integrity-log listing. Empty fields match
// everything.
type IntegrityFilter struct {
	Company string
	Book    string
	Status  string
}

// IntegrityEntry is one stored integrity-log row.
type IntegrityEntry struct {
	ID        string
	CheckName string
	Control   string
	Cutoff    string
	Expected  types.Decimal
	Observed  types.Decimal
	Currency  string
	Owner     string
	Status    string
	Detail    string
	CreatedAt string
}

// ListIntegrityLog lists integrity-log rows newest first with keyset
// paging.
func (s *Service) ListIntegrityLog(ctx context.Context, db ledger.DB, filter IntegrityFilter, limit int, after string) ([]IntegrityEntry, string, error) {
	var where []string
	var args []any
	if filter.Company != "" {
		where = append(where, "company_name = ?")
		args = append(args, filter.Company)
	}
	if filter.Book != "" {
		where = append(where, "book = ?")
		args = append(args, filter.Book)
	}
	if filter.Status != "" {
		where = append(where, "status = ?")
		args = append(args, filter.Status)
	}
	if after != "" {
		where = append(where, "id < ?")
		args = append(args, after)
	}
	query := `SELECT id, check_name, control_account_name, cutoff_date, expected_value, observed_value, base_currency, owner, status, detail, created_at FROM athena_integrity_log`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit+1)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var out []IntegrityEntry
	for rows.Next() {
		var entry IntegrityEntry
		var cutoff, created time.Time
		var expected, observed string
		var detail []byte
		if err := rows.Scan(&entry.ID, &entry.CheckName, &entry.Control, &cutoff, &expected, &observed,
			&entry.Currency, &entry.Owner, &entry.Status, &detail, &created); err != nil {
			return nil, "", err
		}
		if entry.Expected, err = scanDecimal(expected); err != nil {
			return nil, "", err
		}
		if entry.Observed, err = scanDecimal(observed); err != nil {
			return nil, "", err
		}
		entry.Cutoff = cutoff.Format("2006-01-02")
		entry.Detail = string(detail)
		entry.CreatedAt = created.Format(time.RFC3339)
		out = append(out, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(out) <= limit {
		return out, "", nil
	}
	return out[:limit], out[limit-1].ID, nil
}

// ErrBadCursor reports a page cursor that does not decode.
var ErrBadCursor = errors.New("stock: bad page cursor")

// DimensionsJSON decodes a stored dimensions object for API responses.
func DimensionsJSON(raw string) (map[string]string, error) {
	out := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}
