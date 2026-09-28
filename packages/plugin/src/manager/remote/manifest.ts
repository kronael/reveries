import fs from 'fs/promises'
import path from 'path'

export type TFailureRecord = {
  entry: string
  capability: string
  stage: string
  error: string
}

/**
 * The durable record of what a plugin did not do.
 *
 * A stage that cannot reach its plugin writes here instead of passing the
 * entry through untouched, so a run that produced less than it claims is
 * visible after the process exits.
 */
export class FailureManifest {
  file: string

  constructor(dir: string, pluginName: string) {
    this.file = path.resolve(dir, `${pluginName}-failures.ndjson`)
  }

  async record(failure: TFailureRecord) {
    const line = JSON.stringify({date: new Date().toISOString(), ...failure})
    await fs.mkdir(path.dirname(this.file), {recursive: true})
    await fs.appendFile(this.file, `${line}\n`)
  }
}
