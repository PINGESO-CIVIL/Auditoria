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
| **MF-01** | Base de datos PostgreSQL no disponible o caída | Problemas de red, contenedor apagado, credenciales erróneas | Timeout de 5 s en el repositorio y probe `/readyz` de 2 s. Los errores internos de ingesta se devuelven con un mensaje genérico | `503 Service Unavailable` (`/readyz`) / `500 Internal Server Error` (`application/problem+json` en ingesta) | `GET /readyz` y `TestEventController_IngestEvent/internal_error_500_does_not_leak_db_details` |
| **MF-02** | Payload JSON inválido o malformado | Peticiones HTTP con sintaxis JSON corrupta | Decodificación temprana en el handler con `ReadJSONLimited` | `400 Bad Request` (`application/problem+json`) | `POST /api/v1/eventos` con JSON corrupto en `event_controller_test.go` |
| **MF-03** | Carga útil excesiva (payload / lote demasiado grande) | Cliente envía un evento > 1 MiB o un lote > 10 MiB / > 1000 eventos | Límite estricto con `http.MaxBytesReader` y validación `MaxBatchSize` en servicio | `413 Request Entity Too Large` / `422 Unprocessable Entity` | `TestIngestEventsBatch/batch_too_large` en `event_service_test.go` |
| **MF-04** | Datos semánticamente inválidos en eventos | Falta `timestamp`, `service`, `event_type`, `message`, `level` fuera de enum o lote vacío | Validación explícita en `EventService` previa a persistencia | `422 Unprocessable Entity` (`application/problem+json`) | `TestIngestEvent_ValidationErrors` y `TestEventController_IngestEvent/validation_error_422_RFC_9457` |
| **MF-05** | Parámetros de consulta o cursor inválidos | Fechas no ISO 8601, `from > to`, `limit` fuera de `[1, 500]`, `interval`/`group_by` inválidos o `cursor` corrupto | Validación estricta de query params y decodificación segura de cursor en `EventService` | `400 Bad Request` (`application/problem+json`) | `TestListEvents`, `TestGetDashboardSummaryAndTimeline`, `TestEventController_ListEvents` |
| **MF-06** | Evento inexistente en consulta puntual | Consulta de un `id` UUID que no existe en `audit_events` | Mapeo explícito de `sql.ErrNoRows` a `ErrEventNotFound` | `404 Not Found` (`application/problem+json`) | `TestEventController_GetEventByID` |
| **MF-07** | Solicitud OPTIONS / CORS desde orígenes externos | Peticiones preflight desde navegadores de orígenes no autorizados | Middleware centralizado `CORSMiddleware` (`ALLOWED_ORIGIN` con fallback a `FRONTEND_URL`) | `200 OK` en preflight con cabecera `Access-Control-Allow-Origin` | `TestAllowedOriginAndCORSMiddleware` y `TestRouterRoutes` en `main_test.go` |
| **MF-08** | Fallo en lectura o timeouts en conexiones | Consultas lentas o bloqueo de tablas | Uso obligatorio de `context.WithTimeout` (máximo 5 s) en todas las consultas y transacciones | `500 Internal Server Error` (`application/problem+json`) | Cancelación por contexto en `PostgresEventRepository` |
| **MF-09** | Inyección SQL en filtros o agregaciones temporales | Entrada maliciosa en query params (`service`, `interval`, `group_by`) | Consultas estáticas generadas con sqlc, filtros y agrupación parametrizados e intervalo validado por lista blanca | Los datos de entrada se envían como parámetros al driver | `TestIntervalToSQL` y prueba de integración de `postgres_event_store_test.go` |
| **MF-10** | Saturación de memoria en endpoint temporal `/api/v1/registros/prueba` o caída del backend en SPA | Polling frecuente o acumulación indefinida en buffer | Buffer circular acotado a 100 registros protegido con `sync.RWMutex`; el frontend usa `AbortController` y botón de reintento ante fallos | `200 OK` (máx. 100 registros) / alerta recuperable en `LogsPrueba.jsx` | `TestGeneradorLogsPruebaEmitePeriodicamente` y `TestGetLogsPrueba` |

---

## 2. Estrategia de Verificación y Salud

1. **Salud del Proceso (`GET /healthz`):**
   * Verifica que el servidor HTTP esté vivo y aceptando solicitudes.
   * Retorna `200 OK` con contenido `ok`.

2. **Salud de la Dependencia (`GET /readyz`):**
   * Realiza un ping activo a PostgreSQL con timeout de 2 segundos.
   * Retorna `200 OK` (`ready`) si la base contesta, o `503 Service Unavailable` si PostgreSQL está temporalmente caído.

## 3. Escenarios del Hito 2 y evidencia pendiente

| ID | Falla | Protección actual o requerida | Verificación pendiente |
|:---|:---|:---|:---|
| **MF-11** | Un lote queda escrito a medias cuando PostgreSQL rechaza una fila después de aceptar otra | La escritura del lote usa una transacción y revierte los cambios si una inserción falla | `TestAtomicidadLotes` envía el lote al binario real. Comprueba `500` genérico y cero filas cuando PostgreSQL rechaza la segunda inserción. Un lote válido devuelve `202` y persiste ambas filas |
| **MF-12** | Un usuario sin permiso escribe o consulta eventos | El router exige el permiso de cada operación y valida el JWT mediante JWKS cuando la autenticación está configurada | Probar la matriz de roles con JWT firmado y verificar por HTTP el acceso permitido, el `401` sin sesión válida y el `403` sin permiso |
| **MF-13** | Una escritura se atribuye al actor equivocado | El router propaga el `sub` autenticado y PostgreSQL lo guarda en `actor_subject` al insertar eventos individuales o lotes. Los registros anteriores conservan sus datos con actor `NULL` | Verificado en Docker con JWT emitido por Usuarios y Roles: ambas rutas devolvieron `202` y las tres filas guardaron el `sub` autenticado, aunque el payload declaraba otro actor. La integración del store comprueba la columna en ambas rutas de persistencia |
| **MF-14** | La API arranca con un esquema incompleto o desactualizado | Compose espera que se complete la cadena de migración antes de iniciar la API | Aplicar Goose sobre una base nueva para el E2E. Probar que un fallo de migración impide el arranque del backend en Compose |
| **MF-15** | La zona horaria del proceso altera filtros o agregaciones | La API usa marcas de tiempo con zona horaria. El comportamiento debe comprobarse en el binario real | Ejecutar el mismo escenario con `TZ=UTC` y `TZ=Pacific/Auckland` y comparar los resultados normalizados |

El E2E debe levantar el binario real de la API contra PostgreSQL, usar un golden en
`e2e/testdata/` sin identificadores generados ni fechas absolutas y guardar evidencia
de que falla si se retira deliberadamente la protección transaccional de MF-11.
La base y cualquier mecanismo para provocar el rechazo deben quedar aislados del
entorno de desarrollo y producción.

Para reproducir MF-11, aplica Goose a una base PostgreSQL dedicada a pruebas y
configura `E2E_DATABASE_URL` con su URL de conexión. El usuario de la base debe
poder crear esquemas. Desde `apps/api`, ejecuta
`go test -count=1 -v ./e2e -run '^TestAtomicidadLotes$'`. La prueba crea un
esquema temporal, levanta el binario de la API y elimina el esquema al terminar.
