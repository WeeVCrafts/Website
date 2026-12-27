package mobileapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
)

func (h *Handler) serveAuth(w http.ResponseWriter, r *http.Request, path string) {
	switch {
	case path == "/auth/login":
		h.authLogin(w, r)
	case path == "/auth/register":
		h.authRegister(w, r)
	case path == "/auth/otp/send":
		h.authOTPSend(w, r)
	case path == "/auth/otp/verify":
		h.authOTPVerify(w, r)
	case path == "/auth/firebase/session":
		h.authFirebaseSession(w, r)
	case path == "/auth/firebase/verification":
		h.authFirebaseVerification(w, r)
	case path == "/auth/password-reset/request":
		h.authPasswordResetRequest(w, r)
	case path == "/auth/password-reset/confirm":
		h.authPasswordResetConfirm(w, r)
	case path == "/auth/email-verification/request":
		h.authEmailVerificationRequest(w, r)
	case path == "/auth/email-verification/confirm":
		h.authEmailVerificationConfirm(w, r)
	case path == "/auth/session":
		h.authCurrentSession(w, r)
	case path == "/auth/logout":
		h.authLogout(w, r)
	case path == "/auth/password":
		h.authChangePassword(w, r)
	case path == "/auth/sessions":
		h.authSessionsList(w, r)
	case path == "/auth/sessions/revoke-all":
		h.authSessionsRevokeAll(w, r)
	case strings.HasPrefix(path, "/auth/sessions/"):
		h.authSessionRevoke(w, r, strings.TrimPrefix(path, "/auth/sessions/"))
	case path == "/notifications":
		h.listNotifications(w, r)
	case path == "/notifications/read":
		h.markNotificationsRead(w, r)
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Auth endpoint not found.")
	}
}

func (h *Handler) sessionPayload(r *http.Request, user domainidentity.User, session ports.SessionRecord) map[string]any {
	role := ""
	if len(user.Roles) == 1 {
		role = string(user.Roles[0])
	} else if len(session.RoleSlugs) == 1 {
		role = session.RoleSlugs[0]
	}
	hasAvatar := false
	hasPassword := false
	unreadCount := int64(0)
	var phone string
	var phoneVerified bool
	if h.deps.Pool != nil {
		_ = h.deps.Pool.QueryRow(r.Context(), `SELECT COALESCE(phone,''), phone_verified_at IS NOT NULL,
      EXISTS(SELECT 1 FROM user_avatars WHERE user_id=$1),
      EXISTS(SELECT 1 FROM credentials WHERE user_id=$1),
      (SELECT COUNT(*) FROM notifications WHERE user_id=$1 AND read_at IS NULL)
      FROM users WHERE id=$1`, user.ID).Scan(&phone, &phoneVerified, &hasAvatar, &hasPassword, &unreadCount)
	}
	return map[string]any{
		"token":          session.ID,
		"expires_at":     session.ExpiresAt.UTC().Format(time.RFC3339),
		"csrf_token":     session.CSRFToken,
		"user":           user,
		"phone":          phone,
		"phone_verified": phoneVerified,
		"has_avatar":     hasAvatar,
		"has_password":   hasPassword,
		"unread_count":   unreadCount,
		"capabilities":   capabilitiesForRole(role),
		"authenticated":  true,
	}
}

