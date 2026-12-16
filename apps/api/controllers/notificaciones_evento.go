package controllers

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"auditoria/internal/auth"
	"auditoria/internal/client"
	"auditoria/internal/client/notificaciones"

	"github.com/google/uuid"
)

type resumenNotificacion struct {
	ID            uuid.UUID  `json:"id"`
	Estado        string     `json:"estado"`
	FechaCreacion *time.Time `json:"fecha_creacion,omitempty"`
}

func (c *EventController) Notificacion(baseURL string) http.Handler {
	var upstream *notificaciones.ClientWithResponses
	if baseURL = strings.TrimSpace(baseURL); baseURL != "" {
		httpClient := client.NewHTTPClient()
		httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		upstream, _ = notificaciones.NewClientWithResponses(baseURL, notificaciones.WithHTTPClient(httpClient))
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
		rawID, _ := event.Metadata["notificacion_id"].(string)
		if rawID == "" {
			WriteProblem(w, r, http.StatusNotFound, "Notificación no vinculada", "el evento no referencia una notificación")
			return
		}
		notificacionID, err := uuid.Parse(rawID)
		if err != nil || len(rawID) != 36 {
			WriteProblem(w, r, http.StatusUnprocessableEntity, "Vínculo inválido", "metadata.notificacion_id debe ser un UUID")
			return
		}
		if upstream == nil {
			WriteProblem(w, r, http.StatusServiceUnavailable, "Notificaciones no disponible", "la consulta externa no está configurada")
			return
		}
		response, err := upstream.ListarNotificacionesWithResponse(r.Context(), nil)
		if err != nil {
			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				WriteProblem(w, r, http.StatusGatewayTimeout, "Tiempo de espera agotado", "Notificaciones no respondió a tiempo")
				return
			}
			WriteProblem(w, r, http.StatusBadGateway, "Error de Notificaciones", "no fue posible completar la consulta externa")
			return
		}
		switch response.StatusCode() {
		case http.StatusOK:
			if response.JSON200 != nil {
				for _, item := range *response.JSON200 {
					if uuid.UUID(item.Id) == notificacionID {
						if item.Estado == "" {
							WriteProblem(w, r, http.StatusBadGateway, "Error de Notificaciones", "el proveedor omitió el estado de la notificación")
							return
						}
						var fecha *time.Time
						if !item.FechaCreacion.IsZero() {
							fecha = &item.FechaCreacion
						}
						WriteJSON(w, http.StatusOK, resumenNotificacion{
							ID: notificacionID, Estado: string(item.Estado), FechaCreacion: fecha,
						})
						return
					}
				}
				WriteProblem(w, r, http.StatusNotFound, "Notificación no encontrada", "Notificaciones no encontró el registro vinculado")
				return
			}
		case http.StatusUnauthorized:
			WriteProblem(w, r, http.StatusUnauthorized, "Sesión rechazada", "Notificaciones no aceptó la sesión")
			return
		case http.StatusForbidden:
			WriteProblem(w, r, http.StatusForbidden, "Permiso insuficiente", "Notificaciones rechazó la consulta")
			return
		case http.StatusServiceUnavailable:
			WriteProblem(w, r, http.StatusServiceUnavailable, "Notificaciones no disponible", "intenta la consulta más tarde")
			return
		}
		WriteProblem(w, r, http.StatusBadGateway, "Error de Notificaciones", "el proveedor devolvió una respuesta inesperada")
	})
}
