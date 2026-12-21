package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	domain "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/domain/packaging"
	"github.com/wecratfs/commerce/internal/ports"
)

func TestShippingMixedPackingAndRecovery(t *testing.T) {
	box := sampleCarton(2)
	boxes, _ := json.Marshal([]packaging.Carton{box})
	wrap, _ := json.Marshal(samplePackingItem(1, false))
	lines := []deliveryLine{{productName: "Soap", maker: "Maker", seller: 1, variant: 1, quantity: 2, wrapped: string(wrap), cartons: string(boxes)},
		{productName: "Vase", maker: "Maker", seller: 1, variant: 2, quantity: 1, parcel: ports.Parcel{WeightGrams: 500, LengthCM: 20, WidthCM: 12, HeightCM: 15}}}
	r := &CommerceRepository{}
	r.ConfigureCheckoutDelivery(packingRates(func(string, ports.Parcel) []ports.CourierOption {
		return []ports.CourierOption{{ID: 1, Name: "Test", RateCents: 5500, EstimatedDays: "3"}}
	}), map[int64]DeliveryProfile{1: {PostalCode: "110030"}}, "live")
	quote, err := r.delivery.check(t.Context(), lines, "411001")
	if err != nil {
		t.Fatal(err)
	}
	summary := summarizeCheckoutDelivery(quote)
	addParcelDetails(&summary, lines, quote)
	s := summary.Shipments[0]
	if s.ShippingCents != 11000 || len(s.Details) != 2 || s.Details[0].Contents[0] != "Soap × 2" || s.Details[1].Contents[0] != "Vase × 1" {
		t.Fatalf("%+v", s)
	}
	lines[0].quantity = 33
	if _, err = r.delivery.check(t.Context(), lines, "411001"); !errors.Is(err, ports.ErrPackingLimit) {
		t.Fatal(err)
	}
	lines[0].quantity = 2
	lines[1].parcel.LengthCM = 201
	if _, err = r.delivery.check(t.Context(), lines, "411001"); !errors.Is(err, ports.ErrShippingParcelMissing) {
		t.Fatal(err)
	}
	lines[1].parcel = ports.Parcel{}
	if _, err = r.delivery.check(t.Context(), lines, "411001"); !errors.Is(err, ports.ErrShippingParcelMissing) {
		t.Fatal(err)
	}
	if _, err = checkoutDeliveryCharge(nil); !errors.Is(err, ports.ErrShippingUnavailable) {
		t.Fatal(err)
	}
}

