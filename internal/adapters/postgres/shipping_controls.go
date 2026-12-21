package postgres

import (
	"context"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/wecratfs/commerce/internal/observability"
	"github.com/wecratfs/commerce/internal/ports"
)

// Cancellation holds the order lock. Legacy orders without seller quotes retain
// the full-order rule. Never refund freight twice or refund dispatched parcels.
const sellerCancellationShipping = `
SELECT CASE WHEN NOT EXISTS(SELECT FROM order_items WHERE order_id=o.id AND (a.paid IS NULL OR seller_id=$2) AND quantity>cancelled_quantity)
 AND NOT EXISTS(SELECT FROM marketplace_packages WHERE order_id=o.id AND (a.paid IS NULL OR seller_id=$2)
 AND status IN ('picked_up','in_transit','out_for_delivery','delivered','ndr','rto'))
 THEN greatest(0,least(o.shipping_cents-coalesce(o.shipping_discount_cents,0)-r.all_paid,
 coalesce(a.paid-r.seller_paid,o.shipping_cents-coalesce(o.shipping_discount_cents,0)-r.all_paid)))
 ELSE 0 END
FROM orders o LEFT JOIN seller_shipping_allocations a ON a.order_id=o.id AND a.seller_id=$2
CROSS JOIN LATERAL (SELECT coalesce(sum(shipping_cents),0) all_paid,
 coalesce(sum(shipping_cents) FILTER (WHERE seller_id=$2),0) seller_paid
 FROM marketplace_refunds WHERE order_id=o.id AND status<>'rejected') r WHERE o.id=$1`

// Caller holds the order lock through reservation. An unknown provider outcome
// keeps its reservation until reconciliation or definitive rejection.
func reserveFreight(ctx context.Context, tx pgx.Tx, id, freight int64) error {
	var limit, spent int64
	err := tx.QueryRow(ctx, `SELECT coalesce((d.estimate->>'rate_cents')::bigint,nullif(p.checkout_rate_cents,0),0),
 coalesce((SELECT sum(coalesce(q.revalidated_freight_cents,q.reserved_freight_cents,
 CASE WHEN q.awb<>'' OR q.pending_action='assign' THEN q.checkout_rate_cents ELSE 0 END))
 FROM marketplace_packages q WHERE q.order_id=p.order_id AND q.seller_id=p.seller_id AND q.id<>p.id
 AND q.status<>'cancelled' AND q.replacement_claim_id IS NULL),0)
 FROM marketplace_packages p LEFT JOIN order_delivery_decisions d ON d.order_id=p.order_id AND d.seller_id=p.seller_id
 WHERE p.id=$1 AND p.replacement_claim_id IS NULL`, id).Scan(&limit, &spent)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if limit == 0 {
		return nil
	}
	if freight <= 0 || freight > limit-spent {
		return ports.ErrCheckoutCourierChanged
	}
	_, err = tx.Exec(ctx, `UPDATE marketplace_packages SET reserved_freight_cents=$2 WHERE id=$1`, id, freight)
	return err
}

// Record one provider statement line. The reference is the invoice and line
// identifier together. A duplicate must match the original entry exactly.
func recordFreight(ctx context.Context, tx pgx.Tx, actor int64, c ports.MarketplaceCommand) error {
	if !validFreightKey.MatchString(c.Key) || !validFreightKey.MatchString(c.Tracking) || c.FreightCents < 1 || c.FreightCents > 100000000 {
		return ports.ErrShippingInput
	}
	switch c.Kind {
	case "invoice", "rto", "weight":
	case "credit":
		c.FreightCents = -c.FreightCents
	default:
		return ports.ErrShippingInput
	}
	rows, err := tx.Query(ctx, `SELECT id,order_id FROM marketplace_packages WHERE awb=$1 AND delivery_method='shiprocket' LIMIT 2 FOR UPDATE`, c.Tracking)
	if err != nil {
		return err
	}
	var id, order int64
	if !rows.Next() {
		rows.Close()
		return ports.ErrShippingInput
	}
	if err = rows.Scan(&id, &order); err != nil {
		rows.Close()
		return err
	}
	if rows.Next() {
		rows.Close()
		return ports.ErrShippingInput
	}
	if err = rows.Err(); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO shipment_freight_entries(package_id,reference,kind,amount_cents,actor_id)
 VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, id, c.Key, c.Kind, c.FreightCents, actor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exact bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM shipment_freight_entries WHERE package_id=$1 AND reference=$2 AND kind=$3 AND amount_cents=$4)`, id, c.Key, c.Kind, c.FreightCents).Scan(&exact); err != nil {
			return err
		}
		if !exact {
			return ports.ErrShippingInput
		}
		return nil
	}
	return marketplaceAudit(ctx, tx, actor, order, c.Action, fmt.Sprintf("Package %d %s %d paise", id, c.Kind, c.FreightCents))
}

var validFreightKey = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9./_-]{2,99}$`)

