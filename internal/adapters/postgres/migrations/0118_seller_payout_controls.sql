-- Automatic payout guardrails. Amounts are stored in paise/cents like the
-- settlement ledger; the default is INR 10,000 per Wed-Tue window.
CREATE TABLE IF NOT EXISTS seller_payout_controls (
    seller_id BIGINT PRIMARY KEY REFERENCES sellers(id) ON DELETE CASCADE,
    weekly_limit_cents BIGINT NOT NULL DEFAULT 1000000 CHECK (weekly_limit_cents >= 0),
    automatic_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    emergency_paused BOOLEAN NOT NULL DEFAULT FALSE,
    pause_reason TEXT NOT NULL DEFAULT '',
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS seller_payout_controls_paused_idx
    ON seller_payout_controls (emergency_paused, automatic_enabled);
