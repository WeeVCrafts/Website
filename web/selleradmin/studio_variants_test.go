package selleradmin

import (
	"bytes"
	"strings"
	"testing"

	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func TestStudioProductsAndFormVariantUX(t *testing.T) {
	base := viewmodels.SellerAdminPage{
		Active:          "products",
		CSRFToken:       "csrf-token",
		CanProductWrite: true,
		Products: []viewmodels.SellerAdminProduct{
			{
				ID:           "42",
				Name:         "Handwoven Saree",
				SKU:          "WC-SAR-1",
				Category:     "Sarees",
				Price:        "INR 999.00",
				PriceRange:   "INR 999.00 – INR 1,499.00",
				VariantCount: 3,
				Variants:     "3",
				Stock:        "12",
				Status:       "approved",
				Buyability:   "3 of 3 options ready to buy",
			},
		},
	}
	var listBuf bytes.Buffer
	if err := StudioProducts(base).Render(t.Context(), &listBuf); err != nil {
		t.Fatal(err)
	}
	listHTML := listBuf.String()
	for _, want := range []string{
		"3 variants",
		"Variants (3)",
		"INR 999.00 – INR 1,499.00",
		"/seller-admin/products/42/edit?step=3#product-variants",
	} {
		if !strings.Contains(listHTML, want) {
			t.Errorf("StudioProducts missing %q", want)
		}
	}

	var newBuf bytes.Buffer
	newForm := viewmodels.SellerProductForm{
		Action:        "/seller-admin/products",
		DraftVariants: []viewmodels.DraftVariantFormRow{{Name: "Peacock Blue", PriceRupees: "1599", InitialStock: "5"}},
	}
	if err := StudioProductForm(base, newForm).Render(t.Context(), &newBuf); err != nil {
		t.Fatal(err)
	}
	newHTML := newBuf.String()
	for _, want := range []string{
		`name="initial_variant_name"`,
		`data-draft-variants`,
		`name="variant_row_name[]"`,
		`value="Peacock Blue"`,
		`id="product-variants"`,
	} {
		if !strings.Contains(newHTML, want) {
			t.Errorf("new StudioProductForm missing %q", want)
		}
	}

	var editBuf bytes.Buffer
	editForm := viewmodels.SellerProductForm{
		ID:                  "42",
		Status:              "approved",
		Action:              "/seller-admin/products/42/edit",
		InitialStock:        "12",
		InitialStockVariant: "101",
		VariantErrorMessage: "That SKU is already in use.",
		VariantErrorID:      "101",
		VariantAction:       "update",
		Media:               []viewmodels.ProductMedia{{ID: "77", URL: "/media/products/77/preview", IsPrimary: true}},
		Variants: []viewmodels.ProductVariant{
			{ID: "101", Name: "Indigo", SKU: "WC-IND", PriceCents: "99900", CompareAtCents: "129900", CostPriceCents: "50000", Available: "7", Reserved: "1", Status: "active", MediaID: "77", ImageURL: "/media/products/77/preview", Attributes: map[string]string{"color": "Indigo"}},
			{ID: "102", Name: "Maroon", SKU: "WC-MRN", PriceCents: "149900", Available: "5", Reserved: "0", Status: "active"},
			{ID: "103", Name: "Old Mustard", SKU: "WC-MUS", PriceCents: "89900", Available: "0", Reserved: "0", Status: "archived"},
		},
	}
	if err := StudioProductForm(base, editForm).Render(t.Context(), &editBuf); err != nil {
		t.Fatal(err)
	}
	editHTML := editBuf.String()
	for _, want := range []string{
		`name="preserve_variants" value="1"`,
		`id="variant-error"`,
		`name="compare_at_rupees"`,
		`name="cost_price_rupees"`,
		`name="media_id"`,
		`/seller-admin/inventory`,
		`Archived options (1)`,
		`/seller-admin/products/variants/restore`,
	} {
		if !strings.Contains(editHTML, want) {
			t.Errorf("multi-variant StudioProductForm missing %q", want)
		}
	}
}
