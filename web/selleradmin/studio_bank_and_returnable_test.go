package selleradmin

import (
	"bytes"
	"strings"
	"testing"

	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func TestStudioBankAlertsAndProductReturnabilityFields(t *testing.T) {
	base := viewmodels.SellerAdminPage{
		Title:        "Dashboard",
		SellerName:   "Deccan Looms",
		DisplayName:  "Meera",
		RoleLabel:    "Seller",
		CSRFToken:    "csrf-1",
		CanProducts:  true,
		CanOrders:    true,
		CanReports:   true,
		NextPayoutDate: "16 Dec",
	}

	cases := []struct {
		name      string
		status    string
		hasBank   bool
		want      []string
		notWanted []string
	}{
		{
			name:   "missing bank highlights red alert",
			status: "missing",
			want:   []string{"sr-bank-banner is-danger", "Add bank account details for payment"},
		},
		{
			name:   "rejected bank highlights red alert",
			status: "rejected",
			want:   []string{"sr-bank-banner is-danger", "verification rejected"},
		},
		{
			name:    "pending bank highlights blue alert",
			status:  "pending",
			hasBank: true,
			want:    []string{"sr-bank-banner is-info", "Bank account verification pending"},
		},
		{
			name:      "verified bank hides alert banner",
			status:    "verified",
			hasBank:   true,
			notWanted: []string{"sr-bank-banner"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := base
			p.BankStatus = tc.status
			if tc.hasBank {
				p.BankAccount = &viewmodels.SellerBankView{
					ID: 1, BankName: "SBI", AccountNumberMask: "•••• 1234",
					IFSCCode: "SBIN0001234", AccountHolderName: "Meera",
					VerificationStatus: tc.status, Verified: tc.status == "verified",
				}
			}
			for _, view := range []struct {
				label string
				fn    func() error
				buf   *bytes.Buffer
			}{
				{label: "dashboard", buf: &bytes.Buffer{}, fn: nil},
				{label: "earnings", buf: &bytes.Buffer{}, fn: nil},
				{label: "settings_payments", buf: &bytes.Buffer{}, fn: nil},
			} {
				var err error
				switch view.label {
				case "dashboard":
					err = StudioDashboard(p).Render(t.Context(), view.buf)
				case "earnings":
					err = StudioEarnings(p).Render(t.Context(), view.buf)
				case "settings_payments":
					err = StudioSettingsPaymentsPanel(p).Render(t.Context(), view.buf)
				}
				if err != nil {
					t.Fatalf("%s render: %v", view.label, err)
				}
				html := view.buf.String()
				for _, w := range tc.want {
					if !strings.Contains(html, w) {
						t.Errorf("%s (%s) missing %q", view.label, tc.name, w)
					}
				}
				for _, nw := range tc.notWanted {
					if strings.Contains(html, nw) {
						t.Errorf("%s (%s) should not contain %q", view.label, tc.name, nw)
					}
				}
			}
		})
	}

	var formBuf bytes.Buffer
	form := viewmodels.SellerProductForm{Action: "/seller-admin/products", Returnable: true, ReturnWindowDays: "14"}
	if err := StudioProductForm(base, form).Render(t.Context(), &formBuf); err != nil {
		t.Fatal(err)
	}
	formHTML := formBuf.String()
	for _, want := range []string{`name="returnable" value="0"`, `name="returnable" value="1"`, `name="return_window_days"`, `value="14" selected`, `data-rev="returns"`} {
		if !strings.Contains(formHTML, want) {
			t.Errorf("StudioProductForm missing %q", want)
		}
	}
	// Stock input must appear inside Step 1 Basics, not Step 3 Variants.
	step1Idx := strings.Index(formHTML, `id="sr-panel-1"`)
	step2Idx := strings.Index(formHTML, `id="sr-panel-2"`)
	step3Idx := strings.Index(formHTML, `id="sr-panel-3"`)
	step4Idx := strings.Index(formHTML, `id="sr-panel-4"`)
	stockIdx := strings.Index(formHTML, `name="initial_stock"`)
	if step1Idx < 0 || step2Idx <= step1Idx || stockIdx < step1Idx || stockIdx > step2Idx {
		t.Errorf("expected initial_stock in Step 1 Basics (%d..%d), found at %d", step1Idx, step2Idx, stockIdx)
	}
	if step3Idx > 0 && step4Idx > step3Idx && strings.Contains(formHTML[step3Idx:step4Idx], `Stock Managed in Inventory`) {
		t.Errorf("Step 3 Variants should not contain stock management card")
	}

	var editBuf bytes.Buffer
	editForm := viewmodels.SellerProductForm{
		ID: "42", Status: "approved", Action: "/seller-admin/products/42/edit",
		InitialStock: "7", InitialStockVariant: "101",
		Variants: []viewmodels.ProductVariant{{ID: "101", Name: "Default", SKU: "WC-42", PriceCents: "99900", Status: "active"}},
	}
	if err := StudioProductForm(base, editForm).Render(t.Context(), &editBuf); err != nil {
		t.Fatal(err)
	}
	editHTML := editBuf.String()
	for _, want := range []string{
		`id="basic-stock-adjust"`,
		`form="basic-stock-adjust"`,
		`data-product-step-extra="3" hidden`,
	} {
		if !strings.Contains(editHTML, want) {
			t.Errorf("approved StudioProductForm missing %q", want)
		}
	}
}
