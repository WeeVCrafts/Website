package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/wecratfs/commerce/internal/ports"
)

func TestMarketplacePhase2SellerAdminCancelAfter12hAndJobWake(t *testing.T) {
	x := newMarketplaceFixture(t)
	x.capture(t)
	ctx := context.Background()

	if err := x.repo.Act(ctx, x.f.ownerID, x.command("accept")); err != nil {
		t.Fatal(err)
	}
	quick := x.command("quick_pack")
	quick.Revision = 1
	quick.Key = fmt.Sprintf("phase2-qpack-%016d", x.order.ID)
	quick.Parcel = ports.Parcel{WeightGrams: 250, LengthCM: 12, WidthCM: 10, HeightCM: 8}
	if err := x.repo.Act(ctx, x.f.ownerID, quick); err != nil {
		t.Fatalf("quick_pack: %v", err)
	}

	viewSeller, err := x.repo.View(ctx, x.f.ownerID, x.order.OrderNumber)
	if err != nil || len(viewSeller.Packages) != 1 || len(viewSeller.Lines) != 1 {
		t.Fatalf("seller view after quick_pack: %+v err=%v", viewSeller, err)
	}
	if !viewSeller.Lines[0].CanCancel {
		t.Fatal("seller should be allowed to cancel pre-pickup line immediately")
	}

	// Simulate an order older than 12 hours to confirm the legacy 12h cutoff is gone
	// for seller/admin. Customer self-service ends when packing is complete.
	if _, err = x.pool.Exec(ctx, `UPDATE orders SET created_at=now()-interval '48 hours' WHERE id=$1`, x.order.ID); err != nil {
		t.Fatal(err)
	}
	viewCustomer, err := x.repo.View(ctx, x.f.userIDs[0], x.order.OrderNumber)
	if err != nil {
		t.Fatal(err)
	}
	if viewCustomer.Lines[0].CanCancel {
		t.Fatal("customer should not self-cancel after the parcel is ready to ship")
	}

	viewAdmin, err := x.repo.View(ctx, x.admin, x.order.OrderNumber)
	if err != nil || !viewAdmin.Lines[0].CanCancel {
		t.Fatalf("admin should be allowed to cancel pre-pickup line >12h old: err=%v", err)
	}

	pkgID := viewSeller.Packages[0].ID
	s, err := x.repo.ShippingOrder(ctx, pkgID)
	if err != nil {
		t.Fatal(err)
	}
	s.ProviderOrderID = 910000 + pkgID
	s.ProviderShipmentID = 920000 + pkgID
	s.AWB = fmt.Sprintf("PHASE2-AWB-%d", pkgID)
	s.ProviderStatus = "PICKUP SCHEDULED"
	if err = x.repo.SavePackage(ctx, pkgID, s.Shipment, ""); err != nil {
		t.Fatal(err)
	}

	cancel := x.command("cancel")
	cancel.ItemID = viewAdmin.Lines[0].ID
	cancel.Quantity = 3
	cancel.Key = fmt.Sprintf("phase2-cancel-%016d", x.order.ID)
	cancel.Reason = "Admin cancelled before courier pickup"
	if err = x.repo.Act(ctx, x.admin, cancel); err != nil {
		t.Fatalf("admin cancel >12h failed: %v", err)
	}

	var cancelJobID int64
	if err = x.pool.QueryRow(ctx, `SELECT j.id FROM marketplace_jobs j JOIN marketplace_cancellations c ON c.id=j.resource_id WHERE c.request_key=$1 AND j.kind='cancel_items'`, cancel.Key).Scan(&cancelJobID); err != nil {
		t.Fatal(err)
	}

	// Verify Run now (retry_job) works even when a job is queued in the future.
	if _, err = x.pool.Exec(ctx, `UPDATE marketplace_jobs SET available_at=now()+interval '20 minutes' WHERE id=$1`, cancelJobID); err != nil {
		t.Fatal(err)
	}
	retry := x.command("retry_job")
	retry.CaseID = cancelJobID
	retry.Reason = "Verify queued cancellation retry"
	if err = x.repo.Act(ctx, x.admin, retry); err != nil {
		t.Fatalf("retry_job on queued job failed: %v", err)
	}
	var nextRun time.Time
	if err = x.pool.QueryRow(ctx, `SELECT available_at FROM marketplace_jobs WHERE id=$1`, cancelJobID).Scan(&nextRun); err != nil {
		t.Fatal(err)
	}
	if time.Until(nextRun) > 5*time.Second {
		t.Fatalf("retry_job did not reset available_at to now: %v", nextRun)
	}

	// Push available_at into the future again and ensure SavePackage(CANCELED) wakes cancel_items immediately.
	if _, err = x.pool.Exec(ctx, `UPDATE marketplace_jobs SET available_at=now()+interval '20 minutes' WHERE id=$1`, cancelJobID); err != nil {
		t.Fatal(err)
	}
	s.ProviderStatus = "CANCELED"
	if err = x.repo.SavePackage(ctx, pkgID, s.Shipment, ""); err != nil {
		t.Fatal(err)
	}
	if err = x.pool.QueryRow(ctx, `SELECT available_at FROM marketplace_jobs WHERE id=$1`, cancelJobID).Scan(&nextRun); err != nil {
		t.Fatal(err)
	}
	if time.Until(nextRun) > 5*time.Second {
		t.Fatalf("SavePackage(CANCELED) did not wake cancel_items job: %v", nextRun)
	}
}

