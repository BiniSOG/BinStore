-- Replica of merchant-service data needed for commissions.
CREATE TABLE merchant_accounts (
    merchant_id     UUID PRIMARY KEY,
    owner_user_id   UUID NOT NULL,
    name            TEXT NOT NULL,
    commission_rate NUMERIC(5,4) NOT NULL DEFAULT 0.10,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE payments (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id         UUID NOT NULL,
    order_number     TEXT NOT NULL DEFAULT '',
    customer_id      UUID NOT NULL,
    merchant_id      UUID NOT NULL,
    amount           NUMERIC(12,2) NOT NULL CHECK (amount >= 0),
    currency         TEXT NOT NULL DEFAULT 'ETB',
    method           TEXT NOT NULL CHECK (method IN ('telebirr','chapa','arifpay')),
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','succeeded','failed','refunded','partially_refunded','superseded')),
    provider_ref     TEXT NOT NULL DEFAULT '',
    checkout_url     TEXT NOT NULL DEFAULT '',
    return_url       TEXT NOT NULL DEFAULT '',
    refunded_amount  NUMERIC(12,2) NOT NULL DEFAULT 0,
    failure_reason   TEXT NOT NULL DEFAULT '',
    paid_at          TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX payments_order ON payments(order_id, created_at DESC);
CREATE INDEX payments_status ON payments(status, created_at);

CREATE TABLE refunds (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_id    UUID NOT NULL REFERENCES payments(id),
    order_id      UUID NOT NULL,
    issue_id      TEXT NOT NULL DEFAULT '',
    amount        NUMERIC(12,2) NOT NULL,
    reason        TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'succeeded',
    provider_ref  TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- One refund per issue / per full-order refund request.
CREATE UNIQUE INDEX refunds_issue ON refunds(order_id, issue_id);

-- Tokenized payment methods: raw account / card numbers are never stored.
CREATE TABLE payment_methods (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL,
    provider    TEXT NOT NULL CHECK (provider IN ('telebirr','chapa','arifpay')),
    kind        TEXT NOT NULL CHECK (kind IN ('wallet','card')),
    label       TEXT NOT NULL DEFAULT '',
    token       TEXT NOT NULL DEFAULT '',
    brand       TEXT NOT NULL DEFAULT '',
    last4       TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'pending_verification' CHECK (status IN ('pending_verification','active')),
    is_default  BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX payment_methods_user ON payment_methods(user_id);

CREATE TABLE payouts (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id   UUID NOT NULL,
    period_start  TIMESTAMPTZ NOT NULL,
    period_end    TIMESTAMPTZ NOT NULL,
    gross_sales   NUMERIC(12,2) NOT NULL,
    commission    NUMERIC(12,2) NOT NULL,
    refunds       NUMERIC(12,2) NOT NULL,
    net_amount    NUMERIC(12,2) NOT NULL,
    status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','completed')),
    reference     TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at  TIMESTAMPTZ
);
CREATE INDEX payouts_merchant ON payouts(merchant_id, created_at DESC);

-- Merchant ledger: sale (+), commission (-), refund (-). payout = sales - commission - refunds.
CREATE TABLE ledger_entries (
    id           BIGSERIAL PRIMARY KEY,
    merchant_id  UUID NOT NULL,
    order_id     UUID NOT NULL,
    order_number TEXT NOT NULL DEFAULT '',
    type         TEXT NOT NULL CHECK (type IN ('sale','commission','refund')),
    amount       NUMERIC(12,2) NOT NULL,
    ref          TEXT NOT NULL DEFAULT '',
    payout_id    UUID REFERENCES payouts(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ledger_unique ON ledger_entries(order_id, type, ref);
CREATE INDEX ledger_merchant ON ledger_entries(merchant_id, payout_id, created_at);