func (h *Handler) authLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.deps.Auth == nil || h.deps.Sessions == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	var in struct {
		Identifier string `json:"identifier"`
		Email      string `json:"email"`
		Password   string `json:"password"`
		Remember   bool   `json:"remember"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	login := strings.TrimSpace(in.Identifier)
	if login == "" {
		login = strings.TrimSpace(in.Email)
	}
	user, err := h.deps.Auth.LoginWithUsername(r.Context(), login, in.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email/username or password is incorrect.")
		return
	}
	if len(user.Roles) != 1 || capabilitiesForRole(string(user.Roles[0])).Role == "guest" {
		writeError(w, http.StatusForbidden, "ROLE_ASSIGNMENT_REQUIRED", "Ask Super Admin to assign an active role to this account.")
		return
	}
	ttl := applicationauth.DefaultSessionTTL
	if in.Remember {
		ttl = applicationauth.RememberSessionTTL
	}
	sess, err := h.deps.Sessions.Start(r.Context(), user, r.UserAgent(), "", ttl)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SESSION_UNAVAILABLE", "A session could not be started.")
		return
	}
	if len(user.Roles) == 1 && user.Roles[0] == domainidentity.RoleCustomer {
		h.mergeGuestCart(r.Context(), w, r, user.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.sessionPayload(r, user, sess)})
}

func (h *Handler) authRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.deps.Auth == nil || h.deps.Sessions == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	var in struct {
		AccountRole           string `json:"account_role"`
		Username              string `json:"username"`
		Email                 string `json:"email"`
		DisplayName           string `json:"display_name"`
		Phone                 string `json:"phone"`
		WhatsAppSameAsPhone   bool   `json:"whatsapp_same_as_phone"`
		WhatsAppPhone         string `json:"whatsapp_phone"`
		Password              string `json:"password"`
		ConfirmPassword       string `json:"confirm_password"`
		AcceptedTerms         bool   `json:"accepted_terms"`
		OTPVerificationToken  string `json:"otp_verification_token"`
		StoreName             string `json:"store_name"`
		SellerType            string `json:"seller_type"`
		BusinessRegistered    bool   `json:"business_registered"`
		GSTRegistered         bool   `json:"gst_registered"`
		LegalName             string `json:"legal_name"`
		GSTIN                 string `json:"gstin"`
		PickupSameAsWarehouse bool   `json:"pickup_same_as_warehouse"`
		WarehouseAddress      struct {
			Label       string `json:"label"`
			ContactName string `json:"contact_name"`
			Phone       string `json:"phone"`
			Line1       string `json:"line1"`
			Line2       string `json:"line2"`
			City        string `json:"city"`
			State       string `json:"state"`
			PostalCode  string `json:"postal_code"`
		} `json:"warehouse_address"`
		PickupAddress struct {
			Label       string `json:"label"`
			ContactName string `json:"contact_name"`
			Phone       string `json:"phone"`
			Line1       string `json:"line1"`
			Line2       string `json:"line2"`
			City        string `json:"city"`
			State       string `json:"state"`
			PostalCode  string `json:"postal_code"`
		} `json:"pickup_address"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	user, err := h.deps.Auth.RegisterAccount(r.Context(), applicationauth.RegisterAccountInput{
		AccountRole:           in.AccountRole,
		Username:              in.Username,
		Email:                 in.Email,
		DisplayName:           in.DisplayName,
		Phone:                 in.Phone,
		WhatsAppSameAsPhone:   in.WhatsAppSameAsPhone,
		WhatsAppPhone:         in.WhatsAppPhone,
		Password:              in.Password,
		ConfirmPassword:       in.ConfirmPassword,
		AcceptedTerms:         in.AcceptedTerms,
		OTPVerificationToken:  in.OTPVerificationToken,
		StoreName:             in.StoreName,
		SellerType:            in.SellerType,
		BusinessRegistered:    in.BusinessRegistered,
		GSTRegistered:         in.GSTRegistered,
		LegalName:             in.LegalName,
		GSTIN:                 in.GSTIN,
		PickupSameAsWarehouse: in.PickupSameAsWarehouse,
		WarehouseAddress: applicationauth.SellerAddressInput{
			Label:       in.WarehouseAddress.Label,
			ContactName: in.WarehouseAddress.ContactName,
			Phone:       in.WarehouseAddress.Phone,
			Line1:       in.WarehouseAddress.Line1,
			Line2:       in.WarehouseAddress.Line2,
			City:        in.WarehouseAddress.City,
			State:       in.WarehouseAddress.State,
			PostalCode:  in.WarehouseAddress.PostalCode,
		},
		PickupAddress: applicationauth.SellerAddressInput{
			Label:       in.PickupAddress.Label,
			ContactName: in.PickupAddress.ContactName,
			Phone:       in.PickupAddress.Phone,
			Line1:       in.PickupAddress.Line1,
			Line2:       in.PickupAddress.Line2,
			City:        in.PickupAddress.City,
			State:       in.PickupAddress.State,
			PostalCode:  in.PickupAddress.PostalCode,
		},
	})
	if err != nil {
		switch {
		case errors.Is(err, ports.ErrUsernameTaken):
			writeError(w, http.StatusConflict, "USERNAME_TAKEN", applicationauth.UsernameTakenMessage)
		case errors.Is(err, ports.ErrUserAlreadyExists):
			writeError(w, http.StatusConflict, "EMAIL_TAKEN", "An account with this email already exists.")
		case errors.Is(err, ports.ErrOTPRequired):
			writeError(w, http.StatusUnprocessableEntity, "OTP_REQUIRED", err.Error())
		case errors.Is(err, applicationauth.ErrPasswordMismatch), errors.Is(err, applicationauth.ErrInvalidSellerData), errors.Is(err, applicationauth.ErrInvalidGSTIN), errors.Is(err, applicationauth.ErrInvalidPostalCode), errors.Is(err, applicationauth.ErrInvalidUsername), errors.Is(err, applicationauth.ErrInvalidRegistration):
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", err.Error())
		default:
			writeError(w, http.StatusUnprocessableEntity, "REGISTRATION_FAILED", err.Error())
		}
		return
	}
	sess, err := h.deps.Sessions.Start(r.Context(), user, r.UserAgent(), "", applicationauth.DefaultSessionTTL)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SESSION_UNAVAILABLE", "Account created but session could not start.")
		return
	}
	if len(user.Roles) == 1 && user.Roles[0] == domainidentity.RoleCustomer {
		h.mergeGuestCart(r.Context(), w, r, user.ID)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": h.sessionPayload(r, user, sess)})
}

