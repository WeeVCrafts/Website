package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
)

type fakeOTPRepo struct {
	lastPhone, lastPurpose, codeHash, tokenHash string
	attempts, maxAttempts                       int
	expiresAt                                   time.Time
	rateErr, verifyErr                          error
}

func (f *fakeOTPRepo) IssuePhoneOTP(_ context.Context, phone, purpose, codeHash string, _ time.Time, expiresAt time.Time) (int, error) {
	if f.rateErr != nil {
		return 45, f.rateErr
	}
	f.lastPhone, f.lastPurpose, f.codeHash = phone, purpose, codeHash
	f.expiresAt = expiresAt
	f.attempts, f.maxAttempts = 0, 5
	return 0, nil
}

func (f *fakeOTPRepo) VerifyPhoneOTP(_ context.Context, phone, purpose, codeHash, tokenHash string) error {
	if f.verifyErr != nil {
		return f.verifyErr
	}
	if f.lastPhone != phone || f.lastPurpose != purpose || !f.expiresAt.After(time.Now()) {
		return ports.ErrOTPExpired
	}
	if f.attempts >= f.maxAttempts {
		return ports.ErrOTPTooManyAttempts
	}
	if f.codeHash != codeHash {
		f.attempts++
		return ports.ErrOTPInvalid
	}
	f.tokenHash = tokenHash
	return nil
}

type fakeFullRegRepo struct {
	fakeUserRepository
	params ports.AccountRegistrationParams
}

func (f *fakeFullRegRepo) CreateRegisteredAccount(ctx context.Context, params ports.AccountRegistrationParams) (domainidentity.User, error) {
	f.seenContext = ctx
	f.params = params
	role := domainidentity.RoleCustomer
	if params.AccountRole == "seller" {
		role = domainidentity.RoleSeller
	}
	return domainidentity.User{
		ID:            77,
		Email:         params.Email,
		DisplayName:   params.DisplayName,
		Phone:         params.Phone,
		PhoneVerified: params.OTPTokenHash != "",
		Roles:         []domainidentity.Role{role},
	}, nil
}

func TestPhoneOTPServiceLocalModeAndProductionSafety(t *testing.T) {
	repo := &fakeOTPRepo{}
	devOTP := NewPhoneOTPService(repo, true, "development")
	res, err := devOTP.SendOTP(context.Background(), "+91 98765-43210", "register")
	if err != nil {
		t.Fatalf("send dev otp: %v", err)
	}
	if res.NormalizedPhone != "919876543210" || len(res.DevPreviewCode) != 6 {
		t.Fatalf("unexpected dev otp result: %+v", res)
	}
	if _, err := devOTP.VerifyOTP(context.Background(), "9876543210", "register", "000000"); err == nil && res.DevPreviewCode != "000000" {
		t.Fatal("expected mismatch code failure")
	}
	verified, err := devOTP.VerifyOTP(context.Background(), "9876543210", "register", res.DevPreviewCode)
	if err != nil || verified.VerificationToken == "" {
		t.Fatalf("expected valid verification token, got %+v err=%v", verified, err)
	}

	prodOTP := NewPhoneOTPService(repo, true, "production")
	if _, err := prodOTP.SendOTP(context.Background(), "9876543210", "register"); !errors.Is(err, ports.ErrEmailUnavailable) {
		t.Fatalf("sending OTP without a sender: %v", err)
	}
	var sentCode string
	prodOTP.WithSMSSender(func(_ context.Context, phone, code string) error {
		if phone != "919876543210" {
			t.Fatalf("unexpected phone: %s", phone)
		}
		sentCode = code
		return nil
	})
	prodRes, err := prodOTP.SendOTP(context.Background(), "9876543210", "register")
	if err != nil {
		t.Fatalf("send prod otp: %v", err)
	}
	if len(sentCode) != 6 {
		t.Fatal("OTP was not sent to the provider")
	}
	if prodRes.DevPreviewCode != "" {
		t.Fatalf("production must never emit dev preview OTP code: %q", prodRes.DevPreviewCode)
	}
}

