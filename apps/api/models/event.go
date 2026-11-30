package models

import "time"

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

// IsValidLogLevel verifica si el nivel de severidad pertenece al contrato OpenAPI.
func IsValidLogLevel(level string) bool {
	switch level {
	case LevelDebug, LevelInfo, LevelWarn, LevelError, LevelFatal:
		return true
	default:
		return false
	}
}

// IsValidTimelineInterval verifica si el intervalo de agrupación es válido.
func IsValidTimelineInterval(interval string) bool {
	switch interval {
	case IntervalMinute, IntervalFiveMinutes, IntervalFifteenMinutes, IntervalHour, IntervalDay:
		return true
	default:
		return false
	}
}

// IsValidTimelineGroupBy verifica si el criterio de agrupación es válido.
func IsValidTimelineGroupBy(groupBy string) bool {
	switch groupBy {
	case GroupByNone, GroupByLevel, GroupByService:
		return true
	default:
		return false
	}
}

type EventRequest struct {
	Timestamp time.Time      `json:"timestamp"`
	Level     string         `json:"level"`
	Service   string         `json:"service"`
	EventType string         `json:"event_type"`
	Message   string         `json:"message"`
	RequestID string         `json:"request_id,omitempty"`
	TraceID   string         `json:"trace_id,omitempty"`
	Source    string         `json:"source,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

type Event struct {
	EventID    string         `json:"event_id"`
	Timestamp  time.Time      `json:"timestamp"`
	Level      string         `json:"level"`
	Service    string         `json:"service"`
	EventType  string         `json:"event_type"`
	Message    string         `json:"message"`
	RequestID  string         `json:"request_id,omitempty"`
	TraceID    string         `json:"trace_id,omitempty"`
	Source     string         `json:"source,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	ReceivedAt time.Time      `json:"received_at"`
}

type EventBatchRequest struct {
	Events []EventRequest `json:"events"`
}

type EventAcceptedResponse struct {
	EventID    string    `json:"event_id"`
	Status     string    `json:"status"`
	ReceivedAt time.Time `json:"received_at"`
}

type EventBatchAcceptedResponse struct {
	BatchID       string    `json:"batch_id"`
	Status        string    `json:"status"`
	AcceptedCount int       `json:"accepted_count"`
	ReceivedAt    time.Time `json:"received_at"`
}

type EventFilter struct {
	From      *time.Time
	To        *time.Time
	Level     string
	Service   string
	EventType string
	RequestID string
	Limit     int
	Cursor    string
}

type Pagination struct {
	Limit      int     `json:"limit"`
	NextCursor *string `json:"next_cursor"`
}

type EventListResponse struct {
	Data       []Event    `json:"data"`
	Pagination Pagination `json:"pagination"`
}

type CountByKey struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

type DashboardPeriod struct {
	From *time.Time `json:"from"`
	To   *time.Time `json:"to"`
}

type DashboardSummaryResponse struct {
	GeneratedAt time.Time       `json:"generated_at"`
	Period      DashboardPeriod `json:"period"`
	TotalEvents int             `json:"total_events"`
	ByLevel     []CountByKey    `json:"by_level"`
	ByService   []CountByKey    `json:"by_service"`
}

type TimelinePoint struct {
	Timestamp time.Time `json:"timestamp"`
	Count     int       `json:"count"`
}

type TimeSeries struct {
	Group  string          `json:"group"`
	Points []TimelinePoint `json:"points"`
}

type DashboardTimelineResponse struct {
	Period   DashboardPeriod `json:"period"`
	Interval string          `json:"interval"`
	GroupBy  string          `json:"group_by"`
	Series   []TimeSeries    `json:"series"`
}

// ProblemDetails implementa el formato estándar RFC 9457 (application/problem+json).
type ProblemDetails struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail,omitempty"`
	Instance string `json:"instance,omitempty"`
}
