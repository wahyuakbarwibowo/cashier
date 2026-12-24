package main

import (
	"net/http"

	"github.com/jackc/pgx/v5"
)

// Aturan akses di file ini memindahkan RLS, trigger, dan edge function Supabase lama.

func isSuperAdmin(me Profile) bool { return me.Role == "super_admin" }

// isStoreAdmin: admin yang terikat ke sebuah toko. authenticated() sudah
// memastikan akunnya aktif dan disetujui.
func isStoreAdmin(me Profile) bool { return me.Role == "admin" && me.StoreID != nil }

func sameStore(a, b *string) bool { return a != nil && b != nil && *a == *b }

// canManage: super admin boleh mengelola akun non-super-admin; admin toko hanya
// akun lain di tokonya.
func canManage(me, target Profile) bool {
	if target.ID == me.ID || target.Role == "super_admin" {
		return false
	}
	return isSuperAdmin(me) || (isStoreAdmin(me) && sameStore(me.StoreID, target.StoreID))
}

func (a *App) listProfiles(w http.ResponseWriter, r *http.Request, me Profile) error {
	rows, err := a.db.Query(r.Context(), `SELECT `+profileColumns+` FROM users u
		WHERE u.deleted_at IS NULL AND ($1 OR u.id = $2 OR u.store_id = $3) ORDER BY u.created_at DESC`,
		isSuperAdmin(me), me.ID, me.StoreID)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p Profile, err error) {
		return p, row.Scan(p.fields()...)
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, list)
}

func (a *App) createProfile(w http.ResponseWriter, r *http.Request, me Profile) error {
	var in struct {
		FullName string `json:"full_name"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		Password string `json:"password"`
		StoreID  string `json:"store_id"`
		Role     string `json:"role"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	allowed := isSuperAdmin(me) && (in.Role == "admin" || in.Role == "kasir") ||
		isStoreAdmin(me) && in.Role == "kasir" && sameStore(me.StoreID, &in.StoreID)
	if !allowed {
		return errForbidden
	}
	if err := a.requireAccountSlot(r.Context(), in.StoreID); err != nil {
		return err
	}
	p, err := insertUser(r.Context(), a.db, in.FullName, in.Email, in.Phone, in.Password, in.Role, &in.StoreID, true)
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, p)
}

func (a *App) findProfile(r *http.Request) (p Profile, err error) {
	err = a.db.QueryRow(r.Context(), `SELECT `+profileColumns+` FROM users u WHERE u.id = $1 AND u.deleted_at IS NULL`, r.PathValue("id")).
		Scan(p.fields()...)
	return p, err
}

func (a *App) updateProfile(w http.ResponseWriter, r *http.Request, me Profile) error {
	// Field yang tidak dikirim tidak diubah.
	var in struct {
		StoreID    *string `json:"store_id"`
		Role       *string `json:"role"`
		IsActive   *bool   `json:"is_active"`
		IsApproved *bool   `json:"is_approved"`
		Phone      *string `json:"phone"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	target, err := a.findProfile(r)
	if err != nil {
		return err
	}
	next := target
	if in.StoreID != nil {
		next.StoreID = in.StoreID
	}
	if in.Role != nil {
		next.Role = *in.Role
	}
	if in.IsActive != nil {
		next.IsActive = *in.IsActive
	}
	if in.IsApproved != nil {
		next.IsApproved = *in.IsApproved
	}
	if in.Phone != nil {
		if next.Phone, err = normalizePhone(*in.Phone); err != nil {
			return err
		}
	}
	if !canManage(me, target) || next.Role == "super_admin" {
		return errForbidden
	}
	if !isSuperAdmin(me) {
		movesStore := !sameStore(me.StoreID, next.StoreID)
		approvesNonCashier := next.IsApproved != target.IsApproved && next.Role != "kasir"
		if movesStore || approvesNonCashier {
			return errForbidden
		}
	}
	countsIn := func(p Profile) bool { return p.StoreID != nil && p.IsActive && p.IsApproved }
	if countsIn(next) && !(countsIn(target) && sameStore(target.StoreID, next.StoreID)) {
		if err := a.requireAccountSlot(r.Context(), *next.StoreID); err != nil {
			return err
		}
	}
	if _, err := a.db.Exec(r.Context(), `UPDATE users SET store_id = $2, role = $3, is_active = $4, is_approved = $5, phone = $6 WHERE id = $1`,
		next.ID, next.StoreID, next.Role, next.IsActive, next.IsApproved, next.Phone); err != nil {
		return duplicateContact(err)
	}
	return reply(w, http.StatusOK, next)
}

// deleteProfile adalah soft delete; sesinya dicabut agar akses langsung berhenti.
func (a *App) deleteProfile(w http.ResponseWriter, r *http.Request, me Profile) error {
	target, err := a.findProfile(r)
	if err != nil {
		return err
	}
	if !canManage(me, target) {
		return errForbidden
	}
	if _, err := a.db.Exec(r.Context(), `WITH revoked AS (DELETE FROM sessions WHERE user_id = $1)
		UPDATE users SET deleted_at = now() WHERE id = $1`, target.ID); err != nil {
		return err
	}
	return noContent(w)
}

// setPassword untuk pengguna yang lupa password; semua perangkatnya harus masuk ulang.
func (a *App) setPassword(w http.ResponseWriter, r *http.Request, me Profile) error {
	var in struct {
		Password string `json:"password"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	target, err := a.findProfile(r)
	if err != nil {
		return err
	}
	if !canManage(me, target) {
		return errForbidden
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		return err
	}
	if _, err := a.db.Exec(r.Context(), `WITH revoked AS (DELETE FROM sessions WHERE user_id = $1)
		UPDATE users SET password_hash = $2 WHERE id = $1`, target.ID, hash); err != nil {
		return err
	}
	return noContent(w)
}
