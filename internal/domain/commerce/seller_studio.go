package commerce

import (
	"time"

	domaincommunication "github.com/wecratfs/commerce/internal/domain/communication"
)

// SellerAddress represents a studio, warehouse, or pickup address belonging to a seller.
type SellerAddress struct {
	ID          int64
	SellerID    int64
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
	Verified    bool
}

// SellerBankAccount holds masked payout bank/UPI metadata. Raw account numbers are never returned.
type SellerBankAccount struct {
	ID                 int64
	SellerID           int64
	AccountHolderName  string
	AccountNumberLast4 string
	IFSCCode           string
	BankName           string
	BranchName         string
	AccountType        string
	UPIID              string
	VerificationStatus string
	VerifiedAt         *time.Time
}

// SellerBankAccountInput contains the write payload when saving bank payout details.
type SellerBankAccountInput struct {
	AccountHolderName string
	AccountNumber     string
	IFSCCode          string
	BankName          string
	BranchName        string
	AccountType       string
	UPIID             string
}

// SellerBusinessProfile captures entity, GST, and craft taxonomy configuration for a seller.
type SellerBusinessProfile struct {
	SellerType         string
	BusinessRegistered bool
	GSTRegistered      bool
	LegalName          string
	GSTIN              string
	CraftSpecialties   []string
	DisplayName        string
	PublicLocation     string
	PublicStory        string
	PublicTechnique    string
	Phone              string
	PhoneVerified      bool
	WhatsAppSameAs     bool
	WhatsAppPhone      string
}

// SellerNotificationPrefs configures seller operational alerts backed by notification_preferences.
type SellerNotificationPrefs struct {
	OrderUpdates  bool
	MakerMessages bool
	MakerStories  bool
}

// CategoryAttributeField defines a single dynamic category craft attribute.
type CategoryAttributeField struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Options     []string `json:"options,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
}

// CategoryAttributeSchema defines product types and dynamic attributes for a catalog category.
type CategoryAttributeSchema struct {
	CategorySlug string                   `json:"slug"`
	CategoryName string                   `json:"label"`
	ProductTypes []string                 `json:"product_types"`
	Fields       []CategoryAttributeField `json:"fields"`
}

// SellerControlMetrics aggregates live seller checklist, action cards, and weekly sales.
type SellerControlMetrics struct {
	ShopProfileDone        bool
	AddressesDone          bool
	BankDone               bool
	BankStatus             string
	FirstProductDone       bool
	FirstOrderFulfilled    bool
	ConfirmCount           int
	PackCount              int
	PickupCount            int
	OrdersTodayCount       int
	ActiveProductsCount    int
	PendingPayoutCents     int64
	EligiblePayoutCents    int64
	OnHoldPayoutCents      int64
	UnderReviewPayoutCents int64
	PendingBatchCents      int64
	ApprovedPayoutCents    int64
	PaidPayoutCents        int64
	NextPayoutDate         string
	WeeklySalesCents       int64
	WeeklyPoints           []SellerSalesBucket
}

// SellerSalesBucket represents a time bucket of real paid/confirmed seller sales.
type SellerSalesBucket struct {
	Label        string
	DateISO      string
	RevenueCents int64
	OrderCount   int
}

// SellerAnalyticsSummary holds real database-derived metrics for the Analytics screen.
type SellerAnalyticsSummary struct {
	Period          string
	RevenueCents    int64
	PrevRevenue     int64
	OrdersCount     int
	PrevOrders      int
	AvgOrderCents   int64
	AvgRating       float64
	ReviewCount     int
	MaxBucketCents  int64
	Buckets         []SellerSalesBucket
}

// NormalizePhoneForSeller formats an optional phone number consistently when provided.
func NormalizePhoneForSeller(raw string) string {
	if normalized, ok := domaincommunication.IndianMobile(raw); ok {
		return "+" + normalized
	}
	return raw
}
