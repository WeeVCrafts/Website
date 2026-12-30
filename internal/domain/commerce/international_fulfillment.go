package commerce

import (
	"errors"
	"strings"
	"time"
)

var (
	ErrInternationalListingUnavailable = errors.New("product is not approved for US export")
	ErrInvalidFulfillmentTransition    = errors.New("international fulfilment transition is not allowed")
)

type InternationalFulfillmentStatus string

const (
	InternationalAwaitingHandover InternationalFulfillmentStatus = "awaiting_seller_handover"
	InternationalHandoverVerified InternationalFulfillmentStatus = "handover_verified"
	InternationalInTransit        InternationalFulfillmentStatus = "in_transit"
	InternationalDelivered        InternationalFulfillmentStatus = "delivered"
	InternationalException        InternationalFulfillmentStatus = "exception"
	InternationalReturnReview     InternationalFulfillmentStatus = "return_review"
)

// CanTransition is deliberately strict. Customer delivery status and seller
// payout status are separate concerns; verifying handover is the only event
// that makes the seller purchase-price payment eligible.
func CanTransitionInternationalFulfillment(from, to InternationalFulfillmentStatus) bool {
	if from == "" {
		from = InternationalAwaitingHandover
	}
	switch from {
	case InternationalAwaitingHandover:
		return to == InternationalHandoverVerified || to == InternationalException
	case InternationalHandoverVerified:
		return to == InternationalInTransit || to == InternationalException
	case InternationalInTransit:
		return to == InternationalDelivered || to == InternationalException || to == InternationalReturnReview
	case InternationalDelivered:
		return to == InternationalReturnReview
	case InternationalException:
		return to == InternationalAwaitingHandover || to == InternationalInTransit
	case InternationalReturnReview:
		return false
	default:
		return false
	}
}

func ValidateFulfillmentTransition(from, to string) error {
	fromStatus := InternationalFulfillmentStatus(strings.TrimSpace(from))
	toStatus := InternationalFulfillmentStatus(strings.TrimSpace(to))
	if !CanTransitionInternationalFulfillment(fromStatus, toStatus) {
		return ErrInvalidFulfillmentTransition
	}
	return nil
}

type RetailPriceInputs struct {
	ExportPurchaseMinor int64
	ExportCurrency      string
	FXRate              ExchangeRate
	RetailCurrency      string
	PaymentFeeBPS       int64
	ShippingMinor       int64
	DutyMinor           int64
	TaxMinor            int64
	BrokerageMinor      int64
	FulfillmentMinor    int64
	RiskReserveMinor    int64
}

type InternationalListing struct {
	UpdatedAt                   time.Time        `json:"-"`
	ProductID                   int64            `json:"product_id"`
	ProductName                 string           `json:"product_name,omitempty"`
	SellerName                  string           `json:"seller_name,omitempty"`
	CountryCode                 string           `json:"country_code"`
	Status                      string           `json:"status"`
	ExportPurchaseMinor         int64            `json:"export_purchase_price_minor"`
	ExportCurrency              string           `json:"export_currency"`
	RetailPriceMinor            int64            `json:"retail_price_minor"`
	RetailCurrency              string           `json:"retail_currency"`
	HSCode                      string           `json:"hs_code,omitempty"`
	OriginCountry               string           `json:"origin_country"`
	Materials                   string           `json:"materials,omitempty"`
	CustomsDescription          string           `json:"customs_description,omitempty"`
	Dimensions                  map[string]int64 `json:"dimensions,omitempty"`
	RestrictedItem              bool             `json:"restricted_item"`
	RestrictionReason           string           `json:"restriction_reason,omitempty"`
	DeliveryPromiseDays         int              `json:"delivery_promise_days"`
	RejectionReason             string           `json:"rejection_reason,omitempty"`
	RecommendedRetailPriceMinor int64            `json:"recommended_retail_price_minor,omitempty"`
	RecommendationComponents    map[string]int64 `json:"recommendation_components,omitempty"`
	RecommendationUpdatedAt     time.Time        `json:"recommendation_updated_at,omitempty"`
}

type InternationalListingInput struct {
	ExportPurchaseMinor int64            `json:"export_purchase_price_minor"`
	ExportCurrency      string           `json:"export_currency"`
	RetailPriceMinor    int64            `json:"retail_price_minor"`
	RetailCurrency      string           `json:"retail_currency"`
	HSCode              string           `json:"hs_code"`
	OriginCountry       string           `json:"origin_country"`
	Materials           string           `json:"materials"`
	CustomsDescription  string           `json:"customs_description"`
	Dimensions          map[string]int64 `json:"dimensions"`
	RestrictedItem      bool             `json:"restricted_item"`
	RestrictionReason   string           `json:"restriction_reason"`
	DeliveryPromiseDays int              `json:"delivery_promise_days"`
}

