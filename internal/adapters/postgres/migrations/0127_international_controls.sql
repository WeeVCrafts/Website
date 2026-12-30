-- Super Admin controls for the first US launch. These values are local,
-- auditable defaults; live provider integrations must explicitly replace them
-- before non-local checkout is enabled.
CREATE TABLE IF NOT EXISTS international_commerce_settings (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    us_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    emergency_disabled BOOLEAN NOT NULL DEFAULT FALSE,
    payment_provider TEXT NOT NULL DEFAULT 'paypal' CHECK (payment_provider IN ('paypal','razorpay')),
    fx_source TEXT NOT NULL DEFAULT 'manual',
    fx_rate_micros BIGINT NOT NULL DEFAULT 83000000 CHECK (fx_rate_micros >= 0 AND fx_rate_micros <= 1000000000),
    ddp_currency TEXT NOT NULL DEFAULT 'USD' CHECK (ddp_currency='USD'),
    duty_minor BIGINT NOT NULL DEFAULT 0 CHECK (duty_minor >= 0 AND duty_minor <= 100000000),
    tax_minor BIGINT NOT NULL DEFAULT 0 CHECK (tax_minor >= 0 AND tax_minor <= 100000000),
    brokerage_minor BIGINT NOT NULL DEFAULT 0 CHECK (brokerage_minor >= 0 AND brokerage_minor <= 100000000),
    updated_by BIGINT REFERENCES users(id),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO international_commerce_settings(singleton)
VALUES (TRUE)
ON CONFLICT (singleton) DO NOTHING;
