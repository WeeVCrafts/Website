package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

func TestCheckoutRejectsForeignAndExpiredCartWithoutFallback(t *testing.T) {
	pool := openIntegrationPool(t)
	f := newCommerceFixture(t, pool, 2, 10)
	r := NewCommerceRepository(pool)
	ctx := context.Background()
	address := domaincommerce.AddressInput{RecipientName: "QA", Phone: "9000000000", Line1: "Test lane", City: "Pune", State: "MH", PostalCode: "411001", CountryCode: "IN"}
	if _, err := r.CreateOrder(ctx, f.userIDs[0], f.cartIDs[1], "foreign-cart-check", address); !errors.Is(err, ports.ErrCartNotFound) {
		t.Fatalf("foreign cart checkout error=%v; want cart not found", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE carts SET expires_at=NOW()-INTERVAL '1 minute' WHERE id=$1`, f.cartIDs[0]); err != nil {
		t.Fatal(err)
	}
	replacement, err := r.GetOrCreateCart(ctx, f.userIDs[0], "")
	if err != nil {
		t.Fatal(err)
	}
	if replacement.ID == f.cartIDs[0] {
		t.Fatal("expired cart was reused")
	}
	if err := r.AddCartItem(ctx, replacement.ID, f.variantID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateOrder(ctx, f.userIDs[0], f.cartIDs[0], "expired-cart-check", address); !errors.Is(err, ports.ErrCartNotFound) {
		t.Fatalf("expired cart checkout error=%v; want cart not found", err)
	}
	var orders, reserved int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE user_id=ANY($1)`, f.userIDs).Scan(&orders); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT reserved_quantity FROM inventory_stock WHERE variant_id=$1`, f.variantID).Scan(&reserved); err != nil {
		t.Fatal(err)
	}
	if orders != 0 || reserved != 0 {
		t.Fatalf("denied checkout created orders=%d reserved=%d", orders, reserved)
	}
}

func TestUSCheckoutPersistsDDPComponentsAndConfirmedState(t *testing.T) {
	pool := openIntegrationPool(t)
	f := newCommerceFixture(t, pool, 1, 10)
	r := NewCommerceRepository(pool)
	ctx := domaincommerce.WithDeliveryCountry(context.Background(), "US")
	var productID int64
	if err := pool.QueryRow(ctx, `SELECT p.id FROM product_variants pv JOIN products p ON p.id=pv.product_id WHERE pv.id=$1`, f.variantID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO international_product_listings(product_id,country_code,status,export_purchase_price_cents,retail_price_minor) VALUES($1,'US','approved',700,900) ON CONFLICT (product_id,country_code) DO UPDATE SET status='approved',export_purchase_price_cents=700,retail_price_minor=900`, productID); err != nil {
		t.Fatal(err)
	}
	quote, err := r.QuoteOrderForDelivery(ctx, f.userIDs[0], f.cartIDs[0], "", "10001")
	if err != nil {
		t.Fatal(err)
	}
	if quote.DestinationCountry != "US" || quote.DDP == nil || quote.DDP.TotalMinor != quote.ShippingCents || quote.State != "confirmed" {
		t.Fatalf("US quote missing DDP state: %+v", quote)
	}
	address := domaincommerce.AddressInput{RecipientName: "US QA", Phone: "+12125550100", Line1: "1 Test Street", City: "New York", State: "NY", PostalCode: "10001", CountryCode: "US"}
	order, err := r.CreateQuotedOrder(ctx, f.userIDs[0], f.cartIDs[0], "us-ddp-components", address, "", quote.TotalCents)
	if err != nil {
		t.Fatal(err)
	}
	var confirmed bool
	if err := pool.QueryRow(context.Background(), `SELECT ddp_confirmed FROM orders WHERE id=$1`, order.ID).Scan(&confirmed); err != nil || !confirmed {
		t.Fatalf("ddp_confirmed=%v err=%v", confirmed, err)
	}
	var components, shipping int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*),COUNT(*) FILTER (WHERE component_type='shipping') FROM order_pricing_components WHERE order_id=$1`, order.ID).Scan(&components, &shipping); err != nil || components != 4 || shipping != 1 {
		t.Fatalf("pricing components=%d shipping=%d err=%v", components, shipping, err)
	}
	var purchase int64
	if err := pool.QueryRow(context.Background(), `SELECT purchase_price_minor FROM international_seller_fulfillments WHERE order_id=$1`, order.ID).Scan(&purchase); err != nil || purchase != 700 {
		t.Fatalf("seller handover purchase=%d err=%v", purchase, err)
	}
}

func TestInternationalFulfillmentTracksCarrierAndStrictTransitions(t *testing.T) {
	pool := openIntegrationPool(t)
	f := newCommerceFixture(t, pool, 1, 10)
	r := NewCommerceRepository(pool)
	ctx := domaincommerce.WithDeliveryCountry(context.Background(), "US")
	var productID, sellerID, superAdminID int64
	if err := pool.QueryRow(ctx, `SELECT p.id,p.seller_id FROM product_variants pv JOIN products p ON p.id=pv.product_id WHERE pv.id=$1`, f.variantID).Scan(&productID, &sellerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO international_product_listings(product_id,country_code,status,export_purchase_price_cents,retail_price_minor) VALUES($1,'US','approved',700,900) ON CONFLICT (product_id,country_code) DO UPDATE SET status='approved',export_purchase_price_cents=700,retail_price_minor=900`, productID); err != nil {
		t.Fatal(err)
	}
	quote, err := r.QuoteOrderForDelivery(ctx, f.userIDs[0], f.cartIDs[0], "", "10001")
	if err != nil {
		t.Fatal(err)
	}
	order, err := r.CreateQuotedOrder(ctx, f.userIDs[0], f.cartIDs[0], "us-fulfillment-transitions", domaincommerce.AddressInput{RecipientName: "US QA", Phone: "+12125550100", Line1: "1 Test Street", City: "New York", State: "NY", PostalCode: "10001", CountryCode: "US"}, "", quote.TotalCents)
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users(email,display_name,status) VALUES($1,'Fulfillment Super Admin','active') RETURNING id`, fmt.Sprintf("fulfillment-super-%d@example.invalid", f.variantID)).Scan(&superAdminID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO user_roles(user_id,role_slug) VALUES($1,'super_admin')`, superAdminID); err != nil {
		t.Fatal(err)
	}
	if err := r.VerifyInternationalHandover(ctx, superAdminID, order.OrderNumber, sellerID, "received in India"); err != nil {
		t.Fatal(err)
	}
	if err := r.UpdateInternationalFulfillment(ctx, superAdminID, domaincommerce.InternationalFulfillmentUpdate{OrderNumber: order.OrderNumber, SellerID: sellerID, Status: "in_transit", Carrier: "QA Carrier", TrackingNumber: "QA-TRACK-1"}); err != nil {
		t.Fatal(err)
	}
	if err := r.UpdateInternationalFulfillment(ctx, superAdminID, domaincommerce.InternationalFulfillmentUpdate{OrderNumber: order.OrderNumber, SellerID: sellerID, Status: "delivered"}); err != nil {
		t.Fatal(err)
	}
	var status, carrier, tracking string
	if err := pool.QueryRow(ctx, `SELECT status,carrier,tracking_number FROM international_seller_fulfillments WHERE order_id=$1 AND seller_id=$2`, order.ID, sellerID).Scan(&status, &carrier, &tracking); err != nil || status != "delivered" || carrier != "QA Carrier" || tracking != "QA-TRACK-1" {
		t.Fatalf("fulfillment=%s/%s/%s err=%v", status, carrier, tracking, err)
	}
	if err := r.UpdateInternationalFulfillment(ctx, superAdminID, domaincommerce.InternationalFulfillmentUpdate{OrderNumber: order.OrderNumber, SellerID: sellerID, Status: "handover_verified"}); !errors.Is(err, domaincommerce.ErrInvalidFulfillmentTransition) {
		t.Fatalf("backward transition error=%v; want invalid transition", err)
	}
}

