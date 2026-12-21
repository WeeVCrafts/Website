-- Reserve spend before the external AWB call, including uncertain requests.
ALTER TABLE marketplace_packages ADD COLUMN reserved_freight_cents bigint CHECK (reserved_freight_cents > 0);

-- Allocate discounts once. Adjacent cumulative boundaries conserve the last paisa.
CREATE VIEW seller_shipping_allocations AS
WITH quotes AS (
 SELECT d.order_id,d.seller_id,(d.estimate->>'rate_cents')::bigint AS quoted,
 o.shipping_cents AS gross, greatest(0,o.shipping_cents-coalesce(o.shipping_discount_cents,0)) AS paid
 FROM order_delivery_decisions d JOIN orders o ON o.id=d.order_id
 WHERE d.decision='shiprocket' AND o.shipping_cents>0
), shares AS (
 SELECT *,sum(quoted) OVER(PARTITION BY order_id ORDER BY seller_id) AS cumulative,
 sum(quoted) OVER(PARTITION BY order_id) AS total FROM quotes
)
SELECT order_id,seller_id,quoted,
 (floor(paid*cumulative/gross)-floor(paid*(cumulative-quoted)/gross))::bigint AS paid
FROM shares WHERE total=gross AND quoted>0;

-- One immutable invoice entry or adjustment per provider line. Credits are signed.
CREATE TABLE shipment_freight_entries (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 package_id bigint NOT NULL REFERENCES marketplace_packages(id),
 reference text NOT NULL UNIQUE,
 kind text NOT NULL CHECK(kind IN ('invoice','weight','rto','credit')),
 amount_cents bigint NOT NULL CHECK (amount_cents BETWEEN -100000000 AND 100000000 AND amount_cents<>0 AND (amount_cents<0)=(kind='credit')),
 actor_id bigint NOT NULL REFERENCES users(id),
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX shipment_freight_entries_package ON shipment_freight_entries(package_id);
CREATE UNIQUE INDEX one_base_freight_invoice ON shipment_freight_entries(package_id) WHERE kind='invoice';

CREATE VIEW freight_reconciliation AS
WITH entries AS (
 SELECT package_id, sum(amount_cents)::bigint billed, bool_or(kind='invoice') invoiced,
 sum(amount_cents) FILTER (WHERE kind='weight')::bigint weight_adjustment
 FROM shipment_freight_entries GROUP BY package_id
)
SELECT p.id,p.awb,p.order_id,p.seller_id,p.courier,p.status,
 coalesce(p.revalidated_freight_cents,p.reserved_freight_cents) AS booked,
 (d.estimate->'packages'->(p.packing_plan_index-1)->'plan'->>'material_cents')::bigint AS material,
 e.billed,coalesce(e.invoiced,false) invoiced,coalesce(e.weight_adjustment,0) weight_adjustment
FROM marketplace_packages p LEFT JOIN entries e ON e.package_id=p.id
LEFT JOIN order_delivery_decisions d ON d.order_id=p.order_id AND d.seller_id=p.seller_id
WHERE p.awb<>'' AND p.delivery_method='shiprocket';
