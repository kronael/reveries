# Web App Development

The web app can be started in development mode with hot reloading. By default,
API requests are proxied to the native server at `http://localhost:3000`.

Use `REVERIES_SERVER_URL` to change the proxy target.

```sh
cd packages/webapp
REVERIES_SERVER_URL=http://127.0.0.1:49179 pnpm dev
```
