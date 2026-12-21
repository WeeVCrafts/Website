package postgres

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/wecratfs/commerce/internal/observability"
	"github.com/wecratfs/commerce/internal/ports"
)

// Drafts only. Never use these guesses for checkout, stock or a courier booking.
func starterParcel(name string) ports.Parcel {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "bouquet"):
		return ports.Parcel{WeightGrams: 500, LengthCM: 45, WidthCM: 20, HeightCM: 15}
	case strings.Contains(n, "idol"):
		return ports.Parcel{WeightGrams: 1500, LengthCM: 30, WidthCM: 25, HeightCM: 20}
	default:
		return ports.Parcel{WeightGrams: 500, LengthCM: 25, WidthCM: 20, HeightCM: 10}
	}
}

func (r *MarketplaceRepository) packingDrafts(ctx context.Context, seller int64, data *ports.SellerParcelSetup) error {
	data.BoxStarters = []ports.BoxStarter{
		{Name: "Compact", L: 25, W: 20, H: 10, Tare: 100, Filler: 20, MaxGross: 1500},
		{Name: "Padded", L: 30, W: 25, H: 20, Tare: 200, Filler: 80, MaxGross: 3000},
		{Name: "Long", L: 45, W: 20, H: 15, Tare: 180, Filler: 40, MaxGross: 2000},
	}
	if data.MissingVariants == 0 {
		return nil
	}
	rows, err := r.pool.Query(ctx, `SELECT v.id,p.name,v.sku FROM product_variants v JOIN products p ON p.id=v.product_id
 JOIN marketplace_variant_parcels m ON m.variant_id=v.id WHERE p.seller_id=$1 AND p.status<>'archived' AND v.status='active'
 AND (m.shipping_weight_g<100 OR least(m.shipping_length_cm,m.shipping_width_cm,m.shipping_height_cm)<1)
 ORDER BY v.id LIMIT 25`, seller)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d ports.ParcelDraft
		if err := rows.Scan(&d.Variant, &d.Product, &d.SKU); err != nil {
			return err
		}
		d.Parcel = starterParcel(d.Product)
		data.Drafts = append(data.Drafts, d)
	}
	return rows.Err()
}

// Seller-only remediation cannot overwrite an already measured option.
func (r *MarketplaceRepository) ConfirmMissingParcel(ctx context.Context, actor, variant int64, p ports.Parcel) (saveErr error) {
	defer func() { observability.Observe(observability.PackingSave, saveErr) }()
	if !p.Valid() || p.WeightGrams < 100 || variant <= 0 {
		return ports.ErrShippingInput
	}
	return WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		seller, err := sellerParcelOwner(ctx, tx, actor)
		if err != nil {
			return err
		}
		var id int64
		err = tx.QueryRow(ctx, `SELECT v.id FROM product_variants v JOIN products p ON p.id=v.product_id JOIN sellers s ON s.id=p.seller_id
 WHERE v.id=$1 AND s.id=$2 AND s.status='active' AND v.status='active' AND p.status<>'archived' FOR UPDATE OF v,p`, variant, seller).Scan(&id)
		if err == pgx.ErrNoRows {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE product_variants v SET shipping_weight_g=$2,shipping_length_cm=$3,shipping_width_cm=$4,shipping_height_cm=$5,updated_at=now()
 FROM marketplace_variant_parcels m WHERE v.id=$1 AND m.variant_id=v.id AND (m.shipping_weight_g<100 OR least(m.shipping_length_cm,m.shipping_width_cm,m.shipping_height_cm)<1)`, id, p.WeightGrams, p.LengthCM, p.WidthCM, p.HeightCM)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ports.ErrFulfillmentConflict
		}
		return auditSellerParcel(ctx, tx, actor, seller, "confirmed", map[string]any{"variant_id": id, "packed": p})
	})
}
