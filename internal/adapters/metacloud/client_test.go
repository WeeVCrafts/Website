package metacloud

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wecratfs/commerce/internal/ports"
)

func testClient(t *testing.T, templates map[string]ports.MetaWhatsAppTemplate, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := NewClient(ClientOptions{
		APIVersion:    "v22.0",
		PhoneNumberID: "123456789012345",
		AccessToken:   "EAAG-fixture-token-value-1234567890",
		BaseURL:       srv.URL,
		Templates:     templates,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func defaultTestTemplates() map[string]ports.MetaWhatsAppTemplate {
	return map[string]ports.MetaWhatsAppTemplate{
		"customer_order":   {Name: "weevcrafts_customer_order", Language: "en", IncludeURLButton: true, BodyParams: 3},
		"seller_order":     {Name: "weevcrafts_seller_order", Language: "en", IncludeURLButton: true, BodyParams: 3},
		"customer_support": {Name: "weevcrafts_customer_support", Language: "en", IncludeURLButton: true, BodyParams: 3},
		"seller_support":   {Name: "weevcrafts_seller_support", Language: "en", IncludeURLButton: true, BodyParams: 3},
		"settlement.paid":  {Name: "weevcrafts_seller_payout", Language: "en", IncludeURLButton: false, BodyParams: 3},
	}
}

func TestMetaCloudSendsRoleTemplateWithBodyAndDynamicURLButton(t *testing.T) {
	var capturedBody map[string]any
	var authHeader, reqPath string
	client := testClient(t, defaultTestTemplates(), func(w http.ResponseWriter, r *http.Request) {
		authHeader = r.Header.Get("Authorization")
		reqPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(`{"messaging_product":"whatsapp","messages":[{"id":"wamid.HBgMOTE5ODc2NTQzMjEwFQIAERgSMQ=="}]}`))
	})

	res, err := client.SendTransactionalWhatsApp(context.Background(), ports.WhatsAppJob{
		ID:          1,
		UserID:      10,
		TemplateKey: "customer_order",
		EventType:   "package.delivered",
		Phone:       "+91 98765 43210",
		Reference:   "WC-2026-101",
		Update:      "Package delivered",
		ActionPath:  "/orders/WC-2026-101/fulfillment",
	})
	if err != nil || res.Outcome != "accepted" || res.ProviderName != "metacloud" || !strings.HasPrefix(res.ProviderID, "wamid.") {
		t.Fatalf("unexpected result: %+v err=%v", res, err)
	}
	if authHeader != "Bearer EAAG-fixture-token-value-1234567890" || reqPath != "/v22.0/123456789012345/messages" {
		t.Fatalf("auth=%q path=%q", authHeader, reqPath)
	}
	if capturedBody["to"] != "919876543210" {
		t.Fatalf("expected 919876543210, got %v", capturedBody["to"])
	}
	tpl := capturedBody["template"].(map[string]any)
	if tpl["name"] != "weevcrafts_customer_order" {
		t.Fatalf("template name=%v", tpl["name"])
	}
	comps := tpl["components"].([]any)
	if len(comps) != 2 {
		t.Fatalf("expected body + url button components, got %d", len(comps))
	}
	bodyComp := comps[0].(map[string]any)
	bodyParams := bodyComp["parameters"].([]any)
	if len(bodyParams) != 3 {
		t.Fatalf("expected 3 body parameters, got %d", len(bodyParams))
	}
	btnComp := comps[1].(map[string]any)
	btnParams := btnComp["parameters"].([]any)
	if btnParams[0].(map[string]any)["text"] != "ot-WC-2026-101" {
		t.Fatalf("unexpected url suffix %v", btnParams[0])
	}
}

func TestMetaCloudPrefersSpecializedEventTemplateAndFallsBackToRoleTemplate(t *testing.T) {
	var sentNames []string
	client := testClient(t, defaultTestTemplates(), func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Template struct {
				Name string `json:"name"`
			} `json:"template"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		sentNames = append(sentNames, body.Template.Name)
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.test"}]}`))
	})

	// Specific event template present in config (`settlement.paid`)
	_, err := client.SendTransactionalWhatsApp(context.Background(), ports.WhatsAppJob{
		TemplateKey: "seller_order",
		EventType:   "settlement.paid",
		Phone:       "9876543210",
		Reference:   "SETTLE-7",
		Update:      "Weekly payout paid",
		Details:     "Settlement of INR 4,850.00 paid.",
		ActionPath:  "/seller-admin/earnings?tab=payouts",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Event without override falls back to base `seller_order`
	_, err = client.SendTransactionalWhatsApp(context.Background(), ports.WhatsAppJob{
		TemplateKey: "seller_order",
		EventType:   "order.paid_seller",
		Phone:       "9876543210",
		Reference:   "WC-102",
		Update:      "New paid order",
		ActionPath:  "/seller-admin/orders/WC-102/fulfillment",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(sentNames) != 2 || sentNames[0] != "weevcrafts_seller_payout" || sentNames[1] != "weevcrafts_seller_order" {
		t.Fatalf("unexpected template selection order: %v", sentNames)
	}
}

func TestMetaCloudRedactsErrorsAndClassifiesUncertainty(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		outcome string
	}{
		{"400 error code redacted", 400, `{"error":{"code":132000,"message":"Parameter missing for +919876543210 secret"}}`, "rejected"},
		{"401 unauthorized", 401, `{"error":{"code":190,"message":"Bad OAuth token"}}`, "rejected"},
		{"429 rate limited uncertain", 429, `{"error":{"code":130429}}`, "uncertain"},
		{"500 internal error uncertain", 500, `{"error":{"message":"backend trace +919876543210"}}`, "uncertain"},
		{"302 redirect uncertain", 302, ``, "uncertain"},
		{"200 empty wamid uncertain", 200, `{"messages":[]}`, "uncertain"},
		{"200 malformed json uncertain", 200, `{"messages":[`, "uncertain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testClient(t, defaultTestTemplates(), func(w http.ResponseWriter, r *http.Request) {
				if tc.status == 302 {
					w.Header().Set("Location", "https://attacker.invalid")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			res, err := c.SendTransactionalWhatsApp(context.Background(), ports.WhatsAppJob{
				TemplateKey: "customer_order",
				EventType:   "order.paid",
				Phone:       "9876543210",
				Reference:   "WC-999",
				Update:      "Order confirmed",
			})
			if err == nil || res.Outcome != tc.outcome {
				t.Fatalf("got (%+v, %v), want outcome=%s", res, err, tc.outcome)
			}
			if strings.Contains(err.Error(), "9876543210") || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "Bad OAuth") {
				t.Fatalf("sensitive provider detail leaked in error: %v", err)
			}
		})
	}
}

func TestMetaCloudSkipsInvalidInputsWithoutHTTP(t *testing.T) {
	called := false
	c := testClient(t, defaultTestTemplates(), func(w http.ResponseWriter, r *http.Request) {
		called = true
	})
	for _, job := range []ports.WhatsAppJob{
		{TemplateKey: "unknown_key", Phone: "9876543210", Reference: "WC-1", Update: "Ok"},
		{TemplateKey: "customer_order", Phone: "+12025550123", Reference: "WC-1", Update: "Ok"},
		{TemplateKey: "customer_order", Phone: "9876543210", Reference: "WC-1", Update: "Line\nBreak"},
		{TemplateKey: "customer_order", Phone: "9876543210", Reference: "WC-1", Update: "Ok", Details: "Bad\tTab"},
	} {
		res, err := c.SendTransactionalWhatsApp(context.Background(), job)
		if err == nil || res.Outcome != "skipped" {
			t.Fatalf("expected skipped for %+v, got %+v err=%v", job, res, err)
		}
	}
	if called {
		t.Fatal("invalid input contacted Meta Graph API")
	}
}
