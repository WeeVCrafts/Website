package firebase

import (
	"context"
	"errors"
	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	"firebase.google.com/go/v4/messaging"
	"github.com/wecratfs/commerce/internal/ports"
	"google.golang.org/api/option"
	"os"
	"strings"
	"time"
)

type Provider struct {
	auth             *auth.Client
	messaging        *messaging.Client
	webAPIKey        string
	authEmulatorHost string
}

func New(ctx context.Context, project, credentialFile string) (*Provider, error) {
	var opts []option.ClientOption
	authEmulatorHost := os.Getenv("FIREBASE_AUTH_EMULATOR_HOST")
	if authEmulatorHost != "" {
		opts = append(opts, option.WithoutAuthentication())
	} else if credentialFile != "" {
		opts = append(opts, option.WithCredentialsFile(credentialFile))
	}
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: project}, opts...)
	if err != nil {
		return nil, errors.New("firebase configuration failed")
	}
	a, err := app.Auth(ctx)
	if err != nil {
		return nil, errors.New("firebase auth unavailable")
	}
	m, err := app.Messaging(ctx)
	if err != nil {
		return nil, errors.New("firebase messaging unavailable")
	}
	return &Provider{auth: a, messaging: m, authEmulatorHost: authEmulatorHost}, nil
}
func (p *Provider) Verify(ctx context.Context, raw string) (ports.FirebaseIdentity, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	token, err := p.auth.VerifyIDTokenAndCheckRevoked(ctx, raw)
	if err != nil {
		return ports.FirebaseIdentity{}, errors.New("firebase identity invalid")
	}
	if token.Firebase.Tenant != "" {
		return ports.FirebaseIdentity{}, errors.New("firebase tenant invalid")
	}
	user, err := p.auth.GetUser(ctx, token.UID)
	if err != nil || user.Disabled {
		return ports.FirebaseIdentity{}, errors.New("firebase identity disabled")
	}
	email, _ := token.Claims["email"].(string)
	if email != user.Email {
		return ports.FirebaseIdentity{}, errors.New("firebase email changed")
	}
	// Firebase's revocation timestamp has second precision. Issue first-party
	// sessions after that second so even same-second password changes revoke
	// earlier sessions conservatively, without breaking initial registration.
	if delay := time.Until(time.Unix(user.TokensValidAfterMillis/1000+1, 0)); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return ports.FirebaseIdentity{}, errors.New("firebase verification timed out")
		}
	}
	verified, _ := token.Claims["email_verified"].(bool)
	photoURL := strings.TrimSpace(user.PhotoURL)
	if photoURL == "" {
		photoURL, _ = token.Claims["picture"].(string)
		photoURL = strings.TrimSpace(photoURL)
	}
	return ports.FirebaseIdentity{UID: token.UID, Email: email, Name: user.DisplayName, PhotoURL: photoURL, EmailVerified: verified && user.EmailVerified, Provider: token.Firebase.SignInProvider, AuthTime: time.Unix(token.AuthTime, 0)}, nil
}
func (p *Provider) ValidSession(ctx context.Context, uid string, created time.Time, email string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	u, err := p.auth.GetUser(ctx, uid)
	if auth.IsUserNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, errors.New("firebase session check unavailable")
	}
	return !u.Disabled && u.Email == email && created.Unix() > u.TokensValidAfterMillis/1000, nil
}
func (p *Provider) DeleteIdentity(ctx context.Context, uid string) error {
	err := p.auth.DeleteUser(ctx, uid)
	if auth.IsUserNotFound(err) {
		return nil
	}
	if err != nil {
		return errors.New("firebase deletion unavailable")
	}
	return nil
}
func (p *Provider) SendPush(ctx context.Context, token string) error {
	return p.SendPushUpdate(ctx, token, "Weevcrafts", "/account/notifications")
}

func (p *Provider) SendPushUpdate(ctx context.Context, token, title, linkURL string) error {
	if p.authEmulatorHost != "" {
		return errors.New("push delivery unavailable with the auth emulator")
	}
	if title == "" {
		title = "Weevcrafts"
	}
	if linkURL == "" || linkURL[0] != '/' {
		linkURL = "/account/notifications"
	}
	_, err := p.messaging.Send(ctx, &messaging.Message{
		Token: token,
		Data: map[string]string{
			"title": title,
			"body":  "Open Weevcrafts to view your latest order update.",
			"url":   linkURL,
		},
		Webpush: &messaging.WebpushConfig{Headers: map[string]string{"TTL": "300"}},
	})
	if messaging.IsUnregistered(err) {
		return ports.ErrCredentialsNotFound
	}
	if err != nil {
		return errors.New("push delivery unavailable")
	}
	return nil
}

