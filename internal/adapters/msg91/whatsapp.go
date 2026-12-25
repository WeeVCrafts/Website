package msg91

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/domain/communication"
	"github.com/wecratfs/commerce/internal/ports"
)

type WhatsAppTemplate struct {
	Name             string `json:"name"`
	Namespace        string `json:"namespace"`
	Language         string `json:"language"`
	BodyParams       int    `json:"body_params,omitempty"`
	IncludeURLButton bool   `json:"include_url_button,omitempty"`
	URLButtonMode    string `json:"url_button_mode,omitempty"`
}

type WhatsAppSender struct {
	key, integratedNumber, endpoint string
	templates                       map[string]WhatsAppTemplate
	client                          *http.Client
}

func normalizeIntegratedNumber(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if indian, ok := communication.IndianMobile(trimmed); ok {
		return indian
	}
	var digits strings.Builder
	for _, r := range trimmed {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	if digits.Len() >= 8 && digits.Len() <= 15 {
		return digits.String()
	}
	return trimmed
}

func NewWhatsApp(key, integratedNumber string, templates map[string]WhatsAppTemplate) (*WhatsAppSender, error) {
	num := normalizeIntegratedNumber(integratedNumber)
	if len(key) < 16 || len(key) > 256 || strings.ContainsAny(key, "\r\n\x00\t ") || num == "" {
		return nil, errors.New("MSG91 WhatsApp configuration invalid")
	}
	copied := make(map[string]WhatsAppTemplate, len(templates))
	for k, v := range templates {
		copied[strings.TrimSpace(k)] = v
	}
	return &WhatsAppSender{
		key:              key,
		integratedNumber: num,
		templates:        copied,
		endpoint:         "https://control.msg91.com/api/v5/whatsapp/whatsapp-outbound-message/bulk/",
		client:           &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (s *WhatsAppSender) resolveTemplate(job ports.WhatsAppJob) (WhatsAppTemplate, bool) {
	if evt := strings.TrimSpace(job.EventType); evt != "" {
		if t, ok := s.templates[evt]; ok && strings.TrimSpace(t.Name) != "" {
			return t, true
		}
	}
	// V2 is opt-in per audience after provider approval. Preserve explicit
	// event overrides and keep reviews, payouts and support on existing routes.
	key := strings.TrimSpace(job.TemplateKey)
	if key == "customer_order" || key == "seller_order" {
		switch job.EventType {
		case "fulfillment.shipped", "fulfillment.delivered", "fulfillment.delivered_seller", "order.paid", "order.paid_seller", "order.confirmed_by_seller",
			"package.packed", "package.booked_seller", "package.shipped", "package.dispatched",
			"package.out_for_delivery", "package.delivered", "package.delivered_seller",
			"package.ndr", "package.rto", "cancellation.requested", "cancellation.completed",
			"cancellation.rejected", "refund.pending", "refund.processed":
			if v, ok := s.templates[key+"_v2"]; ok && v.Name == "weevcrafts_"+key+"_v2" &&
				v.BodyParams == 3 && v.IncludeURLButton && (v.URLButtonMode == "" || v.URLButtonMode == "slug") {
				return v, true
			}
		}
	}
	t, ok := s.templates[key]
	if !ok || strings.TrimSpace(t.Name) == "" {
		return WhatsAppTemplate{}, false
	}
	return t, true
}

func (s *WhatsAppSender) SendTransactionalWhatsApp(ctx context.Context, job ports.WhatsAppJob) (ports.WhatsAppResult, error) {
	uncertain := ports.WhatsAppResult{Outcome: "uncertain", ProviderName: "msg91"}
	skipped := ports.WhatsAppResult{Outcome: "skipped", ProviderName: "msg91"}
	t, ok := s.resolveTemplate(job)
	phone, valid := communication.IndianMobile(job.Phone)
	ref, okRef := communication.SanitizeTemplateText(job.Reference, 80)
	update, okUpdate := communication.SanitizeTemplateText(job.Update, 80)
	if !ok || !valid || !okRef || !okUpdate {
		return skipped, errors.New("WhatsApp template or recipient invalid")
	}
	details := ""
	if strings.TrimSpace(job.Details) != "" {
		var okDetails bool
		details, okDetails = communication.SanitizeTemplateText(job.Details, 300)
		if !okDetails {
			return skipped, errors.New("WhatsApp detail variable contains invalid control characters")
		}
	} else {
		var okDetails bool
		details, okDetails = communication.SanitizeTemplateText(
			communication.DefaultWhatsAppDetails(job.TemplateKey, job.EventType, ref),
			300,
		)
		if !okDetails {
			return skipped, errors.New("WhatsApp default details unavailable")
		}
	}
	lang := strings.TrimSpace(t.Language)
	if lang == "" {
		lang = "en"
	}
	components := map[string]any{
		"body_1": map[string]string{"type": "text", "value": ref},
		"body_2": map[string]string{"type": "text", "value": update},
	}
	if t.BodyParams == 3 && t.Name == "weevcrafts_"+job.TemplateKey+"_v2" && job.ProductSummary != "" {
		photo := publicOrderPhoto(job.ProductImage)
		if photo != "" {
			// The original V2 bodies have no media header. Only a separately
			// approved media mapping may receive a header component.
			media := s.templates[job.TemplateKey+"_v2_image"]
			if media.Name == "weevcrafts_"+job.TemplateKey+"_v2_image" && media.BodyParams == 3 && media.IncludeURLButton && media.URLButtonMode == "slug" && media.Language == lang {
				t = media
				components["header_1"] = map[string]string{"type": "image", "value": photo}
				photo = ""
			}
		}
		details = orderBody(job.ProductSummary, details, photo)
	}
	if t.BodyParams == 3 {
		components["body_3"] = map[string]string{"type": "text", "value": details}
	}
	buttonMode := strings.ToLower(strings.TrimSpace(t.URLButtonMode))
	if t.IncludeURLButton && buttonMode != "none" {
		suffix := ""
		if buttonMode == "reference" {
			suffix = ref
		} else {
			suffix = communication.WhatsAppGoSlug(job.TemplateKey, job.EventType, ref, job.ActionPath)
		}
		if _, safe := communication.SanitizeTemplateText(suffix, 120); !safe || strings.ContainsAny(suffix, "/?#&%\\") {
			return skipped, errors.New("WhatsApp URL button suffix invalid")
		}
		components["button_1"] = map[string]string{
			"subtype": "url",
			"type":    "text",
			"value":   suffix,
		}
	}
	templatePayload := map[string]any{
		"name":     strings.TrimSpace(t.Name),
		"language": map[string]string{"code": lang, "policy": "deterministic"},
		"to_and_components": []map[string]any{{
			"to":         []string{phone},
			"components": components,
		}},
	}
	if ns := strings.TrimSpace(t.Namespace); ns != "" {
		templatePayload["namespace"] = ns
	}
	body, _ := json.Marshal(map[string]any{
		"integrated_number": s.integratedNumber,
		"content_type":      "template",
		"payload": map[string]any{
			"messaging_product": "whatsapp",
			"type":              "template",
			"template":          templatePayload,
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
		Status    string          `json:"status"`
		HasError  bool            `json:"hasError"`
		RequestID string          `json:"request_id"`
		Data      json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(raw, &parsed)
	reqID := strings.TrimSpace(parsed.RequestID)
	if reqID == "" && len(parsed.Data) > 0 && parsed.Data[0] == '{' {
		var dataObj struct {
			RequestID string `json:"request_id"`
		}
		_ = json.Unmarshal(parsed.Data, &dataObj)
		reqID = strings.TrimSpace(dataObj.RequestID)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 && !parsed.HasError && (strings.EqualFold(parsed.Status, "success") || reqID != "") {
		if reqID == "" {
			return uncertain, errors.New("WhatsApp acceptance missing request ID")
		}
		return ports.WhatsAppResult{Outcome: "accepted", ProviderID: reqID, ProviderName: "msg91"}, nil
	}
	if resp.StatusCode == http.StatusTooManyRequests && reqID == "" {
		delay := time.Minute
		if raw := resp.Header.Get("Retry-After"); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n >= 0 && n <= 86400 {
				delay = max(delay, time.Duration(n)*time.Second)
			} else if at, err := http.ParseTime(raw); err == nil {
				delay = max(delay, time.Until(at).Round(time.Second)+time.Second)
			} else {
				delay = 0
			}
		}
		return ports.WhatsAppResult{Outcome: "rejected", ProviderName: "msg91", RetryAfter: delay}, errors.New("WhatsApp rate limited")
	}
	if (resp.StatusCode >= 400 && resp.StatusCode < 500) || (resp.StatusCode >= 200 && resp.StatusCode < 300 && (parsed.HasError || strings.EqualFold(parsed.Status, "fail"))) {
		return ports.WhatsAppResult{Outcome: "rejected", ProviderName: "msg91"}, errors.New("WhatsApp request rejected by provider")
	}
	return uncertain, errors.New("WhatsApp submission uncertain")
}

// Never include signed URLs, private attachments or an arbitrary seller host.
func publicOrderPhoto(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Contains(u.Path, "..") || strings.Contains(u.Path, "\\") {
		return ""
	}
	if u.Host != "" && (u.Host != "weevcrafts.com" || u.Scheme != "https") {
		return ""
	}
	if !strings.HasPrefix(u.Path, "/assets/images/") && !strings.HasPrefix(u.Path, "/media/products/") {
		return ""
	}
	if strings.HasSuffix(u.Path, ".svg") {
		return ""
	}
	photo := "https://weevcrafts.com" + u.EscapedPath()
	if len(photo) > 155 {
		return ""
	}
	return photo
}

func orderBody(products, details, photo string) string {
	products = strings.Join(strings.Fields(products), " ")
	suffix := ""
	if photo != "" {
		suffix = " · Photo: " + photo
	}
	room := 300 - len([]rune(suffix))
	shorten := func(s string, n int) string {
		r := []rune(s)
		if len(r) <= n {
			return s
		}
		return string(r[:n-1]) + "…"
	}
	items := shorten(products, max(48, room-3-len([]rune(details))))
	return items + " · " + shorten(details, room-3-len([]rune(items))) + suffix
}
