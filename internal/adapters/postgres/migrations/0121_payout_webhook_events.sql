-- Provider payout callbacks are independently deduplicated from customer
-- payment webhooks. The raw signed payload is retained for reconciliation.
CREATE TABLE IF NOT EXISTS payout_webhook_events (
    event_id TEXT PRIMARY KEY,
    provider TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    processed_at TIMESTAMPTZ,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS payout_webhook_events_received_idx
    ON payout_webhook_events(received_at DESC);
