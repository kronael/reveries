import Logger from '@home-gallery/logger'

const log = Logger('server.api.textEmbed')

export function createTextEmbedHandler(apiServerUrl, timeoutSeconds = 30) {
  return async (req, res) => {
    if (!apiServerUrl) {
      return res.status(503).json({
        error: {
          code: 'ml_api_unconfigured',
          message: 'ML API is not configured',
        }
      })
    }
    const controller = new AbortController()
    const timeout = setTimeout(
      () => controller.abort(),
      timeoutSeconds * 1000,
    )
    try {
      const response = await fetch(
        `${apiServerUrl.replace(/\/$/, '')}/text-embed`,
        {
          method: 'POST',
          headers: {'content-type': 'application/json'},
          body: JSON.stringify(req.body),
          signal: controller.signal,
        },
      )
      const body = await response.json()
      return res.status(response.status).json(body)
    } catch (error) {
      log.error(error, `Failed to call ML API: ${error}`)
      return res.status(502).json({
        error: {
          code: 'ml_api_unavailable',
          message: 'ML API is unavailable',
        }
      })
    } finally {
      clearTimeout(timeout)
    }
  }
}

export async function textEmbedApi(context) {
  const {config, router} = context
  const apiServer = config.extractor?.apiServer || {}
  router.post(
    '/text-embed',
    createTextEmbedHandler(apiServer.url, apiServer.timeout),
  )
}
