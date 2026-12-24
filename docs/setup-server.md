# Server AminMart Kasir

API Go (`server/`) + PostgreSQL + Caddy di satu VPS Ubuntu, tanpa Docker.

## Deploy
1. Buat A record `api.example.com` ke IP server (Caddy butuh ini untuk HTTPS).
2. Salin `server/deploy.env.example` menjadi `server/deploy.env`, isi host SSH dan domain, lalu jalankan `server/deploy.sh`. Aman diulang untuk update.
3. Di server: `sudo kasir-superadmin email@contoh.com`.
4. Di app: masuk sebagai super admin, buat toko dan tambah admin. Paket toko diatur di dashboard web.

## Memulihkan data terhapus
Hapus toko dan akun adalah soft delete (`deleted_at`). Pulihkan lewat menu Terhapus di dashboard. Versi backup lama ada di panel Kelola toko.

## Reset password lewat email (opsional)
Isi `SMTP_*` di `/etc/kasir-api.env`, lalu `sudo systemctl restart kasir-api`.

## Operasional
- Log: `journalctl -u kasir-api` (disimpan 14 hari, maks 200 MB).
- Backup: `/var/backups/kasir/` (7 hari bergilir, di server yang sama; salin ke luar server secara berkala).
- Pulihkan: `sudo -u postgres pg_restore --clean -d kasir /var/backups/kasir/kasir-N.dump`.

## Pengujian
`TEST_DATABASE_URL=postgres://...database-kosong go test ./...` di folder `server/`.

## Dashboard web (`dashboard/`)
Khusus super admin: ringkasan, toko dan CRM, serta akun. Salin `vercel.json.example` menjadi `vercel.json`, isi domain API, lalu deploy dari folder `dashboard/` dengan `vercel deploy --prod` (Vercel menjalankan build-nya). Dibuat dengan Svelte, Vite, dan shadcn-svelte. Coba di laptop: `npm ci`, lalu `API_URL=<alamat API> npm run dev`. Request `/v1/*` diteruskan Vercel ke API, jadi HTTPS API harus sudah aktif.

## Portal pemilik toko (`portal/`)
Info paket, pendaftaran toko, kelola kasir, dan permintaan naik paket. Halaman statis tanpa build. Deploy sama seperti dashboard, sebagai proyek Vercel terpisah. Permintaan paket masuk ke catatan CRM dan follow-up hari itu.

## Paket
Batas akun dan fitur tiap paket ada di `server/plans.go`. Saat mengubahnya, samakan teks di `portal/app.js` dan `dashboard/src/StoreSheet.svelte`.
