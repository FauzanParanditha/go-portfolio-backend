package middleware_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/FauzanParanditha/portfolio-backend/internal/captcha"
	"github.com/FauzanParanditha/portfolio-backend/internal/http/middleware"
	"github.com/gofiber/fiber/v2"
)

// verifierPalsu mencatat panggilan terakhir dan mengembalikan `err`.
type verifierPalsu struct {
	err               error
	token, ip, action string
	dipanggil         int
}

func (v *verifierPalsu) Verify(_ context.Context, token, remoteIP, action string) error {
	v.dipanggil++
	v.token, v.ip, v.action = token, remoteIP, action
	return v.err
}

// appCaptcha: RequireCaptcha lalu handler yang ikut membaca body, untuk
// memastikan body masih utuh sesudah middleware membacanya.
func appCaptcha(v captcha.Verifier) *fiber.App {
	app := fiber.New()
	app.Post("/form", middleware.RequireCaptcha(v, "contact"), func(c *fiber.Ctx) error {
		var body struct {
			Name string `json:"name"`
		}
		if err := c.BodyParser(&body); err != nil {
			return err
		}
		return c.SendString("ok:" + body.Name)
	})
	return app
}

func kirim(t *testing.T, app *fiber.App, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/form", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestRequireCaptchaMatiMeneruskanRequest(t *testing.T) {
	status, body := kirim(t, appCaptcha(nil), `{"name":"Budi"}`)
	if status != http.StatusOK || body != "ok:Budi" {
		t.Fatalf("status=%d body=%q, mau 200 ok:Budi", status, body)
	}
}

func TestRequireCaptchaTokenSahDiteruskanDenganBodyUtuh(t *testing.T) {
	v := &verifierPalsu{}
	status, body := kirim(t, appCaptcha(v), `{"name":"Budi","turnstileToken":"tok-123"}`)

	if status != http.StatusOK || body != "ok:Budi" {
		t.Fatalf("status=%d body=%q, mau 200 ok:Budi", status, body)
	}
	if v.token != "tok-123" || v.action != "contact" || v.ip == "" {
		t.Errorf("Verify dipanggil dengan token=%q action=%q ip=%q", v.token, v.action, v.ip)
	}
}

func TestRequireCaptchaDitolak403(t *testing.T) {
	v := &verifierPalsu{err: fmt.Errorf("%w: token kosong", captcha.ErrDitolak)}
	status, _ := kirim(t, appCaptcha(v), `{"name":"Budi"}`)
	if status != http.StatusForbidden {
		t.Fatalf("status = %d, mau 403", status)
	}
}

func TestRequireCaptchaTidakTersedia503(t *testing.T) {
	v := &verifierPalsu{err: fmt.Errorf("%w: timeout", captcha.ErrTidakTersedia)}
	status, _ := kirim(t, appCaptcha(v), `{"name":"Budi","turnstileToken":"tok"}`)
	if status != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, mau 503", status)
	}
}

func TestRequireCaptchaBodyRusakTetapDiperiksa(t *testing.T) {
	v := &verifierPalsu{err: captcha.ErrDitolak}
	status, _ := kirim(t, appCaptcha(v), `bukan json`)
	if status != http.StatusForbidden || v.dipanggil != 1 || v.token != "" {
		t.Fatalf("status=%d dipanggil=%d token=%q, mau 403 dengan token kosong", status, v.dipanggil, v.token)
	}
}
