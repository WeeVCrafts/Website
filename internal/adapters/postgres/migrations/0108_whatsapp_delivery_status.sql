-- Track provider delivery receipts, normalize event types across roles,
-- notify sellers on paid weekly settlements and buyer/seller policy claims,
-- and suppress duplicate or unpaid triggers from transactional_whatsapp.

ALTER TABLE transactional_whatsapp
    ADD COLUMN IF NOT EXISTS provider_name text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS event_type text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS detail_text text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS delivery_status text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS provider_error_code text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS delivered_at timestamptz,
    ADD COLUMN IF NOT EXISTS read_at timestamptz,
    ADD COLUMN IF NOT EXISTS last_webhook_at timestamptz;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'transactional_whatsapp_delivery_status_check'
    ) THEN
        ALTER TABLE transactional_whatsapp
            ADD CONSTRAINT transactional_whatsapp_delivery_status_check
            CHECK (delivery_status IN ('', 'sent', 'delivered', 'read', 'failed'));
    END IF;
END $$;

CREATE OR REPLACE FUNCTION marketplace_settlement_paid_notice() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    seller_owner bigint;
    amt text;
BEGIN
    IF OLD.status IS NOT DISTINCT FROM 'paid' OR NEW.status <> 'paid' THEN
        RETURN NEW;
    END IF;
    SELECT owner_user_id INTO seller_owner FROM sellers WHERE id = NEW.seller_id;
    IF seller_owner IS NULL THEN
        RETURN NEW;
    END IF;
    amt := '₹' || to_char(NEW.net_cents::numeric / 100, 'FM999999999999990.00');
    INSERT INTO notifications(user_id, kind, event_type, title, body, link_url, source_key, metadata)
    VALUES(
        seller_owner,
        'order',
        'settlement.paid',
        'Weekly payout paid',
        format('Settlement batch %s of %s has been marked paid. Open Seller Earnings to review your payout statement.', NEW.reference, amt),
        '/seller-admin/earnings?tab=payouts',
        'settlement-paid:' || NEW.id,
        jsonb_build_object('reference', NEW.reference, 'net_cents', NEW.net_cents)
    )
    ON CONFLICT(user_id, source_key) WHERE source_key IS NOT NULL DO NOTHING;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS marketplace_settlement_paid_notice ON seller_settlements;
CREATE TRIGGER marketplace_settlement_paid_notice
    AFTER UPDATE OF status ON seller_settlements
    FOR EACH ROW EXECUTE FUNCTION marketplace_settlement_paid_notice();

CREATE OR REPLACE FUNCTION marketplace_claim_notice() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    buyer bigint;
    seller_owner bigint;
    order_num text;
    label text;
    ev text;
    buyer_body text;
    seller_body text;
    key_base text;
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.status IS NOT DISTINCT FROM NEW.status THEN
        RETURN NEW;
    END IF;
    SELECT o.user_id, o.order_number INTO buyer, order_num FROM orders o WHERE o.id = NEW.order_id;
    SELECT owner_user_id INTO seller_owner FROM sellers WHERE id = NEW.seller_id;
    IF buyer IS NULL OR order_num IS NULL THEN
        RETURN NEW;
    END IF;
    ev := 'claim.' || NEW.status;
    CASE NEW.status
        WHEN 'requested' THEN
            label := 'Return claim requested';
            buyer_body := 'Your return claim for order ' || order_num || ' was received for review.';
            seller_body := 'A buyer submitted a return or replacement claim for order ' || order_num || '.';
        WHEN 'approved' THEN
            label := 'Return claim approved';
            buyer_body := 'Your return claim for order ' || order_num || ' was approved.';
            seller_body := 'Return claim for order ' || order_num || ' was approved.';
        WHEN 'pickup_pending' THEN
            label := 'Reverse pickup scheduled';
            buyer_body := 'Reverse pickup for order ' || order_num || ' is scheduled. Keep the item ready in original packaging.';
            seller_body := NULL;
        WHEN 'received' THEN
            label := 'Return parcel received';
            buyer_body := 'Your returned parcel for order ' || order_num || ' was received for inspection.';
            seller_body := 'Returned parcel for order ' || order_num || ' was delivered for inspection.';
        WHEN 'inspected' THEN
            label := 'Return claim inspected';
            buyer_body := NULL;
            seller_body := 'Return inspection recorded for order ' || order_num || '. Prepare replacement shipment if approved.';
        WHEN 'completed' THEN
            label := 'Return claim completed';
            buyer_body := 'Your return claim for order ' || order_num || ' is completed. Open your order for credit or refund status.';
            seller_body := 'Return claim for order ' || order_num || ' is settled and closed.';
        WHEN 'rejected' THEN
            label := 'Return claim closed';
            buyer_body := 'Your return claim review for order ' || order_num || ' closed without approval. Open your order for details.';
            seller_body := 'Return claim for order ' || order_num || ' closed as rejected.';
        ELSE
            RETURN NEW;
    END CASE;

    key_base := 'mp-claim:' || NEW.id || ':' || NEW.status;
    IF buyer_body IS NOT NULL THEN
        INSERT INTO notifications(user_id, kind, event_type, title, body, link_url, source_key, marketplace_package_id)
        VALUES(buyer, 'order', ev, label, buyer_body, '/orders/' || order_num || '?tab=returns', key_base, NEW.delivery_package_id)
        ON CONFLICT(user_id, source_key) WHERE source_key IS NOT NULL DO NOTHING;
    END IF;
    IF seller_owner IS NOT NULL AND seller_body IS NOT NULL THEN
        INSERT INTO notifications(user_id, kind, event_type, title, body, link_url, source_key, marketplace_package_id)
        VALUES(seller_owner, 'order', ev || '_seller', label, seller_body, '/seller-admin/orders/' || order_num || '?tab=returns', key_base || ':seller', NEW.delivery_package_id)
        ON CONFLICT(user_id, source_key) WHERE source_key IS NOT NULL DO NOTHING;
    END IF;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS marketplace_claim_notice ON marketplace_claims;
