package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

func (r *CommerceRepository) ListSellerOrders(ctx context.Context, userID int64) ([]domaincommerce.SellerOrder, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT o.id, s.id, o.order_number, o.status, COALESCE(sf.status, 'pending'), o.currency,
		       COALESCE(sf.carrier, ''), COALESCE(sf.tracking_number, ''), COALESCE(sf.last_note, ''), COALESCE(sf.revision, 0),
		       o.created_at, oi.name, oi.sku, oi.quantity, oi.unit_price_cents, oi.line_total_cents
		FROM orders o
		JOIN order_product_display oi ON oi.order_id = o.id
		JOIN sellers s ON s.id = oi.seller_id AND s.status = 'active'
		LEFT JOIN seller_fulfillments sf ON sf.order_id = o.id AND sf.seller_id = s.id
		WHERE o.status IN ('paid', 'processing', 'shipped', 'delivered')
		  AND NOT o.payment_review_required
		  AND marketplace_order_funded(o.id)
		  AND (s.owner_user_id = $1 )
		ORDER BY o.created_at DESC, o.id DESC, s.id, oi.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type orderKey struct{ orderID, sellerID int64 }
	orders := make([]domaincommerce.SellerOrder, 0)
	indexes := make(map[orderKey]int)
	for rows.Next() {
		var order domaincommerce.SellerOrder
		var item domaincommerce.SellerOrderItem
		if err := rows.Scan(&order.ID, &order.SellerID, &order.OrderNumber, &order.OverallStatus, &order.FulfillmentStatus, &order.Currency, &order.Carrier, &order.TrackingNumber, &order.LastNote, &order.FulfillmentRevision, &order.CreatedAt, &item.ProductName, &item.SKU, &item.Quantity, &item.UnitPriceCents, &item.LineTotalCents); err != nil {
			return nil, err
		}
		key := orderKey{orderID: order.ID, sellerID: order.SellerID}
		index, ok := indexes[key]
		if !ok {
			order.Items = make([]domaincommerce.SellerOrderItem, 0, 2)
			orders = append(orders, order)
			index = len(orders) - 1
			indexes[key] = index
		}
		orders[index].Items = append(orders[index].Items, item)
		orders[index].SellerSubtotalCents += item.LineTotalCents
	}
	return orders, rows.Err()
}

func (r *CommerceRepository) LookupSellerDispatchContact(ctx context.Context, sellerID int64, orderNumber string) (ports.SellerDispatchContact, error) {
	var contact ports.SellerDispatchContact
	err := r.pool.QueryRow(ctx, `SELECT u.email,u.display_name FROM orders o JOIN users u ON u.id=o.user_id WHERE o.order_number=$1 AND EXISTS(SELECT 1 FROM order_items oi JOIN product_variants v ON v.id=oi.variant_id JOIN products p ON p.id=v.product_id WHERE oi.order_id=o.id AND oi.seller_id=$2)`, orderNumber, sellerID).Scan(&contact.Email, &contact.DisplayName)
	return contact, err
}

func (r *CommerceRepository) UpdateSellerFulfillment(ctx context.Context, userID, sellerID int64, orderNumber, status, carrier, trackingNumber, note string) error {
	return r.UpdateSellerFulfillmentWithRevision(ctx, userID, sellerID, orderNumber, status, carrier, trackingNumber, note, -1)
}

func (r *CommerceRepository) UpdateSellerFulfillmentWithRevision(ctx context.Context, userID, sellerID int64, orderNumber, status, carrier, trackingNumber, note string, expectedRevision int64) error {
	return r.updateSellerFulfillment(ctx, userID, sellerID, orderNumber, status, carrier, trackingNumber, note, expectedRevision, "")
}

