-- Allocate a seller's checkout quote once across its active outbound packages.
-- Each package keeps its original quote snapshot for carrier selection and audit.
DROP MATERIALIZED VIEW mv_shipping_margin_metrics;

CREATE MATERIALIZED VIEW mv_shipping_margin_metrics AS
WITH grouped_packages AS (
    SELECT p.seller_id, p.courier, p.weight_grams,
           COUNT(*) OVER seller_order AS parcel_count,
           ROW_NUMBER() OVER (PARTITION BY p.order_id,p.seller_id ORDER BY p.id) AS parcel_number,
           COALESCE(NULLIF((d.estimate->>'rate_cents')::bigint,0),
                    MAX(NULLIF(p.checkout_rate_cents,0)) OVER seller_order) AS seller_quote
    FROM marketplace_packages p
    LEFT JOIN order_delivery_decisions d ON d.order_id=p.order_id AND d.seller_id=p.seller_id
    WHERE p.delivery_method='shiprocket' AND p.status<>'cancelled' AND p.replacement_claim_id IS NULL
    WINDOW seller_order AS (PARTITION BY p.order_id,p.seller_id)
), allocated AS (
    SELECT *, seller_quote / parcel_count +
           CASE WHEN parcel_number <= seller_quote % parcel_count THEN 1 ELSE 0 END AS parcel_quote
    FROM grouped_packages
)
SELECT p.seller_id, s.display_name AS seller_name,
       COALESCE(NULLIF(p.courier,''),'Unassigned') AS courier,
       COUNT(*)::bigint AS package_count,
       COALESCE(SUM(p.parcel_quote),0)::bigint AS total_quoted_cents,
       COALESCE(ROUND(AVG(p.parcel_quote)),0)::bigint AS avg_quoted_cents,
       COALESCE(ROUND(AVG(p.weight_grams)),0)::bigint AS avg_weight_grams
FROM allocated p
JOIN sellers s ON s.id=p.seller_id
GROUP BY p.seller_id, s.display_name, 3;

CREATE UNIQUE INDEX mv_shipping_margin_metrics_pk
    ON mv_shipping_margin_metrics (seller_id, courier);
