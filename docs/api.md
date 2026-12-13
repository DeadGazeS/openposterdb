# API Reference

OpenPosterDB is a drop-in replacement for [RPDB](https://ratingposterdb.com) — use `http://localhost:3000` (or your instance URL) as the base URL in place of `https://api.ratingposterdb.com`.

- [Endpoints](#endpoints)
- [Common parameters](#common-parameters)
- [Anime IDs (Kitsu / MAL)](#anime-ids-kitsu--mal)
- [Artwork sources](#artwork-sources)
- [Title logo on textless posters](#title-logo-on-textless-posters)
- [Text check (Kitsu / MAL posters)](#text-check-kitsu--mal-posters)
- [Image sizes](#image-sizes)

## Endpoints

### Poster

```
GET /{api_key}/{id_type}/poster-default/{id_value}.jpg
```

- Returns JPEG with rating badges overlaid on the poster
- Artwork from the [artwork source list](#artwork-sources) (default TMDB, Fanart.tv, TheTVDB)

### Logo

```
GET /{api_key}/{id_type}/logo-default/{id_value}.png
```

- Returns transparent PNG with rating badges below the logo (default layout; configurable with `layout`)
- Artwork from the [artwork source list](#artwork-sources) (Kitsu and MAL have no logos)

### Backdrop

```
GET /{api_key}/{id_type}/backdrop-default/{id_value}.jpg
```

- Returns JPEG with rating badges overlaid on the backdrop (configurable layout, edge insets)
- Artwork from the [artwork source list](#artwork-sources); images without text first

### Landscape

```
GET /{api_key}/{id_type}/landscape-default/{id_value}.jpg
```

- Returns a 16:9 JPEG with rating badges overlaid, like a backdrop. It prefers a backdrop that carries the title as text, for apps that show it on a wide tile without drawing a title of their own (for example AIOMetadata's *Landscape URL Pattern* in Nuvio). A title with no such backdrop gets one without text
- Artwork: language rounds first, then the backdrop fallback. The rounds are the same as for posters: the requested language (`?lang`, else the setting), then English, and the title's original language (original first with `original_lang_first`). In each round the sources of the [artwork source list](#artwork-sources) are asked for a backdrop tagged in that language: TMDB (backdrops by `iso_639_1`), Fanart.tv (backgrounds by `lang`), TheTVDB (backgrounds by language). Kitsu and MAL have no language tags and are not asked in these rounds (`kitsu_mal_round` does not apply). When no round finds one, the last round is the backdrop fallback, as for [Backdrop](#backdrop): images without text first, then the requested language, then any; Kitsu / MAL covers; TMDB's default backdrop last
- Own settings (`landscape_*`, 14 of them, the same as the backdrop's: ratings limit, badge style, label style, text/badge/logo size, badge width/height, layout, badge direction, edge insets, badge shape, badge alpha), global, per key, and for the own key. Defaults equal the backdrop's (layout top 5×1, right). On the first start after the upgrade, the global and every key's backdrop settings are copied to landscape once; a settings backup without landscape fields imports its backdrop values for landscape
- The query parameters below are the unprefixed ones and apply to landscape on this endpoint (`?badge_style=h` sets `landscape_badge_style`)
- Sizes as for backdrops (see [Image sizes](#image-sizes)). The legacy `position` and `split` parameters are ignored here

### Episode

```
GET /{api_key}/{id_type}/episode-default/{id_value}.jpg
```

- Returns JPEG with per-episode ratings on an episode still image (landscape)
- Falls back to the series poster when no episode still is available
- Supports episode IMDb IDs (e.g. `tt0959621`), TMDB episode format (`episode-1396-S1E1`), TVDB episode IDs, and series-level ID + season/episode for `imdb`, `tmdb`, and `tvdb` (e.g. `episode-tt14786934-S1E1` for IMDb, `episode-81189-S3E5` for TVDB). How the season and episode numbers are counted: `episode_numbering` (see [Common parameters](#common-parameters))
- Own settings (`episode_*`: ratings limit, badge style, label style, text/badge/logo size, badge width/height, layout, badge direction, badge shape, badge alpha, blur)
- `?blur=true` applies Gaussian blur for spoiler protection (badges remain sharp)
- Episode ratings come from TMDB, Trakt, and OMDb (by the episode's IMDb ID); MDBList has no episode ratings. The IMDb rating needs an OMDb key or `IMDB_RATINGS_DATASET` (see [Configuration](configuration.md))

### Key validation

```
GET /{api_key}/isValid
```

- Returns `200 OK` (`{"valid": true}`) if the API key is valid, `401 Unauthorized` otherwise; `403 Forbidden` for the free key while it is disabled
- Compatible with RPDB integrations that validate keys before use

Image and key validation routes accept `GET` and `HEAD`. Images carry an `ETag` (a matching `If-None-Match` gets `304`) and `Cache-Control: public, max-age=3600, stale-while-revalidate=86400`. With `ENABLE_CDN_REDIRECTS=true`, a request with a personal key is answered with a `302` to `/c/{settings_hash}/...` (see [Configuration](configuration.md)).

### Management API

Management endpoints (auth, keys, settings, cache, previews) are under `/api/` and return JSON; an unknown `/api/...` path is a JSON `404`. The full reference is the OpenAPI spec at `/api/openapi.json`, rendered on the web UI's `/docs` page (both need a login when `DISABLE_PUBLIC_PAGES=true`).

- Admin session: `POST /api/auth/login` (or `/api/auth/setup` for the first account) returns `{"token": ...}`, sent as `Authorization: Bearer <token>`, and sets an HttpOnly `refresh_token` cookie for `POST /api/auth/refresh`. Login, setup, and key login are rate-limited per IP (`RATE_LIMIT_AUTH_RPM`).
- API-key session: `POST /api/auth/key-login` with `{"api_key": ...}` returns a token for the `/api/key/me/...` routes (the key's own settings and previews).
- Previews (`/api/admin/preview/{kind}`, `/api/key/me/preview/{kind}`) render a demo title with the size, badge, and layout parameters below (plus `colours`, per-source colour overrides as JSON; the American spelling `colors` is still accepted), given in the query string or as a JSON object in a `POST` body (for reverse proxies whose auth subrequest copies the URL into a size-limited header).
- `GET /api/health` answers `200` while the process runs; `GET /api/ready` answers `503` while the database doesn't respond or the server is shutting down.

### Errors

Request and key errors (`400`, `401`, `403`, `429`) are JSON (`{"error": "..."}`); every other image failure is an error image (below). An image request is checked in this order, and the first failing check answers:

1. the rate limit (`429`)
2. the path: its shape, the image kind, the ID value, and whether the ID type takes that ID form (`400`)
3. the API key: the free key while disabled (`403`), an unknown key (`401`)
4. `imageSize` (`400`)
5. the server configuration: no TMDB key (error image)

So a malformed path is a `400` even with an unknown key, and an unknown key a `401` even without provider keys.

- `400 Bad Request`: invalid path, an ID form the ID type doesn't take (e.g. `imdb/81189`), or an invalid `imageSize`
- `401 Unauthorized`: unknown API key (any key, also one that isn't 64 hex characters); `403 Forbidden`: the free key is disabled
- `429 Too Many Requests`: rate limit (with `Retry-After`)

**Error images.** Every other failure of an image request answers `200` with an image that states the reason: no artwork from the enabled sources, title not found, a provider unreachable or too slow, no TMDB key, server busy (with `Retry-After`), or an internal error. Posters, backdrops, landscapes, and episodes are black at the requested size with the text in white; a logo is a transparent PNG with the text (white, dark rim). The text is also in the `X-Error-Reason` header (ASCII only), and `X-Error-Status` holds the status the failure stands for (`404` no artwork or not found, `422` no artwork source is on, `502` provider unreachable, `503` not configured or busy, `504` provider too slow, `500` internal error); both are readable cross-origin. The response has `Cache-Control: no-store` and is never written to the image cache, so after you fix the cause the next request renders normally.

**Opting out: `?errorImage=0`** (or `false`). The request answers every failure with its real status and a JSON error instead (`404`, `422`, `502`, `503`, `504`, `500`; `Cache-Control: no-store`), like the management endpoints. Use it for a client that probes with `HEAD` and falls back to its own artwork on a non-`200`: without it, a missing poster is a `200` too. The parameter isn't part of the cache key.

Status `200` is deliberate: clients show the image wherever they would show the artwork. Some of them keep what they were given: Jellyfin, Emby, and Plex store it until you refresh the item's images with "Replace existing images", and AIOMetadata's image cache keeps it for up to 30 days. If that matters, check the setup (provider keys, artwork sources) with a test request before adding a library.

The management endpoints (`/api/...`) use the usual codes and JSON errors: `500` for a server failure (the body says only `Internal server error`), `502` / `504` for a provider that is unreachable / too slow, `503` when busy. A login or setup that finds every password-hashing slot taken for 5 seconds is a `503` with `Retry-After`, not a `401`.

## Common parameters

- `id_type`: `imdb`, `tmdb`, `tvdb`, `kitsu`, `mal` (see [Anime IDs](#anime-ids-kitsu--mal))
- `id_value`: e.g. `tt1234567`, `movie-123`, `series-456`, `episode-1396-S1E1`. Episode IMDb IDs (e.g. `tt0959621`), TVDB episode IDs, and series-level IDs with season/episode (e.g. `episode-tt14786934-S1E1`, `episode-81189-S3E5`) are also supported. Kitsu takes a numeric ID or a slug (`13658` or `fairy-tail-2018`), MAL a numeric ID (`35972`). The form of the ID decides how it is looked up: `tt…` is IMDb and `movie-…` / `series-…` TMDB under any `id_type`; `episode-<number>-S…E…` is a TheTVDB show under `tvdb` and a TMDB show otherwise; a plain number is taken by `tvdb`, `kitsu`, and `mal` only. Any other combination is a `400`
- `?fallback=true`: accepted for RPDB plugin compatibility but ignored as OPDB falls back to TMDB by default
- `?errorImage=0`: answer failures with their real status and a JSON error instead of the error image (see [Errors](#errors); unless set, a failure is an error image with status `200`)
- `?lang={code}`: override the image language for this request (e.g. `?lang=de` for German, `?lang=pt-BR` for Brazilian Portuguese). Posters and logos are picked by language rounds across the artwork sources: this language (the regional variant `pt-BR` before the base language `pt`), English, the title's original language; then images without text, any image, and the title's default TMDB poster last (see [Artwork sources](#artwork-sources)). An invalid code is ignored. Backdrops prefer images without text, then this language. Landscapes prefer a backdrop tagged with the language (see [Landscape](#landscape))
- `?imageSize={size}`: control output image dimensions. Available sizes vary by image type (see [Image sizes](#image-sizes))
- `?ratings_limit={0-10}`: maximum number of rating badges to display (0 = no ratings). Defaults to the layout's total capacity when omitted (the number of badges shown is the sum of the per-side `per_row × rows` counts). A value outside 0–10 makes the request ignore all of its other parameters below as well (`lang` and `imageSize` still apply)
- `?ratings_order={keys}`: comma-separated rating source keys controlling display order. Valid keys: `imdb`, `tmdb`, `rt` (RT Critics), `rta` (RT Audience), `mc` (Metacritic), `trakt`, `lb` (Letterboxd), `mal` (MyAnimeList), `mdblist` (MDBList score), `ebert` (Roger Ebert). Example: `?ratings_order=imdb,tmdb,rt`. Empty (`?ratings_order=`) clears the stored order for this request
- `?ratings_exclude={keys}`: comma-separated rating source keys to hide entirely (same valid keys as `ratings_order`). Excluded sources are dropped *before* ordering and limiting, so an excluded source frees its badge slot for the next preferred source rather than leaving a gap. Example: `?ratings_exclude=rt` shows your ratings but never RT Critics. Empty (`?ratings_exclude=`) clears the stored list, so every source can show again
- `?badge_style={h|v|d|lr|rl|tb|bt}`: badge layout — `h` / `lr` (horizontal, logo left), `rl` (horizontal, value left), `v` / `tb` (vertical, logo on top), `bt` (vertical, value on top), `d` (default: horizontal, or vertical when the badge direction is vertical)
- `?label_style={t|i|o|h}`: label rendering — `t` (text), `i` (white icons), `o` (official provider logos), `h` (high-resolution provider logos rasterised from the `highRes` SVGs)
- `?text_size={50-400}`: rating text font size as a percentage of the default (100 = default)
- `?badge_size={50-400}`: overall badge size as a percentage of the default (100 = default). Scales the badge frame (padding, spacing, borders); the badge always auto-sizes to fit its content so text/logos never overflow
- `?badge_width={50-400}` / `?badge_height={50-400}`: scale the badge frame on a single axis as a percentage of the default (100 = default). The width applies to the badge's total width and section split, the height to the box height; text and logo sizes are unaffected (they scale only with `text_size`/`logo_size`)
- `?logo_size={50-400}`: rating source logo size as a percentage of the default (100 = default)
- `?badge_shape={r|p}`: badge corner shape — `r` (rounded, default), `p` (pill, fully rounded ends). Pills always render as a horizontal icon/label-left, value-right lozenge, even on image types whose default style is vertical (logos, backdrops, landscapes, episodes)
- `?badge_alpha={0-100}`: badge background opacity in percent (default 80; `0` = no background, label and value drawn directly on the image with a drop shadow)
- `?artwork_order={letters}`: artwork source list, comma-separated, first source with an image wins, sources left out are off. `k` Kitsu, `m` MAL, `t` TMDB, `f` Fanart.tv, `v` TheTVDB. Default `t,f,v`. Example: `?artwork_order=f,t` (Fanart.tv first, then TMDB). `none` switches every source off: posters, logos, backdrops, and landscapes get the error image *No artwork source is on* (`X-Error-Status: 422`), episodes too. An invalid list (unknown letters) is ignored. A source the server has no key for (Fanart.tv, TheTVDB) is left out, as when saving the settings: an order that then renders like your stored one uses the stored one (and its cache entry), one with only such sources is `none`. See [Artwork sources](#artwork-sources)
- `?image_source={t|f}`: legacy form of `artwork_order` — only moves Fanart.tv relative to TMDB and TheTVDB (`f` in front of them, `t` behind the first of them); every other position and the on/off set stay, and a value that already matches changes nothing
- `?textless={true|false}`: prefer textless posters (poster only). Every enabled source is asked for a textless poster first; a poster with text is used only when none has one
- `?original_lang_first={true|false}`: put the title's original language before English in the poster, logo, and landscape language order (default off: your language, English, original language)
- `?episode_numbering={tmdb|tvdb-default|tvdb-official|tvdb-dvd|tvdb-absolute|tvdb-alternate|tvdb-regional}`: how the season and episode numbers of an episode id (`episode-<show id>-S<s>E<e>`, any of `imdb` / `tmdb` / `tvdb`) are counted. `tmdb` (default) reads them as TMDB's; `tvdb-<order>` as TheTVDB's in that order (`default` is the show's aired order). An episode the chosen source doesn't have is looked up in the other one by the same numbers, so episodes only TheTVDB has (TMDB lacks some seasons) still get an image. A source that fails ends the lookup with its error instead of falling back. TheTVDB numbering needs a TheTVDB key: without one, the numbers are read as TMDB's. Non-default values get their own cache entries
- `?episode_seasons_renumbered={true|false}` (TheTVDB numbering): off (default), a season with exactly the requested number is used, else the season at that position (season 2 = the second season). On, for shows whose TheTVDB seasons are years (2015, 2016, …), the requested number is always the season's position; shows without year seasons are not affected. Turn it on if your app numbers year seasons 1, 2, 3, … It counts only under TheTVDB numbering (with `tmdb`, or without a TheTVDB key, it is ignored).
- `?kitsu_mal_round={top|all|last}`: when Kitsu and MAL answer, as their posters carry no language tag. `top` (default): in every language round while only Kitsu/MAL are ranked above them, otherwise in the last round, so a poster in your language from TMDB, Fanart.tv or TheTVDB beats a lower-ranked Kitsu/MAL; `all`: in every round, at their list position; `last`: only in the last round, behind any language match. Posters and logos only; non-default values get their own cache entries
- `?title_logo={true|false}`: add the title's logo on a textless poster (poster only; needs `textless=true` and a textless poster to be found)
- `?title_logo_position={auto|top|centre|bottom}` / `?title_logo_size={40-90}`: where the title logo goes (default `auto`; the American spelling `center` is still accepted) and its width as a percentage of the poster width (default 70). See [Title logo on textless posters](#title-logo-on-textless-posters)
- `?blur={true|false}`: apply Gaussian blur for spoiler protection (episode only). Badges remain sharp over the blurred still image
- `?layout={json}`: set the badge layout (applies to all five image types). A JSON object with a `top`, `right`, `bottom`, and `left` slot, each holding `per_row` (badges per row), `rows` (row count), and `start` (anchor along the side — `l`/`c`/`r` for top/bottom, `t`/`c`/`b` for left/right), plus an `order` array of side names listing the fill order (sides it leaves out fill after the listed ones, in the default order bottom, top, left, right), and optionally `"distribute":"even"` (default `"order"`): with fewer ratings than places, they are spread as evenly as the sides allow (the first sides in `order` get the extra one) instead of filling each side before the next. Ratings keep their order either way: each side shows the next run of them. Badges are laid out in horizontal rows on every side. `per_row` and `rows` are 0–10; an invalid layout is ignored (the stored one applies). The total number of ratings shown is the sum of all four side capacities (`per_row × rows`). Example: `?layout={"bottom":{"per_row":3,"rows":1,"start":"c"}}`. Defaults: poster bottom 3×1 centre, logo bottom 5×1 centre, backdrop top 5×1 right, landscape top 5×1 right, episode right 1×1 top.
- `?fit={native|cover|pad|blur}`: how a poster is fit to the standard 2:3 output frame (poster only). `native` (default) keeps the source aspect ratio; `cover` scales to fill 2:3 and centre-crops the overflow; `pad` fits the whole poster inside 2:3 with solid black bars; `blur` fits the whole poster inside 2:3 and fills the bars with a blurred, zoomed copy of the poster. The non-native modes guarantee a uniform 2:3 image so downstream apps that place posters in fixed 2:3 containers don't crop the art
- `?edge_inset_x={0-50}` / `?edge_inset_y={0-50}`: inset the ratings from the image edge, as a percentage of the image's width/height (backdrop and landscape only). Useful when a media player crops the image and clips the ratings. Example: `?edge_inset_y=10` nudges the ratings 10% of the height away from the anchored edge

Old RPDB parameter names `?poster_source=` and `?fanart_textless=` are accepted as aliases.

### Legacy parameters

URLs written for the earlier (v1.3) version keep working. These parameters are mapped onto the settings above; when the current parameter is in the same URL, it wins.

| Legacy parameter | Maps to |
|---|---|
| `?position={bc\|tc\|l\|r\|tl\|tr\|bl\|br}` | a `layout`: the badges sit at that anchor. `bc`/`tc` give a row at the bottom/top centre; corners and `l`/`r` give a column on that side (or a row with `badge_direction=h`). Ignored when `layout` is given. Poster, backdrop, and episode (logos ignore it; landscape ignores it too, it has no legacy mapping) |
| `?badge_direction={d\|h\|v}` | with `position` or `split`, part of the same `layout` conversion: `h` = a row, `v` = a column, `d` = a row for `bc`/`tc` and a column elsewhere. On its own it keeps the stored layout. Always sets which way the `d` badge style faces. Not for logos |
| `?split={true\|false}` | the same `layout` conversion, with the badges split over two opposite sides (the first half at `position`, the rest mirrored: top/bottom for rows, left/right for a column). Poster only |
| `?badge_background={d\|k\|t\|n}` | `badge_alpha`: `d` → 80, `k` (dark) → 78, `t` (transparent) → 47, `n` (none) → 0. Ignored when `badge_alpha` is given |
| `?badge_size={xs\|s\|m\|l\|xl}` | `badge_size` in percent: 58 / 79 / 100 / 121 / 142 (episodes: 50 / 66 / 83 / 100 / 117, as their default was `l`). Numbers keep working as before |

The layout conversion uses the badge count of the layout it replaces (or `ratings_limit` when given). Unknown values fall back to the defaults, like every other parameter.

**Scope notes:** `textless`, `fit`, and the `title_logo*` parameters are poster-only. `blur` is episode-only. `edge_inset_x`/`edge_inset_y` are backdrop and landscape only. For shared parameters (`ratings_limit`, `badge_style`, `label_style`, `text_size`, `badge_size`, `badge_width`, `badge_height`, `logo_size`, `badge_shape`, `badge_alpha`, `layout`, and `badge_direction` except on logos), the override is applied to the correct image-type-specific setting (e.g. `?badge_style=h` on the poster endpoint sets `poster_badge_style`, on the logo endpoint sets `logo_badge_style`, on the landscape endpoint sets `landscape_badge_style`). `ratings_order`, `ratings_exclude`, `artwork_order` / `image_source`, `original_lang_first`, `kitsu_mal_round`, and the episode numbering parameters are not per image type.

## Anime IDs (Kitsu / MAL)

```
GET /{api_key}/kitsu/poster-default/13658.jpg
GET /{api_key}/mal/poster-default/35972.jpg
```

- Posters and backdrops come straight from Kitsu or MAL, so anime that TMDB covers poorly still gets artwork. MAL artwork is served via AniList and is often lower resolution than Kitsu's.
- Rating badges come from the matching IMDb / TMDB title, found through Kitsu's mappings and a Kitsu→IMDb table. No match means no badges.
- Logos need a TMDB match (Kitsu and MAL don't have them). Episode ids of anime shows can get Kitsu's episode thumbnails (see [Artwork sources](#artwork-sources)).
- An `imdb` ID that TMDB doesn't know (this happens for some anime movies) is looked up in the anime table; if it links a Kitsu or MAL entry (the enabled source first), that entry's artwork is used and ratings come from the IMDb ID. With a TheTVDB key, an `imdb` ID TMDB doesn't know is looked up on TheTVDB first (the offline lists, else its remote-ID search) and served from there; artwork then follows the source list, ratings come from the IMDb ID.
- Kitsu and MAL are two entries of the [artwork source list](#artwork-sources), switched **off** by default. A `kitsu:` / `mal:` ID of a title that is matched to TMDB then uses TMDB / Fanart.tv artwork; Kitsu / MAL artwork is used only when there's no match. Switched on, they are asked at their list position for every ID type. On the first start after the upgrade, cached `kitsu/` and `mal/` poster and backdrop renders are removed once, so they follow the list right away.
- With Kitsu or MAL above TMDB in the list, a title requested by IMDb, TMDB, or TVDB ID also gets their artwork when the anime mapping list links it to a Kitsu / MAL id (found through its IMDb id).

## Artwork sources

Image Settings (global or per key) hold an ordered list of artwork sources: Kitsu (`k`), MAL (`m`), TMDB (`t`), Fanart.tv (`f`) and TheTVDB (`v`), stored as `artwork_order` (e.g. `t,f,v`). It replaces the old *Prefer Fanart.tv*, *Use Kitsu / MAL*, and *Anime artwork* settings; stored values of those are converted (`image_source=f` → `f,t,v`; Kitsu / MAL go in front only for *Prefer Kitsu* → `k,m,…` or *Prefer MAL* → `m,k,…`, never for the old default *Match the ID*, whatever the Kitsu / MAL checkboxes say), and clients that still send them keep working.

- The first source that has an image is used; otherwise the next one is tried. A source without a configured key (Fanart.tv, TheTVDB) is off: the settings show it without its eye (no key: off), and saving the settings removes it from the stored order, so it stays off after a key is added until it is switched on again. Any combination of sources can be saved, every source off included (stored as `none`; the settings show a warning, and every poster, logo, backdrop, landscape, and episode image is an error image). An empty `artwork_order` in a save is refused (`400`), on the global, per-key, and own-key settings alike; leaving the field out keeps the stored order. A settings import drops Fanart.tv / TheTVDB from the imported orders when neither the server nor the backup has a key for them. Kitsu and MAL only have anime art: with only those on, every other title gets an error image instead of artwork.
- Kitsu and MAL only have posters and backdrops, only for anime. For landscapes they are asked only in the last (fallback) round. MAL images come from AniList.
- Episode images follow the list too, with the sources that have them: TMDB (the still), TheTVDB (the episode image), and Kitsu (the episode thumbnail, anime only, found through the anime list's season and episode offset). Fanart.tv and MAL are skipped. When none has one, TMDB's show poster is the last step (TMDB on). TheTVDB's image of an episode resolved through TMDB is found by TMDB's link to it, else by the air date (one episode that day, or the one with the same name), else the anime list's offsets, else the same numbers when both air dates are known and equal; otherwise TheTVDB is skipped rather than showing another episode.
- TMDB's own default poster / backdrop (the title's main image) is the last step, after every other enabled source found nothing. With *Prefer textless posters* on, every source is first asked for a textless poster; if none has one, the language rounds below run.
- Posters and logos are chosen by language across all sources, not source by source: one round per language, each round asking the sources in your order: your language (region first), then English, then the title's original language (*Original language before English* swaps the last two). Only after every round came up empty does a last round take each source's own fallbacks (images without a language tag, then any image). A source lower in the list with your language therefore beats a higher one that only has English. Kitsu and MAL posters carry no language tag, so they take part in every round at their list position: with Kitsu or MAL above TMDB, their poster is used whenever they have one, whatever language TMDB's posters are in. In TMDB's turn of a round, the title's main poster comes first when TMDB tags it with that round's language. A source whose provider fails (unreachable, `5xx`, timeout) is skipped for the rest of that request instead of being asked again in every round. An image found after a source had failed in that request (one ranked above it, or one that failed in an earlier round and might have had an image in that round's language) is served, but not kept as final: the render is marked stale and redone later (with back-off), and isn't copied to the title's other ID forms.
- Landscapes use the same rounds, but each source is asked for a backdrop tagged with the round's language, and Kitsu / MAL only in the last round (see [Landscape](#landscape)).
- When an ID's own source is down, other known IDs stand in: a `tmdb` movie / series ID resolves through the offline lists' TheTVDB ID (TheTVDB record; the TMDB ID is kept), a `kitsu:` / `mal:` ID through the anime list's IMDb / TMDB equivalent. Such a resolution is refreshed after 10 minutes instead of an hour, and its renders are redone like the case above. An ID the lists don't know still gets the outage error (`502` / `504`).
- The default order (`t,f,v`) and `f,t,v` leave existing cache keys unchanged; any other order, `original_lang_first`, a non-default `kitsu_mal_round`, and the title logo get their own cache entries.

## Title logo on textless posters

With *Prefer textless posters* and *Add title logo on textless posters* on, a poster that was found without text gets the title's logo drawn on it (from the same sources and language order as normal logos). A poster that still has its text never gets a logo, so the title never appears twice; with no logo available the poster stays textless.

- **Auto** puts the logo at the bottom; with badges only at the bottom it goes to the top. With badges at the top and bottom it sits just above the bottom row; with badges on the left / right it is narrowed to fit between the columns. The centre is avoided because the main subject of a poster is usually there. `top`, `centre`, and `bottom` fix the position.
- A logo on the same side as badges moves inward so they don't overlap. If the space is too small it shrinks, down to 40 % of the poster width; if it still doesn't fit it is left out.
- The size is 40–90 % of the poster width (default 70), at most 25 % of its height.
- A soft drop shadow keeps the logo readable where it would blend into the poster (a white logo on a white area). Its strength follows the contrast along the logo's edge, point by point: the more of the edge blends in, the darker the shadow (10–75 %); a logo that stands out gets only a faint one. On a dark area around the logo no shadow is drawn.
- Logos TMDB serves as SVG (often its best version) are rasterised; they used to fail.
- `?title_logo_kitsu_mal={true|false}` / the *Also on Kitsu/MAL posters* checkbox (off by default): Kitsu and MAL posters carry no text tag, so they only get the logo when the [text check](#text-check-kitsu--mal-posters) found them clean.

## Text check (Kitsu / MAL posters)

Kitsu and MAL don't say whether a poster has text. Without the optional text check service such a poster is **unknown**: with *Prefer textless posters* on it takes part in the first (textless) pass at its list position, and it never gets the title logo.

With the service running (`OCR_ENABLED`, see [Configuration](configuration.md)), OpenPosterDB checks each Kitsu / MAL poster once in the background and stores the verdict (table `artwork_text_check`, keyed by the poster's URL and the check profile; the row records the check version, and a verdict of an older version is checked again):

- `text`: a text box covers ≥ 2 % of the poster, or the title (or a part of it, from AniList's and Kitsu's titles and TMDB's translations into the poster language and the original language) was read on one line. Titles shorter than 5 letters only count as whole words; generic parts ("Season 2", "Final Season", "The Movie", "OVA", numbers) don't count on their own. The poster leaves the textless pass and is only used when no source has a textless poster.
- `clean`: nothing found, also in a second, coarser detection pass (640 px) that catches stylised titles the first one splits into small pieces. Only these posters may get the title logo (with *Also on Kitsu/MAL posters* on).
- `textless`: no large text, but not clean enough for the logo.

A render never waits for the check: it uses the stored verdict, or treats the poster as unknown and queues the check (one worker, 10 s timeout, a failed check is retried after 5 minutes; a poster the service refuses itself, too big (over about 24 MB, the service's 32 MB request limit with the image base64-encoded, or 40 megapixels) or not an image, after 24 hours). The service gives up on a poster after `OCR_MAX_SECONDS` (default 8, waiting included) instead of working on; when that happened in the last hour, Image Settings warn next to *Prefer textless posters* that the service is too slow. The settings also show whether the service is configured, reachable, and running AnimeText, and warn when it runs another check version than the app (its image wasn't rebuilt; the results of each profile whose version differs are then not used). A poster cut off or corrupt counts as refused (24 hours). A poster is only queued once its names (AniList, Kitsu, TMDB translations) could be looked up; the render waits at most 5 seconds for them, and when a lookup fails the poster waits 5 minutes before the next render tries again. When a verdict changes the outcome, the title's Kitsu / MAL renders are marked stale and refreshed like any stale render: all of them for `text`, only those made with *Also on Kitsu/MAL posters* for `clean` (it only adds the title logo); a render that was still running when the verdict came in marks itself. A re-check after a check version change whose verdict differs from the old one refreshes all of the title's poster renders. A textless poster whose title logo lookup failed (provider down) is rendered without it and kept stale, so the logo is added later: its refresh waits 5 minutes, doubling up to 6 hours while the lookup keeps failing, and the render isn't copied to the title's other ID forms. Stylised or very small titles may be missed.

**TheTVDB posters.** In the textless pass TheTVDB offers its posters without a language tag. With the service running, such a poster is checked as well. Until it has been checked it is used as before (the tag is trusted, title logo included); once the check finds `text` on it, it leaves the textless pass and the title's TheTVDB renders are refreshed. `textless` and `clean` change nothing. Posters of anime titles (Kitsu / MAL ids, or listed in the offline anime list) are checked with the rules above (profile `anime`). All others use profile `general`, which judges live-action and western posters differently:

- Detection also runs on 640 px and 320 px copies at their real size. Large stylised titles ("LOST", "ROME", "THE LAST OF US") only show up as text at those sizes.
- A box ≥ 2 % only counts as text when at least 3 letters could be read in it (confidence ≥ 0.5). On these posters the detector also boxes faces, smoke, and rings.

In a trial of 222 hand-checked TheTVDB posters, `general` judged 160 of 167 titled posters `text` (the anime rules: 158). It judged 0 of 41 posters without text `text` (anime rules: 7), and no titled poster `clean` (anime rules: 3). Each profile has its own check version (`/health` lists them under `versions`), so changing one doesn't re-check the other's posters.

The service reads text with PaddleOCR PP-OCRv5 (mobile models, Apache-2.0) through RapidOCR. All reading models are built into its image (no downloads at runtime); which of them run follows the request's languages (the key's poster language, English, and the title's original language). With `OCR_ANIMETEXT_ENABLED=true` in the env file (compose passes it to the OCR container), the AnimeText YOLO12-s detector is used as well: it caught 94 % of titled posters instead of 86 % in a trial of 456 hand-labelled posters (130 vs 118 of 138), with the same 2–3 of 318 textless posters wrongly flagged. Its weights are **GPL-3.0** and its training data **CC-BY-NC-SA (non-commercial use only)**, so it is not in the image: set `HF_TOKEN` in the env file (a Hugging Face read token; the repository `deepghs/AnimeText_yolo` is gated, accept its terms first) or put `yolo12s_animetext.onnx` into the service's `/models` volume; the file is checked against a pinned SHA-256.

## Image sizes

The `?imageSize=` parameter controls the output dimensions. When omitted, `medium` is used as the default. All badge elements scale proportionally with the image.

**Poster sizes:**

| Size | Dimensions |
|---|---|
| `medium` *(default)* | 580 × 859 |
| `large` | 1280 × 1896 |
| `very-large` / `verylarge` | 2000 × 2962 |

Heights are representative for a standard ~2:3 source under the default `native` fit, which preserves the source aspect ratio (so the exact height varies per poster). The `cover`, `pad`, and `blur` fits instead produce an exact 2:3 frame (580 × 870, 1280 × 1920, 2000 × 3000).

**Logo sizes:**

| Size | Dimensions |
|---|---|
| `medium` *(default)* | 780 × 244 |
| `large` | 1722 × 539 |
| `very-large` / `verylarge` | 2689 × 841 |

**Backdrop sizes:**

| Size | Dimensions |
|---|---|
| `small` | 1280 × 720 |
| `medium` *(default)* | 1920 × 1080 |
| `large` | 3840 × 2160 |
| `very-large` / `verylarge` | 3840 × 2160 (alias of `large`) |

Backdrops and landscapes are always exactly 16:9: a source of another shape is scaled to cover the frame and centre-cropped.

**Landscape sizes:** the same as the backdrop sizes.

**Episode sizes:**

| Size | Dimensions |
|---|---|
| `small` | 480 × 270 |
| `medium` *(default)* | 780 × 439 |
| `large` | 1280 × 720 |
| `very-large` / `verylarge` | 1920 × 1080 |

`small` is only valid for backdrops, landscapes, and episodes — requesting it for posters or logos returns `400 Bad Request`, as does an unknown size. `verylarge` is accepted as an alias for `very-large` for RPDB compatibility.
