package viewmodels

import domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
import domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"

// AdminPage is the view model for the live marketplace operations workspace.
type AdminPage struct {
	WhatsAppLog                                                                      []OrderDeliveryRow
	WhatsAppUnavailable                                                              bool
	OwnContentHeading                                                                bool
	GuidedFulfillment                                                                bool
	Reconciliation                                                                   *FinanceReconciliation
	CanManageDelivery                                                                bool
	Insights                                                                         AdminInsights
	Pagination                                                                       PortalPagination
	ActorID                                                                          int64
	Active, NavActive, Workspace, Title, Subtitle, Query, Range, Notice, DataWarning string
	StatusFilter, RoleFilter                                                         string
	PortalRoot, PortalLabel, RoleLabel, DisplayName                                  string
	UserEmail, UserPhone, ProfileError                                               string
	HasAvatar, HasPassword                                                           bool
	Addresses                                                                        []Address
	SettlementRoot                                                                   string
	OrderStage                                                                       string
	OrderQueueUnavailable                                                            bool
	CSRFToken                                                                        string
	CanFinance, CanSecurity, IsFinance, IsOperations, CanManageCatalog               bool
	Stats                                                                            []AdminStat
	Bars                                                                             []AdminBar
	Donut                                                                            []AdminDonut
	Sellers                                                                          []AdminSeller
	Products                                                                         []AdminProduct
	Inventory                                                                        []AdminInventory
	Orders                                                                           []AdminOrder
	Returns                                                                          []AdminReturn
	Settlements                                                                      []AdminSettlement
	Transactions                                                                     []AdminTransaction
	SupportCases                                                                     []AdminSupportCase
	Reviews                                                                          []AdminReview
	Campaigns                                                                        []AdminCampaign
	PromotionDraft                                                                   PromotionDraft
	PromotionError                                                                   string
	PromotionCodeError                                                               bool
	AuditEntries                                                                     []AdminAuditEntry
	Configs                                                                          []AdminConfig
	RoleAssignments                                                                  []domainidentity.RoleAssignment
}

type FinanceReconciliation struct {
	Date                           string
	Totals                         []AdminStat
	Quoted, PaymentStarted, Funded int
	FollowUps                      []FinanceFollowUp
	HasMore                        bool
}

type FinanceFollowUp struct {
	Order, Kind, Amount, Status, URL string
}

type AdminStat struct {
	Icon, Value, Label, Delta, Period string
	Positive                          bool
}

type AdminBar struct {
	Label, Value, Height, Color string
}

type AdminDonut struct {
	Label, Value, Color string
}

type AdminSeller struct {
	ID                                               string
	Name, Location, Category, Applied, Status, Image string
	Products, Orders, Revenue, Rating                string
}

type AdminProduct struct {
	ID, Name, SKU, Seller, Category, Price, Submitted, Status, Image string
	SearchSKUs                                                       string
}

type ListingReviewRow struct {
	ID              int64
	Product, Seller string
	Price, Media    bool
}

type AdminProductEditor struct {
	SearchTags                                                                               string
	FeaturedPinned                                                                           bool
	Categories                                                                               []Category
	FeaturedRank                                                                             string
	ID, SellerID, SellerName, Name, Slug, BrandSlug, BrandName, CategorySlug, CategoryName   string
	Description, SKU, PriceCents, CompareAtCents, InitialStock, DeliveryLabel, Action, Image string
	Variants                                                                                 []ProductVariant
	Media                                                                                    []ProductMedia
}

type ProductVariant struct {
	ShippingSource                                                         string
	ReturnClass, ReturnClassRequest                                        string
	CostPriceCents                                                         string
	ShippingWeight, ShippingLength, ShippingWidth, ShippingHeight          string
	ID, Name, SKU, PriceCents, CompareAtCents, Available, Reserved, Status string
	Price, CompareAt, Discount, StockMessage                               string
	MediaID, ImageURL                                                      string
	SortOrder                                                              int
	Attributes                                                             map[string]string
	HasCompareAt, InStock                                                  bool
	CheckoutBlocked                                                        bool
}

type AdminInventory struct {
	VariantID                                                                      string
	Name, SKU, Stock, Reorder, Reserved, Available, Location, Value, Status, Image string
}

type AdminOrder struct {
	Parcels                                                                                                    []domaincommerce.OrderFulfillment
	Number, Date, Customer, Items, Value, Type, Destination, Status, PaymentStatus, Fulfillment, Delivery, RTO string
}

type AdminReturn struct {
	Kind                                                               string
	ID, Number, Customer, Product, Reason, Date, Status, Amount, Image string
}

