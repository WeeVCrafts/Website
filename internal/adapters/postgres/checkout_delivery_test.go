package postgres

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/wecratfs/commerce/internal/adapters/shiprocket"
	domain "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

type checkoutProvider struct {
	calls    int
	result   bool
	err      error
	expected ports.Parcel
}

type pricedCheckoutProvider struct {
	checkoutProvider
	rate int64
}

func (p *pricedCheckoutProvider) DeliveryRate(ctx context.Context, origin, destination string, parcel ports.Parcel) (ports.CourierOption, error) {
	available, err := p.DeliveryAvailable(ctx, origin, destination, parcel)
	if err == nil && !available {
		err = ports.ErrDeliveryUnavailable
	}
	return ports.CourierOption{ID: 6, RateCents: p.rate, EstimatedDays: "2"}, err
}

func TestLiveShiprocketCheckoutQuoteAndPlacementAgree(t *testing.T) {
	pool := openIntegrationPool(t)
	ctx := t.Context()
	fixture := newCommerceFixture(t, pool, 1, 2)
	var seller int64
	if err := pool.QueryRow(ctx, `INSERT INTO marketplace_shipping_profiles (seller_id,pickup_location,postal_code,verified)
		SELECT id,'Test Pickup','110030',true FROM sellers WHERE owner_user_id=$1 RETURNING seller_id`, fixture.ownerID).Scan(&seller); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM marketplace_shipping_profiles WHERE seller_id=$1`, seller)
	})
	parcel := ports.Parcel{WeightGrams: 500, LengthCM: 15, WidthCM: 12, HeightCM: 9}
	if _, err := pool.Exec(ctx, `UPDATE product_variants SET shipping_weight_g=500,shipping_length_cm=15,shipping_width_cm=12,shipping_height_cm=9 WHERE id=$1`, fixture.variantID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE products SET preparation_days=2 WHERE id=$1", fixture.productID); err != nil {
		t.Fatal(err)
	}
	provider := &pricedCheckoutProvider{checkoutProvider: checkoutProvider{expected: parcel, result: true}, rate: 6543}
	repo := NewCommerceRepository(pool)
	repo.ConfigureCheckoutDelivery(provider, nil, "live")
	user, cart := fixture.userIDs[0], fixture.cartIDs[0]
	address := domain.AddressInput{PostalCode: "411001", CountryCode: "IN"}
	pending, err := repo.QuoteOrder(ctx, user, cart, "")
	if err != nil || !pending.ShippingPending || pending.ShippingCents != 0 || provider.calls != 0 {
		t.Fatalf("pending=%+v calls=%d err=%v", pending, provider.calls, err)
	}
	quote, err := repo.QuoteOrderForDelivery(ctx, user, cart, "", address.PostalCode)
	if err != nil || quote.ShippingPending || quote.ShippingCents != 6543 || quote.TotalCents != 7483 || quote.ShippingSupportCents != 60 || quote.TransitDays != 2 || quote.ReadyToShipBy == "" {
		t.Fatalf("quote=%+v err=%v", quote, err)
	}
	if len(quote.Shipments) != 1 || quote.Shipments[0].VariantID != fixture.variantID || quote.Shipments[0].ShippingCents != 6543 || quote.Shipments[0].TransitDays != 2 {
		t.Fatalf("seller quote did not match checkout: %+v", quote.Shipments)
	}
	for route, cached := range repo.delivery.cache {
		cached.expires = time.Now().Add(-time.Second)
		repo.delivery.cache[route] = cached
	}
	provider.rate = 5041
	if _, err := repo.CreateQuotedOrder(domain.WithExpectedShipping(ctx, quote.ShippingCents), user, cart, "live-rate-test", address, "", quote.TotalCents); !errors.Is(err, ports.ErrQuoteChanged) {
		t.Fatalf("stale rate placement: %v", err)
	}
	provider.err = ports.ErrShippingUnavailable
	clear(repo.delivery.cache)
	if _, err := repo.QuoteOrderForDelivery(ctx, user, cart, "", address.PostalCode); !errors.Is(err, ports.ErrShippingUnavailable) {
		t.Fatalf("carrier outage quote: %v", err)
	}
	if _, err := repo.CreateQuotedOrder(ctx, user, cart, "live-rate-test", address, "", quote.TotalCents); !errors.Is(err, ports.ErrShippingUnavailable) {
		t.Fatalf("carrier outage placement: %v", err)
	}
	provider.err = nil
	quote, err = repo.QuoteOrderForDelivery(ctx, user, cart, "", address.PostalCode)
	if err != nil || quote.ShippingCents != 5041 || quote.TotalCents != 5981 {
		t.Fatalf("updated quote=%+v err=%v", quote, err)
	}
	order, err := repo.CreateQuotedOrder(domain.WithExpectedShipping(ctx, quote.ShippingCents), user, cart, "live-rate-test", address, "", quote.TotalCents)
	if err != nil || order.ShippingCents != quote.ShippingCents || order.TotalCents != quote.TotalCents {
		t.Fatalf("order=%+v err=%v", order, err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM order_delivery_decisions WHERE order_id=$1`, order.ID)
	})
	var support, freightDiscount, merchDiscount, commission, paid int64
	if err := pool.QueryRow(ctx, `SELECT o.shipping_support_cents,o.shipping_discount_cents,i.allocated_discount_cents,i.checkout_commission_bps,a.paid
 FROM orders o JOIN order_items i ON i.order_id=o.id JOIN seller_shipping_allocations a ON a.order_id=o.id WHERE o.id=$1`, order.ID).Scan(&support, &freightDiscount, &merchDiscount, &commission, &paid); err != nil || support != 60 || freightDiscount != 60 || merchDiscount != 0 || commission != 1500 || paid != 4981 {
		t.Fatal(err, support, freightDiscount, merchDiscount, commission, paid)
	}
	var readyToShipBy string
	if err := pool.QueryRow(ctx, `SELECT estimate->>'ready_to_ship_by' FROM order_delivery_decisions WHERE order_id=$1 AND seller_id=$2`, order.ID, seller).Scan(&readyToShipBy); err != nil || readyToShipBy != quote.ReadyToShipBy {
		t.Fatalf("saved readiness = %q, expected %q: %v", readyToShipBy, quote.ReadyToShipBy, err)
	}
}

