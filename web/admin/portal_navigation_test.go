package admin

import (
	"net/http/httptest"
	"strings"
	"testing"

	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func TestRolePortalsRenderDistinctNavigationAndSignedInIdentity(t *testing.T) {
	tests := []struct {
		name               string
		page               viewmodels.AdminPage
		visible, invisible []string
	}{
		{name: "admin", page: viewmodels.AdminPage{PortalRoot: "/admin", PortalLabel: "Admin", RoleLabel: "Admin", DisplayName: "Maya Admin", CanFinance: true}, visible: []string{"Maya Admin", `href="/admin/orders"`, `href="/admin/support"`, `href="/admin/finance"`}, invisible: []string{`href="/admin/users"`, `href="/admin/security"`, `href="/admin/settings"`}},
		{name: "super admin", page: viewmodels.AdminPage{PortalRoot: "/super-admin", PortalLabel: "Super Admin", RoleLabel: "Super Admin", DisplayName: "Ravi Admin", CanFinance: true, CanSecurity: true}, visible: []string{`aria-label="User Management"`, `href="/super-admin/users"`, `data-superadmin-toggle`}, invisible: []string{`href="/super-admin/storefront`, `aria-label="Users"`, `aria-label="Roles"`, `aria-label="Security"`, `aria-label="Settings"`}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			if err := PortalDashboard(test.page).Render(t.Context(), recorder); err != nil {
				t.Fatalf("render portal: %v", err)
			}
			body := recorder.Body.String()
			for _, value := range test.visible {
				if !strings.Contains(body, value) {
					t.Errorf("portal is missing %q", value)
				}
			}
			for _, value := range test.invisible {
				if strings.Contains(body, value) {
					t.Errorf("portal exposes %q", value)
				}
			}
		})
	}
}

func TestRolesPortalRendersPersistentRoleAssignmentControls(t *testing.T) {
	page := viewmodels.AdminPage{
		PortalRoot: "/super-admin", PortalLabel: "Super Admin Portal", RoleLabel: "Super Admin",
		DisplayName: "Ravi Admin", CSRFToken: "csrf-test", Workspace: "roles",
		RoleAssignments: []domainidentity.RoleAssignment{{ID: 47, DisplayName: "Maya Seller", Email: "maya@example.test", Status: "active", Roles: []string{"seller"}}},
	}
	recorder := httptest.NewRecorder()
	if err := PortalSecurity(page).Render(t.Context(), recorder); err != nil {
		t.Fatalf("render security portal: %v", err)
	}
	body := recorder.Body.String()
	for _, expected := range []string{"Maya Seller", "maya@example.test", "seller", `action="/super-admin/roles/update"`, `name="csrf_token" value="csrf-test"`, `name="reason"`, `name="action"`} {
		if !strings.Contains(body, expected) {
			t.Errorf("role assignment form missing %q", expected)
		}
	}
}

func TestSecurityDoesNotRepeatUserOrRoleEditors(t *testing.T) {
	page := viewmodels.AdminPage{PortalRoot: "/super-admin", Workspace: "security", CanSecurity: true}
	recorder := httptest.NewRecorder()
	if err := PortalSecurity(page).Render(t.Context(), recorder); err != nil {
		t.Fatal(err)
	}
	body := recorder.Body.String()
	for _, action := range []string{"/users/update", "/users/create", "/roles/update"} {
		if strings.Contains(body, `action="/super-admin`+action+`"`) {
			t.Errorf("duplicate editor: %s", action)
		}
	}
	for _, target := range []string{"/super-admin/users", "/super-admin/roles"} {
		if !strings.Contains(body, `href="`+target+`"`) {
			t.Errorf("missing contextual link: %s", target)
		}
	}
}

func TestSettlementTableShowsSellerBankVerificationHighlights(t *testing.T) {
	page := viewmodels.AdminPage{
		PortalRoot: "/admin", SettlementRoot: "/admin/finance", CanFinance: true, CSRFToken: "csrf-fin",
		Settlements: []viewmodels.AdminSettlement{
			{ID: "1", Seller: "No Bank Maker", Reference: "SETTLE-1", BankStatus: "missing", Status: "pending"},
			{ID: "2", Seller: "Rejected Maker", Reference: "SETTLE-2", BankStatus: "rejected", Status: "pending"},
			{ID: "3", Seller: "Pending Maker", Reference: "SETTLE-3", BankStatus: "pending", BankSummary: "SBI •••• 1234", Status: "pending"},
			{ID: "4", Seller: "Verified Maker", Reference: "SETTLE-4", BankStatus: "verified", BankSummary: "HDFC •••• 9876", Status: "approved"},
		},
	}
	recorder := httptest.NewRecorder()
	if err := PortalSettlementTable(page).Render(t.Context(), recorder); err != nil {
		t.Fatal(err)
	}
	body := recorder.Body.String()
	for _, want := range []string{
		`<span class="ui-status danger">Add bank account details</span>`,
		`<span class="ui-status danger">Bank verification rejected</span>`,
		`<span class="ui-status info">Bank verification pending</span>`,
		`<span class="ui-status success">Bank verified</span>`,
		"HDFC •••• 9876",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("PortalSettlementTable missing %q", want)
		}
	}
}
