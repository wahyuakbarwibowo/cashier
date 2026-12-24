-- Akun boleh punya nomor HP, email, atau keduanya ('' = tidak diisi). Email tetap
-- NOT NULL karena aplikasi versi lama tidak bisa membaca profil dengan email null.
ALTER TABLE users ALTER COLUMN email SET DEFAULT '';
ALTER TABLE users ADD COLUMN phone text NOT NULL DEFAULT '';
ALTER TABLE users ADD CONSTRAINT users_contact_check CHECK (email <> '' OR phone <> '');
DROP INDEX users_email_key;
CREATE UNIQUE INDEX users_email_key ON users (email) WHERE deleted_at IS NULL AND email <> '';
CREATE UNIQUE INDEX users_phone_key ON users (phone) WHERE deleted_at IS NULL AND phone <> '';
