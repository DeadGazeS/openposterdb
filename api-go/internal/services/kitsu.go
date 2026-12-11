package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	neturl "net/url"
	"strconv"
	"strings"
	"time"

	apperr "openposterdb/internal/errors"
)

const kitsuAPIBase = "https://kitsu.io/api/edge"

// kitsuUserAgent is set on every Kitsu request so Cloudflare's bot challenge
// (which returns an HTML challenge page instead of JSON for requests missing
// a User-Agent) lets us through. The string is intentionally a recent
// desktop Chrome so we look like a browser.
const kitsuUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"

// KitsuClient talks to the Kitsu JSON:API. The endpoint is unauthenticated
// (no API key) and rate-limited by Cloudflare, so we wrap requests in the
// shared SendWithRetry helper and pace callers behind the existing per-IP
// rate limiter at the HTTP layer.
type KitsuClient struct {
	HTTP *http.Client
	// cache holds definitive lookups (anime by id/slug, MAL→Kitsu mapping):
	// the anime-artwork and ratings cross-ref paths run them on every
	// kitsu:/mal: request, before the image cache check. nil disables it.
	cache *MemCache
}

// animeLookupTTL bounds how long a Kitsu/AniList lookup is reused.
const animeLookupTTL = 30 * time.Minute

func NewKitsuClient(httpClient *http.Client) *KitsuClient {
	return &KitsuClient{HTTP: httpClient, cache: NewMemCache(0, 10_000, animeLookupTTL, 0)}
}

// KitsuAnime is the slimmed projection of the JSON:API anime resource that
// the openposterdb ID resolver needs. Mirrors the fields aiometadata reads
// off kitsuCacheNormalizers.ts (slug + canonicalTitle + subtype +
// posterImage.original + coverImage.original) so the resolved result can
// drive poster/backdrop rendering without going back through TMDB.
type KitsuAnime struct {
	ID                  uint64
	Slug                string
	CanonicalTitle      string
	Subtype             string
	StartDate           *string // "YYYY-MM-DD", nil when Kitsu has none
	PosterImageOriginal *string
	CoverImageOriginal  *string
}

// KitsuMapping is one entry in the `included` array when include=mappings
// is set on the anime request. ExternalSite values seen in the wild:
// "myanimelist/anime", "hulu", "aozora", "myanimelist/character", and
// a handful of others. Only the myanimelist/anime variant is consumed.
type KitsuMapping struct {
	ExternalSite string
	ExternalID   string
}

type kitsuAnimeResponse struct {
	Data struct {
		ID         string `json:"id"`
		Type       string `json:"type"`
		Attributes struct {
			Slug           string `json:"slug"`
			CanonicalTitle string `json:"canonicalTitle"`
			Subtype        string `json:"subtype"`
			StartDate      string `json:"startDate"`
			PosterImage    struct {
				Original *string `json:"original"`
			} `json:"posterImage"`
			CoverImage struct {
				Original *string `json:"original"`
			} `json:"coverImage"`
		} `json:"attributes"`
	} `json:"data"`
	Included []struct {
		ID         string `json:"id"`
		Type       string `json:"type"`
		Attributes struct {
			ExternalSite string `json:"externalSite"`
			ExternalID   string `json:"externalId"`
		} `json:"attributes"`
	} `json:"included"`
}

// GetAnimeCtx fetches the anime resource plus its external-id mappings in
// one round trip. Kitsu returns 404 for unknown ids; we surface that as
// NewIDNotFound so the resolveWithFallback chain can move on to the next
// source instead of treating it as a transient API error.
//
// The idOrSlug parameter accepts both numeric ids ("12") and Kitsu slugs
// ("fairy-tail-2018"). Kitsu's /anime/{id} path-segment endpoint is
// strictly numeric and rejects slugs with a 400; the slug path uses
// ?filter[slug]=... which returns a list-shaped response. The response's
// data.id is always numeric regardless of input form.
func (c *KitsuClient) GetAnimeCtx(ctx context.Context, idOrSlug string) (*KitsuAnime, []KitsuMapping, error) {
	if c == nil || c.HTTP == nil {
		return nil, nil, apperr.NewOther("Kitsu client not configured")
	}
	if c.cache == nil {
		return c.fetchAnime(ctx, idOrSlug)
	}
	key := "anime:" + idOrSlug
	if v, ok := upstreamGet(c.cache, key); ok {
		switch e := v.(type) {
		case kitsuAnimeEntry: // shared: callers only read it
			return e.anime, e.mappings, nil
		case idMiss:
			if time.Now().Before(e.until) {
				return nil, nil, e.err
			}
			c.cache.Delete(key)
		}
	}
	gen := upstreamGenNow()
	anime, mappings, err := c.fetchAnime(ctx, idOrSlug)
	if err == nil {
		upstreamSet(c.cache, key, gen, kitsuAnimeEntry{anime: anime, mappings: mappings})
	} else if isIDNotFound(err) {
		upstreamSet(c.cache, key, gen, idMiss{err: err, until: time.Now().Add(idNotFoundTTL)})
	}
	return anime, mappings, err
}

