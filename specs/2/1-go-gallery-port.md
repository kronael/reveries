---
status: partial
---

# Go gallery and CLI port

## Outcome

Replace the Node gallery backend and CLI with one Go binary while retaining the
React webapp and the Python inference service. The first shippable Go version must be a
behavioral transcode, not a redesign: existing configuration, commands, file
formats, URLs, browser data, and failure behavior remain compatible.

Node 22.23.2 and pnpm 10.14.0 define the oracle at commit `d085a9f`. Node is
removed from the runtime image only after differential and end-to-end gates
pass. It may remain as a development-only frontend build tool.

## Layout

All Go code lives below `go/` during migration:

```text
go/
├── cmd/gallery/          executable composition only
├── internal/             config, pipeline, storage, server, and CLI packages
├── plugins/              built-in compiled extension packages
├── parity/               JSONL fixture runners and normalizers
├── go.mod
└── Makefile
```

Packages follow the existing pipeline boundaries rather than translating the
monorepo directory tree mechanically. Dependency direction is inward: leaf
types and file contracts do not import CLI, server, or concrete plugins.

## Compiled extension contract

> Superseded in part by `specs/3/2-plugins-as-microservices.md`: compiled
> packages are no longer the *only* extension mechanism. Anything with its
> own model, runtime, or vendored dependency ships as a separate HTTP
> service instead; the registry rules below still govern compiled,
> in-process, dependency-free capabilities.

The portable first release does not load Go `.so` files. Each extension is a
normal Go package linked into the binary and registered explicitly in a sorted
list. Registration fails on duplicate names, unsupported API versions, missing
dependencies, or dependency cycles.

The registry preserves the current capability families:

- extractor stages and storage writers;
- database mappers and migrations;
- query transforms, preparation, filters, mappers, and ordering;
- server routes and browser assets;
- CLI contributions required by shipped plugins.

Every module exposes immutable metadata: name, version, extension API version,
dependencies, and capabilities. Capability interfaces receive only narrow
service contracts. They do not receive the application container or another
plugin's concrete type. Startup order and hook order are deterministic.

React/browser plugins remain TypeScript modules built with the webapp. A Go
plugin may provide their static asset and HTTP/data counterpart, but it cannot
execute Go in the browser.

## Parity method

`go/parity` runs the production JavaScript oracle and the Go candidate against
the same fixture directory and emits versioned JSON Lines. Each observation
records command, args, normalized environment, exit code, stdout/stderr events,
created or changed files, HTTP status/headers/body, and stable hashes. Dynamic
ports, absolute temporary paths, process IDs, and elapsed time are normalized;
semantic data is not normalized away.

Gates are cumulative:

1. scalar types, SemVer, file types, config expansion, and logging;
2. query parser/AST/transforms and event ordering;
3. storage streams, atomic writes, indexes, and journals;
4. plugin validation, dependency order, and hook results;
5. extraction metadata and Python API client failures;
6. database JSON and migrations;
7. server routes, prefix handling, ranges, caching, and shutdown;
8. every CLI help page, option, exit code, and end-to-end workflow.

A mismatch is fixed in Go unless a TypeScript defect is first recorded in
`BUGS.md`, approved, fixed in the oracle, and captured by a regression fixture.

## Delivery gates

- `make -C go test`, `make -C go right`, and the full differential suite pass.
- A gallery produced by Node is readable by Go and vice versa without rewrite.
- The existing React build is served unchanged by Go.
- SIGINT and SIGTERM stop HTTP, pipeline, and child processes gracefully.
- The final gallery image contains the Go binary and static webapp only.
- Compose exposes only gallery; inference remains internal and reports
  readiness.
- Production-data smoke tests pass within measured host memory and disk limits.
