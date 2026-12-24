package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

const (
	sessionTTL   = 90 * 24 * time.Hour
	resetTTL     = time.Hour
	passwordHint = "Minimal 8 karakter, berisi huruf dan angka"
)

type Profile struct {
	ID         string  `json:"id"`
	StoreID    *string `json:"store_id"`
	Email      string  `json:"email"`
	Phone      string  `json:"phone"`
	FullName   string  `json:"full_name"`
	Role       string  `json:"role"`
	IsActive   bool    `json:"is_active"`
	IsApproved bool    `json:"is_approved"`
}

const profileColumns = `u.id, u.store_id, u.email, u.phone, u.full_name, u.role, u.is_active, u.is_approved`

func (p *Profile) fields() []any {
	return []any{&p.ID, &p.StoreID, &p.Email, &p.Phone, &p.FullName, &p.Role, &p.IsActive, &p.IsApproved}
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if address, err := mail.ParseAddress(email); err != nil || address.Address != email {
		return "", apiError{http.StatusBadRequest, "Format email tidak valid."}
	}
	return email, nil
}

// normalizePhone menyamakan 0812…, 62812…, dan +62 812-… menjadi 0812….
// Sama dengan aturan AuthManager.isContactValid di app.
func normalizePhone(phone string) (string, error) {
	phone = strings.NewReplacer(" ", "", "-", "", ".", "", "(", "", ")", "", "+", "").Replace(phone)
	if rest, ok := strings.CutPrefix(phone, "62"); ok {
		phone = "0" + strings.TrimPrefix(rest, "0")
	}
	if !phonePattern.MatchString(phone) {
		return "", apiError{http.StatusBadRequest, "Nomor HP tidak valid. Contoh: 081234567890."}
	}
	return phone, nil
}

var phonePattern = regexp.MustCompile(`^08[0-9]{8,11}$`)

// duplicateContact menerjemahkan pelanggaran indeks unik users.
func duplicateContact(err error) error {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23505" {
		return err
	}
	if pg.ConstraintName == "users_phone_key" {
		return apiError{http.StatusConflict, "Nomor HP sudah terdaftar."}
	}
	return apiError{http.StatusConflict, "Email sudah terdaftar."}
}

// Sama dengan aturan AuthManager.isPasswordStrong di app; 72 byte adalah batas bcrypt.
func hashPassword(password string) (string, error) {
	letter := strings.ContainsFunc(password, func(r rune) bool { return r|0x20 >= 'a' && r|0x20 <= 'z' })
	digit := strings.ContainsAny(password, "0123456789")
	if len(password) < 8 || len(password) > 72 || !letter || !digit {
		return "", apiError{http.StatusBadRequest, "Password terlalu lemah. " + passwordHint + "."}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// insertUser butuh nomor HP, email, atau keduanya.
func insertUser(ctx context.Context, db execer, fullName, email, phone, password, role string, storeID *string, approved bool) (Profile, error) {
	var p Profile
	var err error
	email, phone = strings.TrimSpace(email), strings.TrimSpace(phone)
	if email == "" && phone == "" {
		return p, apiError{http.StatusBadRequest, "Isi nomor HP atau email."}
	}
	if email != "" {
		if email, err = normalizeEmail(email); err != nil {
			return p, err
		}
	}
	if phone != "" {
		if phone, err = normalizePhone(phone); err != nil {
			return p, err
		}
	}
	hash, err := hashPassword(password)
	if err != nil {
		return p, err
	}
	err = db.QueryRow(ctx, `INSERT INTO users AS u (email, password_hash, full_name, role, store_id, is_approved, phone)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+profileColumns,
		email, hash, strings.TrimSpace(fullName), role, storeID, approved, phone).Scan(p.fields()...)
	return p, duplicateContact(err)
}

func (a *App) createSuperAdmin(ctx context.Context, email, password string) error {
	_, err := insertUser(ctx, a.db, "Super Admin", email, "", password, "super_admin", nil, true)
	return err
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func (a *App) newToken(ctx context.Context, userID, kind string, ttl time.Duration) (string, error) {
	token := rand.Text()
	_, err := a.db.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, kind, expires_at) VALUES ($1, $2, $3, $4)`,
		tokenHash(token), userID, kind, time.Now().Add(ttl))
	return token, err
}

func bearer(r *http.Request) string {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return token
}

// authenticated memuat ulang profil tiap permintaan, jadi akun yang dinonaktifkan
// langsung kehilangan akses.
func (a *App) authenticated(h userHandler) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		var me Profile
		err := a.db.QueryRow(r.Context(), `SELECT `+profileColumns+` FROM sessions s JOIN users u ON u.id = s.user_id
			WHERE s.token_hash = $1 AND s.kind = 'session' AND s.expires_at > now() AND u.is_active AND u.is_approved AND u.deleted_at IS NULL`,
			tokenHash(bearer(r))).Scan(me.fields()...)
		if errors.Is(err, pgx.ErrNoRows) {
			return errUnauthorized
		}
		if err != nil {
			return err
		}
		// Sesi yang masih dipakai diperpanjang, supaya kasir aktif tidak tiba-tiba keluar.
		if _, err := a.db.Exec(r.Context(), `UPDATE sessions SET expires_at = $2 WHERE token_hash = $1 AND expires_at < $3`,
			tokenHash(bearer(r)), time.Now().Add(sessionTTL), time.Now().Add(sessionTTL-24*time.Hour)); err != nil {
			return err
		}
		return h(w, r, me)
	}
}

