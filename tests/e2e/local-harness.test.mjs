import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { chmod, mkdir, mkdtemp, readFile, readdir, rmdir, unlink, writeFile } from 'node:fs/promises'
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

/** The default Make selection excludes the disposable users suite. */
test('default e2e selection -> Playwright receives only shared gallery specs', async t => {
  const directory = await mkdtemp(path.join(os.tmpdir(), 'reveries-make-'))
  t.after(() => removeDirectory(directory))
  const playwright = path.join(directory, 'playwright')
  await writeFile(playwright, `#!/usr/bin/env node
console.log(JSON.stringify(process.argv.slice(2)))
`)
  await chmod(playwright, 0o700)
  const result = await runCommand('make', [
    '--no-print-directory', 'e2e', `PLAYWRIGHT_BIN=${playwright}`,
  ])
  assert.equal(result.code, 0, result.stderr)
  const args = JSON.parse(result.stdout.trim().split('\n').at(-1))
  assert.deepEqual(args, [
    'test', 'specs/admin.spec.js', 'specs/api.spec.js', 'specs/auth.spec.js',
    'specs/events.spec.js', 'specs/mcp.spec.js', 'specs/ml.spec.js',
    'specs/phone.spec.js', 'specs/prefix.spec.js', 'specs/search.spec.js',
    'specs/webapp.spec.js',
  ])
})

/** The bundle runner stops a child and its descendant when both ignore SIGTERM. */
test('bundle descendants ignore shutdown -> the Make timeout kills both', async t => {
  const directory = await mkdtemp(path.join(os.tmpdir(), 'reveries-timeout-'))
  t.after(() => removeDirectory(directory))
  await mkdir(path.join(directory, 'scripts'))
  await writeFile(path.join(directory, 'Makefile'), await readFile('Makefile'))
  await writeFile(path.join(directory, 'scripts/image.mk'), '')
  const script = path.join(directory, 'scripts/bundle.sh')
  await writeFile(script, `#!/usr/bin/env node
const { spawn } = require('node:child_process')
const { writeFileSync } = require('node:fs')
const child = spawn(process.execPath, ['-e',
  "process.on('SIGTERM', () => {}); setInterval(() => {}, 1000)"],
  { stdio: 'ignore' })
writeFileSync('child-pid', String(child.pid))
process.on('SIGTERM', () => {})
setInterval(() => {}, 1000)
`)
  await chmod(script, 0o700)
  const timeout = path.join(directory, 'timeout')
  await writeFile(timeout, `#!/usr/bin/env node
const fs = require('node:fs')
const { spawnSync } = require('node:child_process')
const args = process.argv.slice(2)
fs.writeFileSync('timeout-args.json', JSON.stringify(args))
const shortened = args.map(arg => {
  if (arg === '--kill-after=5s') return '--kill-after=0.2s'
  if (arg === '10m') return '0.5s'
  return arg
})
const result = spawnSync('/usr/bin/timeout', shortened, { stdio: 'inherit' })
process.exit(result.status ?? (result.signal === 'SIGKILL' ? 137 : 1))
`)
  await chmod(timeout, 0o700)
  const result = await runCommand('make', ['bundle'], {
    cwd: directory,
    env: { ...process.env, PATH: `${directory}:${process.env.PATH}` },
  })
  const pid = Number(await readFile(path.join(directory, 'child-pid'), 'utf8'))
  let running = false
  try {
    const status = await readFile(`/proc/${pid}/stat`, 'utf8')
    running = !status.slice(status.lastIndexOf(')') + 2).startsWith('Z ')
  } catch (error) {
    if (error.code !== 'ENOENT') throw error
  }
  if (running) process.kill(pid, 'SIGKILL')
  assert.equal(result.code, 2, result.stderr)
  assert.match(result.stderr, /Error 137/)
  assert.deepEqual(JSON.parse(await readFile(
    path.join(directory, 'timeout-args.json'), 'utf8')),
  ['--kill-after=5s', '10m', './scripts/bundle.sh'])
  assert.equal(running, false, 'the bundle descendant survived its deadline')
})

