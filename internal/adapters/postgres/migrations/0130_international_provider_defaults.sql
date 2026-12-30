-- Owner-approved provider defaults for the India-to-US launch. These values
-- identify the production integration choices but do not enable live calls in
-- local QA. FX remains an auditable, Super Admin-reviewed rate until the
-- Open Exchange Rates credential and refresh job are configured.
ALTER TABLE international_commerce_settings
    ADD COLUMN IF NOT EXISTS ddp_provider TEXT NOT NULL DEFAULT 'zonos',
    ADD COLUMN IF NOT EXISTS ddp_guaranteed BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS seller_settlement_currency TEXT NOT NULL DEFAULT 'INR';

ALTER TABLE international_commerce_settings
    DROP CONSTRAINT IF EXISTS international_commerce_settings_ddp_provider_check,
    DROP CONSTRAINT IF EXISTS international_commerce_settings_seller_settlement_currency_check;

ALTER TABLE international_commerce_settings
    ADD CONSTRAINT international_commerce_settings_ddp_provider_check CHECK (ddp_provider IN ('zonos')),
    ADD CONSTRAINT international_commerce_settings_seller_settlement_currency_check CHECK (seller_settlement_currency IN ('INR'));

UPDATE international_commerce_settings
SET payment_provider='paypal',
    fx_source='open_exchange_rates',
    ddp_provider='zonos',
    ddp_guaranteed=TRUE,
    seller_settlement_currency='INR'
WHERE singleton;
