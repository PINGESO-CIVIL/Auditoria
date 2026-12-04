# Microservicio de Auditoría (DAS)

## Alineación funcional con DAS

La API se inicia desde `apps/api/cmd/api`, donde se compone el router y se separa el
contrato HTTP en `apps/api/internal/api`. Las reglas de negocio quedan separadas del
repositorio PostgreSQL. El esquema persistente se
aplica mediante `apps/api/Dockerfile.migrate` y `db/migrations/` antes de iniciar el
backend; la API no crea tablas al arrancar.

La vista general del frontend consulta los eventos reales y los agregados del backend:

- `GET /api/v1/eventos`
- `GET /api/v1/tableros/resumen`
- `GET /api/v1/tableros/linea-tiempo`

La pestaña `Eventos de auditoría` consulta los 100 eventos persistidos más recientes.

### Historial de Formularios

`GET /api/v1/formularios/auditoria?limite=20&desplazamiento=0` consulta
`GET /api/auditoria` en `FORMULARIOS_URL`. También acepta `recurso`,
`recurso_id`, `actor_id` y `accion`. El JWT debe tener
`auditoria:consultar` y `formularios:administrar`. Auditoría reenvía el JWT
y `X-Request-Id` y devuelve la página del proveedor sin guardar los registros.
Un proveedor inaccesible produce `502` y una espera superior a 5 segundos
produce `504`.

### Lotes de Gestor de Información

`GET /api/v1/eventos/{id}/lote-gestor-informacion` busca el evento de
Auditoría por su UUID. La convención de vínculo es `service: gestor-de-info`
y `metadata.lote_id` con el UUID devuelto por Gestor de Información.
Ese UUID corresponde al lote del proveedor, mientras que el `id` de la ruta
corresponde al evento local. Los eventos sin vínculo se responden con `404`.

La consulta usa `GESTOR_INFORMACION_URL` y requiere `auditoria:consultar` y
`lotes:leer`. Devuelve el identificador, la fecha de creación y los conteos
del lote. La llamada no importa registros ni guarda datos.

### Extracciones OCR

`GET /api/v1/eventos/{id}/extraccion-ocr` busca el evento local de Auditoría
y usa `EXTRACTOR_OCR_URL` para consultar el detalle de la extracción.
El productor debe registrar `service: extractor-ocr` y especificar en
`metadata.extraccion_id` el UUID `id` devuelto al crear la extracción.
El Extractor guarda su propia auditoría. La copia revisada no publica
automáticamente esos eventos en Auditoría.

Auditoría exige `auditoria:consultar`. Extractor OCR concede
`extracciones:leer` a los roles `admin`, `operador` y `consulta` del JWT.
La respuesta
solo incluye el UUID externo, estado y fecha de creación. La consulta
no guarda registros ni expone el texto reconocido.

### Documentos vinculados

`GET /api/v1/eventos/{id}/documento` busca el evento local y consulta
`GET /api/v1/documentos/{id}` en `GESTOR_DOCUMENTAL_URL` con el UUID externo.
El productor debe enviar `service: gestor-documental` y poner en
`metadata.documento_id` el `id` que devuelve Gestor Documental al cargar
el archivo. El Gestor registra la carga en su propia auditoría. La copia
revisada no publica automáticamente ese evento en Auditoría.

Auditoría exige `auditoria:consultar` y Gestor Documental exige
`documentos:leer` y comprueba la propiedad del documento. El resumen
incluye el UUID, tipo, tamaño en bytes y fecha de creación.

### Reservas de Booking

`GET /api/v1/eventos/{id}/reserva-booking` consulta la reserva indicada por el
evento local con `service: bookingms` y `metadata.reserva_id`. Ese UUID es el
`id` devuelto por Booking al crear la reserva; el `{id}` de la ruta sigue siendo
el UUID del evento de Auditoría. Booking no publica automáticamente el evento en
Auditoría, por lo que el productor debe incluir ese vínculo al registrar el evento.

