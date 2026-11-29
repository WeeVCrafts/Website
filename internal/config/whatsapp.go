package config

import (
	"encoding/json"
	"errors"
	"os"
	"strings"

	msg91adapter "github.com/wecratfs/commerce/internal/adapters/msg91"
)

type WhatsAppConfig struct {
	Enabled, KYCVerified bool
	AuthKey, AuthKeyFile  string
	IntegratedNumber      string
	Templates             map[string]msg91adapter.WhatsAppTemplate
	parseError            bool
}

func parseWhatsAppConfig() WhatsAppConfig {
	c := WhatsAppConfig{
		Enabled:          boolEnv("WECRATFS_WHATSAPP_ENABLED", false),
		KYCVerified:      boolEnv("MSG91_WHATSAPP_KYC_VERIFIED", false),
		AuthKey:          env("MSG91_AUTHKEY", ""),
		AuthKeyFile:      env("MSG91_AUTHKEY_FILE", ""),
		IntegratedNumber: env("MSG91_WHATSAPP_NUMBER", ""),
	}
	c.parseError = json.Unmarshal([]byte(env("MSG91_WHATSAPP_TEMPLATES", "{}")), &c.Templates) != nil
	return c
}

func (c WhatsAppConfig) Validate(environment string, staging bool) error {
	if !c.Enabled {
		return nil
	}
	if environment != "production" || staging {
		return errors.New("live transactional WhatsApp requires production")
	}
	if !c.KYCVerified || c.parseError || strings.TrimSpace(c.IntegratedNumber) == "" {
		return errors.New("MSG91 live WhatsApp configuration is incomplete")
	}
	if c.AuthKey == "" && c.AuthKeyFile == "" {
		return errors.New("MSG91 authentication key is required for WhatsApp")
	}
	return nil
}

func (c WhatsAppConfig) ReadAuthKey() (string, error) {
	key := strings.TrimSpace(c.AuthKey)
	if c.AuthKeyFile != "" {
		data, err := os.ReadFile(c.AuthKeyFile)
		if err != nil {
			return "", errors.New("MSG91 private credential file unavailable")
		}
		key = strings.TrimSpace(string(data))
	}
	if len(key) < 16 || len(key) > 256 || strings.ContainsAny(key, "\r\n\x00\t ") {
		return "", errors.New("MSG91 authentication key invalid")
	}
	return key, nil
}
