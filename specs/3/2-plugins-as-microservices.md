---
status: shipped
---

# Plugins as services

## Purpose

Model weights and runtime dependencies belong outside the gallery process.
Plain HTTP and JSON let a plugin use its own language without a gallery-specific
compiler or generated client. Compiled Go packages remain available for local
capabilities that do not need another runtime.

The gallery owns the query language and durable data layer. Service plugins
provide extraction and database fields through a fixed contract.

## Discovery and validation

The operator configures each service by base URL: `extractor.apiServer.url`
names the embedding service, which also answers semantic text embedding, and
`pluginManager.plugins` lists the others. The gallery pulls `GET /plugin.json`;
no public push-registration endpoint exists.
The descriptor supplies name, version, API version, capabilities, media types,
artifact suffixes, hooks, and field paths.

One registry owns compiled extensions and service descriptors. Registration
rejects duplicate names or capabilities, incompatible API versions, unknown
hooks, unsupported schema keywords, and field targets outside `plugin`.
The hook families are `extractor`, `database`, `query`, and `ui`.
Remote descriptors bind `extractor` and `database`; remote `query` and `ui`
hooks fail registration.

A service declares its own extraction schema at `GET /extract.schema.json`.
The gallery validates the schema at registration and validates every response
before artifact publication. Field mapping uses declared paths, never a remote
mapper module. A service reaches built-in entry fields through three artifacts
only, each read by the gallery's own mapper: `semantic-embeddings.json` fills
`semanticEmbedding` and `similarityHash`, `objects.json` fills `objects`, and
`faces.json` fills `faces`. One service owns each of them. The suffixes in
`go/internal/plugins/artifacts.go` are reserved for the gallery and fail
registration.

## Health and extraction

`GET /health` reports process liveness. `GET /ready` reports initialized
capabilities. The gallery probes readiness before extraction and caches a
successful probe for a short interval. A failed request expires that result.
All requests have a configured deadline.

`POST /extract` receives a preview JPEG and a `capability` query parameter.
The service returns the declared artifact. An unreachable service, invalid
response, or failed extraction produces a visible failure and a failure
manifest. Completed artifacts remain readable and do not require the service
for ordinary database queries.

Semantic query preparation requires the embedding service. An unavailable
embedding service returns an error under
[the semantic contract](3-semantic-search-quality.md).

## Status

`GET /api/plugins.json` reports compiled and service plugins through the same
access middleware as other APIs. Service status includes URL, version, the
result of the last readiness probe, fields, and registration errors. A configured service that fails to
register remains visible. The batch commands, the server, and `reveries plugin
list` fill the registry through one loader, so all of them describe the same
services.

## Code pointers

- `go/internal/plugins/registry.go` owns registry metadata and validation.
- `go/internal/plugins/compiled.go` owns linked Go extension registration.
- `go/internal/plugins/service.go` owns discovery, schema validation, deadlines,
  readiness, response validation, and declared field mapping.
- `go/internal/extractor/pipeline.go` owns artifact publication and failures.
- `go/cmd/reveries/plugins_http.go` owns the HTTP status endpoint.
- `go/cmd/reveries/cli_plugin.go` owns CLI listing.
- `inference-api/contract.py` owns the service HTTP contract.
- `inference-api/services.py` owns embedding and vision descriptors.
- `examples/plugins/dominant-colour.pl` demonstrates a plugin in core Perl.
