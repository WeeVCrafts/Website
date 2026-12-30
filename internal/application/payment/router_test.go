package payment

import (
	"context"
	"strings"
	"testing"

	"github.com/wecratfs/commerce/internal/ports"
)

type routedGateway struct{ provider string }

func (g routedGateway) CreateOrder(context.Context, ports.PaymentOrderRequest) (ports.PaymentOrder, error) {
	return ports.PaymentOrder{ProviderOrderID: g.provider + "-order", AmountCents: 100, Currency: "USD"}, nil
}
func (g routedGateway) VerifyPayment(context.Context, ports.PaymentVerification) error { return nil }

type routedRefundGateway struct{ provider string }

func (g routedRefundGateway) CreateRefund(context.Context, ports.PaymentRefundRequest) (ports.PaymentRefund, error) {
	return ports.PaymentRefund{ProviderRefundID: g.provider + "-refund", ProviderPaymentID: "pay", AmountCents: 100, Currency: "USD", Status: "processed"}, nil
}

func TestGatewayRouterUsesServerSelectedProvider(t *testing.T) {
	r := NewGatewayRouter(map[string]ports.PaymentGateway{"razorpay": routedGateway{"razorpay"}, "paypal": routedGateway{"paypal"}}, map[string]ports.PaymentRefundGateway{"paypal": routedRefundGateway{"paypal"}})
	order, err := r.CreateOrder(context.Background(), ports.PaymentOrderRequest{Provider: "PAYPAL", AmountCents: 100, Currency: "USD"})
	if err != nil || order.ProviderOrderID != "paypal-order" {
		t.Fatalf("paypal route: order=%+v err=%v", order, err)
	}
	if err := r.VerifyPayment(context.Background(), ports.PaymentVerification{Provider: "razorpay"}); err != nil {
		t.Fatalf("razorpay verification route: %v", err)
	}
	refund, err := r.CreateRefund(context.Background(), ports.PaymentRefundRequest{Provider: "paypal", AmountCents: 100, Currency: "USD"})
	if err != nil || refund.ProviderRefundID != "paypal-refund" {
		t.Fatalf("paypal refund route: refund=%+v err=%v", refund, err)
	}
	_, err = r.CreateOrder(context.Background(), ports.PaymentOrderRequest{Provider: "stripe", AmountCents: 100, Currency: "USD"})
	if err == nil || !strings.Contains(err.Error(), "payment provider is unavailable") {
		t.Fatalf("unknown provider result: %v", err)
	}
}
