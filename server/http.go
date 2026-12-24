package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxBody   = 1 << 20  // 1 MiB
	maxBackup = 50 << 20 // 50 MiB
)

type App struct {
	db        *pgxpool.Pool
	mail      *SMTP // nil bila reset password lewat email tidak dikonfigurasi
	publicURL string
	limiter   limiter
	digi      *Digiflazz // nil bila PPOB tidak dikonfigurasi
}

// apiError adalah kesalahan yang pesannya aman ditampilkan ke pengguna.
type apiError struct {
	status  int
	message string
}

func (e apiError) Error() string { return e.message }

var (
	errUnauthorized = apiError{http.StatusUnauthorized, "Sesi berakhir. Silakan masuk lagi."}
	errForbidden    = apiError{http.StatusForbidden, "Akses ditolak."}
	errNotFound     = apiError{http.StatusNotFound, "Data tidak ditemukan."}
	errBadRequest   = apiError{http.StatusBadRequest, "Permintaan tidak valid."}
)

type handler func(w http.ResponseWriter, r *http.Request) error

type userHandler func(w http.ResponseWriter, r *http.Request, me Profile) error

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	public := func(pattern string, h handler) { mux.Handle(pattern, serve(h)) }
	private := func(pattern string, h userHandler) { mux.Handle(pattern, serve(a.authenticated(h))) }

	public("GET /healthz", a.health)
	public("POST /v1/auth/register", a.register)
	public("POST /v1/auth/login", a.login)
	public("POST /v1/auth/forgot", a.forgotPassword)
	public("POST /v1/auth/reset", a.resetPassword)
	public("GET /reset-password", resetPage)

	private("POST /v1/auth/logout", a.logout)
	private("GET /v1/me", a.me)

	private("GET /v1/admin/stores", a.superAdmin(a.adminStores))
	private("GET /v1/admin/accounts", a.superAdmin(a.adminAccounts))
	private("PUT /v1/admin/stores/{id}/crm", a.superAdmin(a.saveCRM))
	private("GET /v1/admin/stores/{id}/notes", a.superAdmin(a.listNotes))
	private("POST /v1/admin/stores/{id}/notes", a.superAdmin(a.addNote))

	private("PUT /v1/admin/stores/{id}/plan", a.superAdmin(a.setPlan))
	private("GET /v1/admin/deleted", a.superAdmin(a.listDeleted))
	private("POST /v1/admin/stores/{id}/restore", a.superAdmin(a.restoreStore))
	private("POST /v1/admin/accounts/{id}/restore", a.superAdmin(a.restoreAccount))
	private("GET /v1/admin/stores/{id}/backups", a.superAdmin(a.listBackups))
	private("POST /v1/admin/stores/{id}/backups/{backupID}/restore", a.superAdmin(a.restoreBackup))

	private("GET /v1/profiles", a.listProfiles)
	private("POST /v1/profiles", a.createProfile)
	private("PATCH /v1/profiles/{id}", a.updateProfile)
	private("DELETE /v1/profiles/{id}", a.deleteProfile)
	private("PUT /v1/profiles/{id}/password", a.setPassword)

	private("GET /v1/stores", a.listStores)
	private("POST /v1/stores", a.createStore)
	private("PATCH /v1/stores/{id}", a.updateStore)
	private("DELETE /v1/stores/{id}", a.deleteStore)
	private("GET /v1/stores/{id}/features", a.listFeatures)
	private("POST /v1/stores/{id}/plan-request", a.requestPlan)

	private("GET /v1/stores/{id}/products", a.listProducts)
	private("GET /v1/stores/{id}/products/{remoteID}", a.getProduct)
	private("PUT /v1/stores/{id}/products/{remoteID}", a.saveProduct)
	private("POST /v1/stores/{id}/products/{remoteID}/stock", a.addStock)
	private("GET /v1/stores/{id}/backup", a.getBackup)
	private("PUT /v1/stores/{id}/backup", a.saveBackup)

	public("POST /webhooks/digiflazz", a.digiflazzWebhook)
	private("GET /v1/stores/{id}/ppob", a.ppobCatalog)
	private("POST /v1/stores/{id}/ppob/transactions", a.buyPPOB)
	private("GET /v1/stores/{id}/ppob/transactions/{txID}", a.getPPOB)
	private("POST /v1/stores/{id}/ppob/inquiries", a.inquirePPOB)
	private("POST /v1/stores/{id}/ppob/transactions/{txID}/pay", a.payPPOB)
	private("GET /v1/admin/ppob", a.superAdmin(a.adminPPOB))
	private("POST /v1/admin/ppob/transactions/{txID}/resolve", a.superAdmin(a.resolvePPOB))
	private("PUT /v1/admin/stores/{id}/ppob", a.superAdmin(a.setPPOB))
	private("GET /v1/admin/stores/{id}/ppob/ledger", a.superAdmin(a.ppobLedger))
	private("POST /v1/admin/stores/{id}/ppob/topup", a.superAdmin(a.topupPPOB))
	return mux
}

func (a *App) health(w http.ResponseWriter, r *http.Request) error {
	if err := a.db.Ping(r.Context()); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]bool{"ok": true})
}

// serve mengubah error menjadi respons JSON; detail internal hanya masuk log.
func serve(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		err := h(w, r)
		if err == nil {
			return
		}
		var known apiError
		var pg *pgconn.PgError
		switch {
		case errors.As(err, &known):
		case errors.Is(err, pgx.ErrNoRows):
			known = errNotFound
		// Kelas 22 = data tidak valid (mis. UUID salah), 23 = melanggar constraint.
		case errors.As(err, &pg) && (pg.Code[:2] == "22" || pg.Code[:2] == "23"):
			known = errBadRequest
		case errors.Is(err, context.Canceled):
			return
		default:
			log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
			known = apiError{http.StatusInternalServerError, "Server sedang bermasalah, coba lagi."}
		}
		_ = reply(w, known.status, map[string]string{"error": known.message})
	})
}

func decode(w http.ResponseWriter, r *http.Request, limit int64, into any) error {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(into)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return apiError{http.StatusRequestEntityTooLarge, "Data terlalu besar."}
	case err != nil:
		return errBadRequest
	}
	return nil
}

func reply(w http.ResponseWriter, status int, body any) error {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(body)
}

func noContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}
