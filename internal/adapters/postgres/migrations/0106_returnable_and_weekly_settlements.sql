ALTER TABLE products
    ADD COLUMN IF NOT EXISTS returnable BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS return_window_days SMALLINT NOT NULL DEFAULT 0
        CHECK (return_window_days BETWEEN 0 AND 30);

ALTER TABLE order_items
    ADD COLUMN IF NOT EXISTS returnable BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS return_window_days SMALLINT NOT NULL DEFAULT 0
        CHECK (return_window_days BETWEEN 0 AND 30);

CREATE OR REPLACE FUNCTION marketplace_item_snapshot() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  t_hsn text;
  t_rate integer;
BEGIN
  SELECT p.seller_id,
         CASE WHEN v.return_class='unclassified' THEN 'textile_craft' ELSE v.return_class END,
         COALESCE(p.returnable, false),
         CASE WHEN COALESCE(p.returnable, false) THEN GREATEST(COALESCE(p.return_window_days, 7), 7) ELSE 0 END
  INTO NEW.seller_id, NEW.return_class, NEW.returnable, NEW.return_window_days
  FROM product_variants v
  JOIN products p ON p.id=v.product_id
  WHERE v.id=NEW.variant_id;

  SELECT t.hsn, t.rate_basis_points INTO t_hsn, t_rate
  FROM variant_tax_profiles t WHERE t.variant_id=NEW.variant_id;

  IF t_hsn IS NULL THEN
    SELECT CASE WHEN ip.registration='unregistered' THEN '' ELSE '9701' END,
           CASE WHEN ip.registration='unregistered' THEN 0 ELSE 500 END
    INTO t_hsn, t_rate
    FROM seller_invoice_profiles ip WHERE ip.seller_id=NEW.seller_id;
  END IF;

  NEW.tax_snapshot := jsonb_build_object(
    'hsn', COALESCE(t_hsn, '9701'),
    'rate_basis_points', COALESCE(t_rate, 500),
    'inclusive', true
  );
  RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION marketplace_payout_eligible(p_order bigint,p_seller bigint) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM orders o WHERE o.id=p_order AND marketplace_order_funded(o.id)
 AND EXISTS(SELECT 1 FROM seller_fulfillments sf WHERE sf.order_id=o.id AND sf.seller_id=p_seller AND sf.status='delivered'
 AND COALESCE(sf.delivered_at,o.delivered_at)+make_interval(days=>GREATEST(
   7,
   COALESCE((o.policy_snapshot->>'settlement_hold_days')::int,7),
   COALESCE((SELECT MAX(CASE WHEN oi.returnable THEN GREATEST(oi.return_window_days::int,7) ELSE 0 END)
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
