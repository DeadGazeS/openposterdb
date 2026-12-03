# Building from Source

Most self-hosters should use Docker (see the [README](../README.md)). These instructions are for local development or running without Docker.

## Requirements

- Go 1.26+
- Node.js 20.19+ (for the admin UI)
- A [TMDB API key](https://www.themoviedb.org/settings/api)
- At least one ratings source: [MDBList API key](https://mdblist.com/preferences/) (preferred — covers all 9 rating sources), [OMDb API key](https://www.omdbapi.com/apikey.aspx), or [Trakt Client ID](https://trakt.tv/oauth/applications)
- Optional: [Fanart.tv API key](https://fanart.tv/get-an-api-key/) (enables Fanart.tv as an alternative or preferred image source)

## API

```bash
cd api-go
cp ../.env.example .env   # the server reads .env from the working directory
# Edit .env — set JWT_SECRET and SECRETS_KEY (each: openssl rand -hex 32);
# provider keys (TMDB, MDBList/OMDb, ...) go here or in the admin UI
go run ./cmd/server/
```

See [Configuration](configuration.md) for the full list of environment variables.

## Web UI

```bash
cd web
npm install
npm run dev        # development
npm run build      # production
```

The web UI will be available at `http://localhost:3000`. On first visit you'll be prompted to create an admin account.

If you access the UI over plain HTTP (no reverse proxy with TLS), add `COOKIE_SECURE=false` to your `.env` — otherwise the browser will silently drop auth cookies and login will appear broken.

## Text check service (OCR)

The optional OCR container for Kitsu / MAL posters lives in `ocr/` (Python, RapidOCR with PaddleOCR PP-OCRv5 mobile models; see [Text check](api.md#text-check-kitsu--mal-posters)). Its image bakes in every model and the fonts the reader needs, so it runs offline as a non-root user. Users never build it: `docker-compose.yml` pulls `ghcr.io/deadgazes/openposterdb-ocr`, which the GitHub workflows build (branch builds in `docker-build.yml`, releases in `release.yml`); only `docker-compose.local.yml` (`make up-ocr`) builds from `ocr/`.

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
- **Web**: Vue 3, TypeScript, Tailwind CSS, Vite

See [Architecture](architecture.md) for how caching and rendering work internally.
