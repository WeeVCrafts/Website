-- Never use a product's current seller to determine who owns a sale.
CREATE VIEW order_product_display AS
SELECT oi.id, oi.order_id, oi.seller_id, oi.sku, oi.quantity, oi.unit_price_cents, oi.line_total_cents,
       COALESCE(p.slug,'') AS slug,
       COALESCE(NULLIF(trim(oi.product_name),''),NULLIF(trim(p.name),''),oi.sku) ||
         CASE WHEN p.id IS NOT NULL AND lower(trim(v.name)) NOT IN ('','default','default variant','standard')
              AND position(lower(trim(v.name)) in lower(oi.product_name))=0
              THEN ' · '||trim(v.name) ELSE '' END AS name,
       COALESCE(NULLIF(NULLIF(trim(p.image_url),''),'/assets/images/product-unavailable.svg'),
         (SELECT NULLIF(pm.public_url,'') FROM product_media pm WHERE pm.product_id=p.id
           AND pm.status='ready' AND pm.visibility='public' AND pm.content_type LIKE 'image/%'
           ORDER BY pm.id DESC LIMIT 1),'/assets/images/product-unavailable.svg') AS image
FROM order_items oi
LEFT JOIN product_variants v ON v.id=oi.variant_id
LEFT JOIN products p ON p.id=v.product_id AND p.seller_id=oi.seller_id;

ALTER TABLE transactional_whatsapp ADD COLUMN retry_at timestamptz;
-- A notification is already visible in-app. Reuse the normal email job key
-- so a late provider failure never creates a second email for the same notice.
CREATE FUNCTION order_whatsapp_email_backup() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.category='order' AND NEW.event_type IN (
  'order.paid_seller','order.confirmed_by_seller','package.shipped','package.dispatched',
  'package.delivered','package.delivered_seller','cancellation.completed')
 AND (NEW.delivery_status='failed' OR NEW.status IN ('rejected','uncertain')) THEN
  PERFORM marketplace_enqueue('transactional_email',NEW.notification_id,'notification-email:'||NEW.notification_id);
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER order_whatsapp_email_backup AFTER UPDATE OF status,delivery_status ON transactional_whatsapp
 FOR EACH ROW WHEN (OLD.status IS DISTINCT FROM NEW.status OR OLD.delivery_status IS DISTINCT FROM NEW.delivery_status)
 EXECUTE FUNCTION order_whatsapp_email_backup();
