-- Persist the server-calculated US price recommendation and its auditable
-- component inputs. Existing listings remain valid and keep a zero/empty
-- recommendation until an operator requests one.
ALTER TABLE international_product_listings
    ADD COLUMN IF NOT EXISTS recommended_retail_price_minor BIGINT NOT NULL DEFAULT 0 CHECK (recommended_retail_price_minor >= 0),
    ADD COLUMN IF NOT EXISTS recommendation_components JSONB NOT NULL DEFAULT '{}'::JSONB,
    ADD COLUMN IF NOT EXISTS recommendation_updated_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS recommendation_updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL;
