package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
)

const (
	featureSync   = "cloud_product_sync"
	featureBackup = "cloud_backup"
	pageSize      = 500

	backupVersions = 10 // versi lama yang disimpan per toko
)

type Product struct {
	RemoteID             string  `json:"remote_id"`
	StoreID              string  `json:"store_id"`
	Code                 *string `json:"code"`
	Name                 string  `json:"name"`
	PurchasePrice        float64 `json:"purchase_price"`
	PurchasePackagePrice float64 `json:"purchase_package_price"`
	PurchasePackageQty   int     `json:"purchase_package_qty"`
	SellingPrice         float64 `json:"selling_price"`
	PackagePrice         float64 `json:"package_price"`
	PackageQty           int     `json:"package_qty"`
	Discount             float64 `json:"discount"`
	Stock                int     `json:"stock"`
	LowStockThreshold    int     `json:"low_stock_threshold"`
	CreatedAt            *string `json:"created_at"`
	UpdatedAt            *string `json:"updated_at"`
	SyncUpdatedAt        int64   `json:"sync_updated_at"`
	IsDeleted            bool    `json:"is_deleted"`
}

// Urutan kolom harus sama dengan urutan field Product.
const productColumns = `remote_id, store_id, code, name, purchase_price, purchase_package_price, purchase_package_qty,
	selling_price, package_price, package_qty, discount, stock, low_stock_threshold, created_at, updated_at,
	sync_updated_at, is_deleted`

// listProducts memakai keyset pagination: ?after=<remote_id terakhir>.
func (a *App) listProducts(w http.ResponseWriter, r *http.Request, me Profile) error {
	storeID, err := a.requireFeature(r, me, featureSync)
	if err != nil {
		return err
	}
	after := r.URL.Query().Get("after")
	if after == "" {
		after = "00000000-0000-0000-0000-000000000000"
	}
	rows, err := a.db.Query(r.Context(), `SELECT `+productColumns+` FROM products
		WHERE store_id = $1 AND remote_id > $2 ORDER BY remote_id LIMIT `+strconv.Itoa(pageSize), storeID, after)
	if err != nil {
		return err
	}
	products, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Product])
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, products)
}

func (a *App) getProduct(w http.ResponseWriter, r *http.Request, me Profile) error {
	storeID, err := a.requireFeature(r, me, featureSync)
	if err != nil {
		return err
	}
	rows, err := a.db.Query(r.Context(), `SELECT `+productColumns+` FROM products WHERE store_id = $1 AND remote_id = $2`,
		storeID, r.PathValue("remoteID"))
	if err != nil {
		return err
	}
	product, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Product])
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, product)
}

// saveProduct menyimpan data produk tanpa stok; stok hanya berubah lewat addStock.
// sync_updated_at dibatasi jam server + 5 menit agar perangkat yang jamnya maju
// tidak selalu menang konflik.
func (a *App) saveProduct(w http.ResponseWriter, r *http.Request, me Profile) error {
	storeID, err := a.requireFeature(r, me, featureSync)
	if err != nil {
		return err
	}
	var p Product
	if err := decode(w, r, maxBody, &p); err != nil {
		return err
	}
	tag, err := a.db.Exec(r.Context(), `INSERT INTO products AS p (remote_id, store_id, code, name, purchase_price,
			purchase_package_price, purchase_package_qty, selling_price, package_price, package_qty, discount,
			low_stock_threshold, created_at, updated_at, sync_updated_at, is_deleted)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
			LEAST($15::bigint, (extract(epoch FROM now()) * 1000)::bigint + 300000), $16)
		ON CONFLICT (remote_id) DO UPDATE SET code = excluded.code, name = excluded.name,
			purchase_price = excluded.purchase_price, purchase_package_price = excluded.purchase_package_price,
			purchase_package_qty = excluded.purchase_package_qty, selling_price = excluded.selling_price,
			package_price = excluded.package_price, package_qty = excluded.package_qty, discount = excluded.discount,
			low_stock_threshold = excluded.low_stock_threshold, created_at = excluded.created_at,
			updated_at = excluded.updated_at, sync_updated_at = excluded.sync_updated_at, is_deleted = excluded.is_deleted
		WHERE p.store_id = excluded.store_id`,
		r.PathValue("remoteID"), storeID, p.Code, p.Name, p.PurchasePrice, p.PurchasePackagePrice, p.PurchasePackageQty,
		p.SellingPrice, p.PackagePrice, p.PackageQty, p.Discount, p.LowStockThreshold, p.CreatedAt, p.UpdatedAt,
		p.SyncUpdatedAt, p.IsDeleted)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errForbidden // remote_id milik toko lain
	}
	return noContent(w)
}

