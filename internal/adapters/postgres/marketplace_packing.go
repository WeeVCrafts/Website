package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	domain "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

func (r *MarketplaceRepository) confirmCheckoutPacking(ctx context.Context, tx pgx.Tx, actor, order int64, a marketplaceActor, command ports.MarketplaceCommand) error {
	if a.role != "seller" || a.seller != command.SellerID {
		return ports.ErrForbidden
	}
	var raw []byte
	var stage, pickup, pin string
	var revision int64
	var policy bool
	err := tx.QueryRow(ctx, `SELECT d.estimate->'packages',sf.lifecycle_status,sf.revision,
		d.estimate->>'pickup_location',d.estimate->>'pickup_postal_code',o.policy_snapshot ? 'return_policy_version'
		FROM orders o JOIN seller_fulfillments sf ON sf.order_id=o.id
		JOIN order_delivery_decisions d ON d.order_id=sf.order_id AND d.seller_id=sf.seller_id
		WHERE o.id=$1 AND sf.seller_id=$2 AND d.decision='shiprocket' AND d.estimate ? 'packages' FOR UPDATE OF sf`,
		order, a.seller).Scan(&raw, &stage, &revision, &pickup, &pin, &policy)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ErrInvalidState
	}
	if err != nil {
		return err
	}
	var plan []ports.CheckoutParcel
	if err := json.Unmarshal(raw, &plan); err != nil {
		return err
	}
	if len(plan) == 0 || len(plan) > 32 {
		return ports.ErrInvalidState
	}
	if command.Action == "confirm_packing_plan" && (stage == "ready_to_ship" || stage == "shipped" || stage == "delivered") {
		var count int
		err := tx.QueryRow(ctx, `SELECT count(*) FROM marketplace_packages WHERE order_id=$1 AND seller_id=$2 AND packing_plan_index IS NOT NULL`, order, a.seller).Scan(&count)
		if err != nil {
			return err
		}
		if count == len(plan) {
			return nil
		}
	}
	if revision != command.Revision || (stage != "new" && stage != "accepted" && stage != "packing") {
		return ports.ErrInvalidState
	}
	if command.Action == "clear_packing_measurement" {
		if command.Quantity < 1 || command.Quantity > len(plan) {
			return ports.ErrShippingInput
		}
		_, err := tx.Exec(ctx, `DELETE FROM checkout_packing_measurement_reviews WHERE order_id=$1 AND seller_id=$2 AND parcel_index=$3`, order, a.seller, command.Quantity)
		return err
	}
	if command.Action == "packing_plan_issue" {
		if len(strings.TrimSpace(command.Reason)) < 10 {
			return ports.ErrShippingInput
		}
		return marketplaceCase(ctx, tx, order, a.seller, 0, "seller_escalation", command.Reason)
	}
	if policy && len(strings.TrimSpace(command.QCEvidence)) < 10 {
		return ports.ErrShippingInput
	}
	reviews, err := readPackingMeasurementReviews(ctx, tx, order, a.seller, revision)
	if err != nil {
		return err
	}
	if command.PackingReviewKey != packingReviewKey(reviews) {
		return ports.ErrQuoteChanged
	}
	var canPack bool
	if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (
		SELECT 1 FROM marketplace_cancellations c JOIN order_items oi ON oi.id=c.order_item_id
		WHERE oi.order_id=$1 AND oi.seller_id=$2 AND c.status='requested'
	) AND NOT EXISTS (
		SELECT 1 FROM marketplace_packages WHERE order_id=$1 AND seller_id=$2 AND status<>'cancelled'
	)`, order, a.seller).Scan(&canPack); err != nil || !canPack {
		if err != nil {
			return err
		}
		return ports.ErrInvalidState
	}
	rows, err := tx.Query(ctx, `SELECT id,variant_id,quantity-cancelled_quantity FROM order_items
		WHERE order_id=$1 AND seller_id=$2 ORDER BY id FOR UPDATE`, order, a.seller)
	if err != nil {
		return err
	}
	remaining, ids := make(map[int64]int), make(map[int64]int64)
	for rows.Next() {
		var id, variant int64
		var quantity int
		if err = rows.Scan(&id, &variant, &quantity); err != nil {
			break
		}
		if quantity > 0 {
			remaining[variant], ids[variant] = quantity, id
		}
	}
	if err = errorsJoinRows(err, rows); err != nil {
		return err
	}
	cartons := make(map[int64]int)
	for i, parcel := range plan {
		if review, ok := reviews[i+1]; ok {
			if review.Expired {
				return ports.ErrQuoteChanged
			}
			parcel.Parcel = review.Parcel
			parcel.Days = review.Days
		}
		if !parcel.Parcel.Valid() || parcel.Parcel.WeightGrams < 100 || parcel.CourierID <= 0 || parcel.RateCents <= 0 || len(parcel.Plan.Items) == 0 {
			return ports.ErrShippingInput
		}
		parcelPickup, parcelPIN := parcel.Pickup, parcel.PickupPIN
		if parcelPickup == "" {
			parcelPickup, parcelPIN = pickup, pin
		}
		if parcelPickup == "" || !domain.IsValidIndianPostalCode(parcelPIN) {
			return ports.ErrShippingInput
		}
		ref := fmt.Sprintf("WC-P%d-%d-%d", order, a.seller, i+1)
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO marketplace_packages(order_id,seller_id,reference,pickup_location,
			weight_grams,length_cm,width_cm,height_cm,requested_by,checkout_courier_id,checkout_rate_cents,
			packing_plan_index,checkout_transit_days,pickup_address_snapshot)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,jsonb_build_object('label',$4::text,'postal_code',$14::text))
			RETURNING id`, order, a.seller, ref, parcelPickup, parcel.Parcel.WeightGrams, parcel.Parcel.LengthCM,
			parcel.Parcel.WidthCM, parcel.Parcel.HeightCM, actor, parcel.CourierID, parcel.RateCents, i+1, parcel.Days, parcelPIN).Scan(&id)
		if err != nil {
			return err
		}
		for _, variant := range slices.Sorted(maps.Keys(parcel.Plan.Items)) {
			quantity := parcel.Plan.Items[variant]
			if quantity < 1 || quantity > remaining[variant] {
				return ports.ErrInvalidState
			}
			remaining[variant] -= quantity
			if _, err := tx.Exec(ctx, `INSERT INTO marketplace_package_items(package_id,order_item_id,quantity) VALUES($1,$2,$3)`, id, ids[variant], quantity); err != nil {
				return err
			}
		}
		if parcel.Plan.CartonID != 0 {
			cartons[parcel.Plan.CartonID]++
		}
		if _, err := tx.Exec(ctx, `SELECT marketplace_enqueue('book_package',$1,'book:'||$1::bigint)`, id); err != nil {
			return err
		}
	}
	for _, quantity := range remaining {
		if quantity != 0 {
			return ports.ErrInvalidState
		}
	}
	for _, carton := range slices.Sorted(maps.Keys(cartons)) {
		var stock *int
		if err := tx.QueryRow(ctx, `SELECT stock FROM seller_packaging_cartons WHERE id=$1 AND seller_id=$2 FOR UPDATE`, carton, a.seller).Scan(&stock); err != nil {
			return err
		}
		if stock == nil {
			continue
		}
		count := cartons[carton]
		tag, err := tx.Exec(ctx, `DELETE FROM checkout_carton_reservations WHERE order_id=$1 AND carton_id=$2 AND quantity=$3`, order, carton, count)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 || *stock < count {
			return ports.ErrInvalidState
		}
		if _, err := tx.Exec(ctx, `UPDATE seller_packaging_cartons SET stock=stock-$2 WHERE id=$1`, carton, count); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE seller_fulfillments SET lifecycle_status='ready_to_ship',status='packing',
		accepted_at=COALESCE(accepted_at,now()),qc_evidence=$3,revision=revision+1,updated_by=$4,updated_at=now(),
		pickup_confirmed_at=COALESCE(pickup_confirmed_at,now()),pickup_address_snapshot=jsonb_build_object('label',$5::text,'postal_code',$6::text)
		WHERE order_id=$1 AND seller_id=$2`, order, a.seller, command.QCEvidence, actor, pickup, pin); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO marketplace_history(order_id,seller_id,system,from_status,to_status,actor_id)
		VALUES($1,$2,'seller',$3,'ready_to_ship',$4)`, order, a.seller, stage, actor)
	return err
}
