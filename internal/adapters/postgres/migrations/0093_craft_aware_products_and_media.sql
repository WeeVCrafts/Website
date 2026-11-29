CREATE TABLE IF NOT EXISTS category_attribute_schemas (
    id BIGSERIAL PRIMARY KEY,
    category_slug TEXT NOT NULL REFERENCES categories(slug) ON DELETE CASCADE,
    product_type TEXT NOT NULL DEFAULT '',
    attribute_key TEXT NOT NULL,
    label TEXT NOT NULL,
    field_type TEXT NOT NULL CHECK (field_type IN ('text', 'number', 'select', 'chips', 'boolean', 'textarea')),
    options_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    required BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    placeholder TEXT NOT NULL DEFAULT '',
    unit TEXT NOT NULL DEFAULT '',
    UNIQUE (category_slug, product_type, attribute_key)
);

-- Seed category-specific craft schemas only for categories that currently exist.
INSERT INTO category_attribute_schemas (
    category_slug, product_type, attribute_key, label, field_type, options_json, required, sort_order, placeholder, unit
)
SELECT c.slug, '', v.attribute_key, v.label, v.field_type, v.options_json::jsonb, v.required, v.sort_order, v.placeholder, v.unit
FROM categories c
JOIN (
    VALUES
        ('handloom-sarees', 'product_type', 'Product type', 'chips', '["Saree","Dupatta","Stole","Blouse Fabric"]', true, 5, 'Select piece type', ''),
        ('handloom-sarees', 'fabric', 'Fabric', 'select', '["Cotton","Silk Cotton","Mulberry Silk","Tussar Silk","Chanderi","Maheshwari","Linen","Wool","Other Handmade Fabric"]', true, 10, 'Choose primary fabric', ''),
        ('handloom-sarees', 'weave', 'Weave / Craft Technique', 'text', '[]', true, 20, 'e.g. Jamdani, Ikat, Handloom Border', ''),
        ('handloom-sarees', 'saree_length_m', 'Saree / Fabric Length', 'number', '[]', true, 30, 'e.g. 5.5 or 6.2', 'm'),
        ('handloom-sarees', 'blouse_piece', 'Blouse piece', 'select', '["Included (unstitched)","Separate blouse piece","Not included"]', true, 40, 'Choose blouse piece inclusion', ''),
        ('handloom-sarees', 'blouse_details', 'Blouse details', 'text', '[]', false, 50, 'e.g. 0.8m running contrast unstitched piece', ''),
        ('handloom-sarees', 'colour', 'Colour', 'text', '[]', false, 60, 'e.g. Indigo & Antique Zari', ''),
        ('handloom-sarees', 'pattern', 'Pattern / Motif', 'text', '[]', false, 70, 'e.g. Temple Border, Floral Butti', ''),
        ('handloom-sarees', 'origin_region', 'Craft Origin / Cluster', 'text', '[]', true, 80, 'e.g. Chanderi, Madhya Pradesh', ''),
        ('handloom-sarees', 'care_instructions', 'Wash & Care', 'select', '["Dry clean only","Gentle cold hand wash separately","Wash inside out in mild detergent"]', true, 90, 'Choose care guidance', ''),

        ('textiles', 'product_type', 'Product type', 'chips', '["Stole","Dupatta","Cushion Cover","Table Runner","Quilt","Saree"]', true, 5, 'Select textile type', ''),
        ('textiles', 'fabric', 'Fabric', 'select', '["Handspun Cotton","Organic Linen","Silk Blend","Chanderi","Kala Cotton","Wool"]', true, 10, 'Choose fabric', ''),
        ('textiles', 'weave', 'Technique / Surface Craft', 'text', '[]', true, 20, 'e.g. Dabu Block Print, Kantha Stitch, Ikat', ''),
        ('textiles', 'dimensions_lxwxh', 'Dimensions (L x W)', 'text', '[]', false, 30, 'e.g. 200 x 70 cm', 'cm'),
        ('textiles', 'colour', 'Colour & Dye', 'text', '[]', false, 40, 'e.g. Natural Indigo & Madder Root', ''),
        ('textiles', 'origin_region', 'Craft Origin / Cluster', 'text', '[]', true, 50, 'e.g. Bagru, Rajasthan', ''),
        ('textiles', 'care_instructions', 'Wash & Care', 'select', '["Gentle cold hand wash separately","Dry clean only","Spot clean only"]', true, 60, 'Choose care guidance', ''),

        ('pottery-ceramics', 'product_type', 'Product type', 'chips', '["Planter","Mug","Vase","Pot","Serving Bowl","Hanging Pot"]', true, 5, 'Select ceramic piece', ''),
        ('pottery-ceramics', 'material', 'Clay / Body Material', 'text', '[]', true, 10, 'e.g. Terracotta Clay, Stoneware', ''),
        ('pottery-ceramics', 'dimensions_lxwxh', 'Dimensions (L x W x H cm)', 'text', '[]', true, 20, 'e.g. 12 x 12 x 15', 'cm'),
        ('pottery-ceramics', 'item_weight_g', 'Item Net Weight', 'number', '[]', false, 30, 'e.g. 420', 'g'),
        ('pottery-ceramics', 'finish', 'Glaze & Finish', 'text', '[]', false, 40, 'e.g. Hand-painted lead-free glaze', ''),
        ('pottery-ceramics', 'fragility_notes', 'Fragility & Packing Type', 'select', '["Fragile - extra honeycomb / bubble wrap","Standard protective pack","Set / multi-piece cushioned divider"]', true, 50, 'Choose fragility level', ''),
        ('pottery-ceramics', 'origin_region', 'Craft Origin / Cluster', 'text', '[]', true, 60, 'e.g. Khurja, Uttar Pradesh', ''),
        ('pottery-ceramics', 'care_instructions', 'Care Instructions', 'textarea', '[]', true, 70, 'e.g. Hand wash gently; microwave safe unless gold-rimmed.', ''),

        ('home', 'product_type', 'Product type', 'chips', '["Cushion Cover","Planter","Lantern","Table Linen","Basket","Wall Accent"]', true, 5, 'Select home piece', ''),
        ('home', 'material', 'Primary Material', 'text', '[]', true, 10, 'e.g. Organic Cotton, Cane & Bamboo, Terracotta', ''),
        ('home', 'dimensions_lxwxh', 'Dimensions (L x W x H cm)', 'text', '[]', true, 20, 'e.g. 40 x 40 x 5', 'cm'),
        ('home', 'item_weight_g', 'Item Net Weight', 'number', '[]', false, 30, 'e.g. 300', 'g'),
        ('home', 'finish', 'Finish / Craft Detail', 'text', '[]', false, 40, 'e.g. Natural beeswax finish / Hand-block printed', ''),
        ('home', 'fragility_notes', 'Fragility & Packing Type', 'select', '["Standard protective pack","Fragile - extra honeycomb / bubble wrap","Folded moisture-safe wrap"]', true, 50, 'Choose handling note', ''),
        ('home', 'origin_region', 'Craft Origin / Cluster', 'text', '[]', true, 60, 'e.g. Jaipur, Rajasthan', ''),
        ('home', 'care_instructions', 'Care Instructions', 'textarea', '[]', true, 70, 'e.g. Wipe dry with soft cloth; keep away from direct dampness.', ''),

        ('brass-metalwork', 'product_type', 'Product type', 'chips', '["Sculpture","Diya / Lamp","Bowl","Bell","Home Accent"]', true, 5, 'Select metalwork piece', ''),
        ('brass-metalwork', 'material', 'Alloy / Metal', 'text', '[]', true, 10, 'e.g. Lost-wax Dhokra Brass, Bell Metal', ''),
        ('brass-metalwork', 'dimensions_lxwxh', 'Dimensions (L x W x H cm)', 'text', '[]', true, 20, 'e.g. 16 x 10 x 22', 'cm'),
        ('brass-metalwork', 'item_weight_g', 'Item Net Weight', 'number', '[]', false, 30, 'e.g. 850', 'g'),
        ('brass-metalwork', 'finish', 'Patina / Finish', 'text', '[]', false, 40, 'e.g. Antique Matte, Polished Lacquered Brass', ''),
        ('brass-metalwork', 'fragility_notes', 'Fragility & Packing Type', 'select', '["Heavy brass / solid craft protective pack","Fragile delicate carving pack","Standard protective pack"]', true, 50, 'Choose handling note', ''),
        ('brass-metalwork', 'origin_region', 'Craft Origin / Cluster', 'text', '[]', true, 60, 'e.g. Bastar, Chhattisgarh / Moradabad, UP', ''),
        ('brass-metalwork', 'care_instructions', 'Care Instructions', 'textarea', '[]', true, 70, 'e.g. Clean with dry cotton cloth or pitambari; dry immediately.', ''),

        ('arts', 'product_type', 'Product type', 'chips', '["Painting","Wall Hanging","Miniature Art","Print"]', true, 5, 'Select art form', ''),
        ('arts', 'material', 'Medium & Surface', 'text', '[]', true, 10, 'e.g. Natural mineral pigments on handmade paper / cloth', ''),
        ('arts', 'dimensions_lxwxh', 'Artwork Size (L x W cm)', 'text', '[]', true, 20, 'e.g. 45 x 30', 'cm'),
        ('arts', 'finish', 'Framing & Mounting', 'select', '["Unframed rolled in protective tube","Unframed flat backed","Framed & ready to hang"]', false, 30, 'Choose framing state', ''),
        ('arts', 'fragility_notes', 'Fragility & Packing Type', 'select', '["Flat acid-free rigid board pack","Protective kraft tube pack","Fragile - extra honeycomb / bubble wrap"]', true, 40, 'Choose packing note', ''),
        ('arts', 'origin_region', 'Craft Origin / Cluster', 'text', '[]', true, 50, 'e.g. Madhubani, Bihar', ''),
        ('arts', 'care_instructions', 'Care Instructions', 'textarea', '[]', true, 60, 'e.g. Frame behind UV glass; keep away from direct moisture.', ''),

        ('gifts', 'product_type', 'Product type', 'chips', '["Gift Box","Jewellery Box","Coaster Set","Keepsake","Festive Hamper"]', true, 5, 'Select gift piece', ''),
        ('gifts', 'material', 'Primary Material', 'text', '[]', true, 10, 'e.g. Sheesham Wood, Brass & Lacquer', ''),
        ('gifts', 'dimensions_lxwxh', 'Dimensions (L x W x H cm)', 'text', '[]', true, 20, 'e.g. 18 x 12 x 8', 'cm'),
        ('gifts', 'fragility_notes', 'Fragility & Packing Type', 'select', '["Gift-ready protective box","Fragile - extra honeycomb / bubble wrap","Standard protective pack"]', true, 30, 'Choose packing note', ''),
        ('gifts', 'origin_region', 'Craft Origin / Cluster', 'text', '[]', true, 40, 'e.g. Saharanpur, Uttar Pradesh', ''),
        ('gifts', 'care_instructions', 'Care Instructions', 'textarea', '[]', true, 50, 'e.g. Dust gently with soft dry cloth.', '')
) AS v(target_slug, attribute_key, label, field_type, options_json, required, sort_order, placeholder, unit)
  ON c.slug = v.target_slug
ON CONFLICT (category_slug, product_type, attribute_key) DO NOTHING;

ALTER TABLE products
    ADD COLUMN IF NOT EXISTS product_type TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS craft_attributes JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE product_media
    ADD COLUMN IF NOT EXISTS sort_order INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS is_primary BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE product_media pm
SET is_primary = TRUE
FROM products p
WHERE pm.product_id = p.id
  AND pm.status = 'ready'
  AND pm.public_url = p.image_url
  AND NOT EXISTS (
      SELECT 1 FROM product_media pm2 WHERE pm2.product_id = p.id AND pm2.is_primary
  );
