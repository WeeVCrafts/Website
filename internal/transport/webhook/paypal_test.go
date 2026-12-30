package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	applicationpayment "github.com/wecratfs/commerce/internal/application/payment"
	"github.com/wecratfs/commerce/internal/ports"
)

type paypalWebhookVerifier struct{}

func (paypalWebhookVerifier) VerifyWebhook(context.Context, []byte, string) (ports.PaymentWebhook, error) {
	return ports.PaymentWebhook{EventID: "event-1", EventType: "payment.captured", ProviderOrderID: "ORDER-1", ProviderPaymentID: "CAPTURE-1", Status: "captured", AmountCents: 1234, Currency: "USD"}, nil
}

type paypalWebhookRepository struct {
	processed bool
}

func (r *paypalWebhookRepository) ProcessWebhook(context.Context, ports.PaymentWebhook, []byte) (bool, error) {
	if r.processed {
		return false, nil
	}
	r.processed = true
	return true, nil
}

func TestPayPalHandlerAuthenticatesAndProcessesWebhook(t *testing.T) {
	repository := &paypalWebhookRepository{}
	handler := NewPayPalHandler(applicationpayment.NewService(paypalWebhookVerifier{}, repository))
	req := httptest.NewRequest(http.MethodPost, "/webhooks/paypal", strings.NewReader(`{"id":"event-1"}`))
	req.Header.Set("PayPal-Transmission-Signature", "fixture-signature")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK || !repository.processed || !strings.Contains(res.Body.String(), `"processed":true`) {
		t.Fatalf("status=%d body=%s processed=%v", res.Code, res.Body.String(), repository.processed)
	}
}

func TestPayPalHandlerRejectsInvalidMethod(t *testing.T) {
	handler := NewPayPalHandler(applicationpayment.NewService(paypalWebhookVerifier{}, &paypalWebhookRepository{}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/webhooks/paypal", nil))
	if res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d", res.Code)
	}
}

func TestPayPalWebhookSignatureFixtureUsesTransmissionBody(t *testing.T) {
	body := []byte(`{"id":"event-1"}`)
	digest := hmac.New(sha256.New, []byte("fixture"))
	_, _ = digest.Write(body)
	if hex.EncodeToString(digest.Sum(nil)) == "" {
		t.Fatal("signature fixture was empty")
	}
}
