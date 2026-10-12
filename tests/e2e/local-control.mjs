import { spawn } from 'node:child_process'
import { closeSync, openSync } from 'node:fs'
import http from 'node:http'

const [controlPortText, galleryURL, galleryBin, configFile, logFile] = process.argv.slice(2)
const controlPort = Number(controlPortText)
if (!Number.isInteger(controlPort) || !galleryURL || !galleryBin || !configFile || !logFile) {
  console.error('Failed: usage: local-control.mjs <port> <gallery-url> <gallery-bin> <config> <log>')
  process.exit(1)
}

const fetchTimeout = 1_000
const galleryStartTimeout = 10_000
const importTimeout = 60_000
const shutdownTimeout = 5_000

let gallery
let galleryClosed
let galleryExit
let importTask
let stoppingGallery = false
let stopping = false
let operationFailed = false
let shutdownPromise

const wait = milliseconds => new Promise(resolve => setTimeout(resolve, milliseconds))

const within = (promise, milliseconds, message) => {
  let timer
  const timeout = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error(message)), milliseconds)
  })
  return Promise.race([promise, timeout]).finally(() => clearTimeout(timer))
}

const childResult = child => new Promise(resolve => {
  let settled = false
  const finish = result => {
    if (settled) return
    settled = true
    resolve(result)
  }
  child.once('error', error => finish({ error: String(error.message || error) }))
  child.once('close', (code, signal) => finish({ code, signal }))
})

const terminate = async (child, closed, name) => {
  if (!child.kill('SIGTERM')) throw new Error(`${name} could not receive SIGTERM`)
  try {
    return await within(closed, shutdownTimeout, `${name} did not stop after SIGTERM`)
  } catch (error) {
    if (!child.kill('SIGKILL')) throw error
    await within(closed, shutdownTimeout, `${name} did not stop after SIGKILL`)
    throw error
  }
}

const waitForGallery = async () => {
  const deadline = Date.now() + galleryStartTimeout
  let lastError
  while (Date.now() < deadline) {
    if (galleryExit !== undefined) throw new Error(`gallery exited: ${JSON.stringify(galleryExit)}`)
    try {
      const response = await fetch(new URL('health', galleryURL), {
        signal: AbortSignal.timeout(fetchTimeout),
      })
      if (response.ok) return
      lastError = new Error(`health returned ${response.status}`)
    } catch (error) {
      lastError = error
    }
    await wait(Math.min(100, Math.max(0, deadline - Date.now())))
  }
  throw new Error(`gallery did not answer ${galleryURL}: ${lastError?.message || 'deadline expired'}`)
}

const startGallery = async () => {
  galleryExit = undefined
  const descriptor = openSync(logFile, 'a')
  gallery = spawn(galleryBin, [
    'serve', '--config', configFile,
    '--no-import-sources', '--no-watch-sources',
  ], {
    env: process.env,
    stdio: ['ignore', descriptor, descriptor],
  })
  closeSync(descriptor)
  galleryClosed = childResult(gallery)
  galleryClosed.then(result => {
    galleryExit = result
    if (!stoppingGallery && !stopping) {
      void shutdown(1, new Error(`gallery exited unexpectedly: ${JSON.stringify(result)}`))
    }
  })
  await waitForGallery()
  return gallery.pid
}

const stopGallery = async () => {
  if (!gallery || galleryExit !== undefined) {
    throw new Error(`gallery is not running: ${JSON.stringify(galleryExit)}`)
  }
  stoppingGallery = true
  try {
    const result = await terminate(gallery, galleryClosed, 'gallery')
    const clean = result.code === 0 && !result.signal && !result.error
    if (!clean) throw new Error(`gallery shutdown failed: ${JSON.stringify(result)}`)
  } finally {
    stoppingGallery = false
  }
}

const stopImport = () => {
  if (!importTask) return undefined
  if (!importTask.stopping) {
    importTask.stopping = terminate(importTask.child, importTask.closed, 'gallery import')
  }
  return importTask.stopping
}

