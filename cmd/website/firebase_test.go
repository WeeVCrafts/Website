package main

import (
	"context"
	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	"github.com/wecratfs/commerce/internal/ports"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFirebaseProductionRejectsEmulators(t *testing.T) {
	t.Setenv("FIREBASE_AUTH_EMULATOR_HOST", "localhost:9099")
	if validateFirebaseEnvironment("production") == nil {
		t.Fatal("production accepted unsigned emulator tokens")
	}
}
func TestFirebaseConfigurationDoesNotExposeServerSecrets(t *testing.T) {
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "private-credential-fixture")
	t.Setenv("WECRATFS_FIREBASE_PROJECT_ID", "public-project")
	r := httptest.NewRequest(http.MethodGet, "/api/v1/firebase/config", nil)
	w := httptest.NewRecorder()
	firebaseConfiguration(true)(w, r)
	if strings.Contains(w.Body.String(), "private-credential-fixture") || strings.Contains(w.Body.String(), "GOOGLE_APPLICATION_CREDENTIALS") {
		t.Fatal("server credential leaked")
	}
	if !strings.Contains(w.Body.String(), "public-project") {
		t.Fatal("public browser config missing")
	}
}

type pushSessionFixture struct{ record ports.SessionRecord }

func (s pushSessionFixture) Create(context.Context, ports.SessionRecord) error { return nil }
func (s pushSessionFixture) Get(context.Context, string) (ports.SessionRecord, error) {
	return s.record, nil
}
func (s pushSessionFixture) Delete(context.Context, string) error   { return nil }
func (s pushSessionFixture) DeleteAll(context.Context, int64) error { return nil }
func (s pushSessionFixture) List(context.Context, int64) ([]ports.SessionRecord, error) {
	return nil, nil
}
func TestPushRejectsUnauthenticatedRequestsBeforeDatabase(t *testing.T) {
	p := &customerPush{}
	w := httptest.NewRecorder()
	p.Handle(w, httptest.NewRequest(http.MethodGet, "/api/v1/customer/push", nil))
	if w.Code != 401 {
		t.Fatalf("got %d", w.Code)
	}
}
func TestFirebaseWorkerServedAtRootWithoutPrivateCache(t *testing.T) {
	w := httptest.NewRecorder()
	firebaseWorker(w, httptest.NewRequest(http.MethodGet, "/firebase-messaging-sw.js", nil))
	if w.Code != 200 || w.Header().Get("Service-Worker-Allowed") != "/" || !strings.Contains(w.Body.String(), "/account/notifications") {
		t.Fatal("worker registration contract failed")
	}
	if strings.Contains(w.Body.String(), "caches.open") {
		t.Fatal("worker should not cache customer pages")
	}
}

var _ ports.SessionStore = pushSessionFixture{}

func TestPushEnforcesCustomerRoleAndCSRF(t *testing.T) {
	for _, tc := range []struct {
		name  string
		roles []string
		csrf  string
	}{{"seller", []string{"seller"}, "csrf"}, {"ambiguous", []string{"customer", "seller"}, "csrf"}, {"missing csrf", []string{"customer"}, ""}} {
		t.Run(tc.name, func(t *testing.T) {
			store := pushSessionFixture{ports.SessionRecord{ID: "fixture", UserID: 10, RoleSlugs: tc.roles, CSRFToken: "csrf", ExpiresAt: time.Now().Add(time.Hour)}}
			p := &customerPush{sessions: applicationauth.NewSessionService(store)}
			r := httptest.NewRequest(http.MethodPost, "/api/v1/customer/push", strings.NewReader(`{"token":"fixture"}`))
			r.AddCookie(&http.Cookie{Name: "wecratfs_session", Value: "fixture"})
			r.Header.Set("X-CSRF-Token", tc.csrf)
			w := httptest.NewRecorder()
			p.Handle(w, r)
			if w.Code != 403 {
				t.Fatalf("got %d wanted denial before database", w.Code)
			}
		})
	}
}

func TestMobilePushAuthSupportsBearerAcrossSingleRolesAndRejectsAmbiguousOrMissingCSRF(t *testing.T) {
	for _, role := range []string{"customer", "seller", "admin", "shipping_support", "super_admin"} {
		store := pushSessionFixture{ports.SessionRecord{ID: "bearer-fixture", UserID: 10, RoleSlugs: []string{role}, CSRFToken: "csrf", ExpiresAt: time.Now().Add(time.Hour)}}
		p := &mobilePush{sessions: applicationauth.NewSessionService(store)}
		r := httptest.NewRequest(http.MethodPost, "/api/v1/mobile/push", strings.NewReader(`{"token":"valid-length-mobile-token-123456","platform":"android"}`))
		r.Header.Set("Authorization", "Bearer bearer-fixture")
		w := httptest.NewRecorder()
		p.Handle(w, r)
		if w.Code != 503 {
			t.Fatalf("role %s bearer request expected 503 (past auth guard before nil pool), got %d (%s)", role, w.Code, w.Body.String())
		}
	}

	ambiguous := pushSessionFixture{ports.SessionRecord{ID: "ambig", UserID: 11, RoleSlugs: []string{"customer", "seller"}, CSRFToken: "csrf", ExpiresAt: time.Now().Add(time.Hour)}}
	pAmbig := &mobilePush{sessions: applicationauth.NewSessionService(ambiguous)}
	rAmbig := httptest.NewRequest(http.MethodPost, "/api/v1/mobile/push", strings.NewReader(`{"token":"valid-length-mobile-token-123456","platform":"android"}`))
	rAmbig.Header.Set("Authorization", "Bearer ambig")
	wAmbig := httptest.NewRecorder()
	pAmbig.Handle(wAmbig, rAmbig)
	if wAmbig.Code != 403 {
		t.Fatalf("ambiguous role should be rejected with 403, got %d", wAmbig.Code)
	}

	cookieStore := pushSessionFixture{ports.SessionRecord{ID: "cookie-fixture", UserID: 12, RoleSlugs: []string{"seller"}, CSRFToken: "csrf", ExpiresAt: time.Now().Add(time.Hour)}}
	pCookie := &mobilePush{sessions: applicationauth.NewSessionService(cookieStore)}
	rCookie := httptest.NewRequest(http.MethodPost, "/api/v1/mobile/push", strings.NewReader(`{"token":"valid-length-mobile-token-123456","platform":"ios"}`))
	rCookie.AddCookie(&http.Cookie{Name: "wecratfs_session", Value: "cookie-fixture"})
	wCookie := httptest.NewRecorder()
	pCookie.Handle(wCookie, rCookie)
	if wCookie.Code != 403 {
		t.Fatalf("cookie auth without CSRF header must still return 403, got %d", wCookie.Code)
	}
}
