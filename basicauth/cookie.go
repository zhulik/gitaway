package basicauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/cookie"
	"go.laravel.com/crypt"
	"go.laravel.com/web"
)

const cookieName = "gitaway_basic"

func issueCookie(r *web.Request, creds Credentials) (*http.Cookie, error) {
	value, err := signCookie(r, creds.Username)
	if err != nil {
		return nil, err
	}

	//nolint:gosec // G124 cannot see HttpOnly from cookie.Forever or Secure from r.IsSecure
	issued := cookie.Forever(cookieName, value)
	issued.Path = "/"
	issued.Domain = ""
	issued.SameSite = http.SameSiteLaxMode
	issued.HttpOnly = true
	issued.Secure = r.IsSecure()

	return issued, nil
}

func cookieValid(r *web.Request, creds Credentials) bool {
	raw := r.CookieValue(cookieName)
	if raw == "" {
		return false
	}

	username, ok := verifyCookie(r, raw)
	if !ok {
		return false
	}

	return equal(username, creds.Username)
}

func signCookie(r *web.Request, username string) (string, error) {
	key, err := signingKey(r)
	if err != nil {
		return "", err
	}

	payload := base64.RawURLEncoding.EncodeToString([]byte(username))
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(payload))

	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func verifyCookie(r *web.Request, value string) (string, bool) {
	payload, sig, ok := strings.Cut(value, ".")
	if !ok || payload == "" || sig == "" {
		return "", false
	}

	key, err := signingKey(r)
	if err != nil {
		return "", false
	}

	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return "", false
	}

	mac := hmac.New(sha256.New, key)

	_, _ = mac.Write([]byte(payload))

	if !hmac.Equal(got, mac.Sum(nil)) {
		return "", false
	}

	username, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", false
	}

	return string(username), true
}

func signingKey(r *web.Request) ([]byte, error) {
	encrypter, err := crypt.From(r)
	if err != nil {
		return nil, fmt.Errorf("load cookie encrypter: %w", err)
	}

	return encrypter.Keys()[0], nil
}
