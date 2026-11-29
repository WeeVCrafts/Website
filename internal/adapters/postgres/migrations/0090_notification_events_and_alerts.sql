ALTER TABLE notifications
    ADD COLUMN IF NOT EXISTS event_type text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS metadata jsonb NOT NULL DEFAULT '{}'::jsonb;

UPDATE notifications
SET event_type = CASE title
    WHEN 'New paid order' THEN 'order.paid_seller'
    WHEN 'Order confirmed' THEN 'order.paid'
    WHEN 'Package packed' THEN 'package.packed'
    WHEN 'Package shipped' THEN 'package.shipped'
    WHEN 'Package in transit' THEN 'package.in_transit'
    WHEN 'Package out for delivery' THEN 'package.out_for_delivery'
    WHEN 'Package delivered' THEN 'package.delivered'
    WHEN 'Delivery needs attention' THEN 'package.ndr'
    WHEN 'Package returning to seller' THEN 'package.rto'
    WHEN 'Order acceptance overdue' THEN 'seller.acceptance_overdue'
    WHEN 'Cancellation requested' THEN 'cancellation.requested'
    WHEN 'Items cancelled' THEN 'cancellation.completed'
    WHEN 'Cancellation needs review' THEN 'cancellation.rejected'
    WHEN 'Refund pending' THEN 'refund.pending'
    WHEN 'Refund processed' THEN 'refund.processed'
    WHEN 'Seller details submitted' THEN 'seller.setup_submitted'
    WHEN 'Seller details approved' THEN 'seller.setup_approved'
    WHEN 'Seller details changes requested' THEN 'seller.setup_changes_requested'
    ELSE event_type
END
WHERE event_type = '';

CREATE OR REPLACE FUNCTION marketplace_package_notice_current(n notifications) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT CASE
   WHEN n.kind <> 'order' THEN true
   WHEN n.event_type IN ('package.packed','package.shipped','package.in_transit','package.out_for_delivery','package.delivered','package.delivered_seller')
     OR n.title IN ('Package packed','Package shipped','Package in transit','Package out for delivery','Package delivered') THEN
     EXISTS (
       SELECT 1 FROM marketplace_packages p WHERE p.id = n.marketplace_package_id
       AND CASE COALESCE(NULLIF(n.event_type, ''), n.title)
         WHEN 'package.packed' THEN p.status IN ('created','pickup_scheduled')
           AND p.pending_action <> 'cancel'
           AND NOT EXISTS (
             SELECT 1 FROM marketplace_package_items pi JOIN marketplace_cancellations c ON c.order_item_id = pi.order_item_id
             WHERE pi.package_id = p.id AND c.status = 'requested'
           )
         WHEN 'Package packed' THEN p.status IN ('created','pickup_scheduled')
           AND p.pending_action <> 'cancel'
           AND NOT EXISTS (
             SELECT 1 FROM marketplace_package_items pi JOIN marketplace_cancellations c ON c.order_item_id = pi.order_item_id
             WHERE pi.package_id = p.id AND c.status = 'requested'
           )
         WHEN 'package.shipped' THEN p.status IN ('picked_up','in_transit','out_for_delivery','delivered')
         WHEN 'Package shipped' THEN p.status IN ('picked_up','in_transit','out_for_delivery','delivered')
         WHEN 'package.in_transit' THEN p.status IN ('in_transit','out_for_delivery','delivered')
         WHEN 'Package in transit' THEN p.status IN ('in_transit','out_for_delivery','delivered')
         WHEN 'package.out_for_delivery' THEN p.status IN ('out_for_delivery','delivered')
         WHEN 'Package out for delivery' THEN p.status IN ('out_for_delivery','delivered')
         WHEN 'package.delivered' THEN p.status = 'delivered'
         WHEN 'package.delivered_seller' THEN p.status = 'delivered'
         WHEN 'Package delivered' THEN p.status = 'delivered'
         ELSE true
       END
     )
   ELSE true
 END
$$;

