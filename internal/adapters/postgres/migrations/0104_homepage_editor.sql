ALTER TABLE storefront_drafts ADD COLUMN homepage_only boolean NOT NULL DEFAULT false;
ALTER TABLE storefront_media ADD COLUMN hero_slot text NOT NULL DEFAULT ''
    CHECK (hero_slot IN ('', 'desktop', 'mobile'));
