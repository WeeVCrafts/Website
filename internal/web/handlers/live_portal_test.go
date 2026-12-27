package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
)

type portalSessionStore map[string]ports.SessionRecord

func (s portalSessionStore) Create(_ context.Context, rec ports.SessionRecord) error {
	s[rec.ID] = rec
	return nil
}
func (s portalSessionStore) Get(_ context.Context, id string) (ports.SessionRecord, error) {
	if rec, ok := s[id]; ok {
		return rec, nil
	}
	return ports.SessionRecord{}, ports.ErrCredentialsNotFound
}
func (s portalSessionStore) Delete(_ context.Context, id string) error {
	delete(s, id)
	return nil
}
func (s portalSessionStore) DeleteAll(_ context.Context, userID int64) error {
	for k, v := range s {
		if v.UserID == userID {
			delete(s, k)
		}
	}
	return nil
}
func (s portalSessionStore) List(_ context.Context, userID int64) ([]ports.SessionRecord, error) {
	return nil, nil
}

type portalPasswordRepo struct {
	hasPassword bool
	setHash     string
}

func (r *portalPasswordRepo) CreateCustomer(context.Context, string, string, string, string, string) (domainidentity.User, error) {
	return domainidentity.User{}, nil
}
func (r *portalPasswordRepo) GetCredentialsByEmail(context.Context, string) (domainidentity.Credentials, error) {
	return domainidentity.Credentials{}, ports.ErrCredentialsNotFound
}
func (r *portalPasswordRepo) RecordFailedLogin(context.Context, int64) error { return nil }
func (r *portalPasswordRepo) ResetFailedLogin(context.Context, int64) error  { return nil }
func (r *portalPasswordRepo) HasPassword(context.Context, int64) (bool, error) {
	return r.hasPassword, nil
}
func (r *portalPasswordRepo) SetPassword(_ context.Context, _ int64, hash string) error {
	r.hasPassword = true
	r.setHash = hash
	return nil
}
func (r *portalPasswordRepo) GetCredentialsByID(_ context.Context, id int64) (domainidentity.Credentials, error) {
	return domainidentity.Credentials{User: domainidentity.User{ID: id, Status: "active"}, PasswordHash: "h:old-password-1234"}, nil
}
func (r *portalPasswordRepo) ChangePassword(context.Context, int64, string, string) error { return nil }

type portalHasher struct{}

func (portalHasher) Hash(pw string) (string, error) { return "h:" + pw, nil }
func (portalHasher) Compare(hash, pw string) bool   { return hash == "h:"+pw }

