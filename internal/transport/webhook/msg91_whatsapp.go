package webhook

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/wecratfs/commerce/internal/ports"
)

const MSG91WhatsAppPath = "/webhooks/whatsapp/msg91"

var msg91ReasonCode = regexp.MustCompile(`^[0-9]{3,6}$`)

// Configure MSG91 Outbound Report Received to send only these three fields.
// Store the numeric reason, never the raw message or recipient.
func MSG91WhatsAppCallback(secret string, record func(context.Context, ports.WhatsAppDeliveryEvent) error) http.Handler {
	expected := sha256.Sum256([]byte("Bearer " + secret))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(405)
			return
		}
		actual := sha256.Sum256([]byte(r.Header.Get("Authorization")))
		if len(secret) < 32 || subtle.ConstantTimeCompare(actual[:], expected[:]) != 1 {
			w.WriteHeader(403)
			return
		}
		var report struct {
			RequestID string `json:"requestId"`
			EventName string `json:"eventName"`
			Reason    string `json:"reason"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		if dec.Decode(&report) != nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		event := ports.WhatsAppDeliveryEvent{ProviderName: "msg91", ProviderMessageID: strings.TrimSpace(report.RequestID), State: strings.ToLower(strings.TrimSpace(report.EventName))}
		if event.ProviderMessageID == "" || len(event.ProviderMessageID) > 256 {
			w.WriteHeader(400)
			return
		}
		switch event.State {
		case "sent", "delivered", "read":
		case "failed", "failed by meta":
			event.State = "failed"
			code, _, _ := strings.Cut(strings.TrimSpace(report.Reason), ":")
			if msg91ReasonCode.MatchString(code) {
				event.ErrorCode = code
			}
		default:
			w.WriteHeader(400)
			return
		}
		if err := record(r.Context(), event); err != nil {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(200)
	})
}
