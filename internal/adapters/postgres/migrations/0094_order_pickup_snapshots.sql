ALTER TABLE seller_fulfillments
    ADD COLUMN IF NOT EXISTS pickup_address_id BIGINT REFERENCES seller_addresses(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS pickup_address_snapshot JSONB,
    ADD COLUMN IF NOT EXISTS pickup_confirmed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS pickup_edited BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS rejection_reason TEXT NOT NULL DEFAULT '';

ALTER TABLE marketplace_packages
    ADD COLUMN IF NOT EXISTS pickup_address_snapshot JSONB;
