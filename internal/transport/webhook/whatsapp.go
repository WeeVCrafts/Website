package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/ports"
)

const MetaWhatsAppCallbackPath = "/webhooks/whatsapp/meta"

type metaWhatsAppWebhookPayload struct {
	Object string `json:"object"`
	Entry  []struct {
		Changes []struct {
			Field string `json:"field"`
			Value struct {
				Statuses []struct {
					ID        string `json:"id"`
					Status    string `json:"status"`
					Timestamp string `json:"timestamp"`
					Errors    []struct {
						Code int `json:"code"`
					} `json:"errors"`
				} `json:"statuses"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

// MetaWhatsAppCallback verifies Meta's webhook handshake on GET and ingests
// HMAC-SHA256 signed delivery/read status updates on POST.
func MetaWhatsAppCallback(verifyToken, appSecret string, record func(context.Context, ports.WhatsAppDeliveryEvent) error) http.Handler {
	token := strings.TrimSpace(verifyToken)
	secret := strings.TrimSpace(appSecret)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")

		switch r.Method {
		case http.MethodGet:
			handleMetaChallenge(w, r, token)
		case http.MethodPost:
			handleMetaWebhookPost(w, r, secret, record)
		default:
			w.Header().Set("Allow", "GET, POST")
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
}

func handleMetaChallenge(w http.ResponseWriter, r *http.Request, expectedToken string) {
	if expectedToken == "" || r.URL.Query().Get("hub.mode") != "subscribe" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	provided := r.URL.Query().Get("hub.verify_token")
	a := sha256.Sum256([]byte(provided))
	b := sha256.Sum256([]byte(expectedToken))
	if subtle.ConstantTimeCompare(a[:], b[:]) != 1 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	challenge := r.URL.Query().Get("hub.challenge")
	if challenge == "" || len(challenge) > 256 || strings.ContainsAny(challenge, "<>\"'\r\n\x00") {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, challenge)
}

func handleMetaWebhookPost(w http.ResponseWriter, r *http.Request, secret string, record func(context.Context, ports.WhatsAppDeliveryEvent) error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	if secret == "" || !validMetaHubSignature(secret, r.Header.Get("X-Hub-Signature-256"), body) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var payload metaWhatsAppWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if payload.Object != "" && payload.Object != "whatsapp_business_account" {
		w.WriteHeader(http.StatusOK)
		return
	}
	if record == nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			for _, st := range change.Value.Statuses {
				msgID := strings.TrimSpace(st.ID)
				state := strings.ToLower(strings.TrimSpace(st.Status))
				if msgID == "" {
					continue
				}
				switch state {
				case "sent", "delivered", "read", "failed":
				default:
					continue
				}
				at := time.Now().UTC()
				if secs, parseErr := strconv.ParseInt(strings.TrimSpace(st.Timestamp), 10, 64); parseErr == nil && secs > 0 {
					at = time.Unix(secs, 0).UTC()
				}
				errCode := ""
				if len(st.Errors) > 0 && st.Errors[0].Code != 0 {
					errCode = strconv.Itoa(st.Errors[0].Code)
				}
				if err := record(ctx, ports.WhatsAppDeliveryEvent{
					ProviderMessageID: msgID,
					State:             state,
					ErrorCode:         errCode,
					At:                at,
				}); err != nil {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
			}
		}
	}
	w.WriteHeader(http.StatusOK)
}

func validMetaHubSignature(secret, header string, body []byte) bool {
	hexDigest, ok := strings.CutPrefix(strings.TrimSpace(header), "sha256=")
	if !ok {
		return false
	}
	provided, err := hex.DecodeString(hexDigest)
	if err != nil || len(provided) != sha256.Size {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hmac.Equal(provided, mac.Sum(nil))
}
