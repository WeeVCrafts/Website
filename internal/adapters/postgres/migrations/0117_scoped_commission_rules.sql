-- Scoped commission exceptions are kept separate from the legacy marketplace
-- rules so older readers cannot accidentally treat a product or seller rule as
-- a global rule.
CREATE TABLE IF NOT EXISTS seller_commission_rules (
    id BIGSERIAL PRIMARY KEY,
    seller_id BIGINT NOT NULL REFERENCES sellers(id) ON DELETE CASCADE,
    percentage_basis_points INTEGER NOT NULL CHECK (percentage_basis_points BETWEEN 900 AND 1500),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    effective_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    reason TEXT NOT NULL DEFAULT '',
    created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (seller_id)
);

CREATE TABLE IF NOT EXISTS product_commission_rules (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    seller_id BIGINT NOT NULL REFERENCES sellers(id) ON DELETE CASCADE,
    percentage_basis_points INTEGER NOT NULL CHECK (percentage_basis_points BETWEEN 900 AND 1500),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    effective_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    reason TEXT NOT NULL DEFAULT '',
    created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (product_id, seller_id)
);

CREATE INDEX IF NOT EXISTS seller_commission_rules_active_idx
    ON seller_commission_rules (seller_id, active, effective_at DESC);
CREATE INDEX IF NOT EXISTS product_commission_rules_active_idx
    ON product_commission_rules (product_id, seller_id, active, effective_at DESC);

-- The settled marketplace standard is 15%. Category, seller and product
-- exceptions remain bounded to 9–15%; old 9% global data must not become the
-- fallback for new orders.
INSERT INTO commission_rules (name, category_slug, percentage_basis_points, active)
VALUES ('Default marketplace commission', NULL, 1500, TRUE)
ON CONFLICT (name) DO UPDATE
SET category_slug = NULL, percentage_basis_points = 1500, active = TRUE, updated_at = NOW();

ALTER TABLE order_items
    ADD COLUMN IF NOT EXISTS checkout_commission_source TEXT NOT NULL DEFAULT 'legacy';

CREATE OR REPLACE FUNCTION marketplace_commission_rule(p_product BIGINT, p_seller BIGINT)
RETURNS TABLE(rule_id BIGINT, percentage_basis_points INTEGER, source TEXT)
LANGUAGE SQL STABLE AS $$
    WITH product AS (
        SELECT p.id, p.seller_id, p.category_slug
        FROM products p
        WHERE p.id = p_product AND p.seller_id = p_seller
    ), candidates AS (
        SELECT r.id, r.percentage_basis_points, 'product'::text AS source, 1 AS priority
        FROM product_commission_rules r JOIN product p ON p.id = r.product_id AND p.seller_id = r.seller_id
        WHERE r.active AND r.effective_at <= NOW()
        UNION ALL
        SELECT r.id, r.percentage_basis_points, 'seller'::text, 2
        FROM seller_commission_rules r JOIN product p ON p.seller_id = r.seller_id
        WHERE r.active AND r.effective_at <= NOW()
        UNION ALL
        SELECT r.id, r.percentage_basis_points, 'category'::text, 3
        FROM commission_rules r JOIN product p ON p.category_slug = r.category_slug
        WHERE r.active AND r.category_slug IS NOT NULL
          AND r.percentage_basis_points BETWEEN 900 AND 1500
        UNION ALL
        SELECT r.id, r.percentage_basis_points, 'default'::text, 4
        FROM commission_rules r
        WHERE r.active AND r.category_slug IS NULL AND r.percentage_basis_points BETWEEN 900 AND 1500
        UNION ALL
        SELECT 0::BIGINT, 1500, 'default'::text, 5
    )
    SELECT c.id, c.percentage_basis_points, c.source
    FROM candidates c
    ORDER BY c.priority, c.id DESC
    LIMIT 1
$$;

UPDATE order_items oi
SET checkout_commission_source = CASE
    WHEN oi.checkout_commission_rule_id IS NULL THEN 'legacy'
    ELSE 'category'
END
WHERE oi.checkout_commission_source = 'legacy' AND oi.checkout_commission_rule_id IS NOT NULL;
