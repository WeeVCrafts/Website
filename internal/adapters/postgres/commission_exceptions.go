package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/wecratfs/commerce/internal/ports"
)

// CommissionException is a narrowly scoped override. Product rules win over
// seller rules; category and the 15% default are resolved by the SQL function.
type CommissionException struct {
	ID          int64  `json:"id"`
	Scope       string `json:"scope"`
	ProductID   int64  `json:"product_id,omitempty"`
	SellerID    int64  `json:"seller_id,omitempty"`
	ProductName string `json:"product_name,omitempty"`
	SellerName  string `json:"seller_name,omitempty"`
	BasisPoints int    `json:"basis_points"`
	Active      bool   `json:"active"`
	Reason      string `json:"reason"`
	EffectiveAt string `json:"effective_at"`
}

func (r *ManagementRepository) ListCommissionExceptions(ctx context.Context, actorID int64) ([]CommissionException, error) {
	if err := managementAuthorize(ctx, r.pool, actorID, "commission-exceptions"); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT x.id,x.scope,COALESCE(x.product_id,0),COALESCE(x.seller_id,0),COALESCE(p.name,''),COALESCE(s.display_name,''),
		       x.percentage_basis_points,x.active,x.reason,x.effective_at::text
		FROM (
			SELECT id,'product'::text AS scope,product_id,seller_id,percentage_basis_points,active,reason,effective_at
			FROM product_commission_rules
			UNION ALL
			SELECT id,'seller'::text AS scope,NULL::bigint,seller_id,percentage_basis_points,active,reason,effective_at
			FROM seller_commission_rules
		) x
		LEFT JOIN products p ON p.id=x.product_id
		LEFT JOIN sellers s ON s.id=x.seller_id
		ORDER BY x.scope,x.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]CommissionException, 0)
	for rows.Next() {
		var item CommissionException
		if err := rows.Scan(&item.ID, &item.Scope, &item.ProductID, &item.SellerID, &item.ProductName, &item.SellerName, &item.BasisPoints, &item.Active, &item.Reason, &item.EffectiveAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r *ManagementRepository) SaveCommissionException(ctx context.Context, actorID int64, item CommissionException) error {
	if item.Scope != "product" && item.Scope != "seller" || item.BasisPoints < 900 || item.BasisPoints > 1500 {
		return ports.ErrManagementValidation
	}
	if item.Scope == "product" && item.ProductID <= 0 || item.Scope == "seller" && item.SellerID <= 0 {
		return ports.ErrManagementValidation
	}
	err := WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := managementAuthorize(ctx, tx, actorID, "commission-exceptions"); err != nil {
			return err
		}
		var err error
		if item.Scope == "product" {
			var sellerID int64
			if err := tx.QueryRow(ctx, `SELECT seller_id FROM products WHERE id=$1`, item.ProductID).Scan(&sellerID); err != nil {
				if err == pgx.ErrNoRows {
					return ports.ErrNotFound
				}
				return err
			}
			if item.SellerID != 0 && item.SellerID != sellerID {
				return ports.ErrManagementValidation
			}
			item.SellerID = sellerID
			_, err = tx.Exec(ctx, `
				INSERT INTO product_commission_rules(product_id,seller_id,percentage_basis_points,active,reason,created_by,updated_at)
				VALUES($1,$2,$3,$4,$5,$6,NOW())
				ON CONFLICT(product_id,seller_id) DO UPDATE SET percentage_basis_points=EXCLUDED.percentage_basis_points,
				active=EXCLUDED.active,reason=EXCLUDED.reason,updated_at=NOW()`, item.ProductID, item.SellerID, item.BasisPoints, item.Active, item.Reason, actorID)
		} else {
			_, err = tx.Exec(ctx, `
				INSERT INTO seller_commission_rules(seller_id,percentage_basis_points,active,reason,created_by,updated_at)
				VALUES($1,$2,$3,$4,$5,NOW())
				ON CONFLICT(seller_id) DO UPDATE SET percentage_basis_points=EXCLUDED.percentage_basis_points,
				active=EXCLUDED.active,reason=EXCLUDED.reason,updated_at=NOW()`, item.SellerID, item.BasisPoints, item.Active, item.Reason, actorID)
		}
		if err != nil {
			return err
		}
		metadata, _ := json.Marshal(map[string]any{"scope": item.Scope, "product_id": item.ProductID, "seller_id": item.SellerID, "basis_points": item.BasisPoints, "active": item.Active, "reason": item.Reason})
		_, err = tx.Exec(ctx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,$2,$3,$4,$5,$6)`, fmt.Sprint(actorID), "commission_exception.save", "commission-exception", fmt.Sprintf("%s:%d", item.Scope, item.ProductID+item.SellerID), ports.RequestID(ctx), metadata)
		return err
	})
	return mapCommissionExceptionError(err)
}

func (r *ManagementRepository) DeleteCommissionException(ctx context.Context, actorID int64, scope string, id int64) error {
	if (scope != "product" && scope != "seller") || id <= 0 {
		return ports.ErrManagementValidation
	}
	err := WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := managementAuthorize(ctx, tx, actorID, "commission-exceptions"); err != nil {
			return err
		}
		table := "seller_commission_rules"
		if scope == "product" {
			table = "product_commission_rules"
		}
		result, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ports.ErrNotFound
		}
		metadata, _ := json.Marshal(map[string]any{"scope": scope, "id": id})
		_, err = tx.Exec(ctx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,$2,$3,$4,$5,$6)`, fmt.Sprint(actorID), "commission_exception.delete", "commission-exception", fmt.Sprintf("%s:%d", scope, id), ports.RequestID(ctx), metadata)
		return err
	})
	return mapCommissionExceptionError(err)
}

func mapCommissionExceptionError(err error) error {
	if err == nil {
		return nil
	}
	return err
}
