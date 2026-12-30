package payment

import (
	"context"
	"errors"
	"strings"

	"github.com/wecratfs/commerce/internal/ports"
)

// GatewayRouter keeps payment-provider selection outside checkout and refund
// business logic. Each order carries its server-selected provider, so a US
// PayPal adapter can coexist with India's existing Razorpay adapter without
// accepting a provider choice from the browser.
type GatewayRouter struct {
	orders  map[string]ports.PaymentGateway
	refunds map[string]ports.PaymentRefundGateway
}

func NewGatewayRouter(gateways map[string]ports.PaymentGateway, refunds map[string]ports.PaymentRefundGateway) *GatewayRouter {
	cleanOrders := make(map[string]ports.PaymentGateway, len(gateways))
	for name, gateway := range gateways {
		if gateway != nil {
			cleanOrders[strings.ToLower(strings.TrimSpace(name))] = gateway
		}
	}
	cleanRefunds := make(map[string]ports.PaymentRefundGateway, len(refunds))
	for name, gateway := range refunds {
		if gateway != nil {
			cleanRefunds[strings.ToLower(strings.TrimSpace(name))] = gateway
		}
	}
	return &GatewayRouter{orders: cleanOrders, refunds: cleanRefunds}
}

func (r *GatewayRouter) orderGateway(provider string) (ports.PaymentGateway, error) {
	if r == nil {
		return nil, errors.New("payment gateway router is unavailable")
	}
	gateway := r.orders[strings.ToLower(strings.TrimSpace(provider))]
	if gateway == nil {
		return nil, errors.New("payment provider is unavailable")
	}
	return gateway, nil
}

func (r *GatewayRouter) refundGateway(provider string) (ports.PaymentRefundGateway, error) {
	if r == nil {
		return nil, errors.New("refund gateway router is unavailable")
	}
	gateway := r.refunds[strings.ToLower(strings.TrimSpace(provider))]
	if gateway == nil {
		return nil, errors.New("refund provider is unavailable")
	}
	return gateway, nil
}

func (r *GatewayRouter) CreateOrder(ctx context.Context, request ports.PaymentOrderRequest) (ports.PaymentOrder, error) {
	gateway, err := r.orderGateway(request.Provider)
	if err != nil {
		return ports.PaymentOrder{}, err
	}
	return gateway.CreateOrder(ctx, request)
}

func (r *GatewayRouter) VerifyPayment(ctx context.Context, verification ports.PaymentVerification) error {
	gateway, err := r.orderGateway(verification.Provider)
	if err != nil {
		return err
	}
	return gateway.VerifyPayment(ctx, verification)
}

func (r *GatewayRouter) CreateRefund(ctx context.Context, request ports.PaymentRefundRequest) (ports.PaymentRefund, error) {
	gateway, err := r.refundGateway(request.Provider)
	if err != nil {
		return ports.PaymentRefund{}, err
	}
	return gateway.CreateRefund(ctx, request)
}

var _ ports.PaymentGateway = (*GatewayRouter)(nil)
var _ ports.PaymentRefundGateway = (*GatewayRouter)(nil)
