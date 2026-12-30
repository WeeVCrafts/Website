ALTER TABLE marketplace_claims
    ADD COLUMN recovery_value_cents bigint NOT NULL DEFAULT 0 CHECK (recovery_value_cents >= 0),
    ADD COLUMN return_shipping_cost_cents bigint NOT NULL DEFAULT 0 CHECK (return_shipping_cost_cents >= 0),
    ADD COLUMN physical_return_required boolean NOT NULL DEFAULT false,
    ADD COLUMN return_decision_reason text NOT NULL DEFAULT '';