func TestShippingPerformanceAndFreight(t *testing.T) {
	a := ports.CourierOption{ID: 2, Name: "A", RateCents: 1000, EstimatedDays: "3"}
	b := ports.CourierOption{ID: 1, Name: "B", RateCents: 1000, EstimatedDays: "3"}
	scores := map[string]int{"A": 95, "B": 75}
	if !preferCourier(a, b, scores) || preferCourier(a, b, nil) {
		t.Fatal("history tie break")
	}
	a.RateCents++
	if preferCourier(a, b, scores) {
		t.Fatal("history silently increased price")
	}

	x := newMarketplaceFixture(t)
	x.capture(t)
	ctx := t.Context()
	if err := x.repo.Act(ctx, x.f.ownerID, x.command("accept")); err != nil {
		t.Fatal(err)
	}
	c := x.command("quick_pack")
	c.Key = fmt.Sprintf("freight-test-%016d", x.order.ID)
	c.Revision = 1
	c.Parcel = ports.Parcel{WeightGrams: 500, LengthCM: 20, WidthCM: 12, HeightCM: 15}
	if err := x.repo.Act(ctx, x.f.ownerID, c); err != nil {
		t.Fatal(err)
	}
	awb := fmt.Sprintf("AWB-%d", x.order.ID)
	var id int64
	if err := x.pool.QueryRow(ctx, `UPDATE marketplace_packages SET awb=$2,checkout_rate_cents=8000,revalidated_freight_cents=8000 WHERE order_id=$1 RETURNING id`, x.order.ID, awb).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		x.pool.Exec(context.Background(), `DELETE FROM shipment_freight_entries WHERE package_id=$1`, id)
	})
	header := "awb,reference,kind,amount_inr\n"
	line := awb + "," + awb + "/1,invoice,80.00\n"
	if _, _, err := x.repo.ImportFreightStatement(ctx, x.f.ownerID, header+line); !errors.Is(err, ports.ErrForbidden) {
		t.Fatal(err)
	}
	if _, bad, err := x.repo.ImportFreightStatement(ctx, x.admin, header+line+"ZZZ-unknown,INV-2,weight,2"); !errors.Is(err, ports.ErrShippingInput) || bad != 3 {
		t.Fatal(err, bad)
	}
	var count int
	if err := x.pool.QueryRow(ctx, `SELECT count(*) FROM shipment_freight_entries WHERE package_id=$1`, id).Scan(&count); err != nil || count != 0 {
		t.Fatal(err, count)
	}
	for range 2 {
		if n, bad, err := x.repo.ImportFreightStatement(ctx, x.admin, header+line+awb+","+awb+"/weight,weight,15.00"); err != nil || n != 2 || bad != 0 {
			t.Fatal(err, n, bad)
		}
	}
	cmd := ports.MarketplaceCommand{Action: "record_freight", Kind: "invoice", Tracking: awb, Key: awb + "/1", FreightCents: 8000}
	if err := x.repo.Act(ctx, x.f.ownerID, cmd); !errors.Is(err, ports.ErrForbidden) {
		t.Fatal("seller entry", err)
	}
	for range 2 {
		if err := x.repo.Act(ctx, x.admin, cmd); err != nil {
			t.Fatal(err)
		}
	}
	cmd.FreightCents++
	if err := x.repo.Act(ctx, x.admin, cmd); !errors.Is(err, ports.ErrShippingInput) {
		t.Fatal("conflicting replay", err)
	}
	for kind, amount := range map[string]int64{"weight": 1500, "credit": 500, "rto": 700} {
		cmd.Kind, cmd.Key, cmd.FreightCents = kind, awb+"/"+kind, amount
		if err := x.repo.Act(ctx, x.admin, cmd); err != nil {
			t.Fatal(err)
		}
	}
	var billed int64
	if err := x.pool.QueryRow(ctx, `SELECT billed FROM freight_reconciliation WHERE id=$1`, id).Scan(&billed); err != nil || billed != 9700 {
		t.Fatal(err, billed)
	}
	if _, err := x.repo.FreightOverview(ctx, x.f.ownerID); !errors.Is(err, ports.ErrForbidden) {
		t.Fatal(err)
	}
	if f, err := x.repo.FreightOverview(ctx, x.admin); err != nil || f.Discrepancies < 1 {
		t.Fatal(f, err)
	}
}

func TestShippingSellerRefund(t *testing.T) {
	x, y := mixedCommerceFixture(t, newMarketplaceFixture(t))
	ctx := t.Context()
	if _, err := x.pool.Exec(ctx, `UPDATE orders SET shipping_cents=18000,shipping_discount_cents=900 WHERE id=$1`, x.order.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `UPDATE order_delivery_decisions SET decision='shiprocket',estimate=jsonb_build_object('rate_cents',case when seller_id=$2 then 8000 else 10000 end) WHERE order_id=$1`, x.order.ID, x.seller); err != nil {
		t.Fatal(err)
	}
	var refund int64
	if err := x.pool.QueryRow(ctx, sellerCancellationShipping, x.order.ID, x.seller).Scan(&refund); err != nil || refund != 0 {
		t.Fatal("partial", err, refund)
	}
	if _, err := x.pool.Exec(ctx, `UPDATE order_items SET cancelled_quantity=quantity WHERE order_id=$1 AND seller_id=$2`, x.order.ID, y.seller); err != nil {
		t.Fatal(err)
	}
	if err := x.pool.QueryRow(ctx, sellerCancellationShipping, x.order.ID, y.seller).Scan(&refund); err != nil || refund != 9500 {
		t.Fatal("full seller share", err, refund)
	}
}

