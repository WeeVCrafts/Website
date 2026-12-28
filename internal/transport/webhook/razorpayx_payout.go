package webhook

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/wecratfs/commerce/internal/ports"
)

const RazorpayXPayoutCallbackPath = "/webhooks/razorpayx/payouts"

type RazorpayXPayoutHandler struct {
	verifier   ports.PayoutWebhookVerifier
	repository ports.PayoutWebhookRepository
}

func NewRazorpayXPayoutHandler(verifier ports.PayoutWebhookVerifier, repository ports.PayoutWebhookRepository) *RazorpayXPayoutHandler {
	return &RazorpayXPayoutHandler{verifier: verifier, repository: repository}
}

func (h *RazorpayXPayoutHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h == nil || h.verifier == nil || h.repository == nil {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	event, err := h.verifier.VerifyPayoutWebhook(r.Context(), body, r.Header.Get("X-Razorpay-Signature"), r.Header.Get("X-Razorpay-Event-Id"))
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "webhook rejected"})
		return
	}
	processed, err := h.repository.ProcessPayoutWebhook(r.Context(), event, body)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "webhook processing unavailable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "webhook processing failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"processed": processed})
}

var _ http.Handler = (*RazorpayXPayoutHandler)(nil)