CREATE OR REPLACE FUNCTION marketplace_package_sms_notice() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE label text; ev text; body_copy text; number text; key text;
BEGIN
 IF OLD.status = NEW.status THEN RETURN NEW; END IF;
 SELECT order_number INTO number FROM orders WHERE id = NEW.order_id;
 CASE NEW.status
  WHEN 'picked_up' THEN
   label := 'Package shipped';
   ev := 'package.shipped';
   body_copy := 'Your package for order ' || number || ' was picked up by the courier. Open the package for live tracking.';
  WHEN 'in_transit' THEN
   label := 'Package in transit';
   ev := 'package.in_transit';
   body_copy := 'Your package for order ' || number || ' is in transit. Open the package for courier scan updates.';
  WHEN 'ndr' THEN
   label := 'Delivery needs attention';
   ev := 'package.ndr';
   body_copy := 'Delivery attempt needs attention for order ' || number || '. Choose a new delivery date or add instructions.';
  WHEN 'rto' THEN
   label := 'Package returning to seller';
   ev := 'package.rto';
   body_copy := 'Package for order ' || number || ' is returning to the seller.';
  WHEN 'delivered' THEN
   IF NEW.delivery_method = 'manual' THEN
    label := 'Package delivered';
    ev := 'package.delivered';
    body_copy := 'Package ' || NEW.reference || ' for order ' || number || ' was delivered.';
   END IF;
  ELSE
   label := NULL;
 END CASE;

 IF label IS NOT NULL THEN
  key := 'sms-package:' || NEW.id || ':' || NEW.status;
  IF NEW.status = 'in_transit' THEN
   key := 'pkg:' || NEW.id || ':in_transit';
  END IF;
  INSERT INTO notifications(user_id,kind,event_type,title,body,link_url,source_key,marketplace_package_id)
  SELECT user_id,'order',ev,label,body_copy,'/orders/' || number || '?tab=packages',key,NEW.id
  FROM orders WHERE id = NEW.order_id
  ON CONFLICT(user_id,source_key) WHERE source_key IS NOT NULL DO NOTHING;
 END IF;

 IF NEW.status IN ('ndr','rto') THEN
  INSERT INTO notifications(user_id,kind,event_type,title,body,link_url,source_key,marketplace_package_id)
  SELECT owner_user_id,'order',ev,label,'Open the seller package to review the delivery exception.','/seller-admin/orders/' || number || '?tab=packages','sms-package:' || NEW.id || ':' || NEW.status,NEW.id
  FROM sellers WHERE id = NEW.seller_id
  ON CONFLICT(user_id,source_key) WHERE source_key IS NOT NULL DO NOTHING;
 ELSIF NEW.status = 'delivered' THEN
  INSERT INTO notifications(user_id,kind,event_type,title,body,link_url,source_key,marketplace_package_id)
  SELECT owner_user_id,'order','package.delivered_seller','Package delivered','Package for order ' || number || ' was delivered. The 7-day settlement hold window has started.','/seller-admin/orders/' || number || '?tab=packages','seller-pkg:' || NEW.id || ':delivered',NEW.id
  FROM sellers WHERE id = NEW.seller_id
  ON CONFLICT(user_id,source_key) WHERE source_key IS NOT NULL DO NOTHING;
 END IF;
 RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION marketplace_queue_notification_email() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.event_type IN (
   'order.paid_seller','package.packed','package.shipped','package.in_transit',
   'package.out_for_delivery','package.delivered','package.delivered_seller',
   'package.ndr','package.rto','seller.acceptance_overdue','case.opened',
   'cancellation.requested','cancellation.completed','cancellation.rejected',
   'refund.pending','refund.processed',
   'seller.setup_submitted','seller.setup_approved','seller.setup_changes_requested'
 ) OR (
   NEW.kind = 'order' AND NEW.title IN (
     'New paid order','Package packed','Package shipped','Package in transit',
     'Package out for delivery','Package delivered','Delivery needs attention',
     'Package returning to seller','Order acceptance overdue',
     'Cancellation requested','Items cancelled','Cancellation needs review',
     'Refund pending','Refund processed'
   )
 ) OR (
   NEW.kind = 'account' AND NEW.title IN (
     'Seller details submitted','Seller details approved','Seller details changes requested'
   )
 ) THEN
  PERFORM marketplace_enqueue('transactional_email', NEW.id, 'notification-email:' || NEW.id);
 END IF;
 RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION marketplace_case_alert() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE order_num text; target record;
