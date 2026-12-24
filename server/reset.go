package main

import (
	_ "embed"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
)

//go:embed reset.html
var resetHTML []byte

type SMTP struct{ host, port, user, password, from string }

func smtpFromEnv() *SMTP {
	s := &SMTP{os.Getenv("SMTP_HOST"), os.Getenv("SMTP_PORT"), os.Getenv("SMTP_USER"), os.Getenv("SMTP_PASSWORD"), os.Getenv("SMTP_FROM")}
	if s.host == "" || s.from == "" {
		return nil
	}
	if s.port == "" {
		s.port = "587"
	}
	return s
}

func (s *SMTP) send(to, subject, body string) error {
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n",
		s.from, to, mime.QEncoding.Encode("utf-8", subject), strings.ReplaceAll(body, "\n", "\r\n"))
	var auth smtp.Auth
	if s.user != "" {
		auth = smtp.PlainAuth("", s.user, s.password, s.host)
	}
	return smtp.SendMail(net.JoinHostPort(s.host, s.port), auth, s.from, []string{to}, []byte(message))
}

func (a *App) forgotPassword(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email string `json:"email"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	if !strings.Contains(in.Email, "@") {
		return apiError{http.StatusBadRequest, "Link reset hanya bisa dikirim ke email. Tanpa email, minta pemilik toko atau admin mengganti password Anda."}
	}
	if a.mail == nil {
		return apiError{http.StatusServiceUnavailable, "Reset password lewat email belum aktif. Hubungi admin."}
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return err
	}
	if !a.limiter.allow("forgot:"+clientIP(r), 5) || !a.limiter.allow("forgot-to:"+email, 3) {
		return errTooMany
	}
	var userID string
	err = a.db.QueryRow(r.Context(), `SELECT id FROM users WHERE email = $1 AND is_active AND deleted_at IS NULL`, email).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return noContent(w) // jawaban sama agar email terdaftar tidak bisa ditebak
	}
	if err != nil {
		return err
	}
	token, err := a.newToken(r.Context(), userID, "reset", resetTTL)
	if err != nil {
		return err
	}
	// Token ada di fragment agar tidak tercatat di access log.
	link := a.publicURL + "/reset-password#" + token
	go func() {
		if err := a.mail.send(email, "Reset password AminMart Kasir",
			"Buka link berikut untuk membuat password baru (berlaku 1 jam):\n\n"+link+
				"\n\nAbaikan email ini bila Anda tidak memintanya."); err != nil {
			log.Printf("kirim email reset: %v", err)
		}
	}()
	return noContent(w)
}

func (a *App) resetPassword(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		return err
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	var userID string
	err = tx.QueryRow(r.Context(), `DELETE FROM sessions WHERE token_hash = $1 AND kind = 'reset' AND expires_at > now()
		RETURNING user_id`, tokenHash(in.Token)).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apiError{http.StatusBadRequest, "Link sudah kedaluwarsa atau pernah dipakai."}
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `UPDATE users SET password_hash = $1 WHERE id = $2`, hash, userID); err != nil {
		return err
	}
	// Ganti password mengeluarkan semua perangkat.
	if _, err := tx.Exec(r.Context(), `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return noContent(w)
}

func resetPage(w http.ResponseWriter, _ *http.Request) error {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'")
	_, err := w.Write(resetHTML)
	return err
}
