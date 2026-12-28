package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/wecratfs/commerce/internal/ports"
)

// PayoutWebhookRepository applies authenticated provider lifecycle events. It
// never moves an unpaid settlement backwards, and it settles the seller ledger
// only after a processed event matches the immutable settlement amount.
type PayoutWebhookRepository struct{ pool *pgxpool.Pool }

func NewPayoutWebhookRepository(pool *pgxpool.Pool) *PayoutWebhookRepository {
	return &PayoutWebhookRepository{pool: pool}
}

func (r *PayoutWebhookRepository) ProcessPayoutWebhook(ctx context.Context, event ports.PayoutWebhook, payload []byte) (bool, error) {
	if r == nil || r.pool == nil || strings.TrimSpace(event.EventID) == "" || strings.TrimSpace(event.EventType) == "" || len(payload) == 0 {
		return false, errors.New("payout webhook repository or event is incomplete")
	}
	if event.ProviderTransferID == "" || event.Reference == "" || event.AmountCents <= 0 || !strings.EqualFold(event.Currency, "INR") {
		return false, errors.New("payout webhook data is incomplete")
	}
	processed := false
	err := WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		var inserted bool
		if err := tx.QueryRow(txctx, `
			INSERT INTO payout_webhook_events(event_id,provider,event_type,payload)
			VALUES($1,'razorpayx',$2,$3)
			ON CONFLICT(event_id) DO NOTHING RETURNING TRUE`, event.EventID, event.EventType, payload).Scan(&inserted); errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		processed = inserted

		var (
			settlementID, expectedAmount, attempts          int64
			settlementStatus, providerTransferID, reference string
		)
		err := tx.QueryRow(txctx, `
			SELECT id,net_cents,status,COALESCE(provider_transfer_id,''),reference,payout_attempts
			FROM seller_settlements
			WHERE payout_provider='razorpayx'
			  AND (reference=$1 OR provider_transfer_id=$2)
			ORDER BY id DESC LIMIT 1 FOR UPDATE`, event.Reference, event.ProviderTransferID).
			Scan(&settlementID, &expectedAmount, &settlementStatus, &providerTransferID, &reference, &attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			return markPayoutWebhookProcessed(txctx, tx, event.EventID, "settlement.provider_webhook_unknown", event, nil)
		}
		if err != nil {
			return err
		}

		metadata := map[string]any{
			"event_type":           event.EventType,
			"provider_transfer_id": event.ProviderTransferID,
			"reference":            event.Reference,
			"status":               event.Status,
			"amount_cents":         event.AmountCents,
		}
		if expectedAmount != event.AmountCents || !strings.EqualFold(event.Currency, "INR") || (providerTransferID != "" && providerTransferID != event.ProviderTransferID) {
			metadata["expected_amount_cents"] = expectedAmount
			metadata["existing_provider_transfer_id"] = providerTransferID
			return markPayoutWebhookProcessed(txctx, tx, event.EventID, "settlement.provider_webhook_mismatch", event, metadata)
		}

		if settlementStatus == "paid" {
			return markPayoutWebhookProcessed(txctx, tx, event.EventID, "settlement.provider_webhook_ignored_paid", event, metadata)
		}
		attempts++
		if event.Status == "processed" {
			if _, err := tx.Exec(txctx, `
				UPDATE seller_settlements
				SET status='paid',provider_transfer_id=$2,payout_attempts=GREATEST(payout_attempts,$3),
				    payout_submitted_at=COALESCE(payout_submitted_at,NOW()),payout_completed_at=NOW(),
				    payout_last_error='',paid_at=COALESCE(paid_at,NOW()),updated_at=NOW()
				WHERE id=$1 AND status='pending'`, settlementID, event.ProviderTransferID, attempts); err != nil {
				return err
			}
			if _, err := tx.Exec(txctx, `UPDATE seller_ledger SET status='settled' WHERE settlement_id=$1 AND status='open'`, settlementID); err != nil {
				return err
			}
			metadata["settlement_id"] = settlementID
			return markPayoutWebhookProcessed(txctx, tx, event.EventID, "settlement.provider_webhook_paid", event, metadata)
		}

		reason := fmt.Sprintf("provider webhook status: %s", event.Status)
		if _, err := tx.Exec(txctx, `
			UPDATE seller_settlements
			SET payout_attempts=GREATEST(payout_attempts,$2),payout_submitted_at=COALESCE(payout_submitted_at,NOW()),
			    payout_last_error=$3,updated_at=NOW()
			WHERE id=$1 AND status='pending'`, settlementID, attempts, reason); err != nil {
			return err
		}
		metadata["settlement_id"] = settlementID
		return markPayoutWebhookProcessed(txctx, tx, event.EventID, "settlement.provider_webhook_status", event, metadata)
	})
	return processed, err
}

func markPayoutWebhookProcessed(ctx context.Context, tx pgx.Tx, eventID, action string, event ports.PayoutWebhook, metadata map[string]any) error {
	if metadata == nil {
		metadata = map[string]any{}
	}
	metadata["event_type"] = event.EventType
	metadata["provider_transfer_id"] = event.ProviderTransferID
	metadata["reference"] = event.Reference
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(action,resource_type,resource_id,request_id,metadata) VALUES($1,'seller_settlement',$2,$3,$4)`, action, event.Reference, ports.RequestID(ctx), encoded); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE payout_webhook_events SET processed_at=NOW() WHERE event_id=$1`, eventID)
	return err
}

var _ ports.PayoutWebhookRepository = (*PayoutWebhookRepository)(nil)
