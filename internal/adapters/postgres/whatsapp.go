package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/wecratfs/commerce/internal/ports"
)

type WhatsAppRepository struct{ pool *pgxpool.Pool }

func NewWhatsAppRepository(pool *pgxpool.Pool) *WhatsAppRepository {
	return &WhatsAppRepository{pool: pool}
}

func (r *WhatsAppRepository) ClaimWhatsApp(ctx context.Context) (job ports.WhatsAppJob, claimed bool, err error) {
	var courier, awb, pickupRef string
	err = WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, `UPDATE transactional_whatsapp SET status='uncertain',updated_at=now() WHERE status='submitting' AND submitted_at<now()-interval '5 minutes'`); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `UPDATE transactional_whatsapp m SET status='skipped',outcome_reason='expired_or_account_unavailable',updated_at=now() WHERE status='queued' AND (expires_at<=now() OR NOT EXISTS(SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id=u.id LEFT JOIN notification_preferences p ON p.user_id=u.id WHERE u.id=m.user_id AND u.status='active' AND ur.role_slug=m.role_slug AND (SELECT count(*) FROM user_roles WHERE user_id=u.id)=1 AND length(trim(CASE WHEN COALESCE(u.whatsapp_same_as_phone,true) OR length(trim(u.whatsapp_phone))=0 THEN u.phone ELSE u.whatsapp_phone END))>0 AND CASE WHEN m.category='order' THEN COALESCE(p.order_updates,true) ELSE COALESCE(p.maker_messages,true) END))`); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `UPDATE transactional_whatsapp m SET status='skipped',outcome_reason='stale_package_update',updated_at=now()
			FROM notifications n WHERE m.status='queued' AND m.notification_id=n.id AND NOT marketplace_package_notice_current(n)`); e != nil {
			return e
		}
		// Only fold unsent rows with the same cancellation identity. An order
		// can contain several independently cancelled items and sellers.
		if _, e := tx.Exec(ctx, `
		    UPDATE transactional_whatsapp w SET status='skipped',
				outcome_reason='cancellation_resolved',updated_at=now()
		    FROM notifications n JOIN marketplace_cancellations c
		      ON c.id=substring(n.source_key FROM '^marketplace-cancellation:([0-9]{1,18}):requested$')::bigint
		    WHERE w.status='queued' AND w.notification_id=n.id
		      AND w.event_type='cancellation.requested' AND c.status IN ('completed','rejected')`); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `
		    WITH merged AS (
				UPDATE transactional_whatsapp done
				SET detail_text=CASE WHEN r.status='requested' THEN 'Refund pending approval: ' ||
				    '₹' || to_char((r.amount_cents+r.shipping_cents)::numeric/100,'FM999999999999990.00') ||
				    '. Check Returns & refunds for progress.' ELSE 'Check Returns & refunds for the latest refund status.' END, updated_at=now()
				FROM notifications n
				JOIN marketplace_cancellations c ON c.id=substring(n.source_key FROM '^marketplace-cancellation:([0-9]{1,18}):completed$')::bigint
				JOIN marketplace_refunds r ON r.request_key='cancel-refund:'||c.request_key AND r.order_id=c.order_id AND r.order_item_id=c.order_item_id AND r.kind='cancellation'
				JOIN notifications rn ON rn.user_id=n.user_id AND rn.source_key='marketplace-refund:'||r.id||':requested'
				JOIN transactional_whatsapp pending ON pending.notification_id=rn.id
				WHERE done.notification_id=n.id AND done.role_slug='customer'
				  AND done.status='queued' AND done.event_type='cancellation.completed'
				  AND pending.status='queued' AND pending.event_type='refund.pending'
				RETURNING pending.id
		    )
		    UPDATE transactional_whatsapp SET status='skipped',outcome_reason='included_in_cancellation',updated_at=now()
		    WHERE id IN (SELECT id FROM merged) AND status='queued'`); e != nil {
			return e
		}
		// The in-app prompt stays immediate. Avoid asking again after a review.
		if _, e := tx.Exec(ctx, `
		    UPDATE transactional_whatsapp w SET status='skipped',outcome_reason='reviewed_or_prompted',updated_at=now()
		    FROM notifications n
		    WHERE w.status='queued' AND w.event_type='order.review_prompt' AND w.notification_id=n.id
		      AND n.source_key LIKE 'order-review-prompt:%'
		      AND (EXISTS (SELECT 1 FROM product_reviews pr WHERE pr.user_id=n.user_id
				  AND pr.order_id=substring(n.source_key FROM '^order-review-prompt:([0-9]{1,18}):')::bigint)
				OR EXISTS (SELECT 1 FROM notifications other JOIN transactional_whatsapp earlier
				    ON earlier.notification_id=other.id
				    WHERE other.user_id=n.user_id AND earlier.id<w.id
				      AND earlier.event_type='order.review_prompt'
				      AND earlier.status IN ('queued','submitting','accepted','uncertain')
				      AND split_part(other.source_key,':',2)=split_part(n.source_key,':',2)))`); e != nil {
			return e
		}
		e := tx.QueryRow(ctx, `
			SELECT m.id, m.user_id, m.template_key,
			       CASE WHEN COALESCE(u.whatsapp_same_as_phone,true) OR length(trim(u.whatsapp_phone))=0 THEN u.phone ELSE u.whatsapp_phone END,
			       m.reference, m.update_label, m.action_path, m.event_type, m.detail_text,
			       COALESCE(p.courier,''), COALESCE(p.awb,''), COALESCE(p.pickup_reference,'')
			FROM transactional_whatsapp m
			JOIN users u ON u.id=m.user_id
			LEFT JOIN notifications n ON n.id=m.notification_id
			LEFT JOIN marketplace_packages p ON p.id=n.marketplace_package_id
			WHERE m.status='queued' AND m.expires_at>now() AND (m.retry_at IS NULL OR m.retry_at<=now())
		      AND (m.event_type <> 'order.review_prompt' OR m.created_at <= now()-interval '12 hours')
			ORDER BY m.id
			FOR UPDATE OF m SKIP LOCKED
			LIMIT 1`).Scan(&job.ID, &job.UserID, &job.TemplateKey, &job.Phone, &job.Reference, &job.Update, &job.ActionPath, &job.EventType, &job.Details, &courier, &awb, &pickupRef)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil
		}
		if e != nil {
			return e
		}
		if err := loadOrderProducts(ctx, tx, &job); err != nil {
			return err
		}
		_, e = tx.Exec(ctx, `UPDATE transactional_whatsapp SET status='submitting',submitted_at=now(),updated_at=now() WHERE id=$1`, job.ID)
		claimed = e == nil
		return e
	})
	if err == nil && claimed {
		switch job.EventType {
		case "order.paid":
			job.Details = "Your maker will check availability and confirm the order."
		case "order.paid_seller":
			job.Details = "Confirm the order and check the pickup address in Seller Studio."
		case "order.review_prompt":
			job.Update, job.Details = "Share your feedback", "Leave a rating and a short review to help other shoppers."
		case "order.confirmed_by_seller":
			job.Details = "Your maker is preparing your items. Open your order for shipping updates."
		case "package.delivered":
			job.Update, job.Details = "Parcel delivered", "Record an unboxing video and confirm opening, or report a problem within 48 hours."
		case "cancellation.completed":
			if job.TemplateKey == "seller_order" {
				job.Details = "Hold the affected parcel and check the remaining items in Packages."
			}
		case "cancellation.requested":
			if job.TemplateKey == "seller_order" {
				job.Details = "Pause handover and check pickup status in Packages."
			} else {
				job.Details = "Check Returns & refunds for the decision."
			}
		}
		job.Details = enrichWhatsAppShippingDetails(job.EventType, job.Details, courier, awb, pickupRef)
	}
	return
}

