package controllers

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"auditoria/internal/auth"
	"auditoria/internal/client"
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
	if baseURL = strings.TrimSpace(baseURL); baseURL != "" {
		httpClient := client.NewHTTPClient()
		httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		upstream, _ = booking.NewClientWithResponses(baseURL, booking.WithHTTPClient(httpClient))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth.ActorSubject(r.Context()) == "" {
			WriteProblem(w, r, http.StatusUnauthorized, "Sesión requerida", "se requiere un JWT válido")
			return
		}
		event, err := c.service.GetEventByID(r.Context(), r.PathValue("id"))
		if err != nil {
			c.handleServiceError(w, r, err)
			return
		}
		rawID, _ := event.Metadata["reserva_id"].(string)
		if (event.Service != "bookingms" && event.Service != "booking") || rawID == "" {
			WriteProblem(w, r, http.StatusNotFound, "Reserva no vinculada", "el evento no referencia una reserva de Booking")
			return
		}
		reservaID, err := uuid.Parse(rawID)
		if err != nil || len(rawID) != 36 {
			WriteProblem(w, r, http.StatusUnprocessableEntity, "Vínculo inválido", "metadata.reserva_id debe ser un UUID")
			return
		}
		if upstream == nil {
			WriteProblem(w, r, http.StatusServiceUnavailable, "Booking no disponible", "la consulta externa no está configurada")
			return
		}
		response, err := upstream.GetReservationWithResponse(r.Context(), booking.ReservationId(reservaID), nil)
		if err != nil {
			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				WriteProblem(w, r, http.StatusGatewayTimeout, "Tiempo de espera agotado", "Booking no respondió a tiempo")
				return
			}
			WriteProblem(w, r, http.StatusBadGateway, "Error de Booking", "no fue posible completar la consulta externa")
			return
		}
		switch response.StatusCode() {
		case http.StatusOK:
			if reserva := response.JSON200; reserva != nil && uuid.UUID(reserva.Id) == reservaID {
				WriteJSON(w, http.StatusOK, resumenReservaBooking{
					ID: uuid.UUID(reserva.Id), RecursoID: uuid.UUID(reserva.ResourceId),
					Inicio: time.Time(reserva.StartAt), Termino: time.Time(reserva.EndAt),
					Estado: string(reserva.Status), Version: reserva.Version,
				})
				return
			}
		case http.StatusUnauthorized:
			WriteProblem(w, r, http.StatusUnauthorized, "Sesión rechazada", "Booking no aceptó la sesión")
			return
		case http.StatusForbidden:
			WriteProblem(w, r, http.StatusForbidden, "Permiso insuficiente", "Booking requiere reservas:leer")
			return
		case http.StatusNotFound:
			WriteProblem(w, r, http.StatusNotFound, "Reserva no encontrada", "Booking no encontró una reserva accesible para el usuario")
			return
		case http.StatusServiceUnavailable:
			WriteProblem(w, r, http.StatusServiceUnavailable, "Booking no disponible", "intenta la consulta más tarde")
			return
		}
		WriteProblem(w, r, http.StatusBadGateway, "Error de Booking", "el proveedor devolvió una respuesta inesperada")
	})
}
