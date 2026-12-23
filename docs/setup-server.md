# Server AminMart Kasir

API Go (`server/`) + PostgreSQL + Caddy di satu VPS Ubuntu, tanpa Docker.

## Deploy
1. Buat A record `api.example.com` ke IP server (Caddy butuh ini untuk HTTPS).
2. Salin `server/deploy.env.example` menjadi `server/deploy.env`, isi host SSH dan domain, lalu jalankan `server/deploy.sh`. Aman diulang untuk update.
3. Di server: `sudo kasir-superadmin email@contoh.com`.
4. Di app: masuk sebagai super admin, buat toko, aktifkan paket Pro, tambah admin.

## Memulihkan data terhapus
Hapus toko dan akun adalah soft delete (`deleted_at`). Untuk memulihkan, di server jalankan `sudo -u postgres psql kasir`:
```sql
UPDATE stores SET deleted_at = NULL WHERE id = '...';
UPDATE users  SET deleted_at = NULL WHERE id = '...'; -- gagal bila emailnya sudah dipakai akun lain
```

## Reset password lewat email (opsional)
Isi `SMTP_*` di `/etc/kasir-api.env`, lalu `sudo systemctl restart kasir-api`.

## Operasional
- Log: `journalctl -u kasir-api` (disimpan 14 hari, maks 200 MB).
- Backup: `/var/backups/kasir/` (7 hari bergilir, di server yang sama; salin ke luar server secara berkala).
- Pulihkan: `sudo -u postgres pg_restore --clean -d kasir /var/backups/kasir/kasir-N.dump`.

## Pengujian
`TEST_DATABASE_URL=postgres://...database-kosong go test ./...` di folder `server/`.

## Dashboard web (`dashboard/`)
Khusus super admin: ringkasan, toko dan CRM, serta akun. Salin `vercel.json.example` menjadi `vercel.json`, isi domain API, lalu deploy dari folder `dashboard/` dengan `vercel deploy --prod`. Request `/v1/*` diteruskan Vercel ke API, jadi HTTPS API harus sudah aktif.
