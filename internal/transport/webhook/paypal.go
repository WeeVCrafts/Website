package webhook

import (
	"errors"
	"io"
	"net/http"

	applicationpayment "github.com/wecratfs/commerce/internal/application/payment"
)

// PayPalHandler keeps PayPal delivery isolated from the Razorpay callback.
// The adapter authenticates the raw body before the application repository is
// allowed to mutate payment state.
type PayPalHandler struct{ payments *applicationpayment.Service }

func NewPayPalHandler(payments *applicationpayment.Service) *PayPalHandler {
	return &PayPalHandler{payments: payments}
}

func (h *PayPalHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.payments == nil {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	processed, err := h.payments.HandleWebhook(r.Context(), body, r.Header.Get("PayPal-Transmission-Signature"), r.Header.Get("PayPal-Transmission-Id"))
	if errors.Is(err, applicationpayment.ErrWebhookRejected) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "webhook rejected"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "webhook processing failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"processed": processed})
}
