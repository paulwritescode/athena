package sample

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/server"
	"athena-erp/internal/types"
)

// SeedRecord is one record of the seed: its Record Type, a local reference
// other records link to as "@type:ref", its values and its child lines.
// Values are text or booleans only. A JSON number is refused, so no amount
// or quantity can arrive as a float: every figure is an exact decimal
// string the kernel parses.
type SeedRecord struct {
	Type     string                      `json:"type"`
	Ref      string                      `json:"ref"`
	Values   map[string]any              `json:"values"`
	Children map[string][]map[string]any `json:"children"`
	Submit   bool                        `json:"submit"`
}

// seedFile is seed/base.json: the fixed records, in creation order.
type seedFile struct {
	Records []SeedRecord `json:"records"`
}

// seedNames is seed/names.json: invented name pools for the generated
// guest list. No entry is a real person.
type seedNames struct {
	First []string `json:"first"`
	Last  []string `json:"last"`
}

// Seed is the loaded seed of a sample.
type Seed struct {
	Records []SeedRecord
	Names   seedNames
}

// loadSeed reads the sample's seed files. A sample without a seed folder
// has none.
func loadSeed(root fs.FS, dir string) (*Seed, error) {
	raw, err := fs.ReadFile(root, path.Join(dir, "seed", "base.json"))
	if err != nil {
		return nil, fmt.Errorf("read seed: %w", err)
	}
	var file seedFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&file); err != nil {
		return nil, fmt.Errorf("read seed: %w", err)
	}
	seen := map[string]bool{}
	for i, r := range file.Records {
		if r.Type == "" || r.Ref == "" {
			return nil, fmt.Errorf("seed record %d needs a type and a ref", i+1)
		}
		if seen[r.Type+":"+r.Ref] {
			return nil, fmt.Errorf("seed record %s:%s appears twice", r.Type, r.Ref)
		}
		seen[r.Type+":"+r.Ref] = true
		if err := checkSeedValues(r.Type+":"+r.Ref, r.Values); err != nil {
			return nil, err
		}
		for child, rows := range r.Children {
			for j, row := range rows {
				if err := checkSeedValues(fmt.Sprintf("%s:%s %s line %d", r.Type, r.Ref, child, j+1), row); err != nil {
					return nil, err
				}
			}
		}
	}
	namesRaw, err := fs.ReadFile(root, path.Join(dir, "seed", "names.json"))
	if err != nil {
		return nil, fmt.Errorf("read seed names: %w", err)
	}
	var names seedNames
	if err := json.Unmarshal(namesRaw, &names); err != nil {
		return nil, fmt.Errorf("read seed names: %w", err)
	}
	if len(names.First) == 0 || len(names.Last) == 0 {
		return nil, fmt.Errorf("seed names need first and last name pools")
	}
	return &Seed{Records: file.Records, Names: names}, nil
}

// checkSeedValues refuses any value that is not text or a boolean.
func checkSeedValues(where string, values map[string]any) error {
	for key, value := range values {
		switch value.(type) {
		case string, bool:
		default:
			return fmt.Errorf("seed %s field %q must be text or true/false, not %T: write numbers and amounts as exact decimal text", where, key, value)
		}
	}
	return nil
}

// Counts is what a seed saved, by Record Type key.
type Counts map[string]int

// seeder creates the seed's records through RecordService, so every value
// passes the same validation, hooks and posting a person's save does.
type seeder struct {
	k      *server.Kernel
	ctx    context.Context
	m      Masters
	ids    map[string]string
	counts Counts
	vat    types.Decimal
	// ruleSet is saved once, at the first submit, when the records its
	// fixtures link to exist.
	ruleSet    RuleSet
	rulesSaved bool
	rules      int
	lists      int
}

// seedRecord is a created record with the revision a submit needs.
type seedRecord struct {
	id       string
	revision int64
}

func link(typeKey, ref string) string { return "@" + typeKey + ":" + ref }

// resolve turns a seed value into the FieldValue the API takes. "@type:ref"
// becomes the id of the record saved earlier under that reference.
func (s *seeder) resolve(value any) (*athenav1.FieldValue, error) {
	switch v := value.(type) {
	case bool:
		return &athenav1.FieldValue{Kind: &athenav1.FieldValue_BoolValue{BoolValue: v}}, nil
	case string:
		if rest, ok := strings.CutPrefix(v, "@"); ok {
			id, found := s.ids[rest]
			if !found {
				return nil, fmt.Errorf("link %q names a record the seed has not created yet", v)
			}
			v = id
		}
		return &athenav1.FieldValue{Kind: &athenav1.FieldValue_StringValue{StringValue: v}}, nil
	}
	return nil, fmt.Errorf("unsupported seed value %v", value)
}

