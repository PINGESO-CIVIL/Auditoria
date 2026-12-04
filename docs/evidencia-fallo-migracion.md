# Evidencia: fallo de migración bloquea el inicio

Verificación local realizada el 4 de diciembre de 2026 en `branch2`, con los
cambios del árbol de trabajo. Se usó una copia temporal de `docker-compose.yaml`
con la misma cadena de dependencias `postgres` → `migrate` → `seed` → `backend`,
nombres, puertos y volumen separados, y una base PostgreSQL 17.11 nueva.

Se montó exclusivamente en el contenedor de migración un archivo temporal
`00004_forced_failure.sql` con la sentencia `SELECT 1 / 0;`. Las migraciones del
repositorio no se modificaron. El comando equivalente fue:

```text
docker compose -p codex-auditoria-migration-fail -f <compose-temporal> up -d --build backend
```

## Resultado

PostgreSQL alcanzó el estado `running healthy`. Goose aplicó las migraciones
00001, 00002 y 00003, y falló en la 00004 temporal:

```text
ERROR 00004_forced_failure.sql: ERROR: division by zero (SQLSTATE 22012)
service "migrate" didn't complete successfully: exit 1
compose up exit code: 1
```

Al inspeccionar los contenedores inmediatamente después del fallo se obtuvo:

| Servicio | Estado | Inicio |
|:---|:---|:---|
| postgres | running, healthy | Iniciado |
| migrate | exited, código 1 | Ejecutado y fallido |
| seed | created | Nunca iniciado (`StartedAt` cero) |
| backend | created | Nunca iniciado (`StartedAt` cero) |

Compose creó los contenedores dependientes, pero no los inició: el fallo de
`migrate` bloqueó `seed` y, por esa dependencia, el backend. El proyecto, volumen,
imágenes y archivos temporales se eliminaron al terminar. Este resultado cubre
el fallo SQL inducido en una base nueva; no sustituye el pipeline del commit de
entrega.