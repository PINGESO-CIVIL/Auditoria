# React + Vite

La vista general consulta los eventos y métricas persistidos por Auditoría. La
pestaña **Eventos de auditoría** consulta `GET /api/v1/eventos?limit=100`, muestra
los 100 eventos más recientes, permite filtrarlos por nivel o texto y actualiza la
lista cada segundo. Los datos provienen de PostgreSQL.
Desde la raíz del repositorio:

```bash
pnpm install --frozen-lockfile
pnpm --filter frontend dev
```

El servidor de desarrollo reenvía `/api` al backend local publicado en `http://localhost:5180`.
Para compilar la aplicación, ejecuta `pnpm --filter frontend build`.
