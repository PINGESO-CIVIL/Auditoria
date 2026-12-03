package models

import (
	"time"

	contract "auditoria/internal/api"
)

const (
	LevelDebug = contract.LevelDebug
	LevelInfo  = contract.LevelInfo
	LevelWarn  = contract.LevelWarn
	LevelError = contract.LevelError
	LevelFatal = contract.LevelFatal
)

const (
	IntervalMinute         = contract.IntervalMinute
	IntervalFiveMinutes    = contract.IntervalFiveMinutes
	IntervalFifteenMinutes = contract.IntervalFifteenMinutes
	IntervalHour           = contract.IntervalHour
	IntervalDay            = contract.IntervalDay
)

const (
	GroupByNone    = contract.GroupByNone
	GroupByLevel   = contract.GroupByLevel
	GroupByService = contract.GroupByService
)

const (
	MaxServiceLength   = contract.MaxServiceLength
	MaxEventTypeLength = contract.MaxEventTypeLength
	MaxRequestIDLength = contract.MaxRequestIDLength
	MaxCursorLength    = contract.MaxCursorLength
)

func IsValidLogLevel(level string) bool { return contract.IsValidLogLevel(level) }

func IsValidTimelineInterval(interval string) bool {
	return contract.IsValidTimelineInterval(interval)
}

func IsValidTimelineGroupBy(groupBy string) bool {
	return contract.IsValidTimelineGroupBy(groupBy)
}

func IsUUID(value string) bool { return contract.IsUUID(value) }

func ValidateOptionalText(name, value string, max int) error {
	return contract.ValidateOptionalText(name, value, max)
}

type EventRequest = contract.EventRequest
type Event = contract.Event
type EventBatchRequest = contract.EventBatchRequest
type EventAcceptedResponse = contract.EventAcceptedResponse
type EventBatchAcceptedResponse = contract.EventBatchAcceptedResponse
type Pagination = contract.Pagination
type EventListResponse = contract.EventListResponse
type CountByKey = contract.CountByKey
type DashboardPeriod = contract.DashboardPeriod
type DashboardSummaryResponse = contract.DashboardSummaryResponse
type TimelinePoint = contract.TimelinePoint
type TimeSeries = contract.TimeSeries
type DashboardTimelineResponse = contract.DashboardTimelineResponse
type ProblemDetails = contract.ProblemDetails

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
