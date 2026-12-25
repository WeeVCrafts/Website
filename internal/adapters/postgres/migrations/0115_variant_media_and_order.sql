ALTER TABLE product_variants
    ADD COLUMN IF NOT EXISTS sort_order INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS media_id BIGINT REFERENCES product_media(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS product_variants_product_sort_idx
    ON product_variants (product_id, sort_order, id);
