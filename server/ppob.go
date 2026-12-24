package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	featurePPOB = "ppob"

	ppobPoll        = 30 * time.Second // jeda cek ulang transaksi pending
	ppobPriceMaxAge = 30 * time.Minute
	ppobTopupMax    = 100_000_000 // penahan salah ketik nominal
)

var (
	errPPOBDown    = apiError{http.StatusServiceUnavailable, "Layanan PPOB sedang bermasalah, coba lagi nanti."}
	errPPOBBalance = apiError{http.StatusConflict, "Saldo PPOB toko tidak cukup. Hubungi admin untuk isi saldo."}
	errPPOBPrice   = apiError{http.StatusConflict, "Harga produk berubah. Muat ulang daftar harga lalu coba lagi."}
	errPPOBExpired = apiError{http.StatusConflict, "Cek tagihan sudah kedaluwarsa. Cek ulang tagihannya."}

	customerNoPattern = regexp.MustCompile(`^[0-9A-Za-z@._+-]{3,60}$`)
	uuidPattern       = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
)

type PPOBProduct struct {
	SKU         string `json:"sku"`
	Kind        string `json:"kind"` // prepaid | pasca
	Name        string `json:"name"`
	Category    string `json:"category"`
	Brand       string `json:"brand"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Price       int64  `json:"price"` // modal toko; pascabayar: biaya admin
}

type PPOBTransaction struct {
	ID           string    `json:"id"`
	SKU          string    `json:"sku"`
	Kind         string    `json:"kind"`
	ProductName  string    `json:"product_name"`
	CustomerNo   string    `json:"customer_no"`
	CustomerName string    `json:"customer_name"`
	Price        int64     `json:"price"` // dipotong dari saldo toko
	Bill         int64     `json:"bill"`  // pascabayar: total tagihan pelanggan
	Status       string    `json:"status"`
	SN           string    `json:"sn"`
	Message      string    `json:"message"`
	Testing      bool      `json:"testing"`
	CreatedAt    time.Time `json:"created_at"`
	basePrice    int64
}

const ppobColumns = `t.id, t.sku, t.kind, t.product_name, t.customer_no, t.customer_name, t.price, t.bill, t.status,
	t.sn, t.message, t.testing, t.created_at, t.base_price`

func (t *PPOBTransaction) fields() []any {
	return []any{&t.ID, &t.SKU, &t.Kind, &t.ProductName, &t.CustomerNo, &t.CustomerName, &t.Price, &t.Bill, &t.Status,
		&t.SN, &t.Message, &t.Testing, &t.CreatedAt, &t.basePrice}
}

func scanPPOB(row pgx.CollectableRow) (t PPOBTransaction, err error) {
	return t, row.Scan(t.fields()...)
}

// requirePPOB: anggota toko, dan flag PPOB toko dinyalakan super admin.
func (a *App) requirePPOB(r *http.Request, me Profile) (string, error) {
	storeID := r.PathValue("id")
	member, err := a.isMember(r.Context(), me, storeID)
	if err != nil {
		return "", err
	}
	if !member {
		return "", errForbidden
	}
	var enabled bool
	if err := a.db.QueryRow(r.Context(), `SELECT ppob_enabled FROM stores WHERE id = $1`, storeID).Scan(&enabled); err != nil {
		return "", err
	}
	if !enabled {
		return "", apiError{http.StatusForbidden, "PPOB online belum diaktifkan untuk toko ini."}
	}
	if a.digi == nil {
		return "", errPPOBDown
	}
	return storeID, nil
}

func (a *App) ppobCatalog(w http.ResponseWriter, r *http.Request, me Profile) error {
	storeID, err := a.requirePPOB(r, me)
	if err != nil {
		return err
	}
	var balance int64
	if err := a.db.QueryRow(r.Context(), `SELECT ppob_balance FROM stores WHERE id = $1`, storeID).Scan(&balance); err != nil {
		return err
	}
	rows, err := a.db.Query(r.Context(), `SELECT sku, kind, name, category, brand, type, description,
			CASE kind WHEN 'prepaid' THEN price + $1 ELSE price END
		FROM ppob_products WHERE is_active ORDER BY category, brand, price, name`, a.digi.margin)
	if err != nil {
		return err
	}
	products, err := pgx.CollectRows(rows, pgx.RowToStructByPos[PPOBProduct])
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"balance": balance, "testing": a.digi.testing, "products": products})
}

type ppobOrder struct {
	ID         string `json:"id"`
	SKU        string `json:"sku"`
	CustomerNo string `json:"customer_no"`
	Price      int64  `json:"price"` // modal yang dilihat kasir; ditolak bila sudah berubah
}

func (a *App) decodeOrder(w http.ResponseWriter, r *http.Request, storeID, kind string) (t PPOBTransaction, seenPrice int64, err error) {
	var in ppobOrder
	if err := decode(w, r, maxBody, &in); err != nil {
		return t, 0, err
	}
	if !uuidPattern.MatchString(in.ID) || !customerNoPattern.MatchString(in.CustomerNo) {
		return t, 0, apiError{http.StatusBadRequest, "Nomor tujuan tidak valid."}
	}
	if !a.limiter.allow("ppob:"+storeID, 300) {
		return t, 0, errTooMany
	}
	t = PPOBTransaction{ID: in.ID, SKU: in.SKU, Kind: kind, CustomerNo: in.CustomerNo, Testing: a.digi.testing}
	err = a.db.QueryRow(r.Context(), `SELECT name, price FROM ppob_products WHERE sku = $1 AND kind = $2 AND is_active`,
		in.SKU, kind).Scan(&t.ProductName, &t.basePrice)
	if errors.Is(err, pgx.ErrNoRows) {
		err = apiError{http.StatusConflict, "Produk sedang tidak tersedia."}
	}
	return t, in.Price, err
}

func (a *App) findPPOB(ctx context.Context, storeID, id string) (PPOBTransaction, error) {
	rows, err := a.db.Query(ctx, `SELECT `+ppobColumns+` FROM ppob_transactions t WHERE t.id = $1 AND t.store_id = $2`, id, storeID)
	if err != nil {
		return PPOBTransaction{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanPPOB)
}

func (a *App) replyPPOB(w http.ResponseWriter, r *http.Request, storeID, id string) error {
	t, err := a.findPPOB(r.Context(), storeID, id)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, t)
}

func (a *App) getPPOB(w http.ResponseWriter, r *http.Request, me Profile) error {
	storeID := r.PathValue("id")
	// Status transaksi lama tetap bisa dibaca walau flag PPOB sudah dimatikan.
	member, err := a.isMember(r.Context(), me, storeID)
	if err != nil {
		return err
	}
	if !member {
		return errForbidden
	}
	return a.replyPPOB(w, r, storeID, r.PathValue("txID"))
}

// buyPPOB membeli produk prabayar. Saldo dipotong dan transaksi dicatat sebelum
// permintaan dikirim, jadi server yang mati di tengah jalan dilanjutkan oleh ppobLoop.
func (a *App) buyPPOB(w http.ResponseWriter, r *http.Request, me Profile) error {
	storeID, err := a.requirePPOB(r, me)
	if err != nil {
		return err
	}
	t, seenPrice, err := a.decodeOrder(w, r, storeID, "prepaid")
	if err != nil {
		// Produk bisa keburu nonaktif saat aplikasi mengulang kiriman yang sudah diterima.
		if t.ID != "" {
			if _, findErr := a.findPPOB(r.Context(), storeID, t.ID); findErr == nil {
				return a.replyPPOB(w, r, storeID, t.ID)
			}
		}
		return err
	}
	t.Price = t.basePrice + a.digi.margin
	created := false
	err = pgx.BeginFunc(r.Context(), a.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `INSERT INTO ppob_transactions
				(id, store_id, user_id, sku, kind, product_name, customer_no, base_price, price, status, testing)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'pending', $10) ON CONFLICT (id) DO NOTHING`,
			t.ID, storeID, me.ID, t.SKU, t.Kind, t.ProductName, t.CustomerNo, t.basePrice, t.Price, t.Testing)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		if seenPrice != t.Price {
			return errPPOBPrice
		}
		created = true
		return moveBalance(r.Context(), tx, storeID, "purchase", t.ID, -t.Price, t.ProductName+" "+t.CustomerNo)
	})
	if err != nil {
		return err
	}
	if created {
		a.sendPPOB(r.Context(), "", &t, true)
	}
	return a.replyPPOB(w, r, storeID, t.ID)
}

// inquirePPOB mengecek tagihan pascabayar tanpa memotong saldo.
func (a *App) inquirePPOB(w http.ResponseWriter, r *http.Request, me Profile) error {
	storeID, err := a.requirePPOB(r, me)
	if err != nil {
		return err
	}
	t, _, err := a.decodeOrder(w, r, storeID, "pasca")
	if err != nil {
		return err
	}
	res, err := a.digi.transaction(r.Context(), "inq-pasca", &t)
	if err != nil {
		log.Printf("ppob cek tagihan: %v", err)
		return errPPOBDown
	}
	if res.Status != "Sukses" || res.Price <= 0 || res.SellingPrice < res.Price {
		return apiError{http.StatusUnprocessableEntity, publicMessage(res)}
	}
	// Margin diambil dari komisi, jadi modal toko tidak pernah melebihi tagihan pelanggan.
	price := min(int64(res.Price)+a.digi.margin, int64(res.SellingPrice))
	if _, err := a.db.Exec(r.Context(), `INSERT INTO ppob_transactions
			(id, store_id, user_id, sku, kind, product_name, customer_no, customer_name, base_price, price, bill, status, testing)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'inquiry', $12)`,
		t.ID, storeID, me.ID, t.SKU, t.Kind, t.ProductName, t.CustomerNo, res.CustomerName,
		int64(res.Price), price, int64(res.SellingPrice), t.Testing); err != nil {
		return err
	}
	return a.replyPPOB(w, r, storeID, t.ID)
}

// payPPOB membayar hasil cek tagihan; ref_id-nya harus sama dengan saat cek.
func (a *App) payPPOB(w http.ResponseWriter, r *http.Request, me Profile) error {
	storeID, err := a.requirePPOB(r, me)
	if err != nil {
		return err
	}
	var paying *PPOBTransaction
	err = pgx.BeginFunc(r.Context(), a.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `UPDATE ppob_transactions t SET status = 'pending', created_at = now(), checked_at = now()
			WHERE t.id = $1 AND t.store_id = $2 AND t.status = 'inquiry' AND t.testing = $3
				AND t.created_at > now() - interval '30 minutes' RETURNING `+ppobColumns, r.PathValue("txID"), storeID, a.digi.testing)
		if err != nil {
			return err
		}
		t, err := pgx.CollectExactlyOneRow(rows, scanPPOB)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		paying = &t
		return moveBalance(r.Context(), tx, storeID, "purchase", t.ID, -t.Price, t.ProductName+" "+t.CustomerNo)
	})
	if err != nil {
		return err
	}
	if paying != nil {
		a.sendPPOB(r.Context(), "pay-pasca", paying, true)
	}
	t, err := a.findPPOB(r.Context(), storeID, r.PathValue("txID"))
	if err != nil {
		return err
	}
	if t.Status == "inquiry" {
		return errPPOBExpired
	}
	return reply(w, http.StatusOK, t)
}

// sendPPOB mengirim (atau mengecek ulang) transaksi pending lalu mencatat hasilnya.
// Error apa pun membiarkan transaksi pending; uang tidak dikembalikan atas dasar dugaan.
func (a *App) sendPPOB(ctx context.Context, command string, t *PPOBTransaction, first bool) {
	ctx = context.WithoutCancel(ctx) // aplikasi yang putus tidak membatalkan pembelian
	res, err := a.digi.transaction(ctx, command, t)
	if err == nil {
		err = a.settlePPOB(ctx, t.ID, ppobOutcome(res, t.Kind, first), res)
	}
	if err != nil {
		log.Printf("ppob %s: %v", t.ID, err)
	}
}

// Penolakan atas permintaannya sendiri (tanda tangan, IP, deposit, SKU), bukan hasil transaksi.
var ppobRequestRejected = []string{"40", "41", "42", "43", "44", "45"}

// ppobOutcome memutuskan status akhir. Selain "Sukses" dan "Gagal" yang jelas, transaksi
// tetap pending. Penolakan saat cek ulang tidak berarti pembelian pertamanya gagal.
func ppobOutcome(res digiResult, kind string, first bool) string {
	rejected := slices.Contains(ppobRequestRejected, res.RC)
	switch {
	case first && rejected && res.Status != "Sukses" && res.Status != "Pending":
		return "failed"
	case rejected || (!first && res.RC == "50"): // 50 = transaksi tidak ditemukan
		return "pending"
	case res.Status == "Gagal":
		return "failed"
	// Pembayaran tagihan harus punya SN; tanpa itu bisa jadi hanya hasil cek tagihan.
	case res.Status == "Sukses" && (kind == "prepaid" || res.SN != ""):
		return "success"
	}
	return "pending"
}

// publicMessage menyembunyikan masalah akun Digiflazz kita dari toko.
func publicMessage(res digiResult) string {
	if slices.Contains(ppobRequestRejected, res.RC) {
		log.Printf("digiflazz menolak permintaan: rc %s %s", res.RC, res.Message)
		return errPPOBDown.message
	}
	return cmp.Or(res.Message, errPPOBDown.message)
}

// settlePPOB menutup transaksi pending tepat satu kali; yang gagal dikembalikan saldonya.
func (a *App) settlePPOB(ctx context.Context, id, status string, res digiResult) error {
	message := publicMessage(res)
	return pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		var storeID, note string
		var price int64
		err := tx.QueryRow(ctx, `UPDATE ppob_transactions SET status = $2, rc = $3, message = $4, sn = $5, checked_at = now()
			WHERE id = $1 AND status = 'pending' RETURNING store_id, price, product_name || ' ' || customer_no`,
			id, status, res.RC, message, res.SN).Scan(&storeID, &price, &note)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // sudah ditutup oleh webhook atau cek ulang
		}
		if err != nil || status != "failed" {
			return err
		}
		return moveBalance(ctx, tx, storeID, "refund", id, price, note)
	})
}

// moveBalance adalah satu-satunya jalan mengubah saldo toko.
func moveBalance(ctx context.Context, tx pgx.Tx, storeID, kind, ref string, amount int64, note string) error {
	var balance int64
	err := tx.QueryRow(ctx, `UPDATE stores SET ppob_balance = ppob_balance + $2
		WHERE id = $1 AND ppob_balance + $2 >= 0 RETURNING ppob_balance`, storeID, amount).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return errPPOBBalance
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO ppob_ledger (store_id, kind, ref, amount, balance_after, note)
		VALUES ($1, $2, $3, $4, $5, $6)`, storeID, kind, ref, amount, balance, note)
	return err
}

