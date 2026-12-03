import { useMemo, useState } from 'react'
import { useDashboard } from '../features/dashboard/use-dashboard.js'

const formatoFecha = new Intl.DateTimeFormat('es-CL', {
  day: '2-digit',
  month: 'short',
  hour: '2-digit',
  minute: '2-digit',
})

function initials(value = '') {
  return (
    value
      .split(/[-\s_]+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((part) => part[0].toUpperCase())
      .join('') || 'EV'
  )
}

function toRow(event) {
  return {
    id: event.event_id,
    fecha: event.timestamp,
    servicio: event.service,
    iniciales: initials(event.service),
    tipo: event.event_type,
    mensaje: event.message,
    nivel: event.level,
  }
}

export default function DashboardAuditoria() {
  const { events, summary, loading, error, reload } = useDashboard()
  const [busqueda, setBusqueda] = useState('')
  const [filtroNivel, setFiltroNivel] = useState('Todos')
  const rows = useMemo(() => events.map(toRow), [events])

  const eventosFiltrados = useMemo(() => {
    const consulta = busqueda.trim().toLocaleLowerCase('es-CL')
    return rows.filter((evento) => {
      const texto = [evento.servicio, evento.tipo, evento.mensaje, evento.id]
        .join(' ')
        .toLocaleLowerCase('es-CL')
      return (
        texto.includes(consulta) &&
        (filtroNivel === 'Todos' || evento.nivel === filtroNivel)
      )
    })
  }, [busqueda, filtroNivel, rows])

  const total = summary?.total_events ?? events.length
  const errores =
    summary?.by_level
      ?.filter((item) => ['error', 'fatal'].includes(item.key))
      .reduce((totalCount, item) => totalCount + item.count, 0) ?? 0
  const servicios =
    summary?.by_service?.length ?? new Set(events.map((e) => e.service)).size
  const informativos = summary?.by_level?.find((item) => item.key === 'info')?.count ?? 0

  return (
    <main className="dashboard">
      <div className="contenido">
        <section className="encabezado">
          <div>
            <p className="sobretitulo">MICROSERVICIO DE AUDITORÍA</p>
            <h1>Panel de auditoría</h1>
          </div>
          <span className="periodo">
            <span className="punto-verde" aria-hidden="true" />
            Últimos 7 días
          </span>
        </section>

        <aside className="aviso-demo" aria-label="Estado de integración">
          <span className="aviso-icono" aria-hidden="true">
            i
          </span>
          <p>
            Los datos se obtienen de <code>/api/v1/eventos</code> y de los endpoints
            agregados del backend.
          </p>
        </aside>

        {error && (
          <div className="estado-error" role="alert">
            <p>No se pudo cargar la auditoría: {error}</p>
            <button className="boton-actualizar" type="button" onClick={reload}>
              Reintentar
            </button>
          </div>
        )}

        <section className="indicadores" aria-label="Resumen de actividad">
          <article className="tarjeta-indicador">
            <span className="indicador-icono icono-azul" aria-hidden="true">
              ↗
            </span>
            <p className="indicador-etiqueta">Eventos registrados</p>
            <p className="indicador-valor">{loading ? '—' : total}</p>
            <p className="indicador-nota">En los últimos 7 días</p>
          </article>
          <article className="tarjeta-indicador">
            <span className="indicador-icono icono-verde" aria-hidden="true">
              ✓
            </span>
            <p className="indicador-etiqueta">Eventos informativos</p>
            <p className="indicador-valor">{loading ? '—' : informativos}</p>
            <p className="indicador-nota">Nivel info</p>
          </article>
          <article className="tarjeta-indicador">
            <span className="indicador-icono icono-ambar" aria-hidden="true">
              !
            </span>
            <p className="indicador-etiqueta">Errores y fallos</p>
            <p className="indicador-valor">{loading ? '—' : errores}</p>
            <p className="indicador-nota">Niveles error y fatal</p>
          </article>
          <article className="tarjeta-indicador">
            <span className="indicador-icono icono-violeta" aria-hidden="true">
              ◉
            </span>
            <p className="indicador-etiqueta">Servicios activos</p>
            <p className="indicador-valor">{loading ? '—' : servicios}</p>
            <p className="indicador-nota">Con actividad registrada</p>
          </article>
        </section>

        <section className="panel-eventos" id="eventos">
          <div className="panel-encabezado">
            <div>
              <h2>Actividad reciente</h2>
              <p>Eventos persistidos en PostgreSQL</p>
            </div>
            <div className="acciones-logs">
              <span className="contador-eventos">{eventosFiltrados.length} eventos</span>
              <button
                className="boton-actualizar"
                type="button"
                onClick={reload}
                disabled={loading}
              >
                Actualizar
              </button>
            </div>
          </div>

          <div className="filtros">
            <label className="busqueda">
              <span className="busqueda-icono" aria-hidden="true">
                ⌕
              </span>
              <span className="solo-lectores">Buscar eventos</span>
              <input
                type="search"
                value={busqueda}
                onChange={(event) => setBusqueda(event.target.value)}
                placeholder="Buscar servicio, tipo o mensaje..."
              />
            </label>
            <label className="filtro-resultado">
              <span className="solo-lectores">Filtrar por nivel</span>
              <select
                value={filtroNivel}
                onChange={(event) => setFiltroNivel(event.target.value)}
              >
                <option>Todos</option>
                <option>debug</option>
                <option>info</option>
                <option>warn</option>
                <option>error</option>
                <option>fatal</option>
              </select>
            </label>
          </div>

          {loading && (
            <p className="estado-carga" role="status">
              Cargando eventos desde la API...
            </p>
          )}
          {!loading && (
            <div className="tabla-contenedor">
              <table>
                <thead>
                  <tr>
                    <th scope="col">Evento</th>
                    <th scope="col">Servicio</th>
                    <th scope="col">Tipo</th>
                    <th scope="col">Mensaje</th>
                    <th scope="col">Nivel</th>
                  </tr>
                </thead>
                <tbody>
                  {eventosFiltrados.map((evento) => (
                    <tr key={evento.id}>
                      <td>
                        <span className="evento-id">{evento.id}</span>
                        <time className="evento-fecha" dateTime={evento.fecha}>
                          {formatoFecha.format(new Date(evento.fecha))}
                        </time>
                      </td>
                      <td>
                        <span className="usuario-celda">
                          <span className="usuario-iniciales" aria-hidden="true">
                            {evento.iniciales}
                          </span>
                          {evento.servicio}
                        </span>
                      </td>
                      <td className="accion-celda">{evento.tipo}</td>
                      <td className="recurso-celda">{evento.mensaje}</td>
                      <td>
                        <span className={`etiqueta-resultado nivel-${evento.nivel}`}>
                          {evento.nivel}
                        </span>
                      </td>
                    </tr>
                  ))}
                  {eventosFiltrados.length === 0 && (
                    <tr>
                      <td className="sin-resultados" colSpan="5">
                        No hay eventos que coincidan con los filtros.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          )}
        </section>

        <footer className="pie-dashboard">
          <span>Auditoría · Datos persistidos</span>
          <span>La vista se actualiza bajo demanda</span>
        </footer>
      </div>
    </main>
  )
}