func TestUSCheckoutAppliesConfiguredDDPComponentsAndUSDOrderCurrency(t *testing.T) {
	pool := openIntegrationPool(t)
	f := newCommerceFixture(t, pool, 1, 10)
	r := NewCommerceRepository(pool)
	ctx := domaincommerce.WithDeliveryCountry(context.Background(), "US")
	var productID int64
	if err := pool.QueryRow(ctx, `SELECT p.id FROM product_variants pv JOIN products p ON p.id=pv.product_id WHERE pv.id=$1`, f.variantID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO international_product_listings(product_id,country_code,status,export_purchase_price_cents,retail_price_minor) VALUES($1,'US','approved',700,900) ON CONFLICT (product_id,country_code) DO UPDATE SET status='approved',export_purchase_price_cents=700,retail_price_minor=900`, productID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE international_commerce_settings SET duty_minor=100,tax_minor=200,brokerage_minor=300 WHERE singleton`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `UPDATE international_commerce_settings SET duty_minor=0,tax_minor=0,brokerage_minor=0 WHERE singleton`)
	})
	quote, err := r.QuoteOrderForDelivery(ctx, f.userIDs[0], f.cartIDs[0], "", "10001")
	if err != nil {
		t.Fatal(err)
	}
	if quote.Currency != "USD" || quote.DDP == nil || quote.DDP.TotalMinor != quote.ShippingCents+600 || quote.TotalCents != quote.SubtotalCents+quote.DDP.TotalMinor {
		t.Fatalf("configured US quote mismatch: %+v", quote)
	}
	address := domaincommerce.AddressInput{RecipientName: "US QA", Phone: "+12125550100", Line1: "1 Test Street", City: "New York", State: "NY", PostalCode: "10001", CountryCode: "US"}
	order, err := r.CreateQuotedOrder(ctx, f.userIDs[0], f.cartIDs[0], "us-ddp-configured", address, "", quote.TotalCents)
	if err != nil {
		t.Fatal(err)
	}
	var currency, paymentCurrency string
	if err := pool.QueryRow(ctx, `SELECT currency,payment_currency FROM orders WHERE id=$1`, order.ID).Scan(&currency, &paymentCurrency); err != nil {
		t.Fatal(err)
	}
	if currency != "USD" || paymentCurrency != "USD" {
		t.Fatalf("order currencies = %s/%s; want USD/USD", currency, paymentCurrency)
	}
	var duty, tax, brokerage int
	if err := pool.QueryRow(ctx, `SELECT COALESCE(MAX(amount_minor) FILTER (WHERE component_type='duty'),0),COALESCE(MAX(amount_minor) FILTER (WHERE component_type='tax'),0),COALESCE(MAX(amount_minor) FILTER (WHERE component_type='brokerage'),0) FROM order_pricing_components WHERE order_id=$1`, order.ID).Scan(&duty, &tax, &brokerage); err != nil {
		t.Fatal(err)
	}
	if duty != 100 || tax != 200 || brokerage != 300 {
		t.Fatalf("persisted DDP components = %d/%d/%d", duty, tax, brokerage)
	}
	var paymentCurrencyAttempt string
	if err := pool.QueryRow(ctx, `SELECT currency FROM payment_attempts WHERE order_id=$1`, order.ID).Scan(&paymentCurrencyAttempt); err != nil {
		t.Fatal(err)
	}
	if paymentCurrencyAttempt != "USD" {
		t.Fatalf("payment attempt currency = %s; want USD", paymentCurrencyAttempt)
	}
}

