package api

import (
	"fmt"
	"strings"
	"time"
)

const (
	LevelDebug = "debug"
	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"
	LevelFatal = "fatal"
)

const (
	IntervalMinute         = "minute"
	IntervalFiveMinutes    = "five_minutes"
	IntervalFifteenMinutes = "fifteen_minutes"
	IntervalHour           = "hour"
	IntervalDay            = "day"
)

const (
	GroupByNone    = "none"
	GroupByLevel   = "level"
	GroupByService = "service"
)

const (
	MaxServiceLength   = 128
	MaxEventTypeLength = 128
	MaxMessageLength   = 2048
	MaxRequestIDLength = 128
	MaxTraceIDLength   = 128
	MaxSourceLength    = 128
	MaxCursorLength    = 512
)

func IsValidLogLevel(level string) bool {
	switch level {
	case LevelDebug, LevelInfo, LevelWarn, LevelError, LevelFatal:
		return true
	default:
		return false
	}
}

func IsValidTimelineInterval(interval string) bool {
	switch interval {
	case IntervalMinute, IntervalFiveMinutes, IntervalFifteenMinutes, IntervalHour, IntervalDay:
		return true
	default:
		return false
	}
}

func IsValidTimelineGroupBy(groupBy string) bool {
	switch groupBy {
	case GroupByNone, GroupByLevel, GroupByService:
		return true
	default:
		return false
	}
}

func IsUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i := 0; i < len(value); i++ {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if value[i] != '-' {
				return false
			}
			continue
		}
		if !isHexDigit(value[i]) {
			return false
		}
	}
	return strings.ContainsRune("12345678", rune(value[14])) && strings.ContainsRune("89abAB", rune(value[19]))
}

func isHexDigit(value byte) bool {
	return value >= '0' && value <= '9' || value >= 'a' && value <= 'f' || value >= 'A' && value <= 'F'
}

// EventRequest es el contrato de entrada para registrar un evento de auditoría.
// Los tags validate y example documentan las reglas que debe aplicar el transporte.
type EventRequest struct {
	Timestamp time.Time      `json:"timestamp" validate:"required" example:"2026-10-30T14:30:00Z"`
	Level     string         `json:"level" validate:"required,oneof=debug info warn error fatal" example:"info"`
	Service   string         `json:"service" validate:"required,min=1,max=128" example:"servicio-autenticacion"`
	EventType string         `json:"event_type" validate:"required,min=1,max=128" example:"user_login"`
	Message   string         `json:"message" validate:"required,min=1,max=2048" example:"Inicio de sesion exitoso"`
	RequestID string         `json:"request_id,omitempty" validate:"omitempty,max=128" example:"req_8f31a2"`
	TraceID   string         `json:"trace_id,omitempty" validate:"omitempty,max=128" example:"trace_31c9bd"`
	Source    string         `json:"source,omitempty" validate:"omitempty,max=128" example:"auth-controller"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

func (r EventRequest) Validate() error {
	if r.Timestamp.IsZero() {
		return fmt.Errorf("el campo 'timestamp' es obligatorio y debe tener formato ISO 8601")
	}
	if !IsValidLogLevel(r.Level) {
		return fmt.Errorf("el campo 'level' debe ser uno de: debug, info, warn, error, fatal")
	}
	if err := validateText("service", r.Service, MaxServiceLength, true); err != nil {
		return err
	}
	if err := validateText("event_type", r.EventType, MaxEventTypeLength, true); err != nil {
		return err
	}
	if err := validateText("message", r.Message, MaxMessageLength, true); err != nil {
		return err
	}
	if err := validateText("request_id", r.RequestID, MaxRequestIDLength, false); err != nil {
		return err
	}
	if err := validateText("trace_id", r.TraceID, MaxTraceIDLength, false); err != nil {
		return err
	}
	return validateText("source", r.Source, MaxSourceLength, false)
}

func validateText(name, value string, max int, required bool) error {
	trimmed := strings.TrimSpace(value)
	if required && trimmed == "" {
		return fmt.Errorf("el campo '%s' es obligatorio", name)
	}
	if len([]rune(trimmed)) > max {
		return fmt.Errorf("el campo '%s' no puede superar los %d caracteres", name, max)
	}
	return nil
}

func ValidateOptionalText(name, value string, max int) error {
	return validateText(name, value, max, false)
}

type Event struct {
	EventID      string         `json:"event_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	Timestamp    time.Time      `json:"timestamp" example:"2026-10-30T14:30:00Z"`
	Level        string         `json:"level" example:"info"`
	Service      string         `json:"service" example:"servicio-autenticacion"`
	EventType    string         `json:"event_type" example:"user_login"`
	Message      string         `json:"message" example:"Inicio de sesion exitoso"`
	RequestID    string         `json:"request_id,omitempty" example:"req_8f31a2"`
	TraceID      string         `json:"trace_id,omitempty" example:"trace_31c9bd"`
	Source       string         `json:"source,omitempty" example:"auth-controller"`
	ActorSubject string         `json:"-"`
	Metadata     map[string]any `json:"metadata,omitempty"`
	ReceivedAt   time.Time      `json:"received_at" example:"2026-10-30T14:30:02Z"`
}

