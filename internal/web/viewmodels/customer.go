package viewmodels

import (
	"github.com/wecratfs/commerce/internal/domain/storefront"
	"github.com/wecratfs/commerce/internal/ports"
	"net/url"
	"time"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainprivacy "github.com/wecratfs/commerce/internal/domain/privacy"
)

type Product struct {
	ID, VariantID                                                                                                           int64
	PriceCents, CompareAtCents                                                                                              int64
	Currency                                                                                                                string
	Available, PreparationDays, ReturnWindowDays                                                                            int
	Slug, Name, Description, DeliveryLabel, Seller, SellerSlug, BrandName, Location, Category, ImageURL, ImageSrcSet, Badge string
	SKU                                                                                                                     string
	CSRFToken                                                                                                               string
	Price, CompareAt, Discount                                                                                              string
	Rating                                                                                                                  string
	Reviews                                                                                                                 int
	InStock, HasCompareAt, Saved, Returnable                                                                                bool
	Variants                                                                                                                []ProductVariant
	Media                                                                                                                   []ProductMedia
}

type ProductMedia struct {
	ID, URL, ContentType, Size string
	IsVideo                    bool
	SortOrder                  int
	IsPrimary                  bool
}

type CustomerSupportTicket struct {
	ID                                                                      int64
	Number, Subject, InitialMessage, Status, Priority, Created, OrderNumber string
	Messages                                                                []CustomerSupportMessage
	Attachments                                                             []CustomerSupportAttachment
}

type CustomerSupportMessage struct {
	Author, Role, Body, Created string
	Attachments                 []CustomerSupportAttachment
}

type CustomerSupportAttachment struct {
	ID, FileName, ContentType, Size, URL string
}

type NotificationPreferences struct {
	OrderUpdates, MakerMessages, Offers, MakerStories bool
}

type ProductReview struct {
	ID, ProductID, OrderID                         int64
	ProductName, ProductSlug, SellerName           string
	Rating                                         int
	Title, Body, Status, Created, ImageURL, Author string
	Photos                                         []string
	VerifiedPurchase                               bool
}

type Seller struct {
	Slug, Name, Location, ImageURL, Description string
	PortraitURL, Technique                      string
	Rating                                      string
	Products                                    int
	ID                                          int64
	Status                                      string
	Following                                   bool
}

type Brand struct {
	Slug, Name, Tagline, Location, ImageURL, Description string
	Products                                             int
}

type Category struct {
	InStock                           *int
	ImagePosition                     string
	Assigned                          bool
	DisplayOrder                      int
	ShowInNavigation                  bool
	Slug, Name, Description, ImageURL string
	Products                          int
}

type CartItem struct {
	ListingUnavailable bool
	CheckoutBlocked    bool
	LineTotalCents     int64
	Product            Product
	VariantName        string
	Quantity           int
	Delivery           string
}

type Order struct {
	Financial                                          *domaincommerce.OrderFinancialSummary
	ItemProgress                                       []domaincommerce.OrderItemProgress
	CreditUsed, CashPaid                               string
	CreditCents                                        int64
	PaymentExpired, PaymentInProgress                  bool
	PaymentCreationPending, PaymentCreationReview      bool
	PaymentReview                                      bool
	CanPay                                             bool
	ContactName, ContactPhone                          string
	DetailsURL                                         string
	Shipments                                          []domaincommerce.OrderFulfillment
	Number, Status, State, Payment, Date, PaymentState string
	ReturnStatus, RefundStatus                         string
	Total                                              string
	Subtotal, Shipping, Discount                       string
	Items                                              []CartItem
	WorkflowVersion                                    int
	CanCancel, CanRequestReturn, CanRequestRefund      bool
}

type PaymentActivity struct {
	Reference, Amount, Date, Method, OrderNumber, Status string
	Refunded, Net                                        string
}

func (order Order) Confirmed() bool {
	return domaincommerce.PrepaidOrderConfirmed(order.State, order.PaymentState, order.PaymentReview)
}

// A refunded purchase can still have a historical payment receipt.
func (order Order) HasPaymentReceipt() bool {
	return !order.PaymentReview && (order.Confirmed() || (order.State == "refunded" && order.PaymentState == "refunded"))
}

type Return struct {
	CanPrintLabel                                                     bool
	ID, Status, Reason, Requested, ProductName, ImageURL, OrderNumber string
	Amount                                                            string
}

type Address struct {
	ID, Name, Phone, Line1, Line2, City, State, PostalCode, CountryCode, Lines string
}

