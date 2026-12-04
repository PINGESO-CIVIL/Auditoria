package controllers

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"auditoria/internal/auth"
	"auditoria/internal/client"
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
	if baseURL = strings.TrimSpace(baseURL); baseURL != "" {
		httpClient := client.NewHTTPClient()
		httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		upstream, _ = gestordocumental.NewClientWithResponses(baseURL, gestordocumental.WithHTTPClient(httpClient))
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
		rawID, _ := event.Metadata["documento_id"].(string)
		if event.Service != "gestor-documental" || rawID == "" {
			WriteProblem(w, r, http.StatusNotFound, "Documento no vinculado", "el evento no referencia un documento de Gestor Documental")
			return
		}
		documentoID, err := uuid.Parse(rawID)
		if err != nil || len(rawID) != 36 {
			WriteProblem(w, r, http.StatusUnprocessableEntity, "Vínculo inválido", "metadata.documento_id debe ser un UUID")
			return
		}
		if upstream == nil {
			WriteProblem(w, r, http.StatusServiceUnavailable, "Gestor Documental no disponible", "la consulta externa no está configurada")
			return
		}
		response, err := upstream.ConsultarDocumentoWithResponse(r.Context(), documentoID)
		if err != nil {
			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				WriteProblem(w, r, http.StatusGatewayTimeout, "Tiempo de espera agotado", "Gestor Documental no respondió a tiempo")
				return
			}
			WriteProblem(w, r, http.StatusBadGateway, "Error de Gestor Documental", "no fue posible completar la consulta externa")
			return
		}
		switch response.StatusCode() {
		case http.StatusOK:
			if documento := response.JSON200; documento != nil && documento.Id == documentoID {
				WriteJSON(w, http.StatusOK, resumenDocumentoGestor{
					ID: documento.Id, Tipo: documento.Tipo, Tamano: documento.Tamano, CreadoEn: documento.CreadoEn,
				})
				return
			}
		case http.StatusUnauthorized:
			WriteProblem(w, r, http.StatusUnauthorized, "Sesión rechazada", "Gestor Documental no aceptó la sesión")
			return
		case http.StatusForbidden:
			WriteProblem(w, r, http.StatusForbidden, "Permiso insuficiente", "Gestor Documental requiere documentos:leer")
			return
		case http.StatusNotFound:
			WriteProblem(w, r, http.StatusNotFound, "Documento no encontrado", "Gestor Documental no encontró el documento vinculado")
			return
		case http.StatusServiceUnavailable:
			WriteProblem(w, r, http.StatusServiceUnavailable, "Gestor Documental no disponible", "intenta la consulta más tarde")
			return
		}
		WriteProblem(w, r, http.StatusBadGateway, "Error de Gestor Documental", "el proveedor devolvió una respuesta inesperada")
	})
}
