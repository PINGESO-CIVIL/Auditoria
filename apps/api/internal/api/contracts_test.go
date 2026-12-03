package api

import (
	"strings"
	"testing"
	"time"
)

func validEventRequest() EventRequest {
	return EventRequest{
		Timestamp: time.Date(2026, 10, 30, 14, 30, 0, 0, time.UTC),
		Level:     LevelInfo,
		Service:   "servicio-autenticacion",
		EventType: "user_login",
		Message:   "Inicio de sesion exitoso",
	}
}

func TestEventRequestValidate(t *testing.T) {
	if err := validEventRequest().Validate(); err != nil {
		t.Fatalf("no esperaba error para request válido: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*EventRequest)
	}{
		{"timestamp obligatorio", func(r *EventRequest) { r.Timestamp = time.Time{} }},
		{"nivel válido", func(r *EventRequest) { r.Level = "critical" }},
		{"servicio obligatorio", func(r *EventRequest) { r.Service = "   " }},
		{"servicio con máximo", func(r *EventRequest) { r.Service = strings.Repeat("x", MaxServiceLength+1) }},
		{"tipo de evento con máximo", func(r *EventRequest) { r.EventType = strings.Repeat("x", MaxEventTypeLength+1) }},
		{"mensaje con máximo", func(r *EventRequest) { r.Message = strings.Repeat("x", MaxMessageLength+1) }},
		{"request id con máximo", func(r *EventRequest) { r.RequestID = strings.Repeat("x", MaxRequestIDLength+1) }},
		{"trace id con máximo", func(r *EventRequest) { r.TraceID = strings.Repeat("x", MaxTraceIDLength+1) }},
		{"source con máximo", func(r *EventRequest) { r.Source = strings.Repeat("x", MaxSourceLength+1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validEventRequest()
			tc.mutate(&req)
			if err := req.Validate(); err == nil {
				t.Fatal("esperaba un error de validación")
			}
		})
	}
}

func TestEventBatchRequestValidate(t *testing.T) {
	if err := (EventBatchRequest{Events: []EventRequest{validEventRequest()}}).Validate(); err != nil {
		t.Fatalf("no esperaba error para lote válido: %v", err)
	}
	if err := (EventBatchRequest{}).Validate(); err == nil {
		t.Fatal("esperaba error para lote vacío")
	}
}

func TestIsUUID(t *testing.T) {
	if !IsUUID("550e8400-e29b-41d4-a716-446655440000") {
		t.Fatal("esperaba reconocer un UUID v4 válido")
	}
	for _, value := range []string{"evt_123", "550e8400-e29b-41d4-a716-44665544000", "550e8400-e29b-41d4-c716-446655440000"} {
		if IsUUID(value) {
			t.Errorf("no esperaba reconocer %q como UUID", value)
		}
	}
}
