package sample

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/ledger"
	"athena-erp/internal/server"
)

// Report counts what Apply saved, for the CLI summary and the tests.
type Report struct {
	RecordTypes int
	Lifetimes   int
	Accounts    int
	Periods     int
	Settings    int
	Rules       int
	Lists       int
	// Seeded counts the records the seed saved, by Record Type key.
	Seeded Counts
}

// Total is how many records the seed saved, child lines included.
func (r Report) Total() int {
	n := 0
	for _, count := range r.Seeded {
		n += count
	}
	return n
}

// ErrNotEmpty is returned when the Workspace already holds Record Types or
// ledger masters. A sample applies once, to a Workspace created for it;
// there is no --force, because overwriting a live Workspace's definitions
// is not something a sample may do.
var ErrNotEmpty = errors.New("this Workspace already has Record Types or ledger masters; a sample applies only to a new, empty Workspace")

// Apply saves the sample's ledger masters and Record Types through the
// kernel's own services (the entry points the CLI and tests use), never
// direct SQL. It refuses a Workspace that is not empty. Masters go first so
// seed postings find them.
func Apply(ctx context.Context, k *server.Kernel, s *Sample) (Report, error) {
	var report Report
	if err := requireEmpty(ctx, k); err != nil {
		return report, err
	}
	if err := applyMasters(ctx, k, s.Masters, &report); err != nil {
		return report, fmt.Errorf("apply ledger masters: %w", err)
	}
	// Types with rollups or actions save twice: the base first, so the types
	// they point at exist, then the full definition (ADR-0037).
	revisions := map[string]int64{}
	for _, key := range s.Order {
		req := &athenav1.SaveRecordTypeRequest{RecordType: baseDefinition(s.Types[key])}
		var res *athenav1.SaveRecordTypeResponse
		var err error
		if block, ok := s.Lifetimes[key]; ok {
			res, err = k.SaveRecordTypeWithLifetime(ctx, req, block)
			report.Lifetimes++
		} else {
			res, err = k.RecordTypes.SaveRecordType(ctx, req)
		}
		if err != nil {
			return report, fmt.Errorf("save Record Type %q: %w", key, err)
		}
		revisions[key] = res.GetRecordType().GetRevision()
		report.RecordTypes++
	}
	for _, key := range s.Order {
		if !hasDerived(s.Types[key]) {
			continue
		}
		req := &athenav1.SaveRecordTypeRequest{RecordType: s.Types[key], ExpectedRevision: revisions[key]}
		if _, err := k.RecordTypes.SaveRecordType(ctx, req); err != nil {
			return report, fmt.Errorf("save Record Type %q with its totals and actions: %w", key, err)
		}
	}
	if s.Pack.ViewScope != "" {
		if _, err := k.Workspace.SetViewScope(ctx, &athenav1.SetViewScopeRequest{RecordTypeKey: s.Pack.ViewScope}); err != nil {
			return report, fmt.Errorf("set the view scope to %q: %w", s.Pack.ViewScope, err)
		}
	}
	counts, rules, lists, err := seedWorkspace(ctx, k, s)
	report.Seeded, report.Rules, report.Lists = counts, rules, lists
	if err != nil {
		return report, fmt.Errorf("seed: %w", err)
	}
	return report, nil
}

// requireEmpty refuses a Workspace that already has definitions.
func requireEmpty(ctx context.Context, k *server.Kernel) error {
	types, err := k.RecordTypes.ListRecordTypes(ctx, &athenav1.ListRecordTypesRequest{})
	if err != nil {
		return fmt.Errorf("list Record Types: %w", err)
	}
	companies, err := k.Ledger.ListCompanies(ctx, &athenav1.ListCompaniesRequest{})
	if err != nil {
		return fmt.Errorf("list companies: %w", err)
	}
	if len(types.GetRecordTypes()) > 0 || len(companies.GetCompanies()) > 0 {
		return ErrNotEmpty
	}
	return nil
}

