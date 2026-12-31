# AminMart Kasir

<img src="assets/aminmart-logo.png" alt="Logo AminMart" width="160">

Aplikasi kasir Android untuk warung, toko, dan agen pulsa. Penjualan, stok, hutang, dan laporan tercatat di satu HP, dan kasir tetap bisa berjualan saat internet mati.

**[Portal & daftar toko](https://aminmart.web.id)** · **[Unduh APK](https://wahyuakbarwibowo.github.io/cashier/apk/cashier/app-release.apk)** · [Panduan pasang](https://wahyuakbarwibowo.github.io/cashier/install.html) · [Riwayat versi](CHANGELOG.md)

## Mulai pakai
1. Daftarkan toko di [portal](https://aminmart.web.id), cukup dengan nomor HP.
2. Pasang APK di HP Android 8.0 ke atas.
3. Masuk dengan akun yang sama, lalu tambahkan produk dan mulai berjualan.

Login pertama butuh internet. Setelah itu data toko bisa dibuka tanpa koneksi.

## Fitur
- **Kasir:** scan barcode dengan kamera, harga satuan dan paket, varian produk, serta validasi stok saat checkout.
- **Struk:** cetak ke printer thermal Bluetooth 58 mm.
- **Hutang dan piutang:** tercatat otomatis saat pembayaran kurang, dengan jatuh tempo dan tagih lewat WhatsApp.
- **Produk digital:** catat pulsa, token PLN, e-wallet, dan tagihan. PPOB online lewat Digiflazz tersedia untuk toko yang diaktifkan.
- **Laporan:** omzet, laba rugi, pengeluaran, stok rendah, dan riwayat stok.
- **Shift dan pegawai:** hitung selisih kas tiap shift, dan bedakan akses pemilik toko dan kasir.
- **Data:** backup dan pulihkan lewat JSON atau Excel. Sinkron produk dan backup cloud tersedia sesuai paket toko. Lihat [panduan Excel/PDF](docs/EXCEL_PDF_DATA.md).

## Isi repo
| Folder | Isi | Teknologi |
|---|---|---|
| `app/` | Aplikasi kasir | Kotlin, Jetpack Compose, Room |
| `server/` | API akun, paket, sinkron, backup, dan PPOB | Go, PostgreSQL |
| `dashboard/` | Dashboard pemilik aplikasi | Svelte 5, Vite, Tailwind |
| `portal/` | Pendaftaran dan pengelolaan toko | HTML, CSS, JavaScript tanpa build |
| `web/` | Situs GitHub Pages dan APK | HTML |

Data transaksi disimpan di HP, satu database per toko. Server menangani akun, paket, sinkron produk, backup cloud, dan PPOB.

## Menjalankan dari kode
Butuh JDK 17 atau lebih baru, Android SDK 35, dan HP dengan USB debugging atau emulator.

```bash
git clone https://github.com/wahyuakbarwibowo/cashier.git
cd cashier
cp api.properties.example api.properties   # isi alamat server Anda
make dev                                   # build, pasang, dan jalankan
```

| Perintah | Kegunaan |
|---|---|
| `make build` | Build APK debug |
| `make test` | Unit test |
| `make lint` | Pemeriksaan lint |
| `make logs` | Log aplikasi dari HP |
| `make release-signed` | APK rilis; butuh `signing.properties` |
| `make help` | Semua perintah |

Untuk memasang server sendiri, ikuti [docs/setup-server.md](docs/setup-server.md). Dashboard dijalankan dengan `npm install && npm run dev` di folder `dashboard/`.

`api.properties`, `signing.properties`, `server/deploy.env`, dan `vercel.json` berisi konfigurasi lokal. Jangan di-commit; salin dari file `.example` masing-masing.

## Kalau ada masalah
- **HP tidak terdeteksi:** jalankan `adb kill-server`, sambungkan ulang USB, lalu cek `adb devices`.
- **Aplikasi tertutup sendiri:** lihat penyebabnya dengan `make logs-crash`.
- **Printer tidak tersambung:** pasangkan printer di pengaturan Bluetooth HP dan izinkan akses Bluetooth untuk aplikasi.

`make db-clear` dan menghapus aplikasi akan **menghapus semua data toko di HP**. Backup dulu sebelum melakukannya.

---

Dibuat oleh **Wahyu Akbar Wibowo**.