func (s *seeder) values(row map[string]any) (map[string]*athenav1.FieldValue, error) {
	out := make(map[string]*athenav1.FieldValue, len(row))
	for key, value := range row {
		resolved, err := s.resolve(value)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", key, err)
		}
		out[key] = resolved
	}
	return out, nil
}

// create saves one record and remembers its id under type:ref.
func (s *seeder) create(typeKey, ref, parent string, row map[string]any) (seedRecord, error) {
	values, err := s.values(row)
	if err != nil {
		return seedRecord{}, fmt.Errorf("%s %s: %w", typeKey, ref, err)
	}
	res, err := s.k.Records.CreateRecord(s.ctx, &athenav1.CreateRecordRequest{RecordTypeKey: typeKey, Values: values, ParentId: parent})
	if err != nil {
		return seedRecord{}, fmt.Errorf("create %s %s: %w", typeKey, ref, err)
	}
	if ref != "" {
		s.ids[typeKey+":"+ref] = res.GetRecord().GetId()
	}
	s.counts[typeKey]++
	return seedRecord{id: res.GetRecord().GetId(), revision: res.GetRecord().GetRevision()}, nil
}

// workedAmounts fills the amount and VAT of one invoice line from its
// quantity and unit price, and the VAT rate the ledger's tax setting holds
// for standard-rated lines. It returns the line's net and VAT.
func (s *seeder) workedAmounts(row map[string]any) (types.Decimal, types.Decimal, error) {
	quantity, err := types.ParseDecimal(fmt.Sprint(row["quantity"]))
	if err != nil {
		return types.Decimal{}, types.Decimal{}, fmt.Errorf("quantity: %w", err)
	}
	unit, err := types.ParseDecimal(fmt.Sprint(row["unit_price"]))
	if err != nil {
		return types.Decimal{}, types.Decimal{}, fmt.Errorf("unit price: %w", err)
	}
	net, err := quantity.Mul(unit).Round(2, types.HalfUp)
	if err != nil {
		return types.Decimal{}, types.Decimal{}, err
	}
	vat := types.MustDecimal("0.00")
	if row["vat_category"] == "standard" {
		if vat, err = net.Mul(s.vat).Round(2, types.HalfUp); err != nil {
			return types.Decimal{}, types.Decimal{}, err
		}
	}
	row["amount"] = net.String()
	row["vat_amount"] = vat.String()
	return net, vat, nil
}

// readVAT reads the standard VAT rate from the ledger's setting, so no
// seed amount multiplies by a rate of its own.
func (s *seeder) readVAT() error {
	for _, setting := range s.m.Settings {
		if setting.Type != "vat_standard_rate" {
			continue
		}
		res, err := s.k.Ledger.ResolveSetting(s.ctx, &athenav1.ResolveSettingRequest{OwnerPack: setting.OwnerPack, Type: setting.Type, At: time.Now().UTC().Format(time.RFC3339)})
		if err != nil {
			return fmt.Errorf("resolve the VAT setting: %w", err)
		}
		var text string
		if err := json.Unmarshal([]byte(res.GetValueJson()), &text); err != nil {
			return fmt.Errorf("the VAT setting must be exact decimal text, got %s", res.GetValueJson())
		}
		rate, err := types.ParseDecimal(text)
		if err != nil {
			return fmt.Errorf("the VAT setting: %w", err)
		}
		s.vat = rate
		return nil
	}
	return fmt.Errorf("the sample's ledger masters carry no vat_standard_rate setting")
}

// invoiceTypes are the voucher types whose lines carry worked amounts, with
// their line type.
var invoiceLines = map[string]string{"sales_invoice": "sales_invoice_line", "purchase_invoice": "purchase_invoice_line"}

