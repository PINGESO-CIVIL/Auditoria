package controllers

import (
	"context"
	"net/http"
	"time"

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
	if baseURL = configuredExternalURL(baseURL); baseURL != "" {
		upstream, _ = gestordeinfo.NewClientWithResponses(baseURL, gestordeinfo.WithHTTPClient(newExternalHTTPClient()))
	}
	return c.externalEventHandler(externalEventLookup{
		metadataKey: "lote_id", services: []string{"gestor-de-info"},
		unlinkedTitle: "Lote no vinculado", unlinkedDetail: "el evento no referencia un lote de Gestor de Información",
		unavailableTitle: "Gestor de Información no disponible", provider: "Gestor de Información",
		permissionDetail: "Gestor de Información requiere lotes:leer", missingTitle: "Lote no encontrado", missingDetail: "Gestor de Información no encontró el lote vinculado",
	}, upstream != nil, func(ctx context.Context, id uuid.UUID) (int, any, error) {
		response, err := upstream.GetLoteWithResponse(ctx, id)
		if err != nil {
			return 0, nil, err
		}
		if item := response.JSON200; item != nil && item.Id == id {
			return response.StatusCode(), resumenLoteGestor{ID: item.Id, CreadoEn: item.CreadoEn, Recibidos: item.Recibidos, Aceptados: item.Aceptados, Rechazados: item.Rechazados}, nil
		}
		return response.StatusCode(), nil, nil
	})
}
