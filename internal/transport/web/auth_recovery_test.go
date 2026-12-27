package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
)

type recoverySessionStore map[string]ports.SessionRecord

func (s recoverySessionStore) Create(_ context.Context, rec ports.SessionRecord) error {
	s[rec.ID] = rec
	return nil
}
func (s recoverySessionStore) Get(_ context.Context, id string) (ports.SessionRecord, error) {
	if rec, ok := s[id]; ok {
		return rec, nil
	}
	return ports.SessionRecord{}, ports.ErrCredentialsNotFound
}
func (s recoverySessionStore) Delete(_ context.Context, id string) error {
	delete(s, id)
	return nil
}
func (s recoverySessionStore) DeleteAll(_ context.Context, userID int64) error {
	for k, v := range s {
		if v.UserID == userID {
			delete(s, k)
		}
	}
	return nil
}
func (s recoverySessionStore) List(_ context.Context, userID int64) ([]ports.SessionRecord, error) {
	return nil, nil
}

type passwordSetupUserRepo struct {
	hasPassword bool
	setHash     string
	changedHash string
}

func (r *passwordSetupUserRepo) CreateCustomer(context.Context, string, string, string, string, string) (domainidentity.User, error) {
	return domainidentity.User{}, nil
}
func (r *passwordSetupUserRepo) GetCredentialsByEmail(context.Context, string) (domainidentity.Credentials, error) {
	return domainidentity.Credentials{}, ports.ErrCredentialsNotFound
}
func (r *passwordSetupUserRepo) RecordFailedLogin(context.Context, int64) error { return nil }
func (r *passwordSetupUserRepo) ResetFailedLogin(context.Context, int64) error  { return nil }
func (r *passwordSetupUserRepo) HasPassword(context.Context, int64) (bool, error) {
	return r.hasPassword, nil
}
func (r *passwordSetupUserRepo) SetPassword(_ context.Context, _ int64, hash string) error {
	r.hasPassword = true
	r.setHash = hash
	return nil
}
func (r *passwordSetupUserRepo) GetCredentialsByID(_ context.Context, id int64) (domainidentity.Credentials, error) {
	return domainidentity.Credentials{
		User:         domainidentity.User{ID: id, Status: "active"},
		PasswordHash: "hashed:old-password-1234",
	}, nil
}
func (r *passwordSetupUserRepo) ChangePassword(_ context.Context, _ int64, _, nextHash string) error {
	r.changedHash = nextHash
	return nil
}

type recoveryTestHasher struct{}

func (recoveryTestHasher) Hash(pw string) (string, error) { return "hashed:" + pw, nil }
func (recoveryTestHasher) Compare(hash, pw string) bool   { return hash == "hashed:"+pw }

func TestForgotPasswordRendersCSRFForHTMLSubmission(t *testing.T) {
	h := &Handler{recoveryService: applicationauth.NewRecoveryService(nil, nil, nil, "https://example.invalid")}
	response := httptest.NewRecorder()
	h.forgotPassword(response, httptest.NewRequest(http.MethodGet, "/forgot-password", nil))
	if response.Code != http.StatusOK || len(response.Result().Cookies()) == 0 || !strings.Contains(response.Body.String(), `name="csrf_token"`) {
		t.Fatal("forgot-password form needs the CSRF cookie and a matching form field")
	}
}

func TestChangePasswordAllowsInitialSetupWithoutCurrentPassword(t *testing.T) {
	sessions := recoverySessionStore{
		"sess-1": {ID: "sess-1", UserID: 42, RoleSlugs: []string{"customer"}, CSRFToken: "csrf-1", ExpiresAt: time.Now().Add(time.Hour)},
	}
	repo := &passwordSetupUserRepo{hasPassword: false}
	h := &Handler{
		auth:     applicationauth.NewService(repo, recoveryTestHasher{}),
		sessions: applicationauth.NewSessionService(sessions),
	}
	form := url.Values{
		"csrf_token":       {"csrf-1"},
		"new_password":     {"WeevCrafts2026!"},
		"confirm_password": {"WeevCrafts2026!"},
	}
	req := httptest.NewRequest(http.MethodPost, "/account/password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "wecratfs_session", Value: "sess-1"})
	rec := httptest.NewRecorder()
	h.changePassword(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect, got %d (%s)", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.Contains(loc, "/login?") || !strings.Contains(loc, "Password+set") {
		t.Fatalf("expected login redirect with set confirmation, got %q", loc)
	}
	if !repo.hasPassword || repo.setHash != "hashed:WeevCrafts2026!" {
		t.Fatalf("expected password hash to be stored, got hasPassword=%t setHash=%q", repo.hasPassword, repo.setHash)
	}
	if _, exists := sessions["sess-1"]; exists {
		t.Fatal("expected existing sessions to be revoked after setting password")
	}
}

func TestChangePasswordRejectsInitialSetupWhenPasswordAlreadyExists(t *testing.T) {
	sessions := recoverySessionStore{
		"sess-1": {ID: "sess-1", UserID: 42, RoleSlugs: []string{"customer"}, CSRFToken: "csrf-1", ExpiresAt: time.Now().Add(time.Hour)},
	}
	repo := &passwordSetupUserRepo{hasPassword: true}
	h := &Handler{
		auth:     applicationauth.NewService(repo, recoveryTestHasher{}),
		sessions: applicationauth.NewSessionService(sessions),
	}
	form := url.Values{
		"csrf_token":       {"csrf-1"},
		"new_password":     {"WeevCrafts2026!"},
		"confirm_password": {"WeevCrafts2026!"},
	}
	req := httptest.NewRequest(http.MethodPost, "/account/password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.AddCookie(&http.Cookie{Name: "wecratfs_session", Value: "sess-1"})
	rec := httptest.NewRecorder()
	h.changePassword(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 when password already set and current_password missing, got %d (%s)", rec.Code, rec.Body.String())
	}
}
