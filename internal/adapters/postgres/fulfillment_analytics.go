package postgres

import (
	"context"
	"github.com/wecratfs/commerce/internal/ports"
)

func (r *MarketplaceRepository) LoadFulfillmentAnalytics(ctx context.Context) (ports.FulfillmentAnalytics, error) {
	var out ports.FulfillmentAnalytics
	rows, err := r.pool.Query(ctx, `SELECT courier,destination_state,total_shipments,delivered_count,ndr_count,rto_count,avg_transit_hours,on_time_count,edd_tracked_count
		FROM mv_courier_lane_metrics ORDER BY total_shipments DESC, courier LIMIT 30`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var m ports.CourierLaneMetric
		if err = rows.Scan(&m.Courier, &m.DestinationState, &m.TotalShipments, &m.DeliveredCount, &m.NDRCount, &m.RTOCount, &m.AvgTransitHours, &m.OnTimeCount, &m.EDDTrackedCount); err != nil {
			break
		}
		out.CourierLanes = append(out.CourierLanes, m)
	}
	if err = errorsJoinRows(err, rows); err != nil {
		return out, err
	}

	slaRows, err := r.pool.Query(ctx, `SELECT seller_id,seller_name,total_orders,accepted_count,median_accept_hours,median_handover_hours,overdue_24h_count,escalated_48h_count
		FROM mv_seller_sla_metrics ORDER BY total_orders DESC, seller_id LIMIT 30`)
	if err != nil {
		return out, err
	}
	for slaRows.Next() {
		var m ports.SellerSLAMetric
		if err = slaRows.Scan(&m.SellerID, &m.SellerName, &m.TotalOrders, &m.AcceptedCount, &m.MedianAcceptHours, &m.MedianHandoverHrs, &m.Overdue24hCount, &m.Escalated48hCount); err != nil {
			break
		}
		out.SellerSLAs = append(out.SellerSLAs, m)
	}
	if err = errorsJoinRows(err, slaRows); err != nil {
		return out, err
	}

	marginRows, err := r.pool.Query(ctx, `SELECT seller_id,seller_name,courier,package_count,total_quoted_cents,avg_quoted_cents,avg_weight_grams
		FROM mv_shipping_margin_metrics ORDER BY package_count DESC, seller_id LIMIT 30`)
	if err != nil {
		return out, err
	}
	for marginRows.Next() {
		var m ports.ShippingMarginMetric
		if err = marginRows.Scan(&m.SellerID, &m.SellerName, &m.Courier, &m.PackageCount, &m.TotalQuotedCents, &m.AvgQuotedCents, &m.AvgWeightGrams); err != nil {
			break
		}
		out.ShippingMargins = append(out.ShippingMargins, m)
	}
	return out, errorsJoinRows(err, marginRows)
}
