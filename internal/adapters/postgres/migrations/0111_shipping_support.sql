-- Keep the gross courier quote for booking and reconciliation. Support is
-- included in discount_cents and shipping_discount_cents, never in seller fees.
ALTER TABLE orders ADD COLUMN shipping_support_cents bigint NOT NULL DEFAULT 0
 CHECK (shipping_support_cents BETWEEN 0 AND LEAST(10000,shipping_cents,discount_cents));
ALTER TABLE order_items ADD COLUMN checkout_commission_bps integer CHECK (checkout_commission_bps BETWEEN 0 AND 10000),
 ADD COLUMN checkout_commission_rule_id bigint;

-- Protect orders awaiting payment from the default rate transition.
UPDATE order_items oi SET checkout_commission_bps=coalesce(rule.percentage_basis_points,0),
 checkout_commission_rule_id=rule.id
FROM orders o, product_variants v JOIN products p ON p.id=v.product_id
LEFT JOIN LATERAL (
 SELECT id,percentage_basis_points FROM commission_rules
 WHERE active AND (category_slug IS NULL OR category_slug=p.category_slug)
 ORDER BY (category_slug IS NOT NULL) DESC,id DESC LIMIT 1
) rule ON true
WHERE oi.order_id=o.id AND oi.variant_id=v.id AND o.status='pending_payment' AND o.seller_finance_snapshot IS NULL;

INSERT INTO commission_rules(name,category_slug,percentage_basis_points,active)
VALUES ('Default marketplace commission',NULL,1500,true)
ON CONFLICT (name) DO UPDATE SET percentage_basis_points=1500,updated_at=now()
WHERE commission_rules.category_slug IS NULL;
