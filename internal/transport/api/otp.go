package api

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strings"

	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	"github.com/wecratfs/commerce/internal/ports"
)

func (h *Handler) WithPhoneOTP(service *applicationauth.PhoneOTPService) *Handler {
	h.phoneOTP = service
	return h
}

func (h *Handler) validPreAuthCSRF(r *http.Request) bool {
	if session, ok := h.session(r); ok {
		return h.validCSRF(r, session)
	}
	cookie, cookieErr := r.Cookie("wecratfs_csrf")
	csrf := r.Header.Get("X-CSRF-Token")
	if cookieErr != nil || len(csrf) < 16 || len(csrf) > 128 || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(csrf)) != 1 {
		return false
	}
	if rawOrigin := strings.TrimSpace(r.Header.Get("Origin")); rawOrigin != "" {
		origin, err := url.Parse(rawOrigin)
		if err != nil || origin.Host != r.Host || (origin.Scheme != "https" && (h.secureCookies || origin.Scheme != "http")) {
			return false
		}
	}
	return true
}

func (h *Handler) PhoneOTPSend(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only POST is supported.")
		return
	}
	if h.phoneOTP == nil {
		writeError(w, http.StatusServiceUnavailable, "OTP_UNAVAILABLE", "Phone verification is temporarily unavailable.")
		return
	}
	if !h.validPreAuthCSRF(r) {
		writeError(w, http.StatusForbidden, "CSRF_INVALID", "Reload the page and try again.")
		return
	}
	var input struct {
		Phone   string `json:"phone"`
		Purpose string `json:"purpose"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	result, err := h.phoneOTP.SendOTP(r.Context(), input.Phone, input.Purpose)
	if err != nil {
		switch {
		case errors.Is(err, ports.ErrOTPRateLimited):
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"error": map[string]any{
					"code":                "OTP_RATE_LIMITED",
					"message":             "Please wait before requesting another OTP.",
					"retry_after_seconds": result.RetryAfter,
				},
			})
		case errors.Is(err, applicationauth.ErrInvalidRegistration):
			writeError(w, http.StatusUnprocessableEntity, "PHONE_INVALID", "Enter a valid mobile phone number.")
		default:
			writeError(w, http.StatusServiceUnavailable, "OTP_DELIVERY_UNAVAILABLE", "We could not deliver the verification code. Please try again.")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": result})
}

func (h *Handler) PhoneOTPVerify(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only POST is supported.")
		return
	}
	if h.phoneOTP == nil {
		writeError(w, http.StatusServiceUnavailable, "OTP_UNAVAILABLE", "Phone verification is temporarily unavailable.")
		return
	}
	if !h.validPreAuthCSRF(r) {
		writeError(w, http.StatusForbidden, "CSRF_INVALID", "Reload the page and try again.")
		return
	}
	var input struct {
		Phone   string `json:"phone"`
		Purpose string `json:"purpose"`
		Code    string `json:"code"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	result, err := h.phoneOTP.VerifyOTP(r.Context(), input.Phone, input.Purpose, input.Code)
	if err != nil {
		switch {
		case errors.Is(err, ports.ErrOTPTooManyAttempts):
			writeError(w, http.StatusTooManyRequests, "OTP_TOO_MANY_ATTEMPTS", "Too many incorrect OTP attempts. Request a new code.")
		case errors.Is(err, ports.ErrOTPExpired):
			writeError(w, http.StatusUnprocessableEntity, "OTP_EXPIRED", "Verification code expired or not found. Request a new code.")
		case errors.Is(err, ports.ErrOTPInvalid):
			writeError(w, http.StatusUnprocessableEntity, "OTP_INVALID", "That verification code is incorrect. Check the 6-digit code and try again.")
		case errors.Is(err, applicationauth.ErrInvalidRegistration):
			writeError(w, http.StatusUnprocessableEntity, "PHONE_INVALID", "Enter the mobile number used for verification.")
		default:
			writeError(w, http.StatusServiceUnavailable, "OTP_UNAVAILABLE", "Phone verification failed. Try again.")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": result})
}
