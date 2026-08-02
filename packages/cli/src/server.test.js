import t from 'tap'
import yargs from 'yargs'

import { createTextEmbedHandler } from '../../server/src/api/text-embed.js'
import serverCommand, { mapServerArgs } from './server.js'

t.test('yargs', async t => {
  t.test('explicit option is set', async t => {
    const argv = yargs()
    .options({
      'port': { alias: ['p'], number: true }
    })
    .default('port', undefined, '3000')
    .parse(['-p', '3001'])

    t.match(argv.port, 3001)
  })

  // Use .default(key, value, description) to catch default values
  // See https://github.com/xemle/home-gallery/issues/69
  // See https://yargs.js.org/docs/#api-reference-defaultkey-value-description
  // See https://github.com/yargs/yargs/issues/513
  t.test('default value is undefined', async t => {
    const argv = yargs()
    .options({
      'port': { alias: ['p'], number: true }
    })
    .default('port', undefined, '3000')
    .parse([])

    t.match(argv.port, undefined)
  })

})

t.test('maps ML environment into the text embedding handler', async t => {
  const previousUrl = process.env.GALLERY_API_SERVER
  const previousTimeout = process.env.GALLERY_API_SERVER_TIMEOUT
  process.env.GALLERY_API_SERVER = 'http://ml-api.test:3001'
  process.env.GALLERY_API_SERVER_TIMEOUT = '17'
  t.teardown(() => {
    if (previousUrl === undefined) delete process.env.GALLERY_API_SERVER
    else process.env.GALLERY_API_SERVER = previousUrl
    if (previousTimeout === undefined) delete process.env.GALLERY_API_SERVER_TIMEOUT
    else process.env.GALLERY_API_SERVER_TIMEOUT = previousTimeout
  })
  const argv = serverCommand.builder(yargs().env('GALLERY')).parse([])
  const config = mapServerArgs(argv, {})
  const originalFetch = globalThis.fetch
  globalThis.fetch = async url => {
    t.equal(url, 'http://ml-api.test:3001/text-embed')
    return new Response(JSON.stringify({data: [1, 0]}), {
      status: 200,
      headers: {'content-type': 'application/json'},
    })
  }
  t.teardown(() => {
    globalThis.fetch = originalFetch
  })
  let status
  let body
  const response = {
    status(code) {
      status = code
      return this
    },
    json(value) {
      body = value
      return this
    },
  }

  await createTextEmbedHandler(
    config.extractor.apiServer.url,
    config.extractor.apiServer.timeout,
  )({body: {text: 'fox'}}, response)

  t.equal(status, 200)
  t.same(body, {data: [1, 0]})
})