func (s *seeder) apply(r SeedRecord) error {
	if r.Submit && !s.rulesSaved {
		if err := s.saveRules(s.ruleSet); err != nil {
			return err
		}
		s.rulesSaved = true
	}
	row := map[string]any{}
	for key, value := range r.Values {
		row[key] = value
	}
	lineType, isInvoice := invoiceLines[r.Type]
	if isInvoice {
		total := types.MustDecimal("0.00")
		for _, line := range r.Children[lineType] {
			net, vat, err := s.workedAmounts(line)
			if err != nil {
				return fmt.Errorf("%s %s: %w", r.Type, r.Ref, err)
			}
			total = total.Add(net).Add(vat)
		}
		row["total_amount"] = total.String()
	}
	if r.Type == "goods_receipt" {
		total, err := s.receiptValue(r.Children["goods_receipt_line"])
		if err != nil {
			return fmt.Errorf("goods_receipt %s: %w", r.Ref, err)
		}
		row["total_value"] = total.String()
	}
	created, err := s.create(r.Type, r.Ref, "", row)
	if err != nil {
		return err
	}
	for _, childType := range sortedKeys(r.Children) {
		for i, line := range r.Children[childType] {
			if _, err := s.create(childType, fmt.Sprintf("%s.%d", r.Ref, i+1), created.id, line); err != nil {
				return err
			}
		}
	}
	if r.Submit {
		submitted, err := s.submit(r.Type, created)
		if err != nil {
			return fmt.Errorf("submit %s %s: %w", r.Type, r.Ref, err)
		}
		if r.Type == "payment" {
			if err := s.settle(submitted, row); err != nil {
				return fmt.Errorf("settle %s %s: %w", r.Type, r.Ref, err)
			}
		}
	}
	return nil
}

// submit submits a document and returns it at its submitted revision.
func (s *seeder) submit(typeKey string, rec seedRecord) (seedRecord, error) {
	res, err := s.k.Records.SubmitRecord(s.ctx, &athenav1.SubmitRecordRequest{RecordTypeKey: typeKey, Id: rec.id, ExpectedRevision: rec.revision})
	if err != nil {
		return rec, err
	}
	return seedRecord{id: rec.id, revision: res.GetRecord().GetRevision()}, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// settle applies a submitted payment to the open items of the invoice it
// names, so "unpaid invoices" shows only what is still owed. A received
// payment settles the client's receivable items; a payment made settles the
// supplier's payable items.
func (s *seeder) settle(payment seedRecord, row map[string]any) error {
	partyType, partyField, invoiceField, account, side := "client", "client", "sales_invoice", "trade_receivables", "debit"
	if row["direction"] == "paid" {
		partyType, partyField, invoiceField, account, side = "supplier", "supplier", "purchase_invoice", "trade_payables", "credit"
	}
	party, err := s.resolveID(row[partyField])
	if err != nil {
		return err
	}
	invoice, err := s.resolveID(row[invoiceField])
	if err != nil {
		return err
	}
	open, err := s.k.Ledger.ListOpenItems(s.ctx, &athenav1.ListOpenItemsRequest{Company: s.m.Company.Name, Book: s.m.Book, PartyType: partyType, PartyId: party})
	if err != nil {
		return err
	}
	var items []*athenav1.SettlementLineItem
	for _, item := range open.GetItems() {
		if item.GetSourceVoucherId() == invoice && item.GetControlAccount() == account && item.GetSide() == side {
			items = append(items, &athenav1.SettlementLineItem{ItemId: item.GetId()})
		}
	}
	if len(items) == 0 {
		return fmt.Errorf("no open item for the invoice %s", invoice)
	}
	_, err = s.k.Ledger.ApplySettlement(s.ctx, &athenav1.ApplySettlementRequest{
		Company: s.m.Company.Name, Book: s.m.Book, PartyType: partyType, PartyId: party, ControlAccount: account, Side: side,
		VoucherType: "payment", VoucherId: payment.id, Revision: payment.revision, PostingDate: fmt.Sprint(row["paid_on"]), PaymentCurrency: "KES",
		Lines: []*athenav1.SettlementLine{{LineNo: 1, Amount: fmt.Sprint(row["amount"]), Items: items}},
	})
	return err
}

func (s *seeder) resolveID(value any) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("a payment needs its party and invoice links")
	}
	if rest, ok := strings.CutPrefix(text, "@"); ok {
		id, found := s.ids[rest]
		if !found {
			return "", fmt.Errorf("link %q is not created yet", text)
		}
		return id, nil
	}
	return text, nil
}

// receiptValue is what a goods receipt's lines cost: quantity times unit
// cost, each line rounded to the cent.
func (s *seeder) receiptValue(lines []map[string]any) (types.Decimal, error) {
	total := types.MustDecimal("0.00")
	for _, line := range lines {
		quantity, err := types.ParseDecimal(fmt.Sprint(line["quantity"]))
		if err != nil {
			return total, fmt.Errorf("quantity: %w", err)
		}
		cost, err := types.ParseDecimal(fmt.Sprint(line["unit_cost"]))
		if err != nil {
			return total, fmt.Errorf("unit cost: %w", err)
		}
		value, err := quantity.Mul(cost).Round(2, types.HalfUp)
		if err != nil {
			return total, err
		}
		total = total.Add(value)
	}
	return total, nil
}
