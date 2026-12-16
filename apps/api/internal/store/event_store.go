package store

import (
	"context"
	"time"

	"auditoria/models"
)

// EventStore define el contrato de persistencia que consume la capa de negocio.
// La implementación PostgreSQL usa consultas generadas en internal/repository.
type EventStore interface {
	InsertEvent(ctx context.Context, event models.Event) error
	InsertEventsBatch(ctx context.Context, events []models.Event) error
	GetEventByID(ctx context.Context, eventID string) (*models.Event, error)
	ListEvents(ctx context.Context, filter models.EventFilter) ([]models.Event, *string, error)
	GetDashboardSummary(ctx context.Context, from, to *time.Time) (models.DashboardSummaryResponse, error)
	GetDashboardTimeline(ctx context.Context, from, to time.Time, interval, groupBy string) (models.DashboardTimelineResponse, error)
}
