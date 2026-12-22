package http_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/FauzanParanditha/portfolio-backend/internal/captcha"
	apphttp "github.com/FauzanParanditha/portfolio-backend/internal/http"
)

// tolakSemua menolak setiap token dan mencatat action yang diminta.
type tolakSemua struct{ actions []string }

func (v *tolakSemua) Verify(_ context.Context, _, _, action string) error {
	v.actions = append(v.actions, action)
	return captcha.ErrDitolak
}

// Router ASLI dengan verifier yang menolak semua token: tiap form publik yang
// dijaga harus berhenti di 403 SEBELUM handler (DB nil tidak tersentuh), dan
// memakai action-nya sendiri.
func TestFormPublikDijagaCaptcha(t *testing.T) {
	cases := []struct{ path, action string }{
		{"/api/v1/contact", "contact"},
		{"/api/v1/contact-messages", "contact"},
		{"/api/v1/auth/login", "login"},
		{"/api/v1/auth/forgot-password", "forgot-password"},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			v := &tolakSemua{}
			app := apphttp.NewRouter(apphttp.AppDeps{Config: newTestConfig(t), Captcha: v})

			status, body := postContact(t, app, c.path, "")
			if status != http.StatusForbidden {
				t.Fatalf("status = %d, mau 403; body=%s", status, body)
			}
			if len(v.actions) != 1 || v.actions[0] != c.action {
				t.Errorf("action = %v, mau [%s]", v.actions, c.action)
			}
		})
	}
}

// Tanpa TURNSTILE_SECRET_KEY captcha mati: form kontak kembali ke perilaku
// lama (body {} → 422 dari validasi, bukan 403).
func TestCaptchaMatiTanpaSecret(t *testing.T) {
	app := newRouter(t, newTestConfig(t))
	status, body := postContact(t, app, "/api/v1/contact", "")
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, mau 422; body=%s", status, body)
	}
}

// Reset password memakai token dari email, jadi tidak diberi captcha.
func TestResetPasswordTanpaCaptcha(t *testing.T) {
	v := &tolakSemua{}
	app := apphttp.NewRouter(apphttp.AppDeps{Config: newTestConfig(t), Captcha: v})

	status, _ := postContact(t, app, "/api/v1/auth/reset-password", "")
	if status == http.StatusForbidden || len(v.actions) != 0 {
		t.Fatalf("status = %d, action = %v: reset password tidak boleh memanggil captcha", status, v.actions)
	}
}
