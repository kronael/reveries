# Reveries webapp development

The React 19, Tailwind 4, Vite application provides Reveries' browser UI.
It keeps the `@home-gallery/*` package names in this checkout.
Set `webapp.title: Reveries` in the gallery configuration for the browser tab.
Some hardcoded loader labels still use the upstream name.
The server serves its static build and injects application configuration.
There is no separate production frontend server process.

Use the [screen reference](../../SCREENS.md) for every route and overlay.
Use [flows](../../FLOWS.md) for user tasks, persistence, and failure outcomes.
[ARCHITECTURE.md](../../ARCHITECTURE.md) documents backend capabilities and the incomplete Go HTTP surface.

## Start Vite

Use the root workspace's Node `22.23.2` and pnpm `10.14.0` from [package.json](../../package.json).
Prepare and build workspace dependencies from the repository root:

```sh
pnpm install
pnpm build
```

Start an already configured Go gallery server separately, then run:

```sh
cd packages/webapp
GALLERY_SERVER_URL=http://127.0.0.1:3000 pnpm dev
```

[Vite configuration](vite.config.ts) reads **`GALLERY_SERVER_URL`**, not `API_PROXY`.
It defaults to `http://localhost:3000` and proxies `/api`, `/files`, and `/text-embed`.
The proxy uses `changeOrigin: true` and `secure: false`. It is a development configuration, not a production access boundary.

Vite does not import or extract media. The backend must already serve useful data.
The dev [state injection plugin](vite/inject-app-state.ts) supplies only the configured development state.
It does not automatically copy the backend's injected downloadable-source list, browser plugins, or feature flags.
The Go backend can supply paged entries and previews, but semantic text, tree, plugin-status, and source routes are missing there.
Use a separately running Node reference only when checking frontend behavior against the parity target during development.

## Build and preview

```sh
pnpm --filter @home-gallery/webapp build
```

Run that command from the repository root. The Vite output directory is `packages/webapp/dist`.
The Node server packaging places the bundle under its own `dist/public`.
`Dockerfile.gallery` copies the packaged bundle from the Node image into `/app/public`.
Sources: [webapp scripts](package.json), [server package](../server/package.json), [Go Dockerfile](../../Dockerfile.gallery).

`pnpm --filter @home-gallery/webapp serve` runs Vite preview for built assets.
It is not a replacement for the gallery's runtime APIs or production state injection.

## Source map

| Area | Responsibility |
| --- | --- |
| [AppRoutes.tsx](src/AppRoutes.tsx) | All route registrations and optional page gates |
| [AppContext.tsx](src/AppContext.tsx) | Browser query plugin setup and loader/error screen |
| [init](src/init) | Injected entries, database sync, event loading, and async query updates |
| [navbar](src/navbar) and [list](src/list) | Search, selection controls, virtualized stream, and date scrollbar |
| [single](src/single) | Media viewer, details, annotations, keyboard shortcuts, and gestures |
| [dialog](src/dialog) | Single/bulk tag editor, suggestions, and help |
| [year](src/year), [tags](src/tags), [map](src/map) | Secondary browsing routes and map popups |
| [store](src/store) | Entry/event state and persisted search, selection, and viewer preferences |
| [api](src/api) and [offline](src/offline) | HTTP/SSE clients and IndexedDB tree cache |
| [plugin](src/plugin) | Browser year, similar-image, and face query integration |

The [shared semantic plugin](../plugin/src/query/semanticQueryPlugin.ts) rewrites browser free text and requests a text embedding.
Structured metadata filtering and vector ranking run in the browser over loaded entries.
The Node API's bare-text meaning differs. Test explicit queries when comparing those paths.
The root [query reference](../../QUERIES.md) defines supported syntax and unknown-expression behavior.

## Browser state and diagnostics

Local storage uses `gallery-search`, `gallery-edit-mode`, and `gallery-single-view`.
IndexedDB uses database `gallery` with a `trees` store.
These names are shared within an origin. A saved selection or query can explain unexpected results during development.
Clearing site data removes preferences and cached catalogue data. It does not undo accepted server events.

The `disabled` query parameter adds feature flags at configuration initialization.
For example, `?disabled=offlineDatabase` chooses paged database loading for that page load.
Repeated parameters can add more flags. UI flags do not implement server authorization.
See [config hook](src/config/useAppConfig.ts) and [database loader](src/init/useLoadDatabase.ts).

A failed database fetch can leave partial content with only a console log.
A failed query produces an alert and clears results.
Tag POSTs apply locally before the request completes, and the current client does not reject HTTP error statuses.
Check server events after testing writes. A closed tag dialog is not a durable-save guarantee.

The production PWA setup skips registration on localhost or when `pwa` is disabled.
The cache does not promise offline access to all images, videos, or maps.
See [PWA plugin](vite/pwa-conditional-plugin.ts) and [screen persistence](../../SCREENS.md#persistence-and-recovery).

## Checks

```sh
pnpm --filter @home-gallery/webapp test
```

The package tests cover face/similar query behavior and search-error extraction.
They do not walk every route or certify keyboard accessibility.
The [Playwright suite](../../tests/e2e) checks a separately running gallery through `GALLERY_URL`.
It is a separate npm project outside the root workspace.
Follow the [source-pinned setup](../../INSTALL.md#install-and-run-playwright) before running it.
Its search selector can skip the search test in this build, so inspect skips before claiming search coverage.
Use the [verification reference](../../ARCHITECTURE.md#verification-gates) for exact limits.
