#!/bin/sh
# Dijalankan sebagai root di server, dari folder berisi binary dan file deploy.
# Aman diulang: password database dan data tidak ditimpa.
set -eu
# Boleh beberapa domain dipisah koma; yang pertama domain utama.
domain=${1:?Pemakaian: setup.sh <domain-api>[,<domain-lama>]}
cd "$(dirname "$0")"

export DEBIAN_FRONTEND=noninteractive
apt-get update -q
apt-get install -qy postgresql caddy

# Retensi log: journald (API, Caddy) dan log PostgreSQL 14 hari.
install -d /etc/systemd/journald.conf.d
printf '[Journal]\nSystemMaxUse=200M\nMaxRetentionSec=14day\n' >/etc/systemd/journald.conf.d/retention.conf
systemctl restart systemd-journald
cat >/etc/logrotate.d/postgresql-common <<'CONF'
/var/log/postgresql/*.log {
    daily
    rotate 14
    compress
    delaycompress
    notifempty
    missingok
    copytruncate
    su root root
}
CONF

# Batas memori PostgreSQL untuk server 2 GB.
PGVER=$(ls /etc/postgresql | sort -V | tail -1)
cat >/etc/postgresql/$PGVER/main/conf.d/kasir.conf <<'CONF'
max_connections = 30
shared_buffers = 256MB
effective_cache_size = 768MB
work_mem = 4MB
maintenance_work_mem = 64MB
CONF
install -d /etc/systemd/system/postgresql@.service.d
printf '[Service]\nMemoryMax=768M\n' >/etc/systemd/system/postgresql@.service.d/memory.conf
systemctl daemon-reload
systemctl restart "postgresql@$PGVER-main"

if [ ! -f /etc/kasir-api.env ]; then
    password=$(openssl rand -hex 24)
    sudo -u postgres psql -qv ON_ERROR_STOP=1 <<SQL
CREATE ROLE kasir LOGIN PASSWORD '$password';
CREATE DATABASE kasir OWNER kasir;
SQL
    (umask 077; cat >/etc/kasir-api.env <<CONF
DATABASE_URL=postgres://kasir:$password@127.0.0.1:5432/kasir?sslmode=disable
ADDR=127.0.0.1:8080
PUBLIC_URL=https://${domain%%,*}
# Isi untuk mengaktifkan "Lupa Password?", lalu: systemctl restart kasir-api
SMTP_HOST=
SMTP_PORT=587
SMTP_USER=
SMTP_PASSWORD=
SMTP_FROM=
# Isi untuk mengaktifkan PPOB (akun Buyer Digiflazz). Mode uji berlaku sampai DIGIFLAZZ_MODE=production.
DIGIFLAZZ_USERNAME=
DIGIFLAZZ_API_KEY=
DIGIFLAZZ_WEBHOOK_SECRET=
DIGIFLAZZ_MODE=test
# Keuntungan Anda per transaksi, dalam rupiah.
PPOB_MARGIN=0
CONF
    )
fi

# Backup database harian, disimpan 7 hari.
install -d -m 700 -o postgres /var/backups/kasir
cat >/etc/cron.d/kasir-backup <<'CONF'
0 2 * * * postgres pg_dump -Fc kasir > /var/backups/kasir/kasir-$(date +\%u).dump
CONF

install -m 755 kasir-api /usr/local/bin/kasir-api
cat >/usr/local/bin/kasir-superadmin <<'CONF'
#!/bin/sh
# Pemakaian: sudo kasir-superadmin email@contoh.com
set -eu
[ $# -eq 1 ] || { echo "Pemakaian: sudo kasir-superadmin <email>" >&2; exit 1; }
printf 'Password baru (min 8, huruf dan angka): '
stty -echo; read -r password; stty echo; echo
set -a; . /etc/kasir-api.env; set +a
printf '%s\n' "$password" | /usr/local/bin/kasir-api superadmin "$1"
CONF
chmod 755 /usr/local/bin/kasir-superadmin

install -m 644 kasir-api.service /etc/systemd/system/kasir-api.service
sed "s/API_DOMAIN/$(echo "$domain" | sed 's/,/, /g')/" Caddyfile >/etc/caddy/Caddyfile
systemctl daemon-reload
systemctl enable -q kasir-api caddy
systemctl restart kasir-api
systemctl reload-or-restart caddy
sleep 2
curl -fsS http://127.0.0.1:8080/healthz
