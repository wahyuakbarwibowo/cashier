package main

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"
)

type Plan struct {
	Name        string
	MaxAccounts int // 0 = tanpa batas
	Features    []string
}

const freePlan = "warung"

// Kunci paket harus sama dengan CHECK di migrasi 0005, pilihan paket di dashboard, dan PLANS di portal.
var plans = map[string]Plan{
	freePlan:  {Name: "Warung", MaxAccounts: 2},
	"toko":    {Name: "Toko", MaxAccounts: 5, Features: []string{featureSync, featureBackup}},
	"juragan": {Name: "Juragan", Features: []string{featureSync, featureBackup}},
}

type FeatureFlag struct {
	StoreID    string     `json:"store_id"`
	FeatureKey string     `json:"feature_key"`
	Enabled    bool       `json:"enabled"`
	ExpiresAt  *time.Time `json:"expires_at"`
}

// storePlan mengembalikan paket yang berlaku; paket kedaluwarsa kembali ke gratis.
func (a *App) storePlan(ctx context.Context, storeID string) (Plan, *time.Time, error) {
	var key string
	var expiresAt *time.Time
	if err := a.db.QueryRow(ctx, `SELECT plan, plan_expires_at FROM stores WHERE id = $1`, storeID).
		Scan(&key, &expiresAt); err != nil {
		return Plan{}, nil, err
	}
	if expiresAt != nil && !expiresAt.After(time.Now()) {
		return plans[freePlan], nil, nil
	}
	return plans[key], expiresAt, nil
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
	plan, _, err := a.storePlan(r.Context(), storeID)
	if err != nil {
		return "", err
	}
	if !slices.Contains(plan.Features, feature) {
		return "", apiError{http.StatusForbidden, "Fitur ini memerlukan paket Toko atau Juragan yang aktif."}
	}
	return storeID, nil
}

// requireAccountSlot menolak akun aktif baru bila batas paket sudah tercapai.
// Akun yang sudah aktif tidak dimatikan saat paket turun.
func (a *App) requireAccountSlot(ctx context.Context, storeID string) error {
	plan, _, err := a.storePlan(ctx, storeID)
	if err != nil || plan.MaxAccounts == 0 {
		return err
	}
	var used int
	if err := a.db.QueryRow(ctx, `SELECT count(*) FROM users
		WHERE store_id = $1 AND is_active AND is_approved AND deleted_at IS NULL`, storeID).Scan(&used); err != nil {
		return err
	}
	if used >= plan.MaxAccounts {
		return apiError{http.StatusForbidden, fmt.Sprintf("Paket %s maksimal %d akun aktif. Naikkan paket untuk menambah.", plan.Name, plan.MaxAccounts)}
	}
	return nil
}

// listFeatures dibaca app untuk mengaktifkan fitur cloud, termasuk saat offline.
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
	plan, expiresAt, err := a.storePlan(r.Context(), storeID)
	if err != nil {
		return err
	}
	if expiresAt != nil {
		*expiresAt = expiresAt.UTC() // app mem-parse dengan Instant.parse
	}
	flags := []FeatureFlag{}
	for _, feature := range plan.Features {
		flags = append(flags, FeatureFlag{storeID, feature, true, expiresAt})
	}
	// PPOB tidak ikut paket; dinyalakan per toko oleh super admin.
	var ppob bool
	if err := a.db.QueryRow(r.Context(), `SELECT ppob_enabled FROM stores WHERE id = $1`, storeID).Scan(&ppob); err != nil {
		return err
	}
	if ppob {
		flags = append(flags, FeatureFlag{StoreID: storeID, FeatureKey: featurePPOB, Enabled: true})
	}
	return reply(w, http.StatusOK, flags)
}

func (a *App) setPlan(w http.ResponseWriter, r *http.Request, _ Profile) error {
	var in struct {
		Plan      string     `json:"plan"`
		ExpiresAt *time.Time `json:"expires_at"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	if in.Plan == freePlan {
		in.ExpiresAt = nil
	}
	return a.execOne(w, r, `UPDATE stores SET plan = $2, plan_expires_at = $3 WHERE id = $1 AND deleted_at IS NULL`,
		r.PathValue("id"), in.Plan, in.ExpiresAt)
}

// requestPlan mencatat permintaan paket dari pemilik toko di CRM dan menjadwalkan
// follow-up hari ini, supaya muncul di ringkasan dashboard.
func (a *App) requestPlan(w http.ResponseWriter, r *http.Request, me Profile) error {
	var in struct {
		Plan string `json:"plan"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	storeID := r.PathValue("id")
	if !isStoreAdmin(me) || !sameStore(me.StoreID, &storeID) {
		return errForbidden
	}
	plan, ok := plans[in.Plan]
	if !ok || in.Plan == freePlan {
		return errBadRequest
	}
	if !a.limiter.allow("plan-request:"+storeID, 5) {
		return errTooMany
	}
	if _, err := a.db.Exec(r.Context(), `WITH note AS (INSERT INTO store_notes (store_id, body) VALUES ($1, $2))
		INSERT INTO store_crm (store_id, next_follow_up) VALUES ($1, (now() AT TIME ZONE 'Asia/Jakarta')::date)
		ON CONFLICT (store_id) DO UPDATE SET next_follow_up = excluded.next_follow_up`,
		storeID, fmt.Sprintf("Permintaan dari portal: paket %s (%s)", plan.Name, cmp.Or(me.Phone, me.Email))); err != nil {
		return err
	}
	return noContent(w)
}
