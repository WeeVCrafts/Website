package auth

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/wecratfs/commerce/internal/domain/communication"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
)

var (
	ErrPasswordMismatch  = errors.New("passwords do not match")
	ErrInvalidSellerData = errors.New("seller studio business and pickup details are invalid")
	ErrInvalidGSTIN      = errors.New("enter a valid 15-character GSTIN (e.g. 27AABCU9603R1ZM)")
	ErrInvalidPostalCode = errors.New("enter a valid 6-digit Indian PIN code")
)

var gstinPattern = regexp.MustCompile(`^[0-9]{2}[A-Z0-9]{13}$`)
var indianPinPattern = regexp.MustCompile(`^[1-9][0-9]{5}$`)

type SellerAddressInput struct {
	Label       string
	ContactName string
	Phone       string
	Line1       string
	Line2       string
	City        string
	State       string
	PostalCode  string
}

type RegisterAccountInput struct {
	AccountRole          string
	Username             string
	Email                string
	DisplayName          string
	Phone                string
	WhatsAppSameAsPhone  bool
	WhatsAppPhone        string
	Password             string
	ConfirmPassword      string
	AcceptedTerms        bool
	OTPVerificationToken string

	StoreName             string
	SellerType            string
	BusinessRegistered    bool
	GSTRegistered         bool
	LegalName             string
	GSTIN                 string
	WarehouseAddress      SellerAddressInput
	PickupSameAsWarehouse bool
	PickupAddress         SellerAddressInput
}

