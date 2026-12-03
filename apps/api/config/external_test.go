package config

import (
	"strings"
	"testing"
)

func TestLoadExternalServiceURLsAllowsEmptyValuesInDev(t *testing.T) {
	t.Setenv("API_ENV", "dev")

	urls, err := LoadExternalServiceURLs()
	if err != nil {
		t.Fatalf("no se esperaban errores en dev: %v", err)
	}
	if urls.Booking != "" || urls.AuthJWKS != "" {
		t.Fatalf("no se esperaban URLs sin configurar: %#v", urls)
	}
}

func TestLoadExternalServiceURLsValidatesConfiguredValues(t *testing.T) {
	t.Setenv("API_ENV", "dev")
	t.Setenv("BOOKING_URL", "http://booking:8080")
	t.Setenv("AUTH_JWKS_URL", "https://identidad.example/.well-known/jwks.json")

	urls, err := LoadExternalServiceURLs()
	if err != nil {
		t.Fatalf("URLs válidas rechazadas: %v", err)
	}
	if urls.Booking != "http://booking:8080" || urls.AuthJWKS == "" {
		t.Fatalf("URLs no cargadas correctamente: %#v", urls)
	}
}

func TestLoadExternalServiceURLsRejectsInvalidValues(t *testing.T) {
	t.Setenv("API_ENV", "dev")
	t.Setenv("REPORTES_URL", "reportes-local")

	_, err := LoadExternalServiceURLs()
	if err == nil || !strings.Contains(err.Error(), "REPORTES_URL") {
		t.Fatalf("se esperaba error para REPORTES_URL inválida, obtuve %v", err)
	}
}

func TestLoadExternalServiceURLsRequiresAllValuesInProd(t *testing.T) {
	t.Setenv("API_ENV", "prod")
	_, err := LoadExternalServiceURLs()
	if err == nil {
		t.Fatal("se esperaba error por dependencias externas faltantes en prod")
	}
}
