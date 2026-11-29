package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/domain/communication"
	"github.com/wecratfs/commerce/internal/ports"
)

type OTPSendResult struct {
	NormalizedPhone string `json:"phone"`
	ExpiresIn       int    `json:"expires_in_seconds"`
	ResendIn        int    `json:"resend_in_seconds"`
	RetryAfter      int    `json:"retry_after_seconds,omitempty"`
	DevPreviewCode  string `json:"dev_preview_code,omitempty"`
}

type OTPVerifyResult struct {
	NormalizedPhone   string `json:"phone"`
	VerificationToken string `json:"verification_token"`
}

type PhoneOTPService struct {
	repo      ports.OTPRepository
	localDev  bool
	isProd    bool
	now       func() time.Time
	smsSender func(ctx context.Context, phone, code string) error
}

func NewPhoneOTPService(repo ports.OTPRepository, localMode bool, env string) *PhoneOTPService {
	isProd := strings.EqualFold(strings.TrimSpace(env), "production")
	return &PhoneOTPService{
		repo:     repo,
		localDev: localMode && !isProd,
		isProd:   isProd,
		now:      time.Now,
	}
}

func (s *PhoneOTPService) WithSMSSender(sender func(ctx context.Context, phone, code string) error) *PhoneOTPService {
	s.smsSender = sender
	return s
}

func normalizeOTPPhone(raw string) (string, error) {
	if normalized, ok := communication.IndianMobile(raw); ok {
		return normalized, nil
	}
	trimmed := strings.TrimSpace(raw)
	if !validPhone(trimmed) {
		return "", ErrInvalidRegistration
	}
	var b strings.Builder
	for _, r := range trimmed {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	digits := b.String()
	if len(digits) < 7 || len(digits) > 15 {
		return "", ErrInvalidRegistration
	}
	return digits, nil
}

func hashOTPValue(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func randomSixDigitCode() (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	n := binary.BigEndian.Uint64(raw[:]) % 1000000
	return fmt.Sprintf("%06d", n), nil
}

func (s *PhoneOTPService) SendOTP(ctx context.Context, phoneRaw, purpose string) (OTPSendResult, error) {
	if s == nil || s.repo == nil || (!s.localDev && s.smsSender == nil) {
		return OTPSendResult{}, ports.ErrEmailUnavailable
	}
	switch purpose {
	case "", "register":
		purpose = "register"
	case "phone_change", "password_reset":
	default:
		return OTPSendResult{}, ErrInvalidRegistration
	}

	phone, err := normalizeOTPPhone(phoneRaw)
	if err != nil {
		return OTPSendResult{}, err
	}

	code, err := randomSixDigitCode()
	if err != nil {
		return OTPSendResult{}, err
	}

	now := s.now()
	resendAfter := now.Add(60 * time.Second)
	expiresAt := now.Add(10 * time.Minute)
	codeHash := hashOTPValue(purpose + ":" + phone + ":" + code)

	retryAfter, err := s.repo.IssuePhoneOTP(ctx, phone, purpose, codeHash, resendAfter, expiresAt)
	if err != nil {
		return OTPSendResult{NormalizedPhone: phone, RetryAfter: retryAfter}, err
	}

	if s.smsSender != nil && !s.localDev {
		if sendErr := s.smsSender(ctx, phone, code); sendErr != nil {
			slog.WarnContext(ctx, "OTP delivery failed", "purpose", purpose)
			return OTPSendResult{NormalizedPhone: phone}, sendErr
		}
	}

	res := OTPSendResult{
		NormalizedPhone: phone,
		ExpiresIn:       600,
		ResendIn:        60,
	}
	if s.localDev {
		slog.InfoContext(ctx, "Local dev phone OTP issued", "phone_suffix", phone[max(0, len(phone)-4):], "purpose", purpose, "otp", code)
		res.DevPreviewCode = code
	}
	return res, nil
}

func (s *PhoneOTPService) VerifyOTP(ctx context.Context, phoneRaw, purpose, codeRaw string) (OTPVerifyResult, error) {
	if s == nil || s.repo == nil {
		return OTPVerifyResult{}, ports.ErrEmailUnavailable
	}
	if purpose == "" {
		purpose = "register"
	}
	phone, err := normalizeOTPPhone(phoneRaw)
	if err != nil {
		return OTPVerifyResult{}, err
	}
	code := strings.TrimSpace(codeRaw)
	if len(code) != 6 {
		return OTPVerifyResult{}, ports.ErrOTPInvalid
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return OTPVerifyResult{}, ports.ErrOTPInvalid
		}
	}

	token, err := randomToken()
	if err != nil {
		return OTPVerifyResult{}, err
	}
	codeHash := hashOTPValue(purpose + ":" + phone + ":" + code)
	tokenHash := hashOTPValue("verified:" + token)

	if err := s.repo.VerifyPhoneOTP(ctx, phone, purpose, codeHash, tokenHash); err != nil {
		return OTPVerifyResult{}, err
	}
	return OTPVerifyResult{
		NormalizedPhone:   phone,
		VerificationToken: token,
	}, nil
}
