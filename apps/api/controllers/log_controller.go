package controllers

import (
	"net/http"
	"strings"

	"auditoria/models"
)

// GetLogsPrueba conserva la respuesta de las rutas obsoletas con eventos persistidos.
func (c *EventController) GetLogsPrueba(w http.ResponseWriter, r *http.Request) {
	SetCORS(w)
	response, err := c.service.ListEvents(r.Context(), models.EventFilter{Limit: 100})
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}
	logs := make([]models.LogPrueba, 0, len(response.Data))
	for _, event := range response.Data {
		logs = append(logs, models.LogPrueba{
			ID: event.EventID, Fecha: event.Timestamp, Nivel: strings.ToUpper(event.Level),
			Servicio: event.Service, Mensaje: event.Message, EsPrueba: false,
		})
	}
	WriteJSON(w, http.StatusOK, logs)
}
