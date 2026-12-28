CREATE TABLE IF NOT EXISTS customer_product_alerts (
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    alert_kind text NOT NULL DEFAULT 'stock'
        CHECK (alert_kind IN ('stock')),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, product_id, alert_kind)
);

CREATE INDEX IF NOT EXISTS customer_product_alerts_active
    ON customer_product_alerts(product_id, alert_kind)
    WHERE active;

CREATE OR REPLACE FUNCTION marketplace_back_in_stock_alert() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE product_slug text; product_name text; alert record; event_source_key text;
BEGIN
    IF NEW.available_quantity <= 0 OR OLD.available_quantity > 0 THEN
        RETURN NEW;
    END IF;
    SELECT p.slug, p.name INTO product_slug, product_name
    FROM product_variants v JOIN products p ON p.id = v.product_id
    WHERE v.id = NEW.variant_id;
    IF product_slug IS NULL THEN
        RETURN NEW;
    END IF;
    event_source_key := 'stock-alert:' || NEW.variant_id || ':' || to_char(COALESCE(NEW.updated_at, now()), 'YYYYMMDDHH24MISSMS');
    FOR alert IN
        SELECT user_id, product_id
        FROM customer_product_alerts
        WHERE product_id = (SELECT product_id FROM product_variants WHERE id = NEW.variant_id)
          AND alert_kind = 'stock' AND active
    LOOP
        INSERT INTO notifications(user_id, kind, event_type, title, body, link_url, source_key, metadata)
        VALUES (
            alert.user_id, 'product', 'product.back_in_stock', 'Back in stock',
            product_name || ' is available again. Open it before this batch sells out.',
            '/products/' || product_slug, event_source_key || ':' || alert.user_id,
            jsonb_build_object('product_id', alert.product_id, 'variant_id', NEW.variant_id)
        ) ON CONFLICT(user_id, source_key) WHERE source_key IS NOT NULL DO NOTHING;
        UPDATE customer_product_alerts
        SET active = false, updated_at = now()
        WHERE user_id = alert.user_id AND product_id = alert.product_id AND alert_kind = 'stock';
    END LOOP;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS customer_product_back_in_stock ON inventory_stock;
CREATE TRIGGER customer_product_back_in_stock
    AFTER UPDATE OF available_quantity ON inventory_stock
    FOR EACH ROW EXECUTE FUNCTION marketplace_back_in_stock_alert();