// digiflazzWebhook menerima perubahan status. Tanda tangan diperiksa terhadap isi mentah.
func (a *App) digiflazzWebhook(w http.ResponseWriter, r *http.Request) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		return errBadRequest
	}
	if a.digi == nil || !a.digi.validWebhook(r.Header.Get("X-Hub-Signature"), body) {
		return errForbidden
	}
	var in struct {
		Data digiResult `json:"data"`
	}
	if json.Unmarshal(body, &in) != nil || !uuidPattern.MatchString(in.Data.RefID) {
		return noContent(w) // ping, atau transaksi yang tidak dibuat server ini
	}
	var kind string
	err = a.db.QueryRow(r.Context(), `SELECT kind FROM ppob_transactions WHERE id = $1 AND status = 'pending'`, in.Data.RefID).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return noContent(w)
	}
	if err != nil {
		return err
	}
	if err := a.settlePPOB(r.Context(), in.Data.RefID, ppobOutcome(in.Data, kind, false), in.Data); err != nil {
		return err
	}
	return noContent(w)
}

// ppobLoop mengecek transaksi yang belum selesai dan memperbarui daftar harga.
func (a *App) ppobLoop(ctx context.Context) {
	var lastRefresh time.Time
	for {
		a.recheckPPOB(ctx)
		// Digiflazz membatasi permintaan daftar harga, jadi yang gagal pun menunggu.
		if time.Since(lastRefresh) > ppobPriceMaxAge/2 {
			lastRefresh = time.Now()
			a.refreshPPOBPrices(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(ppobPoll):
		}
	}
}

// recheckPPOB berhenti mengecek setelah 24 jam; sisanya diputuskan manual di dashboard.
// Digiflazz membuat transaksi BARU bila ref_id yang sangat lama dikirim ulang.
func (a *App) recheckPPOB(ctx context.Context) {
	rows, err := a.db.Query(ctx, `UPDATE ppob_transactions t SET checked_at = now()
		WHERE t.id IN (SELECT id FROM ppob_transactions WHERE status = 'pending'
				AND checked_at < now() - $1::interval AND created_at > now() - interval '24 hours'
			ORDER BY checked_at LIMIT 20) RETURNING `+ppobColumns, ppobPoll)
	if err != nil {
		log.Printf("ppob cek ulang: %v", err)
		return
	}
	pending, err := pgx.CollectRows(rows, scanPPOB)
	if err != nil {
		log.Printf("ppob cek ulang: %v", err)
	}
	for i := range pending {
		command := ""
		if pending[i].Kind == "pasca" {
			command = "status-pasca"
		}
		a.sendPPOB(ctx, command, &pending[i], false)
	}
}

func (a *App) refreshPPOBPrices(ctx context.Context) {
	for _, kind := range []string{"prepaid", "pasca"} {
		var fresh bool
		if err := a.db.QueryRow(ctx, `SELECT COALESCE(max(updated_at) > now() - $2::interval, false) FROM ppob_products
			WHERE kind = $1`, kind, ppobPriceMaxAge).Scan(&fresh); err != nil {
			log.Printf("ppob daftar harga: %v", err)
			return
		}
		if fresh {
			continue
		}
		list, err := a.digi.priceList(ctx, kind)
		if err == nil && len(list) > 0 {
			err = a.savePPOBPrices(ctx, kind, list)
		}
		if err != nil {
			log.Printf("ppob daftar harga %s: %v", kind, err)
		}
	}
}

func (a *App) savePPOBPrices(ctx context.Context, kind string, list []digiProduct) error {
	return pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		// Produk yang hilang dari daftar menjadi nonaktif, tidak dihapus.
		if _, err := tx.Exec(ctx, `UPDATE ppob_products SET is_active = false WHERE kind = $1`, kind); err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for _, p := range list {
			price, active := p.Price, p.BuyerActive && p.SellerActive && p.SKU != ""
			if kind == "pasca" {
				price = p.Admin
			} else if price <= 0 {
				active = false
			}
			batch.Queue(`INSERT INTO ppob_products (sku, kind, name, category, brand, type, description, price, is_active)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (sku) DO UPDATE SET kind = excluded.kind, name = excluded.name, category = excluded.category,
					brand = excluded.brand, type = excluded.type, description = excluded.description,
					price = excluded.price, is_active = excluded.is_active, updated_at = now()`,
				p.SKU, kind, p.Name, p.Category, p.Brand, p.Type, p.Description, int64(price), active)
		}
		return tx.SendBatch(ctx, batch).Close()
	})
}

