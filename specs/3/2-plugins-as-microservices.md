---
status: planned
---

# Plugins as services

## Problem

specs/2's "Compiled extension contract" (specs/2/1-go-gallery-port.md:36-58)
commits to compiled-Go-packages-only extensions and calls the resulting registry
"the current capability families" while promising compatibility — it has no
answer for today's dynamically-loaded JS plugins (`PluginLoader.loadPlugin` in
`packages/plugin/src/manager/load/loader.ts` resolves a file or directory into
`importPlugin`'s `await import(fileUrl)`, loading an arbitrary
`package.json`-resolved entry) and no answer for inference at all: SigLIP,
object detection and face descriptors already run as separate Python HTTP
services, not as plugins. Shipping it as written deletes the JS plugin ecosystem
with no migration path.

## Approach

This spec **supersedes** the exclusivity of specs/2's Compiled extension
contract. Compiled packages remain valid for in-process, dependency-free,
hot-path capabilities — file-type sniffing, path safety, EXIF/FFprobe leaf
parsing (`go/internal/common`, `go/internal/extractor`). Every plugin with its
own model, runtime or vendored dependency ships as a separate HTTP service under
the contract below. The inference services are the first conforming ones; this
formalizes a boundary that already exists rather than inventing one.

### What the contract makes irrelevant, and what it does not

The purpose of the contract is that a plugin author's language does not matter.
A plugin is five HTTP routes, four of which return a constant; the only one that
computes anything is `POST /extract`. `examples/plugins/dominant-colour.pl` is a
working plugin in core Perl, and nothing in it names TypeScript, Go or Python.

It does not follow that the core's language is equally free, and this spec does
not claim it. The gallery owns one HTTP server, one query DSL over the database
and one on-disk data layer, and those three are a single implementation in a
single language. A plugin crossing a process boundary pays a request per entry;
a filter evaluated over every entry in memory cannot. Conflating the two
questions is what left the earlier all-Go versus all-TypeScript argument
unresolvable — the plugin boundary is polyglot by design, the core is not, and
the core language is settled by specs/2 and specs/3/1 on its own grounds.

### Plain HTTP REST, not GraphQL or gRPC

The contract is plain HTTP with JSON bodies. A plugin author writing thirty
lines in an unfamiliar language must not first stand up a GraphQL server or
generate gRPC stubs. Every language that can open a socket can answer five fixed
paths, and `curl` is a complete client. GraphQL's cost falls on the server,
which here is the plugin, while its benefit — one round trip for a caller-shaped
selection — falls on the gallery, which already knows exactly what it wants.
gRPC adds a toolchain and a code-generation step to the side of the boundary
least able to carry one.

GraphQL, if it is adopted, applies to the client-facing surface — the browser
and the MCP server of spec 3/4 — and never to the plugin contract. Those clients
are written against the gallery by people who have the gallery's tooling. A
plugin author is not.

### Registration is pull

The gallery fetches `GET /plugin.json` from each configured URL. No route exists
on which a plugin announces itself, because that route is an unauthenticated
registration endpoint on a self-hosted server: anything that can reach the
gallery could attach a hook that writes to the database. The gallery has no
authentication model for machine callers, so the operator's config file is the
allowlist.

Push registration is the alternative if discovery ever has to be dynamic. It
needs that credential story first, and is not part of this contract.

### Discovery and registration

A plugin entry in config is a URL and nothing else — `pluginManager.plugins`
accepts `{url}` beside a file path. No capability list, no field mapping and no
per-plugin setting is repeated on the gallery side. If registering a plugin
needed an edit anywhere beyond adding its URL, the descriptor would not be
self-sufficient.

`GET /plugin.json` answers `{name, version, apiVersion, capabilities[]}`, and
each capability carries its own hook detail: `hooks`, `entrySuffix`,
`mediaTypes`, and the `fields` it writes.

Registration fails loudly on a duplicate plugin name, an unsupported
`apiVersion`, an unknown hook, a capability declared twice, a field target
outside the `plugin` namespace, or an extraction schema using a keyword the
gallery does not implement. A descriptor becomes an ordinary plugin
(`packages/plugin/src/manager/remote/remotePlugin.ts`) and passes through the
same loader, the same duplicate-name check and the same dependency resolution as
a compiled one — one registry, two kinds of plugin, not two registries.
`go/internal/plugins/registry.go` mirrors those checks for compiled packages
under the parity harness.

### The hook families are a closed set

Four families exist and the gallery owns all four: `extractor`, `database`,
`query` and `ui`. A capability declares which of them it attaches to and cannot
invent a fifth; an unknown hook name fails registration as loudly as a duplicate
plugin name. This is the constraint that keeps the contract from growing one
route per plugin idea.

The gallery binds two of the four for a remote descriptor, `extractor` and
`database`. `query` and `ui` are named so a plugin author sees the whole surface
and its shape, and a descriptor declaring either fails registration rather than
registering a hook that does nothing.

### Lifecycle and health

