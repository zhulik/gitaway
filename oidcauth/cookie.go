package oidcauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/cookie"
	"go.laravel.com/crypt"
	"go.laravel.com/web"
)

const cookieName = "gitaway_oidc"

type cookiePayload struct {
	Sub   string `json:"sub"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

// IssueCookie issues a signed OIDC cookie, implemented as part of PLAN-0005.
func IssueCookie(r *web.Request, sub, email, name string) (*http.Cookie, error) {
	value, err := signCookie(r, sub, email, name)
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

// ClearCookie clears the OIDC cookie, implemented as part of PLAN-0005.
func ClearCookie(r *web.Request) *http.Cookie {
	//nolint:gosec // G124 cannot see HttpOnly from cookie.Forget or Secure from r.IsSecure
	cleared := cookie.Forget(cookieName)
	cleared.Path = "/"
	cleared.Domain = ""
	cleared.SameSite = http.SameSiteLaxMode
	cleared.HttpOnly = true
	cleared.Secure = r.IsSecure()

	return cleared
}

func cookieValid(r *web.Request) bool {
	raw := r.CookieValue(cookieName)
	if raw == "" {
		return false
	}

	_, ok := verifyCookie(r, raw)

	return ok
}

func signCookie(r *web.Request, sub, email, name string) (string, error) {
	key, err := signingKey(r)
	if err != nil {
		return "", err
	}

	data, err := json.Marshal(cookiePayload{Sub: sub, Email: email, Name: name})
	if err != nil {
		return "", fmt.Errorf("marshal oidc cookie payload: %w", err)
	}

	payload := base64.RawURLEncoding.EncodeToString(data)
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(payload))

	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func verifyCookie(r *web.Request, value string) (cookiePayload, bool) {
	payload, sig, ok := strings.Cut(value, ".")
	if !ok || payload == "" || sig == "" {
		return cookiePayload{}, false
	}

	key, err := signingKey(r)
	if err != nil {
		return cookiePayload{}, false
	}

	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return cookiePayload{}, false
	}

	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(payload))

	if !hmac.Equal(got, mac.Sum(nil)) {
		return cookiePayload{}, false
	}

	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return cookiePayload{}, false
	}

	var parsed cookiePayload

	err = json.Unmarshal(data, &parsed)
	if err != nil {
		return cookiePayload{}, false
	}

	return parsed, true
}

func signingKey(r *web.Request) ([]byte, error) {
	encrypter, err := crypt.From(r)
	if err != nil {
		return nil, fmt.Errorf("load cookie encrypter: %w", err)
	}

	return encrypter.Keys()[0], nil
}
