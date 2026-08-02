# Common parity slice

Oracle: `.port-go` commit `cc15cb37e210e296dc4be627d3d0267c078e039e`
under Node 22.23.2 and the production `dev-cli build` output.

| TypeScript source | Go counterpart | Differential component |
|---|---|---|
| `packages/common/src/utils/SemVer.ts` | `internal/common/semver.go` | `common.semver` |
| `packages/common/src/utils/GalleryFileType.ts` | `internal/common/gallery_file_type.go` | `common.gallery-file-type` |
| `packages/common/src/format/*` | `internal/common/format.go` | `common.format` |
| `packages/common/src/utils/hash.ts` | `internal/common/hash.go` | `common.hash` |
| `packages/common/src/utils/serialize.ts` | `internal/common/serialize.go` | `common.serialize` |
| `packages/common/src/utils/lru-cache.ts` | `internal/common/lru_cache.go` | `common.lru` |
| `packages/common/src/fs/file-types.ts` | `internal/common/file_types.go` | `common.filesystem` |
| `packages/common/src/fs/sidecars.ts` | `internal/common/sidecars.go` | `common.filesystem` |
| `packages/common/src/fs/sha1-hex.ts` | `internal/common/hash.go` | `common.filesystem` |
| `packages/logger/src/utils/Splitter.ts` | `internal/logging/splitter.go` | `logging.transport` |
| `packages/logger/src/node.ts` raw routing | `internal/logging/router.go` | `logging.transport` |
| `packages/logger/src/merge-log-stream.ts` | `internal/logging/merge.go` | `logging.transport` |
| `packages/stream/src/parse-json.ts` | `internal/stream/json.go` | `stream.json` |
| `packages/stream/src` synchronous stages | `internal/stream` | `stream.sync` |
| `packages/storage/src/*` | `internal/storage` | `storage.contracts` |

`number_utils.go` contains only the JavaScript numeric coercion and formatting
seams shared by those direct translations. `common.test.mjs` imports the actual
compiled classes, pins their build hashes, and invokes `dist/parity` over JSON.
`filesystem_common.test.mjs` additionally locks UTF-16 sorting, JavaScript
object-key ordering, input mutation, and sidecar-list identity.
`logging_transport.test.mjs` covers the raw subprocess-log path only. Structured
logger hooks, mappers, and pretty, file, and JSON adapters remain outside it.
`stream_sync.test.mjs` covers object-mode stages. `stream_json.test.mjs` covers
the buffered JSON byte boundary. Generic asynchronous `through` callbacks remain
outside these slices.

The storage oracle is the production build from worktree commit `352c7a3`
under Node 22.23.2. Its differential covers content-addressed paths, metadata
keys, entry and media gzip caches, file discovery, writes, and purge. The Go
boundary intentionally rejects root escapes and symlinks, validates JSON before
writing, and surfaces corrupt metadata, corrupt caches, and purge failures. The
native tests pin every safety divergence; the Node oracle test additionally
demonstrates the corrupt-metadata behavior difference.
