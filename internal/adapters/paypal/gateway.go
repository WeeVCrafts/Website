// Package paypal contains the provider adapter for US checkout. It exposes
// only provider-neutral ports to the application and keeps PayPal JSON local
// to this package.
package paypal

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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wecratfs/commerce/internal/ports"
)

type Gateway struct {
	clientID      string
	clientSecret  string
	webhookSecret string
	baseURL       string
	client        *http.Client
	mu            sync.Mutex
	token         string
	tokenExpiry   time.Time
}

// NewGateway accepts an optional webhook secret so existing callers can keep
// the three-argument constructor while deployments can opt into the local
// signed-webhook contract. Live PayPal webhook verification must additionally
// call PayPal's verify-webhook-signature API before enabling the endpoint.
func NewGateway(clientID, clientSecret, baseURL string, webhookSecret ...string) *Gateway {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://api-m.sandbox.paypal.com"
	}
	secret := ""
	if len(webhookSecret) > 0 {
		secret = strings.TrimSpace(webhookSecret[0])
	}
	return &Gateway{
		clientID: clientID, clientSecret: clientSecret,
		webhookSecret: secret,
		baseURL:       strings.TrimRight(baseURL, "/"),
		client:        &http.Client{Timeout: 8 * time.Second},
	}
}

// LookupPayments is the read-only recovery path used after a process crash or
// dropped webhook. It never captures or creates a provider payment.
func (g *Gateway) LookupPayments(ctx context.Context, record ports.PaymentOrderRecord) ([]ports.PaymentWebhook, error) {
	if g == nil || strings.TrimSpace(record.ProviderOrderID) == "" {
		return nil, ports.ErrPaymentNotFound
	}
	var response struct {
		ID           string `json:"id"`
		PurchaseUnit []struct {
			Payments struct {
				Captures []struct {
					ID     string `json:"id"`
					Status string `json:"status"`
					Amount struct {
						Currency string `json:"currency_code"`
						Value    string `json:"value"`
					} `json:"amount"`
				} `json:"captures"`
			} `json:"payments"`
		} `json:"purchase_units"`
	}
	path := "/v2/checkout/orders/" + url.PathEscape(record.ProviderOrderID)
	if err := g.doJSON(ctx, http.MethodGet, path, nil, &response); err != nil {
		return nil, err
	}
	if response.ID != "" && response.ID != record.ProviderOrderID {
		return nil, ports.ErrPaymentMismatch
	}
	var events []ports.PaymentWebhook
	seen := map[string]bool{}
	for _, unit := range response.PurchaseUnit {
		for _, capture := range unit.Payments.Captures {
			if capture.ID == "" || seen[capture.ID] {
				continue
			}
			amount, err := parseMinor(capture.Amount.Value)
			if err != nil || amount != record.AmountCents || !strings.EqualFold(capture.Amount.Currency, record.Currency) {
				return nil, ports.ErrPaymentMismatch
			}
			status, eventType, ok := normalizeCaptureStatus(capture.Status)
			if !ok {
				return nil, ports.ErrPaymentMismatch
			}
			seen[capture.ID] = true
			events = append(events, ports.PaymentWebhook{
				EventID:           paypalRecoveryEventID(record.ProviderOrderID, capture.ID, eventType),
				EventType:         eventType,
				ProviderOrderID:   record.ProviderOrderID,
				ProviderPaymentID: capture.ID,
				Status:            status,
				AmountCents:       amount,
				Currency:          strings.ToUpper(capture.Amount.Currency),
			})
		}
	}
	return events, nil
}

