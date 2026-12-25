package config

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"

	msg91adapter "github.com/wecratfs/commerce/internal/adapters/msg91"
	"github.com/wecratfs/commerce/internal/ports"
)

var (
	metaAPIVersionPattern   = regexp.MustCompile(`^v[0-9]{2,3}\.[0-9]+$`)
	metaNumericIDPattern    = regexp.MustCompile(`^[0-9]{6,32}$`)
	metaTemplateNamePattern = regexp.MustCompile(`^[a-z0-9_]{1,512}$`)
	metaTemplateLangPattern = regexp.MustCompile(`^[a-z]{2}(?:_[A-Z]{2})?$`)
)

var requiredWhatsAppTemplateKeys = []string{
	"customer_order",
	"seller_order",
	"customer_support",
	"seller_support",
}

type MetaCloudConfig struct {
	Enabled            bool
	KYCVerified        bool
	APIVersion         string
	PhoneNumberID      string
	WABAID             string
	AccessToken        string
	AccessTokenFile    string
	AppSecret          string
	AppSecretFile      string
	WebhookVerifyToken string
	Templates          map[string]ports.MetaWhatsAppTemplate
	parseError         bool
}

type WhatsAppConfig struct {
	MSG91WebhookSecret   string
	Enabled              bool
	Mode                 string
	Meta                 MetaCloudConfig
	KYCVerified          bool
	AuthKey, AuthKeyFile string
	IntegratedNumber     string
	Templates            map[string]msg91adapter.WhatsAppTemplate
	parseError           bool
}

func parseWhatsAppConfig() WhatsAppConfig {
	enabled := boolEnv("WECRATFS_WHATSAPP_ENABLED", false)
	mode := strings.ToLower(strings.TrimSpace(env("WECRATFS_WHATSAPP_MODE", "")))

	meta := MetaCloudConfig{
		Enabled:            boolEnv("META_WA_ENABLED", false),
		KYCVerified:        boolEnv("META_WA_KYC_VERIFIED", false) || boolEnv("META_WA_BUSINESS_VERIFIED", false),
		APIVersion:         strings.TrimSpace(env("META_WA_API_VERSION", "v22.0")),
		PhoneNumberID:      strings.TrimSpace(env("META_WA_PHONE_NUMBER_ID", "")),
		WABAID:             strings.TrimSpace(env("META_WA_WABA_ID", "")),
		AccessToken:        strings.TrimSpace(env("META_WA_ACCESS_TOKEN", "")),
		AccessTokenFile:    strings.TrimSpace(env("META_WA_ACCESS_TOKEN_FILE", "")),
		AppSecret:          strings.TrimSpace(env("META_WA_APP_SECRET", "")),
		AppSecretFile:      strings.TrimSpace(env("META_WA_APP_SECRET_FILE", "")),
		WebhookVerifyToken: strings.TrimSpace(env("META_WA_WEBHOOK_VERIFY_TOKEN", "")),
	}
	if meta.APIVersion == "" {
		meta.APIVersion = "v22.0"
	}
	meta.parseError = json.Unmarshal([]byte(env("META_WA_TEMPLATES", "{}")), &meta.Templates) != nil

	c := WhatsAppConfig{
		MSG91WebhookSecret: env("MSG91_WHATSAPP_WEBHOOK_SECRET", ""),
		Enabled:            enabled,
		Mode:               mode,
		Meta:               meta,
		KYCVerified:        boolEnv("MSG91_WHATSAPP_KYC_VERIFIED", false),
		AuthKey:            env("MSG91_AUTHKEY", ""),
		AuthKeyFile:        env("MSG91_AUTHKEY_FILE", ""),
		IntegratedNumber:   env("MSG91_WHATSAPP_NUMBER", ""),
	}
	c.parseError = json.Unmarshal([]byte(env("MSG91_WHATSAPP_TEMPLATES", "{}")), &c.Templates) != nil

	// Local QA can exercise Utility routing without changing live mappings.
	if boolEnv("MSG91_WHATSAPP_ORDER_V2", false) && c.Templates != nil {
		for _, key := range []string{"customer_order", "seller_order"} {
			c.Templates[key+"_v2"] = msg91adapter.WhatsAppTemplate{Name: "weevcrafts_" + key + "_v2", Namespace: c.Templates[key].Namespace, Language: "en", BodyParams: 3, IncludeURLButton: true, URLButtonMode: "slug"}
		}
	}
	if c.Mode == "" {
		if !c.Enabled {
			c.Mode = "disabled"
		} else if c.Meta.Enabled || c.Meta.PhoneNumberID != "" || c.Meta.AccessToken != "" || c.Meta.AccessTokenFile != "" {
			c.Mode = "metacloud"
		} else if strings.TrimSpace(c.IntegratedNumber) != "" || c.AuthKey != "" || c.AuthKeyFile != "" {
			c.Mode = "msg91"
		} else {
			c.Mode = "metacloud"
		}
	}
	if c.Enabled && c.Mode == "metacloud" {
		c.Meta.Enabled = true
	}
	return c
}

