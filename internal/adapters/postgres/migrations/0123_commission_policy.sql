-- Commission rules remain available for future commercial models, while the
-- current launch policy explicitly disables platform commission for new orders.
ALTER TABLE marketplace_policy_settings
    ADD COLUMN IF NOT EXISTS commission_disabled BOOLEAN NOT NULL DEFAULT TRUE;

CREATE OR REPLACE FUNCTION marketplace_commission_rule(p_product BIGINT, p_seller BIGINT)
RETURNS TABLE(rule_id BIGINT, percentage_basis_points INTEGER, source TEXT)
LANGUAGE SQL STABLE AS $$
    SELECT 0::BIGINT, 0, 'disabled'::text
    WHERE EXISTS (
        SELECT 1 FROM marketplace_policy_settings WHERE id AND commission_disabled
    )
    UNION ALL
    SELECT c.id, c.percentage_basis_points, c.source
    FROM (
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
    ) c
    WHERE NOT EXISTS (
        SELECT 1 FROM marketplace_policy_settings WHERE id AND commission_disabled
    )
$$;
