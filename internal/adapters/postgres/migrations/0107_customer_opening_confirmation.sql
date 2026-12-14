ALTER TABLE order_items
    ADD COLUMN IF NOT EXISTS opening_status text NOT NULL DEFAULT 'pending'
        CHECK (opening_status IN ('pending', 'confirmed_ok', 'issue_reported')),
    ADD COLUMN IF NOT EXISTS opening_confirmed_at timestamptz,
    ADD COLUMN IF NOT EXISTS opening_confirmed_by bigint REFERENCES users(id),
    ADD COLUMN IF NOT EXISTS opening_video_key text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS opening_video_filename text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS opening_video_content_type text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS opening_video_size_bytes bigint NOT NULL DEFAULT 0
        CHECK (opening_video_size_bytes BETWEEN 0 AND 209715200);

DO $$
DECLARE
    con_name text;
BEGIN
    FOR con_name IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = current_schema()
          AND t.relname = 'support_attachments'
          AND c.contype = 'c'
    LOOP
        EXECUTE format('ALTER TABLE support_attachments DROP CONSTRAINT %I', con_name);
    END LOOP;
END $$;

ALTER TABLE support_attachments
    ADD CONSTRAINT support_attachments_content_type_check
        CHECK (content_type IN ('image/jpeg', 'image/png', 'image/webp', 'video/mp4', 'video/quicktime', 'video/webm')),
    ADD CONSTRAINT support_attachments_byte_size_check
        CHECK (
            (content_type LIKE 'image/%' AND byte_size > 0 AND byte_size <= 10485760) OR
            (content_type LIKE 'video/%' AND byte_size > 0 AND byte_size <= 209715200)
        );

CREATE OR REPLACE FUNCTION marketplace_payout_eligible(p_order bigint,p_seller bigint) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM orders o WHERE o.id=p_order AND marketplace_order_funded(o.id)
 AND EXISTS(SELECT 1 FROM seller_fulfillments sf WHERE sf.order_id=o.id AND sf.seller_id=p_seller AND sf.status='delivered'
 AND COALESCE(sf.delivered_at,o.delivered_at)+make_interval(days=>GREATEST(
   7,
   COALESCE((o.policy_snapshot->>'settlement_hold_days')::int,7),
   COALESCE((SELECT MAX(CASE WHEN oi.returnable AND oi.opening_status <> 'confirmed_ok' THEN GREATEST(oi.return_window_days::int,7) ELSE 0 END)
             FROM order_items oi WHERE oi.order_id=o.id AND oi.seller_id=p_seller),0)
 ))<=now())
 AND NOT EXISTS(SELECT 1 FROM marketplace_cases c WHERE c.order_id=o.id AND (c.seller_id IS NULL OR c.seller_id=p_seller) AND c.status='open')
 AND NOT EXISTS(SELECT 1 FROM return_requests rr WHERE rr.order_id=o.id AND rr.status NOT IN ('rejected','completed'))
 AND NOT EXISTS(SELECT 1 FROM support_tickets st WHERE st.order_id=o.id AND st.status NOT IN ('resolved','closed'))
 AND NOT EXISTS(SELECT 1 FROM payment_refunds pr WHERE pr.order_id=o.id AND pr.status='pending')
 AND NOT EXISTS(SELECT 1 FROM marketplace_refunds mr WHERE mr.order_id=o.id AND mr.seller_id=p_seller AND mr.status NOT IN ('processed','rejected'))
 AND NOT EXISTS(SELECT 1 FROM marketplace_returns mr WHERE mr.order_id=o.id AND mr.seller_id=p_seller AND mr.status NOT IN ('completed','rejected'))
 AND NOT EXISTS(SELECT 1 FROM marketplace_claims mc WHERE mc.order_id=o.id AND mc.seller_id=p_seller AND mc.status NOT IN ('completed','rejected'))
 AND NOT EXISTS(SELECT 1 FROM marketplace_packages mp WHERE mp.order_id=o.id AND mp.seller_id=p_seller AND mp.status NOT IN ('delivered','cancelled')))
$$;
