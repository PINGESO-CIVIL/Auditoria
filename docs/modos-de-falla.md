# Modos de Falla — Servicio Auditoría

## Flujo funcional principal

El despliegue local aplica `db/migrations/` en el servicio `migrate` antes de iniciar
la API. El frontend consulta eventos persistidos. Las rutas antiguas se mantienen por compatibilidad y proyectan eventos persistidos.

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
| **MF-10** | Caída del backend en SPA o consulta de registros antiguos | Polling frecuente o consulta de base de datos fallida | Las rutas antiguas consultan hasta 100 eventos mediante el servicio; el frontend usa `AbortController` y botón de reintento ante fallos | `200 OK` (máx. 100 registros) / alerta recuperable en `LogsPrueba.jsx` | `TestLogsObsoletosUsanEventosPersistidos` y `TestLogsObsoletosVaciosYError` |

---

## 2. Estrategia de Verificación y Salud

1. **Salud del Proceso (`GET /healthz`):**
   * Verifica que el servidor HTTP esté vivo y aceptando solicitudes.
   * Retorna `200 OK` con contenido `ok`.

2. **Salud de la Dependencia (`GET /readyz`):**
   * Realiza un ping activo a PostgreSQL con timeout de 2 segundos.
   * Retorna `200 OK` (`ready`) si la base contesta, o `503 Service Unavailable` si PostgreSQL está temporalmente caído.

## 3. Escenarios del Hito 2: evidencia y pendientes

| ID | Falla | Protección actual o requerida | Evidencia y pendientes |
|:---|:---|:---|:---|
| **MF-11** | Un lote queda escrito a medias ante el rechazo de una fila | La escritura usa una transacción y revierte el lote | `TestAtomicidadLotes` verificó 500 genérico y cero filas, además de un lote válido con dos filas. Se comprobó que falla sin transacción y que coincide con el golden. Ver [evidencia-e2e-atomicidad.md](evidencia-e2e-atomicidad.md). |
| **MF-12** | Acceso sin sesión o permiso | JWT validado contra JWKS y permisos por operación cuando la autenticación está configurada | `TestMatrizAccesoPorRol` verifica acceso permitido, 401 y 403 con JWT firmado. La prueba usa rutas representativas; revisar cobertura de las rutas incorporadas posteriormente. En desarrollo sin configuración de identidad la autenticación puede quedar desactivada. |
| **MF-13** | Una escritura se atribuye al actor equivocado | El router propaga el `sub` autenticado y PostgreSQL lo guarda en `actor_subject` al insertar eventos individuales o lotes. Los registros anteriores conservan sus datos con actor `NULL` | Verificado en Docker con JWT emitido por Usuarios y Roles: ambas rutas devolvieron `202` y las tres filas guardaron el `sub` autenticado, aunque el payload declaraba otro actor. La integración del store comprueba la columna en ambas rutas de persistencia |
| **MF-14** | La API arranca con un esquema incompleto o desactualizado | Compose espera a que termine la migración antes de iniciar `seed` y backend | Se provocó un error SQL en una migración temporal: Goose salió con código 1 y ni `seed` ni backend iniciaron. Ver [evidencia-fallo-migracion.md](evidencia-fallo-migracion.md). |
| **MF-15** | La zona horaria altera filtros o agregaciones | La imagen incluye datos de zonas de la distribución Go fijada; el código usa marcas de tiempo con zona horaria | Filtros y agregaciones horarias y diarias coincidieron en UTC y Pacific/Auckland con la imagen corregida y sin montajes. Se confirmó la zona efectiva y se contrastó con resultados esperados; ver [evidencia-fechas-zonas.md](evidencia-fechas-zonas.md). |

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

## 4. Dependencias externas y observabilidad

Las consultas se realizan a través de las URL configuradas para cada proveedor.
El cliente compartido propaga `Authorization` y `X-Request-Id`, usa un timeout de
cinco segundos y los handlers devuelven errores cuando falla la dependencia. Los
siguientes resultados son los observados en las verificaciones locales; no sustituyen
un pipeline en verde del commit de entrega.