/** Missing credentials or mutation permission fail explicit users collection. */
test('users selection without prerequisites -> collection fails', async t => {
  const env = {
    ...process.env, AUTH_REVERIES_URL: 'http://127.0.0.1:1/',
    AUTH_REVERIES_USER: 'owner', AUTH_REVERIES_PASSWORD: 'owner-e2e',
    AUTH_AGENT_USER: 'agent', AUTH_AGENT_PASSWORD: 'agent-e2e',
    LOCAL_MUTATIONS: '1',
  }
  for (const name of [
    'AUTH_REVERIES_URL', 'AUTH_REVERIES_USER', 'AUTH_REVERIES_PASSWORD',
    'AUTH_AGENT_USER', 'AUTH_AGENT_PASSWORD', 'LOCAL_MUTATIONS',
  ]) {
    await t.test(name, async () => {
      const result = await runCommand('./node_modules/.bin/playwright', [
        'test', 'specs/users.spec.js', '--list', '--reporter=line',
      ], { cwd: path.join(process.cwd(), 'tests/e2e'),
        env: { ...env, [name]: '' } })
      assert.equal(result.code, 1)
      assert.match(result.stdout + result.stderr,
        new RegExp(`${name}.*required`))
    })
  }
  const result = await runCommand('./node_modules/.bin/playwright', [
    'test', 'specs/users.spec.js', '--list', '--reporter=line',
  ], { cwd: path.join(process.cwd(), 'tests/e2e'), env })
  assert.equal(result.code, 0, result.stderr)
  assert.match(result.stdout, /Total: 2 tests in 1 file/)
})

/** Bundle builds stamp the CI creator only for GitHub Actions. */
test('local and CI bundle builds -> linker metadata follows the builder', async t => {
  for (const ci of ['', 'false', 'true']) {
    const fixture = await bundleFixture(t, 'ready', ci)
    const result = await runCommand('bash', ['scripts/bundle.sh'], fixture.options)
    assert.equal(result.code, 0, result.stderr)
    const args = JSON.parse(await readFile(fixture.buildArgs, 'utf8'))
    const ldflags = args.find(arg => arg.startsWith('-ldflags='))
    assert.ok(ldflags.includes('main.buildCommit=fixture-commit'))
    assert.ok(ldflags.includes('main.buildCreated=2026-10-25T00:00:00Z'))
    assert.equal(ldflags.includes('main.buildCreatedBy=github-actions'),
      ci === 'true')
  }
})

/** A server that accepts HTTP without replying cannot stall bundle requests. */
test('stalled bundle HTTP requests -> health and root checks fail by deadline', async t => {
  for (const mode of ['health', 'root']) {
    const fixture = await bundleFixture(t, mode, '')
    const started = Date.now()
    const result = await runCommand('bash', ['scripts/bundle.sh'], fixture.options)
    const elapsed = Date.now() - started
    assert.notEqual(result.code, 0, result.stderr)
    const requests = (await readFile(fixture.requests, 'utf8')).trim().split('\n')
    assert.ok(requests.includes(mode === 'health' ? '/health' : '/'))
    assert.ok(elapsed < (mode === 'health' ? 5_000 : 8_000),
      `${mode} request took ${elapsed}ms`)
    if (mode === 'root') assert.match(result.stderr, /Operation timed out/)
  }
})

// Helpers

async function runCommand(command, args, options = {}) {
  const child = spawn(command, args, {
    cwd: process.cwd(), stdio: ['ignore', 'pipe', 'pipe'], ...options,
  })
  const stdout = []
  const stderr = []
  child.stdout.on('data', chunk => stdout.push(chunk))
  child.stderr.on('data', chunk => stderr.push(chunk))
  try {
    return await within(childResult(child, stderr, stdout), 12_000,
      `${command} exceeded the harness deadline`)
  } finally {
    if (child.exitCode === null && child.signalCode === null) child.kill('SIGKILL')
  }
}

