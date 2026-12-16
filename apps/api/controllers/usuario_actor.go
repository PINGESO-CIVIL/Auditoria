package controllers

import (
	"errors"
	"net"
	"net/http"
	"strings"

	"auditoria/internal/auth"
	"auditoria/internal/client"
	"auditoria/internal/client/usuariosroles"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

type resumenActorEvento struct {
	ID     uuid.UUID `json:"id"`
	Correo string    `json:"correo"`
	Estado string    `json:"estado"`
}

func (c *EventController) ActorUsuario(baseURL string) http.Handler {
	var upstream *usuariosroles.ClientWithResponses
	if baseURL = strings.TrimSpace(baseURL); baseURL != "" {
		httpClient := client.NewHTTPClient()
		httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		upstream, _ = usuariosroles.NewClientWithResponses(baseURL, usuariosroles.WithHTTPClient(httpClient))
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
		if event.ActorSubject == "" {
			WriteProblem(w, r, http.StatusNotFound, "Actor no disponible", "el evento no tiene un actor autenticado asociado")
			return
		}
		actorID, err := uuid.Parse(event.ActorSubject)
		if err != nil || len(event.ActorSubject) != 36 {
			WriteProblem(w, r, http.StatusUnprocessableEntity, "Vínculo inválido", "el subject del actor no es un UUID")
			return
		}
		if upstream == nil {
			WriteProblem(w, r, http.StatusServiceUnavailable, "Usuarios y Roles no disponible", "la consulta externa no está configurada")
			return
		}
		response, err := upstream.ObtenerUsuarioWithResponse(r.Context(), openapi_types.UUID(actorID))
		if err != nil {
			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				WriteProblem(w, r, http.StatusGatewayTimeout, "Tiempo de espera agotado", "Usuarios y Roles no respondió a tiempo")
				return
			}
			WriteProblem(w, r, http.StatusBadGateway, "Error de Usuarios y Roles", "no fue posible completar la consulta externa")
			return
		}
		switch response.StatusCode() {
		case http.StatusOK:
			if user := response.JSON200; user != nil && uuid.UUID(user.Id) == actorID {
				WriteJSON(w, http.StatusOK, resumenActorEvento{
					ID: actorID, Correo: string(user.Correo), Estado: string(user.Estado),
				})
				return
			}
		case http.StatusUnauthorized:
			WriteProblem(w, r, http.StatusUnauthorized, "Sesión rechazada", "Usuarios y Roles no aceptó la sesión")
			return
		case http.StatusForbidden:
			WriteProblem(w, r, http.StatusForbidden, "Permiso insuficiente", "Usuarios y Roles requiere usuarios:administrar")
			return
		case http.StatusNotFound:
			WriteProblem(w, r, http.StatusNotFound, "Actor no encontrado", "Usuarios y Roles no encontró al usuario asociado")
			return
		}
		WriteProblem(w, r, http.StatusBadGateway, "Error de Usuarios y Roles", "el proveedor devolvió una respuesta inesperada")
	})
}