func (a *App) register(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		FullName string `json:"full_name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Phone    string `json:"phone"`
		// Diisi oleh portal: daftar sebagai tenant baru (toko + admin pemilik).
		StoreName string `json:"store_name"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	if !a.limiter.allow("register:"+clientIP(r), 10) {
		return errTooMany
	}
	storeName := strings.TrimSpace(in.StoreName)
	if storeName == "" {
		if _, err := insertUser(r.Context(), a.db, in.FullName, in.Email, in.Phone, in.Password, "kasir", nil, false); err != nil {
			return err
		}
		return noContent(w)
	}
	if err := a.registerTenant(r.Context(), storeName, strings.TrimSpace(in.Phone), in.FullName, in.Email, in.Password); err != nil {
		return err
	}
	return noContent(w)
}

// registerTenant membuat toko dan akun admin yang masih menunggu persetujuan,
// sekaligus mengisi kontak di CRM. Gagal satu, batal semua.
func (a *App) registerTenant(ctx context.Context, storeName, phone, fullName, email, password string) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var storeID string
	if err := tx.QueryRow(ctx, `INSERT INTO stores (name, phone) VALUES ($1, $2) RETURNING id`, storeName, phone).
		Scan(&storeID); err != nil {
		return err
	}
	if _, err := insertUser(ctx, tx, fullName, email, phone, password, "admin", &storeID, false); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO store_crm (store_id, contact_name, contact_phone) VALUES ($1, $2, $3)`,
		storeID, strings.TrimSpace(fullName), phone); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Dipakai saat akun tidak terdaftar, supaya lama respons tidak membocorkan keberadaan akun.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("tidak-dipakai"), bcrypt.DefaultCost)

func (a *App) login(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email    string `json:"email"` // berisi email atau nomor HP; namanya dipertahankan untuk aplikasi lama
		Password string `json:"password"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	contact := strings.ToLower(strings.TrimSpace(in.Email))
	if !strings.Contains(contact, "@") {
		contact, _ = normalizePhone(contact) // tidak valid = "", tidak cocok dengan akun mana pun
	}
	// Batas per IP mencegah percobaan dengan akun yang diganti-ganti.
	if !a.limiter.allow("login:"+clientIP(r), 100) || !a.limiter.allow("login:"+clientIP(r)+":"+contact, 10) {
		return errTooMany
	}

	var p Profile
	var hash string
	err := a.db.QueryRow(r.Context(), `SELECT `+profileColumns+`, u.password_hash FROM users u 
		WHERE $1 <> '' AND (u.email = $1 OR u.phone = $1) AND u.deleted_at IS NULL`, contact).
		Scan(append(p.fields(), &hash)...)
	if errors.Is(err, pgx.ErrNoRows) {
		hash = string(dummyHash)
	} else if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil || p.ID == "" {
		return apiError{http.StatusUnauthorized, "Nomor HP/email atau password salah."}
	}
	if !p.IsActive {
		return apiError{http.StatusForbidden, "Akun dinonaktifkan. Hubungi admin."}
	}
	if !p.IsApproved {
		return apiError{http.StatusForbidden, "Akun menunggu persetujuan admin."}
	}
	if _, err := a.db.Exec(r.Context(), `DELETE FROM sessions WHERE expires_at < now()`); err != nil {
		return err
	}
	if _, err := a.db.Exec(r.Context(), `UPDATE users SET last_login_at = now() WHERE id = $1`, p.ID); err != nil {
		return err
	}
	token, err := a.newToken(r.Context(), p.ID, "session", sessionTTL)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"token": token, "profile": p})
}

func (a *App) logout(w http.ResponseWriter, r *http.Request, _ Profile) error {
	if _, err := a.db.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash = $1`, tokenHash(bearer(r))); err != nil {
		return err
	}
	return noContent(w)
}

func (a *App) me(w http.ResponseWriter, _ *http.Request, me Profile) error {
	return reply(w, http.StatusOK, me)
}

var errTooMany = apiError{http.StatusTooManyRequests, "Terlalu banyak percobaan. Coba lagi beberapa menit lagi."}

// limiter membatasi percobaan per kunci dalam jendela 15 menit.
// ponytail: disimpan di memori satu proses; pindah ke database bila server lebih dari satu.
type limiter struct {
	mu     sync.Mutex
	window time.Time
	hits   map[string]int
}

func (l *limiter) allow(key string, max int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.window) > 15*time.Minute {
		l.window, l.hits = time.Now(), map[string]int{}
	}
	l.hits[key]++
	return l.hits[key] <= max
}

// clientIP percaya X-Forwarded-For hanya dari reverse proxy lokal.
func clientIP(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			parts := strings.Split(forwarded, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	return host
}