type InternationalFulfillmentUpdate struct {
	OrderNumber     string `json:"order_number"`
	SellerID        int64  `json:"seller_id"`
	Status          string `json:"status"`
	Carrier         string `json:"carrier"`
	TrackingNumber  string `json:"tracking_number"`
	ExceptionReason string `json:"exception_reason"`
}

func (u InternationalFulfillmentUpdate) Validate() error {
	if strings.TrimSpace(u.OrderNumber) == "" || u.SellerID <= 0 {
		return errors.New("international fulfilment order and seller are required")
	}
	if err := ValidateFulfillmentTransition("", u.Status); err != nil {
		// The repository validates against the persisted current state. This
		// check only rejects unknown target statuses before a database round trip.
		valid := map[InternationalFulfillmentStatus]bool{InternationalHandoverVerified: true, InternationalInTransit: true, InternationalDelivered: true, InternationalException: true, InternationalReturnReview: true, InternationalAwaitingHandover: true}
		if !valid[InternationalFulfillmentStatus(strings.TrimSpace(u.Status))] {
			return err
		}
	}
	if strings.EqualFold(strings.TrimSpace(u.Status), string(InternationalException)) && strings.TrimSpace(u.ExceptionReason) == "" {
		return errors.New("international exceptions require a reason")
	}
	if strings.EqualFold(strings.TrimSpace(u.Status), string(InternationalInTransit)) && (strings.TrimSpace(u.Carrier) == "" || strings.TrimSpace(u.TrackingNumber) == "") {
		return errors.New("in-transit fulfilment requires carrier and tracking number")
	}
	return nil
}

// RetailPriceRecommendationRequest contains only the cost inputs that are not
// server-owned. Export price, FX, and configured DDP values are loaded from the
// persisted listing/settings so a seller cannot smuggle a cheaper rate into a
// recommendation.
type RetailPriceRecommendationRequest struct {
	ShippingMinor    int64 `json:"shipping_minor"`
	PaymentFeeBPS    int64 `json:"payment_fee_bps"`
	FulfillmentMinor int64 `json:"fulfillment_minor"`
	RiskReserveMinor int64 `json:"risk_reserve_minor"`
}

func (r RetailPriceRecommendationRequest) Validate() error {
	for _, value := range []int64{r.ShippingMinor, r.PaymentFeeBPS, r.FulfillmentMinor, r.RiskReserveMinor} {
		if value < 0 {
			return errors.New("retail price recommendation inputs cannot be negative")
		}
	}
	if r.PaymentFeeBPS >= 10000 {
		return errors.New("payment fee basis points must be below 10000")
	}
	return nil
}

// InternationalCommerceSettings are the locally reviewable controls for the
// first US launch. Monetary components use the configured payment currency's
// minor unit; live tax/duty providers may replace these reviewed local values
// before production checkout is enabled.
type InternationalCommerceSettings struct {
	USEnabled                bool      `json:"us_enabled"`
	EmergencyDisabled        bool      `json:"emergency_disabled"`
	PaymentProvider          string    `json:"payment_provider"`
	FXSource                 string    `json:"fx_source"`
	FXRateMicros             int64     `json:"fx_rate_micros"`
	DDPCurrency              string    `json:"ddp_currency"`
	DDPProvider              string    `json:"ddp_provider"`
	DDPGuaranteed            bool      `json:"ddp_guaranteed"`
	SellerSettlementCurrency string    `json:"seller_settlement_currency"`
	DutyMinor                int64     `json:"duty_minor"`
	TaxMinor                 int64     `json:"tax_minor"`
	BrokerageMinor           int64     `json:"brokerage_minor"`
	UpdatedBy                int64     `json:"updated_by,omitempty"`
	UpdatedAt                time.Time `json:"updated_at,omitempty"`
}

func DefaultInternationalCommerceSettings() InternationalCommerceSettings {
	return InternationalCommerceSettings{
		USEnabled: true, PaymentProvider: "paypal", FXSource: "open_exchange_rates",
		FXRateMicros: 83_000_000, DDPCurrency: "USD", DDPProvider: "zonos", DDPGuaranteed: true,
		SellerSettlementCurrency: "INR",
	}
}

