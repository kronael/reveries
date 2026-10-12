import type { Plugin } from 'vite'

const browserRoots = new Map([
  ['events', '/dist/browser/'],
  ['logger', '/dist/browser/'],
  ['plugin', '/dist/browser/'],
  ['query', '/dist/web/'],
])

const bannedBrowserPackages = /\/node_modules\/(?:\.pnpm\/[^/]+\/node_modules\/)?(?:chalk|pino|pino-pretty)(?:\/|$)/

export const assertBrowserDependencyGraph = (moduleIds: Iterable<string>) => {
  const seen = new Set<string>()
  const failures: string[] = []

  for (const rawId of moduleIds) {
    const id = rawId.replaceAll('\\', '/')
    if (bannedBrowserPackages.test(id)) {
      failures.push(`Node-only dependency reached the browser bundle: ${id}`)
    }
    for (const [packageName, browserRoot] of browserRoots) {
      const marker = `/packages/${packageName}/`
      const position = id.indexOf(marker)
      if (position < 0) continue
      seen.add(packageName)
      if (!id.substring(position + marker.length - 1).includes(browserRoot)) {
        failures.push(`@home-gallery/${packageName} bypassed its browser export: ${id}`)
      }
    }
  }

  const missing = [...browserRoots.keys()].filter(packageName => !seen.has(packageName))
  if (missing.length) {
    failures.push(`Browser dependency guard did not observe: ${missing.join(', ')}`)
  }
  if (failures.length) {
    throw new Error(failures.join('\n'))
  }
}
export default function browserDependencyGuard(): Plugin {
  return {
    name: 'browser-dependency-guard',
    generateBundle() {
      assertBrowserDependencyGraph(this.getModuleIds())
    },
  }
}
