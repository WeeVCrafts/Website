package auth

import (
	"context"
	"errors"
	identity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
	"strings"
	"time"
)

var (
	ErrFirebaseInvalid      = errors.New("firebase authentication invalid")
	ErrFirebaseLinkRequired = errors.New("existing account requires password confirmation")
	ErrFirebaseTerms        = errors.New("accept the privacy notice and terms to create an account")
	ErrFirebaseRole         = errors.New("this role cannot use Firebase sign-in")
)

type GoogleAvatarSyncer func(ctx context.Context, userID int64, photoURL string)

type FirebaseService struct {
	provider   ports.FirebaseProvider
	repository ports.FirebaseIdentityRepository
	native     *Service
	checker    ports.UserSessionChecker
	avatarSync GoogleAvatarSyncer
}

func NewFirebaseService(p ports.FirebaseProvider, r ports.FirebaseIdentityRepository, native *Service, checker ports.UserSessionChecker) *FirebaseService {
	return &FirebaseService{provider: p, repository: r, native: native, checker: checker}
}

func (s *FirebaseService) WithAvatarSync(fn GoogleAvatarSyncer) *FirebaseService {
	s.avatarSync = fn
	return s
}

type FirebaseInput struct {
	Username      string `json:"username"`
	Token         string `json:"id_token"`
	Phone         string `json:"phone"`
	AcceptedTerms bool   `json:"accepted_terms"`
	LinkPassword  string `json:"link_password"`
	Next          string `json:"next"`
}

func (s *FirebaseService) VerifyIdentity(ctx context.Context, raw string) (ports.FirebaseIdentity, error) {
	if len(raw) < 20 || len(raw) > 16384 {
		return ports.FirebaseIdentity{}, ErrFirebaseInvalid
	}
	proof, err := s.provider.Verify(ctx, raw)
	if err != nil || proof.UID == "" || !validEmail(proof.Email) || (proof.Provider != "google.com" && proof.Provider != "password") || proof.AuthTime.After(time.Now().Add(time.Minute)) || time.Since(proof.AuthTime) > 5*time.Minute {
		return ports.FirebaseIdentity{}, ErrFirebaseInvalid
	}
	proof.Email = strings.ToLower(strings.TrimSpace(proof.Email))
	return proof, nil
}

func (s *FirebaseService) Login(ctx context.Context, in FirebaseInput) (identity.User, error) {
	proof, err := s.VerifyIdentity(ctx, in.Token)
	if err != nil {
		return identity.User{}, err
	}
	var linkID int64
	if in.LinkPassword != "" {
		if !proof.EmailVerified {
			return identity.User{}, ErrFirebaseInvalid
		}
		user, err := s.native.Login(ctx, proof.Email, in.LinkPassword)
		if err != nil {
			return identity.User{}, ErrFirebaseInvalid
		}
		if len(user.Roles) != 1 || (user.Roles[0] != identity.RoleCustomer && (user.Roles[0] != identity.RoleSeller || proof.Provider != "google.com")) {
			return identity.User{}, ErrFirebaseRole
		}
		linkID = user.ID
	}
	phone := strings.TrimSpace(in.Phone)
	if phone != "" && !validPhone(phone) {
		return identity.User{}, ErrInvalidRegistration
	}
	username := ""
	if strings.TrimSpace(in.Username) != "" {
		username, err = normalizeUsername(in.Username)
		if err != nil {
			return identity.User{}, err
		}
	}
	user, err := s.repository.ResolveFirebase(ctx, proof, phone, username, in.AcceptedTerms, linkID)
	if err != nil {
		return identity.User{}, err
	}
	if proof.Provider == "google.com" && proof.PhotoURL != "" && s.avatarSync != nil {
		s.avatarSync(ctx, user.ID, proof.PhotoURL)
	}
	return user, nil
}

type firebasePasswordAuthenticator interface {
	PasswordSignIn(context.Context, string, string) (string, error)
}

type firebasePasswordAccountRepository interface {
	FirebasePasswordAccount(context.Context, string) (identity.User, string, error)
}

func (s *FirebaseService) loginWithPassword(ctx context.Context, login, password string) (identity.User, error) {
	login = normalizeEmail(login)
	if !validEmail(login) {
		var err error
		login, err = normalizeUsername(login)
		if err != nil {
			return identity.User{}, ErrInvalidCredentials
		}
	}
	provider, canAuthenticate := s.provider.(firebasePasswordAuthenticator)
	repository, canLookup := s.repository.(firebasePasswordAccountRepository)
	if !canAuthenticate || !canLookup || password == "" || len(password) > 1024 {
		return identity.User{}, ErrInvalidCredentials
	}
	user, uid, err := repository.FirebasePasswordAccount(ctx, login)
	if err != nil {
		return identity.User{}, ErrInvalidCredentials
	}
	token, err := provider.PasswordSignIn(ctx, user.Email, password)
	if err != nil {
		return identity.User{}, ErrInvalidCredentials
	}
	proof, err := s.VerifyIdentity(ctx, token)
	if err != nil || proof.Provider != "password" || proof.UID != uid || proof.Email != user.Email {
		return identity.User{}, ErrInvalidCredentials
	}
	current, currentUID, err := repository.FirebasePasswordAccount(ctx, login)
	if err != nil || current.ID != user.ID || current.Email != proof.Email || currentUID != proof.UID {
		return identity.User{}, ErrInvalidCredentials
	}
	current.EmailVerified = proof.EmailVerified
	return current, nil
}

func (s *FirebaseService) IsSessionActive(ctx context.Context, id int64, created time.Time) (bool, error) {
	active, err := s.checker.IsSessionActive(ctx, id, created)
	if err != nil || !active {
		return false, err
	}
	uid, email, err := s.repository.FirebaseBinding(ctx, id)
	if err != nil {
		return false, err
	}
	if uid == "" {
		return true, nil
	}
	return s.provider.ValidSession(ctx, uid, created, email)
}
