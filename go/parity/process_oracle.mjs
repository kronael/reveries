/**
 * Drives the real process manager against child processes.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'
import { spawn } from 'node:child_process'

import { ProcessManager } from '../../packages/common/dist/os/process-manager.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const manager = new ProcessManager()
const states = []

for (const child of request.children) {
  // The children get no stdio of their own: an orphaned grandchild would
  // otherwise hold this process's output pipe open after the kill.
  const spawned = spawn('sh', ['-c', child.script], { stdio: 'ignore' })
  const state = { stopped: false }
  spawned.on('exit', () => {
    state.stopped = true
  })
  states.push(state)
  manager.addProcess(spawned, { terminateTimeout: child.terminateTimeout })

  if (child.waitForExit) {
    await new Promise(resolve => spawned.once('exit', resolve))
  }
}

const stoppedBefore = manager.isStopped
const codes = (await manager.killAll(request.signal ?? 'SIGINT')) ?? []

writeSync(3, JSON.stringify({
  stoppedBefore,
  stoppedAfter: manager.isStopped,
  // A signalled child reports no exit code, which the port records as zero.
  codes: (Array.isArray(codes) ? codes : []).map(code => code ?? 0),
  childrenStopped: states.map(state => state.stopped),
}))
