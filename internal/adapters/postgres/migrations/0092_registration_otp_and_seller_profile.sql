ALTER TABLE users
    ADD COLUMN IF NOT EXISTS whatsapp_phone TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS whatsapp_same_as_phone BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS phone_verified_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS phone_otp_challenges (
    id BIGSERIAL PRIMARY KEY,
    phone TEXT NOT NULL,
    purpose TEXT NOT NULL CHECK (purpose IN ('register', 'phone_change', 'password_reset')),
    code_hash TEXT NOT NULL,
    token_hash TEXT,
    attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    max_attempts INTEGER NOT NULL DEFAULT 5 CHECK (max_attempts > 0),
    resend_after TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    verified_at TIMESTAMPTZ,
    consumed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS phone_otp_challenges_lookup_idx
    ON phone_otp_challenges (phone, purpose, created_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS phone_otp_challenges_token_unique
    ON phone_otp_challenges (token_hash)
    WHERE token_hash IS NOT NULL;

ALTER TABLE sellers
    ADD COLUMN IF NOT EXISTS seller_type TEXT NOT NULL DEFAULT 'individual',
    ADD COLUMN IF NOT EXISTS business_registered BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS gst_registered BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS legal_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS gstin TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS craft_specialties TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[];

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'sellers_seller_type_check'
    ) THEN
        ALTER TABLE sellers ADD CONSTRAINT sellers_seller_type_check CHECK (seller_type IN ('individual', 'business'));
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS seller_addresses (
    id BIGSERIAL PRIMARY KEY,
    seller_id BIGINT NOT NULL REFERENCES sellers(id) ON DELETE CASCADE,
    label TEXT NOT NULL CHECK (length(trim(label)) BETWEEN 1 AND 80),
    address_type TEXT NOT NULL CHECK (address_type IN ('warehouse', 'pickup', 'both')),
    contact_name TEXT NOT NULL CHECK (length(trim(contact_name)) BETWEEN 2 AND 120),
    phone TEXT NOT NULL CHECK (length(trim(phone)) BETWEEN 7 AND 24),
    line1 TEXT NOT NULL CHECK (length(trim(line1)) BETWEEN 4 AND 250),
    line2 TEXT NOT NULL DEFAULT '',
    city TEXT NOT NULL CHECK (length(trim(city)) BETWEEN 2 AND 100),
    state TEXT NOT NULL CHECK (length(trim(state)) BETWEEN 2 AND 100),
    postal_code TEXT NOT NULL CHECK (postal_code ~ '^[1-9][0-9]{5}$'),
    shiprocket_pickup_name TEXT NOT NULL DEFAULT '',
    shiprocket_verified BOOLEAN NOT NULL DEFAULT FALSE,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS seller_addresses_seller_idx
    ON seller_addresses (seller_id, active, is_default DESC, id DESC);

INSERT INTO seller_addresses (
    seller_id, label, address_type, contact_name, phone, line1, line2, city, state,
    postal_code, shiprocket_pickup_name, shiprocket_verified, is_default
)
SELECT sp.seller_id,
       COALESCE(NULLIF(trim(sp.pickup_location), ''), 'Primary Pickup'),
       'pickup',
       COALESCE(NULLIF(trim(s.display_name), ''), 'Seller Pickup'),
       COALESCE(NULLIF(regexp_replace(u.phone, '\s+', '', 'g'), ''), '9999999999'),
       'Verified Shiprocket pickup location: ' || sp.pickup_location,
       '',
       'India',
       'India',
       sp.postal_code,
       sp.pickup_location,
       sp.verified,
       TRUE
FROM marketplace_shipping_profiles sp
JOIN sellers s ON s.id = sp.seller_id
JOIN users u ON u.id = s.owner_user_id
WHERE sp.postal_code ~ '^[1-9][0-9]{5}$'
  AND NOT EXISTS (SELECT 1 FROM seller_addresses sa WHERE sa.seller_id = sp.seller_id);

CREATE TABLE IF NOT EXISTS seller_bank_accounts (
    id BIGSERIAL PRIMARY KEY,
    seller_id BIGINT NOT NULL UNIQUE REFERENCES sellers(id) ON DELETE CASCADE,
    account_holder TEXT NOT NULL CHECK (length(trim(account_holder)) BETWEEN 2 AND 160),
    bank_name TEXT NOT NULL CHECK (length(trim(bank_name)) BETWEEN 2 AND 120),
    account_number_masked TEXT NOT NULL,
    account_last4 TEXT NOT NULL CHECK (account_last4 ~ '^[0-9]{4}$'),
    ifsc TEXT NOT NULL CHECK (ifsc ~ '^[A-Z]{4}0[A-Z0-9]{6}$'),
    upi_id TEXT NOT NULL DEFAULT '',
    verification_status TEXT NOT NULL DEFAULT 'pending' CHECK (verification_status IN ('pending', 'verified', 'rejected')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
