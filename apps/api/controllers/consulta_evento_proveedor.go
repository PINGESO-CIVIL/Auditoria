package controllers

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"

	"auditoria/internal/auth"
	"auditoria/internal/client"

	"github.com/google/uuid"
)

// externalEventLookup handles the HTTP aspects shared by read-only provider queries.
// Provider-specific clients and response projections remain in their controllers.
type externalEventLookup struct {
	metadataKey                   string
	services                      []string
	unlinkedTitle, unlinkedDetail string
	unavailableTitle              string
	provider                      string
	permissionDetail              string
	missingTitle, missingDetail   string
}

func newExternalHTTPClient() *http.Client {
	h := client.NewHTTPClient()
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return h
}

func (c *EventController) externalEventHandler(cfg externalEventLookup, configured bool, query func(context.Context, uuid.UUID) (int, any, error)) http.Handler {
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
		rawID, _ := event.Metadata[cfg.metadataKey].(string)
		matches := len(cfg.services) == 0
		for _, service := range cfg.services {
			if event.Service == service {
				matches = true
				break
			}
		}
		if !matches || rawID == "" {
			WriteProblem(w, r, http.StatusNotFound, cfg.unlinkedTitle, cfg.unlinkedDetail)
			return
		}
		id, err := uuid.Parse(rawID)
		if err != nil || len(rawID) != 36 {
			WriteProblem(w, r, http.StatusUnprocessableEntity, "Vínculo inválido", "metadata."+cfg.metadataKey+" debe ser un UUID")
			return
		}
		if !configured {
			WriteProblem(w, r, http.StatusServiceUnavailable, cfg.unavailableTitle, "la consulta externa no está configurada")
			return
		}
		status, result, err := query(r.Context(), id)
		if err != nil {
			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				WriteProblem(w, r, http.StatusGatewayTimeout, "Tiempo de espera agotado", cfg.provider+" no respondió a tiempo")
			} else {
				WriteProblem(w, r, http.StatusBadGateway, "Error de "+cfg.provider, "no fue posible completar la consulta externa")
			}
			return
		}
		switch status {
		case http.StatusOK:
			if result != nil {
				WriteJSON(w, http.StatusOK, result)
				return
			}
		case http.StatusUnauthorized:
			WriteProblem(w, r, http.StatusUnauthorized, "Sesión rechazada", cfg.provider+" no aceptó la sesión")
			return
		case http.StatusForbidden:
			WriteProblem(w, r, http.StatusForbidden, "Permiso insuficiente", cfg.permissionDetail)
			return
		case http.StatusNotFound:
			WriteProblem(w, r, http.StatusNotFound, cfg.missingTitle, cfg.missingDetail)
			return
		case http.StatusServiceUnavailable:
			WriteProblem(w, r, http.StatusServiceUnavailable, cfg.unavailableTitle, "intenta la consulta más tarde")
			return
		}
		WriteProblem(w, r, http.StatusBadGateway, "Error de "+cfg.provider, "el proveedor devolvió una respuesta inesperada")
	})
}

func configuredExternalURL(baseURL string) string { return strings.TrimSpace(baseURL) }
