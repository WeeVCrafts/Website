package opsalert

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/ports"
)

type WebhookSender struct {
	endpoint, publicURL string
	client              *http.Client
}

func NewWebhookSender(endpoint, publicURL string) (*WebhookSender, error) {
	endpoint = strings.TrimSpace(endpoint)
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("invalid ops alert webhook URL")
	}
	return &WebhookSender{
		endpoint:  endpoint,
		publicURL: strings.TrimRight(publicURL, "/"),
		client:    &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (s *WebhookSender) SendOpsAlert(ctx context.Context, alert ports.OpsAlert) error {
	target := s.publicURL + alert.ActionURL
	text := fmt.Sprintf("[WeevCrafts Ops] %s for order %s — %s (%s)", strings.ReplaceAll(alert.Kind, "_", " "), alert.OrderNumber, alert.Reason, target)
	payload, _ := json.Marshal(map[string]any{
		"text":         text,
		"case_id":      alert.CaseID,
		"order_number": alert.OrderNumber,
		"kind":         alert.Kind,
		"reason":       alert.Reason,
		"action_url":   target,
		"created_at":   alert.CreatedAt.Format(time.RFC3339),
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("ops alert webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}
