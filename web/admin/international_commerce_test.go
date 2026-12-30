package admin

import (
	"bytes"
	"strings"
	"testing"

	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func TestInternationalSellerFormUsesApprovedCatalogueSelector(t *testing.T) {
	var out bytes.Buffer
	page := viewmodels.InternationalCommercePage{
		Title:     "US export catalogue",
		RoleLabel: "Seller",
		CSRFToken: "csrf",
		Products: []viewmodels.InternationalSellerProduct{
			{ID: 42, Name: "Handmade Bowl", SKU: "BOWL-42", Status: "approved"},
		},
	}
	if err := InternationalCommercePage(page).Render(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	if !strings.Contains(html, `name="product_id"`) || !strings.Contains(html, `value="42"`) || !strings.Contains(html, "Handmade Bowl") {
		t.Fatalf("seller form did not render the approved catalogue selector: %s", html)
	}
	if strings.Contains(html, `name="product_id" inputmode="numeric"`) {
		t.Fatal("seller form still exposes a free-form product ID input")
	}
	for _, field := range []string{"length_mm", "width_mm", "height_mm", "weight_g", "delivery_promise_days", "restricted_item", "restriction_reason"} {
		if !strings.Contains(html, `name="`+field+`"`) {
			t.Fatalf("seller form missing customs field %q", field)
		}
	}
}