func (h *Handler) authOTPSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.deps.PhoneOTP == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	var in struct {
		Phone   string `json:"phone"`
		Purpose string `json:"purpose"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := h.deps.PhoneOTP.SendOTP(r.Context(), in.Phone, in.Purpose)
	if err != nil {
		mapServiceError(w, err, "Verification code could not be sent.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": res})
}

func (h *Handler) authOTPVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.deps.PhoneOTP == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	var in struct {
		Phone   string `json:"phone"`
		Purpose string `json:"purpose"`
		Code    string `json:"code"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := h.deps.PhoneOTP.VerifyOTP(r.Context(), in.Phone, in.Purpose, in.Code)
	if err != nil {
		mapServiceError(w, err, "Verification failed.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": res})
}

func (h *Handler) authFirebaseSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.deps.Firebase == nil || h.deps.Sessions == nil {
		writeError(w, http.StatusServiceUnavailable, "FIREBASE_UNAVAILABLE", "Firebase authentication is unavailable.")
		return
	}
	var in applicationauth.FirebaseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	user, err := h.deps.Firebase.Login(r.Context(), in)
	if err != nil {
		switch {
		case errors.Is(err, ports.ErrUsernameTaken):
			writeError(w, http.StatusConflict, "USERNAME_TAKEN", applicationauth.UsernameTakenMessage)
		case errors.Is(err, ports.ErrUserAlreadyExists):
			writeError(w, http.StatusConflict, "EMAIL_TAKEN", "An account with that email already exists.")
		case errors.Is(err, applicationauth.ErrInvalidUsername):
			writeError(w, http.StatusUnprocessableEntity, "USERNAME_REQUIRED", err.Error())
		case errors.Is(err, applicationauth.ErrFirebaseLinkRequired):
			writeError(w, http.StatusConflict, "LINK_REQUIRED", "Confirm your WeevCrafts password to link Google sign-in.")
		case errors.Is(err, applicationauth.ErrFirebaseTerms):
			writeError(w, http.StatusUnprocessableEntity, "TERMS_REQUIRED", err.Error())
		case errors.Is(err, applicationauth.ErrFirebaseRole):
			writeError(w, http.StatusForbidden, "ROLE_UNAVAILABLE", "Use your assigned credentials for this role.")
		default:
			writeError(w, http.StatusUnauthorized, "FIREBASE_INVALID", "Firebase sign-in could not be verified.")
		}
		return
	}
	sess, err := h.deps.Sessions.Start(r.Context(), user, r.UserAgent(), "", applicationauth.DefaultSessionTTL)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SESSION_UNAVAILABLE", "Session could not be started.")
		return
	}
	if len(user.Roles) == 1 && user.Roles[0] == domainidentity.RoleCustomer {
		h.mergeGuestCart(r.Context(), w, r, user.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.sessionPayload(r, user, sess)})
}