func TestUSCheckoutIsFailClosedForNonLocalProviderUntilInternationalInputsAreReady(t *testing.T) {
	pool := openIntegrationPool(t)
	f := newCommerceFixture(t, pool, 1, 10)
	r := NewCommerceRepository(pool)
	r.SetInternationalPaymentProvider("paypal")
	ctx := domaincommerce.WithDeliveryCountry(context.Background(), "US")
	if _, err := r.QuoteOrderForDelivery(ctx, f.userIDs[0], f.cartIDs[0], "", "10001"); !errors.Is(err, domaincommerce.ErrInternationalCheckoutUnavailable) {
		t.Fatalf("US quote error=%v; want fail-closed international checkout error", err)
	}
	r.SetInternationalCheckoutReady(true)
	if _, err := r.QuoteOrderForDelivery(ctx, f.userIDs[0], f.cartIDs[0], "", "10001"); err != nil {
		t.Fatalf("explicitly enabled local verification quote error=%v", err)
	}
}

func TestUSCheckoutRejectsUnapprovedProductListing(t *testing.T) {
	pool := openIntegrationPool(t)
	f := newCommerceFixture(t, pool, 1, 10)
	r := NewCommerceRepository(pool)
	ctx := domaincommerce.WithDeliveryCountry(context.Background(), "US")
	if _, err := r.QuoteOrderForDelivery(ctx, f.userIDs[0], f.cartIDs[0], "", "10001"); !errors.Is(err, domaincommerce.ErrInternationalListingUnavailable) {
		t.Fatalf("unapproved US quote error=%v", err)
	}
}