La consulta usa `BOOKING_URL`, reenvía el JWT y `X-Request-Id`, y exige
`auditoria:consultar` y `reservas:leer`. Booking aplica el alcance del propietario
y devuelve el mismo `404` para reservas inexistentes o ajenas. Auditoría solo
responde con un resumen de la reserva y no guarda los datos recibidos.

### Plantillas de Reportes

`GET /api/v1/eventos/{id}/plantilla-reportes` consulta la plantilla de un evento
`service: ms-reportes` cuyo `metadata.plantilla_id` contiene el UUID de la
plantilla referido por `origen.plantilla_id` en el contrato de Reportes. El
productor debe enviar ese vínculo al registrar el evento en Auditoría; Reportes
no publica automáticamente el evento.

La consulta usa `PLANTILLAS_URL`, reenvía el JWT y `X-Request-Id`, y exige
`auditoria:consultar` y `plantillas:leer`. Devuelve solo UUID, nombre, versión y
estado activo; no incluye contenido ni propietario y no guarda datos del proveedor.

### Notificaciones

`GET /api/v1/eventos/{id}/notificacion` requiere que el evento incluya
`metadata.notificacion_id` con el UUID devuelto por Notificaciones. El proveedor
solo ofrece el historial completo, sin filtro por UUID ni paginación; Auditoría
lo consulta en memoria y devuelve exclusivamente ID, estado y fecha de creación.
No persiste la respuesta ni expone destinatario, asunto o cuerpo. La ruta local
requiere `auditoria:consultar` y usa `NOTIFICACIONES_URL`, propagando el JWT y
`X-Request-Id` con timeout de cinco segundos.
### Actor del evento y Usuarios y Roles

`GET /api/v1/eventos/{id}/actor` consulta el `sub` del JWT que Auditoría guardó
internamente como `actor_subject`. El UUID no se acepta desde el payload ni se
expone en el evento; la ruta consulta `GET /api/usuarios/{id}` con el mismo JWT.
Exige `auditoria:consultar` y `usuarios:administrar` y devuelve solo ID, correo
y estado. No persiste datos del proveedor.
Para levantar el entorno local:

```bash
pnpm install --frozen-lockfile
docker compose up --build -d
```

El orden de arranque es PostgreSQL, migraciones, seed demo, API y frontend. El seed
de `db/seeds/dev_events.sql` se ejecuta dentro del flujo normal de Compose, es
idempotente y mantiene eventos locales visibles para revisar el dashboard después de
clonar el repositorio. La documentación interactiva de la API está disponible en
`http://localhost:5180/api/docs` durante el desarrollo.

Repositorio del **microservicio de Auditoría de Eventos** siguiendo los lineamientos técnicos del curso **DAS (Desarrollo de Microservicios)**. Recibe, almacena y consulta logs estructurados de eventos provenientes de los distintos servicios del ecosistema y entrega métricas agregadas para el panel de auditoría.