func enrichWhatsAppShippingDetails(eventType, details, courier, awb, pickupRef string) string {
	courier = strings.TrimSpace(courier)
	awb = strings.TrimSpace(awb)
	pickupRef = strings.TrimSpace(pickupRef)
	if courier == "" && awb == "" && pickupRef == "" {
		return details
	}
	var shippingBits []string
	if pickupRef != "" && eventType == "package.booked_seller" {
		shippingBits = append(shippingBits, "Pickup "+pickupRef)
	}
	if courier != "" {
		shippingBits = append(shippingBits, "Courier: "+courier)
	}
	if awb != "" {
		shippingBits = append(shippingBits, "AWB: "+awb)
	}
	if len(shippingBits) == 0 {
		return details
	}
	prefix := strings.Join(shippingBits, " · ")
	switch eventType {
	case "package.packed", "package.booked_seller", "package.shipped", "package.dispatched", "package.out_for_delivery", "package.ndr", "package.rto":
		if strings.TrimSpace(details) == "" {
			return prefix
		}
		return fmt.Sprintf("%s. %s", prefix, details)
	default:
		return details
	}
}

func (r *WhatsAppRepository) FinishWhatsApp(ctx context.Context, id int64, result ports.WhatsAppResult) error {
	if result.Outcome != "accepted" && result.Outcome != "uncertain" && result.Outcome != "rejected" && result.Outcome != "skipped" {
		return ports.ErrInvalidState
	}
	if result.Outcome == "accepted" && result.ProviderID == "" {
		return ports.ErrInvalidState
	}
	var delay int64
	if result.ProviderName == "msg91" && result.Outcome == "rejected" && result.RetryAfter > 0 && result.ProviderID == "" {
		delay = int64(result.RetryAfter / time.Second)
	}
	tag, err := r.pool.Exec(ctx, `
        UPDATE transactional_whatsapp
		SET status=CASE WHEN $5::bigint>0 AND retry_at IS NULL AND expires_at>now()+$5*interval '1 second' THEN 'queued' ELSE $2 END,
            retry_at=CASE WHEN $5>0 AND retry_at IS NULL THEN now()+$5*interval '1 second' ELSE retry_at END,
		    provider_request_id=NULLIF($3,''),
		    provider_name=COALESCE(NULLIF($4,''), provider_name),
		    outcome_reason=$2,
		    updated_at=now()
		WHERE id=$1 AND status='submitting'`, id, result.Outcome, result.ProviderID, result.ProviderName, delay)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ports.ErrInvalidState
	}
	return nil
}