type EventBatchRequest struct {
	Events []EventRequest `json:"events" validate:"required,min=1,max=1000,dive" example:"[{\"timestamp\":\"2026-10-30T14:30:00Z\",\"level\":\"info\",\"service\":\"api\",\"event_type\":\"login\",\"message\":\"ok\"}]"`
}

func (r EventBatchRequest) Validate() error {
	if len(r.Events) == 0 {
		return fmt.Errorf("el campo 'events' debe contener al menos un evento")
	}
	if len(r.Events) > 1000 {
		return fmt.Errorf("el lote supera el máximo permitido de 1000 eventos")
	}
	for i, event := range r.Events {
		if err := event.Validate(); err != nil {
			return fmt.Errorf("evento[%d]: %w", i, err)
		}
	}
	return nil
}

type EventAcceptedResponse struct {
	EventID    string    `json:"event_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	Status     string    `json:"status" example:"accepted"`
	ReceivedAt time.Time `json:"received_at" example:"2026-10-30T14:30:02Z"`
}

type EventBatchAcceptedResponse struct {
	BatchID       string    `json:"batch_id" example:"550e8400-e29b-41d4-a716-446655440001"`
	Status        string    `json:"status" example:"accepted"`
	AcceptedCount int       `json:"accepted_count" example:"1"`
	ReceivedAt    time.Time `json:"received_at" example:"2026-10-30T14:30:02Z"`
}

type Pagination struct {
	Limit      int     `json:"limit" example:"50"`
	NextCursor *string `json:"next_cursor,omitempty" example:"next_page_cursor"`
}

type EventListResponse struct {
	Data       []Event    `json:"data"`
	Pagination Pagination `json:"pagination"`
}

type CountByKey struct {
	Key   string `json:"key" example:"info"`
	Count int    `json:"count" example:"10"`
}

type DashboardPeriod struct {
	From *time.Time `json:"from" example:"2026-10-30T00:00:00Z"`
	To   *time.Time `json:"to" example:"2026-10-30T23:59:59Z"`
}

type DashboardSummaryResponse struct {
	GeneratedAt time.Time       `json:"generated_at" example:"2026-10-30T14:35:00Z"`
	Period      DashboardPeriod `json:"period"`
	TotalEvents int             `json:"total_events" example:"10"`
	ByLevel     []CountByKey    `json:"by_level"`
	ByService   []CountByKey    `json:"by_service"`
}

type TimelinePoint struct {
	Timestamp time.Time `json:"timestamp" example:"2026-10-30T14:00:00Z"`
	Count     int       `json:"count" example:"10"`
}

type TimeSeries struct {
	Group  string          `json:"group" example:"info"`
	Points []TimelinePoint `json:"points"`
}

type DashboardTimelineResponse struct {
	Period   DashboardPeriod `json:"period"`
	Interval string          `json:"interval" example:"hour"`
	GroupBy  string          `json:"group_by" example:"level"`
	Series   []TimeSeries    `json:"series"`
}

type ProblemDetails struct {
	Type     string `json:"type" example:"about:blank"`
	Title    string `json:"title" example:"Solicitud inválida"`
	Status   int    `json:"status" example:"400"`
	Detail   string `json:"detail,omitempty" example:"El cuerpo no es válido"`
	Instance string `json:"instance,omitempty" example:"/api/v1/eventos"`
}
