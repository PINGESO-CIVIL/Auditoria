package controllers

import (
	"context"
	"net/http"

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
	if baseURL = configuredExternalURL(baseURL); baseURL != "" {
		upstream, _ = plantillas.NewClientWithResponses(baseURL, plantillas.WithHTTPClient(newExternalHTTPClient()))
	}
	return c.externalEventHandler(externalEventLookup{
		metadataKey: "plantilla_id", services: []string{"ms-reportes", "reportes", "plantilla-reporte"},
		unlinkedTitle: "Plantilla no vinculada", unlinkedDetail: "el evento no referencia una plantilla de Reportes",
		unavailableTitle: "Plantillas no disponible", provider: "Plantillas",
		permissionDetail: "Plantillas requiere plantillas:leer", missingTitle: "Plantilla no encontrada", missingDetail: "Plantillas no encontró la plantilla vinculada",
	}, upstream != nil, func(ctx context.Context, id uuid.UUID) (int, any, error) {
		response, err := upstream.ObtenerPlantillaWithResponse(ctx, plantillas.ID(id))
		if err != nil {
			return 0, nil, err
		}
		if item := response.JSON200; item != nil && uuid.UUID(item.Id) == id {
			return response.StatusCode(), resumenPlantillaReportes{ID: uuid.UUID(item.Id), Nombre: string(item.Nombre), Version: int(item.VersionActual), Activa: item.Activo}, nil
		}
		return response.StatusCode(), nil, nil
	})
}