func (s *Service) RegisterAccount(ctx context.Context, input RegisterAccountInput) (domainidentity.User, error) {
	role := strings.ToLower(strings.TrimSpace(input.AccountRole))
	if role == "" {
		role = string(domainidentity.RoleCustomer)
	}
	if role != string(domainidentity.RoleCustomer) && role != string(domainidentity.RoleSeller) {
		return domainidentity.User{}, ErrInvalidRegistration
	}

	email := normalizeEmail(input.Email)
	displayName := strings.TrimSpace(input.DisplayName)
	phoneRaw := strings.TrimSpace(input.Phone)
	if !validEmail(email) || len([]rune(displayName)) < 2 || len([]rune(displayName)) > 120 || !validPhone(phoneRaw) || len(input.Password) < 12 || len(input.Password) > 1024 || !input.AcceptedTerms {
		return domainidentity.User{}, ErrInvalidRegistration
	}
	if role == string(domainidentity.RoleSeller) || input.ConfirmPassword != "" {
		if input.ConfirmPassword != input.Password {
			return domainidentity.User{}, ErrPasswordMismatch
		}
	}
	username, err := normalizeUsername(input.Username)
	if err != nil {
		return domainidentity.User{}, err
	}

	normalizedPhone, err := normalizeOTPPhone(phoneRaw)
	if err != nil {
		return domainidentity.User{}, ErrInvalidRegistration
	}
	if _, ok := communication.IndianMobile(phoneRaw); !ok && role == string(domainidentity.RoleSeller) {
		return domainidentity.User{}, ErrInvalidRegistration
	}

	whatsappPhone := normalizedPhone
	if !input.WhatsAppSameAsPhone {
		trimmedWA := strings.TrimSpace(input.WhatsAppPhone)
		if !validPhone(trimmedWA) {
			return domainidentity.User{}, ErrInvalidRegistration
		}
		if indianWA, ok := communication.IndianMobile(trimmedWA); ok {
			whatsappPhone = indianWA
		} else {
			whatsappPhone = trimmedWA
		}
	}

	var sellerProfile *ports.SellerRegistrationProfile
	if role == string(domainidentity.RoleSeller) {
		if strings.TrimSpace(input.OTPVerificationToken) == "" {
			return domainidentity.User{}, ports.ErrOTPRequired
		}
		storeName := strings.TrimSpace(input.StoreName)
		if len([]rune(storeName)) < 2 || len([]rune(storeName)) > 120 {
			return domainidentity.User{}, ErrInvalidSellerData
		}
		sellerType := strings.ToLower(strings.TrimSpace(input.SellerType))
		if sellerType == "" {
			sellerType = "individual"
		}
		if sellerType != "individual" && sellerType != "business" {
			return domainidentity.User{}, ErrInvalidSellerData
		}
		gstin := strings.ToUpper(strings.TrimSpace(input.GSTIN))
		legalName := strings.TrimSpace(input.LegalName)
		if input.GSTRegistered {
			if !gstinPattern.MatchString(gstin) {
				return domainidentity.User{}, ErrInvalidGSTIN
			}
			if legalName == "" {
				legalName = storeName
			}
			if len([]rune(legalName)) < 2 || len([]rune(legalName)) > 160 {
				return domainidentity.User{}, ErrInvalidSellerData
			}
		} else {
			gstin = ""
		}

		warehouse, addrErr := validateSellerAddr(input.WarehouseAddress, "Primary Warehouse", displayName, normalizedPhone, true)
		if addrErr != nil {
			return domainidentity.User{}, addrErr
		}
		var pickup *ports.SellerAddressInput
		if input.PickupSameAsWarehouse {
			warehouse.AddressType = "both"
			warehouse.IsDefault = true
		} else {
			warehouse.AddressType = "warehouse"
			warehouse.IsDefault = false
			p, pErr := validateSellerAddr(input.PickupAddress, "Primary Pickup", displayName, normalizedPhone, true)
			if pErr != nil {
				return domainidentity.User{}, pErr
			}
			p.AddressType = "pickup"
			p.IsDefault = true
			pickup = &p
		}

		sellerProfile = &ports.SellerRegistrationProfile{
			StoreName:          storeName,
			SellerType:         sellerType,
			BusinessRegistered: input.BusinessRegistered,
			GSTRegistered:      input.GSTRegistered,
			LegalName:          legalName,
			GSTIN:              gstin,
			WarehouseAddress:   warehouse,
			PickupAddress:      pickup,
		}
	}

	passwordHash, err := s.hasher.Hash(input.Password)
	if err != nil {
		return domainidentity.User{}, err
	}

	otpTokenHash := ""
	if token := strings.TrimSpace(input.OTPVerificationToken); token != "" {
		otpTokenHash = hashOTPValue("verified:" + token)
	}

	if extended, ok := s.repository.(ports.AccountRegistrationRepository); ok {
		return extended.CreateRegisteredAccount(ctx, ports.AccountRegistrationParams{
			AccountRole:          role,
			Username:             username,
			Email:                email,
			DisplayName:          displayName,
			Phone:                phoneRaw,
			OTPPhone:             normalizedPhone,
			WhatsAppPhone:        whatsappPhone,
			WhatsAppSameAsPhone:  input.WhatsAppSameAsPhone,
			PasswordHash:         passwordHash,
			OTPVerificationToken: input.OTPVerificationToken,
			OTPTokenHash:         otpTokenHash,
			SellerProfile:        sellerProfile,
		})
	}

	if role == string(domainidentity.RoleSeller) {
		return domainidentity.User{}, ErrInvalidSellerData
	}
	return s.repository.CreateCustomer(ctx, email, displayName, phoneRaw, passwordHash, username)
}

func validateSellerAddr(in SellerAddressInput, defaultLabel, defaultContact, defaultPhone string, required bool) (ports.SellerAddressInput, error) {
	label := strings.TrimSpace(in.Label)
	if label == "" {
		label = defaultLabel
	}
	contact := strings.TrimSpace(in.ContactName)
	if contact == "" {
		contact = defaultContact
	}
	phone := strings.TrimSpace(in.Phone)
	if phone == "" {
		phone = defaultPhone
	}
	line1 := strings.TrimSpace(in.Line1)
	line2 := strings.TrimSpace(in.Line2)
	city := strings.TrimSpace(in.City)
	state := domaincommerce.NormalizeIndianState(strings.TrimSpace(in.State))
	pin := strings.TrimSpace(in.PostalCode)

	if len([]rune(line1)) < 4 || len([]rune(city)) < 2 || len([]rune(state)) < 2 {
		return ports.SellerAddressInput{}, ErrInvalidSellerData
	}
	if !indianPinPattern.MatchString(pin) {
		return ports.SellerAddressInput{}, ErrInvalidPostalCode
	}
	if !validPhone(phone) {
		return ports.SellerAddressInput{}, ErrInvalidRegistration
	}
	return ports.SellerAddressInput{
		Label:       label,
		ContactName: contact,
		Phone:       phone,
		Line1:       line1,
		Line2:       line2,
		City:        city,
		State:       state,
		PostalCode:  pin,
	}, nil
}
