---
status: partial
---

# Reveries product architecture

## Problem

The Go backend has server, query, storage, event, extraction, and database
packages. The `gallery` executable dispatches only `serve`. The index,
extraction, database build, import, export, fetch, cast, plugin, and interactive
functions still depend on the Node batch runtime.

A package-level test can pass while a command is not wired. A fixed package
list can also omit a new Go package. A green aggregate command is valid only
when every required child runs and a child failure returns a nonzero status.

## Runtime topology

- `gallery` is one Go executable for the CLI, batch pipeline, HTTP server,
  source watch, and MCP endpoint.
- `packages/webapp` is a React build served as static files by `gallery`.
- `inference-api` supplies embeddings and vision through HTTP. The embeddings
  service runs continuously. The vision service runs for extraction work.
- Plugin services use the HTTP contract in `specs/3/2-plugins-as-microservices.md`.
- Node and pnpm are frontend build and test tools. They are not backend runtime
  dependencies.

The pipeline order is index, extract, database, then server. The same Go
packages serve both CLI commands and long-running server work.

## Executable surface

The supported surface contains these command families and aliases:

- global help, version, environment mapping, configuration discovery,
  defaults, and logging;
- `serve`, `server`, and `run server`;
- `run init` and `run import`;
- `index`, `index create`, `index update`, `index stats`, and
  `index journal apply|remove`;
- `extract`, `database [create]`, `database remove`, and `storage purge`;
- `export [static]`, `export meta`, `fetch`, and `cast`;
- `plugin [list|ls] [plugins]`, `plugin create`, and `interactive`.

`tests/fixtures/contracts/commands.json` is the executable inventory. Each row
names its source and owner step. An active row asserts the exact exit status,
stdout, and stderr from the built executable. A pending row does not count as a
pass. Selecting a pending row makes `make test-contract` fail with its owner
step.

The gate activates a row only when the command implementation exists. Help
text without command execution does not activate a row. A signal exit is not
an accepted nonzero exit status.

## Data contracts

Reveries preserves HomeGallery database, index, event, storage, metadata, and
archive formats. It preserves field omission, field order where the format
observes it, timestamps, IDs, filenames, and command exit status.

The legacy `similarityHash` and face-api descriptor formats remain readable.
Embedding comparison requires equal model, revision or version, and
dimensions.

Configuration, event append, database replacement, extraction, and plugin
output fail closed. A failed operation keeps the last complete readable data
or returns a visible error. A process health response is not proof that batch
work completed.

`tests/fixtures/contracts/fixtures.json` pins fixture bytes, database IDs,
filenames, provenance, and license sources without Node execution. JavaScript
exception strings, malformed-input coercion, help wrapping, and V8 internals
outside persisted order are oracle quirks, not product format contracts.

## HTTP and access

The HTTP routes work at `/` and behind a proxy that strips `/reveries/`.
Generated browser URLs stay relative. API routes return their declared data or
an API error. They do not return the index HTML for an unknown API route.

Basic authentication protects browser, REST, file, event, collection, and MCP
routes through one middleware. OAuth and tag or path access control are
deferred. Query filters limit views but do not form an access boundary. RV83
tracks file access that is wider than a filtered database view.

## Plugins and MCP

Compiled Go extensions register in deterministic order. Service plugins are
configured by base URL and declare capabilities through `GET /plugin.json`.
They declare field paths and do not provide mapper modules.

MCP runs in the `gallery` process at `/mcp`. It adapts the existing handler
and authorization functions in process. It does not call the gallery through a
loopback HTTP client and does not create a second mutation path. Spec 3/4 owns
the exact tool list.

## Test and cutover gates

Go test and analysis commands use `./...`, so a new package enters the gate
without a Makefile edit. `make test-contract` uses checked-in fixtures and does
not run the Node oracle.

Independent Go, Python, component, and Playwright tests replace each useful
parity family. Expected IDs, bytes, selections, status codes, and output come
from reviewed fixtures or product rules. They do not call Node or the Go
function under test to calculate the expected value.

The parity runner remains until each family has an independent replacement.
Node backend removal also requires a fresh frontend build, a fresh import and
incremental update, a clean image build, a complete data cycle, and browser
flows with no required skip.

## Code pointers

- `go/cmd/gallery/main.go` owns executable dispatch and server startup.
- `go/Makefile` owns package discovery and Go gates.
- `Makefile` owns repository aggregate gates.
- `tests/fixtures/contracts/commands.json` owns command coverage state.
- `tests/fixtures/contracts/fixtures.json` owns independent fixture identity.
- `go/cmd/gallery/contract_test.go` executes active rows and validates fixtures.
- `BUGS.md` owns deferred defects and accepted contract changes.
