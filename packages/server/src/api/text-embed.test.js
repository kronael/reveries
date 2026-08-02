import express from 'express'
import t from 'tap'

import { createTextEmbedHandler } from './text-embed.js'

t.test('proxies text embeddings and preserves upstream status', async t => {
  const upstream = express()
  upstream.use(express.json())
  upstream.post('/text-embed', (req, res) => {
    res.status(400).json({
      error: {code: 'invalid_request', message: req.body.text}
    })
  })
  const upstreamServer = upstream.listen(0)
  t.teardown(() => upstreamServer.close())
  await new Promise(resolve => upstreamServer.once('listening', resolve))

  const app = express()
  app.use(express.json())
  const address = upstreamServer.address()
  app.post(
    '/gallery/text-embed',
    createTextEmbedHandler(`http://127.0.0.1:${address.port}/`, 120),
  )
  const server = app.listen(0)
  t.teardown(() => server.close())
  await new Promise(resolve => server.once('listening', resolve))

  const response = await fetch(
    `http://127.0.0.1:${server.address().port}/gallery/text-embed`,
    {
      method: 'POST',
      headers: {'content-type': 'application/json'},
      body: JSON.stringify({text: 'bad text'}),
    },
  )

  t.equal(response.status, 400)
  t.same(await response.json(), {
    error: {code: 'invalid_request', message: 'bad text'}
  })
})

t.test('fails visibly when ML API is unconfigured', async t => {
  const req = {body: {text: 'fox'}}
  let status
  let body
  const res = {
    status(value) {
      status = value
      return this
    },
    json(value) {
      body = value
      return this
    }
  }

  await createTextEmbedHandler()(req, res)

  t.equal(status, 503)
  t.equal(body.error.code, 'ml_api_unconfigured')
})
