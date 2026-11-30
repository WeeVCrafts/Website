CREATE MATERIALIZED VIEW IF NOT EXISTS mv_courier_lane_metrics AS
SELECT
    COALESCE(NULLIF(p.courier, ''), 'Unassigned') AS courier,
    COALESCE(NULLIF(o.address_snapshot->>'state', ''), 'Unknown') AS destination_state,
    COUNT(*)::bigint AS total_shipments,
    COUNT(*) FILTER (WHERE p.status = 'delivered')::bigint AS delivered_count,
    COUNT(*) FILTER (WHERE p.status = 'ndr' OR EXISTS (
        SELECT 1 FROM marketplace_cases c WHERE c.package_id = p.id AND c.kind = 'ndr'
    ))::bigint AS ndr_count,
    COUNT(*) FILTER (WHERE p.status = 'rto' OR EXISTS (
        SELECT 1 FROM marketplace_cases c WHERE c.package_id = p.id AND c.kind = 'rto'
    ))::bigint AS rto_count,
    COALESCE(ROUND(AVG(EXTRACT(EPOCH FROM (p.delivered_at - sf.handover_at)) / 3600.0)
        FILTER (WHERE p.delivered_at IS NOT NULL AND sf.handover_at IS NOT NULL AND p.delivered_at >= sf.handover_at)::numeric, 1), 0)::double precision AS avg_transit_hours,
    COUNT(*) FILTER (WHERE p.delivered_at IS NOT NULL AND p.estimated_delivery_at IS NOT NULL AND p.delivered_at <= p.estimated_delivery_at)::bigint AS on_time_count,
    COUNT(*) FILTER (WHERE p.delivered_at IS NOT NULL AND p.estimated_delivery_at IS NOT NULL)::bigint AS edd_tracked_count
FROM marketplace_packages p
JOIN orders o ON o.id = p.order_id
LEFT JOIN seller_fulfillments sf ON sf.order_id = p.order_id AND sf.seller_id = p.seller_id
WHERE p.delivery_method = 'shiprocket' AND p.status <> 'cancelled'
GROUP BY 1, 2;

CREATE UNIQUE INDEX IF NOT EXISTS mv_courier_lane_metrics_pk
    ON mv_courier_lane_metrics (courier, destination_state);

CREATE MATERIALIZED VIEW IF NOT EXISTS mv_seller_sla_metrics AS
SELECT
    s.id AS seller_id,
    s.display_name AS seller_name,
    COUNT(DISTINCT sf.order_id)::bigint AS total_orders,
    COUNT(DISTINCT sf.order_id) FILTER (WHERE sf.accepted_at IS NOT NULL)::bigint AS accepted_count,
    COALESCE(ROUND((PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM (sf.accepted_at - o.created_at)) / 3600.0)
        FILTER (WHERE sf.accepted_at IS NOT NULL AND sf.accepted_at >= o.created_at))::numeric, 1), 0)::double precision AS median_accept_hours,
    COALESCE(ROUND((PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM (sf.handover_at - o.created_at)) / 3600.0)
        FILTER (WHERE sf.handover_at IS NOT NULL AND sf.handover_at >= o.created_at))::numeric, 1), 0)::double precision AS median_handover_hours,
    COUNT(DISTINCT sf.order_id) FILTER (WHERE sf.reminded_at IS NOT NULL)::bigint AS overdue_24h_count,
    COUNT(DISTINCT sf.order_id) FILTER (WHERE EXISTS (
        SELECT 1 FROM marketplace_cases c WHERE c.order_id = sf.order_id AND c.seller_id = sf.seller_id AND c.kind = 'seller_escalation'
    ))::bigint AS escalated_48h_count
FROM sellers s
LEFT JOIN seller_fulfillments sf ON sf.seller_id = s.id
LEFT JOIN orders o ON o.id = sf.order_id AND o.workflow_version = 2 AND o.status IN ('paid','processing','shipped','delivered')
WHERE s.status = 'active'
GROUP BY s.id, s.display_name;

CREATE UNIQUE INDEX IF NOT EXISTS mv_seller_sla_metrics_pk
    ON mv_seller_sla_metrics (seller_id);

CREATE MATERIALIZED VIEW IF NOT EXISTS mv_shipping_margin_metrics AS
SELECT
    p.seller_id,
    s.display_name AS seller_name,
    COALESCE(NULLIF(p.courier, ''), 'Unassigned') AS courier,
    COUNT(*)::bigint AS package_count,
    COALESCE(SUM(CASE WHEN p.checkout_rate_cents > 0 THEN p.checkout_rate_cents
        ELSE COALESCE((d.estimate->>'rate_cents')::bigint, 0) END), 0)::bigint AS total_quoted_cents,
    COALESCE(ROUND(AVG(CASE WHEN p.checkout_rate_cents > 0 THEN p.checkout_rate_cents
        ELSE NULLIF((d.estimate->>'rate_cents')::bigint, 0) END)::numeric, 0), 0)::bigint AS avg_quoted_cents,
    COALESCE(ROUND(AVG(p.weight_grams)::numeric, 0), 0)::bigint AS avg_weight_grams
FROM marketplace_packages p
JOIN sellers s ON s.id = p.seller_id
LEFT JOIN order_delivery_decisions d ON d.order_id = p.order_id AND d.seller_id = p.seller_id
WHERE p.delivery_method = 'shiprocket' AND p.status <> 'cancelled'
GROUP BY p.seller_id, s.display_name, 3;

CREATE UNIQUE INDEX IF NOT EXISTS mv_shipping_margin_metrics_pk
    ON mv_shipping_margin_metrics (seller_id, courier);
