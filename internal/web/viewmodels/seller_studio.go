package viewmodels

// SellerStudioChecklist tracks the 5-step guided onboarding progression on Control Center.
type SellerStudioChecklist struct {
	ShopProfileDone     bool
	AddressesDone       bool
	BankDone            bool
	FirstProductDone    bool
	FirstOrderFulfilled bool
	CompletedSteps      int
	TotalSteps          int
}

// SellerAddressView renders a seller's studio, warehouse, or pickup address.
type SellerAddressView struct {
	ID          int64
	Label       string
	Kind        string
	ContactName string
	Phone       string
	Line1       string
	Line2       string
	City        string
	State       string
	PostalCode  string
	IsDefault   bool
	Summary     string
}

// SellerBankView exposes masked bank / UPI payout details to the seller settings screen.
type SellerBankView struct {
	ID                 int64
	AccountHolderName  string
	AccountNumberMask  string
	IFSCCode           string
	BankName           string
	BranchName         string
	AccountType        string
	UPIID              string
	VerificationStatus string
	Verified           bool
}

// SellerSalesPoint powers the interactive SVG sales graph on Control Center and Analytics.
type SellerSalesPoint struct {
	Label         string
	DateISO       string
	GrossRupees   string
	NetRupees     string
	RevenueCents  int64
	OrderCount    int
	HeightPercent float64
}

// SellerAnalyticsKPI powers Analytics summary cards backed by real DB queries.
type SellerAnalyticsKPI struct {
	Label         string
	Value         string
	DeltaText     string
	DeltaPositive bool
	Sublabel      string
}

// CategoryAttributeOption defines product types and dynamic attributes per category.
type CategoryAttributeOption struct {
	Slug         string                   `json:"slug"`
	Label        string                   `json:"label"`
	ProductTypes []string                 `json:"product_types"`
	Fields       []CategoryAttributeField `json:"fields"`
}

// CategoryAttributeField defines a single dynamic craft attribute input.
type CategoryAttributeField struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Options     []string `json:"options,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
}