type AdminSettlement struct {
	VerificationNote                                                                      string
	PreparedBy, ApprovedBy                                                                int64
	Revision, PayeeVersion, PayeeName, BankName, AccountLast4, RoutingCode                string
	BankReference, TransferDate, TransferAmount, EvidenceState                            string
	BankStatus, BankSummary                                                               string
	HasPayee, HasTransfer, LegacyPaid                                                     bool
	ID, Seller, Reference, Orders, Gross, Commission, Amount, Status, Date, Period, Image string
}

type AdminTransaction struct {
	Date, Type, Reference, Description, Amount, Refunded, Status string
}

type AdminSupportCase struct {
	Case, Customer, Subject, Priority, Date, Status string
}

type AdminReview struct {
	ID, ProductID, Product, Seller, Customer, Title, Body, Status, Date string
	Rating                                                              int
	VerifiedPurchase                                                    bool
}

type AdminCampaign struct {
	ID, Name, Description, Code, Type, Value, UsageLimit, UsageCount string
	Start, End, StartsOn, EndsOn, Status, Channel, Reach, Revenue    string
	TargetingMode                                                    string
	SelectedProductIDs                                               []string
}

type PromotionDraft struct {
	ID, Name, Description, Code, Type, Value, StartsOn, EndsOn, UsageLimit, TargetingMode string
	SelectedProductIDs                                                                    []string
}

func (c AdminCampaign) HasProduct(id string) bool {
	for _, selected := range c.SelectedProductIDs {
		if selected == id {
			return true
		}
	}
	return false
}

func (p PromotionDraft) HasProduct(id string) bool {
	for _, selected := range p.SelectedProductIDs {
		if selected == id {
			return true
		}
	}
	return false
}

func (p PromotionDraft) DiscountType() string {
	if p.Type == "" {
		return "percentage"
	}
	return p.Type
}

func (p PromotionDraft) Targeting() string {
	if p.TargetingMode == "" {
		return "all"
	}
	return p.TargetingMode
}

type AdminAuditEntry struct {
	Date, User, Action, Entity, Details, IP string
}

type AdminConfig struct {
	Icon, Name, Value, Detail string
}

// SellerAdminPage is the view model for the live seller-scoped workspace.
type SellerAdminPage struct {
	OwnContentHeading                                                                           bool
	ReturnStatus, ReturnRange, StorefrontURL                                                    string
	InventoryFilter, SelectedVariant                                                            string
	InventoryHistory                                                                            []SellerInventoryTransaction
	OrderReturnPage                                                                             int
	LocalDeliverySimulation                                                                     bool
	Pagination                                                                                  PortalPagination
	LedgerPagination, SettlementPagination                                                      PortalPagination
	Active, Workspace, Title, Subtitle, Query, Range, Tab, Notice, DataWarning                  string
	DisplayName, UserEmail, UserPhone, SellerName, SellerStatus, RoleLabel, Initials, CSRFToken string
	ProfileError                                                                                string
	HasAvatar, HasPassword                                                                      bool
	Addresses                                                                                   []Address
	RangeLabel                                                                                  string
	PublicLocation, PublicStory, PublicTechnique, PublicPortrait                                string
	LowStockThreshold                                                                           int
	CanProducts, CanProductWrite, CanInventory, CanInventoryWrite                               bool
	CanOrders, CanFulfill, CanReturns, CanReports, CanManageStore                               bool
	Stats                                                                                       []SellerAdminStat
	TopProducts                                                                                 []SellerAdminTopProduct
	LowStock                                                                                    []SellerAdminInventory
	Products                                                                                    []SellerAdminProduct
	Inventory                                                                                   []SellerAdminInventory
	Orders                                                                                      []SellerAdminOrder
	OrderDetail                                                                                 *SellerAdminOrderDetail
	Returns                                                                                     []SellerAdminReturn
	Ledger                                                                                      []SellerAdminLedger
	Settlements                                                                                 []SellerAdminSettlement
	Reviews                                                                                     []AdminReview
	AnalyticsBars                                                                               []SellerAdminBar
	Team                                                                                        []SellerTeamMember

	// Seller Studio extensions
	OrdersBadgeCount                                                                                                    int
	Checklist                                                                                                           SellerStudioChecklist
	ActionConfirmCount, ActionPackCount, ActionPickupCount, OrdersTodayCount                                            int
	OrdersNewCount, OrdersAcceptedCount, OrdersPackingCount, OrdersReadyCount, OrdersShippedCount, OrdersDeliveredCount int
	OrdersCancelledCount                                                                                                int
	TodayOrders                                                                                                         []SellerAdminOrder
	ProductsAllCount, ProductsActiveCount, ProductsDraftCount, ProductsReviewCount, ProductsLowStockCount               int
	ProductsOutCount, ProductsArchivedCount                                                                             int
	InventoryVariantCount                                                                                               int
	ViewMode, Period, EarningsTab, SettingsTab                                                                          string
	TotalSalesRupees, PlatformFeeRupees, PendingPayoutRupees, ApprovedPayoutRupees, PaidPayoutRupees                    string
	EligiblePayoutRupees, OnHoldPayoutRupees, UnderReviewPayoutRupees, PendingBatchRupees                               string
	BankStatus                                                                                                          string
	NextPayoutDate, LifetimeEarningsRupees, AnalyticsMaxRupees, CommissionRateLabel                                     string
	SalesTrend                                                                                                          []SellerSalesPoint
	AnalyticsKPIs                                                                                                       []SellerAnalyticsKPI
	SellerAddresses                                                                                                     []SellerAddressView
	BankAccount                                                                                                         *SellerBankView
	SellerType                                                                                                          string
	BusinessRegistered, GSTRegistered                                                                                   bool
	LegalName, GSTIN                                                                                                    string
	CraftSpecialties, AllCraftOptions                                                                                   []string
	PhoneVerified, WhatsAppSameAsPhone                                                                                  bool
	WhatsAppPhone                                                                                                       string
	NotifyNewOrderEmail, NotifyNewOrderWhatsApp, NotifyLowStock, NotifyPayout, NotifyMarketing                          bool
	StorefrontBanner, StorefrontRating                                                                                  string
	StorefrontReviewCount                                                                                               int
	StorefrontCollections                                                                                               []string
}

