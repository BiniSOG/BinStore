CREATE TABLE drivers (
    user_id        UUID PRIMARY KEY,
    name           TEXT NOT NULL DEFAULT '',
    phone          TEXT NOT NULL DEFAULT '',
    vehicle_type   TEXT NOT NULL DEFAULT 'motorbike' CHECK (vehicle_type IN ('bicycle','motorbike','car','on_foot')),
    vehicle_plate  TEXT NOT NULL DEFAULT '',
    kyc_status     TEXT NOT NULL DEFAULT 'not_submitted' CHECK (kyc_status IN ('not_submitted','pending','approved','rejected')),
    kyc_reason     TEXT NOT NULL DEFAULT '',
    is_online      BOOLEAN NOT NULL DEFAULT false,
    blocked_until  TIMESTAMPTZ,
    last_lat       DOUBLE PRECISION,
    last_lng       DOUBLE PRECISION,
    last_seen_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX drivers_online ON drivers(is_online, kyc_status);

CREATE TABLE driver_documents (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    driver_id   UUID NOT NULL REFERENCES drivers(user_id) ON DELETE CASCADE,
    doc_type    TEXT NOT NULL CHECK (doc_type IN ('national_id','driving_license','vehicle_registration','selfie','other')),
    url         TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE deliveries (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id         UUID NOT NULL UNIQUE,
    order_number     TEXT NOT NULL,
    customer_id      UUID NOT NULL,
    customer_name    TEXT NOT NULL DEFAULT '',
    customer_phone   TEXT NOT NULL DEFAULT '',
    store_id         UUID NOT NULL,
    store_owner_id   UUID,
    store_name       TEXT NOT NULL,
    store_phone      TEXT NOT NULL DEFAULT '',
    store_address    TEXT NOT NULL DEFAULT '',
    store_lat        DOUBLE PRECISION NOT NULL,
    store_lng        DOUBLE PRECISION NOT NULL,
    drop_address     TEXT NOT NULL DEFAULT '',
    drop_lat         DOUBLE PRECISION NOT NULL,
    drop_lng         DOUBLE PRECISION NOT NULL,
    subcity          TEXT NOT NULL DEFAULT '',
    item_count       INT NOT NULL DEFAULT 0,
    order_total      NUMERIC(12,2) NOT NULL DEFAULT 0,
    distance_km      NUMERIC(8,2) NOT NULL,
    base_pay         NUMERIC(12,2) NOT NULL,
    incentive        NUMERIC(12,2) NOT NULL DEFAULT 0,
    tip              NUMERIC(12,2) NOT NULL DEFAULT 0,
    payout           NUMERIC(12,2) NOT NULL,
    status           TEXT NOT NULL DEFAULT 'searching' CHECK (status IN ('searching','offered','assigned','arrived','picked_up','delivered','cancelled')),
    driver_id        UUID REFERENCES drivers(user_id),
    driver_lat       DOUBLE PRECISION,
    driver_lng       DOUBLE PRECISION,
    driver_seen_at   TIMESTAMPTZ,
    attempts         INT NOT NULL DEFAULT 0,
    needs_admin      BOOLEAN NOT NULL DEFAULT false,
    promise_at       TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    assigned_at      TIMESTAMPTZ,
    arrived_at       TIMESTAMPTZ,
    picked_at        TIMESTAMPTZ,
    delivered_at     TIMESTAMPTZ,
    cancelled_at     TIMESTAMPTZ
);
CREATE INDEX deliveries_status ON deliveries(status, created_at);
CREATE INDEX deliveries_driver ON deliveries(driver_id, status);

CREATE TABLE delivery_offers (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    delivery_id   UUID NOT NULL REFERENCES deliveries(id) ON DELETE CASCADE,
    driver_id     UUID NOT NULL REFERENCES drivers(user_id),
    status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','accepted','rejected','expired','withdrawn')),
    distance_km   NUMERIC(8,2) NOT NULL DEFAULT 0,
    expires_at    TIMESTAMPTZ NOT NULL,
    responded_at  TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX delivery_offers_pending ON delivery_offers(status, expires_at);
CREATE INDEX delivery_offers_driver ON delivery_offers(driver_id, status);

CREATE TABLE driver_cancellations (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    driver_id     UUID NOT NULL REFERENCES drivers(user_id),
    delivery_id   UUID NOT NULL REFERENCES deliveries(id),
    order_number  TEXT NOT NULL,
    reason        TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX driver_cancellations_driver ON driver_cancellations(driver_id, created_at DESC);

CREATE TABLE earnings (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    driver_id     UUID NOT NULL REFERENCES drivers(user_id),
    delivery_id   UUID NOT NULL UNIQUE REFERENCES deliveries(id),
    order_number  TEXT NOT NULL,
    distance_km   NUMERIC(8,2) NOT NULL,
    base_pay      NUMERIC(12,2) NOT NULL,
    incentive     NUMERIC(12,2) NOT NULL,
    tip           NUMERIC(12,2) NOT NULL,
    total         NUMERIC(12,2) NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX earnings_driver ON earnings(driver_id, created_at DESC);

CREATE TABLE weekly_statements (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    driver_id     UUID NOT NULL REFERENCES drivers(user_id),
    week_start    DATE NOT NULL,
    week_end      DATE NOT NULL,
    trips         INT NOT NULL,
    distance_km   NUMERIC(10,2) NOT NULL,
    base_pay      NUMERIC(12,2) NOT NULL,
    incentives    NUMERIC(12,2) NOT NULL,
    tips          NUMERIC(12,2) NOT NULL,
    total         NUMERIC(12,2) NOT NULL,
    generated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (driver_id, week_start)
);
