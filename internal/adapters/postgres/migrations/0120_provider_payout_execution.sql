-- Provider payout execution is opt-in. Manual dual-control settlements remain
-- the default; this additive path is enabled only when a verified provider
-- recipient and an explicitly configured payout adapter are present.
ALTER TABLE seller_bank_accounts
    ADD COLUMN IF NOT EXISTS provider_recipient_id TEXT NOT NULL DEFAULT '';

ALTER TABLE seller_settlements
    ADD COLUMN IF NOT EXISTS execution_mode TEXT NOT NULL DEFAULT 'manual',
    ADD COLUMN IF NOT EXISTS payout_method TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS payout_provider TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS provider_transfer_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS payout_attempts INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS payout_last_error TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS payout_submitted_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS payout_completed_at TIMESTAMPTZ;

ALTER TABLE seller_settlements
    ADD CONSTRAINT seller_settlements_execution_mode_check
        CHECK (execution_mode IN ('manual', 'provider')),
    ADD CONSTRAINT seller_settlements_payout_method_check
        CHECK (payout_method IN ('', 'bank', 'upi')),
    ADD CONSTRAINT seller_settlements_provider_fields_check
        CHECK (execution_mode = 'manual' OR (payout_provider <> '' AND payout_method IN ('bank', 'upi'))),
    ADD CONSTRAINT seller_settlements_provider_amount_check
        CHECK (provider_transfer_id = '' OR (status = 'paid' AND payout_completed_at IS NOT NULL AND payout_attempts > 0));

CREATE UNIQUE INDEX IF NOT EXISTS seller_settlements_provider_transfer_unique
    ON seller_settlements(provider_transfer_id)
    WHERE provider_transfer_id <> '';

-- The historical trigger protects manual paid records. Provider execution is
-- allowed only when the row carries its explicit provider mode and transfer
-- reference; the worker still checks payout eligibility and recipient state.
CREATE OR REPLACE FUNCTION enforce_manual_settlement_payment() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status='paid'
       AND (TG_OP='INSERT' OR OLD.status<>'paid')
       AND NEW.manual_controls_version<>1
       AND NOT (NEW.execution_mode='provider' AND NEW.provider_transfer_id<>'' AND NEW.payout_provider<>'') THEN
        RAISE EXCEPTION 'manual transfer controls or a verified provider payout are required before paid status';
    END IF;
    RETURN NEW;
END;
$$;

CREATE INDEX IF NOT EXISTS seller_settlements_provider_due_idx
    ON seller_settlements(status, execution_mode, payout_provider, id)
    WHERE status='pending' AND execution_mode='provider';