func (r *MarketplaceRepository) FreightOverview(ctx context.Context, actor int64) (ports.FreightOverview, error) {
	var f ports.FreightOverview
	a, err := marketplaceIdentity(ctx, r.readSource(), actor)
	if err != nil {
		return f, err
	}
	if a.role != "super_admin" {
		return f, ports.ErrForbidden
	}
	f.MonitoringSince, f.Activity = observability.Snapshot()
	err = r.readSource().QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE shipping_weight_g<100 OR least(shipping_length_cm,shipping_width_cm,shipping_height_cm)<1),
 count(pm.variant_id),(SELECT count(*) FROM seller_packaging_cartons WHERE active)
 FROM marketplace_variant_readiness v LEFT JOIN variant_packaging_measurements pm ON pm.variant_id=v.variant_id`).Scan(&f.Variants, &f.Missing, &f.Wrapped, &f.Cartons)
	if err != nil {
		return f, err
	}
	err = r.readSource().QueryRow(ctx, `SELECT count(*) FILTER(WHERE NOT invoiced),count(*) FILTER(WHERE weight_adjustment>0 OR invoiced AND billed>booked),
 count(*) FILTER(WHERE booked IS NULL OR material IS NULL),
 coalesce(sum(billed),0),coalesce(sum(material),0),coalesce(sum(weight_adjustment),0),coalesce(sum(booked),0),
 coalesce(sum(billed) FILTER(WHERE invoiced AND booked IS NOT NULL),0),coalesce(sum(booked) FILTER(WHERE invoiced),0)
 FROM freight_reconciliation`).Scan(&f.PendingInvoices, &f.Discrepancies, &f.MissingCosts, &f.Billed, &f.Material, &f.WeightCharges, &f.Booked, &f.MatchedBill, &f.MatchedBooking)
	if err != nil {
		return f, err
	}
	// Match whole seller orders only. Partial invoices would overstate the
	// contribution by counting the full customer payment against fewer parcels.
	err = r.readSource().QueryRow(ctx, `WITH complete AS (
 SELECT f.order_id,f.seller_id,sum(f.billed) AS cost
 FROM freight_reconciliation f
 GROUP BY f.order_id,f.seller_id HAVING bool_and(f.invoiced)
 AND NOT EXISTS(SELECT FROM marketplace_packages p WHERE p.order_id=f.order_id AND p.seller_id=f.seller_id AND p.status<>'cancelled' AND p.awb='')
 ), refunds AS (
 SELECT order_id,seller_id,sum(shipping_cents) amount FROM marketplace_refunds
 WHERE status='processed' GROUP BY order_id,seller_id
 )
 SELECT count(*),coalesce(sum(a.paid-coalesce(r.amount,0)),0),coalesce(sum(c.cost),0),coalesce(sum(a.quoted-a.paid),0)
 FROM complete c JOIN seller_shipping_allocations a USING(order_id,seller_id)
 LEFT JOIN refunds r USING(order_id,seller_id)`).Scan(&f.MatchedSellerOrders, &f.CustomerShipping, &f.CarrierCost, &f.ShippingDiscount)
	if err != nil {
		return f, err
	}
	rows, err := r.readSource().Query(ctx, `SELECT awb,courier,coalesce(booked,0),coalesce(billed,0),weight_adjustment,invoiced
 FROM freight_reconciliation WHERE NOT invoiced OR weight_adjustment>0 OR booked IS NULL OR billed>booked ORDER BY weight_adjustment DESC,id DESC LIMIT 30`)
	if err != nil {
		return f, err
	}
	defer rows.Close()
	for rows.Next() {
		var row ports.FreightReview
		if err = rows.Scan(&row.AWB, &row.Courier, &row.Booked, &row.Billed, &row.WeightCharges, &row.Invoiced); err != nil {
			return f, err
		}
		f.Review = append(f.Review, row)
	}
	return f, rows.Err()
}
