package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	domain "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/domain/packaging"
	"github.com/wecratfs/commerce/internal/ports"
)

type packingRates func(string, ports.Parcel) []ports.CourierOption

func (f packingRates) DeliveryAvailable(context.Context, string, string, ports.Parcel) (bool, error) {
	return true, nil
}

func (f packingRates) DeliveryRate(_ context.Context, origin, _ string, p ports.Parcel) (ports.CourierOption, error) {
	options := f(origin, p)
	if len(options) == 0 {
		return ports.CourierOption{}, ports.ErrDeliveryUnavailable
	}
	return options[0], nil
}

func (f packingRates) DeliveryRates(_ context.Context, origin, _ string, p ports.Parcel) ([]ports.CourierOption, error) {
	return f(origin, p), nil
}

func samplePackingItem(variant int64, separate bool) packaging.Item {
	return packaging.Item{Variant: variant, Product: packaging.Size{L: 80, W: 80, H: 80},
		Wrapped: packaging.Size{L: 100, W: 100, H: 100}, Weight: 75, WrappedWeight: 100, Separate: separate}
}

func sampleCarton(units int) packaging.Carton {
	return packaging.Carton{ID: int64(units), Name: fmt.Sprintf("%d-piece carton", units),
		Inside: packaging.Size{L: 100 * units, W: 101, H: 101}, Outside: packaging.Size{L: 100*units + 10, W: 110, H: 110},
		Tare: 50, MaxGross: 2000}
}

func TestWholePlanRatesAndFasterDelivery(t *testing.T) {
	provider := packingRates(func(pin string, p ports.Parcel) []ports.CourierOption {
		rate := map[int]int64{11: 5000, 21: 6500, 31: 17000}[p.LengthCM]
		if pin == "500079" {
			rate = 10500
		}
		return []ports.CourierOption{{ID: 1, RateCents: rate, EstimatedDays: "5"}, {ID: 2, RateCents: rate + 1200, EstimatedDays: "2"}}
	})
	repo := &CommerceRepository{}
	repo.ConfigureCheckoutDelivery(provider, map[int64]DeliveryProfile{
		1: {PostalCode: "110030", PickupLocation: "Maker One"},
		2: {PostalCode: "500079", PickupLocation: "Maker Two"},
	}, "live")
	wrap, _ := json.Marshal(samplePackingItem(41, false))
	cartons, _ := json.Marshal([]packaging.Carton{sampleCarton(1), sampleCarton(2), sampleCarton(3)})
	lines := []deliveryLine{{variant: 41, seller: 1, quantity: 4, wrapped: string(wrap), cartons: string(cartons)},
		{variant: 90, seller: 2, quantity: 1, parcel: ports.Parcel{WeightGrams: 350, LengthCM: 11, WidthCM: 11, HeightCM: 11}}}
	standard, faster, err := repo.delivery.checkOptions(t.Context(), lines, "411001")
	if err != nil {
		t.Fatal(err)
	}
	if len(standard) != 2 || len(standard[0].packages) != 2 || standard[0].rate.RateCents != 13000 ||
		standard[1].rate.RateCents != 10500 || standard[0].days != 5 {
		t.Fatalf("wrong standard checkout %+v", standard)
	}
	if total, err := checkoutDeliveryCharge(faster); err != nil || total != 27100 || summarizeCheckoutDelivery(faster).TransitDays != 2 {
		t.Fatalf("wrong faster checkout %+v total=%d err=%v", faster, total, err)
	}
	if checkoutPlanFingerprint(standard) == checkoutPlanFingerprint(faster) {
		t.Fatal("different couriers produced the same quote fingerprint")
	}
}

func TestPackingKeepsSameSellerPickupsSeparate(t *testing.T) {
	provider := packingRates(func(_ string, p ports.Parcel) []ports.CourierOption {
		return []ports.CourierOption{{ID: 2, RateCents: 5000, EstimatedDays: "3"}}
	})
	repo := &CommerceRepository{}
	repo.ConfigureCheckoutDelivery(provider, nil, "live")
	parcel := ports.Parcel{WeightGrams: 500, LengthCM: 11, WidthCM: 11, HeightCM: 11}
	wrapped, _ := json.Marshal(samplePackingItem(2, false))
	lines := []deliveryLine{
		{seller: 1, variant: 1, quantity: 1, parcel: parcel, verifiedPickup: "110030", pickupLocation: "Depot A"},
		{seller: 1, variant: 2, quantity: 1, parcel: parcel, verifiedPickup: "110030", pickupLocation: "Depot B", explicitPickup: "Depot B", wrapped: string(wrapped)},
	}
	result, err := repo.checkCheckoutDelivery(t.Context(), lines, "411001")
	if err != nil || len(result) != 1 || len(result[0].packages) != 2 || result[0].rate.RateCents != 10000 ||
		result[0].packages[0].Pickup != "Depot A" || result[0].packages[1].Pickup != "Depot B" {
		t.Fatalf("pickups lost or charges combined incorrectly: %+v err=%v", result, err)
	}
	lines[1].verifiedPickup = ""
	if _, err := repo.checkCheckoutDelivery(t.Context(), lines, "411001"); !errors.Is(err, ports.ErrShippingUnavailable) {
		t.Fatalf("unverified assigned pickup should block rate: %v", err)
	}
}

