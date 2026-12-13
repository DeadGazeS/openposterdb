# Deploying to the Public Internet

If you plan to expose OpenPosterDB to external users, put it behind a reverse proxy with TLS and (optionally) a CDN. The sections below cover using Caddy as the reverse proxy and Cloudflare as the CDN.

- [Reverse proxy with Caddy](#reverse-proxy-with-caddy)
- [Client IPs (trusted proxies)](#client-ips-trusted-proxies)
- [Deploying behind Cloudflare](#cloudflare)

The images (`ghcr.io/deadgazes/openposterdb` and the optional `ghcr.io/deadgazes/openposterdb-ocr`) are multi-arch: `linux/amd64` and `linux/arm64`.

## Reverse proxy with Caddy

The repository includes a [`Caddyfile.example`](../Caddyfile.example). Copy it, replace the domain, and add a Caddy service to your compose file:

```yaml
services:
  caddy:
    image: caddy:2
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - ./Caddyfile:/etc/caddy/Caddyfile:ro
      - caddy-data:/data
    restart: unless-stopped

  openposterdb:
    image: ghcr.io/deadgazes/openposterdb:latest
    environment:
      # refer to docker-compose.yml
    volumes:
      - openposterdb-data:/data
    restart: unless-stopped

volumes:
  caddy-data:
  openposterdb-data:
```

Caddy automatically provisions TLS certificates via Let's Encrypt. No extra configuration is needed — just point your DNS A record to the server's IP. Caddy reaches the app as `openposterdb:3000` on the compose network, so the app's port doesn't need to be published; if you keep it, publish it on loopback only (`127.0.0.1:3000:3000`) so clients can't bypass the proxy.

## Client IPs (trusted proxies)

The per-IP rate limits key on the client address. The server takes it from `X-Forwarded-For` only when the connecting peer is a trusted proxy. The default, `private` (loopback and private ranges), fits a reverse proxy on the same host or Docker network, like the Caddy setup above. Set it in the admin UI under **Settings → General → Config** (reverse proxy on this host, Cloudflare, other IPs/ranges); the page shows how the server sees your own request (client IP, connection address, `X-Forwarded-For`), so you can check the setting. Ticking Cloudflare checks cloudflare.com for a newer list of its ranges (`POST /api/admin/settings/network/cloudflare-check`, at most once a day). The `TRUSTED_PROXIES` variable overrides the UI, which then shows it read-only; see [Configuration](configuration.md#rate-limiting) for the syntax.

- Caddy (or another proxy) on the same host: `private` (default)
- Cloudflare in front of that proxy: `private,cloudflare`
- Port 3000 published directly to the internet: `none`

## Cloudflare

When Cloudflare sits in front of your origin, `EXTERNAL_CACHE_ONLY=true` significantly reduces origin load:

- **`EXTERNAL_CACHE_ONLY`** skips image file writes to disk, relying on Cloudflare's edge cache for long-term storage and the in-memory cache for short-term deduplication. SQLite metadata (release dates, available rating sources) is still written so cache keys can be computed without external API calls. Image responses (`/{api_key}/...`) carry `Cache-Control: public, max-age=3600, stale-while-revalidate=86400` and an `ETag`, so Cloudflare caches them at the edge for an hour and revalidates in the background
- **CDN content-addressed redirects** (`ENABLE_CDN_REDIRECTS=true`): the image endpoint renders the image (or serves it from cache), then answers `302` to `/c/{settings_hash}/{id_type}/{kind}-default/{id}.jpg` (`.png` for logos; `?imageSize` is carried along), so a CDN can dedupe cache entries across all users with identical settings (only the hash matters for the cache key, not the API key or path). The redirect itself carries `public, max-age=300, stale-while-revalidate=3600`. `/c/` only serves images an authenticated request produced, from the memory or disk cache; it never renders. Its `max-age` follows the title's age (`RATINGS_STALE_SECS`, a day by default, for new releases, growing with age; a year once the title is older than `RATINGS_MAX_AGE_SECS`) with `stale-while-revalidate` 7× that; a render marked stale (made while a source was down) gets `public, max-age=300`, and a miss is a `404` with `no-store`. With `EXTERNAL_CACHE_ONLY` the memory cache is the only store behind `/c/`, so size `IMAGE_MEM_CACHE_MB` accordingly. Skipped for the free key (settings are public and would leak).

Use the same Caddy + OpenPosterDB compose setup from the [reverse proxy section](#reverse-proxy-with-caddy), adding the flag and bumping the in-memory cache. The key changes to the `openposterdb` environment:

```yaml
      # Add these to your existing environment block
      EXTERNAL_CACHE_ONLY: "true"
      IMAGE_MEM_CACHE_MB: ${IMAGE_MEM_CACHE_MB:-1024}
```

> `CACHE_DIR` can be omitted because no images are written to disk. The volume is still needed for the SQLite database (`DB_DIR`). `IMAGE_MEM_CACHE_MB` is increased to 1024 because the in-memory cache is the only deduplication layer before Cloudflare — size it to fit your server's available RAM.

### Cloudflare configuration

1. **DNS**: Add an A record pointing to your server's IP with the orange cloud (Proxied) enabled.

2. **SSL/TLS**: Go to **SSL/TLS > Overview** and set the mode to **Full (strict)**. This encrypts traffic between Cloudflare and your origin. Caddy's auto-TLS handles the origin certificate, or you can use a [Cloudflare Origin CA certificate](https://developers.cloudflare.com/ssl/origin-configuration/origin-ca/).

3. **Cache Rules**: Cloudflare caches `.jpg` and `.png` responses by default and honours the origin's `Cache-Control` (see above). A cache rule makes this explicit:
   - Go to **Caching > Cache Rules** and create a rule:
     - **When**: URI Path starts with `/{api_key}/` or `/c/` (or match `.jpg`/`.png` under your instance)
     - **Then**: **Eligible for cache**, set **Edge TTL** to **Respect origin**

4. **Tiered Cache**: Go to **Caching > Tiered Cache** and enable **Smart Tiered Caching**. This reduces origin hits by allowing Cloudflare's upper-tier data centres to serve cache hits to lower-tier ones.

5. **Static Assets**: The web UI's static assets (JS, CSS, fonts, images) are built by Vite with content hashes in their filenames (e.g. `assets/index-abc123.js`); the origin serves `/assets/` with `Cache-Control: public, max-age=31536000, immutable` (other static files: `max-age=86400`). To make sure Cloudflare keeps them, add a second cache rule:
   - **When**: URI Path starts with `/assets/`
   - **Then**: **Eligible for cache**, **Edge TTL** **Respect origin** (or 1 year)
   - These files are immutable — when the app is redeployed, Vite generates new filenames, so stale cache entries are never served.

6. **Web Console**: the SPA's `index.html` is served with `Cache-Control: no-cache` and without a file extension on all non-API routes, so Cloudflare does not cache it without a rule (a deploy is picked up at once). If you want the console available from the edge during origin outages, add a cache rule:
   - **When**: Hostname equals the domain **AND** URI Path does not start with `/api/` **AND** URI Path does not start with `/assets/`
   - **Then**: **Eligible for cache**, **Edge TTL** = 1 hour
   - Hashed `/assets/` files are already cached by the rule above.

7. **Browser TTL** (optional): Under **Caching > Configuration**, set **Browser Cache TTL** to **Respect Existing Headers** so the origin's `Cache-Control` headers are passed through to clients.

### How caching works

```
Client → Cloudflare edge
  → /{api_key}/imdb/poster-default/tt1234567.jpg
  → Cache HIT at edge (served from Cloudflare)
     or Cache MISS → Origin validates API key, renders the image → Cloudflare caches it → Response
```

After the first request, each image URL is served directly from Cloudflare's edge — the origin is not hit. With `ENABLE_CDN_REDIRECTS=true`, the origin answers the `/{api_key}/...` URL with a short-lived `302`, and the `/c/{settings_hash}/...` image it points to is shared at the edge by every key with the same settings.