| Integración o falla | Evidencia disponible | Limitación o pendiente |
|:---|:---|:---|
| Formularios | Consulta de solo lectura al servicio local. `TestAuditoriaFormularios` verifica paginación y encabezados. | Repetir si cambia el proveedor. |
| Gestor de Información | Consulta por `metadata.lote_id` verificada con el proveedor real, incluidos permisos y 404. | El productor debe incluir el UUID del lote en el evento. |
| Extractor OCR | Consulta por `metadata.extraccion_id` verificada con el proveedor real, incluidos 200, 401, 403 y 404. | El productor debe incluir el UUID de extracción. |
| Gestor Documental | Consulta por `metadata.documento_id` verificada con el proveedor real, incluidos permisos y 404. | El productor debe incluir el UUID del documento. |
| Booking | Consulta por `metadata.reserva_id` verificada con una reserva real: 200, 401, 403 y 404 para UUID inexistente o ajeno. Las pruebas del cliente cubren encabezados y timeout. | El productor debe incluir el UUID de la reserva. |
| Plantillas de Reportes | `TestPlantillaReportes` cubre errores y timeout. El proveedor local respondió 200, 403 y 404 con identidad de prueba. | El proveedor usa datos demo en memoria. El productor debe incluir `metadata.plantilla_id`. |
| Notificaciones | Consulta real de solo lectura verificada con 200, 401, 403 y 404 en Auditoría. El router exige `notificaciones:leer` y `auditoria:consultar`. | El proveedor probado no valida JWT en su GET; debe corregirlo su equipo. Devuelve el historial completo y Auditoría filtra en memoria por `metadata.notificacion_id`. |
| Usuarios y Roles | API y PostgreSQL reales consultaron el actor guardado desde el `sub` del JWT. Se verificaron 200, 401, 403 y 404 con tokens emitidos por el proveedor en desarrollo. Las pruebas unitarias cubren proyección y timeout. | Se usaron tokens de desarrollo con permisos de prueba. Repetir si cambia el proveedor. |
| Reportes | El contrato externo y cliente generado existen; la prueba Prism consulta salud. | **Pendiente:** el proveedor publique un endpoint de lectura de reportes generados y acuerde cómo vincularlo con el evento. Su POST genera un archivo y registra una generación nueva. |
| Logs y datos sensibles | `TestLogsSolicitudesProtegenDatosYCorrelacion` comprueba JSON, propagación y ruta normalizada. El binario real respondió a dos solicitudes con el mismo ID y registró la misma huella SHA-256 sin escribir el valor recibido. `/readyz` se probó con PostgreSQL disponible y detenido. | El encabezado válido se sigue propagando sin modificar: la protección de logs de otros servicios depende de ellos. SHA-256 no es un secreto y permite adivinar valores de baja entropía; no reemplaza el uso de identificadores aleatorios ni protege otros campos de entrada. |

## 5. Pendientes de entrega

- Las rutas `/api/v1/registros/prueba` y `/api/v1/logs/prueba` están obsoletas y
  proyectan hasta 100 eventos persistidos al formato anterior. Se eliminó el
  generador simulado. Se verificaron ambas rutas vacías y con un evento en
  PostgreSQL real, en modo desarrollo. `oasdiff` no detectó cambios incompatibles
  frente a `origin/main`.
- El job `calidad` prepara cobertura del E2E, pero falta comprobar en una corrida
  remota del commit de entrega que SonarQube la importe y que el Quality Gate esté
  en verde. También faltan los resultados verdes de `seguridad` e `imagen` para ese
  mismo commit y la revisión de excepciones Trivy que correspondan.
- El golden de atomicidad y la evidencia de la protección retirada están en
  [evidencia-e2e-atomicidad.md](evidencia-e2e-atomicidad.md). La evidencia registra
  una ejecución anterior; debe conservarse junto con los resultados del commit
  finalmente entregado.
