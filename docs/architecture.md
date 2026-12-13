# Architecture

Internal reference for how OpenPosterDB caches and renders images. You don't need any of this to self-host — it's here for contributors and anyone debugging cache behaviour.

- [Tech stack](#tech-stack)
- [Cache architecture](#cache-architecture)
- [Clearing the cache](#clearing-the-cache)

## Tech stack

- **API**: Go, net/http + SQLite, image for rendering
- **Web**: Vue 3, TypeScript, Tailwind CSS, Vite

## Cache architecture

Images are cached in three layers: in-memory (MemCache), filesystem, and SQLite metadata. Cache keys encode all the settings that affect the rendered output so that different configurations produce separate cached files.

### Filesystem layout

```
{CACHE_DIR}/
├── base/
│   ├── posters/{tmdb_size}/  # Raw TMDB downloads of every kind (CDN size: w780, or original for large / very-large)
│   └── fanart/           # Raw fanart.tv downloads ({fanart_id}.{ext})
├── posters/{id_type}/    # Rendered poster JPEGs
├── logos/{id_type}/       # Rendered logo PNGs
├── backdrops/{id_type}/   # Rendered backdrop JPEGs
├── landscapes/{id_type}/  # Rendered landscape JPEGs
├── episodes/{id_type}/   # Rendered episode JPEGs
└── preview/{subdir}/      # Preview images for the settings UI
```

Kitsu, AniList, and TheTVDB artwork is downloaded per render, not kept under `base/`. Base TMDB files are revalidated after `IMAGE_STALE_SECS` (default 0 = never) with a conditional request. The offline ID lists and the optional IMDb datasets live in `{DB_DIR}/mappings/`, not in the cache directory.

### In-memory caches

| Cache | Key | Lifetime |
|---|---|---|
| Rendered images (`ImageMem`) | cache key | `IMAGE_MEM_CACHE_MB` (default 512), 1 h TTL, 30 min idle; staleness re-checked every 60 s |
| ID resolutions (`IDs`) | `{id_type}/{id_value}`, for an episode id under TheTVDB numbering plus `@tvdb-{order}` and `@r` when renumbered (`IDCacheKey`) | 50k entries, 24 h hard limit; refreshed in the background after 1 h (10 min for a degraded one); a 404 is kept 10 min |
| Ratings (`Ratings`) | `{tmdb_id}/{movie,tv}`, `{show_tmdb_id}/episode/S{s}E{e}`, or `imdb:{id}/…` without a TMDB id (`ratingsCacheKey`) | 50k entries, 72 h hard limit; refreshed after 24 h (6 h for titles under 30 days old or without a date, 30 min when a provider failed, 2 min when all failed) |
| TMDB / Fanart.tv image lists | per client | 30 min |
| Kitsu / AniList lookups | per client | 30 min |
| TheTVDB records | per client | 24 h |
| API key + effective settings | key hash / key id | 60 s |
| `/c/` served entries (`HashRegistry`) | hash + id + kind + size | 100k entries, 48 h |

Expired ID and ratings entries are served while one background refresh runs (`ResolveIDCachedCtx`, `FetchRatingsCachedCtx`), so a cached image never waits on them; background re-renders fetch ratings fresh.

### Cache key format

Cache keys uniquely identify a rendered image. They are used as keys in the in-memory cache and stored in the `image_meta` SQLite table.

All kinds share one shape — `{id_type}/{id_value}{variant}{suffixes}` — the suffixes are appended in a fixed per-kind order, followed by a common tail:

**Poster:**
```
{id_type}/{id_value}{variant}{ratings}{badge_style}{label_style}{badge_direction}{layout}{text_size}{badge_size}{badge_width}{badge_height}{logo_size}{badge_shape}{badge_alpha}{fit}{image_size}{tail}
```

**Logo:**
```
{id_type}/{id_value}{variant}{ratings}{badge_style}{label_style}{layout}{text_size}{badge_size}{badge_width}{badge_height}{logo_size}{badge_shape}{badge_alpha}{image_size}{tail}
```

**Backdrop:**
```
{id_type}/{id_value}{variant}{ratings}{badge_style}{label_style}{badge_direction}{layout}{text_size}{badge_size}{badge_width}{badge_height}{logo_size}{badge_shape}{badge_alpha}{edge_inset}{lang}{image_size}{tail}
```

**Landscape:**
```
{id_type}/{id_value}{variant}{ratings}{badge_style}{label_style}{badge_direction}{layout}{text_size}{badge_size}{badge_width}{badge_height}{logo_size}{badge_shape}{badge_alpha}{edge_inset}{lang}{image_size}{tail}
```

**Episode:**
```
{id_type}/{id_value}{variant}{ratings}{badge_style}{label_style}{badge_direction}{layout}{text_size}{badge_size}{badge_width}{badge_height}{logo_size}{badge_shape}{badge_alpha}{blur}{image_size}{tail}
```

**Tail (every kind):**
```
{render_epoch}{colours}{artwork_order}{original_lang}{kitsu_mal_round}{title_logo}{episode_numbering}
```

Suffix order comes from `SettingsCacheSuffixWithRatings` (`internal/services/cachesuffix.go`); every suffix is emitted unconditionally except the ones marked "only when…" or limited to some kinds in the table below (defaults produce no token so existing keys stay stable). The badge style and direction are resolved before the key is built (`ServeImage`), so `.sd` and `.dd` never appear.

### Suffix reference

| Suffix | Format | Example | Description |
|---|---|---|---|
| Ratings | `@{chars}` | `@eil` | One char per badge actually drawn, in drawing order, no commas (`e`=MAL, `i`=IMDb, `l`=Letterboxd, `c`=RT, `a`=RT Audience, `m`=Metacritic, `t`=TMDB, `k`=Trakt, `d`=MDBList score, `r`=Roger Ebert); `@` alone when there are none |
| Badge style | `.s{style}` | `.slr`, `.stb` | `lr` = logo left, `rl` = value left, `tb` = logo top, `bt` = value top (legacy aliases `h`/`v` accepted); resolved via `ForShape` (a pill is always `lr`) |
| Label style | `.l{style}` | `.lt`, `.li`, `.lo`, `.lh` | `t` = text labels, `i` = icon labels, `o` = official provider logos, `h` = high-resolution provider logos (rasterised from `highRes` SVGs) |
| Badge direction | `.d{dir}` | `.dh`, `.dv` | `h` = horizontal, `v` = vertical (`d` default resolves to `h`); not on logos. Layout positions are set via the per-kind layout grid; the UI no longer exposes direction |
| Layout | `.ly{token}` | `.lya1b2c3` | 8-char hash of the per-side badge layout (per-row × rows × start per side + fill order, plus sides the stored order leaves out that hold badges, plus `distribute=even`); only present when non-default. Even layouts hash a versioned marker (`d:even2`), so the changed spread got new keys |
| Text size | `.ts{n}` | `.ts145` | Rating text size as a percentage of the default (only when ≠ 100) |
| Badge size | `.bz{n}` | `.bz120` | Overall badge size as a percentage of the default (only when ≠ 100) |
| Badge width | `.bw{n}` | `.bw150` | Badge width scale as a percentage of the default (only when ≠ 100) |
| Badge height | `.bh{n}` | `.bh75` | Badge height scale as a percentage of the default (only when ≠ 100) |
| Logo size | `.ls{n}` | `.ls110` | Rating source logo size as a percentage of the default (only when ≠ 100) |
| Badge shape | `.sh{shape}` | `.shr`, `.shp` | `r` = rounded (default), `p` = pill (the `sh` prefix distinguishes it from the `.s{style}` token above) |
| Badge alpha | `.ba{n}` | `.ba80` | Badge background opacity (0–100); the badge background is black at this alpha |
| Poster fit | `.f{fit}` | `.fc`, `.fp`, `.fb` | `c` = cover, `p` = pad, `b` = blur — `native` (default) emits no token |
| Edge inset (backdrop, landscape) | `.eh{n}` / `.ev{n}` | `.eh8`, `.ev3` | Backdrop and landscape ratings inset from the edge by `n`% — `eh` horizontal, `ev` vertical; only when non-zero |
| Language (landscape, backdrop) | `.lg{lang}` | `.lgen`, `.lgde` | Landscape: the requested language, as the language rounds depend on it. Backdrop: only for a language other than English, as a title without a backdrop free of text gets one in the requested language |
| Blur (episode) | `.blur` | `.blur` | Episode spoiler blur; only when enabled |
| Image size | `.z{size}` | `.zm`, `.zl` | `s` = small, `m` = medium (default), `l` = large, `vl` = very-large |
| Render epoch | `.re{n}` | `.re2` | The kind's epoch in `renderEpochs` (`cachesuffix.go`; posters, logos, and episodes 1, backdrops and landscapes 2); bumped for a kind when a change alters the pixels of its existing renders. The `render_epochs_<kind><n>…` upgrade deletes each kind's renders of older epochs on the next boot, and the epochs are part of the `/c/` settings hash |
| Colours | `.col{token}` | `.colab12cd34` | 8-char hash of the per-source colour overrides; only when any override is set |
| Artwork order | `.ao{letters}`, `.aonone` | `.aokmtfv`, `.aotv`, `.aonone` | Artwork source list (`k` Kitsu, `m` MAL, `t` TMDB, `f` Fanart.tv, `v` TheTVDB); none for the default `t,f,v` and for `f,t,v` (the variant marker already tells those apart). Logos leave `k`/`m` out (no logos there). Episodes count only TMDB, TheTVDB, and Kitsu (TheTVDB only with a TheTVDB key), with no token for `t,v` (`t` without a key); `.aonone` (every source off) on every kind |
| Original language first | `.olf` | `.olf` | Posters, logos, and landscapes: the title's original language before English; only when on |
| Kitsu/MAL round | `.kmra`, `.kmrl` | `.kmra` | Posters and logos: `kitsu_mal_round` = `all` / `last`; the default `top` adds nothing |
| Title logo | `.tl{pos}{size}[k]` | `.tla70`, `.tlb55k` | Title logo on textless posters: position `a`uto / `t`op / `c`enter / `b`ottom, size 40–90; `k` = also on Kitsu/MAL posters; only when *Prefer textless* and the title logo are on |
| Episode numbering | `.en{numbering}[.esr]` | `.entvdb-dvd`, `.entvdb-default.esr` | Episodes: TheTVDB numbering (`tvdb-{order}`), `.esr` when seasons are renumbered; nothing under TMDB numbering. Without a TheTVDB key the numbering falls back to TMDB before the key is built (`EffectiveEpisodeNumbering`) |

### Source variant markers

The variant marker encodes the source and the language, and carries the kind letter for logo/backdrop/landscape keys (`cacheVariant` in `internal/image/serve.go`). The Fanart.tv marker is used when Fanart.tv ranks above TMDB and TheTVDB in the artwork order and a Fanart.tv key is configured (`FanartPrimary`); otherwise the TMDB one, whatever source the artwork finally came from (that is `image_meta.artwork_source`). Posters use a separate scheme — the default case (English, non-textless) has no marker for backward compatibility:

| Image type | Variant | Marker | Description |
|---|---|---|---|
| Poster | TMDB default | *(none)* | Default English poster from TMDB (backward-compatible) |
| Poster | TMDB language | `_t_{lang}` | Language-specific TMDB poster (e.g. `_t_de`) |
| Poster | TMDB textless | `_t_tl`, `_t_{lang}_tl` | Textless TMDB poster (English, other language) |
| Poster | Fanart textless | `_f_tl_{lang}` | Fanart image with no text overlay (language kept: the with-text pass can fall back to a poster in that language) |
| Poster | Fanart language | `_f_{lang}` | Fanart image matching language (e.g. `_f_en`) |
| Logo | TMDB | `_l_t_{lang}` | Logo sourced from TMDB (e.g. `_l_t_en`) |
| Logo | Fanart | `_l_f_{lang}` | Logo sourced from Fanart.tv |
| Backdrop | TMDB | `_b_t` | Backdrop sourced from TMDB |
| Backdrop | Fanart | `_b_f` | Backdrop sourced from Fanart.tv |
| Landscape | TMDB | `_a_t` | Landscape sourced from TMDB (language in the `.lg` suffix) |
| Landscape | Fanart | `_a_f` | Landscape sourced from Fanart.tv |
| Episode | *(none)* | — | Episodes have no variant marker (the artwork order is in `.ao`) |

### Database values

SQLite tables (`internal/app/schema_data.go`): `image_meta`, `available_ratings`, `base_access`, `artwork_text_check`, `global_settings`, `api_keys`, `api_key_settings`, `admin_users`, `refresh_tokens`; plus `upgrades` (`internal/services/upgrade.go`), the one-time upgrade steps already run (`runOnceCtx`, e.g. `render_epochs_backdrop2_episode1_landscape2_logo1_poster1`).

The API uses British names (`colours`, `title_logo_position=centre`) and still accepts the American ones (`colors`, `center`). Storage keeps the original names: the `colors` column of `api_key_settings` (`db` tag on `APIKeySettings.Colors`), the `color_<source>_<attr>` rows of `global_settings`, and a stored `center`, which reads as `centre`. Both spellings give the same cache token (`.tlc`).

- `available_ratings` (`id_key` = `{id_type}/{id_value}` of the requested id, `sources` = rating chars found, `release_date`): written with every render, so a cold request (ID not in memory, e.g. after a restart) rebuilds the cache key and serves the render from disk without resolving the id or fetching ratings (`serveColdCache`); the full pipeline then runs in the background.
- `base_access` (`path` under `base/`, `last_accessed`): last read of each downloaded artwork file, the `CACHE_MAX_SIZE` sweep's LRU order for `base/`; only tracked while the cap is set.
- `global_settings`: global render settings (key/value), plus markers such as `artwork_order_kitsu_mal_purged`.

The `image_meta` table tracks metadata for cached images (`cache_key`, `release_date`, `created_at`, `updated_at`, `last_accessed`, `title_key` grouping a title's images in the admin lists, `title`, plus):

| Field | Short Value | Meaning |
|---|---|---|
| `image_type` | `p` | Poster |
| `image_type` | `l` | Logo |
| `image_type` | `b` | Backdrop |
| `image_type` | `a` | Landscape |
| `image_type` | `e` | Episode |
| `artwork_source` | `k`, `m`, `t`, `f`, `v` | Source the render's base artwork came from (Kitsu, MAL, TMDB, Fanart.tv, TheTVDB); `''` for renders made before the column existed |
| `last_key_id` | `api_keys.id`, `-1`, `-2`, `0` | API key that requested the image last; `-1` the free key, `-2` an admin fetch, `0` unknown |

The `artwork_text_check` table (primary key `image_url, profile`) stores the optional OCR text check's verdict per poster URL and check profile (`anime` for Kitsu / MAL posters and TheTVDB posters of anime titles, `general` for TheTVDB's other untagged posters picked as textless) (`text`, `textless`, `clean`, plus the largest text box and the title match) with the check version (`TextCheckVersion` `3` / `TextCheckVersionGeneral` `g1` in `internal/services/textcheck.go`, matching `CHECK_VERSION` / `GENERAL_VERSION` in `ocr/check.py`); a result of another version is checked again. Renders never wait for the check: an unchecked poster is treated as unknown and queued. When a verdict changes the outcome, the title's poster renders from that source are marked stale (see below).

### Settings short values

Settings are stored as short single-character or two-character codes:

| Setting | Values | Meaning |
|---|---|---|
| `artwork_order` | `k`, `m`, `t`, `f`, `v`, comma-separated, or `none` | Artwork source list in order; unlisted sources are off, `none` is every source off (default `t,f,v`). A save drops sources without a key |
| `image_source` | `t`, `f` | TMDB, Fanart.tv (legacy; read to derive `artwork_order` from older settings and requests) |
| `badge_style` | `d`, `lr`, `rl`, `tb`, `bt` | Default (logo left), logo left, value left, logo top, value top |
| `label_style` | `t`, `i`, `o`, `h` | Text, Icon, Official, High Res |
| `badge_direction` | `d`, `h`, `v` | Default, Horizontal, Vertical (legacy; the UI no longer exposes it) |
| `layout` | JSON | Per-side badge layout (per kind: `poster_layout`, `logo_layout`, `backdrop_layout`, `landscape_layout`, `episode_layout`). Each of the four sides holds `per_row` (badges per row), `rows` (row count), and `start` (anchor — `l`/`c`/`r` for top/bottom, `t`/`c`/`b` for left/right), plus an `order` array of side names (fill order; sides it leaves out fill last) and an optional `distribute` (`even` spreads fewer ratings evenly over the sides, in fill order). Badges are laid out in horizontal rows on every side. The total number of ratings shown is the sum of the four side capacities (`per_row × rows`), unless `?ratings_limit` overrides it; the stored `*ratings_limit` columns are legacy and unused. Defaults preserve old behaviour: poster bottom 3×1 centre, logo bottom 5×1 centre, backdrop top 5×1 right, landscape top 5×1 right, episode right 1×1 top |
| `text_size` | `50`–`400` | Rating text font size as a percentage of the default (100 = default) |
| `badge_size` | `50`–`400` | Overall badge size as a percentage of the default (100 = default) |
| `badge_width` / `badge_height` | `50`–`400` | Badge frame scale on a single axis as a percentage of the default |
| `logo_size` | `50`–`400` | Rating source logo size as a percentage of the default (100 = default) |
| `badge_shape` | `r`, `p` | Rounded (default), Pill |
| `badge_alpha` | `0`–`100` | Badge background opacity (default 80); the badge background is black at this alpha |
| `kitsu_mal_round` | `top`, `all`, `last` | In which language rounds Kitsu/MAL answer (their posters carry no language tag): `top` (default) in every round when only Kitsu/MAL rank above them, else the last; `all` every round; `last` only the last |
| `episode_numbering` | `tmdb`, `tvdb-{default,official,dvd,absolute,alternate,regional}` | How an episode id's season/episode numbers are counted (default `tmdb`); TheTVDB numbering needs a TheTVDB key |
| `episode_seasons_renumbered` | `0`, `1` | Under TheTVDB numbering only: for a show with year-numbered seasons, the requested season is read as a position (season 2 = the second regular season) (`MapTVDBSeason`) |

Landscape settings are their own `landscape_*` columns / keys, copied once from the backdrop ones when the kind was added (`MigrateLandscapeSettingsCtx`).

### Example cache keys

```
# TMDB poster, 3 ratings (MAL, IMDb, Letterboxd), default everything, medium image
imdb/tt0111161@eil.slr.lo.dh.shr.ba80.zm.re2

# Same poster at large image size with larger text (145%)
imdb/tt0111161@eil.slr.lo.dh.ts145.shr.ba80.zl.re2

# Fanart textless poster (artwork order f,t,v)
imdb/tt0111161_f_tl_en@eil.slr.lo.dh.shr.ba80.zm.re2

# Poster with Kitsu first in the artwork order
imdb/tt0111161@eil.slr.lo.dh.shr.ba80.zm.re2.aoktfv

# Logo from TMDB with English language, 3 ratings, icon labels
imdb/tt0111161_l_t_en@eil.stb.li.shr.ba80.zm.re2

# Logo from Fanart.tv with English language
imdb/tt0111161_l_f_en@eil.stb.lo.shr.ba80.zm.re2

# Backdrop from TMDB, 150% text size, edge insets, German, large image
imdb/tt0111161_b_t@eil.stb.lo.dh.ts150.shr.ba80.eh8.ev3.lgde.zl.re2

# Landscape from TMDB, English
imdb/tt0111161_a_t@eil.stb.lo.dh.shr.ba80.lgen.zm.re2

# Episode with 1 rating, blur enabled, medium image
imdb/episode-tt0903747-S1E1@i.stb.lo.dv.shr.ba80.blur.zm.re2

# Same episode counted in TheTVDB's DVD order
imdb/episode-tt0903747-S1E1@i.stb.lo.dv.shr.ba80.zm.re2.entvdb-dvd
```

### Cross-ID cache

After a successful render, the rendered bytes are copied to the filesystem cache under every resolved alternate ID form (IMDb, TMDB, TVDB, and Kitsu / MAL where that id would render the same artwork) via a fire-and-forget goroutine (`internal/image/crossid.go`, `writeCrossIDCache`), at most `CROSS_ID_CONCURRENCY` writers at a time (busy: the copies are skipped). The episode-uplift case is included: a poster/logo/backdrop requested via an episode id also writes the series' id forms. Skipped when `EXTERNAL_CACHE_ONLY=true`, for the episode kind, and for a degraded render (see below). Subsequent requests via any of those IDs hit the same cache entry and skip regeneration.

### ID resolution

`ResolveIDCtx` (`internal/services/id.go`) resolves the requested id; the id form decides the id type. The offline mapping lists (`internal/services/idmappings.go`: dins + Wikidata IMDb↔TMDB↔TVDB CSVs, Fribb's anime list for MAL / Kitsu / AniList / AniDB) are consulted before any API call; they are snapshotted to `{DB_DIR}/mappings/` and refreshed every 24 h (ETag). Fallbacks when a source fails:

- **imdb**: lists → TMDB `/find`; an unknown episode IMDb id goes through IMDb's episode dataset (opt-in `IMDB_EPISODE_DATASET`, a sorted file `{DB_DIR}/mappings/imdb-episodes.bin` looked up on disk, refreshed every 24 h) to its show and numbers; then TheTVDB.
- **tmdb**: TMDB down (5xx / timeout) → the lists give the TheTVDB id, TheTVDB the record (`resolveTMDBViaTVDBCtx`).
- **tvdb**: lists → TMDB `/find` → TheTVDB.
- **kitsu / mal**: Kitsu / AniList down → the anime list's IMDb / TMDB equivalent (`resolveKitsuMalDirect`).
- **episodes** (`episode-{show}-S{s}E{e}`, `internal/services/episode_resolve.go`): counted as `episode_numbering` says (TMDB, or TheTVDB in a season order); an episode one source lacks is looked up in the other by the same numbers. A TheTVDB episode is matched to TMDB's copy (TMDB's link, air date, anime-list offsets, equal numbers with equal air dates) for its still and ratings.

A resolution made through a fallback while a source was down is **degraded**: its ID cache entry refreshes after 10 minutes, and its render is marked stale (below).

Episode artwork walks the artwork order over TMDB (still), TheTVDB (episode image) and Kitsu (thumbnail, anime only), then TMDB's show poster as a last resort (`internal/image/episode_artwork.go`).

### Staleness and background refresh

Rendered-image cache entries are checked for staleness based on the film's release date (`ComputeStaleSecs` in `internal/services/cache.go`):
- **Unreleased / unknown**: uses `RATINGS_STALE_SECS` (default 24h)
- **Recent films**: linearly increasing stale time from `RATINGS_STALE_SECS` to `RATINGS_MAX_AGE_SECS`
- **Old films** (age > `RATINGS_MAX_AGE_SECS`): never stale (ratings are stable)

A render whose file time is the Unix epoch is stale whatever its window (`MarkCacheStale`), so old titles (otherwise never stale) are refreshed too. The mark is set:
- by the text check, on a title's poster renders from the checked source (Kitsu / MAL / TheTVDB) when its verdict changes the outcome;
- on a **degraded** render (`renderArtwork`): the id resolved through a fallback, a source ranked above the artwork's failed, or the title logo lookup failed. Its redo backs off like a failed refresh.

When a cached entry is stale, the stale bytes are served immediately and a **background refresh** (`internal/image/serve.go:refreshStale`) re-fetches ratings + re-renders through the `InflightSet`, so concurrent identical requests coalesce to a single regeneration. At most 3 refreshes run at a time (others are skipped and picked up by a later request); a failed refresh of a key waits 5 minutes, doubling up to 6 hours (`internal/image/limits.go`). Rating changes propagate through a hot in-memory entry within about a minute (the mem-cache `revalidateAfter` window, 60s).

### CDN caching

When `ENABLE_CDN_REDIRECTS=true`, the public image endpoint registers the effective render settings under a stable content hash via the in-memory `HashRegistry` and issues a 302 to `/c/{hash}/...` (`internal/handlers/image.go`, `internal/handlers/cdn.go`). The authenticated request renders (or serves from cache) before redirecting and records which cache entry the `/c/` URL maps to; `/c/` serves only those recorded entries from the memory/disk caches and never resolves ids, fetches ratings, or renders, so a settings hash cannot be used to make the server do work without an API key. A `/c/` miss is a `404` with `Cache-Control: no-store`. A `/c/` hit carries `public, max-age={age}, stale-while-revalidate={7×age}`, where `age` follows the title's release date (`ComputeCDNMaxAge`: the staleness window below, one year for titles that are never stale). A render marked stale (made while a source was down, or a text check verdict changed since) is served with `Cache-Control: public, max-age=300` instead, since the redone render keeps the same `/c/` URL. The redirect itself is `public, max-age=300, stale-while-revalidate=3600`. `?imageSize` is carried on the redirect. This lets a CDN deduplicate cache entries across all users with identical settings (only the settings hash matters for the cache key, not the API key or path). Direct image responses carry `Cache-Control: public, max-age=3600, stale-while-revalidate=86400` and an ETag (a matching `If-None-Match` gets `304`); preview responses use `private, max-age=60` (they answer authenticated admin requests). The redirect is skipped for the free key (settings are public and would leak) and when CDN redirects are disabled.

### Failed renders

A render that found no artwork for the title (`404`) is remembered for 10 minutes, an upstream failure (`5xx` / timeout) for 1 minute, per cache key (`internal/image/negcache.go`); repeats within that time get the same error without contacting the providers again. Media servers re-request missing images constantly, so this keeps the provider quotas intact. An ID resolution that failed upstream is likewise remembered for 1 minute per requested id (`resolveFailures`); an unknown id (404) is kept 10 minutes in the ID cache. The memory is cleared when provider keys are saved and when the cache is cleared or purged.

### Disk cap

With `CACHE_MAX_SIZE` set, a background sweep (first after one minute, then every 10 minutes) deletes the least recently used files until the cache directory is at 90% of the cap, together with their `image_meta` rows (`internal/services/cachecap.go`). A rendered file's age is its last serve time (`image_meta.last_accessed`), or its render time when it was never served; a `base/` file's is its last read (`base_access`, else its mtime); `preview/` files go by mtime. Without the cap the cache only grows (settings changes orphan renders under their old keys, and `base/` is never pruned otherwise).

### External cache only

When `EXTERNAL_CACHE_ONLY=true`, the server skips image file writes to disk (rendered posters and base source images from TMDB/Fanart.tv). This is useful when deployed behind a CDN like Cloudflare that caches responses at the edge.

- The in-memory (MemCache) image cache still handles short-term request deduplication
- The cache directory is not created on startup
- Filesystem reads naturally return misses (no files on disk), so every request either hits the in-memory cache or regenerates the image
- Best used behind a CDN (e.g. Cloudflare) so the edge absorbs the vast majority of traffic
- SQLite metadata is **always** written, even with this flag — `image_meta` stores release dates (for CDN TTL computation) and `available_ratings` records which rating sources have data for each movie (so cache keys can be reconstructed without external API calls on cache hits)
- The Docker volume is still required for the SQLite database (`DB_DIR`), even when image caching is fully external

## Clearing the cache

The admin panel can purge cached images without touching the database volume or restarting the container — useful when a poster rendered from a bad source image, when global render settings changed and left orphaned variants behind, or for general cache hygiene.

- **Clear everything** — the **Clear cache** button on the dashboard (and on the **Settings** page) wipes all rendered images, raw downloads, and settings-preview thumbnails on disk, every `image_meta` / `available_ratings` row, the in-memory render, ID, and ratings caches, the remembered render failures, and the upstream caches (TMDB/Fanart.tv image lists, Kitsu/AniList lookups). Images regenerate from scratch on the next request, so the first load of each title afterwards is slower. This is the path that guarantees a fully clean re-fetch. The on-disk wipe is **instant regardless of cache size** — the cache directories are atomically renamed aside and the (potentially slow) recursive delete runs in the background — so the request returns immediately even with hundreds of thousands of files, and an interrupted delete is swept on the next startup.
- **Clear one image type** — the **Clear posters / logos / backdrops / landscapes / episodes** button at the top of each list view removes all cached images of just that kind (its rendered directory + `image_meta` rows), leaving the other kinds and the shared `available_ratings` index untouched. Like clear-all, the on-disk wipe is staged aside and removed in the background.
- **Purge one title, or one variant** — the trash button on a row in the poster/logo/backdrop/landscape/episode lists opens a dialogue with two choices:
  - **Entire title** removes *every* cached variant of that title for that image kind. One title maps to many cache entries (the key encodes ratings, layout, style, size, language, …), so this prefix-matches the title id rather than deleting a single key.
  - **This variant** removes only the single rendered entry the row represents (one exact cache key), leaving the title's other variants and its shared `available_ratings` index untouched.

Each purge clears the relevant layers consistently: the in-memory render caches, the rendered files on disk, and the SQLite metadata (`image_meta` plus the title's `available_ratings` index, so the next request re-resolves its sources). An entire-title purge also drops the title's in-memory ID resolutions and cached ratings.

A per-title purge is scoped to **rendered output**. A couple of things it deliberately does not reach, because they self-heal:

- **Upstream source caches** (the TMDB/Fanart.tv image lists, Kitsu/AniList lookups) are keyed by the upstream id and expire on their own (30 min). A re-render right after a per-title purge may briefly reuse them, so for an immediate clean re-fetch of changed upstream art use **Clear cache** instead.
- **Cross-ID copies** — the same title cached under a different id form (e.g. an `imdb` request and a `tmdb` request resolving to the same movie) live under a different `id_type`. A purge targets the id form you pass; the alternate copy regenerates or expires on its own.

The matching API endpoints (behind the admin auth middleware) are `POST /api/admin/cache/purge` (clear everything), `DELETE /api/admin/{posters,logos,backdrops,landscapes,episodes}` (clear one kind), and `DELETE /api/admin/{posters,logos,backdrops,landscapes,episodes}/{id_type}/{id_value}` (purge one title — or a single variant with `?scope=variant`, in which case `{id_value}` is the full cache value rather than the bare title id).

Under `EXTERNAL_CACHE_ONLY`, there are no files on disk to remove and the CDN's cached copies cannot be purged from here, so a purge clears only the in-memory caches and SQLite metadata. The admin UI surfaces this as a partial purge.

The list endpoints `GET /api/admin/{posters,logos,backdrops,landscapes,episodes}` page through `image_meta` (`page`, `page_size`, `sort_by`, `sort_dir`); with `?key={id_type}/{id_value}` they return just that id's rows (the key and its variants), which the fetch dialogue uses to show where a just-fetched image came from.

**One-time cleanup on upgrade:** the first start with the artwork source list removes the cached `kitsu/` and `mal/` poster and backdrop renders (and their `image_meta` rows) once, because they used to follow "match the ID" and now follow the list (`PurgeKitsuMALRendersOnce`, marker `artwork_order_kitsu_mal_purged` in `global_settings`).

## Update badge

The admin sidebar shows a small badge when a newer build exists. Release builds ask the GitHub Releases API from the browser. Testing builds (version `<base>-testing-<sha>`, stamped by `docker-build.yml`) have no GitHub Release, so the server answers instead: `GET /api/admin/update-check` (admin session) compares the build's commit with the `testing` branch (`compare/<sha>...testing`) and checks that the image for the branch head (tag = its 7-character commit) is already published in GHCR with the anonymous pull token. The badge reads `testing +N` (N commits behind) and only appears once that image exists. The answer is cached for 30 minutes (5 minutes after a failure), so the GitHub API's 60 requests per hour per IP are never an issue. Any other build gets `{"available": false}` without a network call.
