-- Replica of merchant-service stores (merchant.updated events).
CREATE TABLE stores (
    id              UUID PRIMARY KEY,
    owner_user_id   UUID NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    phone           TEXT NOT NULL DEFAULT '',
    address         TEXT NOT NULL DEFAULT '',
    subcity         TEXT NOT NULL DEFAULT '',
    lat             DOUBLE PRECISION NOT NULL,
    lng             DOUBLE PRECISION NOT NULL,
    prep_minutes    INT NOT NULL DEFAULT 8,
    status          TEXT NOT NULL,
    is_open         BOOLEAN NOT NULL DEFAULT true,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE cart_items (
    user_id     UUID NOT NULL,
    product_id  UUID NOT NULL,
    store_id    UUID NOT NULL,
    quantity    INT NOT NULL CHECK (quantity > 0),
    added_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, product_id)
);

CREATE TABLE coupons (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code            TEXT NOT NULL UNIQUE,
    title           TEXT NOT NULL DEFAULT '',
    description     TEXT NOT NULL DEFAULT '',
    discount_type   TEXT NOT NULL CHECK (discount_type IN ('percent','flat','free_delivery')),
    discount_value  NUMERIC(12,2) NOT NULL DEFAULT 0,
    max_discount    NUMERIC(12,2) NOT NULL DEFAULT 0,
    min_order       NUMERIC(12,2) NOT NULL DEFAULT 0,
    starts_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    ends_at         TIMESTAMPTZ,
    usage_limit     INT NOT NULL DEFAULT 0,
    per_user_limit  INT NOT NULL DEFAULT 1,
    used_count      INT NOT NULL DEFAULT 0,
    first_order_only BOOLEAN NOT NULL DEFAULT false,
    is_public       BOOLEAN NOT NULL DEFAULT true,
    is_active       BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE SEQUENCE order_number_seq START 100001;

CREATE TABLE orders (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    number           TEXT NOT NULL UNIQUE,
    customer_id      UUID NOT NULL,
    customer_name    TEXT NOT NULL DEFAULT '',
    customer_phone   TEXT NOT NULL DEFAULT '',
    store_id         UUID NOT NULL REFERENCES stores(id),
    status           TEXT NOT NULL,
    subtotal         NUMERIC(12,2) NOT NULL,
    discount         NUMERIC(12,2) NOT NULL DEFAULT 0,
    delivery_fee     NUMERIC(12,2) NOT NULL DEFAULT 0,
    tip              NUMERIC(12,2) NOT NULL DEFAULT 0,
    total            NUMERIC(12,2) NOT NULL,
    coupon_id        UUID REFERENCES coupons(id),
    coupon_code      TEXT NOT NULL DEFAULT '',
    payment_method   TEXT NOT NULL,
    payment_status   TEXT NOT NULL DEFAULT 'pending',
    payment_id       TEXT NOT NULL DEFAULT '',
    refunded_amount  NUMERIC(12,2) NOT NULL DEFAULT 0,
    drop_address     JSONB NOT NULL,
    drop_lat         DOUBLE PRECISION NOT NULL,
    drop_lng         DOUBLE PRECISION NOT NULL,
    subcity          TEXT NOT NULL DEFAULT '',
    notes            TEXT NOT NULL DEFAULT '',
    delivery_otp     TEXT NOT NULL,
    eta_minutes      INT NOT NULL,
    promise_at       TIMESTAMPTZ,
    driver_id        UUID,
    driver_name      TEXT NOT NULL DEFAULT '',
    driver_vehicle   TEXT NOT NULL DEFAULT '',
    is_delayed       BOOLEAN NOT NULL DEFAULT false,
    reason           TEXT NOT NULL DEFAULT '',
    placed_at        TIMESTAMPTZ,
    confirmed_at     TIMESTAMPTZ,
    packed_at        TIMESTAMPTZ,
    assigned_at      TIMESTAMPTZ,
    picked_at        TIMESTAMPTZ,
    delivered_at     TIMESTAMPTZ,
    cancelled_at     TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX orders_customer ON orders(customer_id, created_at DESC);
CREATE INDEX orders_store_status ON orders(store_id, status, promise_at);
CREATE INDEX orders_status_created ON orders(status, created_at DESC);

CREATE TABLE order_items (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id    UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    product_id  UUID NOT NULL,
    sku         TEXT NOT NULL,
    name        TEXT NOT NULL,
    unit        TEXT NOT NULL DEFAULT '',
    image_url   TEXT NOT NULL DEFAULT '',
    unit_price  NUMERIC(12,2) NOT NULL,
    quantity    INT NOT NULL,
    line_total  NUMERIC(12,2) NOT NULL
);
CREATE INDEX order_items_order ON order_items(order_id);

CREATE TABLE order_events (
    id          BIGSERIAL PRIMARY KEY,
    order_id    UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    status      TEXT NOT NULL,
    note        TEXT NOT NULL DEFAULT '',
    actor       TEXT NOT NULL DEFAULT 'system',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX order_events_order ON order_events(order_id, id);

CREATE TABLE coupon_redemptions (
    coupon_id   UUID NOT NULL REFERENCES coupons(id),
    user_id     UUID NOT NULL,
    order_id    UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (coupon_id, order_id)
);

CREATE TABLE ratings (
    order_id     UUID PRIMARY KEY REFERENCES orders(id),
    customer_id  UUID NOT NULL,
    store_id     UUID NOT NULL,
    driver_id    UUID,
    stars        INT NOT NULL CHECK (stars BETWEEN 1 AND 5),
    driver_stars INT CHECK (driver_stars BETWEEN 1 AND 5),
    feedback     TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE issues (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id        UUID NOT NULL REFERENCES orders(id),
    customer_id     UUID NOT NULL,
    type            TEXT NOT NULL CHECK (type IN ('wrong_item','missing_item','damaged_item','quality','late_delivery','other')),
    description     TEXT NOT NULL DEFAULT '',
    photo_urls      TEXT[] NOT NULL DEFAULT '{}',
    items           JSONB NOT NULL DEFAULT '[]',
    refund_amount   NUMERIC(12,2) NOT NULL DEFAULT 0,
    status          TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','refund_pending','refunded','rejected','resolved')),
    resolution_note TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at     TIMESTAMPTZ
);
CREATE INDEX issues_status ON issues(status, created_at DESC);

INSERT INTO coupons(code, title, description, discount_type, discount_value, max_discount, min_order, per_user_limit, first_order_only)
VALUES ('WELCOME50', '50% off your first order', 'Up to 150 ETB off on your first BinStore order', 'percent', 50, 150, 200, 1, true),
       ('FREEDEL', 'Free delivery', 'Free delivery on orders above 300 ETB', 'free_delivery', 0, 0, 300, 5, false);
