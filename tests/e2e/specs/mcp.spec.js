import { randomUUID } from 'node:crypto'
import { test, expect } from '@playwright/test'

for (const variant of ['root', 'prefix']) {
  test.describe(`MCP process flow at ${variant}`, () => {
    test.skip(process.env.LOCAL_MUTATIONS !== '1', 'requires a disposable local gallery')
    if (variant === 'prefix') test.use({ baseURL: process.env.PREFIX_REVERIES_URL })

    /** The built server exposes MCP tools that share REST state and reject malformed writes. */
    test('search and tag tools use the same durable REST projection', async ({ request }) => {
      async function rpc(method, params) {
        const response = await request.post('mcp', {
          headers: { Accept: 'application/json, text/event-stream', 'MCP-Protocol-Version': '2025-11-25' },
          data: { jsonrpc: '2.0', id: 1, method, params },
        })
        expect(response.status()).toBe(200)
        const message = await response.json()
        expect(message.error).toBeUndefined()
        return message.result
      }
      async function tool(name, args) { return rpc('tools/call', { name, arguments: args }) }
      const initialized = await rpc('initialize', {
        protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'playwright', version: '1' },
      })
      expect(initialized.serverInfo.name).toBe('reveries')
      const result = await tool('search', { query: 'object:dog' })
      expect(result.isError).not.toBe(true)
      expect(result.structuredContent.data.length).toBeGreaterThan(0)
      const entry = result.structuredContent.data[0]
      expect(entry.semanticEmbedding.data).toBeUndefined()
      expect(entry.previewUrls[0]).toMatch(/^files\//)
      const listed = await rpc('tools/list', {})
      expect(listed.tools.map(tool => tool.name).sort()).toEqual(['get_entry', 'plugins', 'search', 'tag'])
      const tag = `mcp-${randomUUID()}`
      try {
        const saved = await tool('tag', { entry_ids: [entry.id], tag, action: 'add' })
        expect(saved.isError).not.toBe(true)
        const response = await request.get(`api/entry/${entry.id}`)
        expect(response.status()).toBe(200)
        expect((await response.json()).tags).toContain(tag)
        const rejected = await tool('tag', { entry_ids: [entry.id], tag: 'invalid', action: 'erase' })
        expect(rejected.isError).toBe(true)
      } finally {
        const removed = await tool('tag', { entry_ids: [entry.id], tag, action: 'remove' })
        expect(removed.isError).not.toBe(true)
      }
    })
  })
}
