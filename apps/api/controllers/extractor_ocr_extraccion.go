package controllers

import (
	"context"
	"net/http"
	"time"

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
	if baseURL = configuredExternalURL(baseURL); baseURL != "" {
		upstream, _ = extractorocr.NewClientWithResponses(baseURL, extractorocr.WithHTTPClient(newExternalHTTPClient()))
	}
	return c.externalEventHandler(externalEventLookup{
		metadataKey: "extraccion_id", services: []string{"extractor-ocr"},
		unlinkedTitle: "Extracción no vinculada", unlinkedDetail: "el evento no referencia una extracción de Extractor OCR",
		unavailableTitle: "Extractor OCR no disponible", provider: "Extractor OCR",
		permissionDetail: "Extractor OCR requiere extracciones:leer", missingTitle: "Extracción no encontrada", missingDetail: "Extractor OCR no encontró la extracción vinculada",
	}, upstream != nil, func(ctx context.Context, id uuid.UUID) (int, any, error) {
		response, err := upstream.ObtenerExtraccionWithResponse(ctx, id)
		if err != nil {
			return 0, nil, err
		}
		if item := response.JSON200; item != nil && item.Id == id {
			return response.StatusCode(), resumenExtraccionOCR{ID: item.Id, Estado: string(item.Estado), FechaCreacion: item.FechaCreacion}, nil
		}
		return response.StatusCode(), nil, nil
	})
}
