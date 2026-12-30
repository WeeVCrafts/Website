package postgres

import (
	"context"
	"fmt"
	domain "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
	"testing"
	"time"
)

func policyFixture(t *testing.T) (marketplaceFixture, int64, int64) {
	t.Helper()
	x := newMarketplaceFixture(t)
	ctx := context.Background()
	if _, err := x.pool.Exec(ctx, `UPDATE marketplace_policy_settings SET published_at=now(),shipping_mode='off',pilot_user_id=NULL,pilot_variant_id=NULL,pilot_order_id=NULL WHERE id`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = x.pool.Exec(context.Background(), `UPDATE marketplace_policy_settings SET published_at=NULL,shipping_mode='off',pilot_user_id=NULL,pilot_variant_id=NULL,pilot_order_id=NULL WHERE id`)
	})
	if _, err := x.pool.Exec(ctx, `UPDATE products SET returnable=true,return_window_days=7 WHERE id=$1`, x.f.productID); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `UPDATE product_variants SET price_cents=30000,return_class='textile_craft' WHERE id=$1`, x.f.variantID); err != nil {
		t.Fatal(err)
	}
	var cart int64
	if err := x.pool.QueryRow(ctx, `INSERT INTO carts(user_id,expires_at) VALUES($1,now()+interval '1 day') RETURNING id`, x.f.userIDs[0]).Scan(&cart); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `INSERT INTO cart_items(cart_id,variant_id,quantity) VALUES($1,$2,2)`, cart, x.f.variantID); err != nil {
		t.Fatal(err)
	}
	var err error
	x.order, err = x.commerce.CreateOrder(ctx, x.f.userIDs[0], cart, fmt.Sprintf("policy-checkout-%d", time.Now().UnixNano()), domain.AddressInput{RecipientName: "Fixture buyer", Phone: "9000000000", Line1: "Fixture lane", City: "Pune", State: "MH", PostalCode: "411001", CountryCode: "IN"})
	if err != nil {
		t.Fatal(err)
	}
	x.capture(t)
	var item, parcel int64
	if err = x.pool.QueryRow(ctx, `SELECT id FROM order_items WHERE order_id=$1`, x.order.ID).Scan(&item); err != nil {
		t.Fatal(err)
	}
	if err = x.pool.QueryRow(ctx, `INSERT INTO marketplace_packages(order_id,seller_id,reference,pickup_location,weight_grams,length_cm,width_cm,height_cm,requested_by,status,delivered_at) VALUES($1,$2,$3,'Fixture Depot',500,15,12,8,$4,'delivered',now()-interval '1 hour') RETURNING id`, x.order.ID, x.seller, fmt.Sprintf("fixture-delivered-%d", x.order.ID), x.f.ownerID).Scan(&parcel); err != nil {
		t.Fatal(err)
	}
	if _, err = x.pool.Exec(ctx, `INSERT INTO marketplace_package_items(package_id,order_item_id,quantity) VALUES($1,$2,2)`, parcel, item); err != nil {
		t.Fatal(err)
	}
	if _, err = x.pool.Exec(ctx, `UPDATE seller_fulfillments SET status='delivered',lifecycle_status='delivered',delivered_at=now()-interval '1 hour' WHERE order_id=$1`, x.order.ID); err != nil {
		t.Fatal(err)
	}
	return x, item, parcel
}

