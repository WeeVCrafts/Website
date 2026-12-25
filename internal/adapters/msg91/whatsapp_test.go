package msg91

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wecratfs/commerce/internal/ports"
)

func testWhatsAppSender(t *testing.T, handler http.HandlerFunc, templates map[string]WhatsAppTemplate) *WhatsAppSender {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	s, err := NewWhatsApp("fixture-only-authentication-key", "8919084232", templates)
	if err != nil {
		t.Fatal(err)
	}
	s.endpoint = server.URL
	return s
}

func TestMSG91WhatsAppSendsEventOverrideWithDetailsAndButton(t *testing.T) {
	templates := map[string]WhatsAppTemplate{
		"customer_order": {Name: "weevcrafts_customer_order", Language: "en"},
		"package.shipped": {
			Name:             "weevcrafts_package_shipped",
			Namespace:        "ns_12345",
			Language:         "en",
			BodyParams:       3,
			IncludeURLButton: true,
		},
	}
	s := testWhatsAppSender(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("authkey") != "fixture-only-authentication-key" {
			t.Errorf("unexpected method/auth header: %s", r.Method)
		}
		var payload struct {
			IntegratedNumber string `json:"integrated_number"`
			ContentType      string `json:"content_type"`
			Payload          struct {
				Template struct {
					Name            string `json:"name"`
					Namespace       string `json:"namespace"`
					ToAndComponents []struct {
						To         []string                  `json:"to"`
						Components map[string]map[string]any `json:"components"`
					} `json:"to_and_components"`
				} `json:"template"`
			} `json:"payload"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.IntegratedNumber != "918919084232" {
			t.Fatalf("expected normalized integrated_number 918919084232, got %q", payload.IntegratedNumber)
		}
		tpl := payload.Payload.Template
		if tpl.Name != "weevcrafts_package_shipped" || tpl.Namespace != "ns_12345" || len(tpl.ToAndComponents) != 1 {
			t.Fatalf("unexpected template envelope: %+v", tpl)
		}
		comp := tpl.ToAndComponents[0].Components
		if comp["body_1"]["value"] != "WC-999" || comp["body_2"]["value"] != "Package shipped" {
			t.Fatalf("unexpected body_1/body_2: %+v", comp)
		}
		if !strings.Contains(comp["body_3"]["value"].(string), "Courier: Delhivery") {
			t.Fatalf("expected body_3 details, got %+v", comp["body_3"])
		}
		if comp["button_1"]["subtype"] != "url" || comp["button_1"]["value"] == "" {
			t.Fatalf("expected url button component, got %+v", comp["button_1"])
		}
		w.Write([]byte(`{"status":"success","hasError":false,"data":"Your request is in process, check delivery reports for status","errors":null,"request_id":"req_wa_123"}`))
	}, templates)

	res, err := s.SendTransactionalWhatsApp(context.Background(), ports.WhatsAppJob{
		TemplateKey: "customer_order",
		EventType:   "package.shipped",
		Phone:       "+91 9876543210",
		Reference:   "WC-999",
		Update:      "Package shipped",
		Details:     "Courier: Delhivery · AWB: DLV12345.",
		ActionPath:  "/orders/WC-999",
	})
	if err != nil || res.Outcome != "accepted" || res.ProviderID != "req_wa_123" || res.ProviderName != "msg91" {
		t.Fatalf("unexpected result: %+v, err=%v", res, err)
	}
}

func TestMSG91WhatsAppFallsBackToBaseTemplateAndRejectsInvalidInput(t *testing.T) {
	templates := map[string]WhatsAppTemplate{
		"seller_order": {Name: "weevcrafts_seller_order", Language: "en", BodyParams: 2},
	}
	called := 0
	s := testWhatsAppSender(t, func(w http.ResponseWriter, r *http.Request) {
		called++
		w.Write([]byte(`{"status":"success","data":{"request_id":"req_wa_456"}}`))
	}, templates)

	res, err := s.SendTransactionalWhatsApp(context.Background(), ports.WhatsAppJob{
		TemplateKey: "seller_order",
		EventType:   "order.paid_seller",
		Phone:       "9876543210",
		Reference:   "WC-777",
		Update:      "New paid order",
	})
	if err != nil || res.Outcome != "accepted" || res.ProviderID != "req_wa_456" || res.ProviderName != "msg91" {
		t.Fatalf("unexpected fallback result: %+v, err=%v", res, err)
	}
	if called != 1 {
		t.Fatalf("expected 1 HTTP call, got %d", called)
	}

	badRes, badErr := s.SendTransactionalWhatsApp(context.Background(), ports.WhatsAppJob{
		TemplateKey: "seller_order",
		Phone:       "9876543210",
		Reference:   "WC-777",
		Update:      "Bad\nLinebreak",
	})
	if badErr == nil || badRes.Outcome != "skipped" || badRes.ProviderName != "msg91" || called != 1 {
		t.Fatalf("expected invalid job to be skipped without HTTP call, got %+v err=%v calls=%d", badRes, badErr, called)
	}

	rawSender, err := NewWhatsApp("fixture-only-authentication-key", "8919084232", templates)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(rawSender.endpoint, "/bulk/") {
		t.Fatalf("expected MSG91 endpoint with trailing slash to avoid 301 redirect, got %q", rawSender.endpoint)
	}
}

func TestMSG91WhatsAppMissingReceiptIsUncertain(t *testing.T) {
	s := testWhatsAppSender(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"status":"success"}`)) }, map[string]WhatsAppTemplate{"seller_order": {Name: "weevcrafts_seller_order", Language: "en", BodyParams: 2}})
	result, err := s.SendTransactionalWhatsApp(t.Context(), ports.WhatsAppJob{TemplateKey: "seller_order", EventType: "order.paid_seller", Phone: "9876543210", Reference: "WC-777", Update: "New paid order"})
	if err == nil || result.Outcome != "uncertain" || result.ProviderID != "" {
		t.Fatal(result, err)
	}
}

