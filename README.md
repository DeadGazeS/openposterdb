# OpenPosterDB

[![GitHub](https://img.shields.io/badge/GitHub-DeadGazeS%2Fopenposterdb-181717?logo=github&style=flat)](https://github.com/DeadGazeS/openposterdb)

OpenPosterDB is a self-hosted service that generates custom movie and TV posters, logos, backdrops, and episode stills with rating overlays. It's designed as a drop-in replacement for RPDB (Rating Poster Database) and plugs directly into your media server.

Pull artwork from TMDB (or optionally Fanart.tv, TheTVDB, Kitsu, and MyAnimeList) and combine it with ratings from IMDb, TMDB, Rotten Tomatoes, Metacritic, Trakt, Letterboxd, MyAnimeList, MDBList, and Roger Ebert — all rendered into clean, branded image overlays you control.

- [Website](https://openposterdb.com)
- [GitHub](https://github.com/DeadGazeS/openposterdb)
- [Container Image (ghcr.io)](https://github.com/DeadGazeS/openposterdb/pkgs/container/openposterdb)
- [Documentation](docs/README.md)

---

## Highlights

- **Everything self-hosted** — your keys, your data, no third-party dependency for image serving.
- **Drop-in RPDB compatibility** — same API shape, so existing Plex/Jellyfin/AIOMetadata/AIOStreams setups can switch over.
- **Fully customisable overlays** — per-source badge colours, badge style, shape, and size.
- **Works with the tools you already use** — Plex, Jellyfin, AIOMetadata, and AIOStreams.

## Features

### Image generation
- **Posters, logos, backdrops, landscapes, and episode stills** — generated on demand with rating overlays. A landscape is a 16:9 backdrop that prefers one with the title as text, for wide tiles ([details](docs/api.md#landscape)).
- **Per-source badge colours** — logo background, text background, border, and text colour for every rating source. Rotten Tomatoes gets separate settings for each logo variant (Certified Fresh, Fresh, Rotten, Verified Hot, and more).
- **Anti-aliased rendering** — smooth rounded and pill badge shapes with crisp border rings.
- **Flexible layouts** — badge style (logo/number arrangement: left-right, right-left, top-bottom, or bottom-top), shape, size, and aspect-ratio fitting are all configurable, plus a per-kind **badge layout grid**: set how many badges (per row × rows) sit on each of the four sides (top/right/bottom/left), each anchored to a start position, with a configurable fill order. The total number of ratings shown equals the sum of the four sides; with *even distribution*, fewer ratings than slots are spread evenly over the sides instead of filling them one after another.
- **Independent sizing up to 400%** — text, badge, and logo size sliders per image type (50–400%).
- **High-resolution label style** — a `High Res` label option renders each rating source's crisp, source-SVG logo (instead of the 48px official PNGs).
- **Aspect-ratio fitting** — poster fit modes (`native`/`cover`/`pad`/`blur`) keep non-2:3 posters from being cropped.
- **Episode blur** — optional blur for spoiler protection.
- **Episodes beyond TMDB** — episode images come from TMDB, TheTVDB, or Kitsu in the artwork source order; episodes TMDB doesn't know are looked up on TheTVDB, and with a TheTVDB key the season and episode numbers can be read in a TheTVDB order (aired, DVD, absolute, …) instead of TMDB's ([details](docs/api.md#episode)).
- **Artwork source list** — order TMDB, Fanart.tv, TheTVDB, Kitsu, and MAL with the arrows, switch sources off with the eye; the first source with an image wins. Sources without a key are off; every source can be switched off ([details](docs/api.md#artwork-sources)).
- **Prefer textless posters and title logo** — every source is asked for a poster without text first; on a textless poster the title's logo can be drawn (auto-placed clear of the badges, 40–90 % wide), with a soft shadow only where it would blend into the poster. SVG logos from TMDB are supported ([details](docs/api.md#title-logo-on-textless-posters)).
- **Optional text check** for Kitsu / MAL posters and TheTVDB's textless posters (`OCR_ENABLED=true`, compose profile `ocr`; the image is pulled from ghcr.io, nothing is built; `make up-ocr` builds it locally for development): a small second container reads the poster, so *Prefer textless posters* and the title logo can tell which anime posters really have no text. Optional AnimeText detector for stylised titles (`OCR_ANIMETEXT_ENABLED=true` + `HF_TOKEN`). See [Text check](docs/api.md#text-check-kitsu--mal-posters). Credits: [PaddleOCR](https://github.com/PaddlePaddle/PaddleOCR) PP-OCRv5 and [RapidOCR](https://github.com/RapidAI/RapidOCR) (Apache-2.0); optional [AnimeText](https://huggingface.co/deepghs/AnimeText_yolo) detector (GPL-3.0, non-commercial training data).
- **Anime IDs** — `kitsu:` and `mal:` IDs, with ratings from the matching IMDb / TMDB title; with Kitsu / MAL in the source list, their posters and backdrops are used for anime ([details](docs/api.md#anime-ids-kitsu--mal)).

### Ratings
- Aggregates ratings from the MDBList, OMDb, Trakt, and TMDB APIs across all ten rating sources: IMDb, Rotten Tomatoes (critics and audience), Metacritic, TMDB, Trakt, Letterboxd, MyAnimeList, MDBList, and Roger Ebert.
- Configurable **rating order and per-source exclusion** — reorder with the arrows, hide a source with the eye toggle. The number of ratings shown is driven by the layout grid.
- Ratings are cached so repeated requests are fast and don't hammer the providers.
- **Optional keyless sources** (off by default): IMDb's ratings dataset as the first IMDb source (`IMDB_RATINGS_DATASET=true`) and its episode dataset to resolve episode IMDb ids TMDB doesn't know (`IMDB_EPISODE_DATASET=true`), both personal / non-commercial use only, and [PublicMetaDB](https://publicmetadb.com) to fill missing Rotten Tomatoes, Metacritic, Letterboxd, and Roger Ebert ratings (`PUBLICMETADB_RATINGS=true`). See [Configuration](docs/configuration.md#api-keys).

### Configuration & keys
- **Per-key settings** — override the artwork source list, language, textless / title logo, and badge settings for each API key.
- **Key check** — a *Check key* button tests each source key against its provider (valid / invalid / request limit reached).
- **Multi-key pools** — comma-separated keys with automatic rotation and 429 back-off for MDBList, Fanart.tv, OMDb, and Trakt.
- **Encrypted at rest** — service keys are encrypted in the SQLite database.
- **Settings backup & restore** — export and import your full configuration, optionally including external service keys and API keys, from the admin panel.
- **Free key mode** — optionally enable a shared free API key so the public image endpoints work without per-user keys.

### Operations
- **Multi-layer caching** — in-memory (TTL/weight-bounded), filesystem, and SQLite with staleness-aware refresh. An optional disk cap (`CACHE_MAX_SIZE`) deletes the least recently served images.
- **Offline ID mapping** — IMDb ↔ TMDB ↔ TVDB and anime (MAL / Kitsu / AniList) cross-references come from public mapping lists, refreshed daily and kept on disk, so most lookups need no API call. An IMDb ID TMDB doesn't know is looked up on TheTVDB (with a key) and in the anime list (Kitsu / MAL) before it fails.
- **Health checks** — `/api/health` (process up) and `/api/ready` (database reachable) for Docker and orchestrators; a shutdown waits for running renders to finish.
- **Full admin UI** — a Vue 3 dashboard covering stats, global and per-key image settings, API key management, cache purging (all / per-kind / per-title), an update notice for new releases, and an interactive API reference at `/docs`.
- **Secure auth** — Argon2 password hashing, JWT access tokens, rotating refresh tokens, and API-key auth.

## Self-hosting

```bash
cp .env.example .env
# Set JWT_SECRET and SECRETS_KEY (each: openssl rand -hex 32) — the server
# won't start without both; `make env` fills them in. Add TMDB_API_KEY for
# artwork and MDBLIST_API_KEY (or OMDB_API_KEY) for ratings — or add them
# later in the admin UI.
docker compose up -d
```

Then open **http://localhost:3000** and create your admin account.

The optional text check container is pulled from `ghcr.io/deadgazes/openposterdb-ocr` like the app image (nothing is built on your machine): set `OCR_ENABLED=true` in `.env` and start it with `docker compose --profile ocr up -d`.

> **Plain HTTP from another machine?** Login cookies are HTTPS-only by default. If you open the admin UI over
> `http://` on anything other than `localhost` (e.g. `http://192.168.1.10:3000`), set `COOKIE_SECURE=false` in
> `.env` — otherwise the browser drops the session cookie and login silently does nothing.

TMDB is required for artwork — it can be set in `.env` or later via the admin UI (Settings → Source API Keys) without restarting. MDBList is recommended (a single key covers all nine rating sources). Fanart.tv, TheTVDB, OMDb, and Trakt keys can also be added through the admin UI without restarting.

## Connect your media server

Grab an API key from the admin UI and point your media server at it:

- **[AIOMetadata](docs/media-servers.md#aiometadata)** — poster/backdrop/landscape/logo/episode URL templates
- **[AIOStreams](docs/media-servers.md#aiostreams)** — built-in poster service for catalogue posters
- **[Jellyfin](docs/media-servers.md#jellyfin)** — dedicated remote image provider plugin
- **[Plex](docs/media-servers.md#plex)** — Custom Metadata Provider (PMS 1.43+)

Any client that fetches images by URL works — see the [API Reference](docs/api.md).

## Documentation

- [Connecting a Media Server](docs/media-servers.md) — AIOMetadata, AIOStreams, Jellyfin, Plex
- [Configuration](docs/configuration.md) — all environment variables
- [API Reference](docs/api.md) — endpoints, parameters, image sizes
- [Deployment](docs/deployment.md) — reverse proxy and CDN
- [Architecture](docs/architecture.md) — caching internals

## Acknowledgments

**Original project**: [PNRxA/openposterdb](https://github.com/PNRxA/openposterdb) — OpenPosterDB was originally developed in Rust by [PNRxA](https://github.com/PNRxA). This fork reimplements it in Go with a Vue web frontend; most of the code was AI-generated.

**Data & image providers**: [TMDB](https://www.themoviedb.org/) (this product uses the TMDB API but is not endorsed or certified by TMDB), [MDBList](https://mdblist.com/), [OMDb](https://www.omdbapi.com/), [Fanart.tv](https://fanart.tv/), [TheTVDB](https://thetvdb.com/), [PublicMetaDB](https://publicmetadb.com/), [Kitsu](https://kitsu.io/), [AniList](https://anilist.co/), [IMDb datasets](https://developer.imdb.com/non-commercial-datasets/), [RPDB](https://ratingposterdb.com/) (API design inspiration), [Simple Icons](https://simpleicons.org/).

**ID mapping lists**: [Fribb/anime-lists](https://github.com/Fribb/anime-lists), [0xConstant1/dins-mappings](https://github.com/0xConstant1/dins-mappings), [0xConstant1/Wikidata-Fetcher](https://github.com/0xConstant1/Wikidata-Fetcher).

**Rating sources**: [IMDb](https://www.imdb.com/), [Rotten Tomatoes](https://www.rottentomatoes.com/), [Metacritic](https://www.metacritic.com/), [Trakt](https://trakt.tv/), [Letterboxd](https://letterboxd.com/), [MyAnimeList](https://myanimelist.net/), [MDBList](https://mdblist.com/), [Roger Ebert](https://www.rogerebert.com/).

## Licence

[MIT](LICENSE)
