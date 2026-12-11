package mobileapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/wecratfs/commerce/internal/adapters/postgres"
	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	applicationcatalog "github.com/wecratfs/commerce/internal/application/catalog"
	applicationcommerce "github.com/wecratfs/commerce/internal/application/commerce"
	"github.com/wecratfs/commerce/internal/ports"
	web "github.com/wecratfs/commerce/internal/transport/web"
)

func TestWebAndMobileUsernameRoleParity(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is required for PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := postgres.ApplyMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}

	users := postgres.NewUserRepository(pool)
	hasher := applicationauth.NewArgon2idHasher()
	const password = "role parity test password"
	passwordHash, err := hasher.Hash(password)
	if err != nil {
		t.Fatal(err)
	}
	auth := applicationauth.NewService(users, hasher)
	store := testSessionStore{records: make(map[string]ports.SessionRecord)}
	sessions := applicationauth.NewSessionService(store).WithSessionChecker(users)
	mobile := NewHandler(Dependencies{
		Pool: pool, Auth: auth, Sessions: sessions,
		Cart: applicationcommerce.NewCartService(postgres.NewCommerceRepository(pool)),
	})
	website, err := web.NewHandlerWithAuth(applicationcatalog.NewService(postgres.NewProductRepository(pool)), auth, sessions, false)
	if err != nil {
		t.Fatal(err)
	}
	sendMobile := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, "/api/v1/mobile"+path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		mobile.ServeHTTP(response, request)
		return response
	}

	tests := []struct {
		role, destination, denied string
	}{
		{"customer", "/", "/seller/fulfillment"},
		{"seller", "/seller-admin", "/customer/orders"},
		{"shipping_support", "/admin/support", "/ops/orders"},
		{"admin", "/admin", "/ops/users"},
		{"super_admin", "/super-admin", "/seller/fulfillment"},
	}
	for index, tc := range tests {
		t.Run(tc.role, func(t *testing.T) {
			username := fmt.Sprintf("mobile%d_%d", time.Now().UnixNano(), index)
			var id int64
			if err := pool.QueryRow(ctx, `INSERT INTO users (username,email,display_name,status,email_verified_at)
				VALUES ($1,$2,'Parity fixture','active',NOW()) RETURNING id`, username, username+"@example.invalid").Scan(&id); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if _, err := pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, id); err != nil {
					t.Errorf("delete parity fixture: %v", err)
				}
			})
			if _, err := pool.Exec(ctx, `INSERT INTO credentials (user_id,password_hash) VALUES ($1,$2)`, id, passwordHash); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, `INSERT INTO user_roles (user_id,role_slug) VALUES ($1,$2)`, id, tc.role); err != nil {
				t.Fatal(err)
			}
			form := url.Values{"email": {strings.ToUpper(username)}, "password": {password}, "csrf_token": {"parity-csrf"}}
			request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			request.AddCookie(&http.Cookie{Name: "wecratfs_csrf", Value: "parity-csrf"})
			webResponse := httptest.NewRecorder()
			website.ServeHTTP(webResponse, request)
			if webResponse.Code != http.StatusSeeOther || webResponse.Header().Get("Location") != tc.destination {
				t.Fatalf("website login returned %d, destination %q", webResponse.Code, webResponse.Header().Get("Location"))
			}

			payload, err := json.Marshal(map[string]string{"identifier": strings.ToUpper(username), "password": password})
			if err != nil {
				t.Fatal(err)
			}
			login := sendMobile(http.MethodPost, "/auth/login", "", string(payload))
			if login.Code != http.StatusOK {
				t.Fatalf("mobile login returned %d: %s", login.Code, login.Body)
			}
			var response struct {
				Data struct {
					Token        string
					Capabilities Capabilities
					User         struct{ ID int64 }
				}
			}
			if err := json.Unmarshal(login.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			token := response.Data.Token
			if response.Data.Capabilities.Role != tc.role || response.Data.User.ID != id || token == "" {
				t.Fatal("app login resolved a different account or workspace")
			}
			if denied := sendMobile(http.MethodGet, tc.denied, token, ""); denied.Code != http.StatusForbidden {
				t.Fatalf("cross-role access returned %d", denied.Code)
			}
			if current := sendMobile(http.MethodGet, "/auth/session", token, ""); current.Code != http.StatusOK ||
				!strings.Contains(current.Body.String(), `"authenticated":true`) {
				t.Fatal("mobile session could not be revalidated")
			}
			if tc.role == "admin" {
				if _, err := pool.Exec(ctx, `UPDATE user_roles SET role_slug='shipping_support' WHERE user_id=$1`, id); err != nil {
					t.Fatal(err)
				}
				if changed := sendMobile(http.MethodGet, "/auth/session", token, ""); changed.Code != http.StatusForbidden ||
					!strings.Contains(changed.Body.String(), "ROLE_CHANGED") {
					t.Fatal("mobile session retained its previous role")
				}
			}
			if logout := sendMobile(http.MethodPost, "/auth/logout", token, ""); logout.Code != http.StatusOK {
				t.Fatalf("mobile logout returned %d", logout.Code)
			}
			if stale := sendMobile(http.MethodGet, "/cart", token, ""); stale.Code != http.StatusUnauthorized {
				t.Fatalf("revoked app token returned %d for cart", stale.Code)
			}
		})
	}
}
