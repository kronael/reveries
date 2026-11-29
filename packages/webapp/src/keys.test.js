import { readdirSync, readFileSync } from 'node:fs'
import { expect, it } from 'vitest'

it('has exactly one keydown listener in the webapp source', () => {
  const root = 'src/'
  const listeners = readdirSync(root, {recursive: true})
    .filter(path => /\.tsx?$/.test(path) && !path.includes('.test.') && !path.startsWith('test/'))
    .flatMap(path => (readFileSync(root + path, 'utf8').match(/addEventListener\('key|\bonKey/g) || []).map(() => path))
  expect(listeners).toEqual(['AppRoutes.tsx'])
})
