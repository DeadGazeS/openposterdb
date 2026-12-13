# Connecting a Media Server

OpenPosterDB serves rating-badged posters, backdrops, landscapes, logos, and episode stills to any client that can fetch images by URL. Replace `{base_url}` with your instance URL (e.g. `http://localhost:3000` or `https://openposterdb.com`) and `{api_key}` with your API key throughout.

- [AIOMetadata](#aiometadata)
- [AIOStreams](#aiostreams)
- [Jellyfin](#jellyfin)
- [Plex](#plex)

Anime: besides IMDb / TMDB / TVDB IDs, image URLs also accept `kitsu` and `mal` IDs — see [Anime IDs](api.md#anime-ids-kitsu--mal).

## AIOMetadata

To use OpenPosterDB with [AIOMetadata](https://github.com/cedya77/AIOMetadata), choose **Rating Poster Provider → Custom Art URLs** in its configuration and fill in the **URL Patterns** (Poster, Background, Landscape, Logo, Episode Thumbnail) with the templates below. `{base_url}` and `{api_key}` are not AIOMetadata placeholders: write your instance URL and key into the pattern yourself. AIOMetadata fills in the rest per title: `{imdb_id}`, `{tmdb_id}`, `{tvdb_id}`, `{kitsu_id}`, `{mal_id}`, `{season}`, `{episode}`, and `{type}` (`movie` or `series`).

| Image type | URL template |
|---|---|
| Poster | `{base_url}/{api_key}/imdb/poster-default/{imdb_id}.jpg` |
| Background | `{base_url}/{api_key}/tmdb/backdrop-default/{type}-{tmdb_id}.jpg?imageSize=large` |
| Landscape | `{base_url}/{api_key}/tmdb/landscape-default/{type}-{tmdb_id}.jpg?imageSize=large` |
| Logo | `{base_url}/{api_key}/tmdb/logo-default/{type}-{tmdb_id}.png` |
| Episode | `{base_url}/{api_key}/imdb/episode-default/episode-{imdb_id}-S{season}E{episode}.jpg` |

TMDB and TVDB IDs also work for episodes:

| ID type | Episode URL template |
|---|---|
| TMDB | `{base_url}/{api_key}/tmdb/episode-default/episode-{tmdb_id}-S{season}E{episode}.jpg` |
| TVDB | `{base_url}/{api_key}/tvdb/episode-default/episode-{tvdb_id}-S{season}E{episode}.jpg` |

The episode endpoint accepts a series-level ID combined with season/episode numbers — no episode-specific ID is needed. The numbers are read as TMDB's by default; if your app numbers episodes as TheTVDB does (aired, DVD, absolute, … order), set *Episode numbers are counted by* in the Episodes image settings or add `?episode_numbering=tvdb-<order>` (needs a TheTVDB key on the server; see [Common parameters](api.md#common-parameters)).

The admin UI shows these templates with your key filled in: **Connect a media server** on the API keys page or on a key's own settings page.

How AIOMetadata uses the patterns:

- A pattern only applies to titles that have every ID it names. A title without an IMDb ID (common for anime) keeps its usual poster under an `{imdb_id}` template; use a `tmdb` or `kitsu` template if that matters to you.
- With **Proxy Rating & Custom Art** on, AIOMetadata fetches each image itself, caches it, and serves the original artwork instead when the request fails. OpenPosterDB answers a failed render with a `200` error image by default, so add `errorImage=0` to the templates (e.g. `…/{imdb_id}.jpg?errorImage=0`) to make that fallback work. Without the proxy, the URL goes straight to the player, and a failed render shows the error image (see [Errors](api.md#errors)).

## AIOStreams

[AIOStreams](https://github.com/Viren070/AIOStreams) has OpenPosterDB built in as a poster service; it replaces catalogue posters only (no logos, backdrops, or episode stills).

1. Under **Poster Service**, choose **OpenPosterDB** and enter your key as the **OpenPosterDB API Key**. AIOStreams checks it with `GET {base_url}/{api_key}/isValid`.
2. For a self-hosted instance, set **OpenPosterDB URL** to `{base_url}`; the default is `https://openposterdb.com`.
3. Optional **OpenPosterDB Custom Parameters**: a query string added to every poster URL, e.g. `ratings_limit=3&badge_size=150` (any of the [common parameters](api.md#common-parameters)).
4. Switch the poster service on for the catalogues that should use it, and optionally **Use Poster Service for Meta**.

AIOStreams requests `{base_url}/{api_key}/{id_type}/poster-default/{id_value}`. It picks the ID from the item: IMDb (`tt…`), TMDB (`movie-…` / `series-…`) or TheTVDB (series only). Anime IDs are first mapped to one of those three by AIOStreams itself, so OpenPosterDB's `kitsu` / `mal` IDs are not used.

With **Use Poster Redirect API** on, AIOStreams checks each poster with a `HEAD` request when a player loads it. On a `2xx` it redirects to the OpenPosterDB URL (a `301`, remembered for 24 hours); on anything else it shows the item's original poster. OpenPosterDB answers a failed render with a `200` error image, so that fallback only works with `errorImage=0` in the custom parameters. Without the redirect API, the poster URL goes into the catalogue unchecked.

## Jellyfin

OpenPosterDB has a dedicated [Jellyfin plugin](https://github.com/PNRxA/jellyfin-plugin-openposterdb) — a separate, open-source remote image provider. It fetches posters, backdrops, logos, and episode stills (with rating badges) from your self-hosted instance, keyed off each item's IMDb / TMDB / TVDB id.

1. In Jellyfin, go to **Dashboard → Plugins → Repositories** and add the manifest URL:
   ```
   https://raw.githubusercontent.com/PNRxA/jellyfin-plugin-openposterdb/main/manifest.json
   ```
2. Install "OpenPosterDB" from the **Catalog**, then restart Jellyfin.
3. Open the plugin's settings and set the **Base URL** and **API key** for your OpenPosterDB instance.

See the [plugin repo](https://github.com/PNRxA/jellyfin-plugin-openposterdb) for version and compatibility details.

## Plex

Plex deprecated its legacy plugin agents, so OpenPosterDB connects through a **Custom Metadata Provider** (Plex Media Server **1.43+**). A hosted provider runs at **`https://plex.openposterdb.com`** — nothing to install. It's open source at [openposterdb-plex-provider](https://github.com/PNRxA/openposterdb-plex-provider) if you'd rather self-host.

Add it as two providers — one for movies, one for TV — each with your OpenPosterDB API key in the URL. The provider is a hosted service outside your own instance, so using it shares your API key with that service:

| Library | Provider URL |
|---|---|
| Movies | `https://plex.openposterdb.com/{api_key}/movie` |
| TV | `https://plex.openposterdb.com/{api_key}/tv` |

1. In Plex, go to **Settings → Manage → Metadata Agents → Add Provider** and add the Movies URL above; add the TV URL as a second provider.
2. **Add Agent** — create an agent that pairs the OpenPosterDB provider with **Plex Movie** (and another with **Plex TV Series**) so Plex still supplies titles and metadata, then drag OpenPosterDB above the default art source.
3. Assign the agent to each library under **Library → Edit → Advanced → Agent**, then **Refresh Metadata**.

To pin a poster style, append OpenPosterDB [options](api.md) to the mount segment as `~key=val&key2=val2` (not the `?key=val` query string used elsewhere), e.g. `https://plex.openposterdb.com/{api_key}/movie~badge_style=v&ratings_limit=5`.

> [!NOTE]
> Plex's Custom Metadata Provider API is in beta and requires PMS 1.43+.
