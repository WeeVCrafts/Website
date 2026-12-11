ALTER TABLE products ADD COLUMN preparation_days smallint
    CHECK (preparation_days BETWEEN 0 AND 14);