type kitsuAnimeEntry struct {
	anime    *KitsuAnime
	mappings []KitsuMapping
}

func (c *KitsuClient) fetchAnime(ctx context.Context, idOrSlug string) (*KitsuAnime, []KitsuMapping, error) {

	// Pick the endpoint based on shape. Numeric → /anime/{id} (fast, single
	// object response). Non-numeric → /anime?filter[slug]=... (list response).
	_, parseErr := strconv.ParseUint(idOrSlug, 10, 64)
	var url string
	if parseErr == nil {
		url = fmt.Sprintf("%s/anime/%s?include=mappings", kitsuAPIBase, idOrSlug)
	} else {
		url = fmt.Sprintf("%s/anime?filter[slug]=%s&include=mappings", kitsuAPIBase, neturl.QueryEscape(idOrSlug))
	}

	start := time.Now()
	resp, err := SendWithRetryCtx(ctx, &KitsuRetry, func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.api+json")
		req.Header.Set("User-Agent", kitsuUserAgent)
		return c.HTTP.Do(req)
	})
	logSlow("Kitsu", time.Since(start).Milliseconds())
	if err != nil {
		return nil, nil, apperr.NewAPIError(err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamJSON))
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil, apperr.NewIDNotFound(fmt.Sprintf("kitsu anime %q not found", idOrSlug))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, nil, apperr.NewUpstreamStatus(fmt.Sprintf("Kitsu returned %d: %s", resp.StatusCode, errSnippet(body)), resp.StatusCode)
	}

	var idNum uint64
	var attrs struct {
		ID         uint64 `json:"id"`
		Type       string `json:"type"`
		Attributes struct {
			Slug           string `json:"slug"`
			CanonicalTitle string `json:"canonicalTitle"`
			Subtype        string `json:"subtype"`
			StartDate      string `json:"startDate"`
			PosterImage    struct {
				Original *string `json:"original"`
			} `json:"posterImage"`
			CoverImage struct {
				Original *string `json:"original"`
			} `json:"coverImage"`
		} `json:"attributes"`
	}
	var included []struct {
		ID         string `json:"id"`
		Type       string `json:"type"`
		Attributes struct {
			ExternalSite string `json:"externalSite"`
			ExternalID   string `json:"externalId"`
		} `json:"attributes"`
	}

	if parseErr == nil {
		// Numeric path: response.data is a single object.
		var single struct {
			Data struct {
				ID         string `json:"id"`
				Type       string `json:"type"`
				Attributes struct {
					Slug           string `json:"slug"`
					CanonicalTitle string `json:"canonicalTitle"`
					Subtype        string `json:"subtype"`
					StartDate      string `json:"startDate"`
					PosterImage    struct {
						Original *string `json:"original"`
					} `json:"posterImage"`
					CoverImage struct {
						Original *string `json:"original"`
					} `json:"coverImage"`
				} `json:"attributes"`
			} `json:"data"`
			Included []struct {
				ID         string `json:"id"`
				Type       string `json:"type"`
				Attributes struct {
					ExternalSite string `json:"externalSite"`
					ExternalID   string `json:"externalId"`
				} `json:"attributes"`
			} `json:"included"`
		}
		if err := json.Unmarshal(body, &single); err != nil {
			return nil, nil, apperr.NewAPIError(err)
		}
		parsed, perr := strconv.ParseUint(single.Data.ID, 10, 64)
		if perr != nil {
			return nil, nil, apperr.NewOther(fmt.Sprintf("kitsu returned non-numeric id %q", single.Data.ID))
		}
		idNum = parsed
		attrs.Type = single.Data.Type
		attrs.Attributes = single.Data.Attributes
		included = single.Included
	} else {
		// Slug path: response.data is a list. Pick the first match; slug is
		// documented as unique on Kitsu's side.
		var list struct {
			Data []struct {
				ID         string `json:"id"`
				Type       string `json:"type"`
				Attributes struct {
					Slug           string `json:"slug"`
					CanonicalTitle string `json:"canonicalTitle"`
					Subtype        string `json:"subtype"`
					StartDate      string `json:"startDate"`
					PosterImage    struct {
						Original *string `json:"original"`
					} `json:"posterImage"`
					CoverImage struct {
						Original *string `json:"original"`
					} `json:"coverImage"`
				} `json:"attributes"`
			} `json:"data"`
			Included []struct {
				ID         string `json:"id"`
				Type       string `json:"type"`
				Attributes struct {
					ExternalSite string `json:"externalSite"`
					ExternalID   string `json:"externalId"`
				} `json:"attributes"`
			} `json:"included"`
		}
		if err := json.Unmarshal(body, &list); err != nil {
			return nil, nil, apperr.NewAPIError(err)
		}
		if len(list.Data) == 0 {
			return nil, nil, apperr.NewIDNotFound(fmt.Sprintf("kitsu anime %q not found", idOrSlug))
		}
		first := list.Data[0]
		parsed, perr := strconv.ParseUint(first.ID, 10, 64)
		if perr != nil {
			return nil, nil, apperr.NewOther(fmt.Sprintf("kitsu returned non-numeric id %q", first.ID))
		}
		idNum = parsed
		attrs.Type = first.Type
		attrs.Attributes = first.Attributes
		included = list.Included
	}

	anime := &KitsuAnime{
		ID:                  idNum,
		Slug:                attrs.Attributes.Slug,
		CanonicalTitle:      attrs.Attributes.CanonicalTitle,
		Subtype:             attrs.Attributes.Subtype,
		StartDate:           nonEmptyPtr(attrs.Attributes.StartDate),
		PosterImageOriginal: attrs.Attributes.PosterImage.Original,
		CoverImageOriginal:  attrs.Attributes.CoverImage.Original,
	}

	var mappings []KitsuMapping
	for _, inc := range included {
		if inc.Type != "mappings" {
			continue
		}
		mappings = append(mappings, KitsuMapping{
			ExternalSite: inc.Attributes.ExternalSite,
			ExternalID:   inc.Attributes.ExternalID,
		})
	}

	slog.Debug("kitsu anime resolved",
		"id", idNum,
		"slug", anime.Slug,
		"subtype", anime.Subtype,
		"mappings", len(mappings),
		"via", map[bool]string{true: "slug_filter", false: "direct_id"}[parseErr != nil],
	)

	return anime, mappings, nil
}

