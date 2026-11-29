package opsalert

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wecratfs/commerce/internal/ports"
)

func TestWebhookSenderPostsExpectedPayload(t *testing.T) {
	var payload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("unexpected method %s", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode payload: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	sender, err := NewWebhookSender(server.URL, "https://weevcrafts.com/")
	if err != nil {
		t.Fatalf("new sender: %v", err)
	}
	err = sender.SendOpsAlert(context.Background(), ports.OpsAlert{
		CaseID:      44,
		OrderNumber: "WC-999",
		Kind:        "pickup_clearance",
		Reason:      "Parcel removed from pickup",
		ActionURL:   "/super-admin/orders/WC-999?tab=support&case_id=44",
		CreatedAt:   time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("send ops alert: %v", err)
	}
	if payload["order_number"] != "WC-999" || payload["action_url"] != "https://weevcrafts.com/super-admin/orders/WC-999?tab=support&case_id=44" {
		t.Fatalf("unexpected alert payload: %+v", payload)
	}
}
