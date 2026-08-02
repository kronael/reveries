import { writeFileSync } from 'node:fs'

import { installParityRuntime } from './runtime.js'
import { traceSchema, TraceBuffer, type TraceHeader } from './trace.js'

const environment = { ...process.env }
const tracePath = environment.REVERIES_PARITY_TRACE
let trace: TraceBuffer | undefined
let flushed = false

const required = (name: string): string => {
  const value = environment[name]
  if (value === undefined || value === '') {
    throw new Error(`Missing parity bootstrap variable ${name}`)
  }
  return value
}

const requiredNumber = (name: string): number => {
  const value = Number(required(name))
  if (!Number.isFinite(value)) {
    throw new Error(`Invalid parity bootstrap variable ${name}`)
  }
  return value
}

export const flushParityTrace = (): void => {
  if (!trace || !tracePath || flushed) {
    return
  }
  writeFileSync(tracePath, trace.toString())
  flushed = true
}

if (tracePath) {
  const header: TraceHeader = {
    schema: traceSchema,
    kind: 'header',
    run: required('REVERIES_PARITY_RUN'),
    role: required('REVERIES_PARITY_ROLE'),
    component: required('REVERIES_PARITY_COMPONENT'),
    fixture: required('REVERIES_PARITY_FIXTURE'),
    fixtureSha256: required('REVERIES_PARITY_FIXTURE_SHA256'),
    commit: required('REVERIES_PARITY_COMMIT'),
    epochMs: requiredNumber('REVERIES_PARITY_EPOCH_MS'),
    seed: requiredNumber('REVERIES_PARITY_SEED'),
  }
  trace = new TraceBuffer(header)
  installParityRuntime({
    component: header.component,
    seed: header.seed,
    epochMs: header.epochMs,
    trace,
  })
  process.once('exit', flushParityTrace)
}
