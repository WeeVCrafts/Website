package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

func TestInternationalListingReviewAndHandoverOperations(t *testing.T) {
	pool := openIntegrationPool(t)
	f := newCommerceFixture(t, pool, 1, 10)
	ctx := context.Background()
	var adminID, superAdminID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users(email,display_name,status) VALUES('international-admin@example.invalid','International Admin','active') RETURNING id`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users(email,display_name,status) VALUES('international-super@example.invalid','International Super Admin','active') RETURNING id`).Scan(&superAdminID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO user_roles(user_id,role_slug) VALUES($1,'admin'),($2,'super_admin'),($3,'seller')`, adminID, superAdminID, f.ownerID); err != nil {
		t.Fatal(err)
	}
	repository := NewCommerceRepository(pool)
	listing, err := repository.SaveInternationalListing(ctx, f.ownerID, f.productID, domaincommerce.InternationalListingInput{ExportPurchaseMinor: 700, ExportCurrency: "INR", RetailPriceMinor: 900, RetailCurrency: "USD", HSCode: "6211", OriginCountry: "IN", Materials: "cotton", CustomsDescription: "Handwoven textile", Dimensions: map[string]int64{"length_mm": 300, "width_mm": 200, "height_mm": 40, "weight_g": 500}, DeliveryPromiseDays: 14})
	if err != nil || listing.Status != "pending_review" {
		t.Fatalf("save listing=%+v err=%v", listing, err)
	}
	recommendation, err := repository.RecommendInternationalRetailPrice(ctx, f.ownerID, f.productID, domaincommerce.RetailPriceRecommendationRequest{ShippingMinor: 1200, PaymentFeeBPS: 300, FulfillmentMinor: 200, RiskReserveMinor: 100})
	if err != nil || recommendation.RecommendedRetailPriceMinor <= 0 || recommendation.RecommendationComponents["shipping_minor"] != 1200 {
		t.Fatalf("recommendation=%+v err=%v", recommendation, err)
	}
	var persisted int64
	if err := pool.QueryRow(ctx, `SELECT recommended_retail_price_minor FROM international_product_listings WHERE product_id=$1 AND country_code='US'`, f.productID).Scan(&persisted); err != nil || persisted != recommendation.RecommendedRetailPriceMinor {
		t.Fatalf("persisted recommendation=%d want=%d err=%v", persisted, recommendation.RecommendedRetailPriceMinor, err)
	}
	if err := repository.ReviewInternationalListing(ctx, adminID, f.productID, "approved", "admin cannot approve US listing"); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("admin review should be rejected: %v", err)
	}
	if err := repository.ReviewInternationalListing(ctx, superAdminID, f.productID, "approved", "US export metadata verified"); err != nil {
		t.Fatal(err)
	}
	listings, err := repository.ListInternationalListings(ctx, superAdminID, "approved")
	if err != nil || len(listings) != 1 || listings[0].ProductID != f.productID {
		t.Fatalf("approved listings=%+v err=%v", listings, err)
	}
	version := listings[0].UpdatedAt
	if version.IsZero() {
		t.Fatal("missing listing version")
	}
	if err := repository.ReviewInternationalPrice(ctx, superAdminID, f.productID, "approved", "adjusted USD", 4250, version); err != nil {
		t.Fatal(err)
	}
	if err := repository.ReviewInternationalPrice(ctx, superAdminID, f.productID, "approved", "stale", 100, version); !errors.Is(err, domaincommerce.ErrInternationalListingUnavailable) {
		t.Fatalf("stale update: %v", err)
	}
	updated, err := repository.ListInternationalListingsForProduct(ctx, f.ownerID, "approved", f.productID)
	if err != nil || len(updated) != 1 || updated[0].RetailPriceMinor != 4250 || updated[0].ExportPurchaseMinor != 700 {
		t.Fatalf("reviewed price or seller terms changed: %+v %v", updated, err)
	}

}

func TestInternationalCommerceSettingsAreSuperAdminControlledAndAudited(t *testing.T) {
	pool := openIntegrationPool(t)
	f := newCommerceFixture(t, pool, 1, 10)
	ctx := context.Background()
	var adminID, superAdminID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users(email,display_name,status) VALUES('controls-admin@example.invalid','Controls Admin','active') RETURNING id`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users(email,display_name,status) VALUES('controls-super@example.invalid','Controls Super Admin','active') RETURNING id`).Scan(&superAdminID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO user_roles(user_id,role_slug) VALUES($1,'admin'),($2,'super_admin')`, adminID, superAdminID); err != nil {
		t.Fatal(err)
	}
	repository := NewCommerceRepository(pool)
	defaults, err := repository.GetInternationalCommerceSettings(ctx)
	if err != nil || defaults.PaymentProvider != "paypal" || defaults.FXSource != "open_exchange_rates" || defaults.DDPCurrency != "USD" || defaults.DDPProvider != "zonos" || !defaults.DDPGuaranteed || defaults.SellerSettlementCurrency != "INR" {
		t.Fatalf("default settings=%+v err=%v", defaults, err)
	}
	changed := defaults
	changed.EmergencyDisabled = true
	changed.FXSource = "qa-reviewed"
	changed.FXRateMicros = 82000000
	changed.DutyMinor, changed.TaxMinor, changed.BrokerageMinor = 350, 125, 75
	if err := repository.SaveInternationalCommerceSettings(ctx, adminID, changed); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("admin settings save should be rejected: %v", err)
	}
	if err := repository.SaveInternationalCommerceSettings(ctx, superAdminID, changed); err != nil {
		t.Fatal(err)
	}
	got, err := repository.GetInternationalCommerceSettings(ctx)
	if err != nil || !got.EmergencyDisabled || got.FXRateMicros != 82000000 || got.DutyMinor != 350 || got.TaxMinor != 125 || got.BrokerageMinor != 75 || got.UpdatedBy != superAdminID {
		t.Fatalf("saved settings=%+v err=%v", got, err)
	}
	repository.SetInternationalPaymentProvider("paypal")
	repository.SetInternationalCheckoutReady(true)
	if _, err := repository.QuoteOrderForDelivery(domaincommerce.WithDeliveryCountry(ctx, "US"), f.userIDs[0], f.cartIDs[0], "", "10001"); !errors.Is(err, domaincommerce.ErrInternationalCheckoutUnavailable) {
		t.Fatalf("emergency-disabled US quote error=%v", err)
	}
	changed.EmergencyDisabled = false
	if err := repository.SaveInternationalCommerceSettings(ctx, superAdminID, changed); err != nil {
		t.Fatal(err)
	}
	var auditCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_logs WHERE action='international_settings.updated' AND actor_id=$1`, fmt.Sprint(superAdminID)).Scan(&auditCount); err != nil || auditCount != 2 {
		t.Fatalf("settings audit count=%d err=%v", auditCount, err)
	}
	_ = f
}
