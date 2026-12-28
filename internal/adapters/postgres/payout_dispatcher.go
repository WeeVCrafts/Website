package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/wecratfs/commerce/internal/ports"
)

// PayoutDispatcher executes only rows explicitly marked execution_mode=provider.
// It keeps the provider call inside a row lock, uses the settlement reference
// as the idempotency key, and rechecks marketplace holds immediately before
// money movement. Manual settlements never enter this path.
type PayoutDispatcher struct {
	pool     *pgxpool.Pool
	gateway  ports.PayoutGateway
	provider string
}

func NewPayoutDispatcher(pool *pgxpool.Pool, gateway ports.PayoutGateway, provider string) *PayoutDispatcher {
	return &PayoutDispatcher{pool: pool, gateway: gateway, provider: strings.TrimSpace(provider)}
}

func (d *PayoutDispatcher) Dispatch(ctx context.Context, limit int) (int, error) {
	if d == nil || d.pool == nil || d.gateway == nil || d.provider == "" {
		return 0, nil
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	rows, err := d.pool.Query(ctx, `
		SELECT id FROM seller_settlements
		WHERE status='pending' AND execution_mode='provider' AND payout_provider=$1
		  AND provider_transfer_id='' AND (payout_submitted_at IS NULL OR payout_submitted_at < NOW()-INTERVAL '5 minutes')
		ORDER BY id LIMIT $2`, d.provider, limit)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	ids := make([]int64, 0, limit)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	processed := 0
	for _, id := range ids {
		ok, err := d.dispatchOne(ctx, id)
		if err != nil {
			return processed, err
		}
		if ok {
			processed++
		}
	}
	return processed, nil
}

func (d *PayoutDispatcher) dispatchOne(ctx context.Context, id int64) (bool, error) {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var (
		reference, method, provider, recipientID, holder, bank, last4, ifsc, upi, verification, status, execution string
		sellerID, amount, attempts                                                                                int64
	)
	err = tx.QueryRow(ctx, `
		SELECT ss.seller_id,ss.reference,ss.net_cents,ss.payout_method,ss.payout_provider,ss.payout_attempts,
		       ss.status,ss.execution_mode
		FROM seller_settlements ss
		WHERE ss.id=$1 FOR UPDATE`, id).Scan(
		&sellerID, &reference, &amount, &method, &provider, &attempts, &status, &execution,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if status != "pending" || execution != "provider" || provider != d.provider || reference == "" || amount <= 0 {
		return false, nil
	}
	// Lock only the settlement row above. PostgreSQL rejects FOR UPDATE on the
	// nullable side of an outer join, and the bank-account row is read
	// separately so a missing recipient remains a normal, actionable failure.
	bankErr := tx.QueryRow(ctx, `
		SELECT COALESCE(provider_recipient_id,''),COALESCE(account_holder,''),COALESCE(bank_name,''),
		       COALESCE(account_last4,''),COALESCE(ifsc,''),COALESCE(upi_id,''),COALESCE(verification_status,'')
		FROM seller_bank_accounts WHERE seller_id=$1`, sellerID).Scan(
		&recipientID, &holder, &bank, &last4, &ifsc, &upi, &verification,
	)
	if bankErr != nil && !errors.Is(bankErr, pgx.ErrNoRows) {
		return false, bankErr
	}
	if recipientID == "" || verification != "verified" {
		return false, d.recordPayoutFailure(ctx, tx, id, attempts, "verified provider recipient is missing")
	}
	var eligible bool
	if err := tx.QueryRow(ctx, `
		SELECT NOT EXISTS(
			SELECT 1 FROM seller_ledger sl
			WHERE sl.settlement_id=$1 AND sl.order_id IS NOT NULL AND sl.net_cents>0
			  AND NOT marketplace_payout_eligible(sl.order_id,sl.seller_id)
		)`, id).Scan(&eligible); err != nil {
		return false, err
	}
	if !eligible {
		return false, d.recordPayoutFailure(ctx, tx, id, attempts, "delivery or exception hold blocks this payout")
	}

	request := ports.PayoutRequest{
		Reference: reference, AmountCents: amount, Currency: "INR", Method: method,
		ProviderRecipient: recipientID, AccountHolder: holder, BankName: bank,
		AccountLast4: last4, IFSC: ifsc, UPIID: upi,
	}
	result, lookupErr := d.gateway.LookupPayout(ctx, reference)
	if lookupErr != nil || result.Status == "" {
		result, err = d.gateway.SendPayout(ctx, request)
		if err != nil {
			return false, d.recordPayoutFailure(ctx, tx, id, attempts, err.Error())
		}
	}
	if result.Reference != "" && result.Reference != reference {
		return false, d.recordPayoutFailure(ctx, tx, id, attempts, "provider reference mismatch")
	}
	if result.AmountCents != 0 && result.AmountCents != amount {
		return false, d.recordPayoutFailure(ctx, tx, id, attempts, "provider amount mismatch")
	}
	if result.Currency != "" && !strings.EqualFold(result.Currency, "INR") {
		return false, d.recordPayoutFailure(ctx, tx, id, attempts, "provider currency mismatch")
	}
	attempts++
	if result.Status != "processed" {
		if _, err := tx.Exec(ctx, `UPDATE seller_settlements SET payout_attempts=$2,payout_submitted_at=NOW(),payout_last_error=$3,updated_at=NOW() WHERE id=$1`, id, attempts, fmt.Sprintf("provider status: %s", result.Status)); err != nil {
			return false, err
		}
		if err := tx.Commit(ctx); err != nil {
			return false, err
		}
		return false, nil
	}
	if result.ProviderTransferID == "" {
		return false, d.recordPayoutFailure(ctx, tx, id, attempts, "provider transfer reference is missing")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE seller_settlements
		SET status='paid',provider_transfer_id=$2,payout_attempts=$3,payout_submitted_at=COALESCE(payout_submitted_at,NOW()),
		    payout_completed_at=NOW(),payout_last_error='',paid_at=NOW(),updated_at=NOW()
		WHERE id=$1 AND status='pending'`, id, result.ProviderTransferID, attempts); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE seller_ledger SET status='settled' WHERE settlement_id=$1 AND status='open'`, id); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata)
		VALUES('system:payout-provider','settlement.provider_paid','seller_settlement',$1::text,$2,
		       jsonb_build_object('provider',$3::text,'provider_transfer_id',$4::text,'amount_cents',$5::bigint,'reference',$6::text))`, fmt.Sprint(id), ports.RequestID(ctx), provider, result.ProviderTransferID, amount, reference); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (d *PayoutDispatcher) recordPayoutFailure(ctx context.Context, tx pgx.Tx, id, attempts int64, reason string) error {
	attempts++
	if _, err := tx.Exec(ctx, `UPDATE seller_settlements SET payout_attempts=$2,payout_submitted_at=NOW(),payout_last_error=$3,updated_at=NOW() WHERE id=$1`, id, attempts, reason); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return fmt.Errorf("automatic payout %d deferred: %s", id, reason)
}
