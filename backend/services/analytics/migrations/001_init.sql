-- Read model built from order.status_changed events.
CREATE TABLE order_facts (
    order_id          UUID PRIMARY KEY,
    order_number      TEXT NOT NULL,
    store_id          UUID NOT NULL,
    store_name        TEXT NOT NULL DEFAULT '',
    customer_id       UUID NOT NULL,
    subcity           TEXT NOT NULL DEFAULT '',
    status            TEXT NOT NULL,
    payment_method    TEXT NOT NULL DEFAULT '',
    subtotal          NUMERIC(12,2) NOT NULL DEFAULT 0,
    discount          NUMERIC(12,2) NOT NULL DEFAULT 0,
    delivery_fee      NUMERIC(12,2) NOT NULL DEFAULT 0,
    tip               NUMERIC(12,2) NOT NULL DEFAULT 0,
    total             NUMERIC(12,2) NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL,
    placed_at         TIMESTAMPTZ,
    promise_at        TIMESTAMPTZ,
    delivered_at      TIMESTAMPTZ,
    cancelled_at      TIMESTAMPTZ,
    delivery_minutes  NUMERIC(8,2),
    on_time           BOOLEAN,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX order_facts_placed ON order_facts(placed_at);
CREATE INDEX order_facts_subcity ON order_facts(subcity, placed_at);

CREATE TABLE order_item_facts (
    order_id    UUID NOT NULL REFERENCES order_facts(order_id) ON DELETE CASCADE,
    product_id  UUID NOT NULL,
    sku         TEXT NOT NULL DEFAULT '',
    name        TEXT NOT NULL,
    quantity    INT NOT NULL,
    line_total  NUMERIC(12,2) NOT NULL,
    PRIMARY KEY (order_id, product_id)
);
