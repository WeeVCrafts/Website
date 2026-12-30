package commerce

import (
	"context"
	"errors"
	"strings"
	"time"
)

var ErrUnsupportedDeliveryCountry = errors.New("unsupported delivery country")

// NormalizeDeliveryCountry applies an explicit customer choice first, then a
// low-trust inferred country (for example Cloudflare's CF-IPCountry header).
// Empty input defaults to India; any non-empty unsupported code fails closed.
func NormalizeDeliveryCountry(requested, inferred string) (string, error) {
	country := strings.ToUpper(strings.TrimSpace(requested))
	if country == "" {
		country = strings.ToUpper(strings.TrimSpace(inferred))
	}
	if country == "" {
		return "IN", nil
	}
	if country != "IN" && country != "US" {
		return "", ErrUnsupportedDeliveryCountry
	}
	return country, nil
}

type ShipmentParcel struct {
	Contents      []string `json:"contents"`
	ShippingCents int64    `json:"shipping_cents"`
	TransitDays   int      `json:"transit_days,omitempty"`
	Arrival       string   `json:"arrival,omitempty"`
}

type CheckoutShipmentEstimate struct {
	Upgrade              *CheckoutDeliveryOption `json:"alternative,omitempty"`
	Expedited            bool                    `json:"expedited,omitempty"`
	Maker                string                  `json:"maker,omitempty"`
	Details              []ShipmentParcel        `json:"parcels,omitempty"`
	VariantID            int64                   `json:"variant_id"`
	ShippingCents        int64                   `json:"shipping_cents"`
	TransitDays          int                     `json:"transit_days,omitempty"`
	Parcels              int                     `json:"parcel_count,omitempty"`
	IncludedWithVariant  int64                   `json:"included_with_variant_id,omitempty"`
	ShippingSavingsCents int64                   `json:"shipping_savings_cents,omitempty"`
}

type CheckoutDeliveryOption struct {
	Speed         string `json:"speed"`
	ShippingCents int64  `json:"shipping_cents"`
	TransitDays   int    `json:"transit_days,omitempty"`
}

type CheckoutDelivery struct {
	ReadyToShipBy    string                     `json:"ready_to_ship_by,omitempty"`
	State            string                     `json:"delivery_state,omitempty"`
	TransitDays      int                        `json:"delivery_transit_days,omitempty"`
	Shipments        []CheckoutShipmentEstimate `json:"delivery_shipments,omitempty"`
	Options          []CheckoutDeliveryOption   `json:"delivery_options,omitempty"`
	PlanKey          string                     `json:"delivery_plan_key,omitempty"`
	EstimatedArrival string                     `json:"estimated_arrival,omitempty"`
}

// ShippingSupport is retained as a compatibility boundary for older callers.
// Customer checkout pays the quoted delivery amount by default. Super Admin
// promotions are represented by the coupon/promotion path, so this baseline
// function intentionally contributes no platform-funded subsidy.
func ShippingSupport(netMerchandise, standardFreight int64) int64 {
	return 0
}

type CheckoutQuote struct {
	DestinationCountry   string        `json:"destination_country,omitempty"`
	Currency             string        `json:"currency"`
	DDP                  *DDPBreakdown `json:"ddp,omitempty"`
	ShippingSupportCents int64         `json:"shipping_support_cents"`
	CartItemsKey         string        `json:"cart_items_key,omitempty"`
	CheckoutDelivery
	ShippingPending      bool  `json:"shipping_pending,omitempty"`
	CreditAvailableCents int64 `json:"credit_available_cents"`
	CreditCents          int64 `json:"credit_cents"`
	CashDueCents         int64 `json:"cash_due_cents"`
	PolicyRevision       int64 `json:"policy_revision"`
	CartID               int64 `json:"cart_id"`
	SubtotalCents        int64 `json:"subtotal_cents"`
	ShippingCents        int64 `json:"shipping_cents"`
	DiscountCents        int64 `json:"discount_cents"`
	TotalCents           int64 `json:"total_cents"`
	ItemCount            int   `json:"item_count"`
	Available            bool  `json:"available"`
}

type deliveryCountryKey struct{}

func WithDeliveryCountry(ctx context.Context, country string) context.Context {
	country = strings.ToUpper(strings.TrimSpace(country))
	if country == "" {
		country = "IN"
	}
	return context.WithValue(ctx, deliveryCountryKey{}, country)
}

func DeliveryCountry(ctx context.Context) string {
	country, _ := ctx.Value(deliveryCountryKey{}).(string)
	if country == "" {
		return "IN"
	}
	return country
}

func CheckoutShipping(subtotal int64) int64 {
	if subtotal > 0 && subtotal < 150000 {
		return 9900
	}
	return 0
}

type expectedCartItemsKey struct{}

func WithExpectedCartItems(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, expectedCartItemsKey{}, key)
}

func ExpectedCartItems(ctx context.Context) string {
	key, _ := ctx.Value(expectedCartItemsKey{}).(string)
	return key
}

type expectedShippingKey struct{}

func WithExpectedShipping(ctx context.Context, cents int64) context.Context {
	return context.WithValue(ctx, expectedShippingKey{}, cents)
}

func ExpectedShipping(ctx context.Context) (int64, bool) {
	cents, ok := ctx.Value(expectedShippingKey{}).(int64)
	return cents, ok
}

type deliverySelectionKey struct{}

func WithDeliverySelection(ctx context.Context, speed, plan string) context.Context {
	return context.WithValue(ctx, deliverySelectionKey{}, [2]string{speed, plan})
}

func DeliverySpeed(ctx context.Context) string {
	selection, _ := ctx.Value(deliverySelectionKey{}).([2]string)
	if selection[0] == "faster" {
		return "faster"
	}
	return "standard"
}

func ExpectedDeliveryPlan(ctx context.Context) string {
	selection, _ := ctx.Value(deliverySelectionKey{}).([2]string)
	return selection[1]
}

type deliveryByKey struct{}

func WithDeliveryBy(ctx context.Context, date string) context.Context {
	if date == "" {
		return ctx
	}
	return context.WithValue(ctx, deliveryByKey{}, date)
}

func DeliveryBy(ctx context.Context) string {
	date, _ := ctx.Value(deliveryByKey{}).(string)
	return date
}

func ValidDeliveryBy(date string) bool {
	if date == "" {
		return true
	}
	parsed, err := time.Parse(time.DateOnly, date)
	return err == nil && parsed.Format(time.DateOnly) == date
}

// ExpeditedMakers identifies shipments by their representative cart variant.
// IDs must match offers recomputed for this cart, PIN and current rates.
type expeditedMakersKey struct{}

func WithExpeditedMakers(ctx context.Context, value string) context.Context {
	return context.WithValue(ctx, expeditedMakersKey{}, value)
}
func ExpeditedMakers(ctx context.Context) string {
	value, _ := ctx.Value(expeditedMakersKey{}).(string)
	return value
}
