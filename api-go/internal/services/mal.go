package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	apperr "openposterdb/internal/errors"
)

// AniListClient talks to https://graphql.anilist.co for MAL-id lookups.
// We deliberately route MAL resolution through AniList rather than Jikan
// (jikan.moe, sunset 2026-10-01) or MAL's own OAuth-gated v2 API: AniList
// has the richest MAL↔IMDb↔TMDB cross-reference for anime, is unauthenticated
// for read-only queries, and is rate-limited at ~30 req/min per IP. The
// resolver in id.go uses this client to populate ResolvedID with direct
// poster/cover URLs (AniList coverImage.extraLarge + bannerImage) so the
// image pipeline doesn't need a TMDB id for anime not covered there.
type AniListClient struct {
	HTTP *http.Client
	// media caches MediaByMALCtx results (hits, and "not found" for
	// idNotFoundTTL); errors are never cached. LookupIMDBByMAL derives from
	// it. Bounded with a TTL — the old MAL→IMDb map grew forever and stored
	// a transient AniList error as a permanent "no IMDb link". nil disables.
	media *MemCache
}

func NewAniListClient(httpClient *http.Client) *AniListClient {
	return &AniListClient{HTTP: httpClient, media: NewMemCache(0, 10_000, animeLookupTTL, 0)}
}

const anilistGraphQLEndpoint = "https://graphql.anilist.co"

// imdbURLRegexp extracts the "tt1234567" id from a typical AniList IMDB
// externalLink URL like "https://www.imdb.com/title/tt0213338/". The trailing
// slash and query string are common variations; the regex is intentionally
// tolerant of both.
var imdbURLRegexp = regexp.MustCompile(`imdb\.com/title/(tt\d+)`)

