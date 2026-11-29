ALTER TABLE products ADD COLUMN seller_archived_live boolean NOT NULL DEFAULT false;

-- Keep approval for legacy seller archives with recorded publication.
UPDATE products p SET seller_archived_live=true
WHERE p.status='archived' AND (
    SELECT a.metadata->>'source' FROM audit_logs a
    WHERE a.resource_type='product' AND a.resource_id=p.id::text AND a.action='catalog.product_archived'
    ORDER BY a.id DESC LIMIT 1
)='seller' AND (
    SELECT a.action='catalog.product_published' OR a.metadata->>'approved'='true' FROM audit_logs a
    WHERE a.resource_type='product' AND a.resource_id=p.id::text
        AND a.action IN ('catalog.product_reviewed','catalog.product_published')
    ORDER BY a.id DESC LIMIT 1
);
