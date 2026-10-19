import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { chmod, mkdtemp, readFile, rmdir, unlink, writeFile } from 'node:fs/promises'
import http from 'node:http'
import os from 'node:os'
import path from 'node:path'
import test from 'node:test'

/** A gallery child crash after startup makes the control process fail. */
test('a gallery child crash -> the control process exits with failure', async t => {
  const fixture = await startControl('crash')
  t.after(fixture.cleanup)

  const result = await within(fixture.closed, 3_000, 'control process did not report the child crash')

  assert.equal(result.code, 1)
  assert.match(result.stderr, /gallery exited unexpectedly.*"code":23/)
})

/** A signal with a cooperative gallery child stops the control process cleanly. */
test('a deliberate signal with clean child shutdown -> the control process exits cleanly', async t => {
  const fixture = await startControl('clean')
  t.after(fixture.cleanup)
  await waitForHealth(fixture.controlURL)

  fixture.child.kill('SIGTERM')
  const result = await within(fixture.closed, 3_000, 'control process did not stop cleanly')

  assert.equal(result.code, 0)
  assert.equal(result.signal, null)
  assert.equal(result.stderr, '')
})

/** A gallery killed by a signal cannot report completed cleanup. */
test('a gallery killed by SIGTERM -> control cleanup exits with failure', async t => {
  const fixture = await startControl('abrupt')
  t.after(fixture.cleanup)
  await waitForHealth(fixture.controlURL)

  fixture.child.kill('SIGTERM')
  const result = await within(fixture.closed, 3_000, 'control process did not stop')

  assert.equal(result.code, 1)
  assert.match(result.stderr, /gallery shutdown failed/)
})

/** A gallery child that ignores SIGTERM makes bounded cleanup fail. */
test('a child that ignores SIGTERM -> control cleanup kills it and exits with failure', async t => {
  const fixture = await startControl('stubborn')
  t.after(fixture.cleanup)
  await waitForHealth(fixture.controlURL)

  fixture.child.kill('SIGTERM')
  const result = await within(fixture.closed, 8_000, 'control cleanup exceeded its deadline')

  assert.equal(result.code, 1)
  assert.match(result.stderr, /gallery did not stop after SIGTERM/)
})

/** A signal during import makes a stuck import child fail control cleanup. */
test('a signal during a stuck import -> control cleanup kills it and exits with failure', async t => {
  const fixture = await startControl('import-stubborn')
  t.after(fixture.cleanup)
  await waitForHealth(fixture.controlURL)
  const request = fetch(fixture.controlURL.replace('/health', '/import'), { method: 'POST' })
    .catch(error => error)
  const deadline = Date.now() + 2_000
  let importReady = false
  while (Date.now() < deadline) {
    try {
      await readFile(fixture.importReady)
      importReady = true
      break
    } catch (error) {
      if (error.code !== 'ENOENT') throw error
    }
    await new Promise(resolve => setTimeout(resolve, 25))
  }
  assert.ok(importReady, 'import child did not install its signal handler')

  fixture.child.kill('SIGTERM')
  const result = await within(fixture.closed, 8_000, 'control import cleanup exceeded its deadline')
  await within(request, 1_000, 'control import request did not finish')

  assert.equal(result.code, 1)
  assert.match(result.stderr, /gallery import did not stop after SIGTERM/)
})

/** A failed import keeps the final control status unsuccessful. */
test('a failed import followed by clean shutdown -> the control process exits with failure', async t => {
  const fixture = await startControl('import-fail')
  t.after(fixture.cleanup)
  await waitForHealth(fixture.controlURL)

  const response = await fetch(fixture.controlURL.replace('/health', '/import'), { method: 'POST' })
  assert.equal(response.status, 500)
  fixture.child.kill('SIGTERM')
  const result = await within(fixture.closed, 3_000, 'control process did not preserve the import failure')

  assert.equal(result.code, 1)
})

/** A deliberate signal stops the inference fixture with a successful status. */
test('a deliberate signal -> the inference fixture exits cleanly', async t => {
  const fixture = await startInference()
  t.after(fixture.cleanup)
  await waitForHealth(fixture.url)

  fixture.child.kill('SIGTERM')
  const result = await within(fixture.closed, 2_000, 'inference fixture did not stop cleanly')

  assert.equal(result.code, 0)
  assert.equal(result.signal, null)
  assert.equal(result.stderr, '')
})

/** The 800 px previews the Go pipeline renders for the added and changed photos are known images. */
test('the rendered 800 px previews of the added and changed photos -> the inference fixture embeds them', async t => {
  const fixture = await startInference()
  t.after(fixture.cleanup)
  await waitForHealth(fixture.url)

  for (const [width, height] of [[534, 800], [800, 484]]) {
    const header = Buffer.alloc(32)
    header.set([0xff, 0xd8, 0xff, 0xc0, 0, 17, 8, height >> 8, height & 255, width >> 8, width & 255])
    const response = await fetch(new URL('/extract', fixture.url), { method: 'POST', body: header })
    assert.equal(response.status, 200, `${width}x${height}`)
  }
})

/** A listen error makes the inference fixture report failure. */
test('an occupied listen port -> the inference fixture exits with failure', async t => {
  const occupied = await occupyPort()
  t.after(occupied.close)
  const fixture = spawnFixture('tests/e2e/local-inference.mjs', [String(occupied.port)])
  t.after(fixture.cleanup)

  const result = await within(fixture.closed, 2_000, 'inference fixture did not report the listen error')

  assert.equal(result.code, 1)
  assert.match(result.stderr, /EADDRINUSE/)
})

// Helpers

