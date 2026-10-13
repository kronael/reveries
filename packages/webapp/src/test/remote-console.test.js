import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'vitest'
import { runInNewContext } from 'node:vm'

const script = readFileSync('public/remote-console.js', 'utf8')

function load(search, fetchError) {
  const local = []
  const requests = []
  const console = Object.fromEntries(
    ['debug', 'log', 'info', 'warn', 'error', 'table'].map(method =>
      [method, function (...args) {
        local.push({method, args, receiver: this})
        return 'local result'
      }]))
  const window = {console}
  runInNewContext(script, {
    window, URL, URLSearchParams, Function,
    document: {location: {search}, baseURI: 'https://gallery.test/photos/'},
    fetch(url, options) {
      requests.push({url: String(url), ...options})
      return fetchError ? Promise.reject(fetchError) : Promise.resolve()
    },
  })
  return {window, console, local, requests}
}

/** Loading the optional asset without a token must leave the console intact. */
test('remote console requires a nonempty debugToken', () => {
  for (const query of ['', '?debugSession=trip', '?debugToken=']) {
    const result = load(query)
    assert.equal(result.window.console, result.console)
    result.window.console.log('local only')
    assert.equal(result.requests.length, 0)
    assert.equal(result.local.length, 1)
  }
})

/** An opted-in console forwards the payload and preserves local methods. */
test('remote console posts all log levels beneath the document base', () => {
  const result = load('?debugToken=a%2Fb%26c&debugSession=summer+trip')
  for (const method of ['debug', 'log', 'info', 'warn', 'error'])
    assert.equal(result.window.console[method]('message', {count: 2}), 'local result')
  const events = result.requests.map(request => {
    assert.equal(request.url, 'https://gallery.test/photos/api/debug/console')
    assert.equal(request.method, 'POST')
    assert.equal(request.headers['Content-Type'], 'application/json')
    return JSON.parse(request.body)
  })
  assert.equal(events.length, 5)
  for (const [index, event] of events.entries()) {
    assert.equal(event.debugToken, 'a/b&c')
    assert.equal(event.debugSession, 'summer trip')
    assert.deepEqual(event.args, ['message', {count: 2}])
    assert.equal(event.method, result.local[index].method)
    assert.equal(result.local[index].receiver, result.console)
    assert.equal(new Date(event.date).toISOString(), event.date)
    assert.match(event.clientId, /^[0-9a-f-]{36}$/)
    assert.equal(event.clientId, events[0].clientId)
  }
  assert.equal(result.window.console.table, result.console.table)
})

/** A rejected POST reports through the original console without recursing. */
test('remote console defaults the session and reports delivery errors locally', async () => {
  const error = new Error('Connection closed')
  const result = load('?debugToken=token', error)
  result.window.console.warn('warning')
  await Promise.resolve()
  assert.equal(JSON.parse(result.requests[0].body).debugSession, 'default')
  assert.equal(result.requests.length, 1)
  assert.equal(result.local[1].method, 'error')
  assert.deepEqual(result.local[1].args, ['Error:', error])
})
