package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wecratfs/commerce/internal/ports"
)

func signMetaBody(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestMetaWhatsAppChallengeVerification(t *testing.T) {
	h := MetaWhatsAppCallback("weevcrafts-verify-token-1234", "app-secret-123456", nil)

	req := httptest.NewRequest(http.MethodGet, MetaWhatsAppCallbackPath+"?hub.mode=subscribe&hub.verify_token=weevcrafts-verify-token-1234&hub.challenge=987654321", nil)
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusOK || res.Body.String() != "987654321" {
		t.Fatalf("valid challenge got (%d, %q)", res.Code, res.Body.String())
	}
	if res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing no-store header: %q", res.Header().Get("Cache-Control"))
	}

	for _, url := range []string{
		MetaWhatsAppCallbackPath + "?hub.mode=subscribe&hub.verify_token=wrong&hub.challenge=123",
		MetaWhatsAppCallbackPath + "?hub.mode=other&hub.verify_token=weevcrafts-verify-token-1234&hub.challenge=123",
	} {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != http.StatusForbidden {
			t.Fatalf("%s expected 403, got %d", url, res.Code)
		}
	}
}

func TestMetaWhatsAppWebhookSignaturesAndStatuses(t *testing.T) {
	const secret = "meta-app-secret-for-tests-12345"
	var recorded []ports.WhatsAppDeliveryEvent
	var failRecord bool
	h := MetaWhatsAppCallback("verify-123456789012", secret, func(_ context.Context, ev ports.WhatsAppDeliveryEvent) error {
		if failRecord {
			return errors.New("db unavailable")
		}
		recorded = append(recorded, ev)
		return nil
	})

	statusPayload := `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"statuses":[{"id":"wamid.1","status":"delivered","timestamp":"1765700000"},{"id":"wamid.2","status":"failed","timestamp":"1765700010","errors":[{"code":131026}]}]}}]}]}`

	// Invalid / missing signature rejected with 401
	for _, hdr := range []string{"", "sha256=deadbeef", signMetaBody("wrong-secret", statusPayload)} {
		req := httptest.NewRequest(http.MethodPost, MetaWhatsAppCallbackPath, strings.NewReader(statusPayload))
		if hdr != "" {
			req.Header.Set("X-Hub-Signature-256", hdr)
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != http.StatusUnauthorized {
			t.Fatalf("header %q expected 401, got %d", hdr, res.Code)
		}
	}

	// Oversized (>256 KiB) rejected with 413
	huge := strings.Repeat("a", (256<<10)+128)
	reqHuge := httptest.NewRequest(http.MethodPost, MetaWhatsAppCallbackPath, strings.NewReader(huge))
	reqHuge.Header.Set("X-Hub-Signature-256", signMetaBody(secret, huge))
	resHuge := httptest.NewRecorder()
	h.ServeHTTP(resHuge, reqHuge)
	if resHuge.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body expected 413, got %d", resHuge.Code)
	}

	// Valid delivery + failed events recorded cleanly
	reqOK := httptest.NewRequest(http.MethodPost, MetaWhatsAppCallbackPath, strings.NewReader(statusPayload))
	reqOK.Header.Set("X-Hub-Signature-256", signMetaBody(secret, statusPayload))
	resOK := httptest.NewRecorder()
	h.ServeHTTP(resOK, reqOK)
	if resOK.Code != http.StatusOK || len(recorded) != 2 {
		t.Fatalf("got code=%d recorded=%+v", resOK.Code, recorded)
	}
	if recorded[0].ProviderMessageID != "wamid.1" || recorded[0].State != "delivered" || recorded[1].ErrorCode != "131026" {
		t.Fatalf("unexpected parsed events: %+v", recorded)
	}

	// Inbound customer reply payload (no statuses[]) returns 200 OK cleanly
	inbound := `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"messages":[{"id":"wamid.in","from":"919876543210","type":"text"}]}}]}]}`
	reqIn := httptest.NewRequest(http.MethodPost, MetaWhatsAppCallbackPath, strings.NewReader(inbound))
	reqIn.Header.Set("X-Hub-Signature-256", signMetaBody(secret, inbound))
	resIn := httptest.NewRecorder()
	h.ServeHTTP(resIn, reqIn)
	if resIn.Code != http.StatusOK || len(recorded) != 2 {
		t.Fatalf("expected clean 200 on inbound message, got %d (%d)", resIn.Code, len(recorded))
	}

	// Persistence failure returns 503 so Meta retries
	failRecord = true
	reqRetry := httptest.NewRequest(http.MethodPost, MetaWhatsAppCallbackPath, strings.NewReader(statusPayload))
	reqRetry.Header.Set("X-Hub-Signature-256", signMetaBody(secret, statusPayload))
	resRetry := httptest.NewRecorder()
	h.ServeHTTP(resRetry, reqRetry)
	if resRetry.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on store error, got %d", resRetry.Code)
	}
}
