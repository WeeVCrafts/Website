ALTER TABLE products ADD COLUMN listing_removed_at timestamptz;

ALTER TABLE products ADD CONSTRAINT products_removed_listing_is_archived
    CHECK (listing_removed_at IS NULL OR (status = 'archived' AND NOT seller_archived_live));
