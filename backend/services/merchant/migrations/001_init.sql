CREATE TABLE merchants (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id       UUID NOT NULL UNIQUE,
    business_name       TEXT NOT NULL,
    owner_name          TEXT NOT NULL,
    phone               TEXT NOT NULL,
    email               TEXT NOT NULL DEFAULT '',
    business_license_no TEXT NOT NULL,
    tin                 TEXT NOT NULL DEFAULT '',
    address             TEXT NOT NULL,
    subcity             TEXT NOT NULL,
    city                TEXT NOT NULL DEFAULT 'Addis Ababa',
    lat                 DOUBLE PRECISION NOT NULL,
    lng                 DOUBLE PRECISION NOT NULL,
    prep_minutes        INT NOT NULL DEFAULT 8,
    commission_rate     NUMERIC(5,4) NOT NULL DEFAULT 0.10,
    is_open             BOOLEAN NOT NULL DEFAULT true,
    status              TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','suspended')),
    status_reason       TEXT NOT NULL DEFAULT '',
    approved_at         TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX merchants_status ON merchants(status, created_at DESC);

CREATE TABLE kyc_documents (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id UUID NOT NULL REFERENCES merchants(id) ON DELETE CASCADE,
    doc_type    TEXT NOT NULL CHECK (doc_type IN ('business_license','national_id','tin_certificate','other')),
    url         TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX kyc_documents_merchant ON kyc_documents(merchant_id);