func TestShippingLastCartonConcurrent(t *testing.T) {
	x := newMarketplaceFixture(t)
	y := newMarketplaceFixtureWithPool(t, x.pool)
	ctx := t.Context()
	one := 1
	carton := sampleCarton(2)
	carton.Available = &one
	if err := x.repo.SaveSellerCarton(ctx, x.f.ownerID, carton); err != nil {
		t.Fatal(err)
	}
	var box int64
	var location string
	if err := x.pool.QueryRow(ctx, `SELECT id,pickup_location FROM seller_packaging_cartons WHERE seller_id=$1`, x.seller).Scan(&box, &location); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		x.pool.Exec(context.Background(), `DELETE FROM checkout_carton_reservations WHERE carton_id=$1`, box)
	})
	d := deliveryDecision{seller: x.seller, packages: []ports.CheckoutParcel{{Pickup: location, Plan: packaging.Parcel{CartonID: box}}}}
	results := make(chan error, 2)
	for _, id := range []int64{x.order.ID, y.order.ID} {
		go func() {
			results <- WithinTransaction(ctx, x.pool, func(ctx context.Context, tx pgx.Tx) error { return reserveCheckoutCartons(ctx, tx, id, d) })
		}()
	}
	a, b := <-results, <-results
	if a != nil {
		a, b = b, a
	}
	if a != nil || !errors.Is(b, ports.ErrQuoteChanged) {
		t.Fatal(a, b)
	}
}

func TestShippingSplitBudgetAndDuplicateWake(t *testing.T) {
	x := newMarketplaceFixture(t)
	ctx := t.Context()
	x.capture(t)
	if _, err := x.pool.Exec(ctx, `UPDATE order_delivery_decisions SET estimate='{"rate_cents":9000,"courier_id":11}' WHERE order_id=$1`, x.order.ID); err != nil {
		t.Fatal(err)
	}
	act := func(c ports.MarketplaceCommand) {
		t.Helper()
		if err := x.repo.Act(ctx, x.f.ownerID, c); err != nil {
			t.Fatal(err)
		}
	}
	act(x.command("accept"))
	c := x.command("pack")
	c.Revision = 1
	act(c)
	v, err := x.repo.View(ctx, x.f.ownerID, x.order.OrderNumber)
	if err != nil {
		t.Fatal(err)
	}
	for _, qty := range []int{1, 2} {
		c = x.command("package")
		c.Key = fmt.Sprintf("budget-test-%016d-%d", x.order.ID, qty)
		c.Parcel = ports.Parcel{WeightGrams: 300, LengthCM: 12, WidthCM: 10, HeightCM: 8}
		c.Items = map[int64]int{v.Lines[0].ID: qty}
		act(c)
	}
	c = x.command("ready")
	c.Revision = 2
	act(c)
	v, err = x.repo.View(ctx, x.f.ownerID, x.order.OrderNumber)
	if err != nil || len(v.Packages) != 2 {
		t.Fatal(err)
	}
	var mode string
	if err = x.pool.QueryRow(ctx, `SELECT shipping_mode FROM marketplace_policy_settings WHERE id`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if _, err = x.pool.Exec(ctx, `UPDATE marketplace_policy_settings SET shipping_mode='pilot' WHERE id`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		x.pool.Exec(context.Background(), `UPDATE marketplace_policy_settings SET shipping_mode=$1 WHERE id`, mode)
	})
	results := make(chan error, 2)
	for _, p := range v.Packages {
		go func() { results <- x.repo.StartFreightAssignment(ctx, p.ID, 6000) }()
	}
	a, b := <-results, <-results
	if a != nil {
		a, b = b, a
	}
	if a != nil || !errors.Is(b, ports.ErrCheckoutCourierChanged) {
		t.Fatal(a, b)
	}
	parcel := v.Packages[0]
	provider := int64(500000) + parcel.ID
	if _, err = x.pool.Exec(ctx, `UPDATE marketplace_packages SET provider_order_id=$2,next_check_at=now()+interval '1 hour' WHERE id=$1`, parcel.ID, provider); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = x.repo.WakePackage(ctx, provider, parcel.Reference, ""); err != nil {
			t.Fatal(err)
		}
	}
	var woke bool
	if err = x.pool.QueryRow(ctx, `SELECT next_check_at<=now() FROM marketplace_packages WHERE id=$1`, parcel.ID).Scan(&woke); err != nil || !woke {
		t.Fatal("wake", err)
	}
	var n int
	if err = x.pool.QueryRow(ctx, `SELECT count(*) FROM marketplace_packages WHERE order_id=$1`, x.order.ID).Scan(&n); err != nil || n != 2 {
		t.Fatal(err, n)
	}
}

