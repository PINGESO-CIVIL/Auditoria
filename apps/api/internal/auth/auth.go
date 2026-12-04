package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
)

type Claims struct {
	jwt.RegisteredClaims
	Permisos    []string `json:"permisos"`
	Permissions []string `json:"permissions"`
}

type Authenticator struct {
	parser     *jwt.Parser
	keyFunc    jwt.Keyfunc
	cookieName string
}

// New crea un validador contra el JWKS del proveedor de identidad.
func New(ctx context.Context, issuer, audience, jwksURL, cookieName string) (*Authenticator, error) {
	endpoint, err := url.Parse(jwksURL)
	if err != nil || endpoint.Host == "" || endpoint.User != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") {
		return nil, errors.New("AUTH_JWKS_URL debe ser una URL HTTP(S) válida")
	}
	if strings.TrimSpace(issuer) == "" || strings.TrimSpace(audience) == "" {
		return nil, errors.New("AUTH_ISSUER y AUTH_AUDIENCE son obligatorios con JWT configurado")
	}
	if strings.TrimSpace(cookieName) == "" {
		cookieName = "sesion"
	}

	failMissingKeys := false
	keys, err := keyfunc.NewDefaultOverrideCtx(ctx, []string{jwksURL}, keyfunc.Override{
		HTTPTimeout:               5 * time.Second,
		RateLimitWaitMax:          5 * time.Second,
		NoErrorReturnFirstHTTPReq: &failMissingKeys,
	})
	if err != nil {
		return nil, err
	}

	return &Authenticator{
		parser: jwt.NewParser(
			jwt.WithIssuer(issuer),
			jwt.WithAudience(audience),
			jwt.WithExpirationRequired(),
			jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg(), jwt.SigningMethodEdDSA.Alg()}),
		),
		keyFunc:    keys.Keyfunc,
		cookieName: cookieName,
	}, nil
}

// NewFromEnvironment desactiva autenticación solo cuando el entorno de
// desarrollo no tiene ninguna configuración de identidad. En test y prod,
// una configuración incompleta es un error de arranque.
func NewFromEnvironment(ctx context.Context) (*Authenticator, error) {
	issuer := strings.TrimSpace(os.Getenv("AUTH_ISSUER"))
	audience := strings.TrimSpace(os.Getenv("AUTH_AUDIENCE"))
	jwksURL := strings.TrimSpace(os.Getenv("AUTH_JWKS_URL"))
	cookieName := strings.TrimSpace(os.Getenv("AUTH_COOKIE_NAME"))
	configured := issuer != "" || audience != "" || jwksURL != ""
	if !configured {
		if os.Getenv("API_ENV") == "prod" || os.Getenv("API_ENV") == "test" {
			return nil, errors.New("AUTH_JWKS_URL, AUTH_ISSUER y AUTH_AUDIENCE son obligatorios")
		}
		return nil, nil
	}
	if issuer == "" || audience == "" || jwksURL == "" {
		return nil, errors.New("AUTH_JWKS_URL, AUTH_ISSUER y AUTH_AUDIENCE deben configurarse juntos")
	}
	return New(ctx, issuer, audience, jwksURL, cookieName)
}

// Authorize valida la firma, issuer, audience, expiración, subject y permiso.
func (a *Authenticator) Authorize(r *http.Request, permission string) (string, error) {
	if a == nil {
		return "", nil
	}
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	var rawToken string
	if header != "" {
		parts := strings.Fields(header)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			return "", ErrUnauthorized
		}
		rawToken = parts[1]
	} else if a.cookieName != "" {
		if cookie, err := r.Cookie(a.cookieName); err == nil {
			rawToken = strings.TrimSpace(cookie.Value)
		}
	}
	if rawToken == "" {
		return "", ErrUnauthorized
	}

	claims := &Claims{}
	token, err := a.parser.ParseWithClaims(rawToken, claims, a.keyFunc)
	if err != nil || !token.Valid || claims.Subject == "" {
		return "", ErrUnauthorized
	}
	permisos := append(slices.Clone(claims.Permisos), claims.Permissions...)
	if !slices.Contains(permisos, permission) {
		return "", ErrForbidden
	}
	return claims.Subject, nil
}
