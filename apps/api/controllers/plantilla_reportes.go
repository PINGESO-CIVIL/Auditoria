package controllers

import (
	"errors"
	"net"
	"net/http"
	"strings"

	"auditoria/internal/auth"
	"auditoria/internal/client"
	"auditoria/internal/client/plantillas"

	"github.com/google/uuid"
)

type resumenPlantillaReportes struct {
	ID      uuid.UUID `json:"id"`
	Nombre  string    `json:"nombre"`
	Version int       `json:"version_actual"`
	Activa  bool      `json:"activo"`
}

func (c *EventController) PlantillaReportes(baseURL string) http.Handler {
	var upstream *plantillas.ClientWithResponses
	if baseURL = strings.TrimSpace(baseURL); baseURL != "" {
		httpClient := client.NewHTTPClient()
		httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		upstream, _ = plantillas.NewClientWithResponses(baseURL, plantillas.WithHTTPClient(httpClient))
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
		rawID, _ := event.Metadata["plantilla_id"].(string)
		if (event.Service != "ms-reportes" && event.Service != "reportes" && event.Service != "plantilla-reporte") || rawID == "" {
			WriteProblem(w, r, http.StatusNotFound, "Plantilla no vinculada", "el evento no referencia una plantilla de Reportes")
			return
		}
		plantillaID, err := uuid.Parse(rawID)
		if err != nil || len(rawID) != 36 {
			WriteProblem(w, r, http.StatusUnprocessableEntity, "Vínculo inválido", "metadata.plantilla_id debe ser un UUID")
			return
		}
		if upstream == nil {
			WriteProblem(w, r, http.StatusServiceUnavailable, "Plantillas no disponible", "la consulta externa no está configurada")
			return
		}
		response, err := upstream.ObtenerPlantillaWithResponse(r.Context(), plantillas.ID(plantillaID))
		if err != nil {
			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				WriteProblem(w, r, http.StatusGatewayTimeout, "Tiempo de espera agotado", "Plantillas no respondió a tiempo")
				return
			}
			WriteProblem(w, r, http.StatusBadGateway, "Error de Plantillas", "no fue posible completar la consulta externa")
			return
		}
		switch response.StatusCode() {
		case http.StatusOK:
			if plantilla := response.JSON200; plantilla != nil && uuid.UUID(plantilla.Id) == plantillaID {
				WriteJSON(w, http.StatusOK, resumenPlantillaReportes{
					ID: uuid.UUID(plantilla.Id), Nombre: string(plantilla.Nombre),
					Version: int(plantilla.VersionActual), Activa: plantilla.Activo,
				})
				return
			}
		case http.StatusUnauthorized:
			WriteProblem(w, r, http.StatusUnauthorized, "Sesión rechazada", "Plantillas no aceptó la sesión")
			return
		case http.StatusForbidden:
			WriteProblem(w, r, http.StatusForbidden, "Permiso insuficiente", "Plantillas requiere plantillas:leer")
			return
		case http.StatusNotFound:
			WriteProblem(w, r, http.StatusNotFound, "Plantilla no encontrada", "Plantillas no encontró la plantilla vinculada")
			return
		case http.StatusServiceUnavailable:
			WriteProblem(w, r, http.StatusServiceUnavailable, "Plantillas no disponible", "intenta la consulta más tarde")
			return
		}
		WriteProblem(w, r, http.StatusBadGateway, "Error de Plantillas", "el proveedor devolvió una respuesta inesperada")
	})
}
