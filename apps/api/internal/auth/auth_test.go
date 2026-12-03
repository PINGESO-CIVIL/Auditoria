package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestAuthorizeValidatesJWKSAndPermission(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA",
			"kid": "test-key",
			"use": "sig",
			"alg": "RS256",
			"n":   base64.RawURLEncoding.EncodeToString(privateKey.PublicKey.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString([]byte{1, 0, 1}),
		}}})
	}))
	defer server.Close()

	authenticator, err := New(context.Background(), "pingeso-identidad", "pingeso", server.URL, "sesion")
	if err != nil {
		t.Fatal(err)
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "pingeso-identidad",
			Audience:  jwt.ClaimStrings{"pingeso"},
			Subject:   "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
		Permisos: []string{"auditoria:consultar"},
	})
	token.Header["kid"] = "test-key"
	signed, err := token.SignedString(privateKey)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/eventos", nil)
	req.Header.Set("Authorization", "Bearer "+signed)
	subject, err := authenticator.Authorize(req, "auditoria:consultar")
	if err != nil || subject == "" {
		t.Fatalf("token válido rechazado: subject=%q err=%v", subject, err)
	}

	if _, err := authenticator.Authorize(req, "auditoria:operar"); err != ErrForbidden {
		t.Fatalf("se esperaba forbidden, obtuve %v", err)
	}
}

func TestAuthorizeRejectsMissingOrMalformedBearer(t *testing.T) {
	authenticator := &Authenticator{parser: jwt.NewParser(), cookieName: "sesion"}
	for _, header := range []string{"", "token", "Basic token", "Bearer"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", header)
		if _, err := authenticator.Authorize(req, "auditoria:consultar"); err != ErrUnauthorized {
			t.Fatalf("header %q: se esperaba unauthorized, obtuve %v", header, err)
		}
	}
	if !strings.Contains(ErrUnauthorized.Error(), "unauthorized") {
		t.Fatal("error de autorización inesperado")
	}
}
