---
status: partial
---

# Reveries product architecture

## Problem

The gallery needs one executable that shares configuration, query, storage,
events, extraction, and database behavior across every CLI command and server
flow. Package tests must also prove that the executable dispatches each command.

A package-level test can pass while a command is not wired. A fixed package
list can also omit a new Go package. A green aggregate command is valid only
when every required child runs and a child failure returns a nonzero status.

## Runtime topology

- `reveries` is one Go executable for the CLI, batch pipeline, HTTP server,
  source watch, and MCP endpoint.
- `packages/webapp` is the `@home-gallery/webapp` React renderer of server
  search pages, suggestions, and individual entries.
- `inference-api` supplies embeddings and vision through HTTP. The embeddings
  service runs continuously. The vision service runs during extraction and continuous source watch.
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
- `export meta`, `fetch`, and `cast`;
- `plugin [list|ls] [plugins]`, `plugin create`, and `interactive`.

`tests/fixtures/contracts/commands.json` is the executable inventory. All 34 rows
assert the exact exit status of the built executable; 31 assert exact output
and three (`cast`, `interactive`, `default-interactive`) assert substrings.
The three server rows assert the failed start of a gallery without a webapp
index. Command fixtures also verify persisted side effects and actual protocol
behavior. Help output alone does not satisfy a command contract. A signal exit
does not satisfy an expected nonzero command exit.

## Data contracts

Reveries preserves HomeGallery database, index, event, storage, and metadata
formats. It preserves field omission, field order where the format
observes it, timestamps, IDs, filenames, and command exit status.

The legacy `similarityHash` and face-api descriptor formats remain readable.
Embedding comparison requires equal model, version, optional revision, and
dimensions. Two absent revision fields match.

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

Basic authentication protects browser, REST, file, event, and MCP
routes through one middleware. Static assets and the `/health` and `/ready`
probes are open. OAuth and tag or path access control are deferred. Query
filters constrain entry queries, suggestions, and similarity seeds. They do
not authorize individual files or tag writes. RV83 tracks that wider access.

### Share links

Status: planned. Current `/share/:id` links require ordinary server access.
The bearer-link contract below is not implemented. A bearer link gives one
person temporary access to one entry without a gallery account. A recipient can keep any file they download, so a
link controls only future access.

- A link is `share/<token>` under the gallery base path. The token is 32
  random bytes in unpadded base64url (RFC 4648 §5), an opaque bearer value.
  It carries no claims, so there is no signing key and no parsing surface.
- The server stores the SHA-256 hash of each token, never the token itself.
  The record holds the hash, the entry ID, the issuing user, the creation
  time, and the expiry time. A stolen record cannot recreate a link.
- Records live in `shares.jsonl` beside the events file. Each line is one JSON
  object. A revocation appends a line with the same hash. The server reads the
  file at startup and keeps the active set in memory. Gallery event, database,
  and storage formats do not change.
- An authenticated user creates a link with `POST api/shares` (entry ID and a
  lifetime of at most 30 days, default 7 days). `GET api/shares` lists the
  user's active links, and `DELETE api/shares/<hash>` revokes one.
- A valid token opens the existing share viewer for that entry. It also
  authorizes that entry's previews and original under the same token prefix,
  and nothing else. Basic authentication does not apply under the token
  prefix. All other routes keep the same authentication.
- An unknown, expired, or revoked token returns 404, with no detail. Expired
  records stay in the file until a storage purge removes them.

A signed token such as a JWT was rejected. It needs key storage and rotation,
and it cannot revoke one link without a server-side list anyway.

## Plugins and MCP

Compiled Go extensions register in deterministic order. Service plugins are
configured by base URL and declare capabilities through `GET /plugin.json`.
They declare field paths and do not provide mapper modules.

MCP runs in the `reveries` process at `/mcp`. Each tool call becomes a request
for the REST route, served through the route tree in process, so one handler
and one authorization path serve both. It does not call the gallery through a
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

The runtime uses the native backend and the React renderer. Acceptance
requires a fresh frontend build, fresh and incremental imports, clean images,
a complete real-model data cycle, and browser flows with no required skip.

## Code pointers

- `go/cmd/reveries/main.go` owns executable dispatch and server startup.
- `go/Makefile` owns package discovery and Go gates.
- `Makefile` owns repository aggregate gates.
- `tests/fixtures/contracts/commands.json` owns command coverage state.
- `tests/fixtures/contracts/fixtures.json` owns independent fixture identity.
- `go/cmd/reveries/contract_test.go` executes active rows and validates fixtures.
- `BUGS.md` owns deferred defects and accepted contract changes.
