package postgres

import (
	"errors"
	"fmt"
	"testing"

	"github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

func TestPhotoDraftInitialStockSurvivesSubmissionAndApproval(t *testing.T) {
	pool := openIntegrationPool(t)
	fixture := newCommerceFixture(t, pool, 1, 4)
	ctx := t.Context()
	adminID := fixture.userIDs[0]
	if _, err := pool.Exec(ctx, `INSERT INTO user_roles(user_id,role_slug) VALUES($1,'super_admin')`, adminID); err != nil {
		t.Fatal(err)
	}
	catalog := NewCommerceRepository(pool)
	existing, err := catalog.GetSellerProduct(ctx, fixture.ownerID, fixture.productID)
	if err != nil {
		t.Fatal(err)
	}
	input := commerce.ProductDraftInput{
		Name: "Photo-first listing", Slug: existing.Slug + "-photo-first", SKU: existing.SKU + "-PHOTO",
		BrandSlug: existing.BrandSlug, BrandName: existing.BrandName, CategorySlug: existing.CategorySlug,
		CategoryName: existing.CategoryName, Description: "Seller uploaded a photo before choosing stock.", PriceCents: 149900,
	}
	draft, err := catalog.CreateDraft(ctx, fixture.ownerID, input)
	if err != nil || draft.Stock != 0 {
		t.Fatalf("photo draft stock = %d, error = %v", draft.Stock, err)
	}
	input.DraftStock = &commerce.DraftStockChange{VariantID: draft.VariantID, Before: 0, After: 2}
	for range 2 {
		saved, err := catalog.UpdateDraft(ctx, fixture.ownerID, draft.ID, input)
		if err != nil || saved.Stock != 2 {
			t.Fatalf("saved draft stock = %d, error = %v", saved.Stock, err)
		}
	}
	input.DraftStock = &commerce.DraftStockChange{VariantID: draft.VariantID, Before: 0, After: 9}
	if _, err := catalog.UpdateDraft(ctx, fixture.ownerID, draft.ID, input); !errors.Is(err, ports.ErrDraftStockConflict) {
		t.Fatalf("stale draft stock edit was not rejected: %v", err)
	}
	input.DraftStock = &commerce.DraftStockChange{VariantID: fixture.variantID, Before: 2, After: 9}
	if _, err := catalog.UpdateDraft(ctx, fixture.ownerID, draft.ID, input); !errors.Is(err, ports.ErrDraftStockConflict) {
		t.Fatalf("wrong variant stock edit was not rejected: %v", err)
	}
	if err := catalog.SubmitProduct(ctx, fixture.ownerID, draft.ID); err != nil {
		t.Fatal(err)
	}
	pending, err := catalog.ListPendingProducts(ctx, adminID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, product := range pending {
		found = found || product.ID == draft.ID && product.Stock == 2
	}
	if !found {
		t.Fatal("review queue did not contain the listing with 2 units")
	}
	if err := catalog.ApproveProduct(ctx, adminID, draft.ID, true, "Verified listing"); err != nil {
		t.Fatal(err)
	}
	input.DraftStock = &commerce.DraftStockChange{VariantID: draft.VariantID, Before: 2, After: 9}
	if _, err := catalog.UpdateDraft(ctx, fixture.ownerID, draft.ID, input); !errors.Is(err, ports.ErrDraftStockConflict) {
		t.Fatalf("published stock write was not rejected: %v", err)
	}
	approved, err := catalog.GetSellerProduct(ctx, fixture.ownerID, draft.ID)
	if err != nil || approved.Status != "approved" || approved.Stock != 2 {
		t.Fatalf("approved listing status = %q, stock = %d, error = %v", approved.Status, approved.Stock, err)
	}
	var adjustments int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM inventory_transactions WHERE variant_id=$1`, draft.VariantID).Scan(&adjustments)
	if err != nil || adjustments != 1 {
		t.Fatalf("expected one audited stock change, got %d, error = %v", adjustments, err)
	}
}

func TestPublishedSellerProductEditsApplyWithoutAnotherReview(t *testing.T) {
	pool := openIntegrationPool(t)
	f := newCommerceFixture(t, pool, 1, 4)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `INSERT INTO user_roles(user_id,role_slug) VALUES($1,'seller'),($2,'super_admin')`, f.ownerID, f.userIDs[0]); err != nil {
		t.Fatal(err)
	}
	catalog := NewCommerceRepository(pool)
	media := NewMediaRepository(pool)
	current, err := catalog.GetSellerProduct(ctx, f.ownerID, f.productID)
	if err != nil {
		t.Fatal(err)
	}
	// Keep an earlier proposal in the old workflow before the seller explicitly saves.
	if _, err := pool.Exec(ctx, `INSERT INTO listing_change_reviews(product_id) VALUES($1)`, f.productID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO listing_price_changes(product_id,variant_id,base_price,proposed_price)
		VALUES($1,$2,1000,1800)`, f.productID, f.variantID); err != nil {
		t.Fatal(err)
	}
	input := commerce.ProductDraftInput{Slug: current.Slug, BrandSlug: current.BrandSlug, BrandName: current.BrandName,
		CategorySlug: current.CategorySlug, CategoryName: current.CategoryName, Name: current.Name, Description: "Updated public description",
		SKU: current.SKU, PriceCents: 1200}
	saved, err := catalog.UpdateDraft(ctx, f.ownerID, f.productID, input)
	if err != nil || saved.Status != "approved" || saved.PriceCents != 1200 || saved.Description != input.Description {
		t.Fatalf("direct edit=%+v err=%v", saved, err)
	}
	if err := catalog.ReviewListingChange(ctx, f.userIDs[0], f.productID, 1, true, "Stale proposal"); !errors.Is(err, ports.ErrInvalidState) {
		t.Fatalf("a stale price proposal remained reviewable: %v", err)
	}

	optionInput := commerce.ProductVariantInput{Name: "New option", SKU: f.brandSlug + "-new", PriceCents: 1800, InitialStock: 1}
	option, err := catalog.CreateSellerProductVariant(ctx, f.ownerID, f.productID, optionInput)
	if err != nil || option.Status != "active" {
		t.Fatalf("new option=%+v err=%v", option, err)
	}
	optionInput.PriceCents = 2100
	updated, err := catalog.UpdateSellerProductVariant(ctx, f.ownerID, f.productID, option.ID, optionInput)
	if err != nil || updated.Status != "active" || updated.PriceCents != 2100 {
		t.Fatalf("updated option=%+v err=%v", updated, err)
	}
	if err := catalog.ArchiveSellerProductVariant(ctx, f.ownerID, f.productID, option.ID, "Discontinued option"); err != nil {
		t.Fatal(err)
	}
	review, err := catalog.ListingChange(ctx, f.userIDs[0], f.productID)
	if err != nil || review.State == "pending" || len(review.Prices) != 0 {
		t.Fatalf("new edits unexpectedly staged: %+v err=%v", review, err)
	}

	id, err := media.PrepareUpload(ctx, f.ownerID, f.productID, fmt.Sprintf("fixture-edit/%d", f.productID), "image/jpeg", 1200)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/media/products/%d", id)
	if _, err := media.FinalizeMedia(ctx, f.ownerID, id, path, "image/jpeg", 1200); err != nil {
		t.Fatal(err)
	}
	if _, err := media.GetPublicMedia(ctx, id); err != nil {
		t.Fatalf("published photo unavailable: %v", err)
	}
	if _, err := media.SetPrimaryProductMedia(ctx, f.ownerID, f.productID, id); err != nil {
		t.Fatal(err)
	}
	record, err := media.ClaimOwnedMedia(ctx, f.ownerID, id)
	if err != nil || record.Status != "deleting" {
		t.Fatalf("removal claim=%+v err=%v", record, err)
	}
	if err := media.MarkMediaDeleted(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := media.GetPublicMedia(ctx, id); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("removed photo still publicly reachable: %v", err)
	}
}
