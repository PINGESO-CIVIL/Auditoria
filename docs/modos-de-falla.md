# Modos de Falla — Servicio Auditoría

## Flujo funcional principal

El despliegue local aplica `db/migrations/` en el servicio `migrate` antes de iniciar
la API. La vista general consulta la API persistente; los logs de prueba son un flujo
independiente en memoria y no deben usarse como evidencia de persistencia.

Documento de resiliencia y modos de falla del microservicio de auditoría según el estándar **DAS (Desarrollo de Microservicios)**.

---

## 1. Matriz de Modos de Falla

| ID | Modo de Falla | Causa Raíz Potencial | Mitigación / Qué la Impide | Código HTTP / Comportamiento | Cómo se Verifica |
|:---|:---|:---|:---|:---:|:---|
| **MF-01** | Base de datos PostgreSQL no disponible o caída | Problemas de red, contenedor apagado, credenciales erróneas | Pool con reintentos por solicitud, timeout explícito de 5 s y probe `/readyz` (2 s); respuesta RFC 9457 genérica sin exponer detalles internos | `503 Service Unavailable` (`/readyz`) / `500 Internal Server Error` (`application/problem+json`) | `GET /readyz` y `TestEventController_IngestEvent/internal_error_500_does_not_leak_db_details` |
| **MF-02** | Payload JSON inválido o malformado | Peticiones HTTP con sintaxis JSON corrupta | Decodificación temprana en el handler con `ReadJSONLimited` | `400 Bad Request` (`application/problem+json`) | `POST /api/v1/eventos` con JSON corrupto en `event_controller_test.go` |
| **MF-03** | Carga útil excesiva (payload / lote demasiado grande) | Cliente envía un evento > 1 MiB o un lote > 10 MiB / > 1000 eventos | Límite estricto con `http.MaxBytesReader` y validación `MaxBatchSize` en servicio | `413 Request Entity Too Large` / `422 Unprocessable Entity` | `TestIngestEventsBatch/batch_too_large` en `event_service_test.go` |
| **MF-04** | Datos semánticamente inválidos en eventos | Falta `timestamp`, `service`, `event_type`, `message`, `level` fuera de enum o lote vacío | Validación explícita en `EventService` previa a persistencia | `422 Unprocessable Entity` (`application/problem+json`) | `TestIngestEvent_ValidationErrors` y `TestEventController_IngestEvent/validation_error_422_RFC_9457` |
| **MF-05** | Parámetros de consulta o cursor inválidos | Fechas no ISO 8601, `from > to`, `limit` fuera de `[1, 500]`, `interval`/`group_by` inválidos o `cursor` corrupto | Validación estricta de query params y decodificación segura de cursor en `EventService` | `400 Bad Request` (`application/problem+json`) | `TestListEvents`, `TestGetDashboardSummaryAndTimeline`, `TestEventController_ListEvents` |
| **MF-06** | Evento inexistente en consulta puntual | Consulta de un `id` UUID que no existe en `audit_events` | Mapeo explícito de `sql.ErrNoRows` a `ErrEventNotFound` | `404 Not Found` (`application/problem+json`) | `TestEventController_GetEventByID` |
| **MF-07** | Solicitud OPTIONS / CORS desde orígenes externos | Peticiones preflight desde navegadores de orígenes no autorizados | Middleware centralizado `CORSMiddleware` (`ALLOWED_ORIGIN` con fallback a `FRONTEND_URL`) | `200 OK` en preflight con cabecera `Access-Control-Allow-Origin` | `TestAllowedOriginAndCORSMiddleware` y `TestRouterRoutes` en `main_test.go` |
| **MF-08** | Fallo en lectura o timeouts en conexiones | Consultas lentas o bloqueo de tablas | Uso obligatorio de `context.WithTimeout` (máximo 5 s) en todas las consultas y transacciones | `500 Internal Server Error` (`application/problem+json`) | Cancelación por contexto en `PostgresEventRepository` |
| **MF-09** | Inyección SQL en filtros o agregaciones temporales | Entrada maliciosa en query params (`service`, `interval`, `group_by`) | Consultas 100 % parametrizadas (`$1, $2...`) y mapeo por lista blanca (`IntervalToSQL` + ramas fijas) | Prevención total a nivel de driver y capa de repositorio | `TestIntervalToSQL`, `event_repository_test.go` y análisis SonarQube |
| **MF-10** | Saturación de memoria en endpoint temporal `/api/v1/registros/prueba` o caída del backend en SPA | Polling frecuente o acumulación indefinida en buffer | Buffer circular acotado a 100 registros protegido con `sync.RWMutex`; el frontend usa `AbortController` y botón de reintento ante fallos | `200 OK` (máx. 100 registros) / alerta recuperable en `LogsPrueba.jsx` | `TestGeneradorLogsPruebaEmitePeriodicamente` y `TestGetLogsPrueba` |

---

## 2. Estrategia de Verificación y Salud

1. **Salud del Proceso (`GET /healthz`):**
   * Verifica que el servidor HTTP esté vivo y aceptando solicitudes.
   * Retorna `200 OK` con contenido `ok`.

2. **Salud de la Dependencia (`GET /readyz`):**
   * Realiza un ping activo a PostgreSQL con timeout de 2 segundos.
   * Retorna `200 OK` (`ready`) si la base contesta, o `503 Service Unavailable` si PostgreSQL está temporalmente caído.
