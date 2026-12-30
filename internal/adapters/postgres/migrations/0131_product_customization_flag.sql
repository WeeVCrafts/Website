-- Keep customization explicit instead of inferring it only from free-form
-- product_type text. This flag is used by US cancellation policy and can be
-- surfaced in seller and Super Admin workflows without changing existing
-- product types.
ALTER TABLE products
    ADD COLUMN IF NOT EXISTS customization_required BOOLEAN NOT NULL DEFAULT FALSE;