func TestPortalChangePasswordInitialSetupAndExistingPassword(t *testing.T) {
	sessions := portalSessionStore{
		"seller-sess": {ID: "seller-sess", UserID: 77, RoleSlugs: []string{"seller"}, CSRFToken: "csrf-seller"},
	}
	repo := &portalPasswordRepo{hasPassword: false}
	h := NewLivePortalHandler(nil, applicationauth.NewSessionService(sessions), nil)
	h.SetAuthService(applicationauth.NewService(repo, portalHasher{}))

	form := url.Values{
		"csrf_token":       {"csrf-seller"},
		"new_password":     {"SellerCrafts2026!"},
		"confirm_password": {"SellerCrafts2026!"},
	}
	req := httptest.NewRequest(http.MethodPost, "/seller-admin/password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.portalChangePassword(rec, req, 77, "csrf-seller", "/seller-admin/settings?tab=security")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect, got %d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if !strings.Contains(loc, "/login?") || !strings.Contains(loc, "Password+set") {
		t.Fatalf("expected login redirect, got %q", loc)
	}
	if !repo.hasPassword || repo.setHash != "h:SellerCrafts2026!" {
		t.Fatalf("expected initial portal password to be saved, got %+v", repo)
	}
	if _, exists := sessions["seller-sess"]; exists {
		t.Fatal("expected seller session to be revoked")
	}

	// Now with password already set and missing current_password, expect redirect back with error.
	req2 := httptest.NewRequest(http.MethodPost, "/seller-admin/password", strings.NewReader(form.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec2 := httptest.NewRecorder()
	h.portalChangePassword(rec2, req2, 77, "csrf-seller", "/seller-admin/settings?tab=security")
	if rec2.Code != http.StatusSeeOther || !strings.Contains(rec2.Header().Get("Location"), "error=") {
		t.Fatalf("expected redirect with error, got code=%d loc=%q", rec2.Code, rec2.Header().Get("Location"))
	}
}

func TestNextFulfillmentStatusFollowsOrder(t *testing.T) {
	tests := map[string]string{
		"pending":          "processing",
		"processing":       "packing",
		"packing":          "shipped",
		"shipped":          "out_for_delivery",
		"out_for_delivery": "delivered",
		"delivered":        "",
		"cancelled":        "",
	}
	for current, want := range tests {
		if got := nextFulfillmentStatus(current); got != want {
			t.Errorf("nextFulfillmentStatus(%q) = %q, want %q", current, got, want)
		}
	}
}

func TestReadPromotionFormDiscountTypes(t *testing.T) {
	tests := []struct {
		name, kind, amount string
		wantValue          int64
		wantError          bool
	}{
		{name: "percentage whole number", kind: "percentage", amount: "15", wantValue: 15},
		{name: "percentage decimal rejected", kind: "percentage", amount: "15.5", wantError: true},
		{name: "percentage capped at 100", kind: "percentage", amount: "101", wantError: true},
		{name: "fixed rupees with paise", kind: "fixed", amount: "12.50", wantValue: 1250},
		{name: "free shipping ignores amount", kind: "free_shipping", amount: "", wantValue: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			form := url.Values{
				"name":           {"QA campaign"},
				"code":           {"QA-CODE"},
				"discount_type":  {test.kind},
				"discount_value": {test.amount},
			}
			request := httptest.NewRequest("POST", "/marketing/create", strings.NewReader(form.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if err := request.ParseForm(); err != nil {
				t.Fatal(err)
			}
			got, err := readPromotionForm(request)
			if (err != nil) != test.wantError {
				t.Fatalf("readPromotionForm() error = %v, wantError %t", err, test.wantError)
			}
			if err == nil && got.value != test.wantValue {
				t.Fatalf("discount value = %d, want %d", got.value, test.wantValue)
			}
		})
	}
}

func TestReadPromotionFormTargeting(t *testing.T) {
	form := url.Values{
		"name":           {"Selected products"},
		"code":           {"SELECT10"},
		"discount_type":  {"percentage"},
		"discount_value": {"10"},
		"targeting_mode": {"selected"},
		"product_ids":    {"12", "12", "bad", "19"},
	}
	request := httptest.NewRequest("POST", "/marketing/create", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := request.ParseForm(); err != nil {
		t.Fatal(err)
	}
	got, err := readPromotionForm(request)
	if err != nil {
		t.Fatalf("readPromotionForm() error = %v", err)
	}
	if got.targetingMode != "selected" || len(got.productIDs) != 2 || got.productIDs[0] != 12 || got.productIDs[1] != 19 {
		t.Fatalf("targeting = %q, product IDs = %#v", got.targetingMode, got.productIDs)
	}
}

func TestReadPromotionFormRejectsUnknownTargeting(t *testing.T) {
	form := url.Values{"name": {"QA campaign"}, "code": {"QA-CODE"}, "discount_type": {"percentage"}, "discount_value": {"10"}, "targeting_mode": {"unknown"}}
	request := httptest.NewRequest("POST", "/marketing/create", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := request.ParseForm(); err != nil {
		t.Fatal(err)
	}
	if _, err := readPromotionForm(request); err == nil {
		t.Fatal("expected unknown targeting mode to fail")
	}
}
