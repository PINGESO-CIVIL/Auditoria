# Evidencia: filtros de fecha y línea de tiempo

Verificación local realizada el 4 de diciembre de 2026 en `branch2`, con los
cambios presentes en el árbol de trabajo. Se construyó la API desde el Dockerfile
del repositorio y se levantaron dos instancias contra una base PostgreSQL 17.11
nueva y aislada, migrada con Goose. La autenticación estaba desactivada en el
entorno de desarrollo; esta verificación trata los resultados temporales.

## Zonas efectivas

La imagen Alpine de la API no contiene por defecto los archivos de zonas: al
iniciar la prueba, `TZ=Pacific/Auckland` resultó en UTC. Para ejecutar la
comparación se montó **solo en el entorno temporal** la base de zonas distribuida
con Go 1.26.11 en `/usr/share/zoneinfo`. Un programa Go auxiliar, ejecutado en
cada contenedor con la misma configuración, confirmó para el 4 de diciembre:

```text
TZ=UTC              UTC UTC +0
TZ=Pacific/Auckland Pacific/Auckland NZDT +46800
```

Por tanto, la coincidencia siguiente corresponde al entorno con esa base de
zonas montada; no demuestra que la imagen sin ella aplique Auckland.

## Datos y consultas

Se insertaron cinco eventos mediante `POST /api/v1/eventos/lotes` (HTTP 202) y se
comprobó que PostgreSQL guardó cinco filas. Sus timestamps UTC fueron:

| Identificador del caso | Timestamp | Nivel |
|:---|:---|:---|
| fuera_antes | 2026-01-01T23:59:59Z | info |
| limite_inicio | 2026-01-02T00:00:00Z | info |
| interior | 2026-01-02T00:45:00Z | error |
| limite_fin | 2026-01-02T01:00:00Z | info |
| fuera_despues | 2026-01-02T01:00:01Z | info |

En ambas instancias se consultó el rango inclusivo `from=2026-01-02T00:00:00Z`
y `to=2026-01-02T01:00:00Z` en:

- `GET /api/v1/eventos` con `limit=100`.
- `GET /api/v1/tableros/linea-tiempo` con `interval=hour` y `group_by=level`.
- `GET /api/v1/tableros/linea-tiempo` con `interval=day` y `group_by=none`.

## Resultado comparado

Las respuestas fueron HTTP 200 en ambas zonas. Se compararon las respuestas de
línea de tiempo y, para el listado, los tipos de evento en su orden, omitiendo
UUID y fechas de recepción generados. Los resultados fueron idénticos y se
comprobaron contra los siguientes valores esperados:

```text
Filtro: limite_fin, interior, limite_inicio
Hora, error: 2026-01-02T00:00:00Z = 1
Hora, info:  2026-01-02T00:00:00Z = 1; 2026-01-02T01:00:00Z = 1
Día, all:    2026-01-02T00:00:00Z = 3
UTC vs Pacific/Auckland: coinciden
```

Los eventos justo antes y después del intervalo quedaron fuera; los dos límites
quedaron incluidos. La base de datos y los contenedores de la prueba se eliminaron
al finalizar. Esta comparación cubre estos casos, intervalos y rango; no abarca
todas las combinaciones posibles de fechas y filtros.

## Repetición con imagen corregida y sin montajes

El 4 de diciembre de 2026 se reconstruyó la imagen de la API con los datos de
zonas incluidos en la distribución Go 1.26.11 que estaba fijada en el Dockerfile en esa fecha. Se
levantaron dos contenedores de API sin montajes y una base PostgreSQL 17.11
nueva, migrada con Goose. Un ejecutable Go auxiliar copiado temporalmente dentro
de cada contenedor confirmó la zona efectiva para el 4 de diciembre:

```text
TZ=UTC              UTC UTC +0
TZ=Pacific/Auckland Pacific/Auckland NZDT +46800
Montajes en cada contenedor API: 0
```

Se repitieron las consultas y los cinco eventos de las secciones anteriores.
El lote devolvió 202 y PostgreSQL confirmó cinco filas. En ambas zonas el filtro
seleccionó `limite_fin, interior, limite_inicio`; los buckets horarios por nivel
fueron `error: 00:00=1`, `info: 00:00=1, 01:00=1`, y el bucket diario
`all: 00:00=3`. Todos los timestamps de buckets están expresados en UTC y ambas
respuestas coincidieron con los valores esperados y entre sí.

La autenticación estaba desactivada en el entorno de prueba. Los contenedores,
la base aislada y el ejecutable auxiliar fueron eliminados al finalizar.
