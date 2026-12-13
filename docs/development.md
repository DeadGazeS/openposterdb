# Building from Source

Most self-hosters should use Docker (see the [README](../README.md)). These instructions are for local development or running without Docker. To run the working tree in Docker instead, `make up` builds the app image locally (`docker-compose.yml` + `docker-compose.local.yml`) and serves it on `localhost:3000`; `make env` creates the env file with generated secrets, `make logs` / `make down` / `make nuke` do what they say (`nuke` removes this project's containers, images, and volumes).

## Requirements

- Go 1.26+
- Node.js 20.19+ or 22.12+ (for the admin UI)
- A [TMDB API key](https://www.themoviedb.org/settings/api) (image requests answer `503` without one)
- At least one ratings source: [MDBList API key](https://mdblist.com/preferences/) (preferred — covers all 9 rating sources), [OMDb API key](https://www.omdbapi.com/apikey.aspx), or [Trakt Client ID](https://trakt.tv/oauth/applications)
- Optional: [Fanart.tv API key](https://fanart.tv/get-an-api-key/) and [TheTVDB key](https://thetvdb.com/api-information) (extra artwork sources; TheTVDB also for episode numbering)
- Docker or Podman for the e2e tests and the OCR service

## API

```bash
cd api-go
cp ../.env.example .env   # the server reads .env from the working directory
# Edit .env — set JWT_SECRET and SECRETS_KEY (each: openssl rand -hex 32);
# provider keys (TMDB, MDBList/OMDb, ...) go here or in the admin UI
go run ./cmd/server/
```

Run it from `api-go/`: the font and icons are read from `assets/` relative to the working directory (see [`api-go/assets/README.md`](../api-go/assets/README.md)). `CACHE_DIR` and `DB_DIR` default to `./cache` and `./db` there. See [Configuration](configuration.md) for the full list of environment variables.

## Web UI

```bash
cd web
npm install
npm run dev        # Vite dev server (http://localhost:5173), proxies /api to localhost:3000
npm run build      # type-check + production build into web/dist
```

`npm run dev` serves the UI at `http://localhost:5173` and proxies `/api` and the free key's image routes to the API on `localhost:3000`. To serve the production build from the API instead, set `STATIC_DIR=../web/dist` (relative to `api-go/`); the UI is then at `http://localhost:3000`. On first visit you'll be prompted to create an admin account.

If you access the UI over plain HTTP (no reverse proxy with TLS), add `COOKIE_SECURE=false` to your `.env` — otherwise the browser will silently drop auth cookies and login will appear broken.

## Tests

```bash
(cd api-go && go vet ./... && go test ./...)   # backend; CI and scripts/test.sh fail below 44 % coverage
(cd web && npx vitest run)                     # frontend unit tests
(cd web && npm run type-check && npm run lint) # lint applies its fixes in place
bash scripts/test.sh                           # everything, including Playwright e2e
```

The e2e tests (`web/e2e/`, `npm run test:e2e` in `web/`) need Docker or Podman: Playwright's global setup builds the image from the working tree and starts it on port 3333 with provider keys from the env file (dummy keys otherwise). Run them with `--workers=1` (they share one container and database); the `settings` project runs before `chromium`, and `live` needs real keys. A killed run leaves the `openposterdb-test` container behind (`docker rm -f openposterdb-test`). On Windows (Git Bash), prefix the commands with `MSYS_NO_PATHCONV=1`. See [`scripts/README.md`](../scripts/README.md).

## Text check service (OCR)

The optional OCR container for Kitsu / MAL posters lives in `ocr/` (Python, RapidOCR with PaddleOCR PP-OCRv5 mobile models; see [Text check](api.md#text-check-kitsu--mal-posters)). Its image bakes in every model and the fonts the reader needs, so it runs offline as a non-root user. Users never build it: `docker-compose.yml` pulls `ghcr.io/deadgazes/openposterdb-ocr`, which the GitHub workflows build for `linux/amd64` and `linux/arm64` like the app image (branch builds in `docker-build.yml`, releases in `release.yml`); only `docker-compose.local.yml` (`make up-ocr`) builds from `ocr/`.

```bash
make up-ocr                       # app + OCR container, built locally (set OCR_ENABLED=true in the env file)
docker build -t openposterdb-ocr:local ocr
```

The decision logic (`ocr/check.py`) is tested without models; the service tests need the image. Run them as the service runs in production, as the `ocr` user with downloads blocked, so a file the image is missing shows up as a failure:

```bash
# from the repo root, Git Bash
MSYS_NO_PATHCONV=1 docker run --rm --entrypoint "" -u root -v "$(pwd -W)/ocr/tests:/app/tests:ro" \
  openposterdb-ocr:local sh -c "pip install -q pytest >/dev/null &&
    export HTTPS_PROXY=http://127.0.0.1:9 HTTP_PROXY=http://127.0.0.1:9 NO_PROXY=127.0.0.1,localhost &&
    runuser -u ocr -- python -m pytest -q -p no:cacheprovider tests"
```

The app and the service share a check version per profile: `TextCheckVersion` / `CHECK_VERSION` for `anime`, `TextCheckVersionGeneral` / `GENERAL_VERSION` for `general` (`api-go/internal/services/textcheck.go`, `ocr/check.py`). When a profile's thresholds or matching rules change, bump both of its constants, so its stored verdicts are checked again.

## Tech stack

- **API**: Go, net/http + SQLite, image for rendering
- **Web**: Vue 3, TypeScript, Tailwind CSS, Vite; Vitest and Playwright for tests
- **OCR**: Python, RapidOCR (optional, `ocr/`)

See [Architecture](architecture.md) for how caching and rendering work internally.
