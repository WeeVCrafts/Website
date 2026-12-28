// Package razorpayx contains the RazorpayX Payouts API adapter. It is kept
// separate from the customer-payment adapter because payouts require a
// RazorpayX account, a debit account and pre-onboarded fund accounts.
package razorpayx

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/ports"
)

const defaultBaseURL = "https://api.razorpay.com"

// Gateway implements the provider-neutral payout boundary using RazorpayX.
// providerRecipient is the RazorpayX fund_account_id stored after recipient
// onboarding and verification; raw bank credentials never leave the account
// onboarding flow.
type Gateway struct {
	keyID         string
	keySecret     string
	accountNumber string
	baseURL       string
	bankMode      string
	webhookSecret string
	client        *http.Client
}

func NewGateway(keyID, keySecret, accountNumber, baseURL, bankMode string) *Gateway {
	return newGateway(keyID, keySecret, accountNumber, baseURL, bankMode, "")
}

// NewGatewayWithWebhookSecret configures the same payout gateway for signed
// RazorpayX payout lifecycle callbacks. The secret is independent from the
// customer-payment webhook secret.
func NewGatewayWithWebhookSecret(keyID, keySecret, accountNumber, baseURL, bankMode, webhookSecret string) *Gateway {
	return newGateway(keyID, keySecret, accountNumber, baseURL, bankMode, webhookSecret)
}

func newGateway(keyID, keySecret, accountNumber, baseURL, bankMode, webhookSecret string) *Gateway {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultBaseURL
	}
	bankMode = strings.ToUpper(strings.TrimSpace(bankMode))
	if bankMode == "" {
		bankMode = "NEFT"
	}
	return &Gateway{
		keyID:         strings.TrimSpace(keyID),
		keySecret:     strings.TrimSpace(keySecret),
		accountNumber: strings.TrimSpace(accountNumber),
		baseURL:       strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		bankMode:      bankMode,
		webhookSecret: strings.TrimSpace(webhookSecret),
		client:        &http.Client{Timeout: 15 * time.Second},
	}
}

func (g *Gateway) SendPayout(ctx context.Context, request ports.PayoutRequest) (ports.PayoutResult, error) {
	if err := g.validate(request); err != nil {
		return ports.PayoutResult{}, err
	}
	mode := "UPI"
	if strings.EqualFold(request.Method, "bank") {
		mode = g.bankMode
	}
	body, err := json.Marshal(map[string]any{
		"account_number":       g.accountNumber,
		"fund_account_id":      strings.TrimSpace(request.ProviderRecipient),
		"amount":               request.AmountCents,
		"currency":             "INR",
		"mode":                 mode,
		"purpose":              "payout",
		"queue_if_low_balance": true,
		"reference_id":         strings.TrimSpace(request.Reference),
		"narration":            narration(request.Reference),
	})
	if err != nil {
		return ports.PayoutResult{}, err
	}
	var response payoutResponse
	if err := g.doJSON(ctx, http.MethodPost, "/v1/payouts", request.Reference, body, &response); err != nil {
		return ports.PayoutResult{}, err
	}
	return response.result(request.Reference)
}

// LookupPayout uses RazorpayX's reference_id filter after a timeout or a
// worker restart. An empty collection means no payout was accepted yet, so the
// dispatcher may safely issue the original idempotent create request.
func (g *Gateway) LookupPayout(ctx context.Context, reference string) (ports.PayoutResult, error) {
	if err := g.validateBase(); err != nil {
		return ports.PayoutResult{}, err
	}
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return ports.PayoutResult{}, errors.New("payout reference is required")
	}
	query := url.Values{}
	query.Set("account_number", g.accountNumber)
	query.Set("reference_id", reference)
	query.Set("count", "1")
	var response struct {
		Items []payoutResponse `json:"items"`
	}
	if err := g.doJSON(ctx, http.MethodGet, "/v1/payouts?"+query.Encode(), "", nil, &response); err != nil {
		return ports.PayoutResult{}, err
	}
	if len(response.Items) == 0 {
		return ports.PayoutResult{}, nil
	}
	return response.Items[0].result(reference)
}

