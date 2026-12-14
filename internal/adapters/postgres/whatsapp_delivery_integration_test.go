package postgres

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/wecratfs/commerce/internal/ports"
)

func TestWhatsAppDeliveryTrackingMonotonicAndRoleEvents(t *testing.T) {
	x := newMarketplaceFixtureWithPool(t, isolatedRolePool(t, false))
	x.capture(t)
	ctx := context.Background()
	customerID := x.f.userIDs[0]
	sellerOwnerID := x.f.ownerID

	if _, err := x.pool.Exec(ctx, `UPDATE users SET phone='+919876500010' WHERE id=$1`, customerID); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `UPDATE users SET phone='+919876500020' WHERE id=$1`, sellerOwnerID); err != nil {
		t.Fatal(err)
	}

	// Unpaid Order received must not queue paid WhatsApp.
	if _, _, err := x.commerce.PrepareOrderConfirmation(ctx, 0, x.order.OrderNumber); err != nil && !strings.Contains(err.Error(), "duplicate") {
		// Direct insert simulating Order received
		if _, e := x.pool.Exec(ctx, `INSERT INTO notifications(user_id,kind,title,body,link_url) VALUES($1,'order','Order received','Draft unpaid order',$2)`, customerID, "/orders/"+x.order.OrderNumber); e != nil {
			t.Fatal(e)
		}
	}

	// Create Shiprocket package and check in_transit scan is skipped while picked_up and booked_seller queue with AWB details.
	var pkgID int64
	if err := x.pool.QueryRow(ctx, `
		INSERT INTO marketplace_packages(order_id,seller_id,reference,pickup_location,weight_grams,length_cm,width_cm,height_cm,requested_by,delivery_method,courier,awb,pickup_reference,label_url,status)
		VALUES($1,$2,$3,'Studio',500,10,10,10,$4,'shiprocket','Delhivery','AWB998877','PK123','https://label.example/1.pdf','pickup_scheduled')
		RETURNING id`, x.order.ID, x.seller, fmt.Sprintf("PKG-%d", x.order.ID), sellerOwnerID).Scan(&pkgID); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `UPDATE marketplace_packages SET status='picked_up' WHERE id=$1`, pkgID); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `UPDATE marketplace_packages SET status='in_transit' WHERE id=$1`, pkgID); err != nil {
		t.Fatal(err)
	}

	// Clear Order received if created via fixture capture; inspect queued rows.
	var receivedCount, inTransitCount int
	if err := x.pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE update_label='Order received'),
		count(*) FILTER (WHERE update_label='Package in transit')
		FROM transactional_whatsapp WHERE user_id=$1`, customerID).Scan(&receivedCount, &inTransitCount); err != nil {
		t.Fatal(err)
	}
	if receivedCount != 0 || inTransitCount != 0 {
		t.Fatalf("expected Order received and Shiprocket in_transit suppressed, got received=%d in_transit=%d", receivedCount, inTransitCount)
	}

	repo := NewWhatsAppRepository(x.pool)
	job, claimed, err := repo.ClaimWhatsApp(ctx)
	if err != nil || !claimed {
		t.Fatalf("expected queued shipped job claimed, got claimed=%v err=%v", claimed, err)
	}
	if job.EventType != "package.shipped" || !strings.Contains(job.Details, "Delhivery") || !strings.Contains(job.Details, "AWB998877") {
		t.Fatalf("expected enriched package.shipped details, got event=%q details=%q", job.EventType, job.Details)
	}

	wamid := fmt.Sprintf("wamid.fixture-%d", job.ID)
	if err := repo.FinishWhatsApp(ctx, job.ID, ports.WhatsAppResult{Outcome: "accepted", ProviderID: wamid, ProviderName: "metacloud"}); err != nil {
		t.Fatalf("finish whatsapp: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	for _, ev := range []ports.WhatsAppDeliveryEvent{
		{ProviderMessageID: wamid, State: "sent", At: now},
		{ProviderMessageID: wamid, State: "read", At: now.Add(2 * time.Minute)},
		{ProviderMessageID: wamid, State: "delivered", At: now.Add(3 * time.Minute)}, // out-of-order regression must be ignored
		{ProviderMessageID: "wamid.unknown", State: "delivered", At: now},              // unknown wamid cleanly ignored
	} {
		if err := repo.RecordWhatsAppDeliveryEvent(ctx, ev); err != nil {
			t.Fatalf("record delivery event %+v: %v", ev, err)
		}
	}

	var provider, deliveryStatus string
	if err := x.pool.QueryRow(ctx, `SELECT provider_name, delivery_status FROM transactional_whatsapp WHERE id=$1`, job.ID).Scan(&provider, &deliveryStatus); err != nil {
		t.Fatal(err)
	}
	if provider != "metacloud" || deliveryStatus != "read" {
		t.Fatalf("expected metacloud/read, got %q/%q", provider, deliveryStatus)
	}

	// Verify settlement batch paid queues seller notification dynamically (following 2-person approval controls).
	superAdmin := roleFixture(t, x.pool, "super_admin")
	var payeeID int64
	if err := x.pool.QueryRow(ctx, `
		INSERT INTO seller_payout_payee_versions(seller_id,version,account_holder,bank_name,account_last4,routing_code,verification_note,evidence_key,evidence_type,evidence_bytes,evidence_sha256,prepared_by,verified_by,verified_at)
		VALUES($1,1,'Test Maker','State Bank','1234','SBIN0001234','Verified studio bank proof',$2,'application/pdf',1024,$3,$4,$5,now())
		RETURNING id`, x.seller, fmt.Sprintf("private/payee-%d", x.order.ID), strings.Repeat("a", 64), x.admin, superAdmin).Scan(&payeeID); err != nil {
		t.Fatal(err)
	}
	var batchID int64
	if err := x.pool.QueryRow(ctx, `
		INSERT INTO seller_settlements(seller_id,period_start,period_end,gross_cents,commission_cents,net_cents,status,reference,manual_controls_version,prepared_by,payee_version_id)
		VALUES($1,current_date,current_date,10000,900,9100,'pending',$2,1,$3,$4) RETURNING id`, x.seller, fmt.Sprintf("SETTLE-%d-TEST", x.order.ID), x.admin, payeeID).Scan(&batchID); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `
		UPDATE seller_settlements
		SET status='paid',
		    approved_by=$2,
		    approved_at=now(),
		    approved_ledger_hash=$3,
		    transfer_amount_cents=9100,
		    transfer_date=current_date,
		    bank_reference=$4,
		    transfer_evidence_key=$5,
		    transfer_evidence_type='application/pdf',
		    transfer_evidence_bytes=1024,
		    transfer_evidence_sha256=$3,
		    transfer_submitted_by=$6,
		    transfer_submitted_at=now(),
		    paid_by=$2,
		    paid_at=now()
		WHERE id=$1`, batchID, superAdmin, strings.Repeat("b", 64), fmt.Sprintf("UTR-%d", batchID), fmt.Sprintf("private/transfer-%d", batchID), x.admin); err != nil {
		t.Fatal(err)
	}
	var settleEvent, settleDetail string
	if err := x.pool.QueryRow(ctx, `SELECT event_type, detail_text FROM transactional_whatsapp WHERE user_id=$1 AND event_type='settlement.paid'`, sellerOwnerID).Scan(&settleEvent, &settleDetail); err != nil {
		t.Fatalf("expected seller settlement.paid whatsapp queued: %v", err)
	}
	if !strings.Contains(settleDetail, "₹91.00") {
		t.Fatalf("expected formatted INR amount in settlement detail, got %q", settleDetail)
	}
}
