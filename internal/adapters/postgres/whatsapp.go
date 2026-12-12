package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/wecratfs/commerce/internal/ports"
)

type WhatsAppRepository struct{ pool *pgxpool.Pool }

func NewWhatsAppRepository(pool *pgxpool.Pool) *WhatsAppRepository {
	return &WhatsAppRepository{pool: pool}
}

func (r *WhatsAppRepository) ClaimWhatsApp(ctx context.Context) (job ports.WhatsAppJob, claimed bool, err error) {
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
		e := tx.QueryRow(ctx, `SELECT m.id,m.user_id,m.template_key,CASE WHEN COALESCE(u.whatsapp_same_as_phone,true) OR length(trim(u.whatsapp_phone))=0 THEN u.phone ELSE u.whatsapp_phone END,m.reference,m.update_label,m.action_path FROM transactional_whatsapp m JOIN users u ON u.id=m.user_id WHERE m.status='queued' AND m.expires_at>now() ORDER BY m.id FOR UPDATE OF m SKIP LOCKED LIMIT 1`).Scan(&job.ID, &job.UserID, &job.TemplateKey, &job.Phone, &job.Reference, &job.Update, &job.ActionPath)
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
	return
}

func (r *WhatsAppRepository) FinishWhatsApp(ctx context.Context, id int64, result ports.WhatsAppResult) error {
	if result.Outcome != "accepted" && result.Outcome != "uncertain" && result.Outcome != "rejected" && result.Outcome != "skipped" {
		return ports.ErrInvalidState
	}
	if result.Outcome == "accepted" && result.ProviderID == "" {
		return ports.ErrInvalidState
	}
	tag, err := r.pool.Exec(ctx, `UPDATE transactional_whatsapp SET status=$2,provider_request_id=NULLIF($3,''),outcome_reason=$2,updated_at=now() WHERE id=$1 AND status='submitting'`, id, result.Outcome, result.ProviderID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ports.ErrInvalidState
	}
	return nil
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
