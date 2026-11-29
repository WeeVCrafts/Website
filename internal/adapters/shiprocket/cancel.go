package shiprocket

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/wecratfs/commerce/internal/ports"
)

func (g *Gateway) Cancel(ctx context.Context, s ports.Shipment) error {
	var response json.RawMessage
	if s.AWB != "" {
		if err := g.call(ctx, http.MethodPost, "/orders/cancel/shipment/awbs", map[string][]string{"awbs": {s.AWB}}, &response); err != nil {
			return err
		}
		// Shiprocket's AWB cancellation often detaches/cancels only the AWB while
		// leaving the parent order active. Check live status and cancel the order
		// ID when it remains in a pre-pickup state.
		if s.ProviderOrderID > 0 {
			fresh, err := g.Status(ctx, s)
			if err == nil && !ports.ShipmentCancelled(fresh.ProviderStatus) && ports.ShippingPrePickup(fresh.ProviderStatus) {
				return g.call(ctx, http.MethodPost, "/orders/cancel", map[string][]int64{"ids": {s.ProviderOrderID}}, &response)
			}
		}
		return nil
	}
	if s.ProviderOrderID <= 0 {
		return ports.ErrShippingInput
	}
	return g.call(ctx, http.MethodPost, "/orders/cancel", map[string][]int64{"ids": {s.ProviderOrderID}}, &response)
}
