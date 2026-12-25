package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wecratfs/commerce/internal/adapters/msg91"
	"github.com/wecratfs/commerce/internal/ports"
)

func validMetaWhatsAppConfig() WhatsAppConfig {
	return WhatsAppConfig{
		Enabled: true,
		Mode:    "metacloud",
		Meta: MetaCloudConfig{
			Enabled:            true,
			KYCVerified:        true,
			APIVersion:         "v22.0",
			PhoneNumberID:      "123456789012345",
			WABAID:             "987654321098765",
			AccessToken:        "EAAG-fixture-system-user-access-token-123456",
			AppSecret:          "meta-app-secret-value-123456",
			WebhookVerifyToken: "weevcrafts-meta-verify-1234",
			Templates: map[string]ports.MetaWhatsAppTemplate{
				"customer_order":   {Name: "weevcrafts_customer_order", Language: "en", IncludeURLButton: true, BodyParams: 3},
				"seller_order":     {Name: "weevcrafts_seller_order", Language: "en", IncludeURLButton: true, BodyParams: 3},
				"customer_support": {Name: "weevcrafts_customer_support", Language: "en", IncludeURLButton: true, BodyParams: 3},
				"seller_support":   {Name: "weevcrafts_seller_support", Language: "en", IncludeURLButton: true, BodyParams: 3},
				"settlement.paid":  {Name: "weevcrafts_seller_payout", Language: "en", IncludeURLButton: true, BodyParams: 3},
			},
		},
	}
}

func TestMetaWhatsAppValidationRequiresProductionAndCompleteConfig(t *testing.T) {
	cfg := validMetaWhatsAppConfig()
	if err := cfg.Validate("production", false); err != nil {
		t.Fatalf("expected valid Meta Cloud config, got %v", err)
	}
	if err := cfg.Validate("development", false); err == nil {
		t.Fatal("expected development environment to reject live WhatsApp")
	}
	if err := cfg.Validate("production", true); err == nil {
		t.Fatal("expected staging environment to reject live WhatsApp")
	}

	for _, tc := range []struct {
		name   string
		mutate func(*WhatsAppConfig)
	}{
		{"missing kyc", func(c *WhatsAppConfig) { c.Meta.KYCVerified = false }},
		{"bad api version", func(c *WhatsAppConfig) { c.Meta.APIVersion = "22" }},
		{"bad phone id", func(c *WhatsAppConfig) { c.Meta.PhoneNumberID = "abc" }},
		{"missing token", func(c *WhatsAppConfig) { c.Meta.AccessToken = "" }},
		{"short verify token", func(c *WhatsAppConfig) { c.Meta.WebhookVerifyToken = "short" }},
		{"missing app secret", func(c *WhatsAppConfig) { c.Meta.AppSecret = "" }},
		{"missing base template", func(c *WhatsAppConfig) { delete(c.Meta.Templates, "seller_order") }},
		{"uppercase template name", func(c *WhatsAppConfig) {
			s := c.Meta.Templates["customer_order"]
			s.Name = "BadName"
			c.Meta.Templates["customer_order"] = s
		}},
		{"invalid button mode", func(c *WhatsAppConfig) {
			s := c.Meta.Templates["customer_order"]
			s.URLButtonMode = "external"
			c.Meta.Templates["customer_order"] = s
		}},
		{"invalid body params", func(c *WhatsAppConfig) {
			s := c.Meta.Templates["customer_order"]
			s.BodyParams = 5
			c.Meta.Templates["customer_order"] = s
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := validMetaWhatsAppConfig()
			tc.mutate(&c)
			if err := c.Validate("production", false); err == nil {
				t.Fatalf("expected %s to fail validation", tc.name)
			}
		})
	}

	disabled := validMetaWhatsAppConfig()
	disabled.Enabled = false
	disabled.Meta.KYCVerified = false
	disabled.Meta.AccessToken = ""
	if err := disabled.Validate("production", false); err != nil {
		t.Fatalf("disabled WhatsApp blocked startup: %v", err)
	}
}

func TestMetaCloudSecretFileReading(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "wa_token")
	secretPath := filepath.Join(dir, "wa_secret")
	if err := os.WriteFile(tokenPath, []byte("EAAG-file-system-user-access-token-123456\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secretPath, []byte("file-app-secret-123456\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := MetaCloudConfig{AccessTokenFile: tokenPath, AppSecretFile: secretPath}
	tok, err := m.ReadAccessToken()
	if err != nil || tok != "EAAG-file-system-user-access-token-123456" {
		t.Fatalf("token=(%q,%v)", tok, err)
	}
	sec, err := m.ReadAppSecret()
	if err != nil || sec != "file-app-secret-123456" {
		t.Fatalf("secret=(%q,%v)", sec, err)
	}
}

func validMSG91WhatsAppConfig() WhatsAppConfig {
	return WhatsAppConfig{
		Enabled:          true,
		Mode:             "msg91",
		KYCVerified:      true,
		AuthKey:          "fixture-only-msg91-auth-key-123456",
		IntegratedNumber: "918919084232",
		Templates: map[string]msg91.WhatsAppTemplate{
			"customer_order":   {Name: "weevcrafts_customer_order", Namespace: "ns1", Language: "en", BodyParams: 3, IncludeURLButton: true},
			"seller_order":     {Name: "weevcrafts_seller_order", Namespace: "ns1", Language: "en", BodyParams: 3, IncludeURLButton: true},
			"customer_support": {Name: "weevcrafts_customer_support", Namespace: "ns1", Language: "en", BodyParams: 3, IncludeURLButton: true},
			"seller_support":   {Name: "weevcrafts_seller_support", Namespace: "ns1", Language: "en", BodyParams: 3, IncludeURLButton: true},
		},
	}
}

func TestMSG91WhatsAppValidationRequiresCompleteConfigAndBaseTemplates(t *testing.T) {
	cfg := validMSG91WhatsAppConfig()
	if err := cfg.Validate("production", false); err != nil {
		t.Fatalf("expected valid MSG91 WhatsApp config, got %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*WhatsAppConfig)
	}{
		{"missing kyc", func(c *WhatsAppConfig) { c.KYCVerified = false }},
		{"missing number", func(c *WhatsAppConfig) { c.IntegratedNumber = "" }},
		{"missing authkey", func(c *WhatsAppConfig) { c.AuthKey = "" }},
		{"missing base template", func(c *WhatsAppConfig) { delete(c.Templates, "seller_support") }},
		{"invalid body params", func(c *WhatsAppConfig) {
			s := c.Templates["customer_order"]
			s.BodyParams = 5
			c.Templates["customer_order"] = s
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := validMSG91WhatsAppConfig()
			tc.mutate(&c)
			if err := c.Validate("production", false); err == nil {
				t.Fatalf("expected %s to fail validation", tc.name)
			}
		})
	}
}

func TestWhatsAppUtilityOrderSwitch(t *testing.T) {
	t.Setenv("MSG91_WHATSAPP_ORDER_V2", "true")
	t.Setenv("MSG91_WHATSAPP_TEMPLATES", `{"seller_order":{"name":"old","namespace":"ns"}}`)
	cfg := parseWhatsAppConfig()
	for _, key := range []string{"seller_order_v2", "customer_order_v2"} {
		v := cfg.Templates[key]
		if v.Name != "weevcrafts_"+key || v.Language != "en" || v.BodyParams != 3 || !v.IncludeURLButton || v.URLButtonMode != "slug" {
			t.Fatal(key)
		}
	}
	if cfg.Templates["seller_order_v2"].Namespace != "ns" {
		t.Fatal("namespace lost")
	}
}
