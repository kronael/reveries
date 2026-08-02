/**
 * Runs the real configuration lookup.
 *
 * The lookup reads the working directory, the home directory and the gallery
 * installation from the process, so the caller sets them before importing the
 * module. Only the file that is found is reported; the candidate order is
 * observed by placing files and seeing which one wins.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const { findConfig } = await import('../../packages/cli/dist/config/find-config.js')

let found = null
try {
  found = await findConfig()
} catch {
  found = null
}

writeSync(3, JSON.stringify({ found }))
