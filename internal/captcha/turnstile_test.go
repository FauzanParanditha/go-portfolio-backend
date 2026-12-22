package captcha_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/FauzanParanditha/portfolio-backend/internal/captcha"
	"github.com/FauzanParanditha/portfolio-backend/internal/config"
)

// siteverifyPalsu meniru endpoint siteverify Cloudflare: mencatat form yang
// diterima dan membalas `status` + `body`.
func siteverifyPalsu(t *testing.T, status int, body string) (*httptest.Server, *url.Values, *atomic.Int32) {
	t.Helper()
	var diterima url.Values
	var panggilan atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panggilan.Add(1)
		if err := r.ParseForm(); err != nil {
			t.Errorf("form tidak terbaca: %v", err)
		}
		diterima = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &diterima, &panggilan
}

func verifier(srv *httptest.Server) *captcha.Turnstile {
	return captcha.NewTurnstile("secret-uji").WithEndpoint(srv.URL)
}

func TestVerifySukses(t *testing.T) {
	srv, form, _ := siteverifyPalsu(t, 200, `{"success":true,"action":"contact","hostname":"paranditha.id"}`)

	if err := verifier(srv).Verify(context.Background(), " tok ", "203.0.113.7", "contact"); err != nil {
		t.Fatalf("Verify = %v, mau nil", err)
	}
	if got := form.Get("secret"); got != "secret-uji" {
		t.Errorf("secret = %q", got)
	}
	if got := form.Get("response"); got != "tok" {
		t.Errorf("response = %q, mau token tanpa spasi", got)
	}
	if got := form.Get("remoteip"); got != "203.0.113.7" {
		t.Errorf("remoteip = %q", got)
	}
}

func TestVerifyActionLainDitolak(t *testing.T) {
	srv, _, _ := siteverifyPalsu(t, 200, `{"success":true,"action":"login"}`)

	err := verifier(srv).Verify(context.Background(), "tok", "", "contact")
	if !errors.Is(err, captcha.ErrDitolak) {
		t.Fatalf("Verify = %v, mau ErrDitolak (token form login dipakai di form kontak)", err)
	}
}

func TestVerifyTokenTidakSahDitolak(t *testing.T) {
	srv, _, _ := siteverifyPalsu(t, 200, `{"success":false,"error-codes":["invalid-input-response"]}`)

	err := verifier(srv).Verify(context.Background(), "tok", "", "contact")
	if !errors.Is(err, captcha.ErrDitolak) {
		t.Fatalf("Verify = %v, mau ErrDitolak", err)
	}
}

func TestVerifyGalatSisiServerTidakTersedia(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
	}{
		"secret salah":   {200, `{"success":false,"error-codes":["invalid-input-secret"]}`},
		"galat internal": {200, `{"success":false,"error-codes":["internal-error"]}`},
		"status 500":     {500, `oops`},
		"jawaban rusak":  {200, `bukan json`},
	}
	for nama, c := range cases {
		t.Run(nama, func(t *testing.T) {
			srv, _, _ := siteverifyPalsu(t, c.status, c.body)
			err := verifier(srv).Verify(context.Background(), "tok", "", "contact")
			if !errors.Is(err, captcha.ErrTidakTersedia) {
				t.Fatalf("Verify = %v, mau ErrTidakTersedia", err)
			}
		})
	}
}

func TestVerifyServerTidakTerjangkau(t *testing.T) {
	srv, _, _ := siteverifyPalsu(t, 200, `{}`)
	v := verifier(srv)
	srv.Close()

	if err := v.Verify(context.Background(), "tok", "", "contact"); !errors.Is(err, captcha.ErrTidakTersedia) {
		t.Fatalf("Verify = %v, mau ErrTidakTersedia", err)
	}
}

func TestVerifyTokenKosongAtauKepanjanganTanpaMemanggilCloudflare(t *testing.T) {
	srv, _, panggilan := siteverifyPalsu(t, 200, `{"success":true,"action":"contact"}`)
	v := verifier(srv)

	for _, token := range []string{"", "   ", strings.Repeat("a", 2049)} {
		if err := v.Verify(context.Background(), token, "", "contact"); !errors.Is(err, captcha.ErrDitolak) {
			t.Errorf("Verify(len=%d) = %v, mau ErrDitolak", len(token), err)
		}
	}
	if n := panggilan.Load(); n != 0 {
		t.Errorf("siteverify dipanggil %d kali, mau 0", n)
	}
}

func TestNewMatiTanpaSecret(t *testing.T) {
	if v := captcha.New(&config.Config{}); v != nil {
		t.Fatalf("New tanpa secret = %#v, mau nil (captcha mati)", v)
	}
	if v := captcha.New(&config.Config{TurnstileSecretKey: "x"}); v == nil {
		t.Fatal("New dengan secret = nil, mau verifier Turnstile")
	}
}
