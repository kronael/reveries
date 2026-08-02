import http from 'node:http'
import {Readable} from 'node:stream'
import {pipeline} from 'node:stream/promises'

import {purge} from '@home-gallery/stream'
import t from 'tap'

import {apiServerEntry, validateSiglipEmbedding} from './api-server.js'

t.test('does not write invalid semantic responses', async t => {
  const server = http.createServer((_, response) => {
    response.writeHead(200, {'content-type': 'application/json'})
    response.end(JSON.stringify({model: 'mobilenet', data: [1, 0]}))
  })
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  t.teardown(() => {
    server.closeAllConnections()
    server.close()
  })
  let writes = 0
  const storage = {
    hasFile(_, suffix) {
      return suffix == 'preview.jpg'
    },
    async readFile() {
      return Buffer.from('jpeg')
    },
    async writeFile() {
      writes++
    },
  }
  const transform = apiServerEntry(storage, {
    name: 'similarity embeddings',
    apiServerUrl: `http://127.0.0.1:${server.address().port}`,
    apiPath: '/embeddings',
    imagePreviewSuffixes: ['preview.jpg'],
    entrySuffix: 'semantic-embeddings.json',
    concurrent: 1,
    timeout: 5,
    validateResponse: validateSiglipEmbedding,
  })

  await pipeline(
    Readable.from([{id: 'entry', type: 'image'}]),
    transform,
    purge(),
  )
  t.equal(writes, 0)
})
