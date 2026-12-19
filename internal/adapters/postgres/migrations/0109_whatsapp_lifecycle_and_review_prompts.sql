-- Complete customer/seller lifecycle notifications for WhatsApp:
-- 1) Notify customer when seller confirms/accepts the order (order.confirmed_by_seller).
-- 2) Prompt customer for a verified rating/review on /account/reviews once delivered (order.review_prompt).
-- 3) Enrich WhatsApp update labels and details dynamically across booking, seller acceptance, and delivery.

CREATE OR REPLACE FUNCTION marketplace_seller_confirmed_notice() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    buyer_id bigint;
    order_num text;
    seller_name text;
BEGIN
    IF OLD.lifecycle_status IS NOT DISTINCT FROM 'accepted' OR NEW.lifecycle_status <> 'accepted' THEN
        RETURN NEW;
    END IF;
    SELECT o.user_id, o.order_number INTO buyer_id, order_num
    FROM orders o WHERE o.id = NEW.order_id;
    SELECT COALESCE(NULLIF(trim(s.display_name), ''), 'WeevCrafts Maker') INTO seller_name
    FROM sellers s WHERE s.id = NEW.seller_id;
    IF buyer_id IS NULL OR order_num IS NULL THEN
        RETURN NEW;
    END IF;

    INSERT INTO notifications(user_id, kind, event_type, title, body, link_url, source_key)
    VALUES(
        buyer_id,
        'order',
        'order.confirmed_by_seller',
        'Order confirmed by seller',
        format('Seller %s confirmed order %s and has started preparing your craft.', COALESCE(seller_name, 'WeevCrafts Maker'), order_num),
        '/orders/' || order_num,
        'seller-accepted:' || NEW.order_id || ':' || NEW.seller_id
    )
    ON CONFLICT(user_id, source_key) WHERE source_key IS NOT NULL DO NOTHING;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS marketplace_seller_confirmed_notice ON seller_fulfillments;
CREATE TRIGGER marketplace_seller_confirmed_notice
    AFTER UPDATE OF lifecycle_status ON seller_fulfillments
    FOR EACH ROW EXECUTE FUNCTION marketplace_seller_confirmed_notice();

CREATE OR REPLACE FUNCTION marketplace_delivered_review_notice() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    buyer_id bigint;
    order_num text;
    seller_name text;
BEGIN
    IF OLD.lifecycle_status IS NOT DISTINCT FROM 'delivered' OR NEW.lifecycle_status <> 'delivered' THEN
        RETURN NEW;
    END IF;
    SELECT o.user_id, o.order_number INTO buyer_id, order_num
    FROM orders o WHERE o.id = NEW.order_id AND o.status <> 'cancelled';
    SELECT COALESCE(NULLIF(trim(s.display_name), ''), 'WeevCrafts Maker') INTO seller_name
    FROM sellers s WHERE s.id = NEW.seller_id;
    IF buyer_id IS NULL OR order_num IS NULL THEN
        RETURN NEW;
    END IF;
    IF EXISTS (
        SELECT 1 FROM product_reviews pr
        WHERE pr.order_id = NEW.order_id AND pr.user_id = buyer_id
    ) THEN
        RETURN NEW;
    END IF;

    INSERT INTO notifications(user_id, kind, event_type, title, body, link_url, source_key)
    VALUES(
        buyer_id,
        'order',
        'order.review_prompt',
        'Rate and review your delivered order',
        format('Your order %s from %s has been delivered! Please share your star rating and review on WeevCrafts.', order_num, COALESCE(seller_name, 'WeevCrafts Maker')),
        '/account/reviews',
        'order-review-prompt:' || NEW.order_id || ':' || NEW.seller_id
    )
    ON CONFLICT(user_id, source_key) WHERE source_key IS NOT NULL DO NOTHING;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS marketplace_delivered_review_notice ON seller_fulfillments;
CREATE TRIGGER marketplace_delivered_review_notice
    AFTER UPDATE OF lifecycle_status ON seller_fulfillments
    FOR EACH ROW EXECUTE FUNCTION marketplace_delivered_review_notice();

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
            WHEN 'Order confirmed by seller' THEN evt := 'order.confirmed_by_seller';
            WHEN 'Rate and review your delivered order' THEN evt := 'order.review_prompt';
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
    ELSIF evt = 'order.paid' THEN
        label := 'Payment confirmed';
    ELSIF evt = 'order.paid_seller' THEN
        label := 'New order booked';
    ELSIF evt = 'order.confirmed_by_seller' THEN
        label := 'Order confirmed by seller';
    ELSIF evt = 'package.delivered' OR evt = 'package.delivered_seller' THEN
        label := 'Order delivered';
    ELSIF evt = 'order.review_prompt' THEN
        label := 'Share your rating & review';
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
        reference := substring(NEW.body FROM '(WC-[A-Za-z0-9._-]+)');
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
            detail := 'Payment verified for your order. Waiting for the maker to confirm availability and start preparing your craft.';
        WHEN 'order.paid_seller' THEN
            detail := 'New order booked and waiting for your confirmation. Accept the order and verify pickup address in Seller Studio.';
        WHEN 'order.confirmed_by_seller' THEN
            detail := COALESCE(NULLIF(trim(NEW.body), ''), 'Great news! Your maker has confirmed your order and started preparing your handcrafted pieces.');
        WHEN 'order.review_prompt' THEN
            detail := COALESCE(NULLIF(trim(NEW.body), ''), 'Your order has been delivered! Please share a rating and verified review on WeevCrafts.');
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
            detail := 'Your order has been delivered! Record an unboxing video within 48h if needed and share your rating & review on WeevCrafts.';
        WHEN 'package.delivered_seller' THEN
            detail := 'Order delivered to the buyer. The 7-day settlement hold window has started; view delivery proof in Seller Studio.';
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
