package localpayout

import (
	"context"
	"testing"

	"github.com/wecratfs/commerce/internal/ports"
)

func TestGatewayProcessesVerifiedBankPayoutIdempotently(t *testing.T) {
	g := NewGateway()
	request := ports.PayoutRequest{
		Reference:         "SETTLE-42-20261227",
		AmountCents:       100000,
		Currency:          "INR",
		Method:            "bank",
		ProviderRecipient: "recipient_42",
		AccountHolder:     "A Maker",
		BankName:          "Test Bank",
		AccountLast4:      "1234",
		IFSC:              "ABCD0123456",
	}
	first, err := g.SendPayout(context.Background(), request)
	if err != nil || first.Status != "processed" || first.ProviderTransferID != "local_transfer_"+request.Reference {
		t.Fatalf("unexpected payout result: %#v, %v", first, err)
	}
	second, err := g.SendPayout(context.Background(), request)
	if err != nil || second.ProviderTransferID != first.ProviderTransferID {
		t.Fatalf("retry created a different transfer: %#v, %v", second, err)
	}
}

func TestGatewayValidatesUPIAndRejectsUnverifiedRecipient(t *testing.T) {
	g := NewGateway()
	if _, err := g.SendPayout(context.Background(), ports.PayoutRequest{
		Reference: "upi-1", AmountCents: 1, Currency: "INR", Method: "upi",
		ProviderRecipient: "recipient_1", UPIID: "maker@upi",
	}); err != nil {
		t.Fatalf("valid UPI rejected: %v", err)
	}
	if _, err := g.SendPayout(context.Background(), ports.PayoutRequest{
		Reference: "upi-2", AmountCents: 1, Currency: "INR", Method: "upi", UPIID: "maker@upi",
	}); err == nil {
		t.Fatal("payout without provider recipient was accepted")
	}
}