// VerifyPayoutWebhook authenticates the raw body and translates the payout
// entity from a RazorpayX lifecycle event. The event header is preferred for
// deduplication; a body digest is a deterministic fallback for test tools or
// proxies that omit it.
func (g *Gateway) VerifyPayoutWebhook(_ context.Context, rawBody []byte, signature, eventID string) (ports.PayoutWebhook, error) {
	if g == nil || g.webhookSecret == "" || len(rawBody) == 0 || !verifySignature(g.webhookSecret, rawBody, signature) {
		return ports.PayoutWebhook{}, errors.New("RazorpayX payout webhook signature is invalid")
	}
	var envelope struct {
		Event   string `json:"event"`
		Payload struct {
			Payout struct {
				Entity struct {
					ID          string `json:"id"`
					Amount      int64  `json:"amount"`
					Currency    string `json:"currency"`
					Status      string `json:"status"`
					ReferenceID string `json:"reference_id"`
				} `json:"entity"`
			} `json:"payout"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(rawBody, &envelope); err != nil {
		return ports.PayoutWebhook{}, errors.New("RazorpayX payout webhook JSON is invalid")
	}
	eventType := strings.TrimSpace(envelope.Event)
	if !supportedPayoutWebhook(eventType) {
		return ports.PayoutWebhook{}, fmt.Errorf("unsupported RazorpayX payout webhook %q", eventType)
	}
	entity := envelope.Payload.Payout.Entity
	if entity.ID == "" || entity.Amount <= 0 || !strings.EqualFold(entity.Currency, "INR") || entity.ReferenceID == "" {
		return ports.PayoutWebhook{}, errors.New("RazorpayX payout webhook entity is incomplete")
	}
	status, err := normalizeWebhookStatus(entity.Status, eventType)
	if err != nil {
		return ports.PayoutWebhook{}, err
	}
	if strings.TrimSpace(eventID) == "" {
		digest := sha256.Sum256(rawBody)
		eventID = "razorpayx_" + hex.EncodeToString(digest[:])
	}
	return ports.PayoutWebhook{
		EventID:            strings.TrimSpace(eventID),
		EventType:          eventType,
		ProviderTransferID: entity.ID,
		Reference:          entity.ReferenceID,
		Status:             status,
		AmountCents:        entity.Amount,
		Currency:           "INR",
	}, nil
}

func verifySignature(secret string, rawBody []byte, signature string) bool {
	signature = strings.TrimSpace(signature)
	if signature == "" {
		return false
	}
	digest := hmac.New(sha256.New, []byte(secret))
	_, _ = digest.Write(rawBody)
	want, err := hex.DecodeString(signature)
	return err == nil && hmac.Equal(digest.Sum(nil), want)
}

func supportedPayoutWebhook(event string) bool {
	switch event {
	case "payout.pending", "payout.rejected", "payout.queued", "payout.initiated", "payout.processed", "payout.failed", "payout.reversed", "payout.updated":
		return true
	default:
		return false
	}
}

func normalizeWebhookStatus(status, event string) (string, error) {
	if strings.TrimSpace(status) != "" {
		return normalizeStatus(status)
	}
	switch strings.TrimPrefix(event, "payout.") {
	case "pending", "queued", "initiated", "updated":
		return "pending", nil
	case "processed":
		return "processed", nil
	case "rejected", "failed", "reversed":
		return "failed", nil
	default:
		return "", fmt.Errorf("unsupported RazorpayX payout webhook status %q", event)
	}
}

type payoutResponse struct {
	ID          string `json:"id"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Status      string `json:"status"`
	ReferenceID string `json:"reference_id"`
}

func (p payoutResponse) result(reference string) (ports.PayoutResult, error) {
	if p.ID == "" || p.Amount <= 0 || !strings.EqualFold(p.Currency, "INR") {
		return ports.PayoutResult{}, errors.New("razorpayx returned an incomplete payout")
	}
	if p.ReferenceID != "" && p.ReferenceID != reference {
		return ports.PayoutResult{}, errors.New("razorpayx returned a mismatched payout reference")
	}
	status, err := normalizeStatus(p.Status)
	if err != nil {
		return ports.PayoutResult{}, err
	}
	return ports.PayoutResult{
		ProviderTransferID: p.ID,
		Reference:          reference,
		Status:             status,
		AmountCents:        p.Amount,
		Currency:           "INR",
	}, nil
}

func normalizeStatus(status string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "processed":
		return "processed", nil
	case "queued", "pending", "processing":
		return "pending", nil
	case "failed", "reversed", "cancelled", "rejected":
		return "failed", nil
	default:
		return "", fmt.Errorf("razorpayx returned unsupported payout status %q", status)
	}
}

func narration(reference string) string {
	value := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == ' ' {
			return r
		}
		return ' '
	}, strings.TrimSpace(reference))
	value = strings.Join(strings.Fields(value), " ")
	if value == "" {
		value = "WeevCrafts Payout"
	}
	if len(value) > 30 {
		value = value[:30]
	}
	return value
}

func (g *Gateway) validate(request ports.PayoutRequest) error {
	if err := g.validateBase(); err != nil {
		return err
	}
	if strings.TrimSpace(request.Reference) == "" || len([]rune(request.Reference)) > 40 {
		return errors.New("payout reference is required and must be at most 40 characters")
	}
	if request.AmountCents < 100 || strings.ToUpper(strings.TrimSpace(request.Currency)) != "INR" {
		return errors.New("payout must be at least 100 paise and use INR")
	}
	if strings.TrimSpace(request.ProviderRecipient) == "" {
		return errors.New("verified RazorpayX fund account is required")
	}
	switch strings.ToLower(strings.TrimSpace(request.Method)) {
	case "upi":
		if g.bankMode != "NEFT" && g.bankMode != "IMPS" && g.bankMode != "RTGS" {
			return errors.New("RazorpayX bank payout mode must be NEFT, IMPS or RTGS")
		}
	case "bank":
		if g.bankMode != "NEFT" && g.bankMode != "IMPS" && g.bankMode != "RTGS" {
			return errors.New("RazorpayX bank payout mode must be NEFT, IMPS or RTGS")
		}
	default:
		return fmt.Errorf("unsupported payout method %q", request.Method)
	}
	return nil
}

func (g *Gateway) validateBase() error {
	if g == nil || g.keyID == "" || g.keySecret == "" || g.accountNumber == "" {
		return errors.New("RazorpayX payout credentials and debit account are not configured")
	}
	return nil
}

func (g *Gateway) doJSON(ctx context.Context, method, path, idempotency string, body []byte, destination any) error {
	if err := g.validateBase(); err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.SetBasicAuth(g.keyID, g.keySecret)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotency != "" {
		req.Header.Set("X-Payout-Idempotency", idempotency)
	}
	response, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	limited := io.LimitReader(response.Body, 1<<20)
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message, _ := io.ReadAll(limited)
		return fmt.Errorf("razorpayx returned status %d: %s", response.StatusCode, strings.TrimSpace(string(message)))
	}
	if destination == nil {
		return nil
	}
	return json.NewDecoder(limited).Decode(destination)
}

var _ ports.PayoutGateway = (*Gateway)(nil)
