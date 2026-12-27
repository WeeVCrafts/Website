package ports

import (
	"context"
	"errors"
	"time"

	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
)

var (
	ErrCredentialsNotFound     = errors.New("credentials not found")
	ErrUsernameTaken           = errors.New("username already registered")
	ErrUserAlreadyExists       = errors.New("user already exists")
	ErrUserHasProtectedRecords = errors.New("user has protected records")
	ErrAuthTokenInvalid        = errors.New("authentication token is invalid or expired")
	ErrFirebaseGoogleOnly      = errors.New("account uses Google sign-in without a password provider")
	ErrPasswordAlreadySet      = errors.New("account already has a password")
	ErrEmailUnavailable        = errors.New("email delivery is unavailable")
	ErrRoleState               = errors.New("role assignment state is invalid")
	ErrSellerPendingWork       = errors.New("seller has unfinished orders or returns")
	ErrOTPRateLimited          = errors.New("wait before requesting another verification code")
	ErrOTPInvalid              = errors.New("verification code is incorrect")
	ErrOTPExpired              = errors.New("verification code expired; request a new code")
	ErrOTPTooManyAttempts      = errors.New("too many incorrect verification attempts")
	ErrOTPRequired             = errors.New("verify your phone number with OTP before continuing")
)

type UserRepository interface {
	CreateCustomer(ctx context.Context, email, displayName, phone, passwordHash, username string) (domainidentity.User, error)
	GetCredentialsByEmail(ctx context.Context, email string) (domainidentity.Credentials, error)
	RecordFailedLogin(ctx context.Context, userID int64) error
	ResetFailedLogin(ctx context.Context, userID int64) error
}

type OTPRepository interface {
	IssuePhoneOTP(ctx context.Context, phone, purpose, codeHash string, resendAfter, expiresAt time.Time) (retryAfterSeconds int, err error)
	VerifyPhoneOTP(ctx context.Context, phone, purpose, codeHash, tokenHash string) error
}

type SellerAddressInput struct {
	Label       string
	AddressType string
	ContactName string
	Phone       string
	Line1       string
	Line2       string
	City        string
	State       string
	PostalCode  string
	IsDefault   bool
}

type SellerRegistrationProfile struct {
	StoreName          string
	SellerType         string
	BusinessRegistered bool
	GSTRegistered      bool
	LegalName          string
	GSTIN              string
	WarehouseAddress   SellerAddressInput
	PickupAddress      *SellerAddressInput
}

type AccountRegistrationParams struct {
	AccountRole          string
	Username             string
	Email                string
	DisplayName          string
	Phone                string
	OTPPhone             string
	WhatsAppPhone        string
	WhatsAppSameAsPhone  bool
	PasswordHash         string
	OTPVerificationToken string
	OTPTokenHash         string
	SellerProfile        *SellerRegistrationProfile
}

// AccountRegistrationRepository is separate from UserRepository so existing
// unit test doubles remain source-compatible while customer/seller self-registration
// writes WhatsApp preferences, verified OTP proofs, seller profiles, and addresses atomically.
type AccountRegistrationRepository interface {
	CreateRegisteredAccount(ctx context.Context, params AccountRegistrationParams) (domainidentity.User, error)
}

type UserStatusChecker interface {
	IsUserActive(ctx context.Context, userID int64) (bool, error)
}

// UserSessionChecker invalidates sessions created before a security-sensitive
// account or role change, even if disposable Redis cleanup fails.
type UserSessionChecker interface {
	IsSessionActive(ctx context.Context, userID int64, createdAt time.Time) (bool, error)
}

type SessionRevoker interface {
	RevokeAll(ctx context.Context, userID int64) error
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(encodedHash, password string) bool
}

// AuthTokenRepository stores only hashes of one-time account-action tokens.
// It is separate from UserRepository so existing identity fakes and callers
// remain source-compatible while recovery/verification is added.
type AuthTokenRepository interface {
	IssueEmailVerification(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) (EmailRecipient, error)
	IssuePasswordReset(ctx context.Context, email, tokenHash string, expiresAt time.Time) (EmailRecipient, bool, error)
	ConsumeEmailVerification(ctx context.Context, tokenHash string) (int64, error)
	ResetPassword(ctx context.Context, tokenHash, passwordHash string) (int64, error)
	RevokeAuthToken(ctx context.Context, tokenHash string) error
}

type EmailRecipient struct {
	UserID      int64
	Email       string
	DisplayName string
}

// EmailSender is the provider-neutral delivery seam. Implementations must
// not log ActionURL because it contains a one-time secret.
type EmailSender interface {
	Send(ctx context.Context, message EmailMessage) error
}

type EmailMessage struct {
	WorkflowReference string
	DeliveryID        string
	OrderNumber       string
	DeliveryKind      string
	DeliveryQueuedAt  time.Time
	IdempotencyKey    string
	To                string
	DisplayName       string
	Subject           string
	ActionURL         string
	Body              string
}

// RoleChecker is the application authorization boundary. Implementations may
// load roles from PostgreSQL, but role policy decisions stay in application
// services rather than being hidden only in templates or HTTP handlers.
type RoleChecker interface {
	HasAnyRole(ctx context.Context, userID int64, roles ...domainidentity.Role) (bool, error)
}

type RoleAdministrationRepository interface {
	ListRoleAssignments(ctx context.Context, actorID int64, query string) ([]domainidentity.RoleAssignment, error)
	UpdateRoleAssignment(ctx context.Context, actorID, userID, sellerID int64, role domainidentity.Role, grant bool, reason string) error
	CreateRoleUser(ctx context.Context, actorID int64, email, displayName, passwordHash string, role domainidentity.Role, sellerID int64, reason string) (int64, error)
	DeleteRoleUser(ctx context.Context, actorID, userID int64, reason string) error
}

type CustomerDirectoryRepository interface {
	ListCustomers(ctx context.Context, actorID int64, limit int) ([]domainidentity.AdminCustomer, error)
}

type UserProfileAdministrationRepository interface {
	UpdateRoleUser(ctx context.Context, actorID, userID int64, email, displayName, status, passwordHash, reason string) (securityChanged bool, err error)
}
