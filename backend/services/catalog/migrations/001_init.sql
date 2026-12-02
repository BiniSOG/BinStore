CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE categories (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL,
    slug        TEXT NOT NULL UNIQUE,
    icon_url    TEXT NOT NULL DEFAULT '',
    color       TEXT NOT NULL DEFAULT '#E8F5E9',
    sort_order  INT NOT NULL DEFAULT 0,
    is_active   BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Replica of merchant-service stores (merchant.updated events).
CREATE TABLE stores (
    id            UUID PRIMARY KEY,
    owner_user_id UUID NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    phone         TEXT NOT NULL DEFAULT '',
    address       TEXT NOT NULL DEFAULT '',
    subcity       TEXT NOT NULL DEFAULT '',
    lat           DOUBLE PRECISION NOT NULL,
    lng           DOUBLE PRECISION NOT NULL,
    prep_minutes  INT NOT NULL DEFAULT 8,
    status        TEXT NOT NULL,
    is_open       BOOLEAN NOT NULL DEFAULT true,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE products (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    store_id            UUID NOT NULL REFERENCES stores(id),
    category_id         UUID REFERENCES categories(id) ON DELETE SET NULL,
    sku                 TEXT NOT NULL,
    name                TEXT NOT NULL,
    description         TEXT NOT NULL DEFAULT '',
    price               NUMERIC(12,2) NOT NULL CHECK (price >= 0),
    mrp                 NUMERIC(12,2) NOT NULL DEFAULT 0,
    unit                TEXT NOT NULL DEFAULT '',
    image_url           TEXT NOT NULL DEFAULT '',
    stock               INT NOT NULL DEFAULT 0 CHECK (stock >= 0),
    low_stock_threshold INT NOT NULL DEFAULT 5,
    shelf_location      TEXT NOT NULL DEFAULT '',
    sold_count          INT NOT NULL DEFAULT 0,
    is_active           BOOLEAN NOT NULL DEFAULT true,
    deleted_at          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX products_store_sku ON products(store_id, sku) WHERE deleted_at IS NULL;
CREATE INDEX products_store_category ON products(store_id, category_id) WHERE deleted_at IS NULL;
CREATE INDEX products_name_trgm ON products USING gin (name gin_trgm_ops);

INSERT INTO categories(name, slug, color, sort_order) VALUES
 ('Groceries & Staples', 'groceries', '#FFF3E0', 1),
 ('Fruits & Vegetables', 'fruits-vegetables', '#E8F5E9', 2),
 ('Dairy, Bread & Eggs', 'dairy-bread-eggs', '#E3F2FD', 3),
 ('Snacks', 'snacks', '#FCE4EC', 4),
 ('Beverages', 'beverages', '#EDE7F6', 5),
 ('Meat & Fish', 'meat-fish', '#FFEBEE', 6),
 ('Household', 'household', '#E0F7FA', 7),
 ('Personal Care', 'personal-care', '#F3E5F5', 8),
 ('Baby Care', 'baby-care', '#FFFDE7', 9);
