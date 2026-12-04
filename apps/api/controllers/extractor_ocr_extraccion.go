package controllers

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"auditoria/internal/auth"
	"auditoria/internal/client"
	"auditoria/internal/client/extractorocr"

	"github.com/google/uuid"
)

type resumenExtraccionOCR struct {
	ID            uuid.UUID `json:"id"`
	Estado        string    `json:"estado"`
	FechaCreacion time.Time `json:"fecha_creacion"`
}

func (c *EventController) ExtraccionOCR(baseURL string) http.Handler {
	var upstream *extractorocr.ClientWithResponses
	if baseURL = strings.TrimSpace(baseURL); baseURL != "" {
		httpClient := client.NewHTTPClient()
		httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		upstream, _ = extractorocr.NewClientWithResponses(baseURL, extractorocr.WithHTTPClient(httpClient))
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
		rawID, _ := event.Metadata["extraccion_id"].(string)
		if event.Service != "extractor-ocr" || rawID == "" {
			WriteProblem(w, r, http.StatusNotFound, "Extracción no vinculada", "el evento no referencia una extracción de Extractor OCR")
			return
		}
		extraccionID, err := uuid.Parse(rawID)
		if err != nil || len(rawID) != 36 {
			WriteProblem(w, r, http.StatusUnprocessableEntity, "Vínculo inválido", "metadata.extraccion_id debe ser un UUID")
			return
		}
		if upstream == nil {
			WriteProblem(w, r, http.StatusServiceUnavailable, "Extractor OCR no disponible", "la consulta externa no está configurada")
			return
		}
		response, err := upstream.GetApiV1ExtraccionesIdWithResponse(r.Context(), extraccionID)
		if err != nil {
			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				WriteProblem(w, r, http.StatusGatewayTimeout, "Tiempo de espera agotado", "Extractor OCR no respondió a tiempo")
				return
			}
			WriteProblem(w, r, http.StatusBadGateway, "Error de Extractor OCR", "no fue posible completar la consulta externa")
			return
		}
		switch response.StatusCode() {
		case http.StatusOK:
			if extraccion := response.JSON200; extraccion != nil && extraccion.Id == extraccionID {
				WriteJSON(w, http.StatusOK, resumenExtraccionOCR{
					ID: extraccion.Id, Estado: string(extraccion.Estado), FechaCreacion: extraccion.FechaCreacion,
				})
				return
			}
		case http.StatusUnauthorized:
			WriteProblem(w, r, http.StatusUnauthorized, "Sesión rechazada", "Extractor OCR no aceptó la sesión")
			return
		case http.StatusForbidden:
			WriteProblem(w, r, http.StatusForbidden, "Permiso insuficiente", "Extractor OCR requiere extracciones:leer")
			return
		case http.StatusNotFound:
			WriteProblem(w, r, http.StatusNotFound, "Extracción no encontrada", "Extractor OCR no encontró la extracción vinculada")
			return
		case http.StatusServiceUnavailable:
			WriteProblem(w, r, http.StatusServiceUnavailable, "Extractor OCR no disponible", "intenta la consulta más tarde")
			return
		}
		WriteProblem(w, r, http.StatusBadGateway, "Error de Extractor OCR", "el proveedor devolvió una respuesta inesperada")
	})
}
