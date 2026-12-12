package components

import (
	"bytes"
	"strings"
	"testing"

	"github.com/wecratfs/commerce/internal/domain/packaging"
	"github.com/wecratfs/commerce/internal/ports"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func TestCommerceTaxDraftDoesNotInventZeroRate(t *testing.T) {
	empty := ""
	for _, tc := range []struct {
		name string
		data ports.SetupSubmissionData
		want string
	}{
		{"missing profile", ports.SetupSubmissionData{}, ""},
		{"incomplete draft", ports.SetupSubmissionData{HSN: "4420", DraftRatePercent: &empty}, ""},
		{"recorded zero", ports.SetupSubmissionData{HSN: "4420", RateBasisPoints: 0}, "0.00"},
		{"recorded rate", ports.SetupSubmissionData{HSN: "4420", RateBasisPoints: 525}, "5.25"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := commerceDraftPercent(tc.data); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSellerParcelWorkspaceUsesCMAndRupeesAndOrderedSections(t *testing.T) {
	var out bytes.Buffer
	page := viewmodels.SellerParcelPage{
		CSRFToken: "csrf-parcel",
		Setup: ports.SellerParcelSetup{
			PackingPickups: []string{"Verified studio"},
			Options:        []ports.SellerParcelOption{{ID: 101, Product: "Ceramic mug", SKU: "MUG-1"}},
		},
		BoxFit: &ports.SellerBoxFit{
			Pickup: "Verified studio",
			Box:    packaging.Parcel{CartonID: 1, CartonName: "Small carton", Outside: packaging.Size{L: 220, W: 180, H: 140}, Weight: 850},
		},
	}
	if err := SellerParcelWorkspace(page).Render(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{`name="inner_l_cm"`, `name="material_rupees"`, `Cost per box (₹)`, `min="0"`, `220 × 180 × 140 mm outside`, `Inside length`, `Outside length`} {
		if !strings.Contains(html, want) {
			t.Errorf("SellerParcelWorkspace missing %q", want)
		}
	}
	if count := strings.Count(html, ">Length (cm)<"); count != 1 {
		t.Fatalf("expected unique 'Length (cm)' label for profile form, found %d", count)
	}
	idxProfile := strings.Index(html, "1. Create a profile")
	idxBoxes := strings.Index(html, "My packaging boxes")
	idxWrap := strings.Index(html, "Wrapped product measurements")
	idxFit := strings.Index(html, "Check what fits in one box")
	if idxProfile < 0 || idxBoxes < idxProfile || idxWrap < idxBoxes || idxFit < idxWrap {
		t.Fatalf("unexpected parcel section order: profile=%d boxes=%d wrap=%d fit=%d", idxProfile, idxBoxes, idxWrap, idxFit)
	}
}