func TestOrderTemplateV2AudienceAndFallback(t *testing.T) {
	s := &WhatsAppSender{templates: map[string]WhatsAppTemplate{
		"customer_order": {Name: "customer_base"}, "seller_order": {Name: "seller_base"},
		"package.shipped": {Name: "specific"},
	}}
	check := func(key, event, want string) {
		t.Helper()
		got, ok := s.resolveTemplate(ports.WhatsAppJob{TemplateKey: key, EventType: event})
		if !ok || got.Name != want {
			t.Fatalf("%s %s: %q", key, event, got.Name)
		}
	}
	check("customer_order", "cancellation.completed", "customer_base")
	for _, role := range []string{"customer", "seller"} {
		key := role + "_order"
		v := WhatsAppTemplate{Name: "weevcrafts_" + key + "_v2", Language: "en", BodyParams: 3, IncludeURLButton: true}
		s.templates[key+"_v2"] = v
		check(key, "cancellation.completed", v.Name)
		check(key, "refund.processed", v.Name)
		check(key, "package.shipped", "specific")
		check(key, "order.review_prompt", role+"_base")
		check(key, "settlement.paid", role+"_base")
		v.BodyParams = 2
		s.templates[key+"_v2"] = v
		check(key, "cancellation.completed", role+"_base")
	}
}

func TestWhatsAppUtilityOrderProducts(t *testing.T) {
	for _, role := range []string{"seller", "customer"} {
		key := role + "_order"
		for _, withHeader := range []bool{false, true} {
			v := WhatsAppTemplate{Name: "weevcrafts_" + key + "_v2", Language: "en", BodyParams: 3, IncludeURLButton: true, URLButtonMode: "slug"}
			templates := map[string]WhatsAppTemplate{key: {Name: "old"}, key + "_v2": v}
			if withHeader {
				v.Name += "_image"
				templates[key+"_v2_image"] = v
			}
			sender := testWhatsAppSender(t, func(w http.ResponseWriter, r *http.Request) {
				var b struct {
					Payload struct {
						Template struct {
							Name       string
							Components []struct {
								Components map[string]struct{ Value, Type string }
							} `json:"to_and_components"`
						}
					}
				}
				if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
					t.Error(err)
					return
				}
				if b.Payload.Template.Name != v.Name || len(b.Payload.Template.Components) != 1 {
					t.Error("wrong template")
					return
				}
				c := b.Payload.Template.Components[0].Components
				if !strings.Contains(c["body_3"].Value, "2 × Indigo") || c["button_1"].Value == "" {
					t.Error("missing details or link")
				}
				image := "https://weevcrafts.com/media/products/111"
				if withHeader {
					if c["header_1"].Value != image || c["header_1"].Type != "image" {
						t.Error("missing photo")
					}
				} else if !strings.Contains(c["body_3"].Value, image) || c["header_1"].Type != "" {
					t.Error("text-only V2 should include photo link")
				}
				w.Write([]byte(`{"status":"success","request_id":"fixture"}`))
			}, templates)
			event := "order.paid"
			if role == "seller" {
				event = "order.paid_seller"
			}
			result, err := sender.SendTransactionalWhatsApp(t.Context(), ports.WhatsAppJob{TemplateKey: key, EventType: event, Reference: "WC-123", Phone: "+919876543210", Update: "Order confirmed", Details: "Check the order.", ProductSummary: "2 × Indigo", ProductImage: "/media/products/111"})
			if err != nil || result.Outcome != "accepted" {
				t.Fatal(err)
			}
		}
	}
	for _, raw := range []string{"https://other.invalid/media/products/1", "/assets/images/../private", "/media/products/12?token=secret", "/assets/images/product-unavailable.svg"} {
		if publicOrderPhoto(raw) != "" {
			t.Fatalf("invalid photo %s", raw)
		}
	}
}

func TestWhatsAppRetryOnlyExplicitRateLimit(t *testing.T) {
	for _, code := range []int{429, 500, 403} {
		sender := testWhatsAppSender(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "100")
			w.WriteHeader(code)
		}, map[string]WhatsAppTemplate{"seller_order": {Name: "seller", BodyParams: 2}})
		result, _ := sender.SendTransactionalWhatsApp(t.Context(), ports.WhatsAppJob{TemplateKey: "seller_order", Phone: "+919876543210", Reference: "WC-123", Update: "Booked"})
		if (result.RetryAfter.Seconds() == 100) != (code == 429) {
			t.Fatal(code, result)
		}
	}
}
