---
status: shipped
---

# Go gallery and CLI

## Purpose

Reveries uses one native executable for gallery commands, the batch pipeline,
the HTTP server, source watch, and MCP. React remains the browser application.
Python inference services own model weights and communicate through HTTP.

The pipeline shares the same Go packages across batch and server work. This
keeps configuration, persistence, extraction, and plugin behavior under one
owner. Node and pnpm build and test the frontend.

## Data contracts

Database, index, journal, event, storage, metadata, and archive formats preserve
HomeGallery field omission, observable ordering, timestamps, IDs, and filenames.
CLI tests assert command dispatch, side effects, and exact exit status.

Legacy `similarityHash` and face-api descriptors remain readable. Embeddings
compare only when model, revision or version, and dimensions match.

## Extensions

Compiled extensions are ordinary Go packages registered in deterministic order.
The registry checks names, dependencies, and cycles, and the API version of
each service descriptor. Model or
runtime dependencies belong in HTTP plugin services under
[the service contract](../3/2-plugins-as-microservices.md).

Browser plugins remain TypeScript modules built into the React application.
A backend JavaScript plugin path in `pluginManager.plugins` fails every command
with an explicit migration error. `pluginManager.dirs` is the base directory of
`plugin create`; the gallery does not scan it for plugins.

## Verification

Independent fixtures and native command tests cover persisted formats and user
outcomes. Component tests mount the real React controls. Playwright exercises
fresh and incremental imports, authentication, prefixes, exports, collections,
MCP, source watch, and restart.

The gallery image contains the Go executable, frontend assets, and native media
tools. Standalone packaging includes the schema, frontend, licenses, and notices.
Runtime image checks exercise extraction, browsing, inference, and clean shutdown.

## Code pointers

- `go/cmd/reveries` owns executable dispatch and server composition.
- `go/internal` owns the shared pipeline and format contracts.
- `go/internal/plugins/compiled.go` owns compiled extension registration.
- `go/cmd/reveries/extensions.go` builds the one registry the CLI and the
  server read; a linked Go extension calls `Register` there, in source order.
- `tests/fixtures/contracts` owns independent command and fixture inventories.
- `go/cmd/reveries/contract_test.go` executes the built command inventory.
- `tests/e2e/specs/local-flow.spec.js` owns disposable whole-flow tests.
- `Dockerfile` owns the native gallery image.
- `.github/workflows/build-binary.yml` owns standalone packaging and its smoke test.
- `deploy/ansible/reveries.yml` owns the development deployment.
