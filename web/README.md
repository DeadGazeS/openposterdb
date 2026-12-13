# web

The OpenPosterDB web UI: landing page and API docs, first-run setup, admin console (dashboard, API keys, image settings, source API keys) and the per-key settings page for API-key logins. Vue 3, TypeScript, Tailwind CSS, and Vite. In production the Go server serves the build (`dist/`) from `STATIC_DIR`; the Docker image does this at `/app/dist`.

## Scripts

| Command | What it does |
|---|---|
| `npm run dev` | Vite dev server (`http://localhost:5173`); `/api` and the free key's image routes are proxied to `http://localhost:3000` (override with `E2E_BACKEND_URL`) |
| `npm run build` | `type-check` and `build-only` in parallel |
| `npm run build-only` | Production build into `dist/` (the Dockerfile uses this) |
| `npm run preview` | Serve the production build locally |
| `npm run type-check` | `vue-tsc --build` |
| `npm run test:unit` | Vitest in watch mode (jsdom); `npx vitest run` runs once |
| `npm run test:e2e` | Playwright e2e tests (`e2e/`) |
| `npm run lint` | oxlint, then ESLint, both with `--fix` |
| `npm run format` | oxfmt over `src/` |

Node.js `^20.19.0` or `>=22.12.0`.

## E2E tests

`npm run test:e2e` needs Docker or Podman. Playwright's global setup (`e2e/global-setup.ts`) builds the image from the repository's working tree, starts it as `openposterdb-test` on port 3333 with provider keys from the root env file (dummy keys otherwise), and the teardown removes it. The server serves the UI itself, so no dev server is involved. Run with one worker (the tests share one container and database):

```bash
npx playwright test --workers=1 --project=setup --project=settings --project=chromium
```

`setup` creates the admin account, `settings` runs before `chromium` (a failure there skips the `chromium` tests), and `live` needs real provider keys. On CI the workflow starts the backend itself.

See [../docs/development.md](../docs/development.md) for running the API locally and the full test suite (`scripts/test.sh`).
