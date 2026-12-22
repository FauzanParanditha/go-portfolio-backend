// Package captcha memverifikasi token captcha dari form publik (kontak, login,
// lupa kata sandi) lewat Cloudflare Turnstile. Interface-nya sengaja minimal
// agar middleware mudah di-test tanpa menyentuh jaringan.
package captcha

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/FauzanParanditha/portfolio-backend/internal/config"
)

// Verifier memeriksa satu token captcha.
type Verifier interface {
	// Verify mengembalikan nil bila token sah untuk `action`. Galatnya selalu
	// membungkus salah satu galat di bawah, supaya pemanggil bisa memilih
	// status HTTP tanpa membaca isi galat.
	Verify(ctx context.Context, token, remoteIP, action string) error
}

var (
	// ErrDitolak: token kosong, palsu, kedaluwarsa, sudah dipakai, atau untuk
	// action lain. Kesalahan di sisi klien (403).
	ErrDitolak = errors.New("token captcha ditolak")
	// ErrTidakTersedia: Cloudflare tidak terjangkau/membalas galat, atau secret
	// key kita ditolak. Bukan kesalahan pengunjung (503).
	ErrTidakTersedia = errors.New("verifikasi captcha tidak tersedia")
)

// TurnstileVerifyURL adalah endpoint siteverify Cloudflare Turnstile.
const TurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// Batas panjang token menurut dokumentasi Turnstile; yang lebih panjang pasti
// palsu, jadi tidak perlu dikirim ke Cloudflare.
const maxTokenLength = 2048

// Kode galat siteverify yang berarti konfigurasi KITA salah, bukan token
// pengunjung: diperlakukan sebagai "tidak tersedia" agar tercatat sebagai galat.
var kodeGalatServer = []string{"missing-input-secret", "invalid-input-secret", "internal-error"}

// Turnstile memverifikasi token ke endpoint siteverify Cloudflare.
type Turnstile struct {
	secret   string
	endpoint string
	client   *http.Client
}

// NewTurnstile membuat verifier dengan secret key widget Turnstile.
func NewTurnstile(secret string) *Turnstile {
	return &Turnstile{
		secret:   secret,
		endpoint: TurnstileVerifyURL,
		client:   &http.Client{Timeout: 5 * time.Second},
	}
}

// WithEndpoint mengganti alamat siteverify (untuk test).
func (t *Turnstile) WithEndpoint(endpoint string) *Turnstile {
	t.endpoint = endpoint
	return t
}

type siteverifyResponse struct {
	Success    bool     `json:"success"`
	Action     string   `json:"action"`
	ErrorCodes []string `json:"error-codes"`
}

// Verify memanggil siteverify. `action` wajib sama dengan action yang dipasang
// widget di frontend, supaya token dari form login tidak bisa dipakai untuk
// form kontak (dan sebaliknya).
func (t *Turnstile) Verify(ctx context.Context, token, remoteIP, action string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return fmt.Errorf("%w: token kosong", ErrDitolak)
	}
	if len(token) > maxTokenLength {
		return fmt.Errorf("%w: token terlalu panjang", ErrDitolak)
	}

	form := url.Values{"secret": {t.secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTidakTersedia, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := t.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTidakTersedia, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: siteverify membalas %d", ErrTidakTersedia, resp.StatusCode)
	}

	var hasil siteverifyResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&hasil); err != nil {
		return fmt.Errorf("%w: jawaban siteverify tidak terbaca: %v", ErrTidakTersedia, err)
	}

	if !hasil.Success {
		for _, kode := range hasil.ErrorCodes {
			if slices.Contains(kodeGalatServer, kode) {
				return fmt.Errorf("%w: %s", ErrTidakTersedia, strings.Join(hasil.ErrorCodes, ","))
			}
		}
		return fmt.Errorf("%w: %s", ErrDitolak, strings.Join(hasil.ErrorCodes, ","))
	}

	if hasil.Action != action {
		return fmt.Errorf("%w: action %q, diharapkan %q", ErrDitolak, hasil.Action, action)
	}
	return nil
}

// New memilih verifier dari konfigurasi. TURNSTILE_SECRET_KEY kosong = captcha
// MATI (nil): form tetap bekerja seperti sebelum captcha ada. Di produksi hal
// ini dilaporkan sebagai peringatan oleh cfg.Warnings().
func New(cfg *config.Config) Verifier {
	if cfg.TurnstileSecretKey == "" {
		return nil
	}
	return NewTurnstile(cfg.TurnstileSecretKey)
}