async function bundleFixture(t, mode, ci) {
  const directory = await mkdtemp(path.join(os.tmpdir(), 'reveries-bundle-'))
  t.after(() => removeDirectory(directory))
  for (const name of [
    'scripts', 'bin', 'go/dist', 'go/internal/extractor',
    'packages/webapp/dist', 'licenses',
  ]) await mkdir(path.join(directory, name), { recursive: true })
  await writeFile(path.join(directory, 'scripts/bundle.sh'),
    await readFile('scripts/bundle.sh'))
  for (const name of [
    'reveries.config.schema.json', 'reveries.config-example.yml', 'LICENSE',
    'NOTICE', 'licenses/homegallery-MIT.txt',
    'go/internal/extractor/vibrant_LICENSE.md', 'packages/webapp/dist/index.html',
  ]) await writeFile(path.join(directory, name), '')
  const gallery = path.join(directory, 'gallery')
  await writeFile(gallery, `#!/usr/bin/env node
const http = require('node:http')
const { appendFileSync, writeFileSync } = require('node:fs')
if (process.argv[3] === 'init') {
  const config = process.argv[process.argv.indexOf('--config') + 1]
  writeFileSync(config, "extractor:\\n  apiServer:\\n    url: ''\\n")
}
if (process.argv[2] !== 'server') process.exit(0)
const port = Number(process.argv[process.argv.indexOf('--port') + 1])
const server = http.createServer((request, response) => {
  appendFileSync(process.env.BUNDLE_REQUESTS, request.url + '\\n')
  if (process.env.BUNDLE_MODE === 'health') {
    request.socket.on('close', () => process.exit(23))
    return
  }
  if (process.env.BUNDLE_MODE === 'root' && request.url === '/') return
  response.end('ok')
})
server.listen(port, '127.0.0.1')
for (const signal of ['SIGINT', 'SIGTERM']) {
  process.on(signal, () => server.close(() => process.exit(0)))
}
`)
  const tools = {
    go: `const fs = require('node:fs')
fs.writeFileSync(process.env.BUNDLE_BUILD_ARGS, JSON.stringify(process.argv.slice(2)))
fs.copyFileSync(process.env.BUNDLE_GALLERY, 'dist/reveries')
fs.chmodSync('dist/reveries', 0o700)
`,
    mktemp: `const fs = require('node:fs')
console.log(fs.mkdtempSync(process.env.BUNDLE_TEMP_PREFIX))
`,
  }
  for (const [name, source] of Object.entries(tools)) {
    const filename = path.join(directory, 'bin', name)
    await writeFile(filename, `#!/usr/bin/env node\n${source}`)
    await chmod(filename, 0o700)
  }
  const buildArgs = path.join(directory, 'build-args.json')
  const requests = path.join(directory, 'requests')
  return { buildArgs, requests, options: {
    cwd: directory, env: {
      ...process.env, PATH: `${directory}/bin:${process.env.PATH}`,
      BUILD_COMMIT: 'fixture-commit', BUILD_CREATED: '2026-10-25T00:00:00Z',
      GITHUB_ACTIONS: ci, BUNDLE_GALLERY: gallery, BUNDLE_BUILD_ARGS: buildArgs,
      BUNDLE_TEMP_PREFIX: path.join(directory, 'temp-'),
      BUNDLE_MODE: mode, BUNDLE_REQUESTS: requests,
    },
  } }
}

async function removeDirectory(directory) {
  const directories = [directory]
  const files = []
  for (let index = 0; index < directories.length; index++) {
    const entries = await readdir(directories[index], { withFileTypes: true })
    for (const entry of entries) {
      const filename = path.join(directories[index], entry.name)
      if (entry.isDirectory()) directories.push(filename)
      else files.push(filename)
    }
  }
  for (const filename of files) await unlink(filename)
  for (const filename of directories.reverse()) await rmdir(filename)
}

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

function childResult(child, stderr, stdout = []) {
  return new Promise((resolve, reject) => {
    child.once('error', reject)
    child.once('close', (code, signal) => resolve({
      code,
      signal,
      stderr: Buffer.concat(stderr).toString('utf8'),
      stdout: Buffer.concat(stdout).toString('utf8'),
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
