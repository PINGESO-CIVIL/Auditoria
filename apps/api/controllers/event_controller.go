package controllers

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"auditoria/internal/api"
	"auditoria/internal/repository"
	"auditoria/internal/service"
	"auditoria/models"
)

type EventController struct {
	service *service.EventService
}

func NewEventController(svc *service.EventService) *EventController {
	return &EventController{service: svc}
}

func (c *EventController) handleServiceError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *service.ValidationError
	if errors.As(err, &valErr) {
		WriteProblem(w, r, http.StatusUnprocessableEntity, "Error de validación", valErr.Message)
		return
	}
	var badErr *service.BadRequestError
	if errors.As(err, &badErr) {
		WriteProblem(w, r, http.StatusBadRequest, "Solicitud inválida", badErr.Message)
		return
	}
	if errors.Is(err, repository.ErrEventNotFound) {
		WriteProblem(w, r, http.StatusNotFound, "Evento no encontrado", "No existe un evento con el identificador indicado")
		return
	}
	if errors.Is(err, repository.ErrInvalidCursor) {
		WriteProblem(w, r, http.StatusBadRequest, "Cursor inválido", "El parámetro 'cursor' no es válido")
		return
	}
	log.Printf("Error interno en %s %s: %v", r.Method, r.URL.Path, err)
	WriteProblem(w, r, http.StatusInternalServerError, "Error interno del servidor", "No fue posible procesar la solicitud en este momento")
}

func (c *EventController) handleDecodeError(w http.ResponseWriter, r *http.Request, err error) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		WriteProblem(w, r, http.StatusRequestEntityTooLarge, "Carga útil demasiado grande", "El cuerpo de la solicitud supera el tamaño máximo permitido")
		return
	}
	WriteProblem(w, r, http.StatusBadRequest, "JSON inválido", "El cuerpo de la petición no contiene un JSON válido")
}

func parseOptionalTimeParam(r *http.Request, name string) (*time.Time, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return nil, &service.BadRequestError{Message: "el parámetro '" + name + "' debe tener formato ISO 8601 (RFC 3339)"}
	}
	utc := parsed.UTC()
	return &utc, nil
}

func (c *EventController) IngestEvent(w http.ResponseWriter, r *http.Request) {
	SetCORS(w)
	var req api.EventRequest
	if err := ReadJSONLimited(w, r, &req, MaxEventBodyBytes); err != nil {
		c.handleDecodeError(w, r, err)
		return
	}

	resp, err := c.service.IngestEvent(r.Context(), req)
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusAccepted, resp)
}

func (c *EventController) IngestEventsBatch(w http.ResponseWriter, r *http.Request) {
	SetCORS(w)
	var req api.EventBatchRequest
	if err := ReadJSONLimited(w, r, &req, MaxBatchBodyBytes); err != nil {
		c.handleDecodeError(w, r, err)
		return
	}

	resp, err := c.service.IngestEventsBatch(r.Context(), req)
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusAccepted, resp)
}

func (c *EventController) GetEventByID(w http.ResponseWriter, r *http.Request) {
	SetCORS(w)
	eventID := r.PathValue("id")
	ev, err := c.service.GetEventByID(r.Context(), eventID)
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, ev)
}

func (c *EventController) ListEvents(w http.ResponseWriter, r *http.Request) {
	SetCORS(w)
	from, err := parseOptionalTimeParam(r, "from")
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}
	to, err := parseOptionalTimeParam(r, "to")
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}

	limit := 0
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsedLimit, err := strconv.Atoi(rawLimit)
		if err != nil {
			WriteProblem(w, r, http.StatusBadRequest, "Solicitud inválida", "el parámetro 'limit' debe ser un número entero")
			return
		}
		limit = parsedLimit
	}

	q := r.URL.Query()
	filter := models.EventFilter{
		From:      from,
		To:        to,
		Level:     q.Get("level"),
		Service:   q.Get("service"),
		EventType: q.Get("event_type"),
		RequestID: q.Get("request_id"),
		Limit:     limit,
		Cursor:    q.Get("cursor"),
	}

	resp, err := c.service.ListEvents(r.Context(), filter)
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, resp)
}

func (c *EventController) GetDashboardSummary(w http.ResponseWriter, r *http.Request) {
	SetCORS(w)
	from, err := parseOptionalTimeParam(r, "from")
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}
	to, err := parseOptionalTimeParam(r, "to")
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}

	resp, err := c.service.GetDashboardSummary(r.Context(), from, to)
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, resp)
}

func (c *EventController) GetDashboardTimeline(w http.ResponseWriter, r *http.Request) {
	SetCORS(w)
	from, err := parseOptionalTimeParam(r, "from")
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}
	to, err := parseOptionalTimeParam(r, "to")
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}

	q := r.URL.Query()
	resp, err := c.service.GetDashboardTimeline(r.Context(), from, to, q.Get("interval"), q.Get("group_by"))
	if err != nil {
		c.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, resp)
}
