package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/wecratfs/commerce/internal/ports"
)

type PayoutControl struct {
	SellerID         int64  `json:"seller_id"`
	SellerName       string `json:"seller_name"`
	WeeklyLimitCents int64  `json:"weekly_limit_cents"`
	AutomaticEnabled bool   `json:"automatic_enabled"`
	EmergencyPaused  bool   `json:"emergency_paused"`
	PauseReason      string `json:"pause_reason"`
}

func (r *ManagementRepository) ListPayoutControls(ctx context.Context, actorID int64) ([]PayoutControl, error) {
	if err := managementAuthorize(ctx, r.pool, actorID, "payout-controls"); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `SELECT s.id,s.display_name,COALESCE(c.weekly_limit_cents,1000000),COALESCE(c.automatic_enabled,true),COALESCE(c.emergency_paused,false),COALESCE(c.pause_reason,'') FROM sellers s LEFT JOIN seller_payout_controls c ON c.seller_id=s.id ORDER BY s.display_name,s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]PayoutControl, 0)
	for rows.Next() {
		var item PayoutControl
		if err := rows.Scan(&item.SellerID, &item.SellerName, &item.WeeklyLimitCents, &item.AutomaticEnabled, &item.EmergencyPaused, &item.PauseReason); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r *ManagementRepository) SavePayoutControl(ctx context.Context, actorID int64, item PayoutControl) error {
	item.PauseReason = strings.TrimSpace(item.PauseReason)
	if item.SellerID <= 0 || item.WeeklyLimitCents < 0 || len([]rune(item.PauseReason)) < 10 && item.EmergencyPaused {
		return ports.ErrManagementValidation
	}
	err := WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := managementAuthorize(ctx, tx, actorID, "payout-controls"); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sellers WHERE id=$1)`, item.SellerID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ports.ErrNotFound
		}
		_, err := tx.Exec(ctx, `INSERT INTO seller_payout_controls(seller_id,weekly_limit_cents,automatic_enabled,emergency_paused,pause_reason,updated_by,updated_at) VALUES($1,$2,$3,$4,$5,$6,NOW()) ON CONFLICT(seller_id) DO UPDATE SET weekly_limit_cents=EXCLUDED.weekly_limit_cents,automatic_enabled=EXCLUDED.automatic_enabled,emergency_paused=EXCLUDED.emergency_paused,pause_reason=EXCLUDED.pause_reason,updated_by=EXCLUDED.updated_by,updated_at=NOW()`, item.SellerID, item.WeeklyLimitCents, item.AutomaticEnabled, item.EmergencyPaused, item.PauseReason, actorID)
		if err != nil {
			return err
		}
		metadata, _ := json.Marshal(item)
		_, err = tx.Exec(ctx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,$2,$3,$4,$5,$6)`, fmt.Sprint(actorID), "payout_control.save", "seller_payout_control", fmt.Sprint(item.SellerID), ports.RequestID(ctx), metadata)
		return err
	})
	return err
}
