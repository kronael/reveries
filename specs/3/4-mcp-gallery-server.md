---
status: shipped
---

# MCP gallery server

## Problem

The gallery needs an agent control surface for search, entry inspection, tags,
and plugin status. A separate MCP process would duplicate HTTP
client behavior, authentication setup, error mapping, and mutation wiring.

The event log already owns tag mutations. The query engine and
route handlers already own reads. MCP must adapt those owners instead of
creating another state path.

## In-process endpoint

The `reveries` executable serves MCP at `/mcp`. The endpoint uses the same route
tree and basic-auth middleware as REST. It works at the origin root and behind
the stripping `/reveries/` proxy.

MCP builds a request for the REST route of each tool and serves it through the
route tree in process, under the caller's identity. It does not make loopback
network requests. REST and MCP errors use one validated domain error before
each transport maps the result.

MCP exposes tools only. It does not expose MCP resources in this scope.

## Tool surface

- `search(query)` returns selected entries in deterministic order.
- `get_entry(id)` returns one entry or a not-found error.
- `tag(entry_ids, tag, action)` accepts only `add` or `remove`.
- `plugins()` returns compiled and service plugin status.

Tool results include useful metadata and relative preview URLs. Vector payloads
are omitted. Search uses the database route: bare text matches metadata and
`semantic:` requests semantic search. Entry inspection uses `/api/entry/{id}`.

## Mutation

Tag tools validate their complete request before append. A
successful tool result follows durable append and projection update. Unknown
actions fail before persistence.

## Access model

Basic-auth users are the active identity boundary. An operator can give an MCP
client a dedicated user. The same user rules apply to REST and MCP.

OAuth and tag or source-path access control are deferred. Query filters
constrain entry reads and similarity seeds, but do not authorize tag targets
or files. MCP does not expose source configuration, original-file deletion,
arbitrary event actions, or filesystem paths. RV83 remains open until file routes enforce the accepted access model.

## Code pointers

- `go/cmd/reveries/main.go` owns the server and route tree.
- `go/cmd/reveries/mcp.go` owns the in-process MCP adapter.
- `go/cmd/reveries/mcp_test.go` verifies real protocol and access behavior.
- `go/cmd/reveries/events.go` owns event request handling.
- `go/internal/events` owns event validation and projection.
- `go/internal/server/auth.go` owns basic authentication.
- `go/internal/server/query_executor.go` owns prepared search.
- `specs/3/1-product-architecture.md` owns runtime and access boundaries.