func (r *CommerceRepository) updateSellerFulfillment(ctx context.Context, userID, sellerID int64, orderNumber, status, carrier, trackingNumber, note string, expectedRevision int64, shippingEnvironment string) error {
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		var orderID int64
		var currentStatus, overallStatus, paymentStatus string
		var paymentReview, modern bool
		var revision int64
		err := tx.QueryRow(transactionContext, `
			SELECT o.id, COALESCE(sf.status, 'pending'), o.status, COALESCE(sf.revision, 0),o.payment_review_required,o.workflow_version=2
			FROM orders o
			JOIN sellers s ON s.id = $2 AND s.status = 'active'
			LEFT JOIN seller_fulfillments sf ON sf.order_id = o.id AND sf.seller_id = s.id
			WHERE o.order_number = $1 AND s.id = $2
			  AND EXISTS (
				SELECT 1 FROM order_items oi
				JOIN product_variants pv ON pv.id = oi.variant_id
				JOIN products p ON p.id = pv.product_id
				WHERE oi.order_id = o.id AND oi.seller_id = s.id
			  )
			  AND (s.owner_user_id = $3 )
			FOR UPDATE OF o`, orderNumber, sellerID, userID).Scan(&orderID, &currentStatus, &overallStatus, &revision, &paymentReview, &modern)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrOrderNotFound
		}
		if err != nil {
			return err
		}
		if shippingEnvironment == "" && modern {
			return ports.ErrInvalidState
		}
		// Read payment after obtaining the same order lock used by capture and refund.
		if err := tx.QueryRow(transactionContext, `SELECT COALESCE((SELECT status FROM payment_attempts WHERE order_id=$1 ORDER BY id DESC LIMIT 1),'')`, orderID).Scan(&paymentStatus); err != nil {
			return err
		}
		if !domaincommerce.PrepaidOrderConfirmed(overallStatus, paymentStatus, paymentReview) {
			return ports.ErrInvalidState
		}
		var existingCarrier, existingTracking, existingNote string
		if lockErr := tx.QueryRow(transactionContext, `SELECT status,revision,COALESCE(carrier,''),COALESCE(tracking_number,''),COALESCE(last_note,'') FROM seller_fulfillments WHERE seller_id=$1 AND order_id=$2 FOR UPDATE`, sellerID, orderID).Scan(&currentStatus, &revision, &existingCarrier, &existingTracking, &existingNote); lockErr != nil && !errors.Is(lockErr, pgx.ErrNoRows) {
			return lockErr
		}
		if shippingEnvironment != "" {
			var active bool
			if err := tx.QueryRow(transactionContext, `SELECT EXISTS(SELECT 1 FROM shiprocket_shipments WHERE order_id=$1 AND seller_id=$2 AND environment=$3 AND provider_shipment_id IS NOT NULL AND provider_status NOT IN ('CANCELLED','CANCELED'))`, orderID, sellerID, shippingEnvironment).Scan(&active); err != nil {
				return err
			}
			if !active {
				return ports.ErrInvalidState
			}
			current, _ := domaincommerce.ParseFulfillmentStage(currentStatus)
			target, _ := domaincommerce.ParseFulfillmentStage(status)
			if current.Index() >= target.Index() {
				return nil
			}
			if current.Index() < domaincommerce.FulfillmentPacking.Index() {
				return ports.ErrInvalidState
			}
			status = string(current.Next())
			note = existingNote
		} else if target, ok := domaincommerce.ParseFulfillmentStage(status); ok && target.Index() >= domaincommerce.FulfillmentShipped.Index() {
			var managed bool
			if err := tx.QueryRow(transactionContext, `SELECT EXISTS(SELECT 1 FROM shiprocket_shipments WHERE order_id=$1 AND seller_id=$2 AND environment='live'
    AND (provider_status NOT IN ('CANCELLED','CANCELED') OR NOT EXISTS (
       SELECT 1 FROM delivery_exceptions e WHERE e.order_id=$1 AND e.seller_id=$2 AND e.environment='live' AND e.kind='cancelled_parcel' AND e.resolved_at IS NOT NULL)))`, orderID, sellerID).Scan(&managed); err != nil {
				return err
			}
			if !managed && r.delivery != nil && r.delivery.environment == "live" {
				if err := tx.QueryRow(transactionContext, `SELECT EXISTS(SELECT 1 FROM order_delivery_decisions d WHERE d.order_id=$1 AND d.seller_id=$2 AND d.decision='shiprocket' AND NOT EXISTS(SELECT 1 FROM delivery_exceptions e WHERE e.order_id=d.order_id AND e.seller_id=d.seller_id AND e.environment='live' AND e.kind='cancelled_parcel' AND e.resolved_at IS NOT NULL))`, orderID, sellerID).Scan(&managed); err != nil {
					return err
				}
			}
			if managed {
				return ports.ErrInvalidState
			}
		}
		// A replay of an identical committed save succeeds even with the original
		// revision, without repeating history, notifications or shipping email.
		if currentStatus == status && revision > 0 && existingCarrier == carrier && existingTracking == trackingNumber && existingNote == note {
			return nil
		}
		if expectedRevision >= 0 && revision != expectedRevision {
			return ports.ErrFulfillmentConflict
		}
		currentStage, currentOK := domaincommerce.ParseFulfillmentStage(currentStatus)
		nextStage, nextOK := domaincommerce.ParseFulfillmentStage(status)
		if !currentOK || !nextOK || !currentStage.CanAdvanceTo(nextStage) {
			return ports.ErrInvalidState
		}
		if _, err := tx.Exec(transactionContext, `
			INSERT INTO seller_fulfillments (seller_id, order_id, status, carrier, tracking_number, last_note, updated_by, revision)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 1)
			ON CONFLICT (seller_id, order_id) DO UPDATE SET status = EXCLUDED.status, carrier = EXCLUDED.carrier, tracking_number = EXCLUDED.tracking_number, last_note = EXCLUDED.last_note, updated_by = EXCLUDED.updated_by, revision = seller_fulfillments.revision + 1, updated_at = NOW()`, sellerID, orderID, status, carrier, trackingNumber, note, userID); err != nil {
			return err
		}
		// Keep the customer-facing order lifecycle in sync with seller fulfilment.
		// An order may contain products from multiple sellers, so only promote it
		// to shipped or delivered when every seller's fulfilment has reached that
		// stage.
		var aggregatedStatus string
		if err := tx.QueryRow(transactionContext, `
			UPDATE orders o
			SET status = CASE
				WHEN NOT EXISTS (
					SELECT 1
					FROM order_items oi
					JOIN product_variants pv ON pv.id = oi.variant_id
					JOIN products p ON p.id = pv.product_id
					WHERE oi.order_id = o.id
					  AND NOT EXISTS (
						SELECT 1 FROM seller_fulfillments sf
						WHERE sf.order_id = o.id AND sf.seller_id = oi.seller_id AND sf.status = 'delivered'
					  )
				) THEN 'delivered'
				WHEN NOT EXISTS (
					SELECT 1
					FROM order_items oi
					JOIN product_variants pv ON pv.id = oi.variant_id
					JOIN products p ON p.id = pv.product_id
					WHERE oi.order_id = o.id
					  AND NOT EXISTS (
						SELECT 1 FROM seller_fulfillments sf
						WHERE sf.order_id = o.id AND sf.seller_id = oi.seller_id AND sf.status IN ('shipped', 'out_for_delivery', 'delivered')
					  )
				) THEN 'shipped'
				WHEN EXISTS (
					SELECT 1
					FROM seller_fulfillments sf
					WHERE sf.order_id = o.id AND sf.status IN ('processing', 'packing', 'shipped', 'out_for_delivery', 'delivered')
				) THEN 'processing'
				ELSE o.status
			END
			WHERE o.id = $1
			RETURNING o.status`, orderID).Scan(&aggregatedStatus); err != nil {
			return err
		}
		if aggregatedStatus != overallStatus {
			if _, err := tx.Exec(transactionContext, `INSERT INTO order_status_history (order_id, from_status, to_status, actor_id, reason) VALUES ($1,$2,$3,$4,$5)`, orderID, overallStatus, aggregatedStatus, userID, "seller fulfilment update"); err != nil {
				return err
			}
		}
		metadata, _ := json.Marshal(map[string]any{
			"seller_id": sellerID, "order_id": orderID, "order_number": orderNumber,
			"from_status": currentStatus, "to_status": status, "carrier": carrier,
			"tracking_number": trackingNumber, "note": note,
		})
		if _, err := tx.Exec(transactionContext, `INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, request_id, metadata) VALUES ($1, 'seller.order_fulfillment_updated', 'seller_fulfillment', $2, $3, $4)`, fmt.Sprint(userID), fmt.Sprintf("%d:%d", sellerID, orderID), ports.RequestID(transactionContext), metadata); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"seller_id": sellerID, "order_id": orderID, "order_number": orderNumber, "status": status, "revision": revision + 1})
		_, err = tx.Exec(transactionContext, `INSERT INTO outbox_events (event_type, aggregate_type, aggregate_id, payload) VALUES ('SellerFulfillmentUpdated', 'SellerFulfillment', $1, $2)`, fmt.Sprintf("%d:%d", sellerID, orderID), payload)
		if err != nil {
			return err
		}
		sourceKey := fmt.Sprintf("fulfillment:%d:%d:%d", orderID, sellerID, revision+1)
		noticeTitle := "Delivery update"
		noticeEvent := ""
		if currentStatus == "pending" && status == "processing" {
			noticeTitle = "Order confirmed by seller"
			noticeEvent = "order.confirmed_by_seller"
		} else if !modern && currentStatus != status && status == "shipped" {
			noticeTitle, noticeEvent = "Order shipped", "fulfillment.shipped"
		} else if !modern && currentStatus != status && status == "delivered" {
			noticeTitle, noticeEvent = "Delivery confirmed", "fulfillment.delivered"
			if _, err := tx.Exec(transactionContext, `INSERT INTO notifications(user_id,kind,event_type,title,body,link_url,source_key)
			 SELECT owner_user_id,'order','fulfillment.delivered_seller','Delivery confirmed','Order '||$1||' was delivered.','/seller-admin/orders/'||$1,$2
			 FROM sellers WHERE id=$3 ON CONFLICT (user_id,source_key) WHERE source_key IS NOT NULL DO NOTHING`, orderNumber, sourceKey, sellerID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(transactionContext, `
			INSERT INTO notifications (user_id, kind, event_type, title, body, link_url, source_key)
			SELECT target.user_id, 'order', $5, $6, $1,
			       CASE WHEN target.company THEN '/admin/orders?order=' || $2 ELSE '/orders/' || $2 END, $3
			FROM (
				SELECT o.user_id, FALSE AS company FROM orders o WHERE o.id=$4
				UNION
				SELECT ur.user_id, TRUE AS company FROM user_roles ur WHERE ur.role_slug IN ('admin','super_admin')
			) target
			ON CONFLICT (user_id, source_key) WHERE source_key IS NOT NULL DO NOTHING`, fmt.Sprintf("Order %s is now %s.", orderNumber, nextStage.Label()), orderNumber, sourceKey, orderID, noticeEvent, noticeTitle); err != nil {
			return err
		}
		if currentStatus != "shipped" && status == "shipped" {
			dispatchPayload, _ := json.Marshal(map[string]any{"seller_id": sellerID, "order_id": orderID, "order_number": orderNumber, "carrier": carrier, "tracking_number": trackingNumber})
			_, err = tx.Exec(transactionContext, `INSERT INTO outbox_events(event_type,aggregate_type,aggregate_id,payload) VALUES('SellerOrderShipped','SellerFulfillment',$1,$2)`, fmt.Sprintf("%d:%d", sellerID, orderID), dispatchPayload)
		}
		return err
	})
}
