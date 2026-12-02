CREATE TABLE users (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    role             TEXT NOT NULL CHECK (role IN ('customer','merchant','driver','admin')),
    phone            TEXT,
    email            TEXT,
    name             TEXT NOT NULL DEFAULT '',
    avatar_url       TEXT NOT NULL DEFAULT '',
    password_hash    TEXT,
    pin_hash         TEXT,
    pin_attempts     INT NOT NULL DEFAULT 0,
    pin_locked_until TIMESTAMPTZ,
    status           TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','blocked')),
    blocked_reason   TEXT NOT NULL DEFAULT '',
    last_login_at    TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_phone_role ON users(phone, role) WHERE phone IS NOT NULL;
CREATE UNIQUE INDEX users_email_role ON users(lower(email), role) WHERE email IS NOT NULL;
CREATE INDEX users_role_created ON users(role, created_at DESC);

CREATE TABLE refresh_tokens (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  TEXT NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_user ON refresh_tokens(user_id);

CREATE TABLE addresses (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    label       TEXT NOT NULL DEFAULT 'Home',
    line1       TEXT NOT NULL,
    line2       TEXT NOT NULL DEFAULT '',
    subcity     TEXT NOT NULL DEFAULT '',
    city        TEXT NOT NULL DEFAULT 'Addis Ababa',
    lat         DOUBLE PRECISION NOT NULL,
    lng         DOUBLE PRECISION NOT NULL,
    source      TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('gps','manual')),
    is_default  BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX addresses_user ON addresses(user_id);
