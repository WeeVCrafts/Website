package msg91

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/domain/communication"
	"github.com/wecratfs/commerce/internal/ports"
)

type WhatsAppTemplate struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Language  string `json:"language"`
}

type WhatsAppSender struct {
	key, integratedNumber, endpoint string
	templates                       map[string]WhatsAppTemplate
	client                          *http.Client
}

func NewWhatsApp(key, integratedNumber string, templates map[string]WhatsAppTemplate) (*WhatsAppSender, error) {
	if len(key) < 16 || len(key) > 256 || strings.ContainsAny(key, "\r\n\x00\t ") || strings.TrimSpace(integratedNumber) == "" {
		return nil, errors.New("MSG91 WhatsApp configuration invalid")
	}
	return &WhatsAppSender{
		key:              key,
		integratedNumber: strings.TrimSpace(integratedNumber),
		templates:        templates,
		endpoint:         "https://api.msg91.com/api/v5/whatsapp/whatsapp-outbound-message/bulk/",
		client:           &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (s *WhatsAppSender) SendTransactionalWhatsApp(ctx context.Context, job ports.WhatsAppJob) (ports.WhatsAppResult, error) {
	uncertain := ports.WhatsAppResult{Outcome: "uncertain"}
	t, ok := s.templates[job.TemplateKey]
	phone, valid := communication.IndianMobile(job.Phone)
	if !ok || !valid || strings.TrimSpace(t.Name) == "" || !safeVariable(job.Reference) || !safeVariable(job.Update) {
		return ports.WhatsAppResult{Outcome: "skipped"}, errors.New("WhatsApp template or recipient invalid")
	}
	lang := strings.TrimSpace(t.Language)
	if lang == "" {
		lang = "en"
	}
	body, _ := json.Marshal(map[string]any{
		"integrated_number": s.integratedNumber,
		"content_type":      "template",
		"payload": map[string]any{
			"messaging_product": "whatsapp",
			"type":              "template",
			"template": map[string]any{
				"name":      t.Name,
				"namespace": t.Namespace,
				"language":  map[string]string{"code": lang, "policy": "deterministic"},
				"to_and_components": []map[string]any{{
					"to": []string{phone},
					"components": map[string]any{
						"body_1": map[string]string{"type": "text", "value": job.Reference},
						"body_2": map[string]string{"type": "text", "value": job.Update},
					},
				}},
			},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return ports.WhatsAppResult{Outcome: "skipped"}, errors.New("WhatsApp preparation failed")
	}
	req.Header.Set("authkey", s.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return uncertain, errors.New("WhatsApp submission uncertain")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (64<<10)+1))
	if err != nil || len(raw) > 64<<10 {
		return uncertain, errors.New("WhatsApp response uncertain")
	}
	var parsed struct {
		Status    string `json:"status"`
		RequestID string `json:"request_id"`
		Data      struct {
			RequestID string `json:"request_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(raw, &parsed)
	reqID := parsed.RequestID
	if reqID == "" {
		reqID = parsed.Data.RequestID
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 && (strings.EqualFold(parsed.Status, "success") || reqID != "") {
		if reqID == "" {
			reqID = "wa-accepted"
		}
		return ports.WhatsAppResult{Outcome: "accepted", ProviderID: reqID}, nil
	}
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return ports.WhatsAppResult{Outcome: "rejected"}, errors.New("WhatsApp request rejected by provider")
	}
	return uncertain, errors.New("WhatsApp submission uncertain")
}