func TestRegisterAccountSellerValidationAndRoleSafety(t *testing.T) {
	repo := &fakeFullRegRepo{}
	svc := NewService(repo, fakeHasher{})
	ctx := context.Background()

	// Reject privileged self-registration.
	if _, err := svc.RegisterAccount(ctx, RegisterAccountInput{
		AccountRole: "super_admin", Username: "attacker1", Email: "a@example.com",
		DisplayName: "Bad Actor", Phone: "9876543210", Password: "correct-password",
		ConfirmPassword: "correct-password", AcceptedTerms: true,
	}); !errors.Is(err, ErrInvalidRegistration) {
		t.Fatalf("expected rejection for super_admin registration, got %v", err)
	}

	// Seller requires OTP token.
	if _, err := svc.RegisterAccount(ctx, RegisterAccountInput{
		AccountRole: "seller", Username: "kamala_ceramics", Email: "kamala@example.com",
		DisplayName: "Kamala", Phone: "9876543210", WhatsAppSameAsPhone: true,
		Password: "correct-password", ConfirmPassword: "correct-password", AcceptedTerms: true,
		StoreName: "Kamala's Ceramics", SellerType: "individual",
		WarehouseAddress:      SellerAddressInput{Line1: "Plot 12 Craft Village", City: "Hyderabad", State: "TS", PostalCode: "500001"},
		PickupSameAsWarehouse: true,
	}); !errors.Is(err, ports.ErrOTPRequired) {
		t.Fatalf("expected ErrOTPRequired, got %v", err)
	}

	// Invalid GSTIN rejected when GST registered.
	if _, err := svc.RegisterAccount(ctx, RegisterAccountInput{
		AccountRole: "seller", Username: "kamala_ceramics", Email: "kamala@example.com",
		DisplayName: "Kamala", Phone: "9876543210", WhatsAppSameAsPhone: true,
		Password: "correct-password", ConfirmPassword: "correct-password", AcceptedTerms: true,
		OTPVerificationToken: "verified-token", StoreName: "Kamala's Ceramics", SellerType: "business",
		BusinessRegistered: true, GSTRegistered: true, GSTIN: "INVALID-GST", LegalName: "Kamala Crafts LLP",
		WarehouseAddress:      SellerAddressInput{Line1: "Plot 12 Craft Village", City: "Hyderabad", State: "Telangana", PostalCode: "500001"},
		PickupSameAsWarehouse: true,
	}); !errors.Is(err, ErrInvalidGSTIN) {
		t.Fatalf("expected ErrInvalidGSTIN, got %v", err)
	}

	// Valid GST-registered Seller with separate pickup location succeeds.
	u, err := svc.RegisterAccount(ctx, RegisterAccountInput{
		AccountRole: "seller", Username: "kamala_ceramics", Email: "kamala@example.com",
		DisplayName: "Kamala", Phone: "+91 98765 43210", WhatsAppSameAsPhone: false, WhatsAppPhone: "9876500000",
		Password: "correct-password", ConfirmPassword: "correct-password", AcceptedTerms: true,
		OTPVerificationToken: "verified-token", StoreName: "Kamala's Ceramics", SellerType: "business",
		BusinessRegistered: true, GSTRegistered: true, GSTIN: "36AABCU9603R1ZM", LegalName: "Kamala Crafts LLP",
		WarehouseAddress:      SellerAddressInput{Line1: "Plot 12 Craft Village", City: "Hyderabad", State: "TS", PostalCode: "500001"},
		PickupSameAsWarehouse: false,
		PickupAddress:         SellerAddressInput{Label: "Dispatch Hub", Line1: "Road 4 Shed B", City: "Hyderabad", State: "TS", PostalCode: "500002"},
	})
	if err != nil {
		t.Fatalf("valid seller registration failed: %v", err)
	}
	if len(u.Roles) != 1 || u.Roles[0] != domainidentity.RoleSeller {
		t.Fatalf("expected seller role, got %+v", u.Roles)
	}
	if repo.params.OTPPhone != "919876543210" || repo.params.WhatsAppPhone != "919876500000" {
		t.Fatalf("unexpected normalized phones: otp=%q wa=%q", repo.params.OTPPhone, repo.params.WhatsAppPhone)
	}
	if repo.params.SellerProfile == nil || repo.params.SellerProfile.PickupAddress == nil || !strings.Contains(repo.params.SellerProfile.WarehouseAddress.State, "Telangana") {
		t.Fatalf("expected normalized Telangana warehouse & separate pickup, got %+v", repo.params.SellerProfile)
	}
}
