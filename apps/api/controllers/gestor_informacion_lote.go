package controllers

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"auditoria/internal/auth"
	"auditoria/internal/client"
	"auditoria/internal/client/gestordeinfo"

	"github.com/google/uuid"
)

type resumenLoteGestor struct {
	ID         uuid.UUID `json:"id"`
	CreadoEn   time.Time `json:"creado_en"`
	Recibidos  int64     `json:"recibidos"`
	Aceptados  int64     `json:"aceptados"`
	Rechazados int64     `json:"rechazados"`
}

func (c *EventController) LoteGestorInformacion(baseURL string) http.Handler {
	var upstream *gestordeinfo.ClientWithResponses
	if baseURL = strings.TrimSpace(baseURL); baseURL != "" {
		httpClient := client.NewHTTPClient()
		httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		upstream, _ = gestordeinfo.NewClientWithResponses(baseURL, gestordeinfo.WithHTTPClient(httpClient))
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
		rawID, _ := event.Metadata["lote_id"].(string)
		if event.Service != "gestor-de-info" || rawID == "" {
			WriteProblem(w, r, http.StatusNotFound, "Lote no vinculado", "el evento no referencia un lote de Gestor de Información")
			return
		}
		loteID, err := uuid.Parse(rawID)
		if err != nil || len(rawID) != 36 {
			WriteProblem(w, r, http.StatusUnprocessableEntity, "Vínculo inválido", "metadata.lote_id debe ser un UUID")
			return
		}
		if upstream == nil {
			WriteProblem(w, r, http.StatusServiceUnavailable, "Gestor de Información no disponible", "la consulta externa no está configurada")
			return
		}
		response, err := upstream.GetLoteWithResponse(r.Context(), loteID)
		if err != nil {
			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				WriteProblem(w, r, http.StatusGatewayTimeout, "Tiempo de espera agotado", "Gestor de Información no respondió a tiempo")
				return
			}
			WriteProblem(w, r, http.StatusBadGateway, "Error de Gestor de Información", "no fue posible completar la consulta externa")
			return
		}
		switch response.StatusCode() {
		case http.StatusOK:
			if lote := response.JSON200; lote != nil && lote.Id == loteID {
				WriteJSON(w, http.StatusOK, resumenLoteGestor{
					ID: lote.Id, CreadoEn: lote.CreadoEn, Recibidos: lote.Recibidos,
					Aceptados: lote.Aceptados, Rechazados: lote.Rechazados,
				})
				return
			}
		case http.StatusUnauthorized:
			WriteProblem(w, r, http.StatusUnauthorized, "Sesión rechazada", "Gestor de Información no aceptó la sesión")
			return
		case http.StatusForbidden:
			WriteProblem(w, r, http.StatusForbidden, "Permiso insuficiente", "Gestor de Información requiere lotes:leer")
			return
		case http.StatusNotFound:
			WriteProblem(w, r, http.StatusNotFound, "Lote no encontrado", "Gestor de Información no encontró el lote vinculado")
			return
		case http.StatusServiceUnavailable:
			WriteProblem(w, r, http.StatusServiceUnavailable, "Gestor de Información no disponible", "intenta la consulta más tarde")
			return
		}
		WriteProblem(w, r, http.StatusBadGateway, "Error de Gestor de Información", "el proveedor devolvió una respuesta inesperada")
	})
}
