-- A courier may send the transit scan without sending pickup first.
-- Keep the original notification key to deduplicate repeated scans.
CREATE FUNCTION order_first_transit_notice() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF EXISTS (SELECT 1 FROM marketplace_packages WHERE id=NEW.marketplace_package_id AND delivery_method='shiprocket')
 AND NOT EXISTS (SELECT 1 FROM notifications WHERE user_id=NEW.user_id
  AND source_key='sms-package:'||NEW.marketplace_package_id||':picked_up') THEN
  NEW.event_type := 'package.shipped';
  NEW.title := 'Package shipped';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER order_first_transit_notice BEFORE INSERT ON notifications
 FOR EACH ROW WHEN (NEW.event_type='package.in_transit' AND NEW.marketplace_package_id IS NOT NULL)
 EXECUTE FUNCTION order_first_transit_notice();

CREATE FUNCTION legacy_fulfillment_email_backup() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM marketplace_enqueue('transactional_email',NEW.notification_id,'notification-email:'||NEW.notification_id);
 RETURN NEW;
END $$;
CREATE TRIGGER legacy_fulfillment_email_backup AFTER UPDATE OF status,delivery_status ON transactional_whatsapp
 FOR EACH ROW WHEN (NEW.event_type IN ('fulfillment.shipped','fulfillment.delivered','fulfillment.delivered_seller')
 AND (NEW.delivery_status='failed' OR NEW.status IN ('rejected','uncertain'))
 AND (OLD.status IS DISTINCT FROM NEW.status OR OLD.delivery_status IS DISTINCT FROM NEW.delivery_status))
 EXECUTE FUNCTION legacy_fulfillment_email_backup();
