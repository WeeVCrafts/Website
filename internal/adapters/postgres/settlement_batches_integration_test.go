package postgres

import (
	"context"
	"testing"
	"time"

	domain "github.com/wecratfs/commerce/internal/domain/commerce"
)

func TestReturnabilityHoldAndWednesdaySettlementBatches(t *testing.T) {
	x := newMarketplaceFixtureWithPool(t, isolatedRolePool(t, false))
	x.capture(t)
	ctx := context.Background()

	// Ensure seller product returnability defaults & custom return window persist accurately.
	days := 1
	draft, err := x.commerce.CreateDraft(ctx, x.f.ownerID, domain.ProductDraftInput{
		Name:             "Returnable Handloom Throw",
		BrandSlug:        x.f.brandSlug,
		CategorySlug:     x.f.category,
		CategoryName:     "Crafts",
		Description:      "Handwoven throw with 14 day return policy.",
		PriceCents:       150000,
		SKU:              "RET-THROW-001",
		InitialStock:     5,
		DeliveryLabel:    "5 days",
		PreparationDays:  &days,
		Returnable:       true,
		ReturnWindowDays: 14,
	})
	if err != nil {
		t.Fatalf("create returnable draft: %v", err)
	}
	gotProd, err := x.commerce.GetSellerProduct(ctx, x.f.ownerID, draft.ID)
	if err != nil {
		t.Fatalf("get seller product: %v", err)
	}
	if !gotProd.Returnable || gotProd.ReturnWindowDays != 14 {
		t.Fatalf("unexpected persisted return policy: returnable=%v window=%d", gotProd.Returnable, gotProd.ReturnWindowDays)
	}

	// Ensure order has delivered fulfillment & an open seller_ledger sale row.
	delivered8DaysAgo := time.Now().UTC().Add(-8 * 24 * time.Hour)
	if _, err := x.pool.Exec(ctx, `
		UPDATE orders SET status='delivered', lifecycle_status='completed', delivered_at=$2 WHERE id=$1`,
		x.order.ID, delivered8DaysAgo); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `
		INSERT INTO seller_fulfillments(order_id,seller_id,status,lifecycle_status,delivered_at)
		VALUES($1,$2,'delivered','delivered',$3)
		ON CONFLICT (order_id,seller_id) DO UPDATE SET status='delivered', lifecycle_status='delivered', delivered_at=$3`,
		x.order.ID, x.seller, delivered8DaysAgo); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `
		DELETE FROM marketplace_packages WHERE order_id=$1 AND seller_id=$2 AND status NOT IN ('delivered','cancelled')`,
		x.order.ID, x.seller); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `
		INSERT INTO seller_ledger(seller_id,order_id,entry_type,gross_cents,commission_cents,net_cents,status)
		SELECT $1,$2,'sale',200000,18000,182000,'open'
		WHERE NOT EXISTS(SELECT 1 FROM seller_ledger WHERE seller_id=$1 AND order_id=$2 AND status='open')`,
		x.seller, x.order.ID); err != nil {
		t.Fatal(err)
	}

	// Case 1: Returnable item with 14-day window delivered 8 days ago MUST wait until return window completes.
	if _, err := x.pool.Exec(ctx, `UPDATE order_items SET returnable=true, return_window_days=14 WHERE order_id=$1 AND seller_id=$2`, x.order.ID, x.seller); err != nil {
		t.Fatal(err)
	}
	var eligible bool
	if err := x.pool.QueryRow(ctx, `SELECT marketplace_payout_eligible($1,$2)`, x.order.ID, x.seller).Scan(&eligible); err != nil {
		t.Fatal(err)
	}
	if eligible {
		t.Fatal("expected returnable item inside 14-day window to remain ineligible at day 8")
	}

	studio := NewSellerStudioRepository(x.pool)
	metricsHold, err := studio.SellerControlMetrics(ctx, x.seller)
	if err != nil {
		t.Fatal(err)
	}
	if metricsHold.BankStatus != "missing" {
		t.Fatalf("expected missing bank status, got %q", metricsHold.BankStatus)
	}
	if metricsHold.OnHoldPayoutCents <= 0 || metricsHold.EligiblePayoutCents != 0 {
		t.Fatalf("expected on-hold balance while in return window, got onHold=%d eligible=%d", metricsHold.OnHoldPayoutCents, metricsHold.EligiblePayoutCents)
	}

	ist, _ := time.LoadLocation("Asia/Kolkata")
	wednesdayIST := time.Date(2026, 12, 16, 10, 0, 0, 0, ist) // Wednesday
	tuesdayIST := time.Date(2026, 12, 15, 10, 0, 0, 0, ist)   // Tuesday

	if created, err := CreateWeeklySettlementBatches(ctx, x.pool, wednesdayIST); err != nil || created != 0 {
		t.Fatalf("returnable order inside window must not batch on Wednesday: created=%d err=%v", created, err)
	}

	// Case 2: Non-returnable item delivered 8 days ago is matured after 7-day hold.
	if _, err := x.pool.Exec(ctx, `UPDATE order_items SET returnable=false, return_window_days=0 WHERE order_id=$1 AND seller_id=$2`, x.order.ID, x.seller); err != nil {
		t.Fatal(err)
	}
	if err := x.pool.QueryRow(ctx, `SELECT marketplace_payout_eligible($1,$2)`, x.order.ID, x.seller).Scan(&eligible); err != nil {
		t.Fatal(err)
	}
	if !eligible {
		t.Fatal("expected non-returnable item delivered 8 days ago to be payout-eligible")
	}
	metricsReady, err := studio.SellerControlMetrics(ctx, x.seller)
	if err != nil {
		t.Fatal(err)
	}
	if metricsReady.EligiblePayoutCents <= 0 {
		t.Fatalf("expected positive EligiblePayoutCents for matured non-returnable order, got %+v", metricsReady)
	}

	// Non-Wednesday should do nothing.
	if created, err := CreateWeeklySettlementBatches(ctx, x.pool, tuesdayIST); err != nil || created != 0 {
		t.Fatalf("non-Wednesday run should create 0 batches, got created=%d err=%v", created, err)
	}

	// Wednesday IST auto-creates a pending settlement batch with prepared_by NULL.
	created, err := CreateWeeklySettlementBatches(ctx, x.pool, wednesdayIST)
	if err != nil || created != 1 {
		t.Fatalf("expected 1 Wednesday batch created, got created=%d err=%v", created, err)
	}
	var status string
	var preparedBy *int64
	if err := x.pool.QueryRow(ctx, `SELECT status, prepared_by FROM seller_settlements WHERE seller_id=$1 ORDER BY id DESC LIMIT 1`, x.seller).Scan(&status, &preparedBy); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || preparedBy != nil {
		t.Fatalf("expected pending automated batch with NULL prepared_by, got status=%q preparedBy=%v", status, preparedBy)
	}
}