func (c WhatsAppConfig) EffectiveMode() string {
	if !c.Enabled {
		return "disabled"
	}
	switch strings.ToLower(strings.TrimSpace(c.Mode)) {
	case "metacloud", "msg91":
		return strings.ToLower(strings.TrimSpace(c.Mode))
	case "":
		if strings.TrimSpace(c.IntegratedNumber) != "" && c.Meta.PhoneNumberID == "" {
			return "msg91"
		}
		return "metacloud"
	default:
		return strings.ToLower(strings.TrimSpace(c.Mode))
	}
}

func (c WhatsAppConfig) Validate(environment string, staging bool) error {
	if !c.Enabled {
		return nil
	}
	if !strings.EqualFold(environment, "production") || staging {
		return errors.New("live transactional WhatsApp requires production; isolated environments must not contact real recipients")
	}
	switch c.EffectiveMode() {
	case "metacloud":
		return c.Meta.Validate(environment, staging)
	case "msg91":
		if !c.KYCVerified || c.parseError || strings.TrimSpace(c.IntegratedNumber) == "" {
			return errors.New("MSG91 live WhatsApp configuration is incomplete")
		}
		if c.AuthKey == "" && c.AuthKeyFile == "" {
			return errors.New("MSG91 authentication key is required for WhatsApp")
		}
		for _, key := range requiredWhatsAppTemplateKeys {
			spec, ok := c.Templates[key]
			if !ok {
				return errors.New("MSG91 WhatsApp requires all four base templates (customer_order, seller_order, customer_support, seller_support)")
			}
			if err := validateMSG91TemplateSpec(spec); err != nil {
				return err
			}
		}
		for _, spec := range c.Templates {
			if err := validateMSG91TemplateSpec(spec); err != nil {
				return err
			}
		}
		return nil
	default:
		return errors.New("unsupported WhatsApp provider mode")
	}
}

