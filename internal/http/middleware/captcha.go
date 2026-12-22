package middleware

import (
	"context"
	"errors"
	"time"

	"github.com/FauzanParanditha/portfolio-backend/internal/captcha"
	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"
)

// CaptchaTokenField adalah nama field JSON berisi token Turnstile di body form
// publik. Dibaca dari body (bukan header) supaya tidak butuh perubahan
// CORS_ALLOWED_HEADERS saat frontend dan API beda origin.
const CaptchaTokenField = "turnstileToken"

// Batas waktu satu verifikasi; lebih lama dari ini pengunjung lebih baik
// diberi 503 daripada request yang menggantung.
const captchaTimeout = 5 * time.Second

// RequireCaptcha menolak request yang tidak membawa token captcha sah untuk
// `action`. Pasang SESUDAH rate limiter route-nya: setiap request yang lolos
// ke sini memanggil Cloudflare, jadi limiter yang membatasi berapa banyak
// panggilan yang bisa dipicu satu IP.
//
// verifier nil = captcha MATI (TURNSTILE_SECRET_KEY kosong): request diteruskan
// apa adanya.
func RequireCaptcha(verifier captcha.Verifier, action string) fiber.Handler {
	if verifier == nil {
		return func(c *fiber.Ctx) error { return c.Next() }
	}

	return func(c *fiber.Ctx) error {
		// Galat parse sengaja diabaikan: token yang tidak terbaca sama dengan
		// token kosong (403). Body tetap utuh untuk BodyParser di handler.
		var body struct {
			Token string `json:"turnstileToken"`
		}
		_ = c.BodyParser(&body)

		ctx, cancel := context.WithTimeout(c.UserContext(), captchaTimeout)
		defer cancel()

		err := verifier.Verify(ctx, body.Token, c.IP(), action)
		switch {
		case err == nil:
			return c.Next()
		case errors.Is(err, captcha.ErrTidakTersedia):
			log.Error().Err(err).Str("action", action).Msg("verifikasi captcha gagal di sisi server")
			return fiber.NewError(fiber.StatusServiceUnavailable, "captcha verification is unavailable, please try again later")
		default:
			log.Info().Err(err).Str("action", action).Str("ip", c.IP()).Msg("captcha ditolak")
			return fiber.NewError(fiber.StatusForbidden, "captcha verification failed")
		}
	}
}
