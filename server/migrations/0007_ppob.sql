-- PPOB lewat satu akun Digiflazz (Buyer). Dinyalakan per toko; tiap toko memakai saldonya sendiri.
ALTER TABLE stores
    ADD COLUMN ppob_enabled boolean NOT NULL DEFAULT false,
    ADD COLUMN ppob_balance bigint NOT NULL DEFAULT 0 CHECK (ppob_balance >= 0);

-- Salinan daftar harga Digiflazz. Semua nominal dalam rupiah utuh.
CREATE TABLE ppob_products (
    sku         text PRIMARY KEY,
    kind        text NOT NULL CHECK (kind IN ('prepaid', 'pasca')),
    name        text NOT NULL,
    category    text NOT NULL,
    brand       text NOT NULL,
    type        text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    price       bigint NOT NULL,  -- pascabayar: biaya admin
    is_active   boolean NOT NULL,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- id dibuat aplikasi kasir dan dikirim sebagai ref_id, jadi percobaan ulang tidak membeli dua kali.
CREATE TABLE ppob_transactions (
    id            uuid PRIMARY KEY,
    store_id      uuid NOT NULL REFERENCES stores(id),
    user_id       uuid REFERENCES users(id),
    sku           text NOT NULL,
    kind          text NOT NULL CHECK (kind IN ('prepaid', 'pasca')),
    product_name  text NOT NULL,
    customer_no   text NOT NULL,
    customer_name text NOT NULL DEFAULT '',
    base_price    bigint NOT NULL,            -- yang dibayar ke Digiflazz
    price         bigint NOT NULL CHECK (price > 0), -- yang dipotong dari saldo toko
    bill          bigint NOT NULL DEFAULT 0,  -- pascabayar: total tagihan pelanggan
    status        text NOT NULL CHECK (status IN ('inquiry', 'pending', 'success', 'failed')),
    sn            text NOT NULL DEFAULT '',
    rc            text NOT NULL DEFAULT '',
    message       text NOT NULL DEFAULT '',
    testing       boolean NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    checked_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ppob_transactions_store_id_idx ON ppob_transactions (store_id, created_at DESC);
CREATE INDEX ppob_transactions_pending_idx ON ppob_transactions (checked_at) WHERE status = 'pending';

-- Buku besar saldo; hanya ditambah. (kind, ref) unik mencegah potong atau kembali dua kali.
CREATE TABLE ppob_ledger (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    store_id      uuid NOT NULL REFERENCES stores(id),
    kind          text NOT NULL CHECK (kind IN ('topup', 'purchase', 'refund')),
    ref           uuid NOT NULL,
    amount        bigint NOT NULL CHECK (amount <> 0),
    balance_after bigint NOT NULL,
    note          text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (kind, ref)
);
CREATE INDEX ppob_ledger_store_id_idx ON ppob_ledger (store_id, id DESC);
