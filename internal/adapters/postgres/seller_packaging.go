package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	domain "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/domain/packaging"
	"github.com/wecratfs/commerce/internal/ports"
)

func (r *MarketplaceRepository) SaveSellerCarton(ctx context.Context, actor int64, carton packaging.Carton) error {
	carton.Name = strings.TrimSpace(carton.Name)
	if !carton.Valid() || carton.Name == "" || utf8.RuneCountInString(carton.Name) > 80 ||
		(carton.Available != nil && (*carton.Available < 0 || *carton.Available > 1000000)) {
		return ports.ErrShippingInput
	}
	return WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		seller, err := sellerParcelOwner(ctx, tx, actor)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT id FROM sellers WHERE id=$1 FOR UPDATE`, seller); err != nil {
			return err
		}
		pickup := carton.Pickup
		if pickup == "" {
			err = tx.QueryRow(ctx, `SELECT pickup_location FROM marketplace_shipping_profiles WHERE seller_id=$1 AND verified`, seller).Scan(&pickup)
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrShippingInput
			}
			if err != nil {
				return err
			}
		}
		if err := validatePackingPickup(ctx, tx, seller, pickup); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE seller_packaging_cartons SET active=false
			WHERE seller_id=$1 AND pickup_location=$2 AND name=$3 AND active`, seller, pickup, carton.Name); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM seller_packaging_cartons WHERE seller_id=$1 AND pickup_location=$2 AND active`, seller, pickup).Scan(&count); err != nil {
			return err
		}
		if count >= 8 {
			return ports.ErrShippingInput
		}
		stock := carton.Available
		carton.Available = nil
		raw, err := json.Marshal(carton)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO seller_packaging_cartons (seller_id,pickup_location,name,measurements,stock)
			VALUES ($1,$2,$3,$4,$5)`, seller, pickup, carton.Name, raw, stock)
		return err
	})
}

func (r *MarketplaceRepository) ArchiveSellerCarton(ctx context.Context, actor, id int64) error {
	return WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		seller, err := sellerParcelOwner(ctx, tx, actor)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT id FROM sellers WHERE id=$1 FOR UPDATE`, seller); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE seller_packaging_cartons SET active=false WHERE id=$1 AND seller_id=$2 AND active`, id, seller)
		if err == nil && tag.RowsAffected() != 1 {
			return ports.ErrNotFound
		}
		return err
	})
}

func (r *MarketplaceRepository) SaveVariantPackaging(ctx context.Context, actor int64, item packaging.Item) error {
	if !item.Valid() {
		return ports.ErrShippingInput
	}
	return WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		seller, err := sellerParcelOwner(ctx, tx, actor)
		if err != nil {
			return err
		}
		var id int64
		err = tx.QueryRow(ctx, `SELECT v.id FROM product_variants v JOIN products p ON p.id=v.product_id
			WHERE v.id=$1 AND p.seller_id=$2 AND v.status='active' AND p.status<>'archived' FOR UPDATE OF v`, item.Variant, seller).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if item.Pickup != "" {
			if err := validatePackingPickup(ctx, tx, seller, item.Pickup); err != nil {
				return err
			}
		}
		raw, err := json.Marshal(item)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO variant_packaging_measurements(variant_id,measurements,pickup_location) VALUES ($1,$2,$3)
			ON CONFLICT(variant_id) DO UPDATE SET measurements=excluded.measurements,pickup_location=excluded.pickup_location,updated_at=now()`, id, raw, item.Pickup)
		return err
	})
}

const cartonAvailable = `greatest(0,c.stock-COALESCE((
	SELECT sum(cr.quantity) FROM checkout_carton_reservations cr JOIN orders o ON o.id=cr.order_id
	WHERE cr.carton_id=c.id AND o.status NOT IN ('cancelled','refunded')
	AND (o.status='pending_payment' OR EXISTS (
		SELECT 1 FROM order_items oi WHERE oi.order_id=o.id AND oi.seller_id=c.seller_id AND oi.quantity>oi.cancelled_quantity
	))
),0))::int`

func (r *MarketplaceRepository) readSellerCartons(ctx context.Context, seller int64) ([]packaging.Carton, []string, error) {
	pickupsRows, err := r.pool.Query(ctx, `SELECT pickup_location FROM marketplace_shipping_profiles WHERE seller_id=$1 AND verified
		UNION SELECT pickup_location FROM seller_packaging_pickups WHERE seller_id=$1 ORDER BY 1`, seller)
	if err != nil {
		return nil, nil, err
	}
	pickups, err := pgx.CollectRows(pickupsRows, pgx.RowTo[string])
	if err != nil {
		return nil, nil, err
	}
	rows, err := r.pool.Query(ctx, `SELECT c.id,c.pickup_location,c.measurements,CASE WHEN c.stock IS NOT NULL THEN `+cartonAvailable+` END
		FROM seller_packaging_cartons c WHERE c.seller_id=$1 AND c.pickup_location=ANY($2::text[]) AND c.active ORDER BY c.pickup_location,c.name`, seller, pickups)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var cartons []packaging.Carton
	for rows.Next() {
		var carton packaging.Carton
		var id int64
		var stock *int
		var raw []byte
		var pickup string
		if err := rows.Scan(&id, &pickup, &raw, &stock); err != nil {
			return nil, nil, err
		}
		if err := json.Unmarshal(raw, &carton); err != nil {
			return nil, nil, err
		}
		carton.ID, carton.Available, carton.Pickup = id, stock, pickup
		cartons = append(cartons, carton)
	}
	return cartons, pickups, rows.Err()
}

func validatePackingPickup(ctx context.Context, tx pgx.Tx, seller int64, pickup string) error {
	var valid bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM marketplace_shipping_profiles WHERE seller_id=$1 AND pickup_location=$2 AND verified)
		OR EXISTS(SELECT 1 FROM seller_packaging_pickups WHERE seller_id=$1 AND pickup_location=$2)`, seller, pickup).Scan(&valid)
	if err == nil && !valid {
		return ports.ErrShippingInput
	}
	return err
}

func (r *MarketplaceRepository) SaveAdditionalPackingPickup(ctx context.Context, actor, seller int64, pickup, pin, reason string) error {
	if len(strings.TrimSpace(reason)) < 4 || pickup == "" || len(pickup) > 100 || !domain.IsValidIndianPostalCode(pin) {
		return ports.ErrShippingInput
	}
	return WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		user, err := marketplaceIdentity(ctx, tx, actor)
		if err != nil {
			return err
		}
		if user.role != "super_admin" {
			return ports.ErrForbidden
		}
		if _, err := tx.Exec(ctx, `SELECT id FROM sellers WHERE id=$1 FOR UPDATE`, seller); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO seller_packaging_pickups(seller_id,pickup_location,postal_code,verified_by) VALUES($1,$2,$3,$4)
			ON CONFLICT(seller_id,pickup_location) DO UPDATE SET postal_code=excluded.postal_code,verified_by=excluded.verified_by`, seller, pickup, pin, actor); err != nil {
			return err
		}
		return marketplaceAudit(ctx, tx, actor, 0, "shipping_additional_pickup_verified", reason)
	})
}