const fakeGallery = `#!/usr/bin/env node
import http from 'node:http'
import { writeFileSync } from 'node:fs'

if (process.argv[2] === 'run') {
  if (process.env.FAKE_REVERIES_MODE === 'import-fail') {
    process.exit(23)
  } else {
    process.on('SIGTERM', () => {})
    setInterval(() => {}, 1_000)
    writeFileSync(process.env.FAKE_IMPORT_READY, String(process.pid))
  }
} else {
  const server = http.createServer((request, response) => {
    response.writeHead(request.url === '/health' ? 200 : 404)
    response.end()
  })

  server.listen(Number(process.env.FAKE_REVERIES_PORT), '127.0.0.1', () => {
    if (process.env.FAKE_REVERIES_MODE === 'crash') setTimeout(() => process.exit(23), 250)
  })

  if (process.env.FAKE_REVERIES_MODE === 'stubborn') {
    process.on('SIGTERM', () => {})
  } else if (process.env.FAKE_REVERIES_MODE !== 'abrupt') {
    process.on('SIGTERM', () => server.close(() => process.exit(0)))
  }
}
`

async function startControl(mode) {
  const directory = await mkdtemp(path.join(os.tmpdir(), 'reveries-harness-'))
  const galleryBin = path.join(directory, 'gallery.mjs')
  const configFile = path.join(directory, 'reveries.config.yml')
  const logFile = path.join(directory, 'gallery.log')
  const importReady = path.join(directory, 'import.ready')
  await writeFile(galleryBin, fakeGallery)
  await chmod(galleryBin, 0o700)
  await writeFile(configFile, '')
  const galleryPort = await freePort()
  const controlPort = await freePort()
  const child = spawn(process.execPath, [
    'tests/e2e/local-control.mjs',
    String(controlPort),
    `http://127.0.0.1:${galleryPort}/`,
    galleryBin,
    configFile,
    logFile,
  ], {
    cwd: process.cwd(),
    env: {
      ...process.env, FAKE_REVERIES_MODE: mode,
      FAKE_REVERIES_PORT: String(galleryPort), FAKE_IMPORT_READY: importReady,
    },
    stdio: ['ignore', 'ignore', 'pipe'],
  })
  const stderr = []
  child.stderr.on('data', chunk => stderr.push(chunk))
  const closed = childResult(child, stderr)
  return {
    child,
    closed,
    importReady,
    controlURL: `http://127.0.0.1:${controlPort}/health`,
    cleanup: async () => {
      if (child.exitCode === null && child.signalCode === null) {
        child.kill('SIGTERM')
        try {
          await within(closed, 6_000, 'control process resisted SIGTERM')
        } catch {
          child.kill('SIGKILL')
          await within(closed, 2_000, 'control process resisted SIGKILL')
          throw new Error('control process resisted SIGTERM')
        }
      }
      await removeFile(logFile)
      await removeFile(importReady)
      await unlink(configFile)
      await unlink(galleryBin)
      await rmdir(directory)
    },
  }
}

async function startInference() {
  const port = await freePort()
  const fixture = spawnFixture('tests/e2e/local-inference.mjs', [String(port)])
  return { ...fixture, url: `http://127.0.0.1:${port}/ready` }
}

function spawnFixture(script, args) {
  const child = spawn(process.execPath, [script, ...args], {
    cwd: process.cwd(),
    stdio: ['ignore', 'ignore', 'pipe'],
  })
  const stderr = []
  child.stderr.on('data', chunk => stderr.push(chunk))
  const closed = childResult(child, stderr)
  return {
    child,
    closed,
    cleanup: async () => {
      if (child.exitCode !== null || child.signalCode !== null) return
      child.kill('SIGTERM')
      try {
        await within(closed, 2_000, `${script} resisted SIGTERM`)
      } catch {
        child.kill('SIGKILL')
        await within(closed, 2_000, `${script} resisted SIGKILL`)
        throw new Error(`${script} resisted SIGTERM`)
      }
    },
  }
}

function childResult(child, stderr) {
  return new Promise((resolve, reject) => {
    child.once('error', reject)
    child.once('close', (code, signal) => resolve({
      code,
      signal,
      stderr: Buffer.concat(stderr).toString('utf8'),
    }))
  })
}

async function freePort() {
  const server = http.createServer()
  await within(new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', resolve)
  }), 1_000, 'test port did not open')
  const address = server.address()
  await within(new Promise((resolve, reject) => {
    server.close(error => error ? reject(error) : resolve())
  }), 1_000, 'test port did not close')
  return address.port
}

async function occupyPort() {
  const server = http.createServer()
  await within(new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', resolve)
  }), 1_000, 'occupied test port did not open')
  return {
    port: server.address().port,
    close: () => within(new Promise((resolve, reject) => {
      server.close(error => error ? reject(error) : resolve())
    }), 1_000, 'occupied test port did not close'),
  }
}

async function waitForHealth(url) {
  const deadline = Date.now() + 2_000
  let lastError
  while (Date.now() < deadline) {
    try {
      const response = await fetch(url, { signal: AbortSignal.timeout(250) })
      if (response.ok) return
      lastError = new Error(`health returned ${response.status}`)
    } catch (error) {
      lastError = error
    }
    await new Promise(resolve => setTimeout(resolve, 25))
  }
  throw new Error(`control process did not become healthy: ${lastError?.message}`)
}

function within(promise, milliseconds, message) {
  let timer
  const timeout = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error(message)), milliseconds)
  })
  return Promise.race([promise, timeout]).finally(() => clearTimeout(timer))
}

async function removeFile(filename) {
  try {
    await readFile(filename)
  } catch (error) {
    if (error.code === 'ENOENT') return
    throw error
  }
  await unlink(filename)
}
