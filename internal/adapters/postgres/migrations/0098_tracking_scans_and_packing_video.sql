-- Production recorded version 89 before this tracking schema was introduced.
-- Keep this migration ahead of the fulfillment analytics views.
ALTER TABLE marketplace_packages
    ADD COLUMN IF NOT EXISTS estimated_delivery_at timestamptz,
    ADD COLUMN IF NOT EXISTS last_scan_location text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS last_scan_at timestamptz,
    ADD COLUMN IF NOT EXISTS checkout_courier_id bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS checkout_rate_cents bigint NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS marketplace_package_scans (
    id bigserial PRIMARY KEY,
    package_id bigint NOT NULL REFERENCES marketplace_packages(id) ON DELETE CASCADE,
    scanned_at timestamptz NOT NULL,
    location text NOT NULL DEFAULT '',
    activity text NOT NULL DEFAULT '',
    sr_status text NOT NULL DEFAULT '',
    dedupe_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (package_id, dedupe_hash)
);
CREATE INDEX IF NOT EXISTS marketplace_package_scans_pkg_idx
    ON marketplace_package_scans(package_id, scanned_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS marketplace_packing_videos (
    id bigserial PRIMARY KEY,
    order_id bigint NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    seller_id bigint NOT NULL REFERENCES sellers(id) ON DELETE CASCADE,
    package_id bigint REFERENCES marketplace_packages(id) ON DELETE SET NULL,
    uploaded_by bigint NOT NULL REFERENCES users(id),
    object_key text NOT NULL UNIQUE,
    filename text NOT NULL,
    content_type text NOT NULL,
    size_bytes bigint NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 209715200),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS marketplace_packing_videos_order_seller_idx
    ON marketplace_packing_videos(order_id, seller_id, id DESC);

ALTER TABLE marketplace_ndr_actions
    ADD COLUMN IF NOT EXISTS requested_by bigint REFERENCES users(id),
    ADD COLUMN IF NOT EXISTS source text NOT NULL DEFAULT 'company' CHECK (source IN ('company', 'customer'));
