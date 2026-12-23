-- Kiriman delta stok yang sudah diterapkan; percobaan ulang dengan op_id sama diabaikan.
CREATE TABLE stock_ops (
    remote_id  uuid NOT NULL REFERENCES products(remote_id) ON DELETE CASCADE,
    op_id      uuid NOT NULL,
    delta      integer NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (remote_id, op_id)
);

-- Versi backup sebelumnya, supaya backup dari HP kosong tidak menghilangkan yang lama.
CREATE TABLE store_backup_history (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    store_id   uuid NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    data       jsonb NOT NULL,
    created_at timestamptz NOT NULL
);
CREATE INDEX store_backup_history_store_id_idx ON store_backup_history (store_id, id DESC);