`GET /health` reports process liveness and `GET /ready` reports that
initialization finished — the contract the inference services already implement
(specs/1/1-python-inference-api.md), required of every plugin. The gallery
probes `/ready` before routing an extraction request and treats an unreachable
or not-ready plugin as DOWN. A successful probe holds for a short window, so a
healthy plugin costs one probe per window rather than one per entry; a failed
request expires the window at once.

### Extraction

`POST /extract` carries the entry's preview JPEG as the request body and names
the capability in a `capability` query parameter, which a plugin declaring one
capability ignores. The response is validated against that capability's own
`GET /extract.schema.json` before the gallery writes it to storage.

The schema belongs to the hook and is served by the plugin, so the gallery
validates a response without knowing what the plugin does. The gallery fetches
and checks it at registration and rejects a schema using a keyword it does not
implement (`packages/plugin/src/manager/remote/jsonSchema.ts`): an unenforced
keyword is a check the plugin author believes is running and that is not.

Mandatory validation closes the gap where only the SigLIP embedding path
validates today (`validateSiglipEmbedding` in
`packages/extractor/src/extract/image/api-server.js`) while the object and face
mappers (`packages/database/src/media/objects.js`, `faces.js`) assume shape
validity with nothing checking it on write.

### Database mapping

A capability declares a list of `{from, to}` paths, not code, and the gallery
folds the already-validated artifact onto the entry by path
(`packages/plugin/src/manager/remote/fields.ts`). There is no per-plugin mapper
module to write, review or trust.

A remote plugin writes only under the entry's `plugin` namespace, which the
database already reserves (`createStream` in
`packages/plugin/src/database/databaseMapperStreamFactory.ts` seeds `plugin:
{}`). `media.id`, `media.hash` and every built-in field are out of reach of a
descriptor fetched over the network, and the target paths a plugin declares are
exactly the record of what that plugin contributed to an entry.

### Failure isolation

A stage that cannot reach its plugin, or that receives a response its schema
rejects, records the entry in that plugin's own failure manifest,
`<storage.dir>/<plugin>-failures.ndjson`
(`packages/plugin/src/manager/remote/manifest.ts`). It does not pass the entry
through untouched, which is how `api-server.js`'s `ERROR_THRESHOLD`-then-skip
behaves today.

Data the plugin already wrote keeps serving: the stage skips an entry that
already carries the capability's artifact, so a plugin going DOWN mid-run
neither re-attempts nor invalidates what it finished.

A query over a DOWN plugin's fields still answers — the database is on disk and
the plugin's absence does not change it — but it does not degrade to no-match.
A key that no query plugin handles matches every entry rather than none:
`cmpFilter` (`packages/query/src/query/cmp-filter.js`) installs an always-true
filter and reports the miss through a handler that defaults to ignoring it, so
an unregistered plugin field and a `semantic:` term whose service is DOWN both
return the whole library. BUGS.md RV40 holds that decision: the behaviour is a
pinned parity fixture and the fix changes the meaning of every mistyped key,
not only a plugin's.

### Versioning

`apiVersion` names the wire protocol and `version` names the implementation.
Both are required and both are fixed for the life of a registration. The gallery
speaks one `apiVersion` and compares it with the same `SemVer` match the plugin
manager already applies to plugin dependencies
(`packages/plugin/src/manager/load/semver.ts`); a mismatch fails registration
rather than degrading silently.

### Observability

`GET /api/plugins.json` (`packages/server/src/api/plugins.js`) serves the
gallery's view of itself, read-only and behind the same auth as every other API
route: every registered plugin, compiled or service; for a service its URL, wire
version, live `/ready` result, and the entry fields each capability writes; and
every configured URL that failed to register, with the reason. A plugin that
never registered stays visible instead of vanishing. `gallery plugin list`
reports the same registry from the CLI.

## Code pointers

- `packages/plugin/src/manager/remote/descriptor.ts` — the descriptor schema and
  every check that makes registration fail.
- `packages/plugin/src/manager/remote/client.ts` — the gallery's side of one
  service; every call is bounded by a timeout.
- `packages/plugin/src/manager/remote/remotePlugin.ts` — descriptor to ordinary
  plugin, and the extraction task that probes, validates and writes.
- `packages/plugin/src/manager/load/loader.ts` — `loadRemotePlugin`, so a
  service reaches the same duplicate-name check as a file.
- `packages/plugin/src/manager/manager.ts` — `toServiceUrl` splits the one
  configured list into the two kinds of plugin.
- `inference-api/contract.py` — the service side of the contract, independent of
  what the service computes.
- `inference-api/services.py` — the two deployables and what each declares.
- `examples/plugins/dominant-colour.pl` — a whole plugin outside the gallery's
  languages, kept as the readable proof that the contract is writable.

## Supersedes

specs/2/1-go-gallery-port.md, "Compiled extension contract" section
(lines ~36-58): its registry design and deterministic ordering are retained for
compiled packages, but the line "the portable first release does not load Go
`.so` files... normal Go package linked into the binary" is no longer the *only*
extension mechanism — it is one of two, alongside the service contract above.