func TestCouponQuoteMatchesOrderAndRetryConsumesOnce(t *testing.T) {
	pool := openIntegrationPool(t)
	f := newCommerceFixture(t, pool, 1, 10)
	r := NewCommerceRepository(pool)
	ctx := context.Background()
	var promotionID, couponID int64
	code := fmt.Sprintf("QA-%d", f.variantID)
	if err := pool.QueryRow(ctx, `INSERT INTO promotions(slug,name,discount_type,discount_value,status,ends_at) VALUES($1,'QA coupon','percentage',10,'active',NOW()+INTERVAL '1 hour') RETURNING id`, code).Scan(&promotionID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM promotion_usages WHERE promotion_id=$1`, promotionID)
		_, _ = pool.Exec(ctx, `DELETE FROM promotions WHERE id=$1`, promotionID)
	})
	if err := pool.QueryRow(ctx, `INSERT INTO coupons(promotion_id,code,usage_limit) VALUES($1,$2,1) RETURNING id`, promotionID, code).Scan(&couponID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE cart_items SET quantity=2 WHERE cart_id=$1`, f.cartIDs[0]); err != nil {
		t.Fatal(err)
	}
	quote, err := r.QuoteOrder(ctx, f.userIDs[0], f.cartIDs[0], code)
	if err != nil || quote.ItemCount != 2 || quote.DiscountCents != 200 || quote.TotalCents != 11700 {
		t.Fatalf("coupon quote=%+v error=%v", quote, err)
	}
	address := domaincommerce.AddressInput{RecipientName: "QA", Phone: "9000000000", Line1: "Test lane", City: "Pune", State: "MH", PostalCode: "411001", CountryCode: "IN"}
	order, err := r.CreateQuotedOrder(ctx, f.userIDs[0], f.cartIDs[0], "coupon-retry-check", address, code, quote.TotalCents)
	if err != nil || order.TotalCents != quote.TotalCents || order.DiscountCents != quote.DiscountCents {
		t.Fatalf("coupon order=%+v error=%v", order, err)
	}
	var merchandiseDiscount, shippingDiscount int64
	if err := pool.QueryRow(ctx, `SELECT SUM(oi.allocated_discount_cents)::bigint,o.shipping_discount_cents
		FROM orders o JOIN order_items oi ON oi.order_id=o.id WHERE o.id=$1 GROUP BY o.id`, order.ID).Scan(&merchandiseDiscount, &shippingDiscount); err != nil || merchandiseDiscount != 200 || shippingDiscount != 0 {
		t.Fatalf("placement discount snapshot merchandise=%d shipping=%d: %v", merchandiseDiscount, shippingDiscount, err)
	}
	retry, err := r.CreateQuotedOrder(ctx, f.userIDs[0], f.cartIDs[0], "coupon-retry-check", address, code, quote.TotalCents)
	if err != nil || retry.ID != order.ID {
		t.Fatalf("coupon retry=%+v error=%v", retry, err)
	}
	var couponUses, promotionUses, usages int
	if err := pool.QueryRow(ctx, `SELECT c.usage_count,p.usage_count,(SELECT COUNT(*) FROM promotion_usages WHERE coupon_id=c.id) FROM coupons c JOIN promotions p ON p.id=c.promotion_id WHERE c.id=$1`, couponID).Scan(&couponUses, &promotionUses, &usages); err != nil {
		t.Fatal(err)
	}
	if couponUses != 1 || promotionUses != 1 || usages != 1 {
		t.Fatalf("coupon uses=%d promotion uses=%d redemptions=%d; want once each", couponUses, promotionUses, usages)
	}
}