func (s InternationalCommerceSettings) Validate() error {
	if !strings.EqualFold(strings.TrimSpace(s.PaymentProvider), "paypal") && !strings.EqualFold(strings.TrimSpace(s.PaymentProvider), "razorpay") {
		return errors.New("unsupported international payment provider")
	}
	if strings.TrimSpace(s.FXSource) == "" || s.FXRateMicros < 0 || s.FXRateMicros > 1_000_000_000 {
		return errors.New("invalid international FX settings")
	}
	if !strings.EqualFold(strings.TrimSpace(s.DDPCurrency), "USD") {
		return errors.New("international DDP currency must be USD")
	}
	if !strings.EqualFold(strings.TrimSpace(s.DDPProvider), "zonos") || !s.DDPGuaranteed {
		return errors.New("international checkout requires guaranteed Zonos DDP")
	}
	if !strings.EqualFold(strings.TrimSpace(s.SellerSettlementCurrency), "INR") {
		return errors.New("international seller settlement currency must be INR")
	}
	if s.DutyMinor < 0 || s.TaxMinor < 0 || s.BrokerageMinor < 0 || s.DutyMinor > 100_000_000 || s.TaxMinor > 100_000_000 || s.BrokerageMinor > 100_000_000 {
		return errors.New("invalid DDP component")
	}
	return nil
}

// ValidateInternationalListingInput keeps export metadata usable by customs,
// carriers and customer-facing delivery promises. Dimensions are integer
// millimetres/grams supplied by the seller and remain auditable JSON data.
func ValidateInternationalListingInput(input InternationalListingInput) error {
	if input.ExportPurchaseMinor <= 0 || input.RetailPriceMinor <= 0 || strings.ToUpper(strings.TrimSpace(input.ExportCurrency)) != "INR" || strings.ToUpper(strings.TrimSpace(input.RetailCurrency)) != "USD" || strings.ToUpper(strings.TrimSpace(input.OriginCountry)) != "IN" {
		return errors.New("international prices and currencies are invalid")
	}
	if strings.TrimSpace(input.HSCode) == "" || len(input.HSCode) > 32 || strings.TrimSpace(input.Materials) == "" || len(input.Materials) > 2000 || strings.TrimSpace(input.CustomsDescription) == "" || len(input.CustomsDescription) > 500 {
		return errors.New("customs metadata is incomplete")
	}
	if input.DeliveryPromiseDays < 1 || input.DeliveryPromiseDays > 365 {
		return errors.New("delivery promise must be between 1 and 365 days")
	}
	if input.RestrictedItem && strings.TrimSpace(input.RestrictionReason) == "" {
		return errors.New("restricted items require a restriction reason")
	}
	if len(input.RestrictionReason) > 500 {
		return errors.New("restriction reason is too long")
	}
	for key, value := range input.Dimensions {
		if key != "length_mm" && key != "width_mm" && key != "height_mm" && key != "weight_g" {
			return errors.New("unsupported dimension key")
		}
		if value <= 0 || value > 1_000_000 {
			return errors.New("dimensions must be positive and bounded")
		}
	}
	for _, key := range []string{"length_mm", "width_mm", "height_mm", "weight_g"} {
		if input.Dimensions[key] <= 0 {
			return errors.New("all dimensions are required")
		}
	}
	return nil
}

// RecommendRetailPrice converts the seller-approved export purchase price and
// adds every known international cost. Payment fees are grossed up so the
// recommendation still covers the fee charged on the retail total.
func RecommendRetailPrice(in RetailPriceInputs) (int64, error) {
	if in.ExportPurchaseMinor < 0 || in.PaymentFeeBPS < 0 || in.PaymentFeeBPS >= 10000 {
		return 0, errors.New("retail price inputs are invalid")
	}
	base, err := ConvertMinorUnits(in.ExportPurchaseMinor, in.ExportCurrency, in.RetailCurrency, in.FXRate)
	if err != nil {
		return 0, err
	}
	costs := []int64{base, in.ShippingMinor, in.DutyMinor, in.TaxMinor, in.BrokerageMinor, in.FulfillmentMinor, in.RiskReserveMinor}
	var subtotal int64
	for _, value := range costs {
		if value < 0 || subtotal > int64(^uint64(0)>>1)-value {
			return 0, errors.New("retail price inputs overflow")
		}
		subtotal += value
	}
	// ceil(subtotal * 10000 / (10000-paymentFeeBPS)) keeps the fee itself
	// inside the recommendation without floating point arithmetic.
	denominator := int64(10000 - in.PaymentFeeBPS)
	numerator := subtotal * 10000
	if subtotal != 0 && numerator/subtotal != 10000 {
		return 0, errors.New("retail price inputs overflow")
	}
	return (numerator + denominator - 1) / denominator, nil
}