func (h *Handler) authFirebaseVerification(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.deps.Firebase == nil || h.deps.Recovery == nil {
		writeError(w, http.StatusServiceUnavailable, "FIREBASE_UNAVAILABLE", "Firebase email verification is unavailable.")
		return
	}
	var in struct {
		IDToken string `json:"id_token"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	proof, err := h.deps.Firebase.VerifyIdentity(r.Context(), in.IDToken)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "FIREBASE_INVALID", "Firebase token could not be verified.")
		return
	}
	if err := h.deps.Recovery.RequestFirebaseVerification(r.Context(), proof); err != nil {
		writeError(w, http.StatusServiceUnavailable, "VERIFICATION_UNAVAILABLE", "Verification email could not be sent.")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"data": map[string]string{"status": "accepted"}})
}

func (h *Handler) authPasswordResetRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.deps.Recovery == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.deps.Recovery.RequestPasswordReset(r.Context(), in.Email); errors.Is(err, applicationauth.ErrRecoveryInvalidRequest) {
		writeError(w, http.StatusUnprocessableEntity, "RECOVERY_INVALID", "Enter a valid email address.")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"data": map[string]string{"status": "accepted"}})
}

func (h *Handler) authPasswordResetConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.deps.Recovery == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	var in struct {
		Token    string `json:"token"`
		OOBCode  string `json:"oob_code"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if code := strings.TrimSpace(in.OOBCode); code != "" && strings.TrimSpace(in.Token) == "" {
		if err := h.deps.Recovery.ConfirmFirebasePasswordReset(r.Context(), code, in.Password); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "RESET_INVALID", "Reset code or password is invalid.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "password_reset"}})
		return
	}
	userID, err := h.deps.Recovery.ResetPassword(r.Context(), strings.TrimSpace(in.Token), in.Password)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "RESET_INVALID", "Reset token or password is invalid.")
		return
	}
	if h.deps.Sessions != nil {
		_ = h.deps.Sessions.RevokeAll(r.Context(), userID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "password_reset"}})
}

func (h *Handler) authEmailVerificationRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	s, _, ok := h.requireAuthenticated(w, r)
	if !ok || h.deps.Recovery == nil {
		return
	}
	if err := h.deps.Recovery.RequestEmailVerification(r.Context(), s.UserID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "VERIFICATION_UNAVAILABLE", "Verification email could not be queued.")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"data": map[string]string{"status": "accepted"}})
}

func (h *Handler) authEmailVerificationConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.deps.Recovery == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if _, err := h.deps.Recovery.VerifyEmail(r.Context(), strings.TrimSpace(in.Token)); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "VERIFICATION_INVALID", "Verification token is invalid or expired.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "email_verified"}})
}

