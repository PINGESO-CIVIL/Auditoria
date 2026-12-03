import { spawn, spawnSync } from 'node:child_process'
import net from 'node:net'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const contractsDir = path.join(root, 'contracts', 'externos')
const apiDir = path.join(root, 'apps', 'api')
const pnpm = process.platform === 'win32' ? 'pnpm.cmd' : 'pnpm'

const mocks = [
  ['PRISM_BOOKING_URL', 'booking.yaml', 4010],
  ['PRISM_FORMULARIOS_URL', 'formularios.yaml', 4011],
  ['PRISM_GESTOR_INFORMACION_URL', 'gestor-de-info.yaml', 4012],
  ['PRISM_GESTOR_DOCUMENTAL_URL', 'gestor-documental.yaml', 4013],
  ['PRISM_PLANTILLAS_URL', 'plantilla-reporte.yaml', 4014],
  ['PRISM_NOTIFICACIONES_URL', 'notificaciones.yaml', 4015],
  ['PRISM_EXTRACTOR_OCR_URL', 'extractor-ocr.yaml', 4016],
  ['PRISM_REPORTES_URL', 'reportes.yaml', 4017],
  ['PRISM_USUARIOS_ROLES_URL', 'usuarios-roles.yaml', 4018],
]

const processes = []

function waitForPort(port, timeoutMs = 15000) {
  return new Promise((resolve, reject) => {
    const started = Date.now()
    const attempt = () => {
      const socket = net.createConnection({ host: '127.0.0.1', port })
      socket.once('connect', () => {
        socket.destroy()
        resolve()
      })
      socket.once('error', () => {
        socket.destroy()
        if (Date.now() - started >= timeoutMs) {
          reject(new Error(`Prism no abrió el puerto ${port} dentro del tiempo esperado`))
          return
        }
        setTimeout(attempt, 150)
      })
    }
    attempt()
  })
}

function stopMocks() {
  for (const child of processes) {
    if (!child.killed) child.kill()
  }
}

try {
  for (const [, contract, port] of mocks) {
    const child = spawn(
      pnpm,
      [
        '--dir',
        'apps/web',
        'exec',
        'prism',
        'mock',
        path.relative(path.join(root, 'apps', 'web'), path.join(contractsDir, contract)),
        '--host',
        '127.0.0.1',
        '--port',
        String(port),
      ],
      { cwd: root, env: process.env, stdio: 'inherit', shell: process.platform === 'win32' },
    )
    processes.push(child)
  }

  await Promise.all(mocks.map(([, , port]) => waitForPort(port)))

  const env = { ...process.env }
  for (const [name, , port] of mocks) env[name] = `http://127.0.0.1:${port}`

  const result = spawnSync(
    'go',
    ['test', './internal/client', '-run', 'TestGeneratedClientsAgainstPrism', '-count=1'],
    { cwd: apiDir, env, stdio: 'inherit', shell: process.platform === 'win32' },
  )
  process.exitCode = result.status ?? 1
} finally {
  stopMocks()
}
