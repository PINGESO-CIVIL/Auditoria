package main

import "testing"

func TestResolveAPIPort(t *testing.T) {
	t.Setenv("API_PORT", "")
	if got := resolveAPIPort(); got != "8080" {
		t.Errorf("puerto por defecto inesperado: %q", got)
	}
	t.Setenv("API_PORT", "9090")
	if got := resolveAPIPort(); got != "9090" {
		t.Errorf("puerto configurado inesperado: %q", got)
	}
}
