package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWhatsAppGoHandlerRedirectsSafely(t *testing.T) {
	h := WhatsAppGoHandler()
	for _, tc := range []struct {
		path   string
		status int
		loc    string
	}{
		{"/go/ot-WC-2026-1", http.StatusSeeOther, "/orders/WC-2026-1?tab=returns&task=new"},
		{"/go/s-payouts", http.StatusSeeOther, "/seller-admin/earnings?tab=payouts"},
		{"/go/cs-15", http.StatusSeeOther, "/account/support?ticket_id=15#ticket-15"},
		{"/go/..%2Fetc", http.StatusNotFound, ""},
		{"/go/evil.com/path", http.StatusNotFound, ""},
		{"/go/", http.StatusNotFound, ""},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != tc.status || res.Header().Get("Location") != tc.loc {
			t.Fatalf("%s: got (%d, %q) want (%d, %q)", tc.path, res.Code, res.Header().Get("Location"), tc.status, tc.loc)
		}
	}
}
