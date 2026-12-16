# Evidencia E2E de atomicidad de lotes

Prueba ejecutada el 3 de diciembre de 2026 en `branch2`, sobre el commit
`9a707dd` con `TestAtomicidadLotes` en el árbol de trabajo. Se compiló la API
con Go 1.26.11 y se usó una base PostgreSQL 17.11 aislada por ejecución,
con las migraciones Goose 00001 y 00002 aplicadas.

```powershell
go test -count=1 -v ./e2e -run '^TestAtomicidadLotes$'
```

El comando se ejecutó desde `apps/api` con `E2E_DATABASE_URL` configurada.
La segunda fila del lote incumple la restricción de prueba `e2e_rechazo`.

## Sin transacción

Se usó temporalmente la conexión directa para ejecutar las inserciones.
PostgreSQL rechazó la segunda fila con SQLSTATE `23514`. La API devolvió
`500` y el E2E terminó con código `1` al detectar la primera fila persistida.

```text
=== RUN   TestAtomicidadLotes
    atomicidad_test.go:106: filas persistidas: 1, se esperaban 0
--- FAIL: TestAtomicidadLotes (1.38s)
```

## Con la transacción restaurada

Se repitió la prueba sobre otra base temporal. El lote rechazado dejó cero
filas y el lote de control persistió dos. El comando terminó con código `0`.

```text
=== RUN   TestAtomicidadLotes
--- PASS: TestAtomicidadLotes (1.34s)
PASS
```

Se comprobó con Git que `postgres_event_store.go` quedó idéntico a `HEAD`.

## Comparación con el golden

El E2E compara el estado HTTP, los campos estables de la respuesta y las
filas persistidas contra `apps/api/e2e/testdata/atomicidad_lotes.golden.json`.
El reporte omite IDs, fechas y otros valores generados durante la ejecución.

La comparación pasó contra la API real y PostgreSQL. Al cambiar temporalmente
`accepted_count` de 2 a 3 en el golden, el comando terminó con código 1 y
mostró «el reporte difiere del golden», con 3 esperados y 2 obtenidos.
El valor esperado quedó restaurado a 2.

## Ejecución en UTC y Pacific/Auckland

El 3 de diciembre de 2026 se ejecutó el mismo E2E dos veces en Linux dentro de
Docker, con Go 1.26.11 y PostgreSQL 17.11 migrado con Goose. El proceso de la
API heredó `TZ` de cada ejecución. Se montó el código en modo de solo lectura.

```text
TZ=UTC
UTC/+0000
=== RUN   TestAtomicidadLotes
--- PASS: TestAtomicidadLotes (5.06s)
PASS

TZ=Pacific/Auckland
NZDT/+1300
=== RUN   TestAtomicidadLotes
--- PASS: TestAtomicidadLotes (0.68s)
PASS
```

Ambas ejecuciones coincidieron con el mismo golden de atomicidad. Su SHA-256
fue `db6c2914689ee75d4f9e94181506131d4417c626881a5876b9bf1e826b530f3d`.
