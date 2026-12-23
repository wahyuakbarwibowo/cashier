package main

import (
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Endpoint dashboard web; semuanya khusus super admin.

type CRM struct {
	Stage        string  `json:"stage"`
	ContactName  string  `json:"contact_name"`
	ContactPhone string  `json:"contact_phone"`
	NextFollowUp *string `json:"next_follow_up"` // YYYY-MM-DD
}

type StoreSummary struct {
	Store
	CRM
	CreatedAt    time.Time  `json:"created_at"`
	Users        int        `json:"users"`
	Products     int        `json:"products"`
	LastLoginAt  *time.Time `json:"last_login_at"`
	LastBackupAt *time.Time `json:"last_backup_at"`
}

type Account struct {
	Profile
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type Note struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

func (a *App) superAdmin(h userHandler) userHandler {
	return func(w http.ResponseWriter, r *http.Request, me Profile) error {
		if !isSuperAdmin(me) {
			return errForbidden
		}
		return h(w, r, me)
	}
}

func (a *App) adminStores(w http.ResponseWriter, r *http.Request, _ Profile) error {
	rows, err := a.db.Query(r.Context(), `SELECT s.id, s.name, s.address, s.phone, s.is_active,
			COALESCE(c.stage, 'prospek'), COALESCE(c.contact_name, ''), COALESCE(c.contact_phone, ''), c.next_follow_up::text,
			s.created_at,
			(SELECT count(*) FROM users u WHERE u.store_id = s.id AND u.deleted_at IS NULL),
			(SELECT count(*) FROM products p WHERE p.store_id = s.id AND NOT p.is_deleted),
			(SELECT max(u.last_login_at) FROM users u WHERE u.store_id = s.id),
			(SELECT b.updated_at FROM store_backups b WHERE b.store_id = s.id)
		FROM stores s LEFT JOIN store_crm c ON c.store_id = s.id
		WHERE s.deleted_at IS NULL ORDER BY s.created_at DESC`)
	if err != nil {
		return err
	}
	stores, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (s StoreSummary, err error) {
		return s, row.Scan(&s.ID, &s.Name, &s.Address, &s.Phone, &s.IsActive,
			&s.Stage, &s.ContactName, &s.ContactPhone, &s.NextFollowUp,
			&s.CreatedAt, &s.Users, &s.Products, &s.LastLoginAt, &s.LastBackupAt)
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, stores)
}

func (a *App) adminAccounts(w http.ResponseWriter, r *http.Request, _ Profile) error {
	rows, err := a.db.Query(r.Context(), `SELECT `+profileColumns+`, u.last_login_at, u.created_at
		FROM users u WHERE u.deleted_at IS NULL ORDER BY u.is_approved, u.created_at DESC`)
	if err != nil {
		return err
	}
	accounts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (acc Account, err error) {
		return acc, row.Scan(append(acc.fields(), &acc.LastLoginAt, &acc.CreatedAt)...)
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, accounts)
}

func (a *App) saveCRM(w http.ResponseWriter, r *http.Request, _ Profile) error {
	var in CRM
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	if in.NextFollowUp != nil && *in.NextFollowUp == "" {
		in.NextFollowUp = nil
	}
	if _, err := a.db.Exec(r.Context(), `INSERT INTO store_crm (store_id, stage, contact_name, contact_phone, next_follow_up)
		VALUES ($1, $2, $3, $4, $5::text::date)
		ON CONFLICT (store_id) DO UPDATE SET stage = excluded.stage, contact_name = excluded.contact_name,
			contact_phone = excluded.contact_phone, next_follow_up = excluded.next_follow_up`,
		r.PathValue("id"), in.Stage, in.ContactName, in.ContactPhone, in.NextFollowUp); err != nil {
		return err
	}
	return noContent(w)
}

func (a *App) listNotes(w http.ResponseWriter, r *http.Request, _ Profile) error {
	rows, err := a.db.Query(r.Context(), `SELECT id, body, created_at FROM store_notes
		WHERE store_id = $1 ORDER BY id DESC LIMIT 100`, r.PathValue("id"))
	if err != nil {
		return err
	}
	notes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Note])
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, notes)
}

func (a *App) addNote(w http.ResponseWriter, r *http.Request, _ Profile) error {
	var in struct {
		Body string `json:"body"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	if _, err := a.db.Exec(r.Context(), `INSERT INTO store_notes (store_id, body) VALUES ($1, $2)`,
		r.PathValue("id"), strings.TrimSpace(in.Body)); err != nil {
		return err
	}
	return noContent(w)
}