func (m MetaCloudConfig) Validate(environment string, staging bool) error {
	if !m.Enabled {
		return nil
	}
	if !strings.EqualFold(environment, "production") || staging {
		return errors.New("live Meta Cloud API WhatsApp requires production")
	}
	if !m.KYCVerified {
		return errors.New("Meta Cloud API live WhatsApp requires verified business KYC confirmation")
	}
	if !metaAPIVersionPattern.MatchString(strings.TrimSpace(m.APIVersion)) {
		return errors.New("Meta Cloud API version is invalid")
	}
	if !metaNumericIDPattern.MatchString(strings.TrimSpace(m.PhoneNumberID)) {
		return errors.New("Meta Cloud API phone number ID is invalid")
	}
	if m.WABAID != "" && !metaNumericIDPattern.MatchString(strings.TrimSpace(m.WABAID)) {
		return errors.New("Meta Cloud API WABA ID is invalid")
	}
	if strings.TrimSpace(m.AccessToken) == "" && strings.TrimSpace(m.AccessTokenFile) == "" {
		return errors.New("Meta Cloud API access token is required")
	}
	if strings.TrimSpace(m.AccessToken) != "" && strings.ContainsAny(strings.TrimSpace(m.AccessToken), "\r\n\x00\t ") {
		return errors.New("Meta Cloud API access token contains invalid whitespace")
	}
	if len(strings.TrimSpace(m.WebhookVerifyToken)) < 16 || strings.ContainsAny(m.WebhookVerifyToken, "\r\n\x00\t ") {
		return errors.New("Meta Cloud API webhook verify token must contain at least 16 non-whitespace characters")
	}
	if strings.TrimSpace(m.AppSecret) == "" && strings.TrimSpace(m.AppSecretFile) == "" {
		return errors.New("Meta Cloud API app secret is required for signed delivery webhooks")
	}
	if m.parseError {
		return errors.New("Meta Cloud API template JSON is invalid")
	}
	for _, key := range requiredWhatsAppTemplateKeys {
		spec, ok := m.Templates[key]
		if !ok {
			return errors.New("Meta Cloud API requires all four base templates (customer_order, seller_order, customer_support, seller_support)")
		}
		if err := validateMetaTemplateSpec(spec); err != nil {
			return err
		}
	}
	for _, spec := range m.Templates {
		if err := validateMetaTemplateSpec(spec); err != nil {
			return err
		}
	}
	return nil
}

func validateMSG91TemplateSpec(spec msg91adapter.WhatsAppTemplate) error {
	return validateMetaTemplateSpec(ports.MetaWhatsAppTemplate{
		Name:             spec.Name,
		Language:         spec.Language,
		IncludeURLButton: spec.IncludeURLButton,
		URLButtonMode:    spec.URLButtonMode,
		BodyParams:       spec.BodyParams,
	})
}

func validateMetaTemplateSpec(spec ports.MetaWhatsAppTemplate) error {
	name := strings.TrimSpace(spec.Name)
	if !metaTemplateNamePattern.MatchString(name) {
		return errors.New("Meta WhatsApp template name must be lowercase alphanumeric/underscore")
	}
	lang := strings.TrimSpace(spec.Language)
	if lang != "" && !metaTemplateLangPattern.MatchString(lang) {
		return errors.New("Meta WhatsApp template language code is invalid")
	}
	switch strings.ToLower(strings.TrimSpace(spec.URLButtonMode)) {
	case "", "slug", "reference", "none":
	default:
		return errors.New("Meta WhatsApp template url_button_mode must be slug, reference, or none")
	}
	if spec.BodyParams != 0 && spec.BodyParams != 2 && spec.BodyParams != 3 {
		return errors.New("Meta WhatsApp template body_params must be 2 or 3")
	}
	return nil
}

func (c WhatsAppConfig) ReadAuthKey() (string, error) {
	return readSecretValue(c.AuthKey, c.AuthKeyFile, 16, 256, "MSG91 private credential file unavailable", "MSG91 authentication key invalid")
}

func (m MetaCloudConfig) ReadAccessToken() (string, error) {
	return readSecretValue(m.AccessToken, m.AccessTokenFile, 32, 2048, "Meta Cloud API access token file unavailable", "Meta Cloud API access token invalid")
}

func (m MetaCloudConfig) ReadAppSecret() (string, error) {
	return readSecretValue(m.AppSecret, m.AppSecretFile, 16, 256, "Meta Cloud API app secret file unavailable", "Meta Cloud API app secret invalid")
}

func readSecretValue(direct, file string, minLen, maxLen int, fileErrMsg, invalidErrMsg string) (string, error) {
	val := strings.TrimSpace(direct)
	if strings.TrimSpace(file) != "" {
		data, err := os.ReadFile(strings.TrimSpace(file))
		if err != nil {
			return "", errors.New(fileErrMsg)
		}
		val = strings.TrimSpace(string(data))
	}
	if len(val) < minLen || len(val) > maxLen || strings.ContainsAny(val, "\r\n\x00\t ") {
		return "", errors.New(invalidErrMsg)
	}
	return val, nil
}
