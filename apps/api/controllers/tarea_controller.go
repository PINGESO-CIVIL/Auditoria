package controllers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"auditoria/config"
	"auditoria/models"
)

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func GetTareas(w http.ResponseWriter, r *http.Request) {
	SetCORS(w)

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	if config.DB == nil {
		WriteProblem(w, r, http.StatusInternalServerError, "Error interno del servidor", "Base de datos no disponible")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	rows, err := config.DB.QueryContext(ctx, "SELECT id, titulo, estado, fecha_creacion FROM tareas ORDER BY fecha_creacion DESC")
	if err != nil {
		log.Printf("Error consultando tareas: %v", err)
		WriteProblem(w, r, http.StatusInternalServerError, "Error interno del servidor", "No se pudieron obtener las tareas")
		return
	}
	defer rows.Close()

	var tareas []models.Tarea
	for rows.Next() {
		var t models.Tarea
		if err := rows.Scan(&t.ID, &t.Titulo, &t.Estado, &t.FechaCreacion); err != nil {
			log.Printf("Error leyendo tarea: %v", err)
			WriteProblem(w, r, http.StatusInternalServerError, "Error interno del servidor", "No se pudieron procesar las tareas")
			return
		}
		tareas = append(tareas, t)
	}

	if tareas == nil {
		tareas = []models.Tarea{}
	}

	WriteJSON(w, http.StatusOK, tareas)
}

func CreateTarea(w http.ResponseWriter, r *http.Request) {
	SetCORS(w)

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	var req struct {
		Titulo string `json:"titulo"`
		Estado string `json:"estado"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteProblem(w, r, http.StatusBadRequest, "JSON inválido", "El cuerpo de la petición no contiene un JSON válido")
		return
	}

	if req.Titulo == "" {
		WriteProblem(w, r, http.StatusBadRequest, "Solicitud inválida", "El campo 'titulo' es obligatorio")
		return
	}

	if req.Estado == "" {
		req.Estado = "pendiente"
	}

	if config.DB == nil {
		WriteProblem(w, r, http.StatusInternalServerError, "Error interno del servidor", "Base de datos no disponible")
		return
	}

	t := models.Tarea{
		ID:            newID(),
		Titulo:        req.Titulo,
		Estado:        req.Estado,
		FechaCreacion: time.Now(),
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	_, err := config.DB.ExecContext(ctx, "INSERT INTO tareas (id, titulo, estado, fecha_creacion) VALUES ($1, $2, $3, $4)", t.ID, t.Titulo, t.Estado, t.FechaCreacion)
	if err != nil {
		log.Printf("Error creando tarea: %v", err)
		WriteProblem(w, r, http.StatusInternalServerError, "Error interno del servidor", "No se pudo registrar la tarea")
		return
	}

	WriteJSON(w, http.StatusCreated, t)
}