// AnimeIDByMALCtx returns the Kitsu anime id mapped to a MAL anime id via
// Kitsu's /mappings endpoint, or nil when Kitsu has no mapping or the call
// fails. Stands in for the offline anime list (MAL → Kitsu) while it hasn't
// loaded, to cross-reference mal:N titles to IMDb purely for rating badges —
// AniList's externalLinks rarely carry IMDb. Response shape verified 2026-09-24:
// with include=item, data[0].relationships.item.data = {type:"anime",
// id:"3936"} for MAL 5114. Without include=item Kitsu returns only
// relationships.item.links (no data), so the include is required.
// It runs on every mal: request (before the image cache check), so
// definitive answers — mapped or "no mapping" — are cached; failures are
// remembered for kitsuMALFailureBackoff.
func (c *KitsuClient) AnimeIDByMALCtx(ctx context.Context, malID uint64) *uint64 {
	if c == nil || c.HTTP == nil || malID == 0 {
		return nil
	}
	key := "malmap:" + strconv.FormatUint(malID, 10)
	if c.cache != nil {
		if v, ok := upstreamGet(c.cache, key); ok {
			return copyUint64(v.(*uint64))
		}
	}
	failKey := "malmapfail:" + strconv.FormatUint(malID, 10)
	if c.cache != nil && kitsuMALFailureBackoff > 0 {
		if v, ok := upstreamGet(c.cache, failKey); ok && time.Since(v.(time.Time)) < kitsuMALFailureBackoff {
			return nil // failed moments ago: don't stall another request on Kitsu
		}
	}
	gen := upstreamGenNow()
	id, definitive := c.fetchAnimeIDByMAL(ctx, malID)
	if c.cache != nil {
		if definitive {
			upstreamSet(c.cache, key, gen, id)
		} else if ctx.Err() == nil {
			upstreamSet(c.cache, failKey, gen, time.Now())
		}
	}
	return copyUint64(id)
}

// kitsuMALFailureBackoff is how long a failed MAL→Kitsu lookup is remembered.
// The lookup runs before the image cache check, so during a Kitsu outage
// every request for an already-cached mal: image used to wait on Kitsu
// (retries included) first.
var kitsuMALFailureBackoff = 2 * time.Minute

func copyUint64(v *uint64) *uint64 {
	if v == nil {
		return nil
	}
	x := *v
	return &x
}