type SellerAdminStat struct {
	Icon, Value, Label, Delta, Period, Tone string
	Positive                                bool
}

type SellerAdminBar struct {
	Label, Current, Previous string
}

type SellerAdminProduct struct {
	ListingReviewState                                                           string
	Buyability, ReadinessAction                                                  string
	ID, Name, SKU, Category, Price, Variants, Stock, Status, Availability, Image string
	PriceRange                                                                   string
	VariantCount                                                                 int
	SearchSKUs                                                                   string
	UnitCost, UnitProfit, Margin                                                 string
	HasCost                                                                      bool
	ProductType, StatusKey, CategorySlug                                         string
	LowStockThreshold                                                            int
	PublicURL                                                                    string
}

type SellerAdminInventory struct {
	VariantID, Name, SKU, Variant, Location, Available, Reserved, Reorder, Status, Image string
	IsLowStock                                                                           bool
}

type SellerInventoryTransaction struct {
	Date, Delta, Before, After, Reason string
}

type SellerAdminOrder struct {
	Products                                                                                                           []SellerAdminOrderItem
	SellerID, Number, Date, Customer, Items, Value, Type, Payment, Status, Destination, Image, NextStatus, Revision    string
	ProductTitle, PickupAddressSummary, ShiprocketPickup, TrackingNumber, CourierName, AWBCode, RawStatus, CreatedTime string
	PickupAddressID, PackageID                                                                                         int64
	ItemCount                                                                                                          int
	PickupConfirmed, PickupEdited, ShiprocketFailed, CanConfirm, CanPack, CanShip                                      bool
}

type SellerAdminOrderDetail struct {
	NewWorkflow                                                                                             bool
	Shiprocket                                                                                              *SellerShiprocketView
	PaymentReview                                                                                           bool
	SellerID, Number, Date, Customer, OrderStatus, Status, Payment, Carrier, TrackingNumber, Note, Revision string
	SellerName, RecipientName, Line1, Line2, City, State, PostalCode, CountryCode                           string
	Subtotal, Currency                                                                                      string
	Items                                                                                                   []SellerAdminOrderItem
}

type SellerShiprocketView struct {
	ManualFallback, Cancelled                                                                 bool
	Sandbox, CanCreate, Managed, CanManage, CanPickup, Unavailable                            bool
	Reference, PickupLocation, PendingAction, Status, AWB, Courier, PickupReference, LabelURL string
	ManifestURL                                                                               string
	CourierOptions                                                                            []SellerCourierOption
	CourierOptionsRequested, CourierOptionsUnavailable, CanChooseCourier                      bool
}

type SellerCourierOption struct {
	ID, Name, Rate, Days string
}

type SellerAdminOrderItem struct {
	Image                                     string
	Name, SKU, Quantity, UnitPrice, LineTotal string
}

type SellerAdminTopProduct struct {
	Name, SKU, Units, Revenue, UnitCost, UnitProfit, Margin, Image string
	HasCost                                                        bool
}

type SellerCategoryChoice struct {
	Slug, Name string
}

type SellerAdminReturn struct {
	Kind                                                                  string
	Number, Order, Customer, Product, Reason, Date, Status, Amount, Image string
}

