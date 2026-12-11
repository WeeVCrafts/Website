CREATE TABLE IF NOT EXISTS mobile_push_subscriptions (
    token_hash CHAR(64) PRIMARY KEY,
    token TEXT NOT NULL,
    platform TEXT NOT NULL CHECK (platform IN ('android', 'ios')),
    device_id TEXT NOT NULL DEFAULT '',
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_slug TEXT NOT NULL CHECK (role_slug IN ('customer', 'seller', 'admin', 'shipping_support', 'super_admin')),
    session_hash CHAR(64) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    last_notification_id BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS mobile_push_user_idx
    ON mobile_push_subscriptions (user_id);

CREATE INDEX IF NOT EXISTS mobile_push_session_idx
    ON mobile_push_subscriptions (session_hash);

CREATE INDEX IF NOT EXISTS mobile_push_expires_idx
    ON mobile_push_subscriptions (expires_at);
