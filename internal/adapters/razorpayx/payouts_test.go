package razorpayx

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wecratfs/commerce/internal/ports"
)

func TestGatewayCreatesBankPayoutWithIdempotencyAndMapsProcessed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/payouts" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		user, password, ok := r.BasicAuth()
		if !ok || user != "key" || password != "secret" {
			t.Fatalf("missing basic auth")
		}
		if got := r.Header.Get("X-Payout-Idempotency"); got != "settlement_123" {
			t.Fatalf("idempotency key = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]any{"account_number": "debit-1", "fund_account_id": "fa_1", "amount": float64(12500), "currency": "INR", "mode": "NEFT", "purpose": "payout", "queue_if_low_balance": true, "reference_id": "settlement_123"} {
			if body[key] != want {
				t.Fatalf("body[%s] = %#v, want %#v", key, body[key], want)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"pout_1","amount":12500,"currency":"INR","status":"processed","reference_id":"settlement_123"}`))
	}))
	defer server.Close()

	gateway := NewGateway("key", "secret", "debit-1", server.URL, "NEFT")
	result, err := gateway.SendPayout(context.Background(), ports.PayoutRequest{
		Reference: "settlement_123", AmountCents: 12500, Currency: "INR", Method: "bank", ProviderRecipient: "fa_1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ProviderTransferID != "pout_1" || result.Status != "processed" || result.AmountCents != 12500 || result.Currency != "INR" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestGatewayLooksUpUPIPayoutByReference(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/payouts" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		if r.URL.Query().Get("account_number") != "debit-1" || r.URL.Query().Get("reference_id") != "settlement_upi" {
			t.Fatalf("unexpected lookup query: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"pout_2","amount":9000,"currency":"INR","status":"processing","reference_id":"settlement_upi"}]}`))
	}))
	defer server.Close()

	gateway := NewGateway("key", "secret", "debit-1", server.URL, "NEFT")
	result, err := gateway.LookupPayout(context.Background(), "settlement_upi")
	if err != nil {
		t.Fatal(err)
	}
	if result.ProviderTransferID != "pout_2" || result.Status != "pending" || result.AmountCents != 9000 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestGatewayCreatesUPIPayoutWithUPIMode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Mode string `json:"mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Mode != "UPI" {
			t.Fatalf("mode = %q, want UPI", body.Mode)
		}
		_, _ = w.Write([]byte(`{"id":"pout_upi","amount":10000,"currency":"INR","status":"queued","reference_id":"settlement_upi_create"}`))
	}))
	defer server.Close()

	gateway := NewGateway("key", "secret", "debit-1", server.URL, "NEFT")
	result, err := gateway.SendPayout(context.Background(), ports.PayoutRequest{
		Reference: "settlement_upi_create", AmountCents: 10000, Currency: "INR", Method: "upi", ProviderRecipient: "fa_upi",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "pending" || result.ProviderTransferID != "pout_upi" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestGatewayRejectsIncompleteConfigurationAndUnsupportedStatus(t *testing.T) {
	if _, err := NewGateway("", "secret", "debit-1", "", "NEFT").LookupPayout(context.Background(), "ref"); err == nil {
		t.Fatal("expected missing credential error")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"pout_3","amount":9000,"currency":"INR","status":"unknown","reference_id":"ref"}`))
	}))
	defer server.Close()
	gateway := NewGateway("key", "secret", "debit-1", server.URL, "NEFT")
	if _, err := gateway.SendPayout(context.Background(), ports.PayoutRequest{Reference: "ref", AmountCents: 9000, Currency: "INR", Method: "upi", ProviderRecipient: "fa_1"}); err == nil {
		t.Fatal("expected unsupported status error")
	}
	if _, err := gateway.SendPayout(context.Background(), ports.PayoutRequest{Reference: "ref", AmountCents: 99, Currency: "INR", Method: "upi", ProviderRecipient: "fa_1"}); err == nil {
		t.Fatal("expected provider minimum amount error")
	}
}

func TestGatewayVerifiesPayoutWebhookAndNormalizesStatus(t *testing.T) {
	const raw = `{"entity":"event","event":"payout.processed","payload":{"payout":{"entity":{"id":"pout_9","amount":12500,"currency":"INR","status":"processed","reference_id":"SETTLE-9"}}}}`
	mac := hmac.New(sha256.New, []byte("webhook-secret"))
	_, _ = mac.Write([]byte(raw))
	signature := hex.EncodeToString(mac.Sum(nil))
	gateway := NewGatewayWithWebhookSecret("key", "secret", "debit-1", "", "NEFT", "webhook-secret")
	event, err := gateway.VerifyPayoutWebhook(context.Background(), []byte(raw), signature, "evt_9")
	if err != nil {
		t.Fatal(err)
	}
	if event.EventID != "evt_9" || event.Status != "processed" || event.ProviderTransferID != "pout_9" || event.Reference != "SETTLE-9" || event.AmountCents != 12500 {
		t.Fatalf("unexpected webhook: %+v", event)
	}
	if _, err := gateway.VerifyPayoutWebhook(context.Background(), []byte(raw), "bad", "evt_9"); err == nil {
		t.Fatal("invalid payout webhook signature was accepted")
	}
}

func TestGatewayFallsBackToDigestAndHandlesQueuedWebhook(t *testing.T) {
	const raw = `{"event":"payout.queued","payload":{"payout":{"entity":{"id":"pout_10","amount":10000,"currency":"INR","status":"queued","reference_id":"SETTLE-10"}}}}`
	mac := hmac.New(sha256.New, []byte("webhook-secret"))
	_, _ = mac.Write([]byte(raw))
	gateway := NewGatewayWithWebhookSecret("key", "secret", "debit-1", "", "NEFT", "webhook-secret")
	event, err := gateway.VerifyPayoutWebhook(context.Background(), []byte(raw), hex.EncodeToString(mac.Sum(nil)), "")
	if err != nil {
		t.Fatal(err)
	}
	if event.Status != "pending" || event.EventID == "" || len(event.EventID) < len("razorpayx_") {
		t.Fatalf("unexpected queued webhook: %+v", event)
	}
}