// fetchAnimeIDByMAL asks Kitsu; definitive is false when the call failed.
func (c *KitsuClient) fetchAnimeIDByMAL(ctx context.Context, malID uint64) (id *uint64, definitive bool) {
	url := fmt.Sprintf("%s/mappings?filter[externalSite]=myanimelist/anime&filter[externalId]=%d&include=item", kitsuAPIBase, malID)

	start := time.Now()
	resp, err := SendWithRetryCtx(ctx, &KitsuRetry, func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.api+json")
		req.Header.Set("User-Agent", kitsuUserAgent)
		return c.HTTP.Do(req)
	})
	logSlow("Kitsu", time.Since(start).Milliseconds())
	if err != nil {
		slog.Warn("kitsu mal→kitsu mapping lookup failed", "mal_id", malID, "error", err)
		return nil, false
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamJSON))
	if resp.StatusCode != http.StatusOK {
		slog.Warn("kitsu mal→kitsu mapping lookup non-200", "mal_id", malID, "status", resp.StatusCode)
		return nil, false
	}

	var parsed struct {
		Data []struct {
			Relationships struct {
				Item struct {
					Data struct {
						Type string `json:"type"`
						ID   string `json:"id"`
					} `json:"data"`
				} `json:"item"`
			} `json:"relationships"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		slog.Warn("kitsu mal→kitsu mapping decode failed", "mal_id", malID, "error", err)
		return nil, false
	}
	for _, d := range parsed.Data {
		item := d.Relationships.Item.Data
		if item.Type != "anime" {
			continue
		}
		if id, err := strconv.ParseUint(item.ID, 10, 64); err == nil && id > 0 {
			return &id, true
		}
	}
	// Not an error for titles Kitsu doesn't map; Warn only when rows came
	// back without an anime linkage (response-shape change).
	if len(parsed.Data) > 0 {
		slog.Warn("kitsu mal→kitsu mapping has no anime linkage", "mal_id", malID, "rows", len(parsed.Data))
	}
	return nil, true
}

// MALIDForMapping pulls the MAL anime id from a mappings list, or returns
// nil if absent. Kept package-level so the resolver in id.go can call it
// without importing this file's private types.
func MALIDForMapping(mappings []KitsuMapping) *uint64 {
	for _, m := range mappings {
		if m.ExternalSite == "myanimelist/anime" {
			id, err := strconv.ParseUint(m.ExternalID, 10, 64)
			if err == nil {
				return &id
			}
		}
	}
	return nil
}

// nonEmptyPtr returns &s, or nil for "" (Kitsu sends null/"" for unknown
// start dates).
func nonEmptyPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// EpisodeThumbnailCtx returns the thumbnail URL of episode number n of a
// Kitsu anime ("" when Kitsu has none). Cached; an outage is an error.
func (c *KitsuClient) EpisodeThumbnailCtx(ctx context.Context, animeID uint64, n uint32) (string, error) {
	if c == nil || animeID == 0 || n == 0 {
		return "", nil
	}
	key := fmt.Sprintf("episode/%d/%d", animeID, n)
	if c.cache != nil {
		if v, ok := c.cache.Get(key); ok {
			return v.(string), nil
		}
	}
	url := fmt.Sprintf("%s/anime/%d/episodes?filter[number]=%d&fields[episodes]=number,thumbnail", kitsuAPIBase, animeID, n)
	start := time.Now()
	resp, err := SendWithRetryCtx(ctx, &KitsuRetry, func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.api+json")
		req.Header.Set("User-Agent", kitsuUserAgent)
		return c.HTTP.Do(req)
	})
	logSlow("Kitsu episodes", time.Since(start).Milliseconds())
	if err != nil {
		return "", apperr.NewAPIError(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamJSON))
	if resp.StatusCode == http.StatusNotFound {
		if c.cache != nil {
			c.cache.Set(key, "", 1)
		}
		return "", nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", apperr.NewUpstreamStatus(fmt.Sprintf("Kitsu returned %d: %s", resp.StatusCode, errSnippet(body)), resp.StatusCode)
	}
	var out struct {
		Data []struct {
			Attributes struct {
				Number    *uint32 `json:"number"`
				Thumbnail *struct {
					Original *string `json:"original"`
				} `json:"thumbnail"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", apperr.NewAPIError(err)
	}
	thumb := ""
	for _, d := range out.Data {
		a := d.Attributes
		if a.Number != nil && *a.Number == n && a.Thumbnail != nil && a.Thumbnail.Original != nil {
			thumb = strings.TrimSpace(*a.Thumbnail.Original)
			break
		}
	}
	if c.cache != nil {
		c.cache.Set(key, thumb, 1)
	}
	return thumb, nil
}