// extractIMDBFromURL returns the IMDb id ("tt..." prefix) from a URL, or
// empty string if the URL isn't an IMDB title URL.
func extractIMDBFromURL(rawURL string) string {
	m := imdbURLRegexp.FindStringSubmatch(rawURL)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// AniListMedia is the slimmed projection of Media(idMal: N, type: ANIME)
// that the openposterdb ID resolver needs. CoverImage and BannerImage are
// returned by AniList as full URLs and used directly by image/serve.go —
// no CDN re-fetch with a size prefix like TMDB requires. ExternalLinks
// is included so the MAL→IMDb translation source in resolveKitsuMalCtx
// can pull the IMDb equivalent from AniList when one is listed.
type AniListMedia struct {
	AniListID       uint64
	MALID           uint64
	TitleRomaji     string
	TitleEnglish    string
	TitleNative     string
	Synonyms        []string
	CoverImageExtra *string
	BannerImage     *string
	StartDate       *string // "YYYY-MM-DD" (or "YYYY-MM" / "YYYY" when partial), nil if unknown
	Format          string  // AniList MediaFormat: "TV", "MOVIE", "OVA", "ONA", "SPECIAL", …
	ExternalLinks   []AniListExternalLink
}

// AniListExternalLink is one row of Media.externalLinks. Site is the
// canonical platform name (e.g. "IMDB", "Hulu"); URL is the full link.
type AniListExternalLink struct {
	URL  string
	Site string
}

type anilistMediaResponse struct {
	Data struct {
		Media struct {
			ID    uint64 `json:"id"`
			IDMal uint64 `json:"idMal"`
			Title struct {
				Romaji  string `json:"romaji"`
				English string `json:"english"`
				Native  string `json:"native"`
			} `json:"title"`
			Synonyms   []string `json:"synonyms"`
			CoverImage struct {
				ExtraLarge *string `json:"extraLarge"`
			} `json:"coverImage"`
			BannerImage   *string                  `json:"bannerImage"`
			StartDate     anilistFuzzyDate         `json:"startDate"`
			Format        string                   `json:"format"`
			ExternalLinks []anilistExternalLinkRaw `json:"externalLinks"`
		} `json:"Media"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
		Status  int    `json:"status"`
	} `json:"errors"`
}

type anilistExternalLinkRaw struct {
	URL  string `json:"url"`
	Site string `json:"site"`
}

// MediaByMALCtx looks up an AniList Media record by its MAL anime id. If
// the user provides a MAL id that doesn't exist (or AniList returns
// idMal=null for a licensed-only entry), this returns NewIDNotFound so
// resolveWithFallback moves on to the next source. idMal=null arrives as
// AniListResponse.Errors in practice, not a missing data field.
func (c *AniListClient) MediaByMALCtx(ctx context.Context, malID uint64) (*AniListMedia, error) {
	if c == nil || c.HTTP == nil {
		return nil, apperr.NewOther("AniList client not configured")
	}
	if c.media == nil {
		return c.fetchMediaByMAL(ctx, malID)
	}
	key := strconv.FormatUint(malID, 10)
	if v, ok := upstreamGet(c.media, key); ok {
		switch e := v.(type) {
		case *AniListMedia: // shared: callers only read it
			return e, nil
		case idMiss:
			if time.Now().Before(e.until) {
				return nil, e.err
			}
			c.media.Delete(key)
		}
	}
	gen := upstreamGenNow()
	media, err := c.fetchMediaByMAL(ctx, malID)
	if err == nil {
		upstreamSet(c.media, key, gen, media)
	} else if isIDNotFound(err) {
		upstreamSet(c.media, key, gen, idMiss{err: err, until: time.Now().Add(idNotFoundTTL)})
	}
	return media, err
}

func (c *AniListClient) fetchMediaByMAL(ctx context.Context, malID uint64) (*AniListMedia, error) {

	query := fmt.Sprintf(`{ Media(idMal: %d, type: ANIME) { id idMal title { romaji english native } synonyms coverImage { extraLarge } bannerImage format startDate { year month day } externalLinks { url site } } }`, malID)
	payload, err := json.Marshal(map[string]string{"query": query})
	if err != nil {
		return nil, apperr.NewAPIError(err)
	}

	start := time.Now()
	resp, err := SendWithRetryCtx(ctx, &MALRetry, func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, "POST", anilistGraphQLEndpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		return c.HTTP.Do(req)
	})
	logSlow("AniList", time.Since(start).Milliseconds())
	if err != nil {
		return nil, apperr.NewAPIError(err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamJSON))
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, apperr.NewOther(fmt.Sprintf("AniList rate-limited (429) for MAL id %d", malID))
	}
	// AniList answers an unknown idMal with HTTP 404 and a JSON error body
	// (verified 2026-11-03). That is a definitive "not found" (a 404 for the
	// request, cached briefly), not a server error.
	if resp.StatusCode == http.StatusNotFound {
		return nil, apperr.NewIDNotFound(fmt.Sprintf("AniList has no anime for MAL id %d", malID))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, apperr.NewUpstreamStatus(fmt.Sprintf("AniList returned %d for MAL id %d", resp.StatusCode, malID), resp.StatusCode)
	}

	var raw anilistMediaResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, apperr.NewAPIError(err)
	}

	// AniList returns 200 with `errors: [{message:"Not Found.", status:404}]`
	// for unknown MAL ids; check that before the data check so we don't surface
	// a half-empty Media struct as if it were a hit.
	if len(raw.Errors) > 0 {
		// Only a 404 error means "no such anime"; anything else (rate limit,
		// internal error) is transient and must not be cached as not-found.
		if raw.Errors[0].Status == http.StatusNotFound {
			return nil, apperr.NewIDNotFound(fmt.Sprintf("AniList MAL id %d: %s", malID, raw.Errors[0].Message))
		}
		return nil, apperr.NewOther(fmt.Sprintf("AniList MAL id %d: %s (status %d)", malID, raw.Errors[0].Message, raw.Errors[0].Status))
	}

	m := raw.Data.Media
	if m.IDMal == 0 || m.ID == 0 {
		return nil, apperr.NewIDNotFound(fmt.Sprintf("AniList returned empty Media for MAL id %d", malID))
	}

	media := &AniListMedia{
		AniListID:       m.ID,
		MALID:           m.IDMal,
		TitleRomaji:     m.Title.Romaji,
		TitleEnglish:    m.Title.English,
		TitleNative:     m.Title.Native,
		Synonyms:        m.Synonyms,
		CoverImageExtra: m.CoverImage.ExtraLarge,
		BannerImage:     m.BannerImage,
		StartDate:       m.StartDate.ISO(),
		Format:          m.Format,
	}
	if len(m.ExternalLinks) > 0 {
		media.ExternalLinks = make([]AniListExternalLink, len(m.ExternalLinks))
		for i, raw := range m.ExternalLinks {
			media.ExternalLinks[i] = AniListExternalLink{URL: raw.URL, Site: raw.Site}
		}
	}

	slog.Debug("anilist media resolved",
		"mal_id", m.IDMal,
		"anilist_id", m.ID,
		"title_en", media.TitleEnglish,
		"has_banner", media.BannerImage != nil,
	)

	return media, nil
}

// ParseMALID parses a numeric MAL id string. The id_type=kitsu/mal path
// segments accept plain numeric values; we don't try to validate Kitsu slugs
// because the resolver never receives them on this side — those go through
// KitsuClient.GetAnimeCtx instead.
func ParseMALID(s string) (uint64, error) {
	id, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, apperr.NewInvalidIDType(fmt.Sprintf("mal id must be numeric: %q", s))
	}
	if id == 0 {
		return 0, apperr.NewInvalidIDType("mal id must be non-zero")
	}
	return id, nil
}

// LookupIMDBByMAL returns the IMDb id ("tt..." prefix) for the given MAL
// anime id, or nil if AniList doesn't carry the cross-reference. Backed
// by the MediaByMALCtx cache (hits and not-found, TTL-bounded), so repeat
// lookups for the same MAL id — including "no IMDB listed" — don't hit
// AniList again within the TTL; a transient failure is retried next time.
//
// Coverage is limited: verified 2026-08-15 that 0/6 popular anime
// (Cowboy Bebop, One Piece, Attack on Titan, FMA Brotherhood, Death Note,
// Jujutsu Kaisen) had IMDb in AniList's externalLinks. Use as a best-effort
// translation; the caller falls back to direct MAL resolution when this
// returns nil.
func (c *AniListClient) LookupIMDBByMAL(ctx context.Context, malID uint64) *string {
	if c == nil || c.HTTP == nil || malID == 0 {
		return nil
	}

	// MediaByMALCtx is cached (hits + not-found); a transient error is not,
	// so the next request asks AniList again.
	media, err := c.MediaByMALCtx(ctx, malID)
	if err != nil || media == nil {
		return nil
	}

	var imdbID string
	for _, link := range media.ExternalLinks {
		if link.Site == "IMDB" {
			imdbID = extractIMDBFromURL(link.URL)
			if imdbID != "" {
				break
			}
		}
	}

	if imdbID == "" {
		return nil
	}
	return &imdbID
}

// anilistFuzzyDate is AniList's FuzzyDate: any part may be null.
type anilistFuzzyDate struct {
	Year  *int `json:"year"`
	Month *int `json:"month"`
	Day   *int `json:"day"`
}

// ISO formats the date like TMDB release dates ("YYYY-MM-DD"), dropping
// unknown trailing parts; nil when the year is unknown.
func (d anilistFuzzyDate) ISO() *string {
	if d.Year == nil || *d.Year <= 0 {
		return nil
	}
	s := fmt.Sprintf("%04d", *d.Year)
	if d.Month != nil && *d.Month > 0 {
		s += fmt.Sprintf("-%02d", *d.Month)
		if d.Day != nil && *d.Day > 0 {
			s += fmt.Sprintf("-%02d", *d.Day)
		}
	}
	return &s
}
