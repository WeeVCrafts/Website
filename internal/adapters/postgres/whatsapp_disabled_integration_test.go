package postgres

import (
	"context"
	"testing"
)

func TestWhatsAppDisabledSkipsQueuedAndClaimsAlternateWhatsAppPhone(t *testing.T) {
	x := newMarketplaceFixtureWithPool(t, isolatedRolePool(t, false))
	ctx := context.Background()
	customerID := x.f.userIDs[0]

	if _, err := x.pool.Exec(ctx, `
		UPDATE users
		SET phone='+919876500001',
		    whatsapp_same_as_phone=false,
		    whatsapp_phone='+919876599999'
		WHERE id=$1`, customerID); err != nil {
		t.Fatal(err)
	}

	if _, err := x.pool.Exec(ctx, `
		INSERT INTO notifications(user_id,kind,title,body,link_url)
		VALUES
			($1,'order','Order shipped','Packed and dispatched',$2),
			($1,'support','Support reply','Your ticket was updated','/account/support')`,
		customerID, "/orders/"+x.order.OrderNumber); err != nil {
		t.Fatal(err)
	}

	repo := NewWhatsAppRepository(x.pool)
	job, claimed, err := repo.ClaimWhatsApp(ctx)
	if err != nil {
		t.Fatalf("claim whatsapp: %v", err)
	}
	if !claimed {
		t.Fatal("expected queued whatsapp row to be claimed")
	}
	if job.Phone != "+919876599999" {
		t.Fatalf("expected alternate whatsapp_phone '+919876599999', got %q", job.Phone)
	}

	skipped, err := repo.SkipDisabledWhatsApp(ctx, 100)
	if err != nil {
		t.Fatalf("skip disabled whatsapp: %v", err)
	}
	if skipped != 1 {
		t.Fatalf("expected 1 remaining queued whatsapp row skipped, got %d", skipped)
	}

	var remainingQueued int
	if err := x.pool.QueryRow(ctx, `SELECT count(*) FROM transactional_whatsapp WHERE status='queued'`).Scan(&remainingQueued); err != nil {
		t.Fatal(err)
	}
	if remainingQueued != 0 {
		t.Fatalf("expected 0 queued whatsapp rows after skip, got %d", remainingQueued)
	}

	var reason string
	if err := x.pool.QueryRow(ctx, `SELECT outcome_reason FROM transactional_whatsapp WHERE status='skipped' ORDER BY id DESC LIMIT 1`).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	if reason != "channel_disabled" {
		t.Fatalf("expected outcome_reason 'channel_disabled', got %q", reason)
	}
}