### Enlaces de Evidencia
* **Pipeline de CI (GitHub Actions):** [https://github.com/PINGESO-CIVIL/Auditoria/actions](https://github.com/PINGESO-CIVIL/Auditoria/actions)
* **Panel de SonarQube:** [http://localhost:9000/dashboard?id=auditoria](http://localhost:9000/dashboard?id=auditoria) (Clave del proyecto: `auditoria`)

---

## 1. Cosa faltante

| **Protección de Rama `main`** | ⚠️ Configuración | Requiere activar en GitHub: Settings > Branches > Require PR (1 aprobación) y checks obligatorios `calidad`, `seguridad`, `imagen`. |

---

## 2. Composición y Estructura del Repositorio

El proyecto implementa una arquitectura desacoplada basada en contratos (**API-First**) y principios de **Clean Architecture** y **Shift-Left Security**.

```text
auditoria/
├── apps/
│   ├── api/                                  # Backend en Go
│   │   ├── config/                           # Conexión e inicialización de PostgreSQL (pgx/v5)
│   │   │   ├── db.go                         # Conexión sql.DB, esquema audit_events y pool de conexiones
│   │   │   └── db_test.go                    # Pruebas de inicialización de BD y esquema
│   │   ├── controllers/                      # Handlers HTTP, RFC 9457 y middleware CORS
│   │   │   ├── event_controller.go           # Endpoints de ingesta, consulta y dashboard de eventos
│   │   │   ├── event_controller_test.go      # Pruebas unitarias de handlers, validaciones y RFC 9457
│   │   │   ├── log_controller.go             # Generador temporal en memoria para /api/v1/registros/prueba
│   │   │   ├── log_controller_test.go        # Pruebas del buffer circular de logs de prueba
│   │   │   ├── response.go                   # Helpers JSON, ProblemDetails (RFC 9457) y CORSMiddleware
│   │   │   ├── tarea_controller.go           # Handlers heredados de plantilla (coexistencia temporal)
│   │   │   └── tarea_controller_test.go      # Pruebas unitarias/integración de tareas
│   │   ├── cmd/api/                           # Arranque y router HTTP
│   │   │   ├── main.go                        # Punto de entrada de la API
│   │   │   ├── router.go                      # Rutas, healthchecks y documentación
│   │   │   └── router_test.go                 # Pruebas de enrutamiento y salud
│   │   ├── internal/
│   │   │   ├── api/                            # Structs, validaciones y ejemplos del contrato
│   │   │   │   ├── contracts.go                # Request/response del contrato HTTP
│   │   │   │   └── contracts_test.go           # Pruebas de validación del contrato
│   │   │   ├── repository/                   # Capa de persistencia en PostgreSQL
│   │   │   │   ├── event_repository.go       # Consultas parametrizadas, paginación cursor y agregaciones
│   │   │   │   └── event_repository_test.go  # Pruebas de cursor, intervalos e integración PostgreSQL
│   │   │   └── service/                      # Reglas de negocio y validación de eventos
│   │   │       ├── event_service.go          # Validación de ingesta, lotes, filtros y series temporales
│   │   │       └── event_service_test.go     # Pruebas unitarias del servicio de eventos
│   │   ├── models/                           # Estructuras de datos del dominio
│   │   │   ├── event.go                      # Entidades Event, Batch, Dashboard, Pagination y ProblemDetails
│   │   │   ├── event_test.go                 # Pruebas de validación de enums del dominio
│   │   │   ├── log.go                        # Estructura LogPrueba (en memoria)
│   │   │   ├── tarea.go                      # Entidad heredada Tarea
│   │   │   └── tarea_test.go                 # Pruebas de estructura Tarea
│   │   ├── Dockerfile                        # Multi-stage build con usuario no-root numérico (10001:10001)
│   │   ├── go.mod                            # Módulos Go (Go 1.26.0 + toolchain go1.26.11, pgx v5.10.0)
│   │   ├── go.sum                            # Checksums verificados de dependencias
│   │   ├── main.go                           # Punto de entrada de la API (/healthz, /readyz, /api/v1/*)
│   │   └── main_test.go                      # Pruebas de liveness, readiness, CORS y enrutamiento
│   └── web/                                  # Frontend SPA (React / Vite)
│       ├── src/
│       │   ├── components/
│       │   │   ├── DashboardAuditoria.jsx    # Vista general del panel de auditoría (maqueta actual)
│       │   │   └── LogsPrueba.jsx            # Vista conectada a GET /api/v1/eventos?limit=100
│       │   ├── App.jsx                       # Shell principal y navegación entre vistas
│       │   ├── main.jsx                      # Punto de entrada React
│       │   └── style.css                     # Estilos de la SPA
│       ├── Dockerfile                        # Multi-stage build con nginx-unprivileged (USER 101:101)
│       ├── index.html                        # Documento HTML raíz
│       ├── nginx.conf                        # Nginx en puerto 8080 con proxy /api/ hacia backend:8080
│       ├── package.json                      # Dependencias y scripts de frontend
│       └── vite.config.js                    # Proxy de desarrollo local /api -> http://localhost:5180
├── contracts/
│   └── openapi.yaml                          # Contrato OpenAPI 3.1 unificado (Auditoría + /healthz, /readyz)
├── docs/
│   └── modos-de-falla.md                     # Matriz de resiliencia y modos de falla
├── .github/
│   └── workflows/
│       └── ci.yml                            # Pipeline de CI con servicio PostgreSQL para tests de cobertura
├── .dockerignore                             # Archivos excluidos del contexto Docker (.git, .env*, coverage.out)
├── .env.example                              # Plantilla de variables de entorno
├── .gitignore                                # Exclusiones de Git (.env, coverage.out, .scannerwork/)
├── .npmrc                                    # Configuración compatible con pnpm
├── .nvmrc                                    # Versión de Node.js fijada
├── .trivyignore.yaml                         # Excepciones autorizadas para Trivy (con CVE y fecha)
├── docker-compose.yaml                       # Orquestación local (PostgreSQL 17, API y Web)
├── package.json                              # Gestor pnpm y versión de Node.js del workspace
├── pnpm-lock.yaml                            # Lockfile reproducible del workspace
├── pnpm-workspace.yaml                       # Workspace y catálogo de dependencias frontend
├── sonar-project.properties                  # Configuración SonarQube (rutas de cobertura y exclusión de tests)
└── README.md                                 # Documentación general y evidencias del proyecto
```

---

## 3. Stack Tecnológico y Reglas Obligatorias

| Componente | Tecnología / Versión | Consideraciones del Estándar DAS |
| :--- | :--- | :--- |
| **Backend** | Go `1.26.11` | `go 1.26.0` con `toolchain go1.26.11` para usar la versión del toolchain fijada para el backend. |
| **Driver BD** | `github.com/jackc/pgx/v5` `v5.10.0` | Versión exacta exigida en la pauta oficial, libre de vulnerabilidades críticas. |
| **Frontend** | React `19.2.8` + Vite `8.1.5` | Dependencias fijadas en el catálogo pnpm; servido por Nginx no privilegiado (`UID 101:101`) en `8080`. |
| **Base de Datos** | PostgreSQL `17.11` | Contenedor aislado en Compose con healthcheck `pg_isready` y tabla `audit_events` con índices y columna `JSONB`. |
| **Contrato** | OpenAPI `3.1.0` | Especificación estricta de rutas en `contracts/openapi.yaml`, respuestas RFC 9457 y endpoints `/healthz` y `/readyz`. |
| **Observabilidad** | Healthchecks nativos | `GET /healthz` (liveness del proceso) y `GET /readyz` (readiness verificando conexión activa a PostgreSQL). |
| **Contenedores** | Docker Multi-Stage | Puertos internos siempre en `8080`. Imágenes ejecutadas con usuarios sin privilegios (`UID 10001:10001` y `UID 101:101`). |
| **Resiliencia** | Modos de Falla | Matriz documentada en [`docs/modos-de-falla.md`](./docs/modos-de-falla.md) con timeouts explícitos de 5 s. |

---

## 4. Endpoints y Contrato de la API

Los endpoints publicados cumplen con el contrato OpenAPI 3.1 definido en [`contracts/openapi.yaml`](./contracts/openapi.yaml):

| Método | Ruta | Propósito | Autenticación | Códigos de Respuesta |
| :--- | :--- | :--- | :---: | :--- |
| `GET` | `/healthz` | **Liveness Probe**: Indica si el proceso de la API está vivo. | No | `200 OK` |
| `GET` | `/readyz` | **Readiness Probe**: Verifica la conexión activa con PostgreSQL con timeout de 2 s. | No | `200 OK`, `503 Service Unavailable` |
| `POST` | `/api/v1/eventos` | Registra y persiste un evento de auditoría individual en PostgreSQL. | No | `202 Accepted`, `400`, `413`, `422`, `500` |
| `GET` | `/api/v1/eventos` | Lista eventos persistidos con filtros (`from`, `to`, `level`, `service`, `event_type`, `request_id`) y paginación por cursor. | No | `200 OK`, `400`, `500` |
| `POST` | `/api/v1/eventos/lotes` | Registra un lote transaccional de eventos (hasta 1000 eventos / 10 MiB). | No | `202 Accepted`, `400`, `413`, `422`, `500` |
| `GET` | `/api/v1/eventos/{id}` | Obtiene el detalle de un evento específico por su UUID. | No | `200 OK`, `400`, `404 Not Found`, `500` |
| `GET` | `/api/v1/tableros/resumen` | Entrega conteos agregados (`total_events`, `by_level`, `by_service`) para un período opcional. | No | `200 OK`, `400`, `500` |
| `GET` | `/api/v1/tableros/linea-tiempo` | Serie temporal agrupada por intervalo (`minute`, `five_minutes`, `fifteen_minutes`, `hour`, `day`) y `group_by` (`none`, `level`, `service`). | No | `200 OK`, `400`, `500` |
| `GET` | `/api/v1/registros/prueba` y `/api/v1/logs/prueba` | **Obsoletas:** mantienen los últimos 100 registros simulados en memoria para compatibilidad. Para eventos reales, usar `/api/v1/eventos?limit=100`. | No | `200 OK` |

Todos los errores de la API retornan un payload estructurado conforme a **RFC 9457** (`application/problem+json`), sin exponer trazas de depuración ni detalles internos de la base de datos.

*(Nota: Las rutas heredadas `/api/tareas` y `/api/v1/tareas` permanecen activas temporalmente por compatibilidad durante la transición).*

---

## 5. Pipeline de Integración Continua (CI)

El archivo [`.github/workflows/ci.yml`](./.github/workflows/ci.yml) implementa las verificaciones automáticas de seguridad y calidad en cada push o pull request:

```mermaid
flowchart LR
    A["git push / PR"] --> B["calidad\n(PostgreSQL service + tests + SonarQube)"]
    A --> C["seguridad\n(Gitleaks + Govulncheck + Hadolint + Trivy fs)"]
    C --> D["imagen\n(Docker build + Trivy image + Dockle)"]
```

1. **Job `calidad`**:
   - Levanta un servicio de base de datos `postgres:17.11` con healthcheck `pg_isready`.
   - Valida la integridad del `go.mod` con `go mod verify`.
   - Ejecuta la suite de pruebas unitarias y de integración generando el reporte de cobertura:
     ```bash
     cd apps/api && go test -v -coverprofile=../../coverage.out ./...
     ```
   - Sanitiza automáticamente las variables `SONAR_HOST_URL` y `SONAR_TOKEN` (removiendo espacios o saltos de línea).
   - Ejecuta **SonarScanner CLI** y evalúa el cumplimiento estricto del **Quality Gate** en código nuevo.
2. **Job `seguridad`**:
   - **Gitleaks**: Detecta secretos, contraseñas y llaves commiteadas accidentalmente.
   - **Govulncheck**: Analiza vulnerabilidades de seguridad alcanzables en el código Go.
   - **Hadolint**: Inspecciona buenas prácticas y sintaxis de Dockerfiles con umbral `error`.
   - **Trivy fs**: Analiza vulnerabilidades en paquetes (`vuln`), malas configuraciones (`misconfig`) y secretos (`secret`).
3. **Job `imagen`**:
   - Compila las imágenes `api:ci` y `web:ci` con usuario no-root y paquetes actualizados.
   - **Trivy image**: Analiza las imágenes de contenedor construidas en busca de vulnerabilidades en el runtime.
   - **Dockle**: Audita el cumplimiento de las recomendaciones de seguridad CIS para contenedores Docker.

---

## 6. Guía de Puesta en Marcha: Trivy

**Trivy** es el analizador integral de seguridad para dependencias, malas configuraciones e imágenes de contenedor.

### 6.1. Reglas y Umbrales
* **Tolerancia Cero**: Falla el pipeline (código de salida `1`) ante cualquier vulnerabilidad `HIGH` o `CRITICAL` que disponga de solución (`--ignore-unfixed`).
* **Misconfiguration (`DS-0002` / `DL3066`)**: Exige que todo `Dockerfile` declare explícitamente una instrucción `USER` con un identificador numérico no root (`USER 10001:10001` y `USER 101:101`).
* **Excepciones**: Si una vulnerabilidad no tiene parche o es un falso positivo justificado, se registra en [`.trivyignore.yaml`](./.trivyignore.yaml) indicando CVE, justificación técnica y fecha de expiración aprobada.

### 6.2. Ejecución Local de Trivy

Puedes ejecutar los mismos análisis de CI en tu máquina usando Docker:

#### A. Escaneo del Sistema de Archivos (`fs`):
```bash
docker run --rm \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v "$(pwd):/work" \
  -w /work \
  aquasec/trivy:0.76.1 fs \
  --scanners vuln,misconfig,secret \
  --severity HIGH,CRITICAL \
  --ignore-unfixed \
  --exit-code 1 \
  .
```

#### B. Escaneo de Imágenes de Contenedor (`image`):
```bash
# 1. Construir las imágenes
docker build -f apps/api/Dockerfile -t api:local .
docker build -f apps/web/Dockerfile -t web:local .

# 2. Escanear las imágenes construidas
docker run --rm \
  -v /var/run/docker.sock:/var/run/docker.sock \
  aquasec/trivy:0.76.1 image \
  --severity HIGH,CRITICAL \
  --ignore-unfixed \
  --exit-code 1 \
  api:local

docker run --rm \
  -v /var/run/docker.sock:/var/run/docker.sock \
  aquasec/trivy:0.76.1 image \
  --severity HIGH,CRITICAL \
  --ignore-unfixed \
  --exit-code 1 \
  web:local
```

---

## 7. Guía de Puesta en Marcha: SonarQube

SonarQube analiza la calidad del código fuente, duplicación, code smells, cobertura y hotspots de seguridad.

### 7.1. Levantar SonarQube Local

Si aún no está corriendo, levanta una instancia comunitaria en Docker:

```bash
docker run -d --name sonarqube -p 9000:9000 sonarqube:community
```

* **URL de acceso**: `http://localhost:9000`
* **Credenciales por defecto**: Usuario `admin`, Contraseña `admin` (solicitará cambio al primer inicio).

### 7.2. Configuración del Proyecto y Token

1. En la barra superior, pulsa en **Create Project** > **Manually**.
2. Asigna la clave del proyecto (**Project Key**): `auditoria`.
3. Selecciona la opción **GitHub Actions**.
4. En el paso 1 (*Create GitHub Secrets*), pulsa **Generate a token**:
   - Nombre: `github-actions-token`.
   - Copia el token generado (este valor será tu `SONAR_TOKEN`).

### 7.3. Exponer SonarQube a GitHub Actions (Túnel Cloudflare)

> [!IMPORTANT]
> Los ejecutores (*runners*) de GitHub Actions corren en la nube y **no** pueden conectarse directamente a `http://localhost:9000` de tu equipo. Para habilitar la comunicación durante el pipeline:

Ejecuta en tu terminal el contenedor oficial de **Cloudflare Tunnel**:

```bash
sudo docker run --rm -it --network=host cloudflare/cloudflared:latest tunnel --url http://localhost:9000
```

En la salida de la terminal verás una URL pública HTTPS temporal, similar a:
```text
https://slot-stores-routine-tan.trycloudflare.com
```

### 7.4. Configurar Secretos en GitHub

En tu repositorio de GitHub:
1. Ve a **Settings** > **Secrets and variables** > **Actions**.
2. Crea o actualiza los dos siguientes secretos de repositorio (**Repository secrets**):
   - `SONAR_TOKEN`: El token generado en el paso 7.2.
   - `SONAR_HOST_URL`: La URL pública HTTPS generada por el túnel (ej. `https://xxxx.trycloudflare.com`).

> [!NOTE]
> Mantén la terminal con el comando del túnel de Cloudflare abierta mientras el flujo de GitHub Actions se encuentre en ejecución.

### 7.5. Configuración de Cobertura y Quality Gate

El archivo [`sonar-project.properties`](./sonar-project.properties) separa el código de producción de las pruebas y define las rutas de reporte:

```properties
sonar.projectKey=auditoria
sonar.sources=apps/api,apps/web/src
sonar.tests=apps/api
sonar.test.inclusions=**/*_test.go
sonar.exclusions=**/*_test.go,apps/api/internal/repository/**,apps/web/src/components/ui/**
sonar.coverage.exclusions=**/*_test.go,apps/web/**
sonar.go.coverage.reportPaths=coverage.out
sonar.javascript.lcov.reportPaths=apps/web/coverage/lcov.info
```

---

## 8. Verificaciones de Seguridad Local (Shift-Left)

Para verificar el cumplimiento antes de realizar commits o pushes:

```bash
# 1. Detectar secretos con Gitleaks
gitleaks detect --source . -v

# 2. Analizar vulnerabilidades de dependencias Go
cd apps/api && go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./... && cd ../..

# 3. Validar sintaxis y seguridad de Dockerfiles con Hadolint
docker run --rm -i hadolint/hadolint:v2.15.1 hadolint - < apps/api/Dockerfile
docker run --rm -i hadolint/hadolint:v2.15.1 hadolint - < apps/web/Dockerfile

# 4. Validar contratos OpenAPI con oasdiff
go run github.com/oasdiff/oasdiff@v1.35.0 breaking contracts/openapi.yaml contracts/openapi.yaml --fail-on ERR
```

---

## 9. Ejecución Local del Entorno de Desarrollo

### 9.1. Variables de Entorno

Copia el archivo de plantilla [`.env.example`](./.env.example) a `.env`:

```bash
cp .env.example .env
```

### 9.2. Ejecutar Pruebas Localmente

Las consultas de PostgreSQL se mantienen en `db/queries/`. Desde la raíz,
`make generate` regenera el paquete Go con sqlc v1.29.0. Si no tienes Make,
ejecuta `go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.29.0 generate`.

Para correr las pruebas unitarias y generar el reporte de cobertura, ejecuta los comandos siguientes. Para incluir la integración PostgreSQL, prepara una base dedicada de pruebas desde la raíz del repositorio:

```bash
export TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5433/auditoria_test?sslmode=disable'
go run github.com/pressly/goose/v3/cmd/goose@v3.24.1 -dir db/migrations postgres "$TEST_DATABASE_URL" up
```

Crea la base dedicada antes de ejecutar Goose. La prueba de integración escribe y borra eventos de prueba. Después, ejecuta la suite con la misma variable de entorno:

```bash
cd apps/api
go test -v -coverprofile=../../coverage.out ./...
cd ../..
```

### 9.3. Levantar Contenedores con Docker Compose

Para levantar el ecosistema completo (base de datos PostgreSQL, backend API y frontend React):

```bash
# Construir y levantar contenedores en segundo plano
docker compose up --build -d

# Ver registros en tiempo real
docker compose logs -f
```

* **Frontend SPA (Nginx):** `http://localhost:5181` (en desarrollo con Vite: `http://localhost:5173`, con proxy `/api` → `http://localhost:5180`)
* **Backend API:** `http://localhost:5180` (puerto interno `8080`; endpoints `/healthz`, `/readyz`, `/api/v1/eventos`, `/api/v1/tableros/*`, `/api/v1/registros/prueba`)
* **PostgreSQL:** `127.0.0.1:5433` (Base de datos actual: `tareas_db`, Usuario: `postgres`)
