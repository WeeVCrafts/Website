UPDATE commission_rules
SET percentage_basis_points = 900,
    updated_at = NOW()
WHERE name = 'Default marketplace commission'
  AND percentage_basis_points = 1200;

INSERT INTO commission_rules (name, category_slug, percentage_basis_points, active)
VALUES ('Default marketplace commission', NULL, 900, TRUE)
ON CONFLICT (name) DO NOTHING;

ALTER TABLE seller_ledger
    ADD COLUMN IF NOT EXISTS other_deductions_cents BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deduction_reason TEXT NOT NULL DEFAULT '';