// SendMobilePush dispatches an FCM notification formatted for native Android and iOS apps.
func (p *Provider) SendMobilePush(ctx context.Context, token, title, body, linkURL, kind string) error {
	if p.authEmulatorHost != "" {
		return errors.New("push delivery unavailable with the auth emulator")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "WeevCrafts"
	}
	if len(title) > 120 {
		title = title[:120]
	}
	body = strings.TrimSpace(body)
	if body == "" {
		body = "Open WeevCrafts to view your latest update."
	}
	if len(body) > 240 {
		body = body[:240]
	}
	if linkURL == "" || linkURL[0] != '/' || strings.HasPrefix(linkURL, "//") || strings.ContainsAny(linkURL, "\\\r\n") {
		linkURL = "/notifications"
	}
	kind = strings.TrimSpace(kind)
	if kind == "" {
		kind = "order"
	}
	_, err := p.messaging.Send(ctx, &messaging.Message{
		Token: token,
		Notification: &messaging.Notification{
			Title: title,
			Body:  body,
		},
		Data: map[string]string{
			"title": title,
			"body":  body,
			"url":   linkURL,
			"kind":  kind,
		},
		Android: &messaging.AndroidConfig{
			Priority: "high",
			Notification: &messaging.AndroidNotification{
				ChannelID: "weevcrafts_updates",
				Sound:     "default",
			},
		},
		APNS: &messaging.APNSConfig{
			Payload: &messaging.APNSPayload{
				Aps: &messaging.Aps{
					Sound: "default",
				},
			},
		},
	})
	if messaging.IsUnregistered(err) {
		return ports.ErrCredentialsNotFound
	}
	if err != nil {
		return errors.New("push delivery unavailable")
	}
	return nil
}

func hasPasswordProvider(user *auth.UserRecord) bool {
	for _, provider := range user.ProviderUserInfo {
		if provider.ProviderID == "password" {
			return true
		}
	}
	return false
}

func (p *Provider) UnfinishedPasswordIdentity(ctx context.Context, email string) (ports.FirebaseIdentity, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	user, err := p.auth.GetUserByEmail(ctx, email)
	if auth.IsUserNotFound(err) {
		return ports.FirebaseIdentity{}, ports.ErrCredentialsNotFound
	}
	if err != nil {
		return ports.FirebaseIdentity{}, errors.New("firebase recovery lookup unavailable")
	}
	if user.Disabled || user.Email != email || !hasPasswordProvider(user) {
		return ports.FirebaseIdentity{}, ports.ErrCredentialsNotFound
	}
	return ports.FirebaseIdentity{UID: user.UID, Email: user.Email, Name: user.DisplayName}, nil
}

func (p *Provider) emailAction(ctx context.Context, proof ports.FirebaseIdentity, returnURL string, verification bool) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	user, err := p.auth.GetUser(ctx, proof.UID)
	if auth.IsUserNotFound(err) {
		return "", ports.ErrCredentialsNotFound
	}
	if err != nil || user.Disabled || user.Email != proof.Email {
		return "", errors.New("email action unavailable")
	}
	if !verification && !hasPasswordProvider(user) {
		return "", ports.ErrFirebaseGoogleOnly
	}
	settings := &auth.ActionCodeSettings{URL: returnURL}
	var link string
	if verification {
		link, err = p.auth.EmailVerificationLinkWithSettings(ctx, proof.Email, settings)
	} else {
		link, err = p.auth.PasswordResetLinkWithSettings(ctx, proof.Email, settings)
	}
	if err != nil {
		return "", errors.New("email action unavailable")
	}
	return link, nil
}
func (p *Provider) PasswordResetLink(ctx context.Context, proof ports.FirebaseIdentity, returnURL string) (string, error) {
	return p.emailAction(ctx, proof, returnURL, false)
}
func (p *Provider) EmailVerificationLink(ctx context.Context, proof ports.FirebaseIdentity, returnURL string) (string, error) {
	return p.emailAction(ctx, proof, returnURL, true)
}
