package paypal

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wecratfs/commerce/internal/ports"
)

func TestGatewayCreatesAndRefundsUSDOrder(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/v1/oauth2/token" {
			if user, pass, ok := r.BasicAuth(); !ok || user != "client" || pass != "secret" {
				t.Fatalf("unexpected oauth credentials: %q %q %v", user, pass, ok)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"token","expires_in":3600}`))
			return
		}
		if r.URL.Path == "/v2/checkout/orders" {
			if got := r.Header.Get("Authorization"); got != "Bearer token" {
				t.Fatalf("authorization = %q", got)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"ORDER-1","status":"CREATED"}`))
			return
		}
		if r.URL.Path == "/v2/checkout/orders/ORDER-1/capture" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"COMPLETED","purchase_units":[{"payments":{"captures":[{"id":"CAPTURE-1","status":"COMPLETED","amount":{"currency_code":"USD","value":"12.34"}}]}}]}`))
			return
		}
		if r.URL.Path == "/v2/checkout/orders/ORDER-1" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"ORDER-1","status":"COMPLETED","purchase_units":[{"payments":{"captures":[{"id":"CAPTURE-1","status":"COMPLETED","amount":{"currency_code":"USD","value":"12.34"}}]}}]}`))
			return
		}
		if r.URL.Path == "/v2/payments/captures/CAPTURE-1/refund" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"REFUND-1","status":"COMPLETED","amount":{"currency_code":"USD","value":"12.34"}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	gateway := NewGateway("client", "secret", server.URL)
	order, err := gateway.CreateOrder(context.Background(), ports.PaymentOrderRequest{Provider: "paypal", Reference: "WC-1", AmountCents: 1234, Currency: "USD"})
	if err != nil || order.ProviderOrderID != "ORDER-1" || order.AmountCents != 1234 || order.Currency != "USD" {
		t.Fatalf("order=%+v err=%v", order, err)
	}
	if err := gateway.VerifyPayment(context.Background(), ports.PaymentVerification{Provider: "paypal", ProviderOrderID: "ORDER-1", ProviderPaymentID: "CAPTURE-1"}); err != nil {
		t.Fatal(err)
	}
	events, err := gateway.LookupPayments(context.Background(), ports.PaymentOrderRecord{ProviderOrderID: "ORDER-1", AmountCents: 1234, Currency: "USD"})
	if err != nil || len(events) != 1 || events[0].ProviderPaymentID != "CAPTURE-1" || events[0].EventType != "payment.captured" {
		t.Fatalf("recovery events=%+v err=%v", events, err)
	}
	refund, err := gateway.CreateRefund(context.Background(), ports.PaymentRefundRequest{Provider: "paypal", ProviderPaymentID: "CAPTURE-1", AmountCents: 1234, Currency: "USD", Receipt: "refund-1"})
	if err != nil || refund.ProviderRefundID != "REFUND-1" || refund.AmountCents != 1234 || refund.Currency != "USD" || refund.Status != "COMPLETED" {
		t.Fatalf("refund=%+v err=%v", refund, err)
	}
	if strings.Join(paths, ",") != "/v1/oauth2/token,/v2/checkout/orders,/v2/checkout/orders/ORDER-1/capture,/v2/checkout/orders/ORDER-1,/v2/payments/captures/CAPTURE-1/refund" {
		t.Fatalf("unexpected provider path sequence: %v", paths)
	}
}

func TestGatewayVerifiesSignedCaptureAndRefundWebhooks(t *testing.T) {
	gateway := NewGateway("client", "secret", "https://example.invalid", "webhook-secret")
	for _, tc := range []struct {
		name, event, resource, wantType, wantStatus string
	}{
		{name: "capture", event: "PAYMENT.CAPTURE.COMPLETED", resource: `{"id":"CAPTURE-1","status":"COMPLETED","amount":{"currency_code":"USD","value":"12.34"},"supplementary_data":{"related_ids":{"order_id":"ORDER-1"}}}`, wantType: "payment.captured", wantStatus: "captured"},
		{name: "refund", event: "PAYMENT.REFUND.COMPLETED", resource: `{"id":"REFUND-1","status":"COMPLETED","amount":{"currency_code":"USD","value":"12.34"},"parent_payment":"CAPTURE-1"}`, wantType: "refund.processed", wantStatus: "processed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(`{"id":"EVENT-1","event_type":"` + tc.event + `","resource":` + tc.resource + `}`)
			digest := hmac.New(sha256.New, []byte("webhook-secret"))
			_, _ = digest.Write(raw)
			event, err := gateway.VerifyWebhook(context.Background(), raw, hex.EncodeToString(digest.Sum(nil)))
			if err != nil || event.EventType != tc.wantType || event.Status != tc.wantStatus || event.AmountCents != 1234 || event.Currency != "USD" {
				t.Fatalf("event=%+v err=%v", event, err)
			}
		})
	}
	if _, err := gateway.VerifyWebhook(context.Background(), []byte(`{}`), "bad"); err == nil {
		t.Fatal("expected invalid webhook signature")
	}
}

func TestGatewayRejectsNonUSDOrMalformedAmounts(t *testing.T) {
	gateway := NewGateway("client", "secret", "https://example.invalid")
	if _, err := gateway.CreateOrder(context.Background(), ports.PaymentOrderRequest{Provider: "paypal", Reference: "WC-1", AmountCents: 0, Currency: "USD"}); err == nil {
		t.Fatal("expected amount validation error")
	}
	if _, err := gateway.CreateOrder(context.Background(), ports.PaymentOrderRequest{Provider: "paypal", Reference: "WC-1", AmountCents: 100, Currency: "INR"}); err == nil {
		t.Fatal("expected currency validation error")
	}
}