func submitPolicyClaim(t *testing.T, x marketplaceFixture, item, parcel int64, kind string) ports.MarketplaceCommand {
	t.Helper()
	c := ports.MarketplaceCommand{Action: "submit_claim", Number: x.order.OrderNumber, SellerID: x.seller, ItemID: item, PackageID: parcel, Quantity: 1, Kind: kind, Reason: "Fixture claim with sufficient inspection context", Key: fmt.Sprintf("policy-claim-%d-%s", x.order.ID, kind)}
	if err := x.repo.Act(context.Background(), x.f.userIDs[0], c); err != nil {
		t.Fatal(err)
	}
	if err := x.pool.QueryRow(context.Background(), `SELECT id FROM marketplace_claims WHERE request_key=$1`, c.Key).Scan(&c.CaseID); err != nil {
		t.Fatal(err)
	}
	c.Action = "claim_status"
	return c
}
func inspectPolicyClaim(t *testing.T, x marketplaceFixture, c ports.MarketplaceCommand) {
	t.Helper()
	ctx := context.Background()
	c.Status = "approved"
	c.EvidenceException = "Fixture staff reviewed alternative evidence and verified this claim"
	if err := x.repo.Act(ctx, x.admin, c); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `UPDATE marketplace_claims SET status='pickup_pending',return_reference='WC-RET-'||id,return_status='RTO DELIVERED' WHERE id=$1`, c.CaseID); err != nil {
		t.Fatal(err)
	}
	c.Status = "received"
	if err := x.repo.Act(ctx, x.admin, c); err == nil {
		t.Fatal("reverse shipment sent back to its buyer origin counted as seller receipt")
	}
	if _, err := x.pool.Exec(ctx, `UPDATE marketplace_claims SET return_status='DELIVERED' WHERE id=$1`, c.CaseID); err != nil {
		t.Fatal(err)
	}
	if err := x.repo.Act(ctx, x.admin, c); err != nil {
		t.Fatal(err)
	}
	c.Status = "inspected"
	c.InspectionPassed = true
	c.Restock = true
	if err := x.repo.Act(ctx, x.admin, c); err != nil {
		t.Fatal(err)
	}
}

func TestPolicyCreditIssuanceInspectionAndIdempotency(t *testing.T) {
	x, item, parcel := policyFixture(t)
	ctx := context.Background()
	c := submitPolicyClaim(t, x, item, parcel, "change_of_mind")
	c.Status = "completed"
	if err := x.repo.Act(ctx, x.admin, c); err == nil {
		t.Fatal("issued before inspection")
	}
	inspectPolicyClaim(t, x, c)
	c.Status = "completed"
	for i := 0; i < 2; i++ {
		if err := x.repo.Act(ctx, x.admin, c); err != nil {
			t.Fatal(err)
		}
	}
	var grants int
	var amount int64
	if err := x.pool.QueryRow(ctx, `SELECT count(*),COALESCE(sum(amount_cents),0) FROM store_credit_grants WHERE claim_id=$1`, c.CaseID).Scan(&grants, &amount); err != nil || grants != 1 || amount != 10000 {
		t.Fatalf("credit issuance %d %d %v", grants, amount, err)
	}
	if err := x.repo.IssueInvoices(ctx, x.order.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := x.repo.IssueClaimCreditNote(ctx, c.CaseID); err != nil {
			t.Fatal(err)
		}
	}
	var notes int
	if err := x.pool.QueryRow(ctx, `SELECT count(*) FROM marketplace_credit_notes WHERE claim_id=$1`, c.CaseID).Scan(&notes); err != nil || notes != 1 {
		t.Fatalf("credit note %d %v", notes, err)
	}
}

func TestPolicyClaimCanResolveWithoutPhysicalReturnWhenAdminRecordsEconomics(t *testing.T) {
	x, item, parcel := policyFixture(t)
	ctx := context.Background()
	c := submitPolicyClaim(t, x, item, parcel, "change_of_mind")
	c.Status = "approved"
	c.RecoveryValueCents = 8000
	c.ReturnShippingCostCents = 12500
	c.PhysicalReturnRequired = false
	c.Reason = "Recovery value is lower than the estimated reverse shipping cost"
	if err := x.repo.Act(ctx, x.admin, c); err != nil {
		t.Fatal(err)
	}
	c.Status = "completed"
	if err := x.repo.Act(ctx, x.admin, c); err != nil {
		t.Fatal(err)
	}
	var status string
	var recovery, shipping int64
	var required bool
	if err := x.pool.QueryRow(ctx, `SELECT status,recovery_value_cents,return_shipping_cost_cents,physical_return_required FROM marketplace_claims WHERE id=$1`, c.CaseID).Scan(&status, &recovery, &shipping, &required); err != nil {
		t.Fatal(err)
	}
	if status != "completed" || recovery != 8000 || shipping != 12500 || required {
		t.Fatalf("unexpected no-return decision: status=%q recovery=%d shipping=%d required=%t", status, recovery, shipping, required)
	}
}