type SellerAdminLedger struct {
	Number, Date, Sale, Commission, Adjustments, Status, Net                            string
	OrderNumber, ProductTitle, CommissionRupees, OtherDeductionsRupees, DeductionReason string
	PayoutRef, SettledDate, InvoiceNumber, RawStatus                                    string
	GrossCents, CommissionCents, OtherDeductionsCents, NetCents                         int64
}

type SellerAdminSettlement struct {
	Number, Amount, Orders, Status, Date             string
	BankReference, TransferDate, EvidenceState       string
	RawStatus, ApprovedDate, PeriodRange, Gross, Fee string
}

type SellerTeamMember struct {
	UserID, Name, Email, Role, Status, LastActive, Permissions, Image string
	ProductRead, ProductWrite, InventoryRead, InventoryWrite          bool
	OrderRead, OrderFulfill, ReturnRead, ReportRead                   bool
}

// SupportPortalPage is the support-agent-scoped live workspace. Customer
// contact and transaction fields are intentionally minimized or masked to
// reflect the PRD's support data boundary.
type SupportPortalPage struct {
	StatusFilter                                       string
	Pagination                                         PortalPagination
	DataWarning                                        string
	Active, Title, Subtitle, Query, Range, Tab, Notice string
	DisplayName, RoleLabel, Initials                   string
	CSRFToken                                          string
	Stats                                              []SupportPortalStat
	Cases                                              []SupportPortalCase
	Conversations                                      []SupportPortalConversation
	SelectedCase                                       SupportPortalCase
	Messages                                           []SupportPortalConversation
	Directory                                          []SupportPortalDirectoryEntry
	Timeline                                           []SupportPortalTimelineEntry
}

type WorkspaceChoice struct {
	Role, Label, Path string
}

type WorkspacePage struct {
	DisplayName string
	CSRFToken   string
	Workspaces  []WorkspaceChoice
}

type DraftVariantFormRow struct {
	Name            string
	SKU             string
	PriceRupees     string
	CompareAtRupees string
	CostPriceRupees string
	InitialStock    string
	Color           string
	Size            string
	WeightGrams     string
	LengthCM        string
	WidthCM         string
	HeightCM        string
}

type SellerProductForm struct {
	PreparationDays, ReturnWindowDays                                                                        string
	Returnable                                                                                               bool
	InitialStockBefore, InitialStockVariant                                                                  string
	InitialVariantName, InitialVariantColor, InitialVariantSize                                              string
	ParcelDefaultName, ParcelStep                                                                            string
	ListingReviewState                                                                                       string
	SearchTags                                                                                               string
	Status, ReviewNote, ErrorMessage, ErrorField                                                             string
	VariantErrorMessage, VariantErrorID, VariantAction                                                       string
	Input                                                                                                    map[string]string
	VariantInput                                                                                             map[string]string
	DraftVariants                                                                                            []DraftVariantFormRow
	ID, Name, Slug, BrandSlug, BrandName, CategorySlug, CategoryName                                         string
	Description, PriceCents, CostPriceCents, CompareAtCents, SKU, InitialStock, DeliveryLabel, Action, Image string
	Categories                                                                                               []SellerCategoryChoice
	Variants                                                                                                 []ProductVariant
	Media                                                                                                    []ProductMedia
	ProductType                                                                                              string
	CustomizationRequired                                                                                    bool
	CraftAttributes                                                                                          map[string]string
	CategorySchemas                                                                                          []CategoryAttributeOption
	AutoSaveEndpoint, ReorderEndpoint, PrimaryEndpoint                                                       string
}

type SupportPortalStat struct {
	Icon, Value, Label, Delta, Period, Tone string
	Positive                                bool
}

type SupportPortalCase struct {
	DatabaseID                                                                                                                  int64
	CustomerID                                                                                                                  int64
	ID, Subject, Customer, CustomerInitials, Category, Priority, Created, Status, Age, Seller, Order, Avatar, Assignee, Channel string
	OrderStatus, OrderValue, PaymentStatus                                                                                      string
	LatestReply, InitialMessage, AgentNote                                                                                      string
	Attachments                                                                                                                 []SupportPortalAttachment
}

type SupportPortalConversation struct {
	Author, Initials, Role, Message, Time, Tone, Image, TicketNumber string
	TicketID                                                         int64
	Attachments                                                      []SupportPortalAttachment
}

type SupportPortalAttachment struct {
	ID                         int64
	FileName, ContentType, URL string
	Size                       int64
}

type SupportPortalDirectoryEntry struct {
	Name, EmailPhone, Type, Location, Orders, Cases, Status, LastActive, Image string
}

type SupportPortalTimelineEntry struct {
	Time, Title, Detail, Tone string
}

type OrderDeliveryRow struct{ Time, Reference, Recipient, Event, Status, Reason string }
