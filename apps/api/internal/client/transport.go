package client

import (
	"context"
	"net/http"
	"time"
)

const DefaultTimeout = 5 * time.Second

type contextKey uint8

const (
	authorizationKey contextKey = iota
	requestIDKey
)

// WithForwardedHeaders deja disponibles en el contexto las credenciales y el
// identificador de correlación de la petición entrante.
func WithForwardedHeaders(ctx context.Context, authorization, requestID string) context.Context {
	ctx = context.WithValue(ctx, authorizationKey, authorization)
	return context.WithValue(ctx, requestIDKey, requestID)
}

// ForwardHeaders copia los headers definidos por el DAS a una petición
// saliente. Puede usarse directamente como RequestEditorFn de oapi-codegen.
func ForwardHeaders(ctx context.Context, req *http.Request) error {
	if authorization, ok := ctx.Value(authorizationKey).(string); ok && authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	if requestID, ok := ctx.Value(requestIDKey).(string); ok && requestID != "" {
		req.Header.Set("X-Request-Id", requestID)
	}
	return nil
}

type forwardingTransport struct {
	base http.RoundTripper
}

func (t forwardingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	forwarded := req.Clone(req.Context())
	if err := ForwardHeaders(forwarded.Context(), forwarded); err != nil {
		return nil, err
	}
	return t.base.RoundTrip(forwarded)
}

// NewHTTPClient devuelve el cliente común para todos los servicios externos.
// El timeout de cinco segundos es el valor por defecto exigido por el DAS.
func NewHTTPClient() *http.Client {
	return &http.Client{
		Timeout:   DefaultTimeout,
		Transport: forwardingTransport{base: http.DefaultTransport},
	}
}
