package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/wecratfs/commerce/internal/ports"
)

func (r *MarketplaceRepository) PreviewPackingMeasurement(ctx context.Context, actor int64, c ports.MarketplaceCommand, rates ports.DeliveryRatesGateway) error {
	if rates == nil || !c.Parcel.Valid() || c.WeightGrams < 100 || c.Quantity < 1 || c.Quantity > 32 {
		return ports.ErrShippingInput
	}
	seller, err := sellerParcelOwner(ctx, r.pool, actor)
	if err != nil {
		return err
	}
	if seller != c.SellerID {
		return ports.ErrForbidden
	}
	var order int64
	var destination, pickup, pickupPIN string
	var raw []byte
	err = r.pool.QueryRow(ctx, `SELECT o.id,o.address_snapshot->>'postal_code',d.estimate->>'pickup_location',
		d.estimate->>'pickup_postal_code',d.estimate->'packages'->($4::int-1)
		FROM orders o JOIN order_delivery_decisions d ON d.order_id=o.id
		JOIN seller_fulfillments sf ON sf.order_id=d.order_id AND sf.seller_id=d.seller_id
		WHERE o.order_number=$1 AND d.seller_id=$2 AND sf.revision=$3 AND marketplace_order_funded(o.id) AND
		      sf.lifecycle_status IN ('new','accepted','packing') AND d.decision='shiprocket' AND
		      d.estimate->'packages'->($4::int-1) IS NOT NULL`, c.Number, seller, c.Revision, c.Quantity).Scan(&order, &destination, &pickup, &pickupPIN, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ErrInvalidState
	}
	if err != nil {
		return err
	}
	var original ports.CheckoutParcel
	if err := json.Unmarshal(raw, &original); err != nil {
		return err
	}
	if original.PickupPIN != "" {
		pickup, pickupPIN = original.Pickup, original.PickupPIN
	}
	quoteCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	options, err := rates.DeliveryRates(quoteCtx, pickupPIN, destination, c.Parcel)
	if err != nil && !errors.Is(err, ports.ErrDeliveryUnavailable) {
		return err
	}
	for _, option := range options {
		days := transitDays(option)
		if option.ID != original.CourierID || option.RateCents <= 0 || option.RateCents > original.RateCents ||
			(original.Days > 0 && (days == 0 || days > original.Days)) {
			continue
		}
		quote, err := json.Marshal(ports.PackingMeasurementReview{Parcel: c.Parcel, RateCents: option.RateCents, Days: days})
		if err != nil {
			return err
		}
		return WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
			var valid bool
			err := tx.QueryRow(ctx, `SELECT marketplace_order_funded(o.id) AND sf.revision=$3 AND sf.lifecycle_status IN ('new','accepted','packing')
				FROM orders o JOIN seller_fulfillments sf ON sf.order_id=o.id WHERE o.id=$1 AND sf.seller_id=$2 FOR UPDATE OF o,sf`,
				order, seller, c.Revision).Scan(&valid)
			if err != nil {
				return err
			}
			if !valid {
				return ports.ErrInvalidState
			}
			if _, err := tx.Exec(ctx, `INSERT INTO checkout_packing_measurement_reviews(order_id,seller_id,parcel_index,revision,quote,expires_at)
				VALUES($1,$2,$3,$4,$5,now()+interval '5 minutes') ON CONFLICT(order_id,seller_id,parcel_index)
				DO UPDATE SET revision=excluded.revision,quote=excluded.quote,expires_at=excluded.expires_at`, order, seller, c.Quantity, c.Revision, quote); err != nil {
				return err
			}
			return marketplaceAudit(ctx, tx, actor, order, "packing_measurement_reviewed", fmt.Sprintf("Parcel %d measured for pickup %s", c.Quantity, pickup))
		})
	}
	return ports.ErrCheckoutCourierChanged
}

func readPackingMeasurementReviews(ctx context.Context, q deliveryQuery, order, seller, revision int64) (map[int]ports.PackingMeasurementReview, error) {
	rows, err := q.Query(ctx, `SELECT parcel_index,quote,expires_at<=now()
		FROM checkout_packing_measurement_reviews WHERE order_id=$1 AND seller_id=$2 AND revision=$3`, order, seller, revision)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int]ports.PackingMeasurementReview)
	for rows.Next() {
		var index int
		var raw []byte
		var expired bool
		if err := rows.Scan(&index, &raw, &expired); err != nil {
			return nil, err
		}
		var review ports.PackingMeasurementReview
		if err := json.Unmarshal(raw, &review); err != nil {
			return nil, err
		}
		review.Expired = expired
		result[index] = review
	}
	return result, rows.Err()
}

func packingReviewKey(reviews map[int]ports.PackingMeasurementReview) string {
	if len(reviews) == 0 {
		return ""
	}
	raw, _ := json.Marshal(reviews)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
