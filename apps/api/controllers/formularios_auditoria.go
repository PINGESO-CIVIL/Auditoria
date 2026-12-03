package controllers

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"auditoria/internal/auth"
	"auditoria/internal/client"
	"auditoria/internal/client/formularios"

	"github.com/google/uuid"
)

var accionAuditoria = regexp.MustCompile(`^[a-z_]{1,40}$`)

func NewAuditoriaFormulariosHandler(baseURL string) http.Handler {
	var upstream *formularios.ClientWithResponses
	if baseURL = strings.TrimSpace(baseURL); baseURL != "" {
		httpClient := client.NewHTTPClient()
		httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		upstream, _ = formularios.NewClientWithResponses(baseURL, formularios.WithHTTPClient(httpClient))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth.ActorSubject(r.Context()) == "" {
			WriteProblem(w, r, http.StatusUnauthorized, "Sesión requerida", "se requiere un JWT válido")
			return
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			WriteProblem(w, r, http.StatusBadRequest, "Consulta inválida", "los filtros no tienen un formato válido")
			return
		}
		params, err := parseAuditoriaFormulariosParams(query)
		if err != nil {
			WriteProblem(w, r, http.StatusBadRequest, "Consulta inválida", err.Error())
			return
		}
		if upstream == nil {
			WriteProblem(w, r, http.StatusServiceUnavailable, "Formularios no disponible", "la consulta externa no está configurada")
			return
		}
		response, err := upstream.ListarAuditoriaWithResponse(r.Context(), params)
		if err != nil {
			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				WriteProblem(w, r, http.StatusGatewayTimeout, "Tiempo de espera agotado", "Formularios no respondió a tiempo")
				return
			}
			WriteProblem(w, r, http.StatusBadGateway, "Error de Formularios", "no fue posible completar la consulta externa")
			return
		}
		switch response.StatusCode() {
		case http.StatusOK:
			if response.JSON200 != nil {
				response.JSON200.Schema = nil
				if response.JSON200.Elementos == nil {
					empty := []formularios.RegistroAuditoriaDTO{}
					response.JSON200.Elementos = &empty
				}
				WriteJSON(w, http.StatusOK, response.JSON200)
				return
			}
		case http.StatusUnauthorized:
			WriteProblem(w, r, http.StatusUnauthorized, "Sesión rechazada", "Formularios no aceptó la sesión")
			return
		case http.StatusForbidden:
			WriteProblem(w, r, http.StatusForbidden, "Permiso insuficiente", "Formularios requiere formularios:administrar")
			return
		case http.StatusUnprocessableEntity:
			WriteProblem(w, r, http.StatusUnprocessableEntity, "Consulta rechazada", "Formularios rechazó los filtros")
			return
		case http.StatusServiceUnavailable:
			WriteProblem(w, r, http.StatusServiceUnavailable, "Formularios no disponible", "intenta la consulta más tarde")
			return
		}
		WriteProblem(w, r, http.StatusBadGateway, "Error de Formularios", "el proveedor devolvió una respuesta inesperada")
	})
}

func parseAuditoriaFormulariosParams(query url.Values) (*formularios.ListarAuditoriaParams, error) {
	params := &formularios.ListarAuditoriaParams{}
	for name, values := range query {
		invalid := errors.New("parámetro inválido: " + name)
		if len(values) != 1 {
			return nil, invalid
		}
		value := values[0]
		switch name {
		case "recurso":
			resource := formularios.ListarAuditoriaParamsRecurso(value)
			if !resource.Valid() {
				return nil, invalid
			}
			params.Recurso = &resource
		case "actor_id", "recurso_id":
			id, err := uuid.Parse(value)
			if err != nil || len(value) != 36 {
				return nil, invalid
			}
			if name == "actor_id" {
				params.ActorId = &id
			} else {
				params.RecursoId = &id
			}
		case "accion":
			if !accionAuditoria.MatchString(value) {
				return nil, invalid
			}
			params.Accion = &value
		case "limite", "desplazamiento":
			number, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return nil, invalid
			}
			if name == "limite" {
				if number < 1 || number > 100 {
					return nil, invalid
				}
				params.Limite = &number
			} else {
				if number < 0 || number > 10000 {
					return nil, invalid
				}
				params.Desplazamiento = &number
			}
		default:
			return nil, invalid
		}
	}
	return params, nil
}
