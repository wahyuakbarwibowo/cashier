package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"crypto/hmac"
	"crypto/sha1"
	"encoding/hex"
)

func TestPPOBOutcome(t *testing.T) {
	for _, c := range []struct {
		status, rc, sn, kind string
		first                bool
		want                 string
	}{
		{"Sukses", "00", "123", "prepaid", true, "success"},
		{"Sukses", "00", "", "prepaid", false, "success"},
		{"Sukses", "00", "", "pasca", false, "pending"}, // hasil cek tagihan, bukan pembayaran
		{"Sukses", "00", "S1", "pasca", false, "success"},
		{"Pending", "03", "", "prepaid", true, "pending"},
		{"Gagal", "02", "", "prepaid", false, "failed"},
		{"Gagal", "44", "", "prepaid", true, "failed"},
		{"Gagal", "44", "", "prepaid", false, "pending"}, // yang ditolak cek ulangnya
		{"", "45", "", "prepaid", true, "failed"},
		{"", "45", "", "prepaid", false, "pending"},
		{"Gagal", "50", "", "pasca", false, "pending"},
		{"", "", "", "prepaid", true, "pending"},
		{"Entah", "99", "", "prepaid", false, "pending"},
	} {
		if got := ppobOutcome(digiResult{Status: c.status, RC: c.rc, SN: c.sn}, c.kind, c.first); got != c.want {
			t.Errorf("%+v: dapat %s", c, got)
		}
	}
}