func TestPolicyClaimsBoundToDeliveredPackageAndWindow(t *testing.T) {
	x, item, parcel := policyFixture(t)
	ctx := context.Background()
	if _, err := x.pool.Exec(ctx, `UPDATE marketplace_packages SET delivered_at=now()-interval '49 hours' WHERE id=$1`, parcel); err != nil {
		t.Fatal(err)
	}
	c := ports.MarketplaceCommand{Action: "submit_claim", Number: x.order.OrderNumber, SellerID: x.seller, ItemID: item, PackageID: parcel, Quantity: 1, Kind: "damage", Reason: "Fixture attempted claim outside the deadline", Key: fmt.Sprintf("late-policy-claim-%d", x.order.ID)}
	if err := x.repo.Act(ctx, x.f.userIDs[0], c); err == nil {
		t.Fatal("late damage claim accepted")
	}
	c.Kind = "change_of_mind"
	if err := x.repo.Act(ctx, x.f.userIDs[0], c); err != nil {
		t.Fatal(err)
	}
	c.PackageID = parcel + 99999
	c.Key += "other"
	if err := x.repo.Act(ctx, x.f.userIDs[0], c); err == nil {
		t.Fatal("unrelated package accepted")
	}
}

func TestPolicyReplacementRequiresApprovedStockAndInspection(t *testing.T) {
	x, item, parcel := policyFixture(t)
	ctx := context.Background()
	c := submitPolicyClaim(t, x, item, parcel, "damage")
	inspectPolicyClaim(t, x, c)
	c.Action = "prepare_replacement"
	c.Parcel = ports.Parcel{WeightGrams: 500, LengthCM: 15, WidthCM: 12, HeightCM: 8}
	c.QCEvidence = "Fixture private quality check confirms correct replacement"
	if err := x.repo.Act(ctx, x.f.userIDs[1], c); err == nil {
		t.Fatal("another customer prepared replacement")
	}
	for i := 0; i < 2; i++ {
		if err := x.repo.Act(ctx, x.f.ownerID, c); err != nil {
			t.Fatal(err)
		}
	}
	var packages int
	if err := x.pool.QueryRow(ctx, `SELECT count(*) FROM marketplace_packages WHERE replacement_claim_id=$1`, c.CaseID).Scan(&packages); err != nil || packages != 1 {
		t.Fatalf("replacement duplicated %d %v", packages, err)
	}
	var fakeCaptures int
	if err := x.pool.QueryRow(ctx, `SELECT count(*) FROM payment_attempts WHERE order_id=$1`, x.order.ID).Scan(&fakeCaptures); err != nil || fakeCaptures != 1 {
		t.Fatalf("replacement fabricated payment %d %v", fakeCaptures, err)
	}
}

