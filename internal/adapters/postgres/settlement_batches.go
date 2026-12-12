package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type settlementBatchCandidate struct {
	sellerID, gross, commission, net int64
	start, end                       time.Time
}

// CreateSettlementBatchesInTx groups currently eligible open seller_ledger entries
// into pending manual settlement batches. actorID == 0 records an automated Wednesday batch.
func CreateSettlementBatchesInTx(ctx context.Context, tx pgx.Tx, actorID int64, requestID string, now time.Time) (int, error) {
	rows, err := tx.Query(ctx, `
		SELECT seller_id,
		       SUM(gross_cents)::BIGINT,
		       SUM(commission_cents)::BIGINT,
		       SUM(net_cents)::BIGINT,
		       MIN(created_at)::date,
		       MAX(created_at)::date
		FROM seller_ledger sl
		WHERE status='open'
		  AND settlement_id IS NULL
		  AND (sl.order_id IS NULL
		       OR (sl.net_cents<=0 AND EXISTS(SELECT 1 FROM seller_ledger original WHERE original.order_id=sl.order_id AND original.seller_id=sl.seller_id AND original.entry_type='sale' AND original.status='settled'))
		       OR marketplace_payout_eligible(sl.order_id,sl.seller_id))
		  AND NOT EXISTS(SELECT 1 FROM orders o WHERE o.id=sl.order_id AND o.payment_review_required)
		GROUP BY seller_id
		HAVING SUM(net_cents)>0
		ORDER BY seller_id`)
	if err != nil {
		return 0, err
	}
	batches := []settlementBatchCandidate{}
	for rows.Next() {
		var b settlementBatchCandidate
		if err = rows.Scan(&b.sellerID, &b.gross, &b.commission, &b.net, &b.start, &b.end); err != nil {
			rows.Close()
			return 0, err
		}
		batches = append(batches, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	created := 0
	var preparedBy any
	auditActor := "system:weekly-settlement"
	auditAction := "settlement.batch_auto_created"
	if actorID > 0 {
		preparedBy = actorID
		auditActor = fmt.Sprint(actorID)
		auditAction = "settlement.batch_created"
	}
	for _, b := range batches {
		reference := fmt.Sprintf("SETTLE-%d-%s", b.sellerID, now.UTC().Format("20060102T150405.000000000Z"))
		var id int64
		if err = tx.QueryRow(ctx, `
			INSERT INTO seller_settlements(seller_id,period_start,period_end,gross_cents,commission_cents,net_cents,status,reference,manual_controls_version,prepared_by)
			VALUES($1,$2,$3,$4,$5,$6,'pending',$7,1,$8)
			RETURNING id`, b.sellerID, b.start, b.end, b.gross, b.commission, b.net, reference, preparedBy).Scan(&id); err != nil {
			return created, err
		}
		if _, err = tx.Exec(ctx, `
			UPDATE seller_ledger sl
			SET settlement_id=$1
			WHERE seller_id=$2
			  AND status='open'
			  AND settlement_id IS NULL
			  AND (sl.order_id IS NULL
			       OR (sl.net_cents<=0 AND EXISTS(SELECT 1 FROM seller_ledger original WHERE original.order_id=sl.order_id AND original.seller_id=sl.seller_id AND original.entry_type='sale' AND original.status='settled'))
			       OR marketplace_payout_eligible(sl.order_id,sl.seller_id))
			  AND NOT EXISTS(SELECT 1 FROM orders o WHERE o.id=sl.order_id AND o.payment_review_required)`, id, b.sellerID); err != nil {
			return created, err
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata)
			SELECT $1,$2,'seller_settlement',id::text,$4,jsonb_build_object('status',status,'revision',revision,'payee_version_id',payee_version_id,'prepared_by',prepared_by,'approved_by',approved_by)
			FROM seller_settlements WHERE id=$3`, auditActor, auditAction, id, requestID); err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}

// CreateWeeklySettlementBatches automatically creates pending settlement batches
// every Wednesday in Asia/Kolkata for all eligible matured non-returnable and
// post-return-window items while preserving manual dual-control bank approval.
func CreateWeeklySettlementBatches(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		ist = time.FixedZone("IST", 5*3600+30*60)
	}
	if now.In(ist).Weekday() != time.Wednesday {
		return 0, nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(5165538220001)`); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(4856203)`); err != nil {
		return 0, err
	}
	created, err := CreateSettlementBatchesInTx(ctx, tx, 0, "cron:wednesday-settlement", now)
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return created, nil
}
