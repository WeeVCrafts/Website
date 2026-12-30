package mobileapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	applicationcatalog "github.com/wecratfs/commerce/internal/application/catalog"
	applicationcommerce "github.com/wecratfs/commerce/internal/application/commerce"
	domaincatalog "github.com/wecratfs/commerce/internal/domain/catalog"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
	webapi "github.com/wecratfs/commerce/internal/transport/api"
)

type testSessionStore struct {
	records map[string]ports.SessionRecord
}

func (s testSessionStore) Create(_ context.Context, session ports.SessionRecord) error {
	s.records[session.ID] = session
	return nil
}
func (s testSessionStore) Get(_ context.Context, id string) (ports.SessionRecord, error) {
	if rec, ok := s.records[id]; ok {
		return rec, nil
	}
	return ports.SessionRecord{}, ports.ErrCredentialsNotFound
}
func (s testSessionStore) Delete(_ context.Context, id string) error {
	delete(s.records, id)
	return nil
}
func (s testSessionStore) DeleteAll(context.Context, int64) error { return nil }
func (s testSessionStore) List(context.Context, int64) ([]ports.SessionRecord, error) {
	return nil, nil
}

func testHandler() *Handler {
	store := testSessionStore{
		records: map[string]ports.SessionRecord{
			"tok-customer": {ID: "tok-customer", UserID: 1, RoleSlugs: []string{"customer"}, CSRFToken: "csrf-1", ExpiresAt: time.Now().Add(time.Hour)},
			"tok-seller":   {ID: "tok-seller", UserID: 2, RoleSlugs: []string{"seller"}, CSRFToken: "csrf-2", ExpiresAt: time.Now().Add(time.Hour)},
			"tok-support":  {ID: "tok-support", UserID: 3, RoleSlugs: []string{"shipping_support"}, CSRFToken: "csrf-3", ExpiresAt: time.Now().Add(time.Hour)},
			"tok-admin":    {ID: "tok-admin", UserID: 4, RoleSlugs: []string{"admin"}, CSRFToken: "csrf-4", ExpiresAt: time.Now().Add(time.Hour)},
			"tok-super":    {ID: "tok-super", UserID: 5, RoleSlugs: []string{"super_admin"}, CSRFToken: "csrf-5", ExpiresAt: time.Now().Add(time.Hour)},
			"tok-ambig":    {ID: "tok-ambig", UserID: 6, RoleSlugs: []string{"customer", "seller"}, CSRFToken: "csrf-6", ExpiresAt: time.Now().Add(time.Hour)},
		},
	}
	return NewHandler(Dependencies{
		Sessions: applicationauth.NewSessionService(store),
	})
}

func TestCapabilitiesMatrixAllRoles(t *testing.T) {
	if c := capabilitiesForRole("shipping_support"); !c.CanSupport || c.CanFinance || c.CanAdmin || c.CanSecurity || c.Workspace != "ops" {
		t.Fatalf("unexpected shipping_support capabilities: %+v", c)
	}
	if c := capabilitiesForRole("admin"); !c.CanAdmin || !c.CanFinance || !c.CanSupport || c.CanSecurity {
		t.Fatalf("unexpected admin capabilities: %+v", c)
	}
	if c := capabilitiesForRole("super_admin"); !c.CanSecurity || !c.CanAdmin || !c.CanFinance {
		t.Fatalf("unexpected super_admin capabilities: %+v", c)
	}
	if c := capabilitiesForRole("seller"); !c.CanSell || c.CanShop || c.Workspace != "seller" {
		t.Fatalf("unexpected seller capabilities: %+v", c)
	}
	if c := capabilitiesForRole("customer"); !c.CanShop || c.CanSell || c.Workspace != "shop" {
		t.Fatalf("unexpected customer capabilities: %+v", c)
	}
}

func TestPublicBootstrapHandlesMinimalDepsSafely(t *testing.T) {
	h := testHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/mobile/public/bootstrap", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var parsed map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("expected valid json: %v", err)
	}
	data, ok := parsed["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got %#v", parsed["data"])
	}
	slides, ok := data["hero_slides"].([]any)
	if !ok || len(slides) == 0 {
		t.Fatalf("expected non-empty hero_slides in bootstrap, got %#v", data["hero_slides"])
	}
}

