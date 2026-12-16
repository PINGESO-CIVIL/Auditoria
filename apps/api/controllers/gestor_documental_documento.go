package controllers

import (
	"context"
	"net/http"
	"time"

	"auditoria/internal/client/gestordocumental"
	"github.com/google/uuid"
)

type resumenDocumentoGestor struct {
	ID       uuid.UUID `json:"id"`
	Tipo     string    `json:"tipo"`
	Tamano   int64     `json:"tamano"`
	CreadoEn time.Time `json:"creado_en"`
}

func (c *EventController) DocumentoGestor(baseURL string) http.Handler {
	var upstream *gestordocumental.ClientWithResponses
	if baseURL = configuredExternalURL(baseURL); baseURL != "" {
		upstream, _ = gestordocumental.NewClientWithResponses(baseURL, gestordocumental.WithHTTPClient(newExternalHTTPClient()))
	}
	return c.externalEventHandler(externalEventLookup{
		metadataKey: "documento_id", services: []string{"gestor-documental"},
		unlinkedTitle: "Documento no vinculado", unlinkedDetail: "el evento no referencia un documento de Gestor Documental",
		unavailableTitle: "Gestor Documental no disponible", provider: "Gestor Documental",
		permissionDetail: "Gestor Documental requiere documentos:leer", missingTitle: "Documento no encontrado", missingDetail: "Gestor Documental no encontró el documento vinculado",
	}, upstream != nil, func(ctx context.Context, id uuid.UUID) (int, any, error) {
		response, err := upstream.ConsultarDocumentoWithResponse(ctx, id)
		if err != nil {
			return 0, nil, err
		}
		if item := response.JSON200; item != nil && item.Id == id {
			return response.StatusCode(), resumenDocumentoGestor{ID: item.Id, Tipo: item.Tipo, Tamano: item.Tamano, CreadoEn: item.CreadoEn}, nil
		}
		return response.StatusCode(), nil, nil
	})
}
