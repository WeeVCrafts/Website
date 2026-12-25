package webhook

import (
	"context"
	"github.com/wecratfs/commerce/internal/ports"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMSG91WhatsAppStatus(t *testing.T) {
	secret := strings.Repeat("a", 32)
	var events []ports.WhatsAppDeliveryEvent
	h := MSG91WhatsAppCallback(secret, func(ctx context.Context, e ports.WhatsAppDeliveryEvent) error { events = append(events, e); return nil })
	for _, tc := range []struct {
		token, body string
		status      int
	}{
		{"", `{}`, 403},
		{secret, `{"requestId":"one","eventName":"unknown"}`, 400},
		{secret, `{"requestId":"one","eventName":"failed","reason":"131049: blocked"}`, 200},
		{secret, `{"requestId":"two","eventName":"Delivered"}`, 200},
	} {
		r := httptest.NewRequest("POST", MSG91WhatsAppPath, strings.NewReader(tc.body))
		r.Header.Set("Authorization", "Bearer "+tc.token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("status %d, expected %d", w.Code, tc.status)
		}
	}
	if len(events) != 2 || events[0].ErrorCode != "131049" || events[1].State != "delivered" || events[1].ProviderName != "msg91" {
		t.Fatal("invalid report")
	}
}
