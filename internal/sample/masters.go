package sample

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
)

// Masters is a sample's ledger masters as ledger/masters.json carries
// them. Field names match the JSON file; Apply converts each row to the
// LedgerService request the kernel validates.
type Masters struct {
	Currencies  []MasterCurrency   `json:"currencies"`
	Company     MasterCompany      `json:"company"`
	Branches    []MasterBranch     `json:"branches"`
	Departments []MasterDepartment `json:"departments"`
	CostCentres []MasterCostCentre `json:"costCentres"`
	Dimensions  []MasterDimension  `json:"dimensions"`
	UoMFamilies []MasterUoMFamily  `json:"uomFamilies"`
	FiscalYear  MasterFiscalYear   `json:"fiscalYear"`
	Periods     []MasterPeriod     `json:"periods"`
	// Book scopes the periods. The sample posts into the statutory book,
	// which the kernel spells "main" (SavePeriod's own default); vouchers
	// must still name it explicitly per Z2.
	Book           string                `json:"book"`
	AccountTypes   []MasterAccountType   `json:"accountTypes"`
	Accounts       []MasterAccount       `json:"accounts"`
	Determinations []MasterDetermination `json:"determinations"`
	Settings       []MasterSetting       `json:"settings"`
}

type MasterCurrency struct {
	Code     string `json:"code"`
	Label    string `json:"label"`
	Exponent int    `json:"exponent"`
}

type MasterCompany struct {
	Name         string `json:"name"`
	Label        string `json:"label"`
	BaseCurrency string `json:"baseCurrency"`
}

type MasterBranch struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Company string `json:"company"`
	Parent  string `json:"parent"`
	IsGroup bool   `json:"isGroup"`
}

type MasterDepartment struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Company string `json:"company"`
	Branch  string `json:"branch"`
	Parent  string `json:"parent"`
	IsGroup bool   `json:"isGroup"`
}

type MasterCostCentre struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Company string `json:"company"`
	Parent  string `json:"parent"`
	IsGroup bool   `json:"isGroup"`
}

type MasterDimension struct {
	Name    string   `json:"name"`
	Label   string   `json:"label"`
	Members []string `json:"members"`
}
type MasterUoMFamily struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	BaseUnit string `json:"baseUnit"`
}
type MasterFiscalYear struct {
	Name      string `json:"name"`
	Label     string `json:"label"`
	Company   string `json:"company"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
}

type MasterPeriod struct {
	Name      string `json:"name"`
	Label     string `json:"label"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
}

type MasterAccountType struct {
	Name          string `json:"name"`
	Label         string `json:"label"`
	NormalBalance string `json:"normalBalance"`
}

type MasterAccount struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Parent      string `json:"parent"`
	IsGroup     bool   `json:"isGroup"`
	Class       string `json:"class"`
	ControlRole string `json:"controlRole"`
	Company     string `json:"company"`
}

type MasterDetermination struct {
	Label   string            `json:"label"`
	Account string            `json:"account"`
	Match   map[string]string `json:"match"`
}

type MasterSetting struct {
	OwnerPack string `json:"ownerPack"`
	Type      string `json:"type"`
	Label     string `json:"label"`
	Kind      string `json:"kind"`
	// Value is the published generation's JSON value, decoded as-is.
	Value any `json:"value"`
}

// loadMasters reads the sample's ledger masters. An empty book means the
// statutory book.
func loadMasters(root fs.FS, dir, name string) (Masters, error) {
	raw, err := fs.ReadFile(root, path.Join(dir, "ledger/masters.json"))
	if err != nil {
		return Masters{}, fmt.Errorf("read sample %q masters: %w", name, err)
	}
	var masters Masters
	if err := json.Unmarshal(raw, &masters); err != nil {
		return Masters{}, fmt.Errorf("read sample %q masters: %w", name, err)
	}
	if masters.Book == "" {
		masters.Book = "main"
	}
	if masters.Company.Name == "" {
		return Masters{}, fmt.Errorf("sample %q masters name no company", name)
	}
	return masters, nil
}

// accountOrder sorts accounts parents-first, keeping file order among
// independent rows so the output is deterministic.
func accountOrder(accounts []MasterAccount) ([]MasterAccount, error) {
	keys := make([]string, len(accounts))
	byKey := map[string]MasterAccount{}
	for i, account := range accounts {
		keys[i] = account.Name
		byKey[account.Name] = account
	}
	order, err := saveOrder(keys, func(key string) []string {
		if parent := byKey[key].Parent; parent != "" {
			return []string{parent}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("order accounts: %w", err)
	}
	out := make([]MasterAccount, len(order))
	for i, key := range order {
		out[i] = byKey[key]
	}
	return out, nil
}

// costCentreOrder sorts cost centres parents-first, like accountOrder.
func costCentreOrder(centres []MasterCostCentre) ([]MasterCostCentre, error) {
	keys := make([]string, len(centres))
	byKey := map[string]MasterCostCentre{}
	for i, centre := range centres {
		keys[i] = centre.Name
		byKey[centre.Name] = centre
	}
	order, err := saveOrder(keys, func(key string) []string {
		if parent := byKey[key].Parent; parent != "" {
			return []string{parent}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("order cost centres: %w", err)
	}
	out := make([]MasterCostCentre, len(order))
	for i, key := range order {
		out[i] = byKey[key]
	}
	return out, nil
}
