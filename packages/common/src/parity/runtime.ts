import type { TraceEvent, TracePhase, TraceSink } from './trace.js'

type Fallback<T> = () => T

export interface ParityRuntimeConfig {
  component: string
  seed: number
  epochMs: number
  trace?: TraceSink
}

interface Runtime {
  iso(site: string, fallback: Fallback<string>): string
  year(site: string, fallback: Fallback<number>): number
  random(stream: string, fallback: Fallback<number>): number
  uuid(stream: string, fallback: Fallback<string>): string
  emit(site: string, key: string, phase: TracePhase, data: unknown): void
}

class LiveRuntime implements Runtime {
  iso(_site: string, fallback: Fallback<string>): string {
    return fallback()
  }

  year(_site: string, fallback: Fallback<number>): number {
    return fallback()
  }

  random(_stream: string, fallback: Fallback<number>): number {
    return fallback()
  }

  uuid(_stream: string, fallback: Fallback<string>): string {
    return fallback()
  }

  emit(): void {}
}

class Mulberry32 {
  #state: number

  constructor(seed: number) {
    this.#state = seed >>> 0
  }

  uint32(): number {
    this.#state = (this.#state + 0x6d2b79f5) >>> 0
    let value = this.#state
    value = Math.imul(value ^ value >>> 15, value | 1)
    value ^= value + Math.imul(value ^ value >>> 7, value | 61)
    return (value ^ value >>> 14) >>> 0
  }
}

const deriveSeed = (seed: number, stream: string): number => {
  let hash = 0x811c9dc5
  const bytes = new TextEncoder().encode(`${seed >>> 0}:${stream}`)
  for (const byte of bytes) {
    hash = Math.imul(hash ^ byte, 0x01000193)
  }
  return hash >>> 0
}

const formatUuid = (bytes: Uint8Array): string => {
  const hex = Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-` +
    `${hex.slice(16, 20)}-${hex.slice(20)}`
}

class DeterministicRuntime implements Runtime {
  readonly #component: string
  readonly #seed: number
  readonly #epochMs: number
  readonly #trace?: TraceSink
  readonly #streams = new Map<string, Mulberry32>()
  #clockIndex = 0

  constructor(config: ParityRuntimeConfig) {
    this.#component = config.component
    this.#seed = config.seed >>> 0
    this.#epochMs = config.epochMs
    this.#trace = config.trace
  }

  iso(site: string, _fallback: Fallback<string>): string {
    const value = new Date(this.nextTime()).toISOString()
    this.record(site, 'clock', 'clock', value)
    return value
  }

  year(site: string, _fallback: Fallback<number>): number {
    const value = new Date(this.nextTime()).getUTCFullYear()
    this.record(site, 'clock', 'clock', value)
    return value
  }

  random(stream: string, _fallback: Fallback<number>): number {
    const value = this.stream(stream).uint32() / 0x100000000
    this.record(stream, stream, 'rng', value)
    return value
  }

  uuid(stream: string, _fallback: Fallback<string>): string {
    const bytes = new Uint8Array(16)
    const view = new DataView(bytes.buffer)
    const random = this.stream(stream)
    for (let offset = 0; offset < bytes.length; offset += 4) {
      view.setUint32(offset, random.uint32())
    }
    bytes[6] = (bytes[6] & 0x0f) | 0x40
    bytes[8] = (bytes[8] & 0x3f) | 0x80
    const value = formatUuid(bytes)
    this.record(stream, stream, 'id', value)
    return value
  }

  emit(site: string, key: string, phase: TracePhase, data: unknown): void {
    this.record(site, key, phase, data)
  }

  private nextTime(): number {
    return this.#epochMs + this.#clockIndex++
  }

  private stream(name: string): Mulberry32 {
    let stream = this.#streams.get(name)
    if (!stream) {
      stream = new Mulberry32(deriveSeed(this.#seed, name))
      this.#streams.set(name, stream)
    }
    return stream
  }

  private record(
    site: string,
    key: string,
    phase: TracePhase,
    data: unknown,
  ): void {
    this.#trace?.emit({ component: this.#component, site, key, phase, data })
  }
}

const liveRuntime = new LiveRuntime()
let current: Runtime = liveRuntime

export const parity = {
  clock: {
    iso: (site: string, fallback: Fallback<string>): string =>
      current.iso(site, fallback),
    year: (site: string, fallback: Fallback<number>): number =>
      current.year(site, fallback),
  },
  rng: {
    next: (stream: string, fallback: Fallback<number>): number =>
      current.random(stream, fallback),
  },
  ids: {
    uuid: (stream: string, fallback: Fallback<string>): string =>
      current.uuid(stream, fallback),
  },
  trace: {
    emit: (
      site: string,
      key: string,
      phase: TracePhase,
      data: unknown,
    ): void => current.emit(site, key, phase, data),
  },
}

export const installParityRuntime = (config: ParityRuntimeConfig): (() => void) => {
  const previous = current
  const installed = new DeterministicRuntime(config)
  current = installed
  return () => {
    if (current === installed) {
      current = previous
    }
  }
}