func (h *Handler) authCurrentSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET is required.")
		return
	}
	s, _, ok := h.session(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"authenticated": false,
				"capabilities":  capabilitiesForRole("guest"),
			},
		})
		return
	}
	if len(s.RoleSlugs) != 1 {
		writeError(w, http.StatusForbidden, "ROLE_ASSIGNMENT_REQUIRED", "Your account requires one assigned role.")
		return
	}
	if !h.authorizeRole(w, r, s.UserID, s.RoleSlugs[0], s.RoleSlugs[0]) {
		return
	}
	user := domainidentity.User{ID: s.UserID}
	for _, slug := range s.RoleSlugs {
		user.Roles = append(user.Roles, domainidentity.Role(slug))
	}
	if h.deps.Pool != nil {
		_ = h.deps.Pool.QueryRow(r.Context(), `SELECT COALESCE(email,''), COALESCE(display_name,''), COALESCE(status,'active'), email_verified_at IS NOT NULL FROM users WHERE id=$1`, s.UserID).Scan(&user.Email, &user.DisplayName, &user.Status, &user.EmailVerified)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.sessionPayload(r, user, s)})
}

func (h *Handler) authLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	s, usedBearer, ok := h.session(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "signed_out"}})
		return
	}
	if !h.validMutationAuth(w, r, s, usedBearer) {
		return
	}
	if err := h.deps.Sessions.Revoke(r.Context(), s.ID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "SESSION_UNAVAILABLE", "Sign-out could not be confirmed. Try again.")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "wecratfs_session", Value: "", Path: "/", HttpOnly: true, Secure: h.deps.SecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "signed_out"}})
}

func (h *Handler) authChangePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	s, _, ok := h.requireAuthenticated(w, r)
	if !ok || h.deps.Auth == nil {
		return
	}
	var in struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	hasPassword, checkErr := h.deps.Auth.HasPassword(r.Context(), s.UserID)
	if checkErr != nil {
		writeError(w, http.StatusServiceUnavailable, "PASSWORD_CHANGE_UNAVAILABLE", "Password settings are temporarily unavailable.")
		return
	}
	var err error
	if !hasPassword && in.CurrentPassword == "" {
		err = h.deps.Auth.SetInitialPassword(r.Context(), s.UserID, in.NewPassword, in.ConfirmPassword)
	} else {
		err = h.deps.Auth.ChangePassword(r.Context(), s.UserID, in.CurrentPassword, in.NewPassword, in.ConfirmPassword)
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "PASSWORD_CHANGE_FAILED", err.Error())
		return
	}
	if h.deps.Sessions != nil {
		_ = h.deps.Sessions.RevokeAll(r.Context(), s.UserID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "password_updated"}})
}