func TestCheckoutUsesVerifiedAlternatePickupForAssignedVariant(t *testing.T) {
	x := newMarketplaceFixture(t)
	ctx := t.Context()
	other := newCommerceFixture(t, x.pool, 0, 5)
	otherProduct := other.productID
	if _, err := x.pool.Exec(ctx, `UPDATE products SET seller_id=$1 WHERE id=$2`, x.seller, otherProduct); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `UPDATE product_variants SET shipping_weight_g=500,shipping_length_cm=12,shipping_width_cm=11,shipping_height_cm=9 WHERE id IN ($1,$2)`, x.f.variantID, other.variantID); err != nil {
		t.Fatal(err)
	}
	if err := x.repo.SaveAdditionalPackingPickup(ctx, x.f.ownerID, x.seller, "Second verified depot", "110030", "Fixture approval"); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("seller verified an origin without company permission: %v", err)
	}
	if err := x.repo.SaveAdditionalPackingPickup(ctx, x.admin, x.seller, "Second verified depot", "110030", "Fixture approval"); err != nil {
		t.Fatal(err)
	}
	item := samplePackingItem(other.variantID, false)
	item.Pickup = "Second verified depot"
	if err := x.repo.SaveVariantPackaging(ctx, x.f.ownerID, item); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `INSERT INTO cart_items(cart_id,variant_id,quantity) VALUES($1,$2,1)`, x.f.cartIDs[1], other.variantID); err != nil {
		t.Fatal(err)
	}
	x.commerce.ConfigureCheckoutDelivery(packingRates(func(pin string, p ports.Parcel) []ports.CourierOption {
		if pin != "110030" || p.WeightGrams != 500 {
			return nil
		}
		return []ports.CourierOption{{ID: 8, RateCents: 8500, EstimatedDays: "3"}}
	}), nil, "live")
	lines, groups, err := x.commerce.planCheckoutDelivery(ctx, x.f.userIDs[1], x.f.cartIDs[1], "411001")
	if err != nil || len(lines) != 2 || len(groups) != 1 || len(groups[0].packages) != 2 || groups[0].rate.RateCents != 17000 {
		t.Fatalf("lines=%d group=%+v err=%v", len(lines), groups, err)
	}
	if groups[0].packages[0].Pickup != "Fixture Depot" || groups[0].packages[1].Pickup != "Second verified depot" {
		t.Fatalf("checkout lost the verified origins: %+v", groups[0].packages)
	}
}

