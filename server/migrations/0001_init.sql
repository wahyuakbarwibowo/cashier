CREATE TABLE stores (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    address    text,
    phone      text,
    is_active  boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    store_id      uuid REFERENCES stores(id) ON DELETE SET NULL,
    email         text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    full_name     text NOT NULL DEFAULT '',
    role          text NOT NULL DEFAULT 'kasir' CHECK (role IN ('super_admin', 'admin', 'kasir')),
    is_active     boolean NOT NULL DEFAULT true,
    is_approved   boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX users_store_id_idx ON users (store_id);

-- Hanya hash token yang disimpan; isi tabel ini tidak bisa dipakai untuk login.
CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('session', 'reset')),
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);

CREATE TABLE store_feature_flags (
    store_id    uuid NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    feature_key text NOT NULL CHECK (feature_key IN ('cloud_product_sync', 'cloud_backup')),
    enabled     boolean NOT NULL DEFAULT false,
    expires_at  timestamptz,
    PRIMARY KEY (store_id, feature_key)
);

CREATE TABLE products (
    remote_id              uuid PRIMARY KEY,
    store_id               uuid NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    code                   text,
    name                   text NOT NULL,
    purchase_price         double precision NOT NULL DEFAULT 0,
    purchase_package_price double precision NOT NULL DEFAULT 0,
    purchase_package_qty   integer NOT NULL DEFAULT 0,
    selling_price          double precision NOT NULL DEFAULT 0,
    package_price          double precision NOT NULL DEFAULT 0,
    package_qty            integer NOT NULL DEFAULT 0,
    discount               double precision NOT NULL DEFAULT 0,
    stock                  integer NOT NULL DEFAULT 0,
    low_stock_threshold    integer NOT NULL DEFAULT 5,
    created_at             text,
    updated_at             text,
    sync_updated_at        bigint NOT NULL,
    is_deleted             boolean NOT NULL DEFAULT false
);
CREATE INDEX products_store_id_idx ON products (store_id, remote_id);

CREATE TABLE store_backups (
    store_id   uuid PRIMARY KEY REFERENCES stores(id) ON DELETE CASCADE,
    data       jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