func applyMasters(ctx context.Context, k *server.Kernel, m Masters, report *Report) error {
	l := k.Ledger
	for _, c := range m.Currencies {
		if _, err := l.SaveCurrency(ctx, &athenav1.SaveCurrencyRequest{Currency: &athenav1.Currency{Code: c.Code, Label: c.Label, Exponent: int32(c.Exponent)}}); err != nil {
			return fmt.Errorf("currency %s: %w", c.Code, err)
		}
	}
	if _, err := l.SaveCompany(ctx, &athenav1.SaveCompanyRequest{Company: &athenav1.Company{Name: m.Company.Name, Label: m.Company.Label, BaseCurrency: m.Company.BaseCurrency}}); err != nil {
		return fmt.Errorf("company %s: %w", m.Company.Name, err)
	}
	for _, b := range m.Branches {
		if _, err := l.SaveBranch(ctx, &athenav1.SaveBranchRequest{Branch: &athenav1.Branch{Name: b.Name, Label: b.Label, Company: b.Company, Parent: b.Parent, IsGroup: b.IsGroup}}); err != nil {
			return fmt.Errorf("branch %s: %w", b.Name, err)
		}
	}
	for _, d := range m.Departments {
		if _, err := l.SaveDepartment(ctx, &athenav1.SaveDepartmentRequest{Department: &athenav1.Department{Name: d.Name, Label: d.Label, Company: d.Company, Branch: d.Branch, Parent: d.Parent, IsGroup: d.IsGroup}}); err != nil {
			return fmt.Errorf("department %s: %w", d.Name, err)
		}
	}
	centres, err := costCentreOrder(m.CostCentres)
	if err != nil {
		return err
	}
	for _, c := range centres {
		if _, err := l.SaveCostCentre(ctx, &athenav1.SaveCostCentreRequest{CostCentre: &athenav1.CostCentre{Name: c.Name, Label: c.Label, Company: c.Company, Parent: c.Parent, IsGroup: c.IsGroup}}); err != nil {
			return fmt.Errorf("cost centre %s: %w", c.Name, err)
		}
	}
	for _, d := range m.Dimensions {
		if _, err := l.SaveDimension(ctx, &athenav1.SaveDimensionRequest{Dimension: &athenav1.DimensionDefinition{Name: d.Name, Label: d.Label, Members: d.Members}}); err != nil {
			return fmt.Errorf("dimension %s: %w", d.Name, err)
		}
	}
	for _, f := range m.UoMFamilies {
		if err := k.SaveUoMFamily(ctx, ledger.UoMFamily{Name: f.Name, Label: f.Label, BaseUnit: f.BaseUnit}); err != nil {
			return fmt.Errorf("unit family %s: %w", f.Name, err)
		}
	}
	fy := m.FiscalYear
	if _, err := l.SaveFiscalYear(ctx, &athenav1.SaveFiscalYearRequest{FiscalYear: &athenav1.FiscalYear{Name: fy.Name, Label: fy.Label, Company: fy.Company, StartDate: fy.StartDate, EndDate: fy.EndDate}}); err != nil {
		return fmt.Errorf("fiscal year %s: %w", fy.Name, err)
	}
	for _, p := range m.Periods {
		if _, err := l.SavePeriod(ctx, &athenav1.SavePeriodRequest{Period: &athenav1.Period{Company: m.Company.Name, Book: m.Book, Name: p.Name, Label: p.Label, FiscalYear: fy.Name, StartDate: p.StartDate, EndDate: p.EndDate}}); err != nil {
			return fmt.Errorf("period %s: %w", p.Name, err)
		}
		report.Periods++
	}
	for _, t := range m.AccountTypes {
		if _, err := l.SaveAccountType(ctx, &athenav1.SaveAccountTypeRequest{AccountType: &athenav1.AccountType{Name: t.Name, Label: t.Label, NormalBalance: t.NormalBalance}}); err != nil {
			return fmt.Errorf("account type %s: %w", t.Name, err)
		}
	}
	accounts, err := accountOrder(m.Accounts)
	if err != nil {
		return err
	}
	for _, a := range accounts {
		if _, err := l.SaveAccount(ctx, &athenav1.SaveAccountRequest{Account: &athenav1.Account{Name: a.Name, Label: a.Label, Type: a.Type, Parent: a.Parent, IsGroup: a.IsGroup, Class: a.Class, ControlRole: a.ControlRole, Company: a.Company}}); err != nil {
			return fmt.Errorf("account %s: %w", a.Name, err)
		}
		report.Accounts++
	}
	for _, d := range m.Determinations {
		if _, err := l.SaveDetermination(ctx, &athenav1.SaveDeterminationRequest{Determination: &athenav1.Determination{Label: d.Label, Account: d.Account, Match: d.Match}}); err != nil {
			return fmt.Errorf("determination %q: %w", d.Label, err)
		}
	}
	for _, s := range m.Settings {
		if err := applySetting(ctx, k, s); err != nil {
			return fmt.Errorf("setting %s: %w", s.Type, err)
		}
		report.Settings++
	}
	return nil
}

// settingEffective is when a sample's setting values take effect: the
// start of today (UTC). The ledger refuses a generation that starts in the
// past, so this cannot be the fiscal year start; seed maths therefore
// reads the setting's value now instead of resolving it at a past date.
func settingEffective() string {
	return time.Now().UTC().Truncate(24 * time.Hour).Format(time.RFC3339)
}

func applySetting(ctx context.Context, k *server.Kernel, s MasterSetting) error {
	l := k.Ledger
	if _, err := l.SaveSetting(ctx, &athenav1.SaveSettingRequest{Setting: &athenav1.Setting{OwnerPack: s.OwnerPack, Type: s.Type, Label: s.Label, Kind: s.Kind}}); err != nil {
		return err
	}
	value, err := json.Marshal(s.Value)
	if err != nil {
		return err
	}
	saved, err := l.SaveSettingValue(ctx, &athenav1.SaveSettingValueRequest{Value: &athenav1.SettingValue{OwnerPack: s.OwnerPack, Type: s.Type, EffectiveFrom: settingEffective(), ValueJson: string(value)}})
	if err != nil {
		return err
	}
	v := saved.GetValue()
	_, err = l.PublishSettingValue(ctx, &athenav1.PublishSettingValueRequest{OwnerPack: v.GetOwnerPack(), Type: v.GetType(), ScopeChain: v.GetScopeChain(), EffectiveFrom: v.GetEffectiveFrom(), Revision: v.GetRevision()})
	return err
}