func TestCheckoutQuotesMatchParcelGrouping(t *testing.T) {
	pool := openIntegrationPool(t)
	ctx := t.Context()
	first := newCommerceFixture(t, pool, 3, 5)
	sameMaker := newCommerceFixture(t, pool, 0, 5)
	otherMaker := newCommerceFixture(t, pool, 0, 5)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE products SET seller_id=(SELECT seller_id FROM products WHERE id=$1) WHERE id=$2`, first.productID, sameMaker.productID)
	for i, product := range []commerceFixture{first, sameMaker, otherMaker} {
		weight := []int{500, 250, 250}[i]
		exec(`UPDATE product_variants SET shipping_weight_g=$2,shipping_length_cm=15,shipping_width_cm=12,shipping_height_cm=9 WHERE id=$1`, product.variantID, weight)
	}
	for i, owner := range []commerceFixture{first, otherMaker} {
		pin := []string{"110030", "500079"}[i]
		exec(`INSERT INTO marketplace_shipping_profiles (seller_id,pickup_location,postal_code,verified)
			SELECT id,'Fixture Pickup',$2,true FROM sellers WHERE owner_user_id=$1`, owner.ownerID, pin)
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM marketplace_shipping_profiles WHERE seller_id IN (SELECT id FROM sellers WHERE owner_user_id=$1)`, owner.ownerID)
		})
	}
	exec(`UPDATE cart_items SET quantity=2 WHERE cart_id=$1`, first.cartIDs[0])
	exec(`INSERT INTO cart_items (cart_id, variant_id, quantity) VALUES ($1,$2,1),($3,$4,1)`,
		first.cartIDs[1], sameMaker.variantID, first.cartIDs[2], otherMaker.variantID)

	type route struct{ pickup, destination, weight, height string }
	rates := map[route]string{
		{"110030", "411001", "0.500", "9"}:  "60.01",
		{"110030", "411001", "1.000", "18"}: "80.01",
		{"110030", "411001", "0.750", "18"}: "70.01",
		{"500079", "411001", "0.250", "9"}:  "55.25",
		{"110030", "400001", "1.000", "18"}: "95.01",
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/external/auth/login":
			fmt.Fprint(w, `{"token":"fixture"}`)
		case "GET /v1/external/courier/serviceability/":
			q := r.URL.Query()
			rate := rates[route{q.Get("pickup_postcode"), q.Get("delivery_postcode"), q.Get("weight"), q.Get("height")}]
			if rate == "" || q.Get("cod") != "0" || q.Get("length") != "15" || q.Get("breadth") != "12" {
				t.Errorf("unexpected carrier route: %s", r.URL)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			fmt.Fprintf(w, `{"data":{"available_courier_companies":[{"courier_company_id":1,"courier_name":"Fixture","rate":%s,"estimated_delivery_days":3}]}}`, rate)
		default:
			t.Errorf("unexpected carrier request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	gateway := shiprocket.New(server.URL, "fixture@example.invalid", "fixture")
	repo := NewCommerceRepository(pool)
	repo.ConfigureCheckoutDelivery(gateway, nil, "live")
	var slug string
	if err := pool.QueryRow(ctx, `SELECT slug FROM products WHERE id=$1`, first.productID).Scan(&slug); err != nil {
		t.Fatal(err)
	}
	product, err := NewProductDeliveryRepository(pool, gateway, nil).ProductDelivery(ctx, slug, first.variantID, 1, "411001")
	if err != nil || product.RateCents != 6001 {
		t.Fatalf("single item estimate=%+v err=%v", product, err)
	}
	for _, tc := range []struct {
		name    string
		cart    int
		pin     string
		charges []int64
	}{
		{"two units of the same product", 0, "411001", []int64{8001}},
		{"two products from the same maker", 1, "411001", []int64{7001}},
		{"two products from different makers", 2, "411001", []int64{6001, 5525}},
		{"new delivery PIN", 0, "400001", []int64{9501}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			quote, err := repo.QuoteOrderForDelivery(ctx, first.userIDs[tc.cart], first.cartIDs[tc.cart], "", tc.pin)
			var charges []int64
			var total int64
			for _, shipment := range quote.Shipments {
				charges = append(charges, shipment.ShippingCents)
				total += shipment.ShippingCents
			}
			if err != nil || !slices.Equal(charges, tc.charges) || quote.ShippingCents != total || quote.ShippingSupportCents != 120 || quote.TotalCents != 1880+total {
				t.Fatalf("quote=%+v err=%v, expected shipment charges=%v", quote, err, tc.charges)
			}
		})
	}
}

func (p *checkoutProvider) DeliveryAvailable(_ context.Context, origin, destination string, parcel ports.Parcel) (bool, error) {
	p.calls++
	if origin != "110030" || destination != "411001" || parcel != p.expected {
		return false, errors.New("wrong route or estimate")
	}
	return p.result, p.err
}

func TestShiprocketCheckoutPersistsFallbackAndReplaysWithoutProvider(t *testing.T) {
	pool := openIntegrationPool(t)
	ctx := t.Context()
	fixture := newCommerceFixture(t, pool, 1, 2)
	var seller int64
	if err := pool.QueryRow(ctx, `SELECT id FROM sellers WHERE owner_user_id=$1`, fixture.ownerID).Scan(&seller); err != nil {
		t.Fatal(err)
	}
	repo := NewCommerceRepository(pool)
	provider := &checkoutProvider{expected: ports.Parcel{WeightGrams: 550, LengthCM: 17, WidthCM: 14, HeightCM: 11}, result: false}
	repo.ConfigureCheckoutDelivery(provider, map[int64]DeliveryProfile{seller: {PostalCode: "110030", PackingGrams: 50, PackingCM: 2}}, "live")
	address := domain.AddressInput{RecipientName: "Test Buyer", Phone: "9000000000", Line1: "1 Test Lane", City: "Pune", State: "MH", PostalCode: "411001", CountryCode: "IN"}
	user, cart := fixture.userIDs[0], fixture.cartIDs[0]
	if _, err := repo.CreateOrder(ctx, user, cart, "delivery", address); !errors.Is(err, ports.ErrShippingParcelMissing) {
		t.Fatalf("missing parcel: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE product_variants SET shipping_weight_g=500,shipping_length_cm=15,shipping_width_cm=12,shipping_height_cm=9 WHERE id=$1`, fixture.variantID); err != nil {
		t.Fatal(err)
	}
	if err := repo.CheckDelivery(ctx, user, cart, address.PostalCode); !errors.Is(err, ports.ErrDeliveryUnavailable) {
		t.Fatalf("negative quote: %v", err)
	}
	if _, err := repo.CreateOrder(ctx, user, cart, "delivery", address); !errors.Is(err, ports.ErrDeliveryUnavailable) {
		t.Fatalf("negative placement: %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("negative serviceability calls: %d", provider.calls)
	}
	clear(repo.delivery.cache)
	provider.err = ports.ErrShippingUnavailable
	order, err := repo.CreateOrder(ctx, user, cart, "delivery", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM delivery_exceptions WHERE order_id=$1`, order.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM order_delivery_decisions WHERE order_id=$1`, order.ID)
	})
	var decision string
	var fallback bool
	if err := pool.QueryRow(ctx, `SELECT d.decision,EXISTS(SELECT 1 FROM delivery_exceptions e WHERE e.order_id=d.order_id AND e.seller_id=d.seller_id AND e.kind='checkout_fallback')
 FROM order_delivery_decisions d WHERE d.order_id=$1 AND d.seller_id=$2`, order.ID, seller).Scan(&decision, &fallback); err != nil || decision != "manual_fallback" || !fallback {
		t.Fatalf("decision=%s fallback=%t err=%v", decision, fallback, err)
	}
	replay, err := repo.CreateOrder(ctx, user, cart, "delivery", address)
	if err != nil || replay.ID != order.ID || provider.calls != 2 {
		t.Fatalf("saved order replay: id=%d calls=%d err=%v", replay.ID, provider.calls, err)
	}
}

func TestShiprocketPositiveCheckoutCache(t *testing.T) {
	parcel := ports.Parcel{WeightGrams: 100, LengthCM: 15, WidthCM: 12, HeightCM: 8}
	provider := &checkoutProvider{expected: parcel, result: true}
	repo := NewCommerceRepository(nil)
	repo.ConfigureCheckoutDelivery(provider, map[int64]DeliveryProfile{4: {PostalCode: "110030"}}, "live")
	lines := []deliveryLine{{variant: 8, seller: 4, quantity: 1, parcel: parcel}, {variant: 9, seller: 5, quantity: 1}}
	for i := 0; i < 2; i++ {
		decisions, err := repo.delivery.check(t.Context(), lines, "411001")
		if err != nil || len(decisions) != 2 || decisions[0].method != "shiprocket" || decisions[1].method != "manual" {
			t.Fatalf("decisions=%+v err=%v", decisions, err)
		}
	}
	if provider.calls != 1 {
		t.Fatalf("positive cache calls=%d", provider.calls)
	}
}
