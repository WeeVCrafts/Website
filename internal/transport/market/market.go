// Package market resolves browsing preferences only. Order eligibility and
// charges must still be validated against the delivery address at checkout.
package market

import (
	"net/http"
	"strings"
)

const cookieName = "weevcrafts_country"

func supported(s string) string {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "IN":
		return "IN"
	case "US":
		return "US"
	}
	return ""
}

func Country(r *http.Request) string {
	if country := supported(r.URL.Query().Get("country_code")); country != "" {
		return country
	}
	if cookie, err := r.Cookie(cookieName); err == nil && r.URL.Query().Get("country_code") != "auto" {
		if country := supported(cookie.Value); country != "" {
			return country
		}
	}
	if supported(r.Header.Get("CF-IPCountry")) == "US" {
		return "US"
	}
	return "IN"
}

// Remember explicit choices only. Inferred locations should change with the
// visitor's network. The automatic option clears a prior manual choice.
func Remember(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		return
	}
	value := r.URL.Query().Get("country_code")
	country := supported(value)
	age := 180 * 24 * 60 * 60
	if value == "auto" {
		age = -1
	} else if country == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: country, MaxAge: age, Path: "/", HttpOnly: true, Secure: r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"), SameSite: http.SameSiteLaxMode})
}
