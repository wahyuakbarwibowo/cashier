ALTER TABLE users ADD COLUMN last_login_at timestamptz;

-- CRM pemilik aplikasi: toko sebagai pelanggan.
CREATE TABLE store_crm (
    store_id       uuid PRIMARY KEY REFERENCES stores(id) ON DELETE CASCADE,
    stage          text NOT NULL DEFAULT 'prospek' CHECK (stage IN ('prospek', 'trial', 'aktif', 'berhenti')),
    contact_name   text NOT NULL DEFAULT '',
    contact_phone  text NOT NULL DEFAULT '',
    next_follow_up date
);

CREATE TABLE store_notes (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    store_id   uuid NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    body       text NOT NULL CHECK (body <> ''),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX store_notes_store_id_idx ON store_notes (store_id, id DESC);
