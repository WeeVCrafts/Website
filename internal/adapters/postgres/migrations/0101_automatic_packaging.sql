CREATE TABLE seller_packaging_cartons (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    seller_id bigint NOT NULL REFERENCES sellers(id) ON DELETE CASCADE,
    pickup_location text NOT NULL,
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    measurements jsonb NOT NULL,
    stock integer CHECK (stock BETWEEN 0 AND 1000000),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX seller_packaging_active_carton
    ON seller_packaging_cartons(seller_id, pickup_location, name) WHERE active;

CREATE TABLE seller_packaging_pickups (
    seller_id bigint NOT NULL REFERENCES sellers(id) ON DELETE CASCADE,
    pickup_location text NOT NULL CHECK (length(pickup_location) BETWEEN 1 AND 100),
    postal_code text NOT NULL CHECK (postal_code ~ '^[1-9][0-9]{5}$'),
    verified_by bigint REFERENCES users(id),
    PRIMARY KEY (seller_id, pickup_location)
);

CREATE TABLE variant_packaging_measurements (
    variant_id bigint PRIMARY KEY REFERENCES product_variants(id) ON DELETE CASCADE,
    measurements jsonb NOT NULL,
    pickup_location text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE checkout_carton_reservations (
    order_id bigint NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    carton_id bigint NOT NULL REFERENCES seller_packaging_cartons(id),
    quantity integer NOT NULL CHECK (quantity BETWEEN 1 AND 32),
    PRIMARY KEY (order_id, carton_id)
);
CREATE INDEX checkout_carton_reservations_carton ON checkout_carton_reservations(carton_id);

CREATE TABLE checkout_packing_measurement_reviews (
    order_id bigint NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    seller_id bigint NOT NULL REFERENCES sellers(id) ON DELETE CASCADE,
    parcel_index integer NOT NULL CHECK (parcel_index BETWEEN 1 AND 32),
    revision bigint NOT NULL,
    quote jsonb NOT NULL,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (order_id, seller_id, parcel_index)
);

ALTER TABLE marketplace_packages
    ADD COLUMN packing_plan_index integer CHECK (packing_plan_index BETWEEN 1 AND 32),
    ADD COLUMN checkout_transit_days integer CHECK (checkout_transit_days BETWEEN 0 AND 365),
    ADD COLUMN revalidated_freight_cents bigint CHECK (revalidated_freight_cents > 0);
CREATE UNIQUE INDEX marketplace_packages_packing_plan_index
    ON marketplace_packages(order_id, seller_id, packing_plan_index) WHERE packing_plan_index IS NOT NULL;