// addStock aman diulang: op_id yang sudah diterapkan hanya mengembalikan stok terkini.
func (a *App) addStock(w http.ResponseWriter, r *http.Request, me Profile) error {
	storeID, err := a.requireFeature(r, me, featureSync)
	if err != nil {
		return err
	}
	var in struct {
		Delta int     `json:"delta"`
		OpID  *string `json:"op_id"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	var stock int
	if err := a.db.QueryRow(r.Context(), `WITH op AS (
			INSERT INTO stock_ops (remote_id, op_id, delta)
			SELECT remote_id, COALESCE($4::uuid, gen_random_uuid()), $3 FROM products WHERE store_id = $1 AND remote_id = $2
			ON CONFLICT DO NOTHING RETURNING delta)
		UPDATE products SET stock = stock + COALESCE((SELECT delta FROM op), 0) WHERE store_id = $1 AND remote_id = $2
		RETURNING stock`, storeID, r.PathValue("remoteID"), in.Delta, in.OpID).Scan(&stock); err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]int{"stock": stock})
}

// Backup cloud hanya untuk admin toko: isinya seluruh data pelanggan dan piutang.
func (a *App) requireBackup(r *http.Request, me Profile) (string, error) {
	if me.Role != "admin" {
		return "", errForbidden
	}
	return a.requireFeature(r, me, featureBackup)
}

func (a *App) getBackup(w http.ResponseWriter, r *http.Request, me Profile) error {
	storeID, err := a.requireBackup(r, me)
	if err != nil {
		return err
	}
	var data json.RawMessage
	err = a.db.QueryRow(r.Context(), `SELECT data FROM store_backups WHERE store_id = $1`, storeID).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return apiError{http.StatusNotFound, "Cadangan cloud belum tersedia."}
	}
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, data)
}

func (a *App) saveBackup(w http.ResponseWriter, r *http.Request, me Profile) error {
	storeID, err := a.requireBackup(r, me)
	if err != nil {
		return err
	}
	var data json.RawMessage
	if err := decode(w, r, maxBackup, &data); err != nil {
		return err
	}
	if err := a.replaceBackup(r.Context(), storeID, data); err != nil {
		return err
	}
	return noContent(w)
}

// replaceBackup menyimpan backup baru dan memindahkan yang lama ke riwayat.
func (a *App) replaceBackup(ctx context.Context, storeID string, data []byte) error {
	batch := &pgx.Batch{}
	batch.Queue(`INSERT INTO store_backup_history (store_id, data, created_at)
		SELECT store_id, data, updated_at FROM store_backups WHERE store_id = $1 FOR UPDATE`, storeID)
	batch.Queue(`INSERT INTO store_backups (store_id, data) VALUES ($1, $2)
		ON CONFLICT (store_id) DO UPDATE SET data = excluded.data, updated_at = now()`, storeID, data)
	batch.Queue(`DELETE FROM store_backup_history WHERE store_id = $1 AND id NOT IN
		(SELECT id FROM store_backup_history WHERE store_id = $1 ORDER BY id DESC LIMIT $2)`, storeID, backupVersions)
	return a.db.SendBatch(ctx, batch).Close()
}
