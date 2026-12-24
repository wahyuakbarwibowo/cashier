package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Butuh database kosong: TEST_DATABASE_URL=postgres://... go test ./...
func TestAPI(t *testing.T) {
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
	app := &App{db: db}
	if err := app.createSuperAdmin(ctx, "root@example.com", "rahasia123"); err != nil {
		t.Fatal(err)
	}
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
		if res.StatusCode != want {
			var failure map[string]string
			_ = json.NewDecoder(res.Body).Decode(&failure)
			t.Fatalf("%s %s: status %d, mau %d (%s)", method, path, res.StatusCode, want, failure["error"])
		}
		if into != nil {
			if err := json.NewDecoder(res.Body).Decode(into); err != nil {
				t.Fatal(err)
			}
		}
	}
	type m = map[string]any
	login := func(email string) string {
		var out struct{ Token string }
		call(200, "", "POST", "/v1/auth/login", m{"email": email, "password": "rahasia123"}, &out)
		return out.Token
	}

	root := login("root@example.com")
	var storeA, storeB Store
	call(201, root, "POST", "/v1/stores", m{"name": "Toko A"}, &storeA)
	call(201, root, "POST", "/v1/stores", m{"name": "Toko B"}, &storeB)
	var adminA Profile
	call(201, root, "POST", "/v1/profiles", m{"email": "a@example.com", "password": "rahasia123", "role": "admin", "store_id": storeA.ID}, &adminA)
	call(201, root, "POST", "/v1/profiles", m{"email": "b@example.com", "password": "rahasia123", "role": "admin", "store_id": storeB.ID}, nil)
	admin, other := login("a@example.com"), login("b@example.com")

	// Daftar mandiri berstatus pending.
	call(204, "", "POST", "/v1/auth/register", m{"email": "baru@example.com", "password": "rahasia123"}, nil)
	call(409, "", "POST", "/v1/auth/register", m{"email": "BARU@example.com", "password": "rahasia123"}, nil)
	call(403, "", "POST", "/v1/auth/login", m{"email": "baru@example.com", "password": "rahasia123"}, nil)
	call(401, "", "POST", "/v1/auth/login", m{"email": "baru@example.com", "password": "salah"}, nil)

	// Admin hanya boleh menambah kasir di tokonya dan tidak bisa menyentuh toko lain.
	call(403, admin, "POST", "/v1/profiles", m{"email": "x@example.com", "password": "rahasia123", "role": "admin", "store_id": storeA.ID}, nil)
	call(403, admin, "POST", "/v1/profiles", m{"email": "x@example.com", "password": "rahasia123", "role": "kasir", "store_id": storeB.ID}, nil)
	var kasir Profile
	call(201, admin, "POST", "/v1/profiles", m{"email": "k@example.com", "password": "rahasia123", "role": "kasir", "store_id": storeA.ID}, &kasir)
	kasirToken := login("k@example.com")
	call(403, kasirToken, "PATCH", "/v1/profiles/"+adminA.ID, m{"is_active": false}, nil)
	call(403, other, "PATCH", "/v1/profiles/"+kasir.ID, m{"is_active": false}, nil)
	call(403, other, "DELETE", "/v1/profiles/"+kasir.ID, nil, nil)
	call(403, admin, "POST", "/v1/stores", m{"name": "Toko C"}, nil)

	// Fitur berbayar, produk, dan stok delta.
	products := "/v1/stores/" + storeA.ID + "/products"
	product := products + "/11111111-1111-1111-1111-111111111111"
	call(403, admin, "GET", products, nil, nil)
	call(204, root, "PUT", "/v1/admin/stores/"+storeA.ID+"/plan", m{"plan": "toko"}, nil)
	call(204, kasirToken, "PUT", product, Product{Name: "Gula", Stock: 99, SyncUpdatedAt: 1}, nil)
	var stock map[string]int
	call(200, kasirToken, "POST", product+"/stock", m{"delta": 10}, &stock)
	call(200, admin, "POST", product+"/stock", m{"delta": -3}, &stock)
	// Percobaan ulang dengan op_id sama tidak menambah dua kali.
	op := m{"delta": 5, "op_id": "22222222-2222-2222-2222-222222222222"}
	call(200, admin, "POST", product+"/stock", op, nil)
	call(200, admin, "POST", product+"/stock", op, nil)
	call(200, admin, "POST", product+"/stock", m{"delta": -5}, &stock)
	call(404, admin, "POST", products+"/33333333-3333-3333-3333-333333333333/stock", op, nil)
	if stock["stock"] != 7 {
		t.Fatalf("stok %d, mau 7", stock["stock"])
	}
	var list []Product
	call(200, admin, "GET", products, nil, &list)
	if len(list) != 1 || list[0].Stock != 7 {
		t.Fatalf("daftar produk salah: %+v", list)
	}
	call(403, other, "GET", products, nil, nil)
	call(403, other, "PUT", product, Product{Name: "Curi"}, nil)

	backup := "/v1/stores/" + storeA.ID + "/backup"
	call(403, kasirToken, "GET", backup, nil, nil)
	call(404, admin, "GET", backup, nil, nil)
	call(204, admin, "PUT", backup, m{"products": []m{}}, nil)
	call(200, admin, "GET", backup, nil, nil)

	// Backup lama bisa diaktifkan lagi setelah tertimpa.
	adminStoreA := "/v1/admin/stores/" + storeA.ID
	call(204, admin, "PUT", backup, m{"products": []m{{"id": 1}}}, nil)
	call(204, admin, "PUT", backup, m{"products": []m{}}, nil)
	var versions []BackupVersion
	call(403, admin, "GET", adminStoreA+"/backups", nil, nil)
	call(200, root, "GET", adminStoreA+"/backups", nil, &versions)
	if len(versions) != 2 || versions[0].Products != 1 {
		t.Fatalf("riwayat backup: %+v", versions)
	}
	call(204, root, "POST", fmt.Sprintf("%s/backups/%d/restore", adminStoreA, versions[0].ID), nil, nil)
	var restored struct{ Products []m }
	call(200, admin, "GET", backup, nil, &restored)
	if len(restored.Products) != 1 {
		t.Fatal("backup lama tidak aktif lagi")
	}

	// Token reset sekali pakai dan mengeluarkan sesi lama.
	reset, err := app.newToken(ctx, kasir.ID, "reset", resetTTL)
	if err != nil {
		t.Fatal(err)
	}
	call(401, reset, "GET", "/v1/me", nil, nil)
	call(204, "", "POST", "/v1/auth/reset", m{"token": reset, "password": "rahasia456"}, nil)
	call(400, "", "POST", "/v1/auth/reset", m{"token": reset, "password": "rahasia456"}, nil)
	call(401, kasirToken, "GET", "/v1/me", nil, nil)

	// Dashboard hanya untuk super admin.
	crm := "/v1/admin/stores/" + storeA.ID
	call(403, admin, "GET", "/v1/admin/stores", nil, nil)
	call(403, admin, "PUT", crm+"/crm", m{"stage": "aktif"}, nil)
	call(204, root, "PUT", crm+"/crm", m{"stage": "trial", "next_follow_up": "2027-01-05"}, nil)
	call(400, root, "PUT", crm+"/crm", m{"stage": "ngawur"}, nil)
	call(204, root, "POST", crm+"/notes", m{"body": "Sudah ditelepon"}, nil)
	call(400, root, "POST", crm+"/notes", m{"body": "  "}, nil)
	var notes []Note
	call(200, root, "GET", crm+"/notes", nil, &notes)
	var summaries []StoreSummary
	call(200, root, "GET", "/v1/admin/stores", nil, &summaries)
	var accounts []Account
	call(200, root, "GET", "/v1/admin/accounts", nil, &accounts)
	if len(notes) != 1 || len(summaries) != 2 || len(accounts) != 5 {
		t.Fatalf("dashboard: %d catatan, %d toko, %d akun", len(notes), len(summaries), len(accounts))
	}

	// Daftar tenant: toko dan admin pending; email ganda tidak meninggalkan toko yatim.
	tenant := m{"store_name": "Toko Baru", "phone": "0812-0000-0001", "full_name": "Pemilik", "email": "owner@example.com", "password": "rahasia123"}
	call(204, "", "POST", "/v1/auth/register", tenant, nil)
	call(409, "", "POST", "/v1/auth/register", tenant, nil)
	call(403, "", "POST", "/v1/auth/login", m{"email": "owner@example.com", "password": "rahasia123"}, nil)
	call(200, root, "GET", "/v1/admin/stores", nil, &summaries)
	if len(summaries) != 3 || summaries[0].ContactName != "Pemilik" || summaries[0].Users != 1 {
		t.Fatalf("daftar tenant: %+v", summaries)
	}

	// Nomor HP: semua format penulisan dianggap sama, email boleh kosong.
	hp := m{"full_name": "Tanpa Email", "phone": "+62 812-3456-7890", "password": "rahasia123", "role": "kasir", "store_id": storeA.ID}
	var byPhone Profile
	call(201, admin, "POST", "/v1/profiles", hp, &byPhone)
	if byPhone.Phone != "081234567890" || byPhone.Email != "" {
		t.Fatalf("nomor HP: %+v", byPhone)
	}
	login("0812 3456 7890")
	login("6281234567890")
	for _, wrong := range []string{"", "@", "0812", "081234567891"} {
		call(401, "", "POST", "/v1/auth/login", m{"email": wrong, "password": "rahasia123"}, nil)
	}
	call(409, "", "POST", "/v1/auth/register", m{"phone": "081234567890", "password": "rahasia123"}, nil)
	call(400, "", "POST", "/v1/auth/register", m{"phone": "12345", "password": "rahasia123"}, nil)
	call(400, "", "POST", "/v1/auth/register", m{"password": "rahasia123"}, nil)
	call(400, "", "POST", "/v1/auth/forgot", m{"email": "081234567890"}, nil)
	// Akun kedua tanpa email tidak bentrok; ganti nomor memindahkan login.
	phonePath := "/v1/profiles/" + byPhone.ID
	call(403, other, "PATCH", phonePath, m{"phone": "081234567899"}, nil)
	call(409, admin, "PATCH", phonePath, m{"phone": "081200000001"}, nil)
	call(400, admin, "PATCH", phonePath, m{"phone": ""}, nil)
	call(200, admin, "PATCH", phonePath, m{"phone": "081234567899"}, nil)
	call(401, "", "POST", "/v1/auth/login", m{"email": "081234567890", "password": "rahasia123"}, nil)
	login("081234567899")
	var phoneAgain Profile
	call(201, admin, "POST", "/v1/profiles", hp, &phoneAgain)
	for _, id := range []string{byPhone.ID, phoneAgain.ID} {
		if _, err := db.Exec(ctx, `DELETE FROM users WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}

	// Soft delete: akses berhenti dan email bisa dipakai lagi, tetapi barisnya tetap ada.
	call(204, root, "DELETE", "/v1/profiles/"+kasir.ID, nil, nil)
	call(404, root, "DELETE", "/v1/profiles/"+kasir.ID, nil, nil)
	call(401, "", "POST", "/v1/auth/login", m{"email": "k@example.com", "password": "rahasia456"}, nil)
	call(204, "", "POST", "/v1/auth/register", m{"email": "k@example.com", "password": "rahasia123"}, nil)
	storeBProducts := "/v1/stores/" + storeB.ID + "/products"
	call(204, root, "PUT", "/v1/admin/stores/"+storeB.ID+"/plan", m{"plan": "juragan"}, nil)
	call(200, other, "GET", storeBProducts, nil, nil)
	call(204, root, "DELETE", "/v1/stores/"+storeB.ID, nil, nil)
	call(404, root, "DELETE", "/v1/stores/"+storeB.ID, nil, nil)
	call(403, other, "GET", storeBProducts, nil, nil)
	call(200, root, "GET", "/v1/admin/stores", nil, &summaries)
	var kept int
	if err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM stores WHERE deleted_at IS NOT NULL)
		+ (SELECT count(*) FROM users WHERE deleted_at IS NOT NULL)`).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept != 2 || len(summaries) != 2 {
		t.Fatalf("soft delete: %d baris tersimpan, %d toko tampil", kept, len(summaries))
	}

	// Pulihkan: email yang sudah dipakai lagi ditolak, toko kembali bisa diakses.
	var deleted []DeletedItem
	call(200, root, "GET", "/v1/admin/deleted", nil, &deleted)
	if len(deleted) != 2 {
		t.Fatalf("data terhapus: %+v", deleted)
	}
	call(409, root, "POST", "/v1/admin/accounts/"+kasir.ID+"/restore", nil, nil)
	call(204, root, "POST", "/v1/admin/stores/"+storeB.ID+"/restore", nil, nil)
	call(404, root, "POST", "/v1/admin/stores/"+storeB.ID+"/restore", nil, nil)
	call(200, other, "GET", storeBProducts, nil, nil)

	// Super admin mengganti password: sesi lama dicabut, password baru berlaku.
	password := "/v1/profiles/" + adminA.ID + "/password"
	call(403, admin, "PUT", password, m{"password": "gantibaru1"}, nil)
	call(400, root, "PUT", password, m{"password": "lemah"}, nil)
	call(204, root, "PUT", password, m{"password": "rahasia123"}, nil)
	call(401, admin, "GET", "/v1/me", nil, nil)
	admin = login("a@example.com")

	// Paket: kedaluwarsa kembali ke gratis, dan paket gratis maksimal 2 akun aktif.
	plan := "/v1/admin/stores/" + storeA.ID + "/plan"
	staff := func(email string) m {
		return m{"email": email, "password": "rahasia123", "role": "kasir", "store_id": storeA.ID}
	}
	call(403, admin, "PUT", plan, m{"plan": "juragan"}, nil)
	request := "/v1/stores/" + storeA.ID + "/plan-request"
	call(204, admin, "POST", request, m{"plan": "juragan"}, nil)
	call(400, admin, "POST", request, m{"plan": "warung"}, nil)
	call(403, other, "POST", request, m{"plan": "juragan"}, nil)
	var requested []struct{ Body string }
	call(200, root, "GET", "/v1/admin/stores/"+storeA.ID+"/notes", nil, &requested)
	if len(requested) == 0 || !strings.Contains(requested[0].Body, "Juragan") {
		t.Fatalf("permintaan paket tidak tercatat: %+v", requested)
	}
	call(400, root, "PUT", plan, m{"plan": "sultan"}, nil)
	call(204, root, "PUT", plan, m{"plan": "toko", "expires_at": "2020-01-01T00:00:00Z"}, nil)
	call(403, admin, "GET", products, nil, nil)
	var flags []FeatureFlag
	call(200, admin, "GET", "/v1/stores/"+storeA.ID+"/features", nil, &flags)
	if len(flags) != 0 {
		t.Fatalf("paket kedaluwarsa masih punya fitur: %+v", flags)
	}
	var second Profile
	call(201, admin, "POST", "/v1/profiles", staff("s1@example.com"), &second)
	call(403, admin, "POST", "/v1/profiles", staff("s2@example.com"), nil)
	call(200, admin, "PATCH", "/v1/profiles/"+second.ID, m{"is_active": false}, nil)
	call(201, admin, "POST", "/v1/profiles", staff("s2@example.com"), nil)
	call(403, admin, "PATCH", "/v1/profiles/"+second.ID, m{"is_active": true}, nil)
	call(204, root, "PUT", plan, m{"plan": "juragan"}, nil)
	call(200, admin, "PATCH", "/v1/profiles/"+second.ID, m{"is_active": true}, nil)
	call(200, admin, "GET", products, nil, nil)
	call(204, admin, "PUT", "/v1/profiles/"+second.ID+"/password", m{"password": "gantibaru1"}, nil)

	// Toko nonaktif kehilangan akses; akun dinonaktifkan kehilangan sesi.
	call(204, root, "PATCH", "/v1/stores/"+storeA.ID, m{"is_active": false}, nil)
	call(403, admin, "GET", products, nil, nil)
	call(200, root, "PATCH", "/v1/profiles/"+adminA.ID, m{"is_active": false}, nil)
	call(401, admin, "GET", "/v1/me", nil, nil)
}
