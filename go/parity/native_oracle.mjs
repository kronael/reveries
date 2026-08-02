/**
 * Exercises the real native command helpers and the tool selection of the
 * ffmpeg path helpers.
 *
 * The bundled installer paths are environment specific and are not reported;
 * only whether the native command was chosen is compared.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { getNativeCommand } from '../../packages/extractor/dist/extract/utils/native-command.js'
import {
  getFfmpegPath,
  getFfprobePath,
} from '../../packages/extractor/dist/extract/utils/ffmpeg-path.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const names = request.commands.map(getNativeCommand)

const config = { extractor: { useNative: request.useNative } }
const uses = []
for (const tool of request.tools) {
  const resolve = tool == 'ffmpeg' ? getFfmpegPath : getFfprobePath
  const path = await resolve(config)
  uses.push(path === getNativeCommand(tool))
}

writeSync(3, JSON.stringify({ names, uses }))
