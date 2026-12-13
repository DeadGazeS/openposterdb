# Scripts

Utility scripts for testing, seeding, and regenerating example images for OpenPosterDB.

## seed.sh

Warms the OpenPosterDB cache by requesting posters for titles from the IMDB dataset. Entries are processed newest-first, using `endYear` for series (if available) and `startYear` otherwise.

Requires `title.basics.tsv` in the scripts directory — download it from <https://datasets.imdbws.com/title.basics.tsv.gz> and extract it (it is not committed to git; IMDb's non-commercial terms are in [`IMDB-LICENSE`](IMDB-LICENSE)).

```bash
./scripts/seed.sh [BASE_URL] [OPTIONS]
```

`BASE_URL` defaults to `http://localhost:3000`. A fetch counts only when it answers `200` with an image content type; missing logos and backdrops are reported as `SKIP`.

### Options

| Flag | Description | Default |
|------|-------------|---------|
| `-n, --limit NUM` | Total entries to seed (0 = unlimited) | `100` |
| `-N, --limit-per-type NUM` | Cap each type independently (e.g. 100k movies + 100k series) | none |
| `-t, --type TYPE` | `movie`, `tv`, or `both` | `both` |
| `-g, --genres GENRES` | Comma-separated genres to include (e.g. `"Action,Horror"`) | all |
| `-f, --year-from YEAR` | Minimum year (inclusive) | none |
| `-y, --year-to YEAR` | Maximum year (inclusive) | current year − 1 |
| `-k, --key KEY` | API key to use | `t0-free-rpdb` |
| `-a, --assets ASSETS` | `poster`, `logo`, `backdrop`, or `all` (all three) | `poster` |
| `-d, --dry-run` | Print matching titles without making requests | off |
| `-h, --help` | Show the usage | |

### Examples

```bash
# Seed the 100 newest titles (default)
./scripts/seed.sh http://localhost:3000

# Seed 500 movies from 2000 onwards
./scripts/seed.sh http://localhost:3000 -n 500 -t movie -f 2000

# Seed all horror and thriller titles, including logos and backdrops
./scripts/seed.sh http://localhost:3000 -n 0 -g "Horror,Thriller" -a all

# Preview what TV series from 2015-2023 would be seeded
./scripts/seed.sh http://localhost:3000 -t tv -f 2015 -y 2023 -d

# Seed 100k movies + 100k series in one run
./scripts/seed.sh http://localhost:3000 -N 100000
```

## test.sh

Runs the full test suite: backend (Go), frontend unit tests (Vitest), Playwright E2E tests, and generates a visual HTML report of all image permutations.

```bash
./scripts/test.sh
```

### What it does

1. Runs `go test` with coverage in `api-go/` and fails when total coverage is below 44 % (the same gate as CI)
2. Runs `npx vitest run` in `web/`
3. Builds the container image (Dockerfile)
4. Starts the container on port `3333` (`TEST_PORT`), loading API keys from `.env`, with throwaway `JWT_SECRET` / `SECRETS_KEY` (or `TEST_JWT_SECRET` / `TEST_SECRETS_KEY` from the environment), the free key on, and no login rate limit
5. Waits for the backend to answer (up to 60s)
6. Runs `scripts/visual-report.sh` against the running container
7. Runs Playwright E2E tests (`setup`, `settings`, `chromium`, `live` projects, one worker: they share one container and DB). Playwright's global setup rebuilds and restarts the container with provider keys from `.env`, or dummy keys when none are set; `live` tests that need real keys skip themselves
8. Removes the container and the image on exit

Requires either `podman` or `docker`. On Windows (Git Bash) run it as `MSYS_NO_PATHCONV=1 bash scripts/test.sh`, otherwise `docker run --tmpfs` fails with "invalid mount path".

## regenerate-examples.sh

Fetches example poster, logo, backdrop, and episode images and saves them to `web/public/examples/`. These are used in the web UI.

```bash
./scripts/regenerate-examples.sh [BASE_URL]
```

Defaults to `http://localhost:3000`. Uses the free API key. Fetches posters, logos, and backdrops for:

- Namakura Gatana (`tt0438075`)
- Nosferatu (`tt0013442`)
- Metropolis (`tt0017136`)
- The Cabinet of Dr. Caligari (`tt0010323`)
- The Phantom of the Opera (`tt0016220`)
- A Trip to the Moon (`tt0000417`)
- Safety Last! (`tt0014429`)
- The General (`tt0017925`)

and episode images (default, horizontal badges, blurred) for Bonanza (`tt0529483`). Logos, backdrops, and episodes that aren't available are skipped.

With `API_KEY` (or `REGEN_API_KEY`) set to an API key, it also logs in with that key and renders the preview examples (badge positions, badge and label styles, text sizes for posters, logos, and backdrops) through `/api/key/me/preview/{kind}`. Needs `jq`.

## visual-report.sh

Generates an HTML visual report (`test-report/index.html`) of image permutations for posters, logos, backdrops, and episodes (badge styles and directions, positions, label styles, text sizes, ratings limits, image sizes, image source, textless, blur). Expects a running instance on port 3333 (e.g. the container started by `test.sh`) and uses the free API key; override with `BASE_URL`, `API_KEY`, or `TEST_PORT`.

```bash
./scripts/visual-report.sh
```

## test-entrypoint.sh

Tests `entrypoint.sh`: `setup_data_dirs` creates `CACHE_DIR` and `DB_DIR`, and a non-root start runs the command directly. Run it as a non-root user (the second case is skipped as root).

```bash
sh scripts/test-entrypoint.sh
```

## test-constants.sh

Shared values sourced by `test.sh` and `visual-report.sh`: `TEST_PORT` (`3333`), `TEST_JWT_SECRET`, `TEST_FREE_API_KEY` (`t0-free-rpdb`). `.github/workflows/test.yml` repeats them; change both together.
