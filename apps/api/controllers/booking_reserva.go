package controllers

import (
	"context"
	"net/http"
	"time"

	"auditoria/internal/client/booking"
	"github.com/google/uuid"
)

type resumenReservaBooking struct {
	ID        uuid.UUID `json:"id"`
	RecursoID uuid.UUID `json:"recurso_id"`
	Inicio    time.Time `json:"inicio"`
	Termino   time.Time `json:"termino"`
	Estado    string    `json:"estado"`
	Version   int64     `json:"version"`
}

func (c *EventController) ReservaBooking(baseURL string) http.Handler {
	var upstream *booking.ClientWithResponses
	if baseURL = configuredExternalURL(baseURL); baseURL != "" {
		upstream, _ = booking.NewClientWithResponses(baseURL, booking.WithHTTPClient(newExternalHTTPClient()))
	}
	return c.externalEventHandler(externalEventLookup{
		metadataKey: "reserva_id", services: []string{"bookingms", "booking"},
		unlinkedTitle: "Reserva no vinculada", unlinkedDetail: "el evento no referencia una reserva de Booking",
		unavailableTitle: "Booking no disponible", provider: "Booking",
		permissionDetail: "Booking requiere reservas:leer", missingTitle: "Reserva no encontrada", missingDetail: "Booking no encontró una reserva accesible para el usuario",
	}, upstream != nil, func(ctx context.Context, id uuid.UUID) (int, any, error) {
		response, err := upstream.GetReservationWithResponse(ctx, booking.ReservationId(id), nil)
		if err != nil {
			return 0, nil, err
		}
		if item := response.JSON200; item != nil && uuid.UUID(item.Id) == id {
			return response.StatusCode(), resumenReservaBooking{ID: uuid.UUID(item.Id), RecursoID: uuid.UUID(item.ResourceId), Inicio: time.Time(item.StartAt), Termino: time.Time(item.EndAt), Estado: string(item.Status), Version: item.Version}, nil
		}
		return response.StatusCode(), nil, nil
	})
}
