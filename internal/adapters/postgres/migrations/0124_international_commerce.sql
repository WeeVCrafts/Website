-- International commerce is additive. Existing India orders keep their
-- original currency and snapshots while new international orders may record
-- an explicit payment currency, locked FX rate, and DDP component ledger.
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS display_currency TEXT NOT NULL DEFAULT 'INR',
    ADD COLUMN IF NOT EXISTS payment_currency TEXT NOT NULL DEFAULT 'INR',
    ADD COLUMN IF NOT EXISTS fx_rate_numerator BIGINT,
    ADD COLUMN IF NOT EXISTS fx_rate_denominator BIGINT,
    ADD COLUMN IF NOT EXISTS fx_locked_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS ddp_confirmed BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE orders
    ADD CONSTRAINT orders_display_currency_iso_check
        CHECK (display_currency ~ '^[A-Z]{3}$'),
    ADD CONSTRAINT orders_payment_currency_iso_check
        CHECK (payment_currency ~ '^[A-Z]{3}$'),
    ADD CONSTRAINT orders_fx_rate_positive_check
        CHECK ((fx_rate_numerator IS NULL AND fx_rate_denominator IS NULL)
            OR (fx_rate_numerator > 0 AND fx_rate_denominator > 0));

CREATE TABLE IF NOT EXISTS international_product_listings (
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    country_code TEXT NOT NULL CHECK (country_code IN ('US')),
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'pending_review', 'approved', 'rejected', 'archived')),
    export_purchase_price_cents BIGINT NOT NULL DEFAULT 0 CHECK (export_purchase_price_cents >= 0),
    export_currency TEXT NOT NULL DEFAULT 'INR' CHECK (export_currency ~ '^[A-Z]{3}$'),
    retail_price_minor BIGINT NOT NULL DEFAULT 0 CHECK (retail_price_minor >= 0),
    retail_currency TEXT NOT NULL DEFAULT 'USD' CHECK (retail_currency ~ '^[A-Z]{3}$'),
    hs_code TEXT NOT NULL DEFAULT '',
    origin_country TEXT NOT NULL DEFAULT 'IN' CHECK (origin_country ~ '^[A-Z]{2}$'),
    materials TEXT NOT NULL DEFAULT '',
    customs_description TEXT NOT NULL DEFAULT '',
    dimensions JSONB NOT NULL DEFAULT '{}'::JSONB,
    approved_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    approved_at TIMESTAMPTZ,
    rejection_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (product_id, country_code)
);
CREATE INDEX IF NOT EXISTS international_product_listings_country_status_idx
    ON international_product_listings (country_code, status, updated_at DESC, product_id);

CREATE TABLE IF NOT EXISTS order_pricing_components (
    id BIGSERIAL PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    component_type TEXT NOT NULL CHECK (component_type IN ('shipping', 'duty', 'tax', 'brokerage', 'risk_reserve', 'discount')),
    currency TEXT NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    amount_minor BIGINT NOT NULL CHECK (amount_minor >= 0),
    source TEXT NOT NULL DEFAULT 'admin',
    metadata JSONB NOT NULL DEFAULT '{}'::JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (order_id, component_type)
);
CREATE INDEX IF NOT EXISTS order_pricing_components_order_idx
    ON order_pricing_components (order_id, component_type);
