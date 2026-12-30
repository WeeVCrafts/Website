package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	CheckoutRecoveryEmails      bool
	CheckoutEnabled             bool
	PublicContentApproved       bool
	OperationalMetricsToken     string
	Staging                     bool
	StagingUsername             string
	StagingPassword             string
	Address                     string
	HTTPConcurrency             int
	LogFormat                   string
	DatabaseMaxConns            int
	DatabaseMinConns            int
	Environment                 string
	PublicURL                   string
	DatabaseURL                 string
	DatabaseCACert              string
	RedisAddress                string
	RedisURL                    string
	MeiliAddress                string
	MeiliAPIKey                 string
	S3Address                   string
	S3CACert                    string
	S3Region                    string
	SecureCookies               bool
	RazorpayKeyID               string
	RazorpayKeySecret           string
	RazorpayWebhookSecret       string
	RazorpayBaseURL             string
	PayPalClientID              string
	PayPalClientSecret          string
	PayPalBaseURL               string
	PayPalWebhookSecret         string
	USPaymentProvider           string
	RazorpayPayoutKeyID         string
	RazorpayPayoutKeySecret     string
	RazorpayPayoutAccount       string
	RazorpayPayoutBankMode      string
	RazorpayPayoutWebhookSecret string
	PaymentMode                 string
	PayoutMode                  string
	PayoutProvider              string
	NoPaymentDemo               bool
	LocalPaymentSecret          string
	LocalMode                   bool
	SMTPAddress                 string
	SMTPUsername                string
	SMTPPassword                string
	SMTPFrom                    string
	ResendAPIKey                string
	ResendAPIKeyFile            string
	ResendWebhookSecret         string
	ResendFrom                  string
	ResendReplyTo               string
	S3AccessKey                 string
	S3SecretKey                 string
	S3Bucket                    string
	S3Secure                    bool
	OpsAlertWebhookURL          string
	CloudflareAnalyticsToken    string
	CloudflareZoneID            string
	CloudflareAPIToken          string
	Shipping                    ShippingConfig
	SMS                         SMSConfig
	WhatsApp                    WhatsAppConfig
}

