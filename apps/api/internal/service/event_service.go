package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"auditoria/internal/repository"
	"auditoria/internal/store"
	"auditoria/models"
)

const (
	DefaultListLimit = 50
	MaxListLimit     = 500
	MaxBatchSize     = 1000
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

type BadRequestError struct {
	Message string
}

func (e *BadRequestError) Error() string { return e.Message }

type EventService struct {
	repo store.EventStore
	now  func() time.Time
}

func NewEventService(repo store.EventStore) *EventService {
	return &EventService{
		repo: repo,
		now:  func() time.Time { return time.Now().UTC() },
	}
}

func generatePrefixedID(prefix string) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func validateEventRequest(req models.EventRequest) error {
	if req.Timestamp.IsZero() {
		return &ValidationError{Message: "el campo 'timestamp' es obligatorio y debe tener formato ISO 8601"}
	}
	if !models.IsValidLogLevel(req.Level) {
		return &ValidationError{Message: "el campo 'level' debe ser uno de: debug, info, warn, error, fatal"}
	}
	if strings.TrimSpace(req.Service) == "" {
		return &ValidationError{Message: "el campo 'service' es obligatorio"}
	}
	if strings.TrimSpace(req.EventType) == "" {
		return &ValidationError{Message: "el campo 'event_type' es obligatorio"}
	}
	if strings.TrimSpace(req.Message) == "" {
		return &ValidationError{Message: "el campo 'message' es obligatorio"}
	}
	return nil
}

func buildEventFromRequest(req models.EventRequest, receivedAt time.Time) models.Event {
	return models.Event{
		EventID:    generatePrefixedID("evt"),
		Timestamp:  req.Timestamp.UTC(),
		Level:      req.Level,
		Service:    strings.TrimSpace(req.Service),
		EventType:  strings.TrimSpace(req.EventType),
		Message:    strings.TrimSpace(req.Message),
		RequestID:  strings.TrimSpace(req.RequestID),
		TraceID:    strings.TrimSpace(req.TraceID),
		Source:     strings.TrimSpace(req.Source),
		Metadata:   req.Metadata,
		ReceivedAt: receivedAt,
	}
}

func (s *EventService) IngestEvent(ctx context.Context, req models.EventRequest) (models.EventAcceptedResponse, error) {
	if err := validateEventRequest(req); err != nil {
		return models.EventAcceptedResponse{}, err
	}

	receivedAt := s.now()
	ev := buildEventFromRequest(req, receivedAt)
	if err := s.repo.InsertEvent(ctx, ev); err != nil {
		return models.EventAcceptedResponse{}, err
	}

	return models.EventAcceptedResponse{
		EventID:    ev.EventID,
		Status:     "accepted",
		ReceivedAt: receivedAt,
	}, nil
}

func (s *EventService) IngestEventsBatch(ctx context.Context, req models.EventBatchRequest) (models.EventBatchAcceptedResponse, error) {
	if len(req.Events) == 0 {
		return models.EventBatchAcceptedResponse{}, &ValidationError{Message: "el campo 'events' debe contener al menos un evento"}
	}
	if len(req.Events) > MaxBatchSize {
		return models.EventBatchAcceptedResponse{}, &ValidationError{Message: fmt.Sprintf("el lote supera el máximo permitido de %d eventos", MaxBatchSize)}
	}

	receivedAt := s.now()
	events := make([]models.Event, 0, len(req.Events))
	for i, item := range req.Events {
		if err := validateEventRequest(item); err != nil {
			return models.EventBatchAcceptedResponse{}, &ValidationError{Message: fmt.Sprintf("evento[%d]: %s", i, err.Error())}
		}
		events = append(events, buildEventFromRequest(item, receivedAt))
	}

	if err := s.repo.InsertEventsBatch(ctx, events); err != nil {
		return models.EventBatchAcceptedResponse{}, err
	}

	return models.EventBatchAcceptedResponse{
		BatchID:       generatePrefixedID("batch"),
		Status:        "accepted",
		AcceptedCount: len(events),
		ReceivedAt:    receivedAt,
	}, nil
}

func (s *EventService) GetEventByID(ctx context.Context, eventID string) (*models.Event, error) {
	trimmed := strings.TrimSpace(eventID)
	if trimmed == "" {
		return nil, &BadRequestError{Message: "el identificador 'eventId' es obligatorio"}
	}
	return s.repo.GetEventByID(ctx, trimmed)
}

func (s *EventService) ListEvents(ctx context.Context, filter models.EventFilter) (models.EventListResponse, error) {
	if filter.From != nil && filter.To != nil && filter.From.After(*filter.To) {
		return models.EventListResponse{}, &BadRequestError{Message: "el parámetro 'from' no puede ser posterior a 'to'"}
	}
	if filter.Level != "" && !models.IsValidLogLevel(filter.Level) {
		return models.EventListResponse{}, &BadRequestError{Message: "el parámetro 'level' debe ser uno de: debug, info, warn, error, fatal"}
	}
	if filter.Limit == 0 {
		filter.Limit = DefaultListLimit
	}
	if filter.Limit < 1 || filter.Limit > MaxListLimit {
		return models.EventListResponse{}, &BadRequestError{Message: fmt.Sprintf("el parámetro 'limit' debe estar entre 1 y %d", MaxListLimit)}
	}
	if filter.Cursor != "" {
		if _, _, err := repository.DecodeCursor(filter.Cursor); err != nil {
			return models.EventListResponse{}, &BadRequestError{Message: "el parámetro 'cursor' no es válido"}
		}
	}

	items, nextCursor, err := s.repo.ListEvents(ctx, filter)
	if err != nil {
		return models.EventListResponse{}, err
	}
	if items == nil {
		items = []models.Event{}
	}

	return models.EventListResponse{
		Data: items,
		Pagination: models.Pagination{
			Limit:      filter.Limit,
			NextCursor: nextCursor,
		},
	}, nil
}

func (s *EventService) GetDashboardSummary(ctx context.Context, from, to *time.Time) (models.DashboardSummaryResponse, error) {
	if from != nil && to != nil && from.After(*to) {
		return models.DashboardSummaryResponse{}, &BadRequestError{Message: "el parámetro 'from' no puede ser posterior a 'to'"}
	}
	return s.repo.GetDashboardSummary(ctx, from, to)
}

func (s *EventService) GetDashboardTimeline(ctx context.Context, from, to *time.Time, interval, groupBy string) (models.DashboardTimelineResponse, error) {
	if from == nil || to == nil {
		return models.DashboardTimelineResponse{}, &BadRequestError{Message: "los parámetros 'from' y 'to' son obligatorios"}
	}
	if from.After(*to) {
		return models.DashboardTimelineResponse{}, &BadRequestError{Message: "el parámetro 'from' no puede ser posterior a 'to'"}
	}
	if interval == "" {
		interval = models.IntervalHour
	}
	if !models.IsValidTimelineInterval(interval) {
		return models.DashboardTimelineResponse{}, &BadRequestError{Message: "el parámetro 'interval' debe ser: minute, five_minutes, fifteen_minutes, hour o day"}
	}
	if groupBy == "" {
		groupBy = models.GroupByNone
	}
	if !models.IsValidTimelineGroupBy(groupBy) {
		return models.DashboardTimelineResponse{}, &BadRequestError{Message: "el parámetro 'group_by' debe ser: none, level o service"}
	}

	return s.repo.GetDashboardTimeline(ctx, *from, *to, interval, groupBy)
}
