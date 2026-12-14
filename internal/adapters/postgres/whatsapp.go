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
		e := tx.QueryRow(ctx, `
			SELECT m.id, m.user_id, m.template_key,
			       CASE WHEN COALESCE(u.whatsapp_same_as_phone,true) OR length(trim(u.whatsapp_phone))=0 THEN u.phone ELSE u.whatsapp_phone END,
			       m.reference, m.update_label, m.action_path, m.event_type, m.detail_text,
			       COALESCE(p.courier,''), COALESCE(p.awb,''), COALESCE(p.pickup_reference,'')
			FROM transactional_whatsapp m
			JOIN users u ON u.id=m.user_id
			LEFT JOIN notifications n ON n.id=m.notification_id
			LEFT JOIN marketplace_packages p ON p.id=n.marketplace_package_id
			WHERE m.status='queued' AND m.expires_at>now()
			ORDER BY m.id
			FOR UPDATE OF m SKIP LOCKED
			LIMIT 1`).Scan(&job.ID, &job.UserID, &job.TemplateKey, &job.Phone, &job.Reference, &job.Update, &job.ActionPath, &job.EventType, &job.Details, &courier, &awb, &pickupRef)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil
		}
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE transactional_whatsapp SET status='submitting',submitted_at=now(),updated_at=now() WHERE id=$1`, job.ID)
		claimed = e == nil
		return e
	})
	if err == nil && claimed {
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
	tag, err := r.pool.Exec(ctx, `
		UPDATE transactional_whatsapp
		SET status=$2,
		    provider_request_id=NULLIF($3,''),
		    provider_name=COALESCE(NULLIF($4,''), provider_name),
		    outcome_reason=$2,
		    updated_at=now()
		WHERE id=$1 AND status='submitting'`, id, result.Outcome, result.ProviderID, result.ProviderName)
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
	_, err := r.pool.Exec(ctx, `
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
		WHERE provider_request_id = $1`, msgID, event.State, strings.TrimSpace(event.ErrorCode), at)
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