func TestPolicyEvidenceStaysPrivateUntilExplicitSellerSharing(t *testing.T) {
	x, item, parcel := policyFixture(t)
	c := submitPolicyClaim(t, x, item, parcel, "damage")
	ctx := context.Background()
	if err := x.repo.SaveClaimEvidence(ctx, x.f.userIDs[0], c.CaseID, fmt.Sprintf("private/fixture-%d", c.CaseID), "unboxing.mp4", "video/mp4", 24); err != nil {
		t.Fatal(err)
	}
	var evidence int64
	if err := x.pool.QueryRow(ctx, `SELECT id FROM marketplace_claim_evidence WHERE claim_id=$1`, c.CaseID).Scan(&evidence); err != nil {
		t.Fatal(err)
	}
	for _, user := range []int64{x.f.ownerID, x.f.userIDs[1]} {
		if _, _, _, err := x.repo.ClaimEvidenceObject(ctx, user, evidence); err == nil {
			t.Fatal("private evidence exposed")
		}
	}
	for _, user := range []int64{x.f.userIDs[0], x.admin} {
		if _, _, _, err := x.repo.ClaimEvidenceObject(ctx, user, evidence); err != nil {
			t.Fatal(err)
		}
	}
	c.Action = "share_claim_evidence"
	if err := x.repo.Act(ctx, x.admin, c); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := x.repo.ClaimEvidenceObject(ctx, x.f.ownerID, evidence); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := x.repo.ClaimEvidenceObject(ctx, x.f.userIDs[1], evidence); err == nil {
		t.Fatal("sharing exposed evidence to other buyer")
	}
}