func TestCheckoutQuoteRejectsChangedPriceWithoutReservingStock(t *testing.T) {
	pool := openIntegrationPool(t)
	f := newCommerceFixture(t, pool, 2, 10)
	r := NewCommerceRepository(pool)
	ctx := context.Background()
	quote, err := r.QuoteOrder(ctx, f.userIDs[0], f.cartIDs[0], "")
	if err != nil || quote.TotalCents != 10900 {
		t.Fatalf("QuoteOrder()=%+v,%v; want total 10900", quote, err)
	}
	if _, err = r.QuoteOrder(ctx, f.userIDs[1], f.cartIDs[0], ""); !errors.Is(err, ports.ErrCartNotFound) {
		t.Fatalf("foreign cart quote error=%v; want cart not found", err)
	}
	if _, err = pool.Exec(ctx, `UPDATE product_variants SET price_cents=2000 WHERE id=$1`, f.variantID); err != nil {
		t.Fatal(err)
	}
	address := domaincommerce.AddressInput{RecipientName: "QA", Phone: "9000000000", Line1: "Test lane", City: "Pune", State: "MH", PostalCode: "411001", CountryCode: "IN"}
	_, err = r.CreateQuotedOrder(ctx, f.userIDs[0], f.cartIDs[0], "quote-change-check-123", address, "", quote.TotalCents)
	if !errors.Is(err, ports.ErrQuoteChanged) {
		t.Fatalf("CreateQuotedOrder() error=%v; want quote changed", err)
	}
	var available, reserved, orders int
	if err = pool.QueryRow(ctx, `SELECT available_quantity,reserved_quantity FROM inventory_stock WHERE variant_id=$1`, f.variantID).Scan(&available, &reserved); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE user_id=$1`, f.userIDs[0]).Scan(&orders); err != nil {
		t.Fatal(err)
	}
	if available != 10 || reserved != 0 || orders != 0 {
		t.Fatalf("rejected quote changed stock/order state: available=%d reserved=%d orders=%d", available, reserved, orders)
	}
	quote, err = r.QuoteOrder(ctx, f.userIDs[0], f.cartIDs[0], "")
	if err != nil {
		t.Fatal(err)
	}
	order, err := r.CreateQuotedOrder(ctx, f.userIDs[0], f.cartIDs[0], "quote-change-check-123", address, "", quote.TotalCents)
	if err != nil || order.TotalCents != quote.TotalCents {
		t.Fatalf("confirmed fresh quote order=%+v err=%v", order, err)
	}
	var eventID int64
	if err = pool.QueryRow(ctx, `SELECT id FROM outbox_events WHERE event_type='OrderCreated' AND aggregate_id=$1`, order.OrderNumber).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, _, err = r.PrepareOrderConfirmation(ctx, eventID, order.OrderNumber); err != nil {
			t.Fatal(err)
		}
	}
	var notices int
	if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM notifications WHERE source_event_id=$1`, eventID).Scan(&notices); err != nil {
		t.Fatal(err)
	}
	if notices != 1 {
		t.Fatalf("confirmation notifications=%d; want 1", notices)
	}
}
