package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	applicationcatalog "github.com/wecratfs/commerce/internal/application/catalog"
	domain "github.com/wecratfs/commerce/internal/domain/catalog"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
	"time"
)

type repository struct {
	products []domain.Product
}

func (r repository) ListApproved(context.Context, string, int) ([]domain.Product, error) {
	return r.products, nil
}

func (r repository) GetApprovedBySlug(context.Context, string) (domain.Product, error) {
	return r.products[0], nil
}

func TestProductsReturnsJSONWithoutTemplateConcerns(t *testing.T) {
	service := applicationcatalog.NewService(repository{products: []domain.Product{{Slug: "handmade-bowl", Name: "Handmade Bowl"}}})
	handler := NewHandler(service)
	recorder := httptest.NewRecorder()
	handler.Products(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/products", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Fatalf("expected JSON content type, got %q", contentType)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `"source":"postgresql"`) || strings.Contains(body, "<html") || strings.Contains(body, "hx-") {
		t.Fatalf("unexpected API body: %s", body)
	}
}

func TestProductsRejectsNonGet(t *testing.T) {
	service := applicationcatalog.NewService(repository{products: []domain.Product{{Slug: "handmade-bowl"}}})
	recorder := httptest.NewRecorder()
	NewHandler(service).Products(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/products", nil))

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status 405, got %d", recorder.Code)
	}
}

func TestCurrentSessionReturnsUnauthenticatedStateWithoutAnError(t *testing.T) {
	recorder := httptest.NewRecorder()
	NewHandler(nil).CurrentSession(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil))
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != `{"data":false}` {
		t.Fatalf("anonymous session response = %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestErrorsCarryRequestIDWhenProvidedByMiddleware(t *testing.T) {
	recorder := httptest.NewRecorder()
	recorder.Header().Set("X-Request-ID", "req-test-123")
	NewHandler(&applicationcatalog.Service{}).Products(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/products", nil))

	if !strings.Contains(recorder.Body.String(), `"request_id":"req-test-123"`) {
		t.Fatalf("expected request ID in API error: %s", recorder.Body.String())
	}
}

func TestIdentityResponsesUseStableJSONNames(t *testing.T) {
	payload, err := json.Marshal(domainidentity.User{ID: 7, Email: "maker@example.invalid", DisplayName: "Maker", Status: "active"})
	if err != nil {
		t.Fatalf("marshal identity response: %v", err)
	}
	body := string(payload)
	if !strings.Contains(body, `"id":7`) || !strings.Contains(body, `"display_name":"Maker"`) || strings.Contains(body, `"ID"`) {
		t.Fatalf("identity JSON contract leaked Go casing: %s", body)
	}
}

type apiSessionStoreFixture struct{ record ports.SessionRecord }

func (s apiSessionStoreFixture) Create(context.Context, ports.SessionRecord) error { return nil }
func (s apiSessionStoreFixture) Get(context.Context, string) (ports.SessionRecord, error) {
	return s.record, nil
}
func (s apiSessionStoreFixture) Delete(context.Context, string) error   { return nil }
func (s apiSessionStoreFixture) DeleteAll(context.Context, int64) error { return nil }
func (s apiSessionStoreFixture) List(context.Context, int64) ([]ports.SessionRecord, error) {
	return nil, nil
}

func TestBearerSessionAuthenticatesAndSkipsCookieCSRFOnlyWithoutCookie(t *testing.T) {
	store := apiSessionStoreFixture{record: ports.SessionRecord{ID: "bearer-sess-123", UserID: 42, RoleSlugs: []string{"customer"}, CSRFToken: "secret-csrf", ExpiresAt: time.Now().Add(time.Hour)}}
	h := NewHandler(nil)
	h.sessions = applicationauth.NewSessionService(store)

	reqBearer := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	reqBearer.Header.Set("Authorization", "Bearer bearer-sess-123")
	recBearer := httptest.NewRecorder()
	h.CurrentSession(recBearer, reqBearer)
	if recBearer.Code != http.StatusOK || strings.TrimSpace(recBearer.Body.String()) != `{"data":true}` {
		t.Fatalf("bearer session failed: %d %s", recBearer.Code, recBearer.Body.String())
	}

	reqPostBearer := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqPostBearer.Header.Set("Authorization", "Bearer bearer-sess-123")
	recPostBearer := httptest.NewRecorder()
	h.Logout(recPostBearer, reqPostBearer)
	if recPostBearer.Code != http.StatusOK {
		t.Fatalf("bearer logout without cookie expected 200, got %d %s", recPostBearer.Code, recPostBearer.Body.String())
	}

	// If a cookie IS present, strict X-CSRF-Token still applies even if Authorization header is spoofed.
	reqSpoof := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqSpoof.AddCookie(&http.Cookie{Name: "wecratfs_session", Value: "bearer-sess-123"})
	reqSpoof.Header.Set("Authorization", "Bearer bearer-sess-123")
	recSpoof := httptest.NewRecorder()
	h.Logout(recSpoof, reqSpoof)
	if recSpoof.Code != http.StatusForbidden {
		t.Fatalf("cookie request without CSRF expected 403 even with Bearer header, got %d", recSpoof.Code)
	}
}