func TestRoleIsolationAndCSVSafety(t *testing.T) {
	h := testHandler()
	cases := []struct {
		name   string
		token  string
		method string
		path   string
		want   int
	}{
		{"unauthenticated customer orders", "", http.MethodGet, "/api/v1/mobile/customer/orders", 401},
		{"unauthenticated seller overview", "", http.MethodGet, "/api/v1/mobile/seller/overview", 401},
		{"unauthenticated seller international listings", "", http.MethodGet, "/api/v1/mobile/seller/international/listings", 401},
		{"customer denied seller overview", "tok-customer", http.MethodGet, "/api/v1/mobile/seller/overview", 403},
		{"customer denied seller international listings", "tok-customer", http.MethodGet, "/api/v1/mobile/seller/international/listings", 403},
		{"customer denied seller fit", "tok-customer", http.MethodPost, "/api/v1/mobile/seller/packaging/fit", 403},
		{"customer denied ops dashboard", "tok-customer", http.MethodGet, "/api/v1/mobile/ops/dashboard", 403},
		{"seller denied customer orders", "tok-seller", http.MethodGet, "/api/v1/mobile/customer/orders", 403},
		{"seller denied ops support", "tok-seller", http.MethodGet, "/api/v1/mobile/ops/support", 403},
		{"seller denied ops international listings", "tok-seller", http.MethodGet, "/api/v1/mobile/ops/international/listings", 403},
		{"admin denied ops international listings", "tok-admin", http.MethodGet, "/api/v1/mobile/ops/international/listings", 403},
		{"ambiguous role denied", "tok-ambig", http.MethodGet, "/api/v1/mobile/customer/orders", 403},
		// shipping_support isolation checks
		{"shipping_support denied finance", "tok-support", http.MethodGet, "/api/v1/mobile/ops/finance", 403},
		{"shipping_support denied sellers", "tok-support", http.MethodGet, "/api/v1/mobile/ops/sellers", 403},
		{"shipping_support denied settlements", "tok-support", http.MethodGet, "/api/v1/mobile/ops/settlements", 403},
		{"shipping_support denied users", "tok-support", http.MethodGet, "/api/v1/mobile/ops/users", 403},
		{"shipping_support denied settings", "tok-support", http.MethodGet, "/api/v1/mobile/ops/settings", 403},
		{"shipping_support denied orders", "tok-support", http.MethodGet, "/api/v1/mobile/ops/orders", 403},
		// shipping_support passes role gate for dashboard/support/confirmations (503 due to nil pool/service in unit fixture)
		{"shipping_support allowed dashboard", "tok-support", http.MethodGet, "/api/v1/mobile/ops/dashboard", 503},
		{"shipping_support allowed support", "tok-support", http.MethodGet, "/api/v1/mobile/ops/support", 503},
		{"shipping_support allowed ops profile", "tok-support", http.MethodGet, "/api/v1/mobile/ops/profile", 503},
		{"shipping_support allowed ops avatar", "tok-support", http.MethodPost, "/api/v1/mobile/ops/profile/avatar", 503},
		{"customer denied ops profile", "tok-customer", http.MethodGet, "/api/v1/mobile/ops/profile", 403},
		{"seller denied ops avatar", "tok-seller", http.MethodPost, "/api/v1/mobile/ops/profile/avatar", 403},
		{"customer denied seller pickup addresses", "tok-customer", http.MethodGet, "/api/v1/mobile/seller/pickup-addresses", 403},
		{"seller allowed pickup addresses past guard", "tok-seller", http.MethodGet, "/api/v1/mobile/seller/pickup-addresses", 503},
		// admin cannot hit super_admin exclusive endpoints
		{"admin denied users", "tok-admin", http.MethodGet, "/api/v1/mobile/ops/users", 403},
		{"admin denied categories", "tok-admin", http.MethodGet, "/api/v1/mobile/ops/categories", 403},
		{"admin denied commissions", "tok-admin", http.MethodGet, "/api/v1/mobile/ops/commissions", 403},
		{"admin denied commission exceptions", "tok-admin", http.MethodGet, "/api/v1/mobile/ops/commission-exceptions", 403},
		{"admin denied payout controls", "tok-admin", http.MethodGet, "/api/v1/mobile/ops/payout-controls", 403},
		{"admin denied settings", "tok-admin", http.MethodGet, "/api/v1/mobile/ops/settings", 403},
		{"admin denied system health", "tok-admin", http.MethodGet, "/api/v1/mobile/ops/system-health", 403},
		{"admin allowed sellers past guard", "tok-admin", http.MethodGet, "/api/v1/mobile/ops/sellers", 503},
		// super_admin passes all guards
		{"super_admin allowed users past guard", "tok-super", http.MethodGet, "/api/v1/mobile/ops/users", 503},
		{"super_admin allowed settings past guard", "tok-super", http.MethodGet, "/api/v1/mobile/ops/settings", 503},
		{"super_admin allowed commission exceptions past guard", "tok-super", http.MethodGet, "/api/v1/mobile/ops/commission-exceptions", 503},
		{"super_admin allowed payout controls past guard", "tok-super", http.MethodGet, "/api/v1/mobile/ops/payout-controls", 503},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("%s: got status %d, want %d (body=%s)", tc.name, rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

type quoteParityRepository struct {
	ports.CartRepository
	ports.OrderRepository
}

func (quoteParityRepository) GetOrCreateCart(context.Context, int64, string) (domaincommerce.Cart, error) {
	return domaincommerce.Cart{ID: 15}, nil
}

func (quoteParityRepository) QuoteOrderForDelivery(ctx context.Context, user, cart int64, coupon, pin string) (domaincommerce.CheckoutQuote, error) {
	if user != 1 || cart != 15 || coupon != "" || pin != "411001" || domaincommerce.DeliveryBy(ctx) != "2026-12-12" {
		return domaincommerce.CheckoutQuote{}, ports.ErrDeliveryDateUnavailable
	}
	return domaincommerce.CheckoutQuote{
		CartID: cart, ShippingCents: 10000, TotalCents: 50000,
		CheckoutDelivery: domaincommerce.CheckoutDelivery{
			State: "confirmed", EstimatedArrival: "2026-12-11", PlanKey: strings.Repeat("a", 64),
			Shipments: []domaincommerce.CheckoutShipmentEstimate{{VariantID: 100, ShippingCents: 10000, ShippingSavingsCents: 2900, Parcels: 1, Maker: "Studio", Details: []domaincommerce.ShipmentParcel{{Contents: []string{"Soap × 2"}, ShippingCents: 10000}}}},
		},
	}, nil
}

func TestWebAndMobileUseTheSameQuoteContract(t *testing.T) {
	h := testHandler()
	h.deps.Cart = applicationcommerce.NewCartService(quoteParityRepository{})
	h.deps.Orders = applicationcommerce.NewOrderService(quoteParityRepository{})
	web := webapi.NewFullHandler(nil, nil, nil, h.deps.Sessions, h.deps.Cart, h.deps.Orders)
	webRequest := httptest.NewRequest(http.MethodGet, "/api/v1/checkout/quote?postal_code=411001&delivery_by=2026-12-12", nil)
	webRequest.AddCookie(&http.Cookie{Name: "wecratfs_session", Value: "tok-customer"})
	webResponse := httptest.NewRecorder()
	web.CheckoutQuote(webResponse, webRequest)

	mobileRequest := httptest.NewRequest(http.MethodPost, "/api/v1/mobile/checkout/quote", strings.NewReader(`{"postal_code":"411001","delivery_by":"2026-12-12"}`))
	mobileRequest.Header.Set("Authorization", "Bearer tok-customer")
	mobileResponse := httptest.NewRecorder()
	h.ServeHTTP(mobileResponse, mobileRequest)
	if webResponse.Code != 200 || mobileResponse.Code != 200 || !bytes.Equal(webResponse.Body.Bytes(), mobileResponse.Body.Bytes()) {
		t.Fatalf("web: %d %s, mobile: %d %s", webResponse.Code, webResponse.Body, mobileResponse.Code, mobileResponse.Body)
	}
	if !strings.Contains(mobileResponse.Body.String(), `"shipping_savings_cents":2900`) || !strings.Contains(mobileResponse.Body.String(), `"contents":["Soap × 2"]`) {
		t.Fatal(mobileResponse.Body.String())
	}
}

func TestCookieMutationStillRequiresCSRFWhileBearerSucceeds(t *testing.T) {
	h := testHandler()
	reqCookie := httptest.NewRequest(http.MethodPost, "/api/v1/mobile/auth/logout", strings.NewReader(`{}`))
	reqCookie.AddCookie(&http.Cookie{Name: "wecratfs_session", Value: "tok-customer"})
	recCookie := httptest.NewRecorder()
	h.ServeHTTP(recCookie, reqCookie)
	if recCookie.Code != 403 {
		t.Fatalf("cookie mutation without CSRF must return 403, got %d", recCookie.Code)
	}

	reqBearer := httptest.NewRequest(http.MethodPost, "/api/v1/mobile/auth/logout", strings.NewReader(`{}`))
	reqBearer.Header.Set("Authorization", "Bearer tok-customer")
	recBearer := httptest.NewRecorder()
	h.ServeHTTP(recBearer, reqBearer)
	if recBearer.Code != 200 {
		t.Fatalf("bearer logout should return 200, got %d (%s)", recBearer.Code, recBearer.Body.String())
	}
}

func TestMobileWorkspaceMonitoring(t *testing.T) {
	h := testHandler()
	for _, tc := range []struct {
		auth string
		code int
	}{{"", 401}, {"cookie", 403}, {"bearer", 200}} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/mobile/diagnostics/workspace-error", nil)
		if tc.auth == "cookie" {
			req.AddCookie(&http.Cookie{Name: "wecratfs_session", Value: "tok-customer"})
		}
		if tc.auth == "bearer" {
			req.Header.Set("Authorization", "Bearer tok-customer")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.code {
			t.Fatal(tc, rec.Code)
		}
	}
}

type mobilePasswordUserRepo struct {
	hasPassword bool
	setHash     string
}

func (r *mobilePasswordUserRepo) CreateCustomer(context.Context, string, string, string, string, string) (domainidentity.User, error) {
	return domainidentity.User{}, nil
}
func (r *mobilePasswordUserRepo) GetCredentialsByEmail(context.Context, string) (domainidentity.Credentials, error) {
	return domainidentity.Credentials{}, ports.ErrCredentialsNotFound
}
func (r *mobilePasswordUserRepo) RecordFailedLogin(context.Context, int64) error { return nil }
func (r *mobilePasswordUserRepo) ResetFailedLogin(context.Context, int64) error  { return nil }
func (r *mobilePasswordUserRepo) HasPassword(context.Context, int64) (bool, error) {
	return r.hasPassword, nil
}
func (r *mobilePasswordUserRepo) SetPassword(_ context.Context, _ int64, hash string) error {
	r.hasPassword = true
	r.setHash = hash
	return nil
}
func (r *mobilePasswordUserRepo) GetCredentialsByID(_ context.Context, id int64) (domainidentity.Credentials, error) {
	return domainidentity.Credentials{User: domainidentity.User{ID: id, Status: "active"}, PasswordHash: "mh:old-password-1234"}, nil
}
func (r *mobilePasswordUserRepo) ChangePassword(context.Context, int64, string, string) error {
	return nil
}

type mobileTestHasher struct{}

func (mobileTestHasher) Hash(pw string) (string, error) { return "mh:" + pw, nil }
func (mobileTestHasher) Compare(hash, pw string) bool   { return hash == "mh:"+pw }

type mobileFirebaseLinks struct {
	confirmedOOB string
	confirmedPW  string
}

func (m *mobileFirebaseLinks) PasswordResetLink(context.Context, ports.FirebaseIdentity, string) (string, error) {
	return "", nil
}
func (m *mobileFirebaseLinks) EmailVerificationLink(context.Context, ports.FirebaseIdentity, string) (string, error) {
	return "", nil
}
func (m *mobileFirebaseLinks) ConfirmPasswordReset(_ context.Context, oobCode, newPassword string) (string, error) {
	m.confirmedOOB = oobCode
	m.confirmedPW = newPassword
	return "user@example.com", nil
}

func TestMobileChangePasswordAllowsInitialSetupAndOOBConfirm(t *testing.T) {
	h := testHandler()
	userRepo := &mobilePasswordUserRepo{hasPassword: false}
	h.deps.Auth = applicationauth.NewService(userRepo, mobileTestHasher{})
	links := &mobileFirebaseLinks{}
	h.deps.Recovery = applicationauth.NewRecoveryService(nil, mobileTestHasher{}, nil, "https://example.invalid").WithFirebaseEmails(links, nil, "https://example.invalid/login")

	req := httptest.NewRequest(http.MethodPost, "/api/v1/mobile/auth/password", strings.NewReader(`{"new_password":"MobileCraft2026!","confirm_password":"MobileCraft2026!"}`))
	req.Header.Set("Authorization", "Bearer tok-customer")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on initial password set, got %d (%s)", rec.Code, rec.Body.String())
	}
	if !userRepo.hasPassword || userRepo.setHash != "mh:MobileCraft2026!" {
		t.Fatalf("expected mobile initial password set, got %+v", userRepo)
	}

	reqConfirm := httptest.NewRequest(http.MethodPost, "/api/v1/mobile/auth/password-reset/confirm", strings.NewReader(`{"oob_code":"firebase-oob-1","password":"MobileCraft2026!"}`))
	recConfirm := httptest.NewRecorder()
	h.ServeHTTP(recConfirm, reqConfirm)
	if recConfirm.Code != http.StatusOK {
		t.Fatalf("expected 200 on Firebase oob confirm, got %d (%s)", recConfirm.Code, recConfirm.Body.String())
	}
	if links.confirmedOOB != "firebase-oob-1" || links.confirmedPW != "MobileCraft2026!" {
		t.Fatalf("expected oob confirm call, got %+v", links)
	}
}

type testCatalogRepo struct{}

func (testCatalogRepo) ListApproved(context.Context, string, int) ([]domaincatalog.Product, error) {
	return nil, nil
}
func (testCatalogRepo) GetApprovedBySlug(_ context.Context, slug string) (domaincatalog.Product, error) {
	return domaincatalog.Product{ID: 9, Slug: slug, Name: "Handloom Brass Bowl", PriceCents: 120000, Available: 3}, nil
}

type testDeliveryChecker struct {
	gotSlug, gotPIN string
	gotVar          int64
	gotQty          int
}

type giftSearchRepo struct {
	options ports.ProductSearchOptions
	items   []domaincatalog.Product
}

func (r *giftSearchRepo) Search(context.Context, string, string, int, int) ([]domaincatalog.Product, int, error) {
	return r.items, len(r.items), nil
}
func (r *giftSearchRepo) SearchBySlugs(context.Context, []string) ([]domaincatalog.Product, error) {
	return r.items, nil
}
func (r *giftSearchRepo) SearchWithOptions(_ context.Context, options ports.ProductSearchOptions) ([]domaincatalog.Product, int, error) {
	r.options = options
	return r.items, len(r.items), nil
}

func (c *testDeliveryChecker) ProductDelivery(_ context.Context, slug string, variant int64, quantity int, pin string) (ports.ProductDeliveryResult, error) {
	c.gotSlug, c.gotVar, c.gotQty, c.gotPIN = slug, variant, quantity, pin
	prep := 2
	return ports.ProductDeliveryResult{
		State: "available", PreparationDays: &prep, TransitDays: 4, RateCents: 8900,
	}, nil
}

func TestPublicProductDetailChecksDeliveryPIN(t *testing.T) {
	h := testHandler()
	checker := &testDeliveryChecker{}
	h.deps.Catalog = applicationcatalog.NewService(testCatalogRepo{})
	h.deps.DeliveryChecker = checker

	req := httptest.NewRequest(http.MethodGet, "/api/v1/mobile/public/products/brass-bowl?pin=411001&variant_id=55&quantity=2", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if checker.gotSlug != "brass-bowl" || checker.gotPIN != "411001" || checker.gotVar != 55 || checker.gotQty != 2 {
		t.Fatalf("delivery checker called with unexpected args: %+v", checker)
	}
	if !strings.Contains(rec.Body.String(), `"state":"available"`) || !strings.Contains(rec.Body.String(), `"rate_cents":8900`) {
		t.Fatalf("expected live delivery estimate in response, got %s", rec.Body.String())
	}
}

func TestPublicGiftFinderAppliesBudgetAndConfirmsDelivery(t *testing.T) {
	repo := &giftSearchRepo{items: []domaincatalog.Product{
		{ID: 1, VariantID: 11, Slug: "gift-bowl", Name: "Gift bowl", PriceCents: 120000, Available: 4},
	}}
	h := testHandler()
	h.deps.Search = applicationcatalog.NewSearchService(repo, nil)
	checker := &testDeliveryChecker{}
	h.deps.DeliveryChecker = checker
	neededBy := time.Now().UTC().AddDate(0, 0, 30).Format("2006-01-02")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/mobile/public/gift-finder?occasion=birthday&max_price=1500&postal_code=411001&needed_by="+neededBy, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if repo.options.MaxPriceCents != 150000 || !repo.options.InStock || repo.options.Query != "gift" {
		t.Fatalf("expected server-side gift filters, got %+v", repo.options)
	}
	if checker.gotSlug != "gift-bowl" || checker.gotPIN != "411001" {
		t.Fatalf("expected delivery check for returned product, got %+v", checker)
	}
	if !strings.Contains(rec.Body.String(), `"delivery_status":"delivery_confirmed"`) || !strings.Contains(rec.Body.String(), `"slug":"gift-bowl"`) {
		t.Fatalf("expected confirmed gift response, got %s", rec.Body.String())
	}
}