func TestShippingProviderOutage(t *testing.T) {
	p := ports.Parcel{WeightGrams: 350, LengthCM: 15, WidthCM: 10, HeightCM: 4}
	provider := &pricedCheckoutProvider{checkoutProvider: checkoutProvider{expected: p, err: ports.ErrShippingUnavailable}}
	r := &CommerceRepository{}
	r.ConfigureCheckoutDelivery(provider, map[int64]DeliveryProfile{1: {PostalCode: "110030"}}, "live")
	lines := []deliveryLine{{seller: 1, variant: 1, quantity: 1, parcel: p}}
	if _, err := r.delivery.check(t.Context(), lines, "411001"); !errors.Is(err, ports.ErrShippingUnavailable) {
		t.Fatal(err)
	}
	provider.err = nil
	provider.result = true
	provider.rate = 7500
	result, err := r.delivery.check(t.Context(), lines, "411001")
	if err != nil || len(result) != 1 || result[0].rate.RateCents != 7500 {
		t.Fatal(result, err)
	}
}

// Use synthetic users and a shared rate route to verify concurrent cart pricing
// without placing orders or contacting a real provider.
func TestShippingConcurrentQuotes(t *testing.T) {
	pool := openIntegrationPool(t)
	ctx := t.Context()
	const n = 50
	f := newCommerceFixture(t, pool, n, 500)
	if _, err := pool.Exec(ctx, `INSERT INTO marketplace_shipping_profiles(seller_id,pickup_location,postal_code,verified) SELECT id,'Shipping test','110030',true FROM sellers WHERE owner_user_id=$1`, f.ownerID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM marketplace_shipping_profiles WHERE seller_id IN(SELECT id FROM sellers WHERE owner_user_id=$1)`, f.ownerID)
	})
	if _, err := pool.Exec(ctx, `UPDATE product_variants SET shipping_weight_g=100,shipping_length_cm=10,shipping_width_cm=10,shipping_height_cm=10 WHERE id=$1`, f.variantID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE cart_items SET quantity=3 WHERE variant_id=$1`, f.variantID); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int64
	r := NewCommerceRepository(pool)
	r.ConfigureCheckoutDelivery(packingRates(func(_ string, p ports.Parcel) []ports.CourierOption {
		calls.Add(1)
		if p.WeightGrams != 300 && p.WeightGrams != 100 {
			return nil
		}
		return []ports.CourierOption{{ID: 1, Name: "Simulated", RateCents: 7000, EstimatedDays: "3"}}
	}), nil, "live")
	start := make(chan struct{})
	done := make(chan error, n)
	for i := range n {
		go func() {
			<-start
			q, err := r.QuoteOrderForDelivery(ctx, f.userIDs[i], f.cartIDs[i], "", "411001")
			if err == nil && (q.ShippingCents != 7000 || len(q.Shipments) != 1 || len(q.Shipments[0].Details) != 1) {
				err = fmt.Errorf("incomplete parcel quote")
			}
			done <- err
		}()
	}
	now := time.Now()
	close(start)
	for range n {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	t.Logf("%d concurrent quotes in %s, %d simulated courier calls", n, time.Since(now), calls.Load())
	if calls.Load() > 2 {
		t.Error("duplicate route lookups")
	}
}

func TestShippingPerMakerSelection(t *testing.T) {
	ctx := t.Context()
	pool := openIntegrationPool(t)
	first := newCommerceFixture(t, pool, 1, 10)
	second := newCommerceFixture(t, pool, 1, 10)
	for _, f := range []commerceFixture{first, second} {
		if _, err := pool.Exec(ctx, `INSERT INTO marketplace_shipping_profiles(seller_id,pickup_location,postal_code,verified) SELECT id,'Shipping test','110030',true FROM sellers WHERE owner_user_id=$1`, f.ownerID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			pool.Exec(context.Background(), `DELETE FROM marketplace_shipping_profiles WHERE seller_id IN(SELECT id FROM sellers WHERE owner_user_id=$1)`, f.ownerID)
		})
		if _, err := pool.Exec(ctx, `UPDATE product_variants SET shipping_weight_g=200,shipping_length_cm=10,shipping_width_cm=10,shipping_height_cm=10 WHERE id=$1`, f.variantID); err != nil {
			t.Fatal(err)
		}
	}
	user, cart := first.userIDs[0], first.cartIDs[0]
	if _, err := pool.Exec(ctx, `INSERT INTO cart_items(cart_id,variant_id,quantity) VALUES($1,$2,2)`, cart, second.variantID); err != nil {
		t.Fatal(err)
	}
	r := NewCommerceRepository(pool)
	r.ConfigureCheckoutDelivery(packingRates(func(_ string, p ports.Parcel) []ports.CourierOption {
		return []ports.CourierOption{
			{ID: 1, Name: "Standard", RateCents: 6000, EstimatedDays: "5"},
			{ID: 2, Name: "Priority", RateCents: 8000, EstimatedDays: "2"},
		}
	}), nil, "live")
	normal, err := r.QuoteOrderForDelivery(ctx, user, cart, "", "411001")
	if err != nil || normal.ShippingCents != 12000 || len(normal.Shipments) != 2 || normal.Shipments[1].Upgrade == nil {
		t.Fatal(err, normal)
	}
	id := fmt.Sprint(second.variantID)
	for _, invalid := range []string{"-1", id + "," + id, id + ",", "invalid"} {
		if _, err = r.QuoteOrderForDelivery(domain.WithExpeditedMakers(ctx, invalid), user, cart, "", "411001"); !errors.Is(err, ports.ErrQuoteChanged) {
			t.Fatal(invalid, err)
		}
	}
	selected := domain.WithExpeditedMakers(ctx, id)
	q, err := r.QuoteOrderForDelivery(selected, user, cart, "", "411001")
	if err != nil || q.ShippingCents != 14000 || len(q.Shipments) != 2 || q.Shipments[0].Expedited || !q.Shipments[1].Expedited || q.Shipments[1].TransitDays != 2 || q.PlanKey == normal.PlanKey {
		t.Fatal(err, q)
	}
	address := domain.AddressInput{PostalCode: "411001", CountryCode: "IN"}
	if _, err = r.CreateQuotedOrder(domain.WithDeliverySelection(selected, "standard", normal.PlanKey), user, cart, "stale-maker-option", address, "", q.TotalCents); !errors.Is(err, ports.ErrQuoteChanged) {
		t.Fatal("changed plan", err)
	}
	order, err := r.CreateQuotedOrder(domain.WithDeliverySelection(selected, "standard", q.PlanKey), user, cart, "reviewed-maker-option", address, "", q.TotalCents)
	if err != nil || order.ShippingCents != 14000 {
		t.Fatal(err, order.ShippingCents)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM order_delivery_decisions WHERE order_id=$1`, order.ID)
	})
}

func TestShippingQuantityAndSellerGroups(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		variants, quantity, sellers int
	}{
		{"five copies", 1, 5, 1}, {"five products", 5, 1, 1}, {"three makers", 3, 1, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			boxes, _ := json.Marshal([]packaging.Carton{sampleCarton(5)})
			var lines []deliveryLine
			profiles := map[int64]DeliveryProfile{}
			for i := 0; i < tc.variants; i++ {
				seller := int64(i%tc.sellers + 1)
				variant := int64(i + 1)
				profiles[seller] = DeliveryProfile{PostalCode: "110030"}
				wrap, _ := json.Marshal(samplePackingItem(variant, false))
				lines = append(lines, deliveryLine{seller: seller, variant: variant, quantity: tc.quantity, wrapped: string(wrap), cartons: string(boxes)})
			}
			r := &CommerceRepository{}
			r.ConfigureCheckoutDelivery(packingRates(func(string, ports.Parcel) []ports.CourierOption {
				return []ports.CourierOption{{ID: 1, Name: "Test", RateCents: 5500, EstimatedDays: "3"}}
			}), profiles, "live")
			q, err := r.delivery.check(t.Context(), lines, "411001")
			if err != nil {
				t.Fatal(err)
			}
			summary := summarizeCheckoutDelivery(q)
			if len(summary.Shipments) != tc.sellers {
				t.Fatal(summary)
			}
			for _, s := range summary.Shipments {
				if s.ShippingCents != 5500 {
					t.Fatal(s)
				}
			}
		})
	}
}

func TestShippingChangingPINRefreshesRate(t *testing.T) {
	var calls atomic.Int32
	r := NewCommerceRepository(nil)
	r.ConfigureCheckoutDelivery(packingRates(func(string, ports.Parcel) []ports.CourierOption {
		return []ports.CourierOption{{ID: 1, Name: "Test", RateCents: 5000 * int64(calls.Add(1)), EstimatedDays: "2"}}
	}), map[int64]DeliveryProfile{1: {PostalCode: "110030"}}, "live")
	lines := []deliveryLine{{seller: 1, variant: 1, quantity: 1, parcel: ports.Parcel{WeightGrams: 500, LengthCM: 20, WidthCM: 12, HeightCM: 15}}}
	for i, pin := range []string{"411001", "560001"} {
		q, err := r.delivery.check(t.Context(), lines, pin)
		if err != nil {
			t.Fatal(err)
		}
		if got := summarizeCheckoutDelivery(q).Shipments[0].ShippingCents; got != int64(i+1)*5000 {
			t.Fatal(pin, got)
		}
	}
}

func TestShippingSupportPolicy(t *testing.T) {
	for _, tc := range []struct {
		items, coupon, freight, standard, want int64
		free                                   bool
	}{
		{50000, 0, 8000, 0, 3000, false}, {100000, 0, 10000, 0, 6000, false}, {150000, 0, 15000, 0, 9000, false},
		{280000, 0, 25000, 0, 10000, false}, {229700, 0, 8000, 0, 8000, false}, {280000, 0, 15000, 7000, 7000, false},
		{166666, 0, 10000, 0, 9999, false}, {166667, 0, 10000, 0, 10000, false}, {50000, 10000, 8000, 0, 2400, false},
		{50000, 0, 8000, 0, 0, true}, {50000, 50000, 8000, 0, 0, false},
	} {
		d := deliveryDecision{method: "shiprocket", rate: ports.CourierOption{RateCents: tc.freight}, standardFreight: tc.standard}
		if got := shippingSupport(tc.items, tc.coupon, tc.free, []deliveryDecision{d}); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	d := deliveryDecision{method: "shiprocket", rate: ports.CourierOption{RateCents: 8500}}
	if got := shippingSupport(280000, 0, false, []deliveryDecision{d, d, d}); got != 10000 {
		t.Fatal(got)
	}
}

func TestSellerParcelDraftsRequireConfirmation(t *testing.T) {
	x := newMarketplaceFixture(t)
	ctx := t.Context()
	if _, err := x.pool.Exec(ctx, `UPDATE product_variants SET shipping_weight_g=0,shipping_length_cm=0,shipping_width_cm=0,shipping_height_cm=0 WHERE id=$1`, x.f.variantID); err != nil {
		t.Fatal(err)
	}
	data, err := x.repo.SellerParcelSetup(ctx, x.f.ownerID, 0)
	if err != nil || len(data.Drafts) != 1 || data.MissingVariants != 1 || len(data.BoxStarters) != 3 {
		t.Fatal(err, data)
	}
	d := data.Drafts[0]
	if err = x.repo.ConfirmMissingParcel(ctx, x.admin, d.Variant, d.Parcel); !errors.Is(err, ports.ErrForbidden) {
		t.Fatal(err)
	}
	if err = x.repo.ConfirmMissingParcel(ctx, x.f.ownerID, d.Variant, ports.Parcel{}); !errors.Is(err, ports.ErrShippingInput) {
		t.Fatal(err)
	}
	d.Parcel = starterParcel("Wooden Ganesha Idol")
	if err = x.repo.ConfirmMissingParcel(ctx, x.f.ownerID, d.Variant, d.Parcel); err != nil {
		t.Fatal(err)
	}
	if err = x.repo.ConfirmMissingParcel(ctx, x.f.ownerID, d.Variant, starterParcel("Bouquet")); !errors.Is(err, ports.ErrFulfillmentConflict) {
		t.Fatal(err)
	}
	data, err = x.repo.SellerParcelSetup(ctx, x.f.ownerID, 0)
	if err != nil || len(data.Drafts) != 0 || data.MissingVariants != 0 {
		t.Fatal(err, data)
	}
}

func TestStatementValidation(t *testing.T) {
	header := "awb,reference,kind,amount_inr\n"
	for _, raw := range []string{header, header + "AAA,ref,weight,0", header + "AAA,ref,weight,0.009", header + "AAA,ref,invoice,-2", header + "AAA,ref,invalid,2", header + "AAA,ref,invoice,2\nBBB,ref,weight,3", "awb,awb,kind,amount_inr\nAAA,ref,credit,2"} {
		if _, _, err := parseStatement(raw); !errors.Is(err, ports.ErrShippingInput) {
			t.Fatal(raw, err)
		}
	}
	lines, _, err := parseStatement("\ufeffreference,AWB,AMOUNT_INR,kind\r\nINV-21/1,000123,34.5,Invoice")
	if err != nil || len(lines) != 1 || lines[0].entry.FreightCents != 3450 || lines[0].entry.Tracking != "000123" {
		t.Fatal(lines, err)
	}
}