func TestAutomaticPackingReservesAndConfirmsOnce(t *testing.T) {
	x := newMarketplaceFixture(t)
	ctx := t.Context()
	available := 2
	box := sampleCarton(1)
	box.Available = &available
	if err := x.repo.SaveSellerCarton(ctx, x.f.ownerID, box); err != nil {
		t.Fatal(err)
	}
	if err := x.repo.SaveVariantPackaging(ctx, x.f.ownerID, samplePackingItem(x.f.variantID, true)); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `UPDATE cart_items SET quantity=2 WHERE cart_id=$1;
	`, x.f.cartIDs[1]); err != nil {
		t.Fatal(err)
	}
	provider := packingRates(func(_ string, p ports.Parcel) []ports.CourierOption {
		if p.LengthCM != 11 || p.WeightGrams != 150 {
			return nil
		}
		return []ports.CourierOption{{ID: 8, Name: "Local test courier", RateCents: 6500, EstimatedDays: "4"}}
	})
	x.commerce.ConfigureCheckoutDelivery(provider, nil, "live")
	user, cart := x.f.userIDs[1], x.f.cartIDs[1]
	address := domain.AddressInput{RecipientName: "Parcel fixture", Phone: "9000000000", Line1: "Test lane", City: "Pune", State: "MH", PostalCode: "411001", CountryCode: "IN"}
	quote, err := x.commerce.QuoteOrderForDelivery(ctx, user, cart, "", address.PostalCode)
	if err != nil || quote.ShippingCents != 13000 || len(quote.Shipments) != 1 || quote.Shipments[0].Parcels != 2 {
		t.Fatalf("quote=%+v err=%v", quote, err)
	}
	if _, err := x.commerce.CreateQuotedOrder(domain.WithDeliverySelection(ctx, "standard", "wrong"), user, cart, "wrong-carton-quote", address, "", quote.TotalCents); !errors.Is(err, ports.ErrQuoteChanged) {
		t.Fatalf("stale quote result %v", err)
	}
	x.order, err = x.commerce.CreateQuotedOrder(domain.WithDeliverySelection(ctx, "standard", quote.PlanKey), user, cart, "automatic-carton-order", address, "", quote.TotalCents)
	if err != nil {
		t.Fatal(err)
	}
	var reservations int
	if err := x.pool.QueryRow(ctx, `SELECT COALESCE(sum(quantity),0) FROM checkout_carton_reservations WHERE order_id=$1`, x.order.ID).Scan(&reservations); err != nil || reservations != 2 {
		t.Fatalf("reservations=%d err=%v", reservations, err)
	}
	command := x.command("confirm_packing_plan")
	command.QCEvidence = "Checked and weighed both parcels"
	if err := x.repo.Act(ctx, x.f.ownerID, command); !errors.Is(err, ports.ErrInvalidState) {
		t.Fatalf("unfunded act: %v", err)
	}
	funded := x
	funded.f.userIDs = []int64{user}
	funded.capture(t)
	revised := command
	revised.Quantity = 1
	revised.Parcel = ports.Parcel{WeightGrams: 155, LengthCM: 11, WidthCM: 11, HeightCM: 11}
	editRates := packingRates(func(_ string, p ports.Parcel) []ports.CourierOption {
		if p.WeightGrams == 155 {
			return []ports.CourierOption{{ID: 8, RateCents: 6200, EstimatedDays: "4"}}
		}
		return []ports.CourierOption{{ID: 8, RateCents: 6600, EstimatedDays: "4"}}
	})
	if err := x.repo.PreviewPackingMeasurement(ctx, x.f.ownerID, revised, editRates); err != nil {
		t.Fatal(err)
	}
	revised.WeightGrams = 190
	if err := x.repo.PreviewPackingMeasurement(ctx, x.f.ownerID, revised, editRates); !errors.Is(err, ports.ErrCheckoutCourierChanged) {
		t.Fatalf("higher rate preview: %v", err)
	}
	if err := x.repo.Act(ctx, x.f.ownerID, command); !errors.Is(err, ports.ErrQuoteChanged) {
		t.Fatalf("stale packing confirmation: %v", err)
	}
	reviewView, err := x.repo.View(ctx, x.f.ownerID, x.order.OrderNumber)
	if err != nil || len(reviewView.Sellers) != 1 || reviewView.Sellers[0].PackingReviews[1].RateCents != 6200 {
		t.Fatalf("revised review=%+v err=%v", reviewView.Sellers, err)
	}
	command.PackingReviewKey = reviewView.Sellers[0].PackingReviewKey
	if err := x.repo.Act(ctx, x.f.ownerID, command); err != nil {
		t.Fatal(err)
	}
	if err := x.repo.Act(ctx, x.f.ownerID, command); err != nil {
		t.Fatalf("repeated confirmation: %v", err)
	}
	var packages, jobs, stock int
	if err := x.pool.QueryRow(ctx, `SELECT count(*),count(DISTINCT j.id),(SELECT stock FROM seller_packaging_cartons WHERE seller_id=$2 AND active)
		FROM marketplace_packages p JOIN marketplace_jobs j ON j.kind='book_package' AND j.resource_id=p.id
		WHERE p.order_id=$1 AND p.checkout_rate_cents=6500 AND p.checkout_courier_id=8 AND p.checkout_transit_days=4`, x.order.ID, x.seller).Scan(&packages, &jobs, &stock); err != nil || packages != 2 || jobs != 2 || stock != 0 {
		t.Fatalf("packages=%d jobs=%d stock=%d err=%v", packages, jobs, stock, err)
	}
	view, err := x.repo.View(ctx, x.f.ownerID, x.order.OrderNumber)
	if err != nil || len(view.Sellers) != 1 || view.Sellers[0].Status != "ready_to_ship" || len(view.Sellers[0].PackingPlan) != 2 {
		t.Fatalf("view=%+v err=%v", view, err)
	}
	var parcelID, jobID int64
	if err := x.pool.QueryRow(ctx, `SELECT p.id,j.id FROM marketplace_packages p JOIN marketplace_jobs j ON j.resource_id=p.id AND j.kind='book_package' WHERE p.order_id=$1 ORDER BY p.id LIMIT 1`, x.order.ID).Scan(&parcelID, &jobID); err != nil {
		t.Fatal(err)
	}
	job, claimed, err := x.repo.ClaimJob(ctx, jobID)
	if err != nil || !claimed {
		t.Fatalf("claim=%t err=%v", claimed, err)
	}
	stale := job
	stale.Attempts = 8
	if err := x.repo.FinishJob(ctx, stale, errors.New("stale booking failure")); err != nil {
		t.Fatal(err)
	}
	var status string
	var staleCases int
	if err := x.pool.QueryRow(ctx, `SELECT status, (SELECT count(*) FROM marketplace_cases WHERE package_id=$2)
		FROM marketplace_jobs WHERE id=$1`, job.ID, parcelID).Scan(&status, &staleCases); err != nil || status != "running" || staleCases != 0 {
		t.Fatalf("stale failure changed status=%q or created %d cases: %v", status, staleCases, err)
	}
	if err := x.repo.FinishJob(ctx, job, ports.ErrCheckoutCourierChanged); err != nil {
		t.Fatal(err)
	}
	var open int
	if err := x.pool.QueryRow(ctx, `SELECT count(*) FROM marketplace_cases c JOIN notifications n ON n.source_key='mp-case:'||c.id WHERE c.package_id=$1 AND c.status='open' AND n.user_id=$2`, parcelID, x.admin).Scan(&open); err != nil || open != 1 {
		t.Fatalf("admin alerts=%d err=%v", open, err)
	}
	if err := x.repo.QueueMaintenance(ctx); err != nil {
		t.Fatal(err)
	}
	other := view.Packages[1]
	first := view.Packages[0]
	for i, parcel := range []ports.MarketplacePackage{first, other} {
		saved, err := x.repo.ShippingOrder(ctx, parcel.ID)
		if err != nil {
			t.Fatal(err)
		}
		shipment := saved.Shipment
		if i == 0 && shipment.WeightGrams != 155 {
			t.Fatalf("booked weight=%d", shipment.WeightGrams)
		}
		shipment.ProviderOrderID = x.order.ID*100 + int64(i)
		shipment.ProviderShipmentID = shipment.ProviderOrderID
		shipment.ProviderStatus = "PICKUP SCHEDULED"
		shipment.AWB = fmt.Sprintf("FX-%d-%d", x.order.ID, i)
		shipment.PickupReference = shipment.AWB
		shipment.LabelURL = "https://example.invalid/label"
		shipment.RevalidatedFreightCents = 6200
		if err := x.repo.SavePackage(ctx, parcel.ID, shipment, ""); err != nil {
			t.Fatal(err)
		}
		if err := x.repo.SavePackage(ctx, parcel.ID, shipment, ""); err != nil {
			t.Fatal(err)
		}
		shipment.ProviderStatus = "DELIVERED"
		if err := x.repo.SavePackage(ctx, parcel.ID, shipment, ""); err != nil {
			t.Fatal(err)
		}
		var deliveredNotices int
		if err := x.pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id=$1 AND source_key='order:'||$2::bigint||':all-delivered'`, user, x.order.ID).Scan(&deliveredNotices); err != nil || deliveredNotices != i {
			t.Fatalf("whole-order confirmations=%d after parcel %d err=%v", deliveredNotices, i, err)
		}
	}
	var bookingEmail int64
	if err := x.pool.QueryRow(ctx, `SELECT id FROM notifications WHERE user_id=$1 AND event_type='package.booked_seller' AND marketplace_package_id=$2`, x.f.ownerID, first.ID).Scan(&bookingEmail); err != nil {
		t.Fatal(err)
	}
	email := &packingEmailRecorder{}
	if err := x.repo.SendNotificationEmail(ctx, bookingEmail, email, "http://127.0.0.1"); err != nil || email.last.Subject != "Courier pickup booked" || email.last.OrderNumber != x.order.OrderNumber || email.last.IdempotencyKey == "" {
		t.Fatalf("seller email snapshot=%+v err=%v", email.last, err)
	}
	if _, err := x.pool.Exec(ctx, `UPDATE payment_attempts SET updated_at=$2 WHERE order_id=$1`, x.order.ID, time.Now().Add(-24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := x.repo.QueueMaintenance(ctx); err != nil {
		t.Fatal(err)
	}
	if err := x.repo.QueueMaintenance(ctx); err != nil {
		t.Fatal(err)
	}
	var digest int
	if err := x.pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id=$1 AND event_type='fulfillment.daily_digest'`, x.admin).Scan(&digest); err != nil || digest != 1 {
		t.Fatalf("super admin digest=%d err=%v", digest, err)
	}
	t.Cleanup(func() {
		_, _ = x.pool.Exec(context.Background(), `DELETE FROM checkout_carton_reservations WHERE order_id=$1`, x.order.ID)
	})
}

type packingEmailRecorder struct{ last ports.EmailMessage }

func (r *packingEmailRecorder) Send(_ context.Context, message ports.EmailMessage) error {
	r.last = message
	return nil
}