func (h *Handler) authSessionsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET is required.")
		return
	}
	s, _, ok := h.requireAuthenticated(w, r)
	if !ok || h.deps.Sessions == nil {
		return
	}
	list, err := h.deps.Sessions.List(r.Context(), s.UserID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SESSIONS_UNAVAILABLE", "Sessions could not be loaded.")
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, rec := range list {
		items = append(items, map[string]any{
			"id":           rec.ID,
			"user_agent":   rec.UserAgent,
			"ip_address":   rec.IPAddress,
			"created_at":   rec.CreatedAt.UTC().Format(time.RFC3339),
			"last_seen_at": rec.LastSeenAt.UTC().Format(time.RFC3339),
			"expires_at":   rec.ExpiresAt.UTC().Format(time.RFC3339),
			"current":      rec.ID == s.ID,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *Handler) authSessionRevoke(w http.ResponseWriter, r *http.Request, targetID string) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "DELETE is required.")
		return
	}
	s, _, ok := h.requireAuthenticated(w, r)
	if !ok || h.deps.Sessions == nil {
		return
	}
	targetID = strings.TrimSpace(targetID)
	list, err := h.deps.Sessions.List(r.Context(), s.UserID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SESSIONS_UNAVAILABLE", "Sessions could not be checked.")
		return
	}
	owned := false
	for _, rec := range list {
		if rec.ID == targetID {
			owned = true
			break
		}
	}
	if !owned {
		writeError(w, http.StatusNotFound, "SESSION_NOT_FOUND", "Session not found.")
		return
	}
	if err := h.deps.Sessions.Revoke(r.Context(), targetID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "REVOKE_FAILED", "Session could not be revoked.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "revoked"}})
}

func (h *Handler) authSessionsRevokeAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	s, _, ok := h.requireAuthenticated(w, r)
	if !ok || h.deps.Sessions == nil {
		return
	}
	if err := h.deps.Sessions.RevokeAll(r.Context(), s.UserID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "REVOKE_FAILED", "Sessions could not be revoked.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "all_revoked"}})
}

func (h *Handler) listNotifications(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET is required.")
		return
	}
	s, role, ok := h.requireAuthenticated(w, r)
	if !ok || h.deps.Pool == nil {
		return
	}
	filter := strings.TrimSpace(r.URL.Query().Get("filter"))
	if filter == "" {
		filter = "all"
	}
	if role != "seller" && (filter == "orders" || filter == "support") {
		filter = "all"
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	var unread int64
	if err := h.deps.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM notifications WHERE user_id=$1 AND read_at IS NULL`, s.UserID).Scan(&unread); err != nil {
		writeError(w, http.StatusServiceUnavailable, "NOTIFICATIONS_UNAVAILABLE", "Notifications could not be loaded.")
		return
	}
	rows, err := h.deps.Pool.Query(r.Context(), `
		SELECT id, kind, title, body, link_url, read_at IS NULL, created_at
		FROM notifications
		WHERE user_id=$1
		  AND ($2::bigint=0 OR id<$2)
		  AND ($3='all' OR ($3='unread' AND read_at IS NULL) OR ($3='orders' AND kind='order') OR ($3='support' AND kind IN ('support','seller_coordination')))
		ORDER BY id DESC LIMIT 51`, s.UserID, before, filter)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "NOTIFICATIONS_UNAVAILABLE", "Notifications could not be loaded.")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	var nextBefore int64
	for rows.Next() {
		var id int64
		var kind, title, body, linkURL string
		var isUnread bool
		var createdAt time.Time
		if rows.Scan(&id, &kind, &title, &body, &linkURL, &isUnread, &createdAt) == nil {
			if len(items) == 50 {
				nextBefore = items[len(items)-1]["id"].(int64)
				break
			}
			items = append(items, map[string]any{
				"id":         id,
				"kind":       kind,
				"title":      title,
				"body":       body,
				"link_url":   linkURL,
				"unread":     isUnread,
				"created_at": createdAt.UTC().Format(time.RFC3339),
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"unread_count": unread,
			"items":        items,
			"next_before":  nextBefore,
			"filter":       filter,
		},
	})
}

func (h *Handler) markNotificationsRead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	s, _, ok := h.requireAuthenticated(w, r)
	if !ok || h.deps.Pool == nil {
		return
	}
	var in struct {
		All            bool  `json:"all"`
		NotificationID int64 `json:"notification_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.All {
		if _, err := h.deps.Pool.Exec(r.Context(), `UPDATE notifications SET read_at=NOW() WHERE user_id=$1 AND read_at IS NULL`, s.UserID); err != nil {
			writeError(w, http.StatusServiceUnavailable, "UPDATE_FAILED", "Notifications could not be marked read.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "all_read"}})
		return
	}
	if in.NotificationID <= 0 {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "notification_id is required.")
		return
	}
	var linkURL string
	if err := h.deps.Pool.QueryRow(r.Context(), `UPDATE notifications SET read_at=COALESCE(read_at,NOW()) WHERE id=$1 AND user_id=$2 RETURNING link_url`, in.NotificationID, s.UserID).Scan(&linkURL); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Notification not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"status": "read", "link_url": linkURL}})
}
