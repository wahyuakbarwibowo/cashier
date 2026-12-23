package main

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type Store struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Address  *string `json:"address"`
	Phone    *string `json:"phone"`
	IsActive bool    `json:"is_active"`
}

type FeatureFlag struct {
	StoreID    string     `json:"store_id"`
	FeatureKey string     `json:"feature_key"`
	Enabled    bool       `json:"enabled"`
	ExpiresAt  *time.Time `json:"expires_at"`
}

// isMember: anggota toko tersebut dan tokonya masih aktif.
func (a *App) isMember(ctx context.Context, me Profile, storeID string) (bool, error) {
	if !sameStore(me.StoreID, &storeID) {
		return false, nil
	}
	var active bool
	err := a.db.QueryRow(ctx, `SELECT is_active AND deleted_at IS NULL FROM stores WHERE id = $1`, storeID).Scan(&active)
	return active, err
}

// requireFeature mengembalikan id toko bila anggota toko boleh memakai fitur berbayar tersebut.
func (a *App) requireFeature(r *http.Request, me Profile, feature string) (string, error) {
	storeID := r.PathValue("id")
	member, err := a.isMember(r.Context(), me, storeID)
	if err != nil {
		return "", err
	}
	if !member {
		return "", errForbidden
	}
	var granted bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM store_feature_flags
		WHERE store_id = $1 AND feature_key = $2 AND enabled AND (expires_at IS NULL OR expires_at > now()))`,
		storeID, feature).Scan(&granted); err != nil {
		return "", err
	}
	if !granted {
		return "", apiError{http.StatusForbidden, "Fitur ini memerlukan paket Pro yang aktif."}
	}
	return storeID, nil
}

func (a *App) listStores(w http.ResponseWriter, r *http.Request, me Profile) error {
	rows, err := a.db.Query(r.Context(), `SELECT id, name, address, phone, is_active FROM stores
		WHERE deleted_at IS NULL AND ($1 OR id = $2) ORDER BY created_at`, isSuperAdmin(me), me.StoreID)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Store])
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, list)
}

func (a *App) createStore(w http.ResponseWriter, r *http.Request, me Profile) error {
	if !isSuperAdmin(me) {
		return errForbidden
	}
	var in Store
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	if in.Name == "" {
		return errBadRequest
	}
	rows, err := a.db.Query(r.Context(), `INSERT INTO stores (name, address, phone) VALUES ($1, $2, $3)
		RETURNING id, name, address, phone, is_active`, in.Name, in.Address, in.Phone)
	if err != nil {
		return err
	}
	store, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Store])
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, store)
}

func (a *App) updateStore(w http.ResponseWriter, r *http.Request, me Profile) error {
	var in struct {
		Name     *string `json:"name"`
		Address  *string `json:"address"`
		Phone    *string `json:"phone"`
		IsActive *bool   `json:"is_active"`
	}
	if !isSuperAdmin(me) {
		return errForbidden
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	tag, err := a.db.Exec(r.Context(), `UPDATE stores SET name = COALESCE($2, name), address = COALESCE($3, address),
		phone = COALESCE($4, phone), is_active = COALESCE($5, is_active) WHERE id = $1 AND deleted_at IS NULL`,
		r.PathValue("id"), in.Name, in.Address, in.Phone, in.IsActive)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return noContent(w)
}

// deleteStore adalah soft delete: produk, backup, dan akun toko tetap tersimpan,
// tetapi isMember menolak semua akses cloud-nya.
func (a *App) deleteStore(w http.ResponseWriter, r *http.Request, me Profile) error {
	if !isSuperAdmin(me) {
		return errForbidden
	}
	tag, err := a.db.Exec(r.Context(), `UPDATE stores SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`, r.PathValue("id"))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return noContent(w)
}

func (a *App) listFeatures(w http.ResponseWriter, r *http.Request, me Profile) error {
	storeID := r.PathValue("id")
	if !isSuperAdmin(me) {
		member, err := a.isMember(r.Context(), me, storeID)
		if err != nil {
			return err
		}
		if !member {
			return errForbidden
		}
	}
	rows, err := a.db.Query(r.Context(), `SELECT store_id, feature_key, enabled, expires_at
		FROM store_feature_flags WHERE store_id = $1`, storeID)
	if err != nil {
		return err
	}
	flags, err := pgx.CollectRows(rows, pgx.RowToStructByPos[FeatureFlag])
	if err != nil {
		return err
	}
	for _, flag := range flags {
		if flag.ExpiresAt != nil {
			*flag.ExpiresAt = flag.ExpiresAt.UTC() // app mem-parse dengan Instant.parse
		}
	}
	return reply(w, http.StatusOK, flags)
}

func (a *App) saveFeatures(w http.ResponseWriter, r *http.Request, me Profile) error {
	if !isSuperAdmin(me) {
		return errForbidden
	}
	var flags []FeatureFlag
	if err := decode(w, r, maxBody, &flags); err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for _, f := range flags {
		batch.Queue(`INSERT INTO store_feature_flags (store_id, feature_key, enabled, expires_at) VALUES ($1, $2, $3, $4)
			ON CONFLICT (store_id, feature_key) DO UPDATE SET enabled = excluded.enabled, expires_at = excluded.expires_at`,
			r.PathValue("id"), f.FeatureKey, f.Enabled, f.ExpiresAt)
	}
	// Batch berjalan dalam satu transaksi implisit.
	if err := a.db.SendBatch(r.Context(), batch).Close(); err != nil {
		return err
	}
	return noContent(w)
}
