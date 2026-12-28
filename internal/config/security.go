package config

import (
	"errors"
	"net/url"
	"strings"
)

// ValidateSecurity rejects development defaults before connecting or serving.
func (c Config) ValidateSecurity() error {
	return c.validateSecurity(false)
}

// ValidateRuntimeSecurity lets the operator portal report incomplete commerce
// configuration. The checkout worker and adapter initialization fail closed.
func (c Config) ValidateRuntimeSecurity() error {
	return c.validateSecurity(strings.EqualFold(c.Environment, "production") && !c.Staging)
}

func (c Config) validateSecurity(reportCommerceSetup bool) error {
	if c.PayoutMode != "" && c.PayoutMode != "disabled" && c.PayoutMode != "local" && c.PayoutMode != "provider" {
		return errors.New("payout mode must be disabled, local or provider")
	}
	if c.PayoutMode == "provider" && strings.TrimSpace(c.PayoutProvider) == "" {
		return errors.New("provider payout mode requires a provider name")
	}
	if c.PayoutMode == "provider" && strings.EqualFold(c.PayoutProvider, "razorpayx") {
		bankMode := strings.ToUpper(strings.TrimSpace(c.RazorpayPayoutBankMode))
		if bankMode == "" {
			bankMode = "NEFT"
		}
		if bankMode != "NEFT" && bankMode != "IMPS" && bankMode != "RTGS" {
			return errors.New("RazorpayX payout bank mode must be NEFT, IMPS or RTGS")
		}
		if strings.TrimSpace(c.RazorpayPayoutKeyID) == "" || strings.TrimSpace(c.RazorpayPayoutKeySecret) == "" || strings.TrimSpace(c.RazorpayPayoutAccount) == "" || strings.TrimSpace(c.RazorpayPayoutWebhookSecret) == "" {
			return errors.New("RazorpayX payout mode requires API credentials, a debit account and a webhook secret")
		}
	}
	if err := c.SMS.Validate(c.Environment, c.Staging); err != nil {
		return err
	}
	if err := c.WhatsApp.Validate(c.Environment, c.Staging); err != nil {
		return err
	}
	if err := c.ValidateShipping(); err != nil && !reportCommerceSetup {
		return err
	}
	if c.OperationalMetricsToken != "" && len(c.OperationalMetricsToken) < 32 {
		return errors.New("operational metrics token must contain at least 32 characters")
	}
	if c.Staging {
		if c.Environment != "production" || c.StagingUsername == "" || len(c.StagingPassword) < 24 {
			return errors.New("staging requires production safeguards and dedicated access credentials of at least 24 characters")
		}
		if c.PaymentMode != "razorpay" || !strings.HasPrefix(c.RazorpayKeyID, "rzp_test_") {
			return errors.New("staging requires Razorpay test credentials")
		}
		if c.ResendAPIKey != "" || c.ResendAPIKeyFile != "" || c.SMTPAddress != "" {
			return errors.New("staging email delivery must remain disabled until recipient isolation is configured")
		}
	}
	if !strings.EqualFold(c.Environment, "production") {
		return nil
	}
	if c.CheckoutEnabled && !reportCommerceSetup {
		if !c.PublicContentApproved {
			return errors.New("checkout requires approved public content")
		}
		if strings.TrimSpace(c.RazorpayKeyID) == "" || strings.TrimSpace(c.RazorpayKeySecret) == "" || strings.TrimSpace(c.RazorpayWebhookSecret) == "" {
			return errors.New("checkout requires complete Razorpay order and webhook credentials")
		}
	}
	public, err := url.Parse(c.PublicURL)
	if err != nil || public.Scheme != "https" || public.Host == "" || public.User != nil {
		return errors.New("production requires an HTTPS public URL")
	}
	if !c.SecureCookies {
		return errors.New("production requires secure session cookies")
	}
	if c.LocalMode || c.NoPaymentDemo {
		return errors.New("development features are unavailable in production")
	}
	if c.PayoutMode == "local" {
		return errors.New("local payout mode is unavailable in production")
	}
	if c.PaymentMode != "razorpay" {
		return errors.New("production requires the Razorpay payment provider")
	}
	if !c.Staging && c.RazorpayKeyID != "" && !strings.HasPrefix(c.RazorpayKeyID, "rzp_live_") {
		return errors.New("production requires live Razorpay keys; sandbox keys require isolated staging")
	}
	database, err := url.Parse(c.DatabaseURL)
	if err != nil || database.User == nil {
		return errors.New("production requires configured database credentials")
	}
	password, _ := database.User.Password()
	if password == "" || password == "wecratfs" {
		return errors.New("production cannot use development database credentials")
	}
	if database.Query().Get("sslmode") != "verify-full" {
		return errors.New("production database connections require sslmode=verify-full")
	}
	if c.S3AccessKey == "" || c.S3SecretKey == "" || c.S3AccessKey == "wecratfs" || c.S3SecretKey == "wecratfs-local-only" ||
		c.S3AccessKey == "GK0123456789abcdef01234567" || c.S3SecretKey == "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" {
		return errors.New("production requires dedicated object storage credentials")
	}
	if !c.S3Secure {
		return errors.New("production object storage requires TLS")
	}
	return nil
}
