package web

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
)

func TestSellerVariantFormParsingAndStagedDraftVariants(t *testing.T) {
	form := url.Values{
		"name":              {"Indigo 6.2m"},
		"sku":               {"wc-ind-62"},
		"price_rupees":      {"1499.50"},
		"compare_at_rupees": {"1999"},
		"cost_price_rupees": {"800"},
		"initial_stock":     {"4"},
		"attr_color":        {"Indigo"},
		"attr_size":         {"6.2m"},
		"media_id":          {"55"},
	}
	r := httptest.NewRequest("POST", "/seller/products/variants/create", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_ = r.ParseForm()
	got, err := productVariantFromForm(r, true)
	if err != nil {
		t.Fatalf("productVariantFromForm failed: %v", err)
	}
	if got.PriceCents != 149950 || got.CompareAtCents == nil || *got.CompareAtCents != 199900 ||
		got.CostPriceCents == nil || *got.CostPriceCents != 80000 || got.InitialStock != 4 ||
		got.MediaID == nil || *got.MediaID != 55 || got.Attributes["color"] != "Indigo" {
		t.Fatalf("unexpected parsed variant: %+v", got)
	}

	draftForm := url.Values{
		"variant_row_name[]":            {"Maroon"},
		"variant_row_sku[]":             {"wc-mrn"},
		"variant_row_price_rupees[]":    {"1699"},
		"variant_row_initial_stock[]":   {"3"},
		"variant_row_color[]":           {"Maroon"},
		"variant_row_size[]":            {"6.2m"},
		"variant_row_weight_g[]":        {"450"},
		"variant_row_length_cm[]":       {"24"},
		"variant_row_width_cm[]":        {"18"},
		"variant_row_height_cm[]":       {"10"},
	}
	dr := httptest.NewRequest("POST", "/seller/products", strings.NewReader(draftForm.Encode()))
	dr.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_ = dr.ParseForm()
	primary := domaincommerce.ProductVariantInput{Name: "Indigo", SKU: "WC-IND", PriceCents: 149900, InitialStock: 2}
	staged, err := stagedDraftVariantsFromForm(dr, primary)
	if err != nil || len(staged) != 2 {
		t.Fatalf("stagedDraftVariantsFromForm got %d err=%v", len(staged), err)
	}
	if staged[1].SKU != "WC-MRN" || staged[1].PriceCents != 169900 || staged[1].Parcel == nil || staged[1].Parcel.WeightGrams != 450 {
		t.Fatalf("unexpected staged second variant: %+v", staged[1])
	}
}

func TestInventoryAdjustmentDirectionAndLegacyDelta(t *testing.T) {
	for _, test := range []struct {
		name    string
		fields  url.Values
		want    int
		invalid bool
	}{
		{"add", url.Values{"adjustment_type": {"add"}, "quantity": {"7"}}, 7, false},
		{"remove", url.Values{"adjustment_type": {"remove"}, "quantity": {"7"}}, -7, false},
		{"legacy", url.Values{"delta": {"-4"}}, -4, false},
		{"negative", url.Values{"adjustment_type": {"remove"}, "quantity": {"-7"}}, 0, true},
		{"unknown direction", url.Values{"adjustment_type": {"set"}, "quantity": {"7"}}, 0, true},
		{"fraction", url.Values{"adjustment_type": {"add"}, "quantity": {"1.5"}}, 0, true},
		{"too large", url.Values{"adjustment_type": {"add"}, "quantity": {"100001"}}, 0, true},
		{"explicit wins", url.Values{"adjustment_type": {"remove"}, "quantity": {"7"}, "delta": {"999"}}, -7, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/seller/inventory/adjust", strings.NewReader(test.fields.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			got, err := inventoryDelta(r)
			if (err != nil) != test.invalid || got != test.want {
				t.Fatalf("delta=%d error=%v", got, err)
			}
		})
	}
}

func TestSellerOrderReturnStateCannotRedirectOffsite(t *testing.T) {
	r := httptest.NewRequest("POST", "/seller/orders/fulfill", nil)
	r.Form = url.Values{"return_query": {"blue & gold"}, "return_tab": {"packing"}, "return_page": {"3"}, "return_url": {"https://example.invalid"}}
	u, err := url.Parse(sellerOrderReturnURL(r, "WC-1", "Saved"))
	if err != nil || u.Host != "" || u.Path != "/seller-admin/orders/WC-1" || u.Query().Get("q") != "blue & gold" || u.Query().Get("page") != "3" {
		t.Fatalf("bad return state: %s", u)
	}
}
