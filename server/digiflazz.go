package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Digiflazz adalah klien API Buyer. Kredensial hanya dibaca dari environment server.
type Digiflazz struct {
	username, key, webhookSecret string
	baseURL                      string
	testing                      bool // transaksi uji, deposit tidak terpotong
	margin                       int64
	http                         *http.Client
}

// digiflazzFromEnv mengembalikan nil bila belum dikonfigurasi. Mode uji berlaku
// kecuali DIGIFLAZZ_MODE=production, supaya salah konfigurasi tidak memakai uang sungguhan.
func digiflazzFromEnv() *Digiflazz {
	d := &Digiflazz{
		username:      os.Getenv("DIGIFLAZZ_USERNAME"),
		key:           os.Getenv("DIGIFLAZZ_API_KEY"),
		webhookSecret: os.Getenv("DIGIFLAZZ_WEBHOOK_SECRET"),
		baseURL:       "https://api.digiflazz.com/v1",
		testing:       os.Getenv("DIGIFLAZZ_MODE") != "production",
		// Lebih pendek dari jeda cek ulang, supaya satu transaksi tidak dikirim bersamaan.
		http: &http.Client{Timeout: 25 * time.Second},
	}
	if d.username == "" || d.key == "" {
		return nil
	}
	if raw := os.Getenv("PPOB_MARGIN"); raw != "" {
		margin, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || margin < 0 {
			log.Fatal("PPOB_MARGIN harus angka rupiah, minimal 0")
		}
		d.margin = margin
	}
	return d
}

// rupiah menerima angka maupun teks angka; nilai yang tidak terbaca menjadi 0.
type rupiah int64

func (v *rupiah) UnmarshalJSON(raw []byte) error {
	number, err := strconv.ParseFloat(strings.Trim(string(raw), `"`), 64)
	if err != nil {
		number = 0
	}
	*v = rupiah(math.Ceil(number))
	return nil
}

type digiProduct struct {
	Name         string `json:"product_name"`
	Category     string `json:"category"`
	Brand        string `json:"brand"`
	Type         string `json:"type"`
	Description  string `json:"desc"`
	SKU          string `json:"buyer_sku_code"`
	Price        rupiah `json:"price"`
	Admin        rupiah `json:"admin"`
	BuyerActive  bool   `json:"buyer_product_status"`
	SellerActive bool   `json:"seller_product_status"`
}

type digiResult struct {
	RefID        string `json:"ref_id"`
	CustomerName string `json:"customer_name"`
	Status       string `json:"status"`
	RC           string `json:"rc"`
	Message      string `json:"message"`
	SN           string `json:"sn"`
	Price        rupiah `json:"price"`
	SellingPrice rupiah `json:"selling_price"`
}

// post mengirim permintaan bertanda tangan md5(username + key + suffix). Digiflazz
// memakai status HTTP 4xx untuk penolakan biasa, jadi yang menentukan adalah isi data.
func (d *Digiflazz) post(ctx context.Context, path, suffix string, body map[string]any, into any) error {
	sum := md5.Sum([]byte(d.username + d.key + suffix))
	body["username"] = d.username
	body["sign"] = hex.EncodeToString(sum[:])
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := d.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return err
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Data == nil {
		return fmt.Errorf("digiflazz %s: respons HTTP %d tidak dikenali", path, res.StatusCode)
	}
	if err := json.Unmarshal(envelope.Data, into); err != nil {
		var refused digiResult
		_ = json.Unmarshal(envelope.Data, &refused)
		return fmt.Errorf("digiflazz %s: rc %q %s", path, refused.RC, refused.Message)
	}
	return nil
}

func (d *Digiflazz) deposit(ctx context.Context) (int64, error) {
	var out struct {
		Deposit *rupiah `json:"deposit"`
	}
	if err := d.post(ctx, "/cek-saldo", "depo", map[string]any{"cmd": "deposit"}, &out); err != nil {
		return 0, err
	}
	if out.Deposit == nil {
		return 0, fmt.Errorf("digiflazz: saldo tidak tersedia")
	}
	return int64(*out.Deposit), nil
}

func (d *Digiflazz) priceList(ctx context.Context, kind string) (list []digiProduct, err error) {
	return list, d.post(ctx, "/price-list", "pricelist", map[string]any{"cmd": kind}, &list)
}

// transaction: command kosong = prabayar; selain itu inq-pasca, pay-pasca, atau status-pasca.
// Prabayar dengan ref_id yang sama mengembalikan status transaksi lama, bukan membeli lagi.
func (d *Digiflazz) transaction(ctx context.Context, command string, t *PPOBTransaction) (res digiResult, err error) {
	body := map[string]any{"buyer_sku_code": t.SKU, "customer_no": t.CustomerNo, "ref_id": t.ID}
	if command != "" {
		body["commands"] = command
	} else {
		body["max_price"] = t.basePrice // tolak bila harga naik sejak daftar harga terakhir
	}
	if t.Testing {
		body["testing"] = true
	}
	return res, d.post(ctx, "/transaction", t.ID, body, &res)
}

// validWebhook memeriksa X-Hub-Signature: "sha1=" + HMAC-SHA1(isi, secret).
func (d *Digiflazz) validWebhook(signature string, body []byte) bool {
	mac := hmac.New(sha1.New, []byte(d.webhookSecret))
	mac.Write(body)
	want := "sha1=" + hex.EncodeToString(mac.Sum(nil))
	return d.webhookSecret != "" && hmac.Equal([]byte(want), []byte(signature))
}
