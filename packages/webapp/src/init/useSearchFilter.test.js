import assert from 'node:assert/strict'
import test from 'node:test'

import {getActionableErrorMessage} from './errorMessage.ts'

test('surfaces the deepest actionable query failure', () => {
  const error = new Error('Failed to prepare query', {
    cause: new Error('Semantic search failed: ML API is unavailable'),
  })

  assert.equal(
    getActionableErrorMessage(error),
    'Semantic search failed: ML API is unavailable',
  )
})
