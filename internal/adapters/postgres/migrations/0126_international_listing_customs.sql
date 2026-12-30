-- Complete the per-product export contract without changing existing India
-- products or approved US listings. New fields are intentionally conservative:
-- sellers must provide a delivery promise and explain restricted items.
ALTER TABLE international_product_listings
    ADD COLUMN IF NOT EXISTS restricted_item BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS restriction_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS delivery_promise_days INTEGER NOT NULL DEFAULT 1;

UPDATE international_product_listings
SET delivery_promise_days = 1
WHERE delivery_promise_days < 1;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'international_listing_delivery_promise_check'
    ) THEN
        ALTER TABLE international_product_listings
            ADD CONSTRAINT international_listing_delivery_promise_check
            CHECK (delivery_promise_days BETWEEN 1 AND 365);
    END IF;
END $$;
