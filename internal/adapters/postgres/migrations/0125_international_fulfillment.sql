CREATE TABLE IF NOT EXISTS international_seller_fulfillments (
    id BIGSERIAL PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    seller_id BIGINT NOT NULL REFERENCES sellers(id) ON DELETE RESTRICT,
    mode TEXT NOT NULL DEFAULT 'weevcrafts_consolidated' CHECK (mode IN ('seller_direct', 'weevcrafts_consolidated')),
    status TEXT NOT NULL DEFAULT 'awaiting_seller_handover' CHECK (status IN ('awaiting_seller_handover', 'handover_verified', 'in_transit', 'delivered', 'exception', 'return_review')),
    purchase_price_minor BIGINT NOT NULL CHECK (purchase_price_minor >= 0),
    purchase_currency TEXT NOT NULL DEFAULT 'INR' CHECK (purchase_currency ~ '^[A-Z]{3}$'),
    handover_verified_at TIMESTAMPTZ,
    handover_verified_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    payout_status TEXT NOT NULL DEFAULT 'held' CHECK (payout_status IN ('held', 'eligible', 'paid', 'reversed', 'review')),
    tracking_number TEXT NOT NULL DEFAULT '',
    carrier TEXT NOT NULL DEFAULT '',
    exception_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (order_id, seller_id)
);
CREATE INDEX IF NOT EXISTS international_seller_fulfillments_order_idx
    ON international_seller_fulfillments (order_id, seller_id);
CREATE INDEX IF NOT EXISTS international_seller_fulfillments_status_idx
    ON international_seller_fulfillments (status, payout_status, updated_at DESC);