// Butuh database: dijalankan setelah TestAPI pada database yang sama.
func TestPPOB(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL tidak diisi")
	}
	ctx := context.Background()
	db, err := openDB(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	type m = map[string]any
	var mu sync.Mutex
	next := m{} // jawaban /transaction berikutnya; nil = koneksi rusak
	var sent []m
	set := func(answer m) { mu.Lock(); next, sent = answer, nil; mu.Unlock() }
	requests := func() []m { mu.Lock(); defer mu.Unlock(); return sent }
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body m
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/cek-saldo":
			_ = json.NewEncoder(w).Encode(m{"data": m{"deposit": 500000}})
		case r.URL.Path == "/price-list" && body["cmd"] == "prepaid":
			_ = json.NewEncoder(w).Encode(m{"data": []m{
				{"product_name": "Xl 10.000", "category": "Pulsa", "brand": "XL", "price": 10500, "buyer_sku_code": "xld10", "buyer_product_status": true, "seller_product_status": true},
				{"product_name": "Mati", "category": "Pulsa", "brand": "XL", "price": 1, "buyer_sku_code": "mati", "buyer_product_status": true, "seller_product_status": false}}})
		case r.URL.Path == "/price-list":
			_ = json.NewEncoder(w).Encode(m{"data": []m{
				{"product_name": "PLN Pascabayar", "category": "Pascabayar", "brand": "PLN PASCABAYAR", "admin": 2500, "buyer_sku_code": "pln", "buyer_product_status": true, "seller_product_status": true}}})
		default:
			sent = append(sent, body)
			if next == nil {
				w.WriteHeader(502)
				return
			}
			_ = json.NewEncoder(w).Encode(m{"data": next})
		}
	}))
	defer fake.Close()

	app := &App{db: db, digi: &Digiflazz{username: "u", key: "k", webhookSecret: "s", baseURL: fake.URL, testing: true, margin: 500, http: fake.Client()}}
	server := httptest.NewServer(app.routes())
	defer server.Close()
	call := func(want int, token, method, path string, body, into any) {
		t.Helper()
		payload, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, server.URL+path, bytes.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var raw json.RawMessage
		_ = json.NewDecoder(res.Body).Decode(&raw)
		if res.StatusCode != want {
			t.Fatalf("%s %s: status %d, mau %d %s", method, path, res.StatusCode, want, raw)
		}
		if into != nil {
			if err := json.Unmarshal(raw, into); err != nil {
				t.Fatal(err)
			}
		}
	}
	login := func(email string) string {
		var out struct{ Token string }
		call(200, "", "POST", "/v1/auth/login", m{"email": email, "password": "rahasia123"}, &out)
		return out.Token
	}
	if err := app.createSuperAdmin(ctx, "ppob-root@example.com", "rahasia123"); err != nil {
		t.Fatal(err)
	}
	root := login("ppob-root@example.com")
	var store, foreign Store
	call(201, root, "POST", "/v1/stores", m{"name": "Toko PPOB"}, &store)
	call(201, root, "POST", "/v1/stores", m{"name": "Toko Lain"}, &foreign)
	call(201, root, "POST", "/v1/profiles", m{"email": "ppob-k@example.com", "password": "rahasia123", "role": "admin", "store_id": store.ID}, nil)
	call(201, root, "POST", "/v1/profiles", m{"email": "ppob-x@example.com", "password": "rahasia123", "role": "admin", "store_id": foreign.ID}, nil)
	kasir, stranger := login("ppob-k@example.com"), login("ppob-x@example.com")

	base := "/v1/stores/" + store.ID + "/ppob"
	admin := "/v1/admin/stores/" + store.ID + "/ppob"
	balance := func(want int64) {
		t.Helper()
		var got, ledger int64
		if err := db.QueryRow(ctx, `SELECT ppob_balance, (SELECT COALESCE(sum(amount), 0) FROM ppob_ledger WHERE store_id = s.id)
			FROM stores s WHERE id = $1`, store.ID).Scan(&got, &ledger); err != nil {
			t.Fatal(err)
		}
		if got != want || ledger != want {
			t.Fatalf("saldo %d, buku besar %d, mau %d", got, ledger, want)
		}
	}
	id := func(n string) string { return "00000000-0000-4000-8000-0000000000" + n }

	// Flag per toko: mati secara bawaan, hanya super admin yang bisa menyalakan.
	call(403, kasir, "GET", base, nil, nil)
	call(403, kasir, "PUT", admin, m{"enabled": true}, nil)
	call(403, kasir, "POST", admin+"/topup", m{"id": id("01"), "amount": 1000}, nil)
	call(204, root, "PUT", admin, m{"enabled": true}, nil)
	var flags []FeatureFlag
	call(200, kasir, "GET", "/v1/stores/"+store.ID+"/features", nil, &flags)
	if len(flags) != 1 || flags[0].FeatureKey != featurePPOB {
		t.Fatalf("flag: %+v", flags)
	}

	app.refreshPPOBPrices(ctx)
	var catalog struct {
		Balance  int64
		Testing  bool
		Products []PPOBProduct
	}
	call(200, kasir, "GET", base, nil, &catalog)
	if len(catalog.Products) != 2 || !catalog.Testing || catalog.Products[1].Price != 11000 {
		t.Fatalf("katalog: %+v", catalog)
	}

	buy := func(n string, price int64) m {
		return m{"id": id(n), "sku": "xld10", "customer_no": "087800001230", "price": price}
	}
	tx := base + "/transactions"
	var got PPOBTransaction
	set(m{"status": "Sukses", "rc": "00", "sn": "SN1"})
	call(409, kasir, "POST", tx, buy("10", 11000), nil) // saldo kosong
	if len(requests()) != 0 {
		t.Fatal("dikirim walau saldo kosong")
	}
	call(204, root, "POST", admin+"/topup", m{"id": id("01"), "amount": 100000, "note": "transfer"}, nil)
	call(204, root, "POST", admin+"/topup", m{"id": id("01"), "amount": 100000, "note": "transfer"}, nil)
	call(400, root, "POST", admin+"/topup", m{"id": id("02"), "amount": 100000001}, nil)
	call(409, root, "POST", admin+"/topup", m{"id": id("03"), "amount": -100001}, nil)
	balance(100000)

	// Sukses, kiriman ulang tidak membeli lagi, harga basi dan produk mati ditolak.
	call(200, kasir, "POST", tx, buy("11", 11000), &got)
	if got.Status != "success" || got.SN != "SN1" {
		t.Fatalf("beli: %+v", got)
	}
	if r := requests()[0]; r["max_price"] != 10500.0 || r["testing"] != true || r["ref_id"] != id("11") {
		t.Fatalf("permintaan: %+v", r)
	}
	call(200, kasir, "POST", tx, buy("11", 11000), &got)
	if len(requests()) != 1 {
		t.Fatal("kiriman ulang membeli lagi")
	}
	call(409, kasir, "POST", tx, buy("12", 10000), nil)
	call(409, kasir, "POST", tx, m{"id": id("12"), "sku": "mati", "customer_no": "0878", "price": 501}, nil)
	call(400, kasir, "POST", tx, m{"id": id("12"), "sku": "xld10", "customer_no": "08 78", "price": 11000}, nil)
	call(403, stranger, "POST", tx, buy("12", 11000), nil)
	call(403, stranger, "GET", tx+"/"+id("11"), nil, nil)
	call(404, kasir, "GET", tx+"/"+id("12"), nil, nil)
	balance(89000)

	// Deposit kita habis: gagal, saldo toko kembali, dan penyebabnya tidak bocor.
	set(m{"status": "Gagal", "rc": "44", "message": "Saldo tidak cukup"})
	call(200, kasir, "POST", tx, buy("13", 11000), &got)
	if got.Status != "failed" || got.Message != errPPOBDown.message {
		t.Fatalf("deposit habis: %+v", got)
	}
	balance(89000)

	// Koneksi putus: tetap pending, saldo tertahan, lalu cek ulang memutuskan.
	set(nil)
	call(200, kasir, "POST", tx, buy("14", 11000), &got)
	if got.Status != "pending" {
		t.Fatalf("putus: %+v", got)
	}
	balance(78000)
	stale := func(n string) {
		t.Helper()
		if _, err := db.Exec(ctx, `UPDATE ppob_transactions SET checked_at = now() - interval '1 minute' WHERE id = $1`, id(n)); err != nil {
			t.Fatal(err)
		}
	}
	set(m{"status": "Gagal", "rc": "45", "message": "IP tidak dikenali"})
	app.recheckPPOB(ctx) // baru saja dicek, belum waktunya
	if len(requests()) != 0 {
		t.Fatal("dicek terlalu cepat")
	}
	stale("14")
	app.recheckPPOB(ctx)
	balance(78000) // penolakan cek ulang bukan kegagalan transaksi
	set(m{"status": "Gagal", "rc": "02", "message": "Transaksi Gagal"})
	stale("14")
	app.recheckPPOB(ctx)
	stale("14")
	app.recheckPPOB(ctx)
	balance(89000)

	// Webhook: tanda tangan wajib benar, dan hanya menutup sekali.
	set(m{"status": "Pending", "rc": "03"})
	call(200, kasir, "POST", tx, buy("15", 11000), nil)
	hook := func(want int, secret string, body m) {
		t.Helper()
		payload, _ := json.Marshal(body)
		mac := hmac.New(sha1.New, []byte(secret))
		mac.Write(payload)
		req, _ := http.NewRequest("POST", server.URL+"/webhooks/digiflazz", bytes.NewReader(payload))
		req.Header.Set("X-Hub-Signature", "sha1="+hex.EncodeToString(mac.Sum(nil)))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("webhook: %d, mau %d", res.StatusCode, want)
		}
	}
	failed := m{"data": m{"ref_id": id("15"), "status": "Gagal", "rc": "02"}}
	hook(403, "salah", failed)
	hook(204, "s", m{"hook_id": 1})
	balance(78000)
	hook(204, "s", failed)
	hook(204, "s", failed)
	balance(89000)

	// Pascabayar: cek tagihan gratis, bayar sekali, margin dari komisi.
	inquiry := m{"id": id("20"), "sku": "pln", "customer_no": "530000000001"}
	set(m{"status": "Gagal", "rc": "60", "message": "Tagihan belum tersedia"})
	call(422, kasir, "POST", base+"/inquiries", inquiry, nil)
	set(m{"status": "Sukses", "rc": "00", "customer_name": "BUDI", "price": 20800, "selling_price": 21000})
	call(200, kasir, "POST", base+"/inquiries", inquiry, &got)
	if got.Status != "inquiry" || got.Bill != 21000 || got.Price != 21000 || got.CustomerName != "BUDI" {
		t.Fatalf("cek tagihan: %+v", got)
	}
	balance(89000)
	pay := tx + "/" + id("20") + "/pay"
	call(404, kasir, "POST", tx+"/"+id("29")+"/pay", nil, nil)
	set(m{"status": "Sukses", "rc": "00", "sn": "REF20", "price": 20800})
	call(200, kasir, "POST", pay, nil, &got)
	call(200, kasir, "POST", pay, nil, &got)
	if got.Status != "success" || len(requests()) != 1 || requests()[0]["commands"] != "pay-pasca" {
		t.Fatalf("bayar: %+v %+v", got, requests())
	}
	balance(68000)
	set(m{"status": "Sukses", "rc": "00", "price": 20800, "selling_price": 23000})
	inquiry["id"] = id("21")
	call(200, kasir, "POST", base+"/inquiries", inquiry, nil)
	if _, err := db.Exec(ctx, `UPDATE ppob_transactions SET created_at = now() - interval '1 hour' WHERE id = $1`, id("21")); err != nil {
		t.Fatal(err)
	}
	call(409, kasir, "POST", tx+"/"+id("21")+"/pay", nil, nil)
	balance(68000)

	// Lewat 24 jam tidak dikirim ulang; super admin yang memutuskan.
	set(m{"status": "Pending", "rc": "03"})
	call(200, kasir, "POST", tx, buy("30", 11000), nil)
	if _, err := db.Exec(ctx, `UPDATE ppob_transactions SET created_at = now() - interval '2 days', checked_at = now() - interval '1 day' WHERE id = $1`, id("30")); err != nil {
		t.Fatal(err)
	}
	set(nil)
	app.recheckPPOB(ctx)
	if len(requests()) != 0 {
		t.Fatal("transaksi lama dikirim ulang")
	}
	resolve := "/v1/admin/ppob/transactions/" + id("30") + "/resolve"
	call(403, kasir, "POST", resolve, m{"status": "failed"}, nil)
	call(204, root, "POST", resolve, m{"status": "failed"}, nil)
	call(204, root, "POST", resolve, m{"status": "failed"}, nil)
	balance(68000)

	// Beli serentak tidak boleh membuat saldo minus.
	set(m{"status": "Sukses", "rc": "00", "sn": "X"})
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			payload, _ := json.Marshal(buy("4"+string(rune('0'+i)), 11000))
			req, _ := http.NewRequest("POST", server.URL+tx, bytes.NewReader(payload))
			req.Header.Set("Authorization", "Bearer "+kasir)
			if res, err := http.DefaultClient.Do(req); err == nil {
				res.Body.Close()
			}
		}()
	}
	wg.Wait()
	balance(2000)

	var overview struct {
		Deposit      int64
		Transactions []struct {
			StoreName string `json:"store_name"`
		}
	}
	call(403, kasir, "GET", "/v1/admin/ppob", nil, nil)
	call(200, root, "GET", "/v1/admin/ppob", nil, &overview)
	if overview.Deposit != 500000 || len(overview.Transactions) == 0 || overview.Transactions[0].StoreName != "Toko PPOB" {
		t.Fatalf("dashboard: %+v", overview)
	}
	var entries []LedgerEntry
	call(200, root, "GET", admin+"/ledger", nil, &entries)
	if len(entries) == 0 || entries[0].BalanceAfter != 2000 {
		t.Fatalf("buku besar: %+v", entries)
	}
	call(204, root, "PUT", admin, m{"enabled": false}, nil)
	call(403, kasir, "POST", tx, buy("50", 11000), nil)
	call(200, kasir, "GET", tx+"/"+id("11"), nil, nil)
}