const runImport = async () => {
  const child = spawn(galleryBin, ['run', 'import', '--config', configFile], {
    env: process.env,
    stdio: ['ignore', 'pipe', 'pipe'],
  })
  const chunks = []
  child.stdout.on('data', chunk => chunks.push(chunk))
  child.stderr.on('data', chunk => chunks.push(chunk))
  const closed = childResult(child)
  const task = { child, closed, stopping: undefined }
  importTask = task
  let result
  try {
    result = await within(closed, importTimeout, 'gallery import timed out')
  } catch (error) {
    try {
      await stopImport()
    } catch (terminationError) {
      throw new Error(`${error.message}; ${terminationError.message}`)
    }
    throw error
  } finally {
    if (importTask === task) importTask = undefined
  }
  return { ...result, output: Buffer.concat(chunks).toString('utf8') }
}

const send = (response, status, body) => {
  const data = JSON.stringify(body)
  response.writeHead(status, {
    'content-type': 'application/json',
    'content-length': Buffer.byteLength(data),
  })
  response.end(data)
}

let busy = false
const handle = async (request, response) => {
  if (request.method === 'GET' && request.url === '/health') {
    const running = !!gallery && galleryExit === undefined
    return send(response, running ? 200 : 503, {
      running,
      pid: running ? gallery.pid : null,
      exit: galleryExit || null,
    })
  }
  if (busy) return send(response, 409, { error: 'control operation in progress' })
  busy = true
  try {
    if (request.method === 'POST' && request.url === '/restart') {
      const previous = gallery.pid
      await stopGallery()
      const pid = await startGallery()
      return send(response, 200, { previous, pid })
    }
    if (request.method === 'POST' && request.url === '/import') {
      const result = await runImport()
      if (result.code !== 0 || result.signal || result.error) operationFailed = true
      return send(response, result.code === 0 && !result.signal && !result.error ? 200 : 500, result)
    }
    return send(response, 404, { error: 'not found' })
  } catch (error) {
    operationFailed = true
    if (response.headersSent) return response.destroy(error)
    return send(response, 500, { error: String(error.message || error) })
  } finally {
    busy = false
  }
}

const server = http.createServer((request, response) => {
  void handle(request, response).catch(error => {
    operationFailed = true
    response.destroy(error)
  })
})

const closeServer = async () => {
  if (!server.listening) return
  const closed = new Promise((resolve, reject) => {
    server.close(error => error ? reject(error) : resolve())
    server.closeAllConnections()
  })
  await within(closed, shutdownTimeout, 'control server did not stop')
}

const shutdown = (status, error) => {
  if (shutdownPromise) return shutdownPromise
  shutdownPromise = (async () => {
    stopping = true
    let failed = status !== 0 || operationFailed
    if (error) console.error(`Failed: ${error.message || error}`)
    if (importTask) {
      try {
        await stopImport()
      } catch (stopError) {
        failed = true
        console.error(`Failed: ${stopError.message || stopError}`)
      }
    }
    if (gallery && galleryExit === undefined) {
      try {
        await stopGallery()
      } catch (stopError) {
        failed = true
        console.error(`Failed: ${stopError.message || stopError}`)
      }
    }
    try {
      await closeServer()
    } catch (closeError) {
      failed = true
      console.error(`Failed: ${closeError.message || closeError}`)
    }
    process.exit(failed ? 1 : 0)
  })()
  return shutdownPromise
}

process.on('SIGINT', () => void shutdown(0))
process.on('SIGTERM', () => void shutdown(0))
process.on('uncaughtException', error => void shutdown(1, error))
process.on('unhandledRejection', error => void shutdown(1, error))

try {
  await startGallery()
  await within(new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(controlPort, '127.0.0.1', resolve)
  }), shutdownTimeout, 'control server did not start')
  server.removeAllListeners('error')
  server.on('error', error => void shutdown(1, error))
} catch (error) {
  await shutdown(1, error)
}