// RecordWhatsAppDeliveryEvent applies provider delivery/read/failure webhooks
// monotonically so delayed or replayed webhooks never regress terminal state.
func (r *WhatsAppRepository) RecordWhatsAppDeliveryEvent(ctx context.Context, event ports.WhatsAppDeliveryEvent) error {
	msgID := strings.TrimSpace(event.ProviderMessageID)
	if msgID == "" {
		return nil
	}
	switch event.State {
	case "sent", "delivered", "read", "failed":
	default:
		return nil
	}
	at := event.At.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE transactional_whatsapp
		SET delivery_status = CASE
		        WHEN $2 = 'failed' AND delivery_status IN ('', 'sent') THEN 'failed'
		        WHEN $2 = 'sent' AND delivery_status = '' THEN 'sent'
		        WHEN $2 = 'delivered' AND delivery_status IN ('', 'sent') THEN 'delivered'
		        WHEN $2 = 'read' AND delivery_status IN ('', 'sent', 'delivered') THEN 'read'
		        ELSE delivery_status
		    END,
		    provider_error_code = CASE
		        WHEN $2 = 'failed' AND delivery_status IN ('', 'sent') AND $3 <> '' THEN left($3, 64)
		        ELSE provider_error_code
		    END,
		    delivered_at = CASE
		        WHEN $2 = 'delivered' AND delivered_at IS NULL THEN $4
		        WHEN $2 = 'read' AND delivered_at IS NULL THEN $4
		        ELSE delivered_at
		    END,
		    read_at = CASE
		        WHEN $2 = 'read' AND read_at IS NULL THEN $4
		        ELSE read_at
		    END,
		    last_webhook_at = GREATEST(COALESCE(last_webhook_at, $4), $4),
		    updated_at = now()
		WHERE provider_request_id = $1 AND ($5='' OR provider_name=$5)`, msgID, event.State, strings.TrimSpace(event.ErrorCode), at, event.ProviderName)
	if err == nil && tag.RowsAffected() == 0 && event.ProviderName == "msg91" {
		return ports.ErrNotFound
	}
	return err
}

// SkipDisabledWhatsApp marks queued WhatsApp rows skipped cleanly when the WhatsApp provider is disabled.
func (r *WhatsAppRepository) SkipDisabledWhatsApp(ctx context.Context, limit int) (int64, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	tag, err := r.pool.Exec(ctx, `
		WITH target AS (
			SELECT id FROM transactional_whatsapp WHERE status = 'queued' ORDER BY id LIMIT $1
		)
		UPDATE transactional_whatsapp m
		SET status = 'skipped', outcome_reason = 'channel_disabled', updated_at = now()
		FROM target WHERE m.id = target.id`, limit)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// Resolve ownership from the sale, never from a URL supplied by the browser.
// Narrow acceptance, cancellation and parcel updates to the affected lines.
func loadOrderProducts(ctx context.Context, tx pgx.Tx, job *ports.WhatsAppJob) error {
	switch job.EventType {
	case "order.paid", "order.paid_seller", "fulfillment.shipped", "fulfillment.delivered", "fulfillment.delivered_seller", "order.confirmed_by_seller", "package.shipped", "package.dispatched", "package.delivered", "package.delivered_seller", "cancellation.completed", "cancellation.requested":
	default:
		return nil
	}
	rows, err := tx.Query(ctx, `
 SELECT i.name,i.image,COALESCE(c.quantity,pi.quantity,i.quantity)
 FROM transactional_whatsapp m JOIN notifications n ON n.id=m.notification_id
 JOIN orders o ON o.order_number=m.reference
 JOIN order_product_display i ON i.order_id=o.id
 JOIN sellers s ON s.id=i.seller_id
 LEFT JOIN marketplace_package_items pi ON pi.package_id=n.marketplace_package_id AND pi.order_item_id=i.id
 LEFT JOIN marketplace_cancellations c ON c.order_id=o.id AND c.order_item_id=i.id
 AND n.source_key='marketplace-cancellation:'||c.id||':'||c.status
 WHERE m.id=$1 AND n.user_id=m.user_id AND
 ((m.role_slug='customer' AND o.user_id=m.user_id) OR (m.role_slug='seller' AND s.owner_user_id=m.user_id))
 AND (n.marketplace_package_id IS NULL OR pi.order_item_id IS NOT NULL)
 AND (m.event_type NOT LIKE 'cancellation.%' OR c.id IS NOT NULL)
 AND (n.source_key NOT LIKE 'fulfillment:%' OR n.source_key IS NULL OR n.source_key LIKE 'fulfillment:'||o.id||':'||i.seller_id||':%')
 AND (m.event_type<>'order.confirmed_by_seller' OR n.source_key='seller-accepted:'||o.id||':'||i.seller_id OR n.source_key LIKE 'fulfillment:'||o.id||':'||i.seller_id||':%')
 ORDER BY i.id`, job.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var name, image string
		var quantity int
		if err := rows.Scan(&name, &image, &quantity); err != nil {
			return err
		}
		if len(lines) == 0 {
			job.ProductImage = image
		}
		lines = append(lines, fmt.Sprintf("%d × %s", quantity, name))
	}
	job.ProductSummary = strings.Join(lines, ", ")
	return rows.Err()
}
