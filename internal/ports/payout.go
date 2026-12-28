package ports

import "context"

// PayoutGateway is the provider-neutral boundary for seller disbursements.
// Provider SDK request/response types must stay inside an adapter. A payout
// request is idempotent by settlement reference; retrying it must never create
// a second transfer at the provider.
type PayoutGateway interface {
	SendPayout(context.Context, PayoutRequest) (PayoutResult, error)
	LookupPayout(context.Context, string) (PayoutResult, error)
}

type PayoutRequest struct {
	Reference         string
	AmountCents       int64
	Currency          string
	Method            string // bank | upi
	ProviderRecipient string
	AccountHolder     string
	BankName          string
	AccountLast4      string
	IFSC              string
	UPIID             string
}

type PayoutResult struct {
	ProviderTransferID string
	Reference          string
	Status             string // pending | processed | failed
	AmountCents        int64
	Currency           string
}

// PayoutWebhook is the provider-neutral status event used to reconcile an
// accepted payout after the provider has moved it through its lifecycle.
// Provider-specific JSON remains inside the adapter.
type PayoutWebhook struct {
	EventID            string
	EventType          string
	ProviderTransferID string
	Reference          string
	Status             string // pending | processed | failed
	AmountCents        int64
	Currency           string
}

type PayoutWebhookVerifier interface {
	VerifyPayoutWebhook(context.Context, []byte, string, string) (PayoutWebhook, error)
}

type PayoutWebhookRepository interface {
	ProcessPayoutWebhook(context.Context, PayoutWebhook, []byte) (bool, error)
}