func TestOpeningConfirmationDisablesReturnsAndBlocksNonReturnableClaims(t *testing.T) {
	x, item, parcel := policyFixture(t)
	ctx := context.Background()

	viewBefore, err := x.repo.ViewPage(ctx, x.f.userIDs[0], x.order.OrderNumber, 0, 0, "")
	if err != nil || len(viewBefore.Lines) != 1 || !viewBefore.Lines[0].CanConfirmOpening || !viewBefore.Lines[0].CanReturn || !viewBefore.Lines[0].Returnable {
		t.Fatalf("unexpected initial line view: %+v err=%v", viewBefore.Lines, err)
	}

	okCmd := ports.MarketplaceCommand{
		Action:           "confirm_opening_ok",
		Number:           x.order.OrderNumber,
		ItemID:           item,
		MediaKey:         fmt.Sprintf("private/opening-videos/test-%d", item),
		MediaFilename:    "unbox-ok.mp4",
		MediaContentType: "video/mp4",
		MediaSizeBytes:   2048,
	}
	if err := x.repo.Act(ctx, x.f.userIDs[0], okCmd); err != nil {
		t.Fatalf("confirm_opening_ok failed: %v", err)
	}
	viewAfter, err := x.repo.ViewPage(ctx, x.f.userIDs[0], x.order.OrderNumber, 0, 0, "")
	if err != nil || len(viewAfter.Lines) != 1 || viewAfter.Lines[0].CanConfirmOpening || viewAfter.Lines[0].CanReturn || viewAfter.Lines[0].OpeningStatus != "confirmed_ok" || viewAfter.Lines[0].OpeningVideoName != "unbox-ok.mp4" {
		t.Fatalf("expected opening confirmed and returns disabled, got %+v err=%v", viewAfter.Lines, err)
	}
	if _, _, _, err := x.repo.OpeningVideoObject(ctx, x.f.userIDs[0], item); err != nil {
		t.Fatalf("buyer could not access own opening video: %v", err)
	}
	if _, _, _, err := x.repo.OpeningVideoObject(ctx, x.f.ownerID, item); err == nil {
		t.Fatal("seller should not access private buyer opening video")
	}
	for _, kind := range []string{"change_of_mind", "damage"} {
		claimCmd := ports.MarketplaceCommand{
			Action: "submit_claim", Number: x.order.OrderNumber, SellerID: x.seller, ItemID: item, PackageID: parcel,
			Quantity: 1, Kind: kind, Reason: "Attempt claim after customer selected opening OK", Key: fmt.Sprintf("after-ok-%d-%s", x.order.ID, kind),
		}
		if err := x.repo.Act(ctx, x.f.userIDs[0], claimCmd); err == nil {
			t.Fatalf("submit_claim %s succeeded after confirm_opening_ok", kind)
		}
	}

	// Non-returnable item must never permit self-serve submit_claim and exposes CanReturn=false.
	x2 := newMarketplaceFixture(t)
	if _, err := x2.pool.Exec(ctx, `UPDATE marketplace_policy_settings SET published_at=now(),shipping_mode='off',pilot_user_id=NULL,pilot_variant_id=NULL,pilot_order_id=NULL WHERE id`); err != nil {
		t.Fatal(err)
	}
	if _, err := x2.pool.Exec(ctx, `UPDATE products SET returnable=false,return_window_days=0 WHERE id=$1`, x2.f.productID); err != nil {
		t.Fatal(err)
	}
	var cart2 int64
	if err := x2.pool.QueryRow(ctx, `INSERT INTO carts(user_id,expires_at) VALUES($1,now()+interval '1 day') RETURNING id`, x2.f.userIDs[0]).Scan(&cart2); err != nil {
		t.Fatal(err)
	}
	if _, err := x2.pool.Exec(ctx, `INSERT INTO cart_items(cart_id,variant_id,quantity) VALUES($1,$2,1)`, cart2, x2.f.variantID); err != nil {
		t.Fatal(err)
	}
	x2.order, err = x2.commerce.CreateOrder(ctx, x2.f.userIDs[0], cart2, fmt.Sprintf("nonret-checkout-%d", time.Now().UnixNano()), domain.AddressInput{RecipientName: "Fixture buyer", Phone: "9000000000", Line1: "Fixture lane", City: "Pune", State: "MH", PostalCode: "411001", CountryCode: "IN"})
	if err != nil {
		t.Fatal(err)
	}
	x2.capture(t)
	var item2, parcel2 int64
	if err = x2.pool.QueryRow(ctx, `SELECT id FROM order_items WHERE order_id=$1`, x2.order.ID).Scan(&item2); err != nil {
		t.Fatal(err)
	}
	if err = x2.pool.QueryRow(ctx, `INSERT INTO marketplace_packages(order_id,seller_id,reference,pickup_location,weight_grams,length_cm,width_cm,height_cm,requested_by,status,delivered_at) VALUES($1,$2,$3,'Fixture Depot',500,15,12,8,$4,'delivered',now()-interval '1 hour') RETURNING id`, x2.order.ID, x2.seller, fmt.Sprintf("nonret-delivered-%d", x2.order.ID), x2.f.ownerID).Scan(&parcel2); err != nil {
		t.Fatal(err)
	}
	if _, err = x2.pool.Exec(ctx, `INSERT INTO marketplace_package_items(package_id,order_item_id,quantity) VALUES($1,$2,1)`, parcel2, item2); err != nil {
		t.Fatal(err)
	}
	if _, err = x2.pool.Exec(ctx, `UPDATE seller_fulfillments SET status='delivered',lifecycle_status='delivered',delivered_at=now()-interval '1 hour' WHERE order_id=$1`, x2.order.ID); err != nil {
		t.Fatal(err)
	}
	viewNonRet, err := x2.repo.ViewPage(ctx, x2.f.userIDs[0], x2.order.OrderNumber, 0, 0, "")
	if err != nil || len(viewNonRet.Lines) != 1 || viewNonRet.Lines[0].Returnable || viewNonRet.Lines[0].CanReturn || !viewNonRet.Lines[0].CanConfirmOpening {
		t.Fatalf("unexpected non-returnable line state: %+v err=%v", viewNonRet.Lines, err)
	}
	nonRetClaim := ports.MarketplaceCommand{
		Action: "submit_claim", Number: x2.order.OrderNumber, SellerID: x2.seller, ItemID: item2, PackageID: parcel2,
		Quantity: 1, Kind: "damage", Reason: "Attempt direct claim on non-returnable craft item", Key: fmt.Sprintf("nonret-claim-%d", x2.order.ID),
	}
	if err := x2.repo.Act(ctx, x2.f.userIDs[0], nonRetClaim); err == nil {
		t.Fatal("non-returnable item must direct buyer to Support with video proof instead of self-serve claim")
	}
}