// Endpoint dashboard; semuanya khusus super admin.

func (a *App) adminPPOB(w http.ResponseWriter, r *http.Request, _ Profile) error {
	type item struct {
		PPOBTransaction
		StoreName string `json:"store_name"`
	}
	rows, err := a.db.Query(r.Context(), `SELECT `+ppobColumns+`, s.name FROM ppob_transactions t JOIN stores s ON s.id = t.store_id
		WHERE t.status <> 'inquiry' ORDER BY (t.status = 'pending') DESC, t.created_at DESC LIMIT 100`)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (i item, err error) {
		return i, row.Scan(append(i.fields(), &i.StoreName)...)
	})
	if err != nil {
		return err
	}
	out := map[string]any{"configured": a.digi != nil, "transactions": list}
	var products int
	var updated *time.Time
	if err := a.db.QueryRow(r.Context(), `SELECT count(*) FILTER (WHERE is_active), max(updated_at) FROM ppob_products`).
		Scan(&products, &updated); err != nil {
		return err
	}
	out["products"], out["prices_updated_at"] = products, updated
	if a.digi != nil {
		out["testing"], out["margin"] = a.digi.testing, a.digi.margin
		if deposit, err := a.digi.deposit(r.Context()); err != nil {
			log.Printf("ppob deposit: %v", err)
		} else {
			out["deposit"] = deposit
		}
	}
	return reply(w, http.StatusOK, out)
}

