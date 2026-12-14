package metacloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/domain/communication"
	"github.com/wecratfs/commerce/internal/ports"
)

const (
	defaultBaseURL    = "https://graph.facebook.com"
	defaultAPIVersion = "v22.0"
	maxResponseBytes  = 64 << 10
)

type ClientOptions struct {
	APIVersion    string
	PhoneNumberID string
	AccessToken   string
	BaseURL       string
	Templates     map[string]ports.MetaWhatsAppTemplate
}

type Client struct {
	endpoint  string
	token     string
	templates map[string]ports.MetaWhatsAppTemplate
	client    *http.Client
}

func NewClient(opts ClientOptions) (*Client, error) {
	token := strings.TrimSpace(opts.AccessToken)
	phoneID := strings.TrimSpace(opts.PhoneNumberID)
	if len(token) < 32 || strings.ContainsAny(token, "\r\n\x00\t ") || phoneID == "" {
		return nil, errors.New("Meta Cloud API WhatsApp configuration invalid")
	}
	version := strings.TrimSpace(opts.APIVersion)
	if version == "" {
		version = defaultAPIVersion
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && !isLoopbackTestHost(parsed.Hostname())) {
		return nil, errors.New("Meta Cloud API base URL invalid")
	}
	templates := make(map[string]ports.MetaWhatsAppTemplate, len(opts.Templates))
	for k, v := range opts.Templates {
		templates[strings.TrimSpace(k)] = v
	}
	return &Client{
		endpoint:  fmt.Sprintf("%s/%s/%s/messages", baseURL, version, url.PathEscape(phoneID)),
		token:     token,
		templates: templates,
		client: &http.Client{
			Timeout: 12 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func isLoopbackTestHost(host string) bool {
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func (c *Client) resolveTemplate(job ports.WhatsAppJob) (ports.MetaWhatsAppTemplate, bool) {
	if evt := strings.TrimSpace(job.EventType); evt != "" {
		if spec, ok := c.templates[evt]; ok && strings.TrimSpace(spec.Name) != "" {
			return spec, true
		}
	}
	spec, ok := c.templates[strings.TrimSpace(job.TemplateKey)]
	if !ok || strings.TrimSpace(spec.Name) == "" {
		return ports.MetaWhatsAppTemplate{}, false
	}
	return spec, true
}

func (c *Client) SendTransactionalWhatsApp(ctx context.Context, job ports.WhatsAppJob) (ports.WhatsAppResult, error) {
	uncertain := ports.WhatsAppResult{Outcome: "uncertain", ProviderName: "metacloud"}
	skipped := ports.WhatsAppResult{Outcome: "skipped", ProviderName: "metacloud"}

	spec, ok := c.resolveTemplate(job)
	phone, validPhone := communication.IndianMobile(job.Phone)
	ref, okRef := communication.SanitizeTemplateText(job.Reference, 80)
	update, okUpdate := communication.SanitizeTemplateText(job.Update, 80)
	if !ok || !validPhone || !okRef || !okUpdate {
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

	lang := strings.TrimSpace(spec.Language)
	if lang == "" {
		lang = "en"
	}

	bodyParams := []map[string]string{
		{"type": "text", "text": ref},
		{"type": "text", "text": update},
	}
	if spec.BodyParams != 2 {
		bodyParams = append(bodyParams, map[string]string{"type": "text", "text": details})
	}

	components := []map[string]any{
		{
			"type":       "body",
			"parameters": bodyParams,
		},
	}

	buttonMode := strings.ToLower(strings.TrimSpace(spec.URLButtonMode))
	if spec.IncludeURLButton && buttonMode != "none" {
		suffix := ""
		if buttonMode == "reference" {
			suffix = ref
		} else {
			suffix = communication.WhatsAppGoSlug(job.TemplateKey, job.EventType, ref, job.ActionPath)
		}
		if _, safe := communication.SanitizeTemplateText(suffix, 120); !safe || strings.ContainsAny(suffix, "/?#&%\\") {
			return skipped, errors.New("WhatsApp URL button suffix invalid")
		}
		components = append(components, map[string]any{
			"type":     "button",
			"sub_type": "url",
			"index":    "0",
			"parameters": []map[string]string{
				{"type": "text", "text": suffix},
			},
		})
	}

	payload, err := json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                phone,
		"type":              "template",
		"template": map[string]any{
			"name":       strings.TrimSpace(spec.Name),
			"language":   map[string]string{"code": lang},
			"components": components,
		},
	})
	if err != nil {
		return skipped, errors.New("WhatsApp preparation failed")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return skipped, errors.New("WhatsApp request construction failed")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return uncertain, errors.New("Meta Cloud API submission uncertain")
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil || len(raw) > maxResponseBytes {
		return uncertain, errors.New("Meta Cloud API response uncertain")
	}

	var parsed struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
		Error struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
			return ports.WhatsAppResult{Outcome: "rejected", ProviderName: "metacloud"}, fmt.Errorf("Meta Cloud API rejected WhatsApp message (status %d)", resp.StatusCode)
		}
		return uncertain, errors.New("Meta Cloud API response payload unreadable")
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if len(parsed.Messages) > 0 && strings.TrimSpace(parsed.Messages[0].ID) != "" {
			return ports.WhatsAppResult{
				Outcome:      "accepted",
				ProviderID:   strings.TrimSpace(parsed.Messages[0].ID),
				ProviderName: "metacloud",
			}, nil
		}
		return uncertain, errors.New("Meta Cloud API returned acceptance without message id")
	}

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return uncertain, fmt.Errorf("Meta Cloud API temporary failure (status %d)", resp.StatusCode)
	}
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		if parsed.Error.Code != 0 {
			return ports.WhatsAppResult{Outcome: "rejected", ProviderName: "metacloud"}, fmt.Errorf("Meta Cloud API rejected WhatsApp message (code %d)", parsed.Error.Code)
		}
		return ports.WhatsAppResult{Outcome: "rejected", ProviderName: "metacloud"}, fmt.Errorf("Meta Cloud API rejected WhatsApp message (status %d)", resp.StatusCode)
	}
	return uncertain, errors.New("Meta Cloud API returned ambiguous HTTP status")
}
