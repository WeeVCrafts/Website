// Package localpayout is a deterministic payout substitute for local QA. It
// validates the same provider-neutral request used by a live bank/UPI adapter,
// but never contacts a bank, UPI switch or external service.
package localpayout

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/wecratfs/commerce/internal/ports"
)

var (
	ifscPattern = regexp.MustCompile(`^[A-Z]{4}0[A-Z0-9]{6}$`)
	upiPattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{2,}@[A-Za-z]{2,}$`)
)

type Gateway struct{}

func NewGateway() *Gateway { return &Gateway{} }

func (g *Gateway) SendPayout(_ context.Context, request ports.PayoutRequest) (ports.PayoutResult, error) {
	if g == nil {
		return ports.PayoutResult{}, errors.New("local payout gateway is unavailable")
	}
	if err := validate(request); err != nil {
		return ports.PayoutResult{}, err
	}
	// The reference is the idempotency key. A real adapter must send it to the
	// provider's idempotency field and recover with LookupPayout after timeout.
	return ports.PayoutResult{
		ProviderTransferID: "local_transfer_" + request.Reference,
		Reference:          request.Reference,
		Status:             "processed",
		AmountCents:        request.AmountCents,
		Currency:           request.Currency,
	}, nil
}

func (g *Gateway) LookupPayout(_ context.Context, reference string) (ports.PayoutResult, error) {
	if g == nil || strings.TrimSpace(reference) == "" {
		return ports.PayoutResult{}, errors.New("payout reference is required")
	}
	return ports.PayoutResult{
		ProviderTransferID: "local_transfer_" + strings.TrimSpace(reference),
		Reference:          strings.TrimSpace(reference),
		Status:             "processed",
	}, nil
}

func validate(request ports.PayoutRequest) error {
	if strings.TrimSpace(request.Reference) == "" || request.AmountCents <= 0 || strings.ToUpper(request.Currency) != "INR" {
		return errors.New("payout reference, positive INR amount and currency are required")
	}
	if strings.TrimSpace(request.ProviderRecipient) == "" {
		return errors.New("verified provider recipient is required")
	}
	switch strings.ToLower(strings.TrimSpace(request.Method)) {
	case "bank":
		if !ifscPattern.MatchString(strings.ToUpper(strings.TrimSpace(request.IFSC))) || len(strings.TrimSpace(request.AccountLast4)) != 4 {
			return errors.New("verified bank IFSC and account suffix are required")
		}
	case "upi":
		if !upiPattern.MatchString(strings.TrimSpace(request.UPIID)) {
			return errors.New("verified UPI ID is required")
		}
	default:
		return fmt.Errorf("unsupported payout method %q", request.Method)
	}
	return nil
}

var _ ports.PayoutGateway = (*Gateway)(nil)