type CustomerPage struct {
	ReturnPolicySections                              []domaincommerce.PolicySection
	ReturnPolicyEffective                             string
	SellerNotifications                               bool
	NotificationFilter                                string
	NotificationUnread                                int64
	AccountURL                                        string
	ProductQuantity                                   int
	CheckoutIntentID                                  string
	ShoppingCart                                      []CartItem
	ShoppingCartCount                                 int
	OrderTotals                                       map[string]int
	OrdersPageLoaded                                  bool
	OrderListURL, SupportOrderNumber                  string
	SupportSubject, SupportProofMode, SupportItemName string
	MediaPositions                                    map[string]string
	MediaAlt                                          map[string]string
	Storefront                                        *storefront.Config
	StorefrontRevision                                int64
	StorefrontPreview                                 bool
	StorefrontTemplate                                storefront.Template
	StorefrontPage                                    *storefront.Page
	SectionProducts                                   map[string][]Product
	HomeNewArrivals, HomeCategoryProducts, HomeGifts  []Product
	HomeSelectedCategory                              string
	CatalogueEmpty                                    bool
	UserPhone, UserLanguage, AvatarURL, ProfileError  string
	IsCustomer, ProfileIncomplete, HasPassword        bool
	SocialLinks                                       []ports.SocialLink
	SupportEmail, ShippingInformation                 string
	Sessions                                          []CustomerSession
	Notifications                                     []CustomerNotification
	NotificationsNextURL                              string
	Route, Title, Query, Category, Sort, Notice       string
	DestinationCountry                                string
	AuthError, FormUsername, FormEmail                string
	FormName, FormPhone                               string
	FormRole                                          string
	FormWhatsAppPhone                                 string
	FormWhatsAppSameAsPhone                           bool
	FormOTPToken                                      string
	FormStoreName, FormSellerType                     string
	FormBusinessRegistered, FormGSTRegistered         bool
	FormLegalName, FormGSTIN                          string
	FormWarehouseLine1, FormWarehouseLine2            string
	FormWarehouseCity, FormWarehouseState             string
	FormWarehousePostal                               string
	FormPickupSameAsWarehouse                         bool
	FormPickupLabel, FormPickupContactName            string
	FormPickupPhone                                   string
	FormPickupLine1, FormPickupLine2                  string
	FormPickupCity, FormPickupState                   string
	FormPickupPostal                                  string
	IndianStates                                      []domaincommerce.IndianState
	FormConsent, UsernameInvalid, FirebaseAction      bool
	CouponCode                                        string
	Brand, Tagline, Description                       string
	UserName, UserEmail, MemberSince                  string
	RoleLabel, PortalLabel                            string
	PublicURL                                         string
	CloudflareAnalyticsToken                          string
	PaymentMode, PaymentPublicKey                     string
	AccountUserID                                     int64
	PaymentReady                                      bool
	NoPaymentDemo                                     bool
	CanCreateSupport, CanFollowSeller                 bool
	CSRFToken                                         string
	RefundKey                                         string
	Filters                                           url.Values
	Product                                           Product
	OrderCount                                        int
	SavedProducts                                     []Product
	ItemsTotal, ShippingTotal, DiscountTotal, Total   string
	LiveDeliveryRates                                 bool
	GiftFinder                                        bool
	GiftFinderOccasion, GiftFinderPostalCode          string
	GiftFinderNeededBy, GiftFinderDeliveryStatus      string
	GiftFinderMaxPriceCents                           int64
	Products                                          []Product
	FilterCounts                                      map[string]int
	Categories                                        []Category
	Sellers                                           []Seller
	Brands                                            []Brand
	Cart                                              []CartItem
	Orders                                            []Order
	PaymentActivity                                   []PaymentActivity
	SelectedOrder                                     Order
	Returns                                           []Return
	SupportTickets                                    []CustomerSupportTicket
	NotificationPreferences                           NotificationPreferences
	PrivacyCenter                                     domainprivacy.Center
	PendingReviews, WrittenReviews, ProductReviews    []ProductReview
	ReviewCount                                       int
	Address                                           Address
	Addresses                                         []Address
	CartCount, WishlistCount                          int
	Page, Pages, TotalResults                         int
	CheckoutStep                                      int
	Authenticated, Mock                               bool
	Now                                               time.Time
}

type CustomerSession struct {
	ID, Browser, IPAddress, LastSeen, Expires string
	Current                                   bool
}

type CustomerNotification struct {
	ID                      int64
	Title, Body, Date, Link string
	CreatedAt               time.Time
	Unread                  bool
}
