package main

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type Store struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Address       *string    `json:"address"`
	Phone         *string    `json:"phone"`
	IsActive      bool       `json:"is_active"`
	Plan          string     `json:"plan"`
	PlanExpiresAt *time.Time `json:"plan_expires_at"`
}

// Urutan kolom harus sama dengan urutan field Store.
const storeColumns = `id, name, address, phone, is_active, plan, plan_expires_at`

// isMember: anggota toko tersebut dan tokonya masih aktif.
func (a *App) isMember(ctx context.Context, me Profile, storeID string) (bool, error) {
	if !sameStore(me.StoreID, &storeID) {
		return false, nil
	}
	var active bool
	err := a.db.QueryRow(ctx, `SELECT is_active AND deleted_at IS NULL FROM stores WHERE id = $1`, storeID).Scan(&active)
	return active, err
}

func (a *App) listStores(w http.ResponseWriter, r *http.Request, me Profile) error {
	rows, err := a.db.Query(r.Context(), `SELECT `+storeColumns+` FROM stores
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
		RETURNING `+storeColumns, in.Name, in.Address, in.Phone)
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
