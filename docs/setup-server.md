# Server AminMart Kasir

API Go (`server/`) + PostgreSQL + Caddy di satu VPS Ubuntu, tanpa Docker.

## Deploy
1. Buat A record `api.example.com` ke IP server (Caddy butuh ini untuk HTTPS).
2. Dari laptop: `server/deploy.sh my-server`. Aman diulang untuk update.
3. Di server: `sudo kasir-superadmin email@contoh.com`.
4. Di app: masuk sebagai super admin, buat toko, aktifkan paket Pro, tambah admin.

## Reset password lewat email (opsional)
Isi `SMTP_*` di `/etc/kasir-api.env`, lalu `sudo systemctl restart kasir-api`.

## Operasional
- Log: `journalctl -u kasir-api` (disimpan 14 hari, maks 200 MB).
- Backup: `/var/backups/kasir/` (7 hari bergilir, di server yang sama; salin ke luar server secara berkala).
- Pulihkan: `sudo -u postgres pg_restore --clean -d kasir /var/backups/kasir/kasir-N.dump`.

## Pengujian
`TEST_DATABASE_URL=postgres://...database-kosong go test ./...` di folder `server/`.

## Dashboard web (`dashboard/`)
Khusus super admin: ringkasan, toko dan CRM, serta akun. Deploy dari folder `dashboard/` dengan `vercel deploy --prod`. Request `/v1/*` diteruskan Vercel ke API, jadi HTTPS API harus sudah aktif.
