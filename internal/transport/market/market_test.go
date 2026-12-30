package market

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMarketChoice(t *testing.T) {
	for _, tc := range []struct {
		query, saved, header, want string
		saves                      int
	}{
		{"", "", "US", "US", 0}, {"", "", "IN", "IN", 0}, {"", "", "XX", "IN", 0}, {"", "US", "IN", "US", 0},
		{"IN", "US", "US", "IN", 1}, {"us", "IN", "IN", "US", 1}, {"invalid", "", "US", "US", 0}, {"auto", "IN", "US", "US", 1},
	} {
		r := httptest.NewRequest("GET", "https://shop.test/products?country_code="+tc.query, nil)
		r.AddCookie(&http.Cookie{Name: cookieName, Value: tc.saved})
		r.Header.Set("CF-IPCountry", tc.header)
		w := httptest.NewRecorder()
		Remember(w, r)
		got := Country(r)
		cookies := w.Result().Cookies()
		if got != tc.want || len(cookies) != tc.saves {
			t.Fatalf("%+v got %q, cookies %d", tc, got, len(cookies))
		}
		if len(cookies) > 0 && (!cookies[0].Secure || !cookies[0].HttpOnly || (cookies[0].MaxAge < 0) != (tc.query == "auto")) {
			t.Fatal("invalid preference cookie")
		}
	}
}