CREATE TRIGGER marketplace_claim_notice
    AFTER INSERT OR UPDATE OF status ON marketplace_claims
    FOR EACH ROW EXECUTE FUNCTION marketplace_claim_notice();

CREATE OR REPLACE FUNCTION queue_transactional_whatsapp() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    account_role text;
    category text;
    evt text;
    label text;
    reference text;
    detail text;
    pkg_method text;
    amt text;
    ticket_ref text;
    sub_ref text;
BEGIN
    SELECT ur.role_slug INTO account_role
    FROM user_roles ur
    WHERE ur.user_id = NEW.user_id
      AND (SELECT count(*) FROM user_roles WHERE user_id = NEW.user_id) = 1;

    IF account_role IS NULL OR account_role NOT IN ('customer', 'seller') THEN
        RETURN NEW;
    END IF;

    IF NEW.kind = 'account' THEN
        IF account_role <> 'seller' OR (
            NEW.event_type NOT IN ('seller.application_approved', 'seller.setup_approved', 'seller.setup_changes_requested')
            AND NEW.title NOT IN ('Seller application approved', 'Seller details approved', 'Seller details changes requested')
        ) THEN
            RETURN NEW;
        END IF;
    ELSIF NEW.kind NOT IN ('order', 'support', 'seller_coordination') THEN
        RETURN NEW;
    END IF;

    -- Cost & duplicate suppression: never queue WhatsApp for unpaid order drafts or duplicate delivery/transit scans.
    IF NEW.title = 'Order received' OR NEW.event_type = 'order.delivered' OR NEW.title = 'Order delivered' THEN
        RETURN NEW;
    END IF;

    IF (NEW.event_type = 'package.in_transit' OR NEW.title = 'Package in transit') AND NEW.marketplace_package_id IS NOT NULL THEN
        SELECT delivery_method INTO pkg_method FROM marketplace_packages WHERE id = NEW.marketplace_package_id;
        IF pkg_method = 'shiprocket' THEN
            RETURN NEW;
        END IF;
    END IF;

    IF NEW.title = 'Return inspection completed' AND NEW.link_url ~ '/orders/' THEN
        IF EXISTS (
            SELECT 1
            FROM marketplace_claims mc
            JOIN orders o ON o.id = mc.order_id
            WHERE o.order_number = substring(NEW.link_url FROM '/orders/([A-Za-z0-9._-]+)')
              AND mc.status IN ('inspected', 'completed')
        ) THEN
            RETURN NEW;
        END IF;
    END IF;

    category := CASE WHEN NEW.kind = 'order' THEN 'order' ELSE 'support' END;

    evt := COALESCE(NULLIF(trim(NEW.event_type), ''), '');
    IF evt = '' THEN
        CASE NEW.title
            WHEN 'Order confirmed' THEN evt := 'order.paid';
            WHEN 'New paid order' THEN evt := 'order.paid_seller';
            WHEN 'Order acceptance overdue' THEN evt := 'seller.acceptance_overdue';
            WHEN 'Package packed' THEN evt := 'package.packed';
            WHEN 'Courier pickup booked' THEN evt := 'package.booked_seller';
            WHEN 'Package shipped', 'Order shipped' THEN evt := 'package.shipped';
            WHEN 'Package in transit', 'Package dispatched' THEN evt := 'package.dispatched';
            WHEN 'Package out for delivery' THEN evt := 'package.out_for_delivery';
            WHEN 'Package delivered' THEN
                evt := CASE WHEN account_role = 'seller' THEN 'package.delivered_seller' ELSE 'package.delivered' END;
            WHEN 'Delivery needs attention' THEN evt := 'package.ndr';
            WHEN 'Package returning to seller' THEN evt := 'package.rto';
            WHEN 'Cancellation requested' THEN evt := 'cancellation.requested';
            WHEN 'Items cancelled' THEN evt := 'cancellation.completed';
            WHEN 'Cancellation needs review' THEN evt := 'cancellation.rejected';
            WHEN 'Refund pending' THEN evt := 'refund.pending';
            WHEN 'Refund processed' THEN evt := 'refund.processed';
            WHEN 'Weekly payout paid' THEN evt := 'settlement.paid';
            WHEN 'Seller application approved' THEN evt := 'seller.application_approved';
            WHEN 'Seller details approved' THEN evt := 'seller.setup_approved';
            WHEN 'Seller details changes requested' THEN evt := 'seller.setup_changes_requested';
            WHEN 'Delivery update' THEN evt := 'order.updated';
            ELSE
                IF NEW.title LIKE 'Return claim %' THEN
                    evt := 'claim.' || replace(lower(substr(NEW.title, 14)), ' ', '_');
                ELSIF NEW.title LIKE 'Return %' THEN
                    evt := 'return.' || replace(lower(substr(NEW.title, 8)), ' ', '_');
                ELSIF NEW.kind = 'seller_coordination' THEN
                    evt := 'seller.coordination';
                ELSIF NEW.kind = 'support' THEN
                    evt := 'support.reply';
                ELSE
                    evt := account_role || '.' || category;
                END IF;
        END CASE;
    ELSIF evt = 'package.in_transit' THEN
        evt := 'package.dispatched';
    ELSIF evt = 'package.delivered' AND account_role = 'seller' THEN
        evt := 'package.delivered_seller';
    END IF;

    label := NEW.title;
    IF evt = 'package.dispatched' AND NEW.title = 'Package in transit' THEN
        label := 'Package dispatched';
    END IF;

    reference := NULL;
    IF evt = 'settlement.paid' THEN
        reference := COALESCE(
            NULLIF(NEW.metadata->>'reference', ''),
            substring(NEW.body FROM '(SETTLE-[A-Za-z0-9._-]+)'),
            'Payout'
        );
    END IF;
    IF reference IS NULL THEN
        reference := substring(NEW.link_url FROM '/orders/([A-Za-z0-9._-]+)');
    END IF;
    IF reference IS NULL THEN
        ticket_ref := substring(NEW.link_url FROM 'ticket_id=([0-9]+)');
        IF ticket_ref IS NOT NULL THEN
            reference := 'Ticket #' || ticket_ref;
        END IF;
    END IF;
    IF reference IS NULL THEN
        sub_ref := substring(NEW.link_url FROM 'submission_id=([0-9]+)');
        IF sub_ref IS NOT NULL THEN
            reference := 'Setup #' || sub_ref;
        END IF;
    END IF;
    IF reference IS NULL AND evt = 'seller.application_approved' THEN
        reference := 'Seller Studio';
    END IF;
    IF reference IS NULL THEN
        reference := 'N' || NEW.id;
    END IF;

    amt := substring(NEW.body FROM '(₹[0-9,.]+)');
    CASE evt
        WHEN 'refund.pending' THEN
            detail := CASE WHEN amt IS NOT NULL
                THEN 'Refund request of ' || amt || ' is awaiting finance review and processing.'
                ELSE 'A refund request has been created and is awaiting finance processing.' END;
        WHEN 'refund.processed' THEN
            IF account_role = 'seller' THEN
                detail := CASE WHEN amt IS NOT NULL
                    THEN 'Buyer refund of ' || amt || ' was confirmed by payment provider. Check Seller Order Returns for details.'
                    ELSE 'Payment provider confirmed the buyer refund. Check Seller Order Returns for settlement details.' END;
            ELSE
                detail := CASE WHEN amt IS NOT NULL
                    THEN 'Your refund of ' || amt || ' was confirmed. Your bank or UPI app may take 3-5 business days to credit.'
                    ELSE 'Payment provider confirmed your refund. Your bank or UPI app may take 3-5 business days to credit.' END;
            END IF;
        WHEN 'settlement.paid' THEN
            detail := CASE WHEN amt IS NOT NULL
                THEN 'Weekly payout batch of ' || amt || ' has been marked paid. Open Seller Earnings for the statement.'
                ELSE 'Weekly settlement batch has been marked paid. Open Seller Earnings for your payout statement.' END;
        WHEN 'order.paid' THEN
            detail := 'Payment verified for your order. Our maker is confirming availability and preparing your craft.';
        WHEN 'order.paid_seller' THEN
            detail := 'New paid order waiting for your confirmation. Accept the order and verify pickup address in Seller Studio.';
        WHEN 'seller.acceptance_overdue' THEN
            detail := 'Action overdue (24h+): please accept or update this paid order immediately in Seller Studio.';
        WHEN 'package.packed' THEN
            detail := 'Your parcel is packed with shipping label ready and awaiting courier handover.';
        WHEN 'package.booked_seller' THEN
            detail := 'Courier pickup booked and label generated. Print the shipping label and record packing video before handover.';
        WHEN 'package.shipped' THEN
            detail := 'Courier picked up your parcel. Open your order for live tracking updates.';
        WHEN 'package.dispatched' THEN
            detail := 'Your parcel has been dispatched and is on its way. Open tracking for latest updates.';
        WHEN 'package.out_for_delivery' THEN
            detail := 'Your parcel is out for delivery today. Keep your phone reachable for courier coordination.';
        WHEN 'package.delivered' THEN
            detail := 'Parcel delivered! Record an unboxing video and confirm opening status (or report issues within 48h).';
        WHEN 'package.delivered_seller' THEN
            detail := 'Buyer delivery confirmed. The 7-day settlement hold window has started.';
        WHEN 'package.ndr' THEN
            IF account_role = 'seller' THEN
                detail := 'Courier flagged a delivery exception (NDR). Monitor buyer reschedule or support guidance in Packages.';
            ELSE
                detail := 'Delivery attempt needs attention. Open WeevCrafts to pick a new delivery date or add instructions.';
            END IF;
        WHEN 'package.rto' THEN
            IF account_role = 'seller' THEN
                detail := 'Parcel is returning to your studio (RTO). Inspect parcel upon arrival.';
            ELSE
                detail := 'Parcel could not be delivered and is returning to the maker. Open WeevCrafts for resolution.';
            END IF;
        WHEN 'cancellation.requested' THEN
            IF account_role = 'seller' THEN
                detail := 'Item cancellation requested. Do not hand over the affected parcel; verify status in Packages.';
            ELSE
                detail := 'Cancellation request recorded for your order. Check Returns & refunds for status.';
            END IF;
        WHEN 'cancellation.completed' THEN
            IF account_role = 'seller' THEN
                detail := 'Item cancellation confirmed. Hold the affected parcel and review updated items in Packages.';
            ELSE
                detail := 'Item cancellation confirmed for your order. Any eligible refund will follow automatically.';
            END IF;
        WHEN 'cancellation.rejected' THEN
            detail := 'Cancellation could not proceed because courier already collected the parcel. Open your order for help.';
        WHEN 'seller.application_approved' THEN
            detail := 'Your WeevCrafts seller studio application is approved! Sign in to Seller Studio to list your crafts.';
        WHEN 'seller.setup_approved' THEN
            detail := 'Your seller studio setup submission has been approved for marketplace orders.';
        WHEN 'seller.setup_changes_requested' THEN
            detail := 'Super Admin requested updates on your seller setup submission. Review the notes in Seller Studio.';
        WHEN 'seller.coordination' THEN
            detail := 'WeevCrafts Ops sent an order coordination message. Respond privately in Seller Support.';
        WHEN 'support.reply' THEN
            IF account_role = 'seller' THEN
                detail := 'WeevCrafts Ops replied to your support ticket. Sign in to Seller Support to view securely.';
            ELSE
                detail := 'WeevCrafts Support replied to your ticket. Sign in to your Support inbox to view securely.';
            END IF;
        ELSE
            detail := '';
    END CASE;

    detail := trim(regexp_replace(COALESCE(detail, ''), E'[\\r\\n\\t\\x00]+', ' ', 'g'));
    detail := regexp_replace(detail, ' {2,}', ' ', 'g');

    INSERT INTO transactional_whatsapp(
        notification_id, user_id, role_slug, category, template_key,
        reference, update_label, action_path, event_type, detail_text
    )
    VALUES(
        NEW.id,
        NEW.user_id,
        account_role,
        category,
        account_role || '_' || category,
        left(reference, 80),
        left(label, 80),
        left(NEW.link_url, 240),
        left(evt, 80),
        left(detail, 300)
    )
    ON CONFLICT(notification_id) DO NOTHING;

    PERFORM marketplace_enqueue('whatsapp-notifications', 0, 'whatsapp-notification:' || NEW.id);
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS notification_transactional_whatsapp ON notifications;
CREATE TRIGGER notification_transactional_whatsapp
    AFTER INSERT ON notifications
    FOR EACH ROW EXECUTE FUNCTION queue_transactional_whatsapp();