func FromEnv() Config {
	environment := strings.ToLower(strings.TrimSpace(env("WECRATFS_ENV", "development")))
	cfAnalyticsToken := strings.TrimSpace(env("WECRATFS_CF_ANALYTICS_TOKEN", ""))
	if cfAnalyticsToken == "" && strings.EqualFold(environment, "production") {
		cfAnalyticsToken = "7e7ed33ecc854e72bab9730137cbcd1d"
	}
	if strings.EqualFold(cfAnalyticsToken, "none") || strings.EqualFold(cfAnalyticsToken, "off") || strings.EqualFold(cfAnalyticsToken, "disabled") {
		cfAnalyticsToken = ""
	}
	port := env("PORT", "8080")
	publicURL := env("WECRATFS_PUBLIC_URL", "")
	if publicURL == "" && !strings.EqualFold(environment, "production") {
		publicURL = "http://localhost:8080"
	}
	return Config{
		CheckoutRecoveryEmails:      boolEnv("WECRATFS_CHECKOUT_RECOVERY_EMAILS", false),
		OpsAlertWebhookURL:          strings.TrimSpace(env("WECRATFS_OPS_ALERT_WEBHOOK_URL", "")),
		CloudflareAnalyticsToken:    cfAnalyticsToken,
		CloudflareZoneID:            strings.TrimSpace(env("CLOUDFLARE_ZONE_ID", "")),
		CloudflareAPIToken:          strings.TrimSpace(env("CLOUDFLARE_API_TOKEN", "")),
		Shipping:                    parseShippingConfig(),
		SMS:                         parseSMSConfig(),
		WhatsApp:                    parseWhatsAppConfig(),
		CheckoutEnabled:             boolEnv("WECRATFS_CHECKOUT_ENABLED", false),
		PublicContentApproved:       boolEnv("WECRATFS_PUBLIC_CONTENT_APPROVED", false),
		OperationalMetricsToken:     env("WECRATFS_METRICS_TOKEN", ""),
		Staging:                     boolEnv("WECRATFS_STAGING", false),
		StagingUsername:             env("WECRATFS_STAGING_USERNAME", ""),
		StagingPassword:             env("WECRATFS_STAGING_PASSWORD", ""),
		Address:                     env("WECRATFS_ADDR", ":"+port),
		HTTPConcurrency:             intEnv("WECRATFS_HTTP_CONCURRENCY", 128),
		LogFormat:                   env("LOG_FORMAT", ""),
		DatabaseMaxConns:            intEnv("DATABASE_MAX_CONNS", 25),
		DatabaseMinConns:            intEnv("DATABASE_MIN_CONNS", 5),
		Environment:                 environment,
		PublicURL:                   publicURL,
		DatabaseURL:                 env("DATABASE_URL", "postgres://wecratfs:wecratfs@localhost:5432/wecratfs?sslmode=disable"),
		DatabaseCACert:              env("DATABASE_CA_CERT", ""),
		RedisAddress:                env("REDIS_ADDR", "localhost:6379"),
		RedisURL:                    env("REDIS_URL", ""),
		MeiliAddress:                env("MEILI_ADDR", "localhost:7700"),
		MeiliAPIKey:                 env("MEILI_API_KEY", ""),
		S3Address:                   env("S3_ADDR", "localhost:3900"),
		S3CACert:                    env("S3_CA_CERT", ""),
		S3Region:                    env("S3_REGION", ""),
		SecureCookies:               boolEnv("WECRATFS_SECURE_COOKIES", environment == "production"),
		RazorpayKeyID:               env("RAZORPAY_KEY_ID", ""),
		RazorpayKeySecret:           env("RAZORPAY_KEY_SECRET", ""),
		RazorpayWebhookSecret:       env("RAZORPAY_WEBHOOK_SECRET", ""),
		RazorpayBaseURL:             env("RAZORPAY_BASE_URL", "https://api.razorpay.com"),
		PayPalClientID:              env("PAYPAL_CLIENT_ID", ""),
		PayPalClientSecret:          env("PAYPAL_CLIENT_SECRET", ""),
		PayPalBaseURL:               env("PAYPAL_BASE_URL", "https://api-m.sandbox.paypal.com"),
		PayPalWebhookSecret:         env("PAYPAL_WEBHOOK_SECRET", ""),
		USPaymentProvider:           strings.ToLower(strings.TrimSpace(env("WECRATFS_US_PAYMENT_PROVIDER", "paypal"))),
		RazorpayPayoutKeyID:         env("RAZORPAYX_KEY_ID", ""),
		RazorpayPayoutKeySecret:     env("RAZORPAYX_KEY_SECRET", ""),
		RazorpayPayoutAccount:       env("RAZORPAYX_ACCOUNT_NUMBER", ""),
		RazorpayPayoutBankMode:      strings.ToUpper(strings.TrimSpace(env("WECRATFS_PAYOUT_BANK_MODE", "NEFT"))),
		RazorpayPayoutWebhookSecret: env("RAZORPAYX_PAYOUT_WEBHOOK_SECRET", ""),
		PaymentMode:                 env("WECRATFS_PAYMENT_MODE", "razorpay"),
		PayoutMode:                  strings.ToLower(strings.TrimSpace(env("WECRATFS_PAYOUT_MODE", "disabled"))),
		PayoutProvider:              strings.ToLower(strings.TrimSpace(env("WECRATFS_PAYOUT_PROVIDER", ""))),
		NoPaymentDemo:               boolEnv("WECRATFS_NO_PAYMENT_DEMO", false) && !strings.EqualFold(environment, "production"),
		LocalPaymentSecret:          env("WECRATFS_LOCAL_PAYMENT_SECRET", "wecratfs-local-payment"),
		LocalMode:                   boolEnv("WECRATFS_LOCAL_MODE", false) && !strings.EqualFold(environment, "production"),
		SMTPAddress:                 env("WECRATFS_SMTP_ADDR", ""),
		SMTPUsername:                env("WECRATFS_SMTP_USERNAME", ""),
		SMTPPassword:                env("WECRATFS_SMTP_PASSWORD", ""),
		SMTPFrom:                    env("WECRATFS_SMTP_FROM", ""),
		ResendAPIKey:                env("WECRATFS_RESEND_API_KEY", ""),
		ResendAPIKeyFile:            env("WECRATFS_RESEND_API_KEY_FILE", ""),
		ResendWebhookSecret:         env("WECRATFS_RESEND_WEBHOOK_SECRET", ""),
		ResendFrom:                  env("WECRATFS_RESEND_FROM", ""),
		ResendReplyTo:               env("WECRATFS_RESEND_REPLY_TO", ""),
		S3AccessKey:                 env("S3_ACCESS_KEY", "GK0123456789abcdef01234567"),
		S3SecretKey:                 env("S3_SECRET_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
		S3Bucket:                    env("S3_BUCKET", "wecratfs-media"),
		S3Secure:                    boolEnv("S3_SECURE", false),
	}
}

func boolEnv(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func env(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func intEnv(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 || parsed > 10000 {
		return fallback
	}
	return parsed
}
