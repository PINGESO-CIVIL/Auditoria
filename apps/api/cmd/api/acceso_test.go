package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"auditoria/internal/auth"

	"github.com/golang-jwt/jwt/v5"
)

func TestMatrizAccesoPorRol(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "OKP", "crv": "Ed25519", "alg": "EdDSA", "use": "sig", "kid": "acceso-test",
			"x": base64.RawURLEncoding.EncodeToString(publicKey),
		}}})
	}))
	defer jwks.Close()

	const issuer, audience = "identidad-test", "auditoria-test"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	authenticator, err := auth.New(ctx, issuer, audience, jwks.URL, "sesion")
	if err != nil {
		t.Fatal(err)
	}
	router := setupRouterWithAuthenticator(authenticator)
	sign := func(permissions []string, expires time.Time) string {
		t.Helper()
		token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, auth.Claims{
			RegisteredClaims: jwt.RegisteredClaims{
				Issuer: issuer, Audience: jwt.ClaimStrings{audience},
				Subject: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", ExpiresAt: jwt.NewNumericDate(expires),
			},
			Permisos: permissions,
		})
		token.Header["kid"] = "acceso-test"
		signed, err := token.SignedString(privateKey)
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}

	const consultar, operar = "auditoria:consultar", "auditoria:operar"
	const ok, badRequest = http.StatusBadRequest, http.StatusBadRequest
	const unauthorized, forbidden = http.StatusUnauthorized, http.StatusForbidden
	expires := time.Now().Add(time.Hour)
	// Los perfiles de prueba representan los permisos emitidos por Identidad.
	profiles := []struct {
		name, token string
		read, write int
	}{
		{"consulta", sign([]string{consultar}, expires), ok, forbidden},
		{"operacion", sign([]string{operar}, expires), forbidden, badRequest},
		{"consulta_y_operacion", sign([]string{consultar, operar}, expires), ok, badRequest},
		{"sin_permisos_de_auditoria", sign([]string{"usuarios:administrar"}, expires), forbidden, forbidden},
		{"sin_credencial", "", unauthorized, unauthorized},
		{"JWT_invalido", "invalido", unauthorized, unauthorized},
		{"JWT_expirado", sign([]string{consultar, operar}, time.Now().Add(-time.Hour)), unauthorized, unauthorized},
	}
	for _, profile := range profiles {
		for _, cookie := range []bool{false, true} {
			transport := "Bearer"
			if cookie {
				transport = "cookie"
			}
			t.Run(profile.name+"/"+transport, func(t *testing.T) {
				for _, route := range []struct {
					method, path, body string
					want               int
				}{
					// El límite inválido comprueba autorización sin depender de PostgreSQL.
					{http.MethodGet, "/api/v1/eventos?limit=invalido", "", profile.read},
					// El JSON inválido demuestra que el permiso de escritura llegó al handler,
					// que responde 400 antes de necesitar una conexión a PostgreSQL.
					{http.MethodPost, "/api/v1/eventos/lotes", "{", profile.write},
				} {
					req := httptest.NewRequest(route.method, route.path, strings.NewReader(route.body))
					if profile.token != "" {
						if cookie {
							req.AddCookie(&http.Cookie{Name: "sesion", Value: profile.token})
						} else {
							req.Header.Set("Authorization", "Bearer "+profile.token)
						}
					}
					res := httptest.NewRecorder()
					router.ServeHTTP(res, req)
					if res.Code != route.want {
						t.Errorf("%s %s: HTTP %d, esperado %d. Respuesta: %s", route.method, route.path, res.Code, route.want, res.Body)
					}
				}
			})
		}
	}
}