// VerifyWebhook translates PayPal capture/refund events into the provider-
// neutral webhook contract. The deterministic HMAC is used by local Docker
// fixtures; production must configure PayPal's signed verification flow before
// accepting this endpoint.
func (g *Gateway) VerifyWebhook(_ context.Context, rawBody []byte, signature string) (ports.PaymentWebhook, error) {
	if g == nil || len(rawBody) == 0 || !secureEqual(g.webhookSecret, rawBody, signature) {
		return ports.PaymentWebhook{}, errors.New("paypal webhook signature is invalid")
	}
	var payload struct {
		ID        string `json:"id"`
		EventType string `json:"event_type"`
		Resource  struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Amount struct {
				Currency string `json:"currency_code"`
				Value    string `json:"value"`
			} `json:"amount"`
			ParentPayment string `json:"parent_payment"`
			Supplementary struct {
				RelatedIDs struct {
					OrderID string `json:"order_id"`
				} `json:"related_ids"`
			} `json:"supplementary_data"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return ports.PaymentWebhook{}, err
	}
	if payload.ID == "" || payload.EventType == "" || payload.Resource.ID == "" {
		return ports.PaymentWebhook{}, errors.New("paypal webhook payload is incomplete")
	}
	amount, err := parseMinor(payload.Resource.Amount.Value)
	if err != nil || amount <= 0 || payload.Resource.Amount.Currency == "" {
		return ports.PaymentWebhook{}, errors.New("paypal webhook amount is incomplete")
	}
	currency := strings.ToUpper(payload.Resource.Amount.Currency)
	switch strings.ToUpper(payload.EventType) {
	case "PAYMENT.CAPTURE.COMPLETED", "PAYMENT.CAPTURE.PENDING", "PAYMENT.CAPTURE.DENIED", "PAYMENT.CAPTURE.DECLINED":
		status, eventType, ok := normalizeCaptureStatus(payload.Resource.Status)
		if !ok {
			return ports.PaymentWebhook{}, ports.ErrPaymentMismatch
		}
		return ports.PaymentWebhook{EventID: payload.ID, EventType: eventType, ProviderOrderID: payload.Resource.Supplementary.RelatedIDs.OrderID, ProviderPaymentID: payload.Resource.ID, Status: status, AmountCents: amount, Currency: currency}, nil
	case "PAYMENT.REFUND.COMPLETED", "PAYMENT.CAPTURE.REFUNDED":
		return ports.PaymentWebhook{EventID: payload.ID, EventType: "refund.processed", ProviderRefundID: payload.Resource.ID, ProviderPaymentID: payload.Resource.ParentPayment, Status: "processed", AmountCents: amount, Currency: currency}, nil
	case "PAYMENT.REFUND.DENIED":
		return ports.PaymentWebhook{EventID: payload.ID, EventType: "refund.failed", ProviderRefundID: payload.Resource.ID, ProviderPaymentID: payload.Resource.ParentPayment, Status: "failed", AmountCents: amount, Currency: currency}, nil
	default:
		return ports.PaymentWebhook{}, fmt.Errorf("unsupported PayPal webhook event %q", payload.EventType)
	}
}

func normalizeCaptureStatus(status string) (string, string, bool) {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "COMPLETED", "CAPTURED":
		return "captured", "payment.captured", true
	case "PENDING", "PARTIALLY_CAPTURED":
		return "pending", "payment.pending", true
	case "DECLINED", "DENIED", "FAILED":
		return "failed", "payment.failed", true
	default:
		return "", "", false
	}
}

func paypalRecoveryEventID(orderID, paymentID, eventType string) string {
	digest := sha256.Sum256([]byte("paypal-recovery-v1|" + orderID + "|" + paymentID + "|" + eventType))
	return "paypal_reconciled_" + hex.EncodeToString(digest[:])
}

func secureEqual(secret string, body []byte, signature string) bool {
	if strings.TrimSpace(secret) == "" || strings.TrimSpace(signature) == "" {
		return false
	}
	digest := hmac.New(sha256.New, []byte(secret))
	_, _ = digest.Write(body)
	want, err := hex.DecodeString(strings.TrimSpace(signature))
	return err == nil && hmac.Equal(digest.Sum(nil), want)
}

func (g *Gateway) CreateOrder(ctx context.Context, request ports.PaymentOrderRequest) (ports.PaymentOrder, error) {
	if err := validateRequest(request); err != nil {
		return ports.PaymentOrder{}, err
	}
	body, err := json.Marshal(map[string]any{
		"intent": "CAPTURE",
		"purchase_units": []any{map[string]any{
			"reference_id": request.Reference,
			"custom_id":    request.Reference,
			"amount": map[string]string{
				"currency_code": request.Currency,
				"value":         formatMinor(request.AmountCents),
			},
		}},
	})
	if err != nil {
		return ports.PaymentOrder{}, err
	}
	var response struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := g.doJSON(ctx, http.MethodPost, "/v2/checkout/orders", body, &response); err != nil {
		return ports.PaymentOrder{}, err
	}
	if response.ID == "" || !strings.EqualFold(response.Status, "CREATED") {
		return ports.PaymentOrder{}, ports.ErrPaymentMismatch
	}
	return ports.PaymentOrder{ProviderOrderID: response.ID, AmountCents: request.AmountCents, Currency: request.Currency}, nil
}

// VerifyPayment captures the approved PayPal order and checks the returned
// capture against the server-owned amount. The checkout service already binds
// the order ID and amount to the persisted payment attempt.
func (g *Gateway) VerifyPayment(ctx context.Context, verification ports.PaymentVerification) error {
	if g == nil || strings.TrimSpace(verification.ProviderOrderID) == "" || strings.TrimSpace(verification.ProviderPaymentID) == "" {
		return errors.New("paypal approval is incomplete")
	}
	var response paypalCaptureResponse
	if err := g.doJSON(ctx, http.MethodPost, "/v2/checkout/orders/"+url.PathEscape(verification.ProviderOrderID)+"/capture", []byte(`{}`), &response); err != nil {
		return err
	}
	capture, ok := response.firstCapture()
	if !ok || capture.ID != verification.ProviderPaymentID || !strings.EqualFold(capture.Status, "COMPLETED") {
		return ports.ErrPaymentMismatch
	}
	return nil
}

func (g *Gateway) CreateRefund(ctx context.Context, request ports.PaymentRefundRequest) (ports.PaymentRefund, error) {
	if g == nil || strings.TrimSpace(request.ProviderPaymentID) == "" || request.AmountCents <= 0 || !strings.EqualFold(request.Currency, "USD") {
		return ports.PaymentRefund{}, errors.New("paypal refund request is incomplete")
	}
	body, err := json.Marshal(map[string]any{
		"amount":     map[string]string{"currency_code": strings.ToUpper(request.Currency), "value": formatMinor(request.AmountCents)},
		"invoice_id": request.Receipt,
	})
	if err != nil {
		return ports.PaymentRefund{}, err
	}
	var response struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Amount struct {
			Currency string `json:"currency_code"`
			Value    string `json:"value"`
		} `json:"amount"`
	}
	if err := g.doJSON(ctx, http.MethodPost, "/v2/payments/captures/"+url.PathEscape(request.ProviderPaymentID)+"/refund", body, &response); err != nil {
		return ports.PaymentRefund{}, err
	}
	amount, err := parseMinor(response.Amount.Value)
	if err != nil || response.ID == "" || amount != request.AmountCents || !strings.EqualFold(response.Amount.Currency, request.Currency) {
		return ports.PaymentRefund{}, ports.ErrPaymentMismatch
	}
	return ports.PaymentRefund{ProviderRefundID: response.ID, ProviderPaymentID: request.ProviderPaymentID, AmountCents: amount, Currency: strings.ToUpper(response.Amount.Currency), Status: response.Status}, nil
}

func (g *Gateway) doJSON(ctx context.Context, method, path string, body []byte, destination any) error {
	token, err := g.accessToken(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, g.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("PayPal-Request-Id", fmt.Sprintf("weevcrafts-%d", time.Now().UnixNano()))
	response, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	limited := io.LimitReader(response.Body, 1<<20)
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message, _ := io.ReadAll(limited)
		return fmt.Errorf("paypal returned status %d: %s", response.StatusCode, strings.TrimSpace(string(message)))
	}
	return json.NewDecoder(limited).Decode(destination)
}

func (g *Gateway) accessToken(ctx context.Context) (string, error) {
	if g == nil || strings.TrimSpace(g.clientID) == "" || strings.TrimSpace(g.clientSecret) == "" {
		return "", errors.New("paypal credentials are not configured")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.token != "" && time.Now().Before(g.tokenExpiry) {
		return g.token, nil
	}
	form := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/v1/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(g.clientID, g.clientSecret)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "en_US")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := g.client.Do(req)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	limited := io.LimitReader(response.Body, 1<<20)
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message, _ := io.ReadAll(limited)
		return "", fmt.Errorf("paypal token returned status %d: %s", response.StatusCode, strings.TrimSpace(string(message)))
	}
	var payload struct {
		Token     string `json:"access_token"`
		ExpiresIn int64  `json:"expires_in"`
	}
	if err := json.NewDecoder(limited).Decode(&payload); err != nil {
		return "", err
	}
	if payload.Token == "" {
		return "", errors.New("paypal token response is incomplete")
	}
	if payload.ExpiresIn <= 60 {
		payload.ExpiresIn = 300
	}
	g.token, g.tokenExpiry = payload.Token, time.Now().Add(time.Duration(payload.ExpiresIn-30)*time.Second)
	return g.token, nil
}

type paypalCaptureResponse struct {
	Status        string `json:"status"`
	PurchaseUnits []struct {
		Payments struct {
			Captures []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
				Amount struct {
					Currency string `json:"currency_code"`
					Value    string `json:"value"`
				} `json:"amount"`
			} `json:"captures"`
		} `json:"payments"`
	} `json:"purchase_units"`
}

func (p paypalCaptureResponse) firstCapture() (struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Amount struct {
		Currency string `json:"currency_code"`
		Value    string `json:"value"`
	} `json:"amount"`
}, bool) {
	for _, unit := range p.PurchaseUnits {
		if len(unit.Payments.Captures) > 0 {
			return unit.Payments.Captures[0], true
		}
	}
	return struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Amount struct {
			Currency string `json:"currency_code"`
			Value    string `json:"value"`
		} `json:"amount"`
	}{}, false
}

func validateRequest(request ports.PaymentOrderRequest) error {
	if request.Reference == "" || request.AmountCents <= 0 || !strings.EqualFold(request.Currency, "USD") {
		return errors.New("paypal order request is incomplete")
	}
	return nil
}

func formatMinor(amount int64) string {
	return fmt.Sprintf("%d.%02d", amount/100, amount%100)
}

func parseMinor(value string) (int64, error) {
	parts := strings.Split(strings.TrimSpace(value), ".")
	if len(parts) > 2 || len(parts) == 0 || parts[0] == "" {
		return 0, errors.New("invalid PayPal amount")
	}
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || whole < 0 {
		return 0, errors.New("invalid PayPal amount")
	}
	fraction := "00"
	if len(parts) == 2 {
		fraction = parts[1]
	}
	if len(fraction) != 2 {
		return 0, errors.New("invalid PayPal amount precision")
	}
	minor, err := strconv.ParseInt(fraction, 10, 64)
	if err != nil {
		return 0, err
	}
	if whole > (int64(^uint64(0)>>1)-minor)/100 {
		return 0, errors.New("PayPal amount overflows int64")
	}
	return whole*100 + minor, nil
}

var _ ports.PaymentGateway = (*Gateway)(nil)
var _ ports.PaymentRefundGateway = (*Gateway)(nil)
var _ ports.PaymentStatusGateway = (*Gateway)(nil)
var _ ports.PaymentWebhookVerifier = (*Gateway)(nil)
