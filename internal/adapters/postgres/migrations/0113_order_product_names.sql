-- Never use a product's current seller to determine who owns a sale.
CREATE OR REPLACE VIEW order_product_display AS
SELECT oi.id, oi.order_id, oi.seller_id, oi.sku, oi.quantity, oi.unit_price_cents, oi.line_total_cents,
       COALESCE(p.slug,'') AS slug,
       COALESCE(CASE WHEN p.id IS NULL OR (lower(trim(oi.product_name)) NOT IN ('default','default variant','standard') AND lower(trim(oi.product_name))<>lower(trim(v.name))) THEN NULLIF(trim(oi.product_name),'') END,NULLIF(trim(p.name),''),oi.sku) ||
         CASE WHEN p.id IS NOT NULL AND lower(trim(v.name)) NOT IN ('','default','default variant','standard')
              AND position(lower(trim(v.name)) in lower(CASE WHEN lower(trim(oi.product_name))=lower(trim(v.name)) THEN p.name ELSE oi.product_name END))=0
              THEN ' · '||trim(v.name) ELSE '' END AS name,
       COALESCE(NULLIF(NULLIF(trim(p.image_url),''),'/assets/images/product-unavailable.svg'),
         (SELECT NULLIF(pm.public_url,'') FROM product_media pm WHERE pm.product_id=p.id
           AND pm.status='ready' AND pm.visibility='public' AND pm.content_type LIKE 'image/%'
           ORDER BY pm.id DESC LIMIT 1),'/assets/images/product-unavailable.svg') AS image
FROM order_items oi
LEFT JOIN product_variants v ON v.id=oi.variant_id
LEFT JOIN products p ON p.id=v.product_id AND p.seller_id=oi.seller_id;
