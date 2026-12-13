Binary assets required at runtime, loaded relative to the working directory
(run the server from api-go/; the Docker image copies them to /app/assets and
runs from /app).

api-go/assets/
├── fonts/
│   └── Inter-Bold.ttf          badge text and error image text
│                               (internal/image LoadFont, called from
│                               cmd/server/main.go; a missing font is
│                               only logged as a warning at startup)
└── icons/
    ├── white/                  "white icons" label style (i)
    │   ├── imdb.png, tmdb.png, rt.png, rta.png, mc.png,
    │   └── trakt.png, lb.png, mal.png, mdblist.png, ebert.png
    ├── official/               "official logos" label style (o)
    │   ├── imdb.png, tmdb.png, metacritic.png, trakt.png, letterboxd.png,
    │   ├── mal.webp, mdblist.png, ebert.png
    │   └── Rotten_Tomatoes_{critic_positive, critic_rotten,
    │       critic_certified_fresh, positive_audience, negative_audience,
    │       verified_hot_audience}.png
    └── highRes/                "high-res logos" label style (h): source SVGs
                                named like the official PNGs (all 14),
                                masks stripped, rasterised at 250 px

Icons are loaded at startup by internal/image/icons.go (LoadIcons): .png
first, .webp as the fallback (mal.webp). The white and official icons are
also served to the web UI by GET /api/icons/{kind}/{key} (kind white or
official; ServeIcon, whitelisted keys only).
