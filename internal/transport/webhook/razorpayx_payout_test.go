package webhook

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wecratfs/commerce/internal/ports"
)

type payoutWebhookVerifier struct {
	event ports.PayoutWebhook
	err   error
}

func (v payoutWebhookVerifier) VerifyPayoutWebhook(context.Context, []byte, string, string) (ports.PayoutWebhook, error) {
	return v.event, v.err
}

type payoutWebhookRepository struct {
	processed int
	err       error
	events    map[string]bool
}

func (r *payoutWebhookRepository) ProcessPayoutWebhook(_ context.Context, event ports.PayoutWebhook, _ []byte) (bool, error) {
	if r.err != nil {
		return false, r.err
	}
	if r.events == nil {
		r.events = map[string]bool{}
	}
	if r.events[event.EventID] {
		return false, nil
	}
	r.events[event.EventID] = true
	r.processed++
	return r.processed == 1, nil
}

func TestRazorpayXPayoutHandlerRejectsInvalidAndDeduplicatesEvents(t *testing.T) {
	repository := &payoutWebhookRepository{}
	handler := NewRazorpayXPayoutHandler(payoutWebhookVerifier{event: ports.PayoutWebhook{EventID: "evt_1", EventType: "payout.processed", ProviderTransferID: "pout_1", Reference: "SETTLE-1", Status: "processed", AmountCents: 10000, Currency: "INR"}}, repository)
	for _, tc := range []struct {
		body   string
		status int
		want   string
	}{
		{body: "bad", status: http.StatusOK, want: `"processed":true`},
		{body: "bad", status: http.StatusOK, want: `"processed":false`},
	} {
		req := httptest.NewRequest(http.MethodPost, RazorpayXPayoutCallbackPath, strings.NewReader(tc.body))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != tc.status || !strings.Contains(response.Body.String(), tc.want) {
			t.Fatalf("status=%d body=%s", response.Code, response.Body)
		}
	}
	if repository.processed != 1 {
		t.Fatalf("repository calls=%d", repository.processed)
	}
	get := httptest.NewRequest(http.MethodGet, RazorpayXPayoutCallbackPath, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, get)
	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status=%d", response.Code)
	}
}

func TestRazorpayXPayoutHandlerMapsVerifierAndRepositoryFailures(t *testing.T) {
	badVerifier := NewRazorpayXPayoutHandler(payoutWebhookVerifier{err: context.Canceled}, &payoutWebhookRepository{})
	req := httptest.NewRequest(http.MethodPost, RazorpayXPayoutCallbackPath, strings.NewReader(`{}`))
	response := httptest.NewRecorder()
	badVerifier.ServeHTTP(response, req)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("verifier failure status=%d", response.Code)
	}
	badRepository := NewRazorpayXPayoutHandler(payoutWebhookVerifier{event: ports.PayoutWebhook{EventID: "evt", EventType: "payout.processed"}}, &payoutWebhookRepository{err: context.DeadlineExceeded})
	response = httptest.NewRecorder()
	badRepository.ServeHTTP(response, req)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("repository timeout status=%d", response.Code)
	}
}