func TestMarketplacePhase2NDRLimitTrackingAndAnalytics(t *testing.T) {
	x := newMarketplaceFixture(t)
	x.capture(t)
	ctx := context.Background()

	if err := x.repo.Act(ctx, x.f.ownerID, x.command("accept")); err != nil {
		t.Fatal(err)
	}
	quick := x.command("quick_pack")
	quick.Revision = 1
	quick.Key = fmt.Sprintf("phase2-ndr-qpack-%d", x.order.ID)
	quick.Parcel = ports.Parcel{WeightGrams: 300, LengthCM: 12, WidthCM: 10, HeightCM: 8}
	if err := x.repo.Act(ctx, x.f.ownerID, quick); err != nil {
		t.Fatal(err)
	}
	view, err := x.repo.View(ctx, x.f.ownerID, x.order.OrderNumber)
	if err != nil {
		t.Fatal(err)
	}
	pkgID := view.Packages[0].ID

	// Record live scan history & EDD.
	edd := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	err = x.repo.SavePackageTracking(ctx, pkgID, ports.TrackingHistory{
		EstimatedDeliveryAt: &edd,
		Scans: []ports.TrackingScan{
			{Location: "Jaipur Hub", Activity: "Picked Up", Status: "PICKED UP", ScannedAt: time.Now().Add(-6 * time.Hour)},
			{Location: "Pune Hub", Activity: "Reached Destination Hub", Status: "OUT FOR DELIVERY", ScannedAt: time.Now().Add(-1 * time.Hour)},
		},
	})
	if err != nil {
		t.Fatalf("SavePackageTracking: %v", err)
	}

	// A failed delivery has a carrier waybill and the stored NDR status.
	if _, err = x.pool.Exec(ctx, `UPDATE marketplace_packages SET status='ndr',awb=$2 WHERE id=$1`, pkgID, fmt.Sprintf("QA-%d", pkgID)); err != nil {
		t.Fatal(err)
	}
	date := time.Now().In(time.FixedZone("IST", 19800)).AddDate(0, 0, 1)
	if date.Weekday() == time.Sunday {
		date = date.AddDate(0, 0, 1)
	}
	for attempt := 1; attempt <= 2; attempt++ {
		ndr := x.command("customer_ndr_reattempt")
		ndr.PackageID = pkgID
		ndr.PreferredDate = date.Format("2006-01-02")
		ndr.Reason = "Available after 5 PM"
		ndr.Key = fmt.Sprintf("cust-ndr-%016d-%d", pkgID, attempt)
		if err = x.repo.Act(ctx, x.f.userIDs[0], ndr); err != nil {
			t.Fatalf("customer NDR attempt %d failed: %v", attempt, err)
		}
		var actionID int64
		if err = x.pool.QueryRow(ctx, `SELECT id FROM marketplace_ndr_actions WHERE request_key=$1`, ndr.Key).Scan(&actionID); err != nil {
			t.Fatal(err)
		}
		if err = x.repo.ConfirmNDRAction(ctx, actionID); err != nil {
			t.Fatal(err)
		}
	}
	ndr3 := x.command("customer_ndr_reattempt")
	ndr3.PackageID = pkgID
	ndr3.PreferredDate = date.Format("2006-01-02")
	ndr3.Reason = "Available after 5 PM"
	ndr3.Key = fmt.Sprintf("cust-ndr-%016d-3", pkgID)
	if err = x.repo.Act(ctx, x.f.userIDs[0], ndr3); !errors.Is(err, ports.ErrInvalidState) {
		t.Fatalf("expected 3rd customer NDR self-service reattempt to be rejected with ErrInvalidState, got: %v", err)
	}

	// Verify Packing Video authorization + persistence + Ops Case Alert + Analytics MV refresh.
	if err = x.repo.SavePackingVideo(ctx, x.f.ownerID, x.order.ID, x.seller, pkgID, fmt.Sprintf("private/packing-videos/test-%d", pkgID), "pack.mp4", "video/mp4", 1024); err != nil {
		t.Fatalf("SavePackingVideo: %v", err)
	}
	if _, _, _, err = x.repo.PackingVideoObject(ctx, x.f.userIDs[0], func() int64 {
		v, _ := x.repo.View(ctx, x.f.userIDs[0], x.order.OrderNumber)
		if len(v.PackingVideos) == 0 {
			t.Fatal("packing video missing on customer view")
		}
		return v.PackingVideos[0].ID
	}()); err != nil {
		t.Fatalf("customer read of PackingVideoObject failed: %v", err)
	}

	var caseID int64
	if err = x.pool.QueryRow(ctx, `INSERT INTO marketplace_cases(order_id,seller_id,package_id,kind,reason) VALUES($1,$2,$3,'pickup_clearance','QA alert test') RETURNING id`, x.order.ID, x.seller, pkgID).Scan(&caseID); err != nil {
		t.Fatal(err)
	}
	alert, found, err := x.repo.LoadOpsAlert(ctx, caseID)
	if err != nil || !found || alert.CaseID != caseID {
		t.Fatalf("LoadOpsAlert: found=%t alert=%+v err=%v", found, alert, err)
	}

	// Both parcels retain the full checkout snapshot. Analytics must count the
	// seller's quote once, including any remainder from partial allocation.
	if _, err = x.pool.Exec(ctx, `UPDATE order_delivery_decisions SET estimate=jsonb_build_object('rate_cents',333) WHERE order_id=$1 AND seller_id=$2`, x.order.ID, x.seller); err != nil {
		t.Fatal(err)
	}
	if _, err = x.pool.Exec(ctx, `INSERT INTO marketplace_packages(order_id,seller_id,reference,pickup_location,weight_grams,length_cm,width_cm,height_cm,requested_by,request_hash,delivery_method,checkout_rate_cents)
		SELECT order_id,seller_id,reference||'-split',pickup_location,weight_grams,length_cm,width_cm,height_cm,requested_by,request_hash,'shiprocket',333 FROM marketplace_packages WHERE id=$1`, pkgID); err != nil {
		t.Fatal(err)
	}
	if err = x.repo.RefreshFulfillmentAnalytics(ctx); err != nil {
		t.Fatalf("RefreshFulfillmentAnalytics: %v", err)
	}
	analytics, err := x.repo.LoadFulfillmentAnalytics(ctx)
	if err != nil {
		t.Fatalf("LoadFulfillmentAnalytics: %v", err)
	}
	var packages, quoted int64
	for _, margin := range analytics.ShippingMargins {
		if margin.SellerID == x.seller {
			packages += margin.PackageCount
			quoted += margin.TotalQuotedCents
		}
	}
	if packages != 2 || quoted != 333 {
		t.Fatalf("shipping analytics: packages=%d quoted=%d, want 2 and 333", packages, quoted)
	}
}