BEGIN
 IF NEW.status <> 'open' OR NEW.kind NOT IN (
   'delayed_order','failed_delivery','ndr','rto','provider_error',
   'cancellation_review','pickup_clearance','seller_escalation',
   'delivery_dispute','unknown_status'
 ) THEN
  RETURN NEW;
 END IF;
 SELECT order_number INTO order_num FROM orders WHERE id = NEW.order_id;
 IF order_num IS NULL THEN
  RETURN NEW;
 END IF;
 FOR target IN
  SELECT u.id, ur.role_slug
  FROM users u
  JOIN user_roles ur ON ur.user_id = u.id
  WHERE u.status = 'active' AND ur.role_slug IN ('admin','super_admin','shipping_support')
 LOOP
  INSERT INTO notifications(user_id,kind,event_type,title,body,link_url,source_key,marketplace_package_id)
  VALUES(
   target.id,
   'order',
   'case.opened',
   'Fulfillment exception: ' || replace(NEW.kind, '_', ' '),
   'Order ' || order_num || ': ' || left(NEW.reason, 240),
   CASE target.role_slug
    WHEN 'super_admin' THEN '/super-admin/orders/' || order_num || '?tab=support&case_id=' || NEW.id
    ELSE '/admin/orders/' || order_num || '?tab=support&case_id=' || NEW.id
   END,
   'mp-case:' || NEW.id,
   NEW.package_id
  )
  ON CONFLICT(user_id,source_key) WHERE source_key IS NOT NULL DO NOTHING;
 END LOOP;
 PERFORM marketplace_enqueue('ops_alert', NEW.id, 'ops-alert:' || NEW.id);
 RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS marketplace_case_alert_trigger ON marketplace_cases;
CREATE TRIGGER marketplace_case_alert_trigger
 AFTER INSERT ON marketplace_cases
 FOR EACH ROW EXECUTE FUNCTION marketplace_case_alert();

CREATE TABLE IF NOT EXISTS transactional_whatsapp (
 id bigserial PRIMARY KEY,
 notification_id bigint NOT NULL UNIQUE REFERENCES notifications(id) ON DELETE CASCADE,
 user_id bigint NOT NULL REFERENCES users(id),
 role_slug text NOT NULL CHECK(role_slug IN ('customer','seller')),
 category text NOT NULL CHECK(category IN ('order','support')),
 template_key text NOT NULL CHECK(template_key IN ('customer_order','seller_order','customer_support','seller_support')),
 reference text NOT NULL,
 update_label text NOT NULL,
 action_path text NOT NULL DEFAULT '',
 status text NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','submitting','accepted','uncertain','rejected','skipped')),
 provider_request_id text UNIQUE,
 outcome_reason text NOT NULL DEFAULT '',
 expires_at timestamptz NOT NULL DEFAULT now() + interval '24 hours',
 submitted_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS transactional_whatsapp_queued
 ON transactional_whatsapp(id) WHERE status = 'queued';

CREATE OR REPLACE FUNCTION queue_transactional_whatsapp() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE account_role text; category text; reference text;
BEGIN
 IF NEW.kind NOT IN ('order','support','seller_coordination') THEN RETURN NEW; END IF;
 SELECT role_slug INTO account_role FROM user_roles
 WHERE user_id = NEW.user_id AND (SELECT count(*) FROM user_roles WHERE user_id = NEW.user_id) = 1;
 IF account_role IS NULL OR account_role NOT IN ('customer','seller') THEN RETURN NEW; END IF;
 category := CASE WHEN NEW.kind = 'order' THEN 'order' ELSE 'support' END;
 reference := substring(NEW.link_url from '/orders/([A-Za-z0-9_.-]+)');
 IF reference IS NULL THEN reference := substring(NEW.link_url from 'ticket_id=([0-9]+)'); END IF;
 IF reference IS NULL THEN reference := 'N' || NEW.id; END IF;
 INSERT INTO transactional_whatsapp(notification_id,user_id,role_slug,category,template_key,reference,update_label,action_path)
 VALUES(NEW.id,NEW.user_id,account_role,category,account_role || '_' || category,left(reference,80),left(NEW.title,80),left(NEW.link_url,240))
 ON CONFLICT(notification_id) DO NOTHING;
 PERFORM marketplace_enqueue('whatsapp-notifications',0,'whatsapp-notification:' || NEW.id);
 RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS notification_transactional_whatsapp ON notifications;
CREATE TRIGGER notification_transactional_whatsapp
 AFTER INSERT ON notifications
 FOR EACH ROW EXECUTE FUNCTION queue_transactional_whatsapp();