func (a *App) setPPOB(w http.ResponseWriter, r *http.Request, _ Profile) error {
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	if in.Enabled == nil {
		return errBadRequest
	}
	return a.execOne(w, r, `UPDATE stores SET ppob_enabled = $2 WHERE id = $1 AND deleted_at IS NULL`, r.PathValue("id"), *in.Enabled)
}

type LedgerEntry struct {
	ID           int64     `json:"id"`
	Kind         string    `json:"kind"`
	Amount       int64     `json:"amount"`
	BalanceAfter int64     `json:"balance_after"`
	Note         string    `json:"note"`
	CreatedAt    time.Time `json:"created_at"`
}

func (a *App) ppobLedger(w http.ResponseWriter, r *http.Request, _ Profile) error {
	rows, err := a.db.Query(r.Context(), `SELECT id, kind, amount, balance_after, note, created_at FROM ppob_ledger
		WHERE store_id = $1 ORDER BY id DESC LIMIT 50`, r.PathValue("id"))
	if err != nil {
		return err
	}
	entries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[LedgerEntry])
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, entries)
}

// topupPPOB mengisi saldo toko; nominal negatif untuk koreksi. id mencegah isi dua kali.
func (a *App) topupPPOB(w http.ResponseWriter, r *http.Request, _ Profile) error {
	var in struct {
		ID     string `json:"id"`
		Amount int64  `json:"amount"`
		Note   string `json:"note"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	if !uuidPattern.MatchString(in.ID) || in.Amount == 0 || max(in.Amount, -in.Amount) > ppobTopupMax {
		return apiError{http.StatusBadRequest, "Nominal tidak valid (maksimal Rp100.000.000)."}
	}
	err := pgx.BeginFunc(r.Context(), a.db, func(tx pgx.Tx) error {
		return moveBalance(r.Context(), tx, r.PathValue("id"), "topup", in.ID, in.Amount, in.Note)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return noContent(w) // kiriman ulang yang sudah tercatat
	}
	if err != nil {
		return err
	}
	return noContent(w)
}

// resolvePPOB menutup transaksi pending secara manual setelah dicek di panel Digiflazz.
func (a *App) resolvePPOB(w http.ResponseWriter, r *http.Request, _ Profile) error {
	var in struct {
		Status string `json:"status"`
		SN     string `json:"sn"`
	}
	if err := decode(w, r, maxBody, &in); err != nil {
		return err
	}
	if in.Status != "success" && in.Status != "failed" {
		return errBadRequest
	}
	if err := a.settlePPOB(r.Context(), r.PathValue("txID"), in.Status, digiResult{SN: in.SN, Message: "Diselesaikan admin"}); err != nil {
		return err
	}
	return noContent(w)
}
