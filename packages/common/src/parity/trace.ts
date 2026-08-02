import { canonicalJSON } from './canonical.js'

export const traceSchema = 'reveries-parity/v1' as const

export type TracePhase =
  | 'input'
  | 'clock'
  | 'rng'
  | 'id'
  | 'decision'
  | 'effect'
  | 'final'

export interface TraceHeader {
  schema: typeof traceSchema
  kind: 'header'
  run: string
  role: string
  component: string
  fixture: string
  fixtureSha256: string
  commit: string
  epochMs: number
  seed: number
}

export interface TraceEvent {
  component: string
  site: string
  key: string
  phase: TracePhase
  data: unknown
}

export interface TraceSink {
  emit(event: TraceEvent): void
}

export class TraceBuffer implements TraceSink {
  readonly #lines: string[]
  #sequence = 0

  constructor(header: TraceHeader) {
    this.#lines = [canonicalJSON(header)]
  }

  emit(event: TraceEvent): void {
    this.#lines.push(canonicalJSON({
      schema: traceSchema,
      kind: 'record',
      seq: this.#sequence++,
      ...event,
    }))
  }

  toString(): string {
    return `${this.#lines.join('\n')}\n`
  }
}
