package services

import (
	"context"
	"fmt"
	"log/slog"
	neturl "net/url"
	"slices"
	"strconv"
	"strings"

	apperr "openposterdb/internal/errors"
)

// TVDBEpisode is one episode of TheTVDB's episode lists and records.
type TVDBEpisode struct {
	ID           uint64 `json:"id"`
	SeriesID     uint64 `json:"seriesId"`
	Name         string `json:"name"`
	Aired        string `json:"aired"`
	Image        string `json:"image"`
	Number       uint32 `json:"number"`
	SeasonNumber uint32 `json:"seasonNumber"`
}

// ImageURL is the episode image as an absolute URL ("" when there is none):
// TheTVDB gives some as a path on its artwork host.
func (e *TVDBEpisode) ImageURL() string {
	img := strings.TrimSpace(e.Image)
	switch {
	case img == "":
		return ""
	case strings.HasPrefix(img, "https://") || strings.HasPrefix(img, "http://"):
		return img
	case strings.HasPrefix(img, "/"):
		return "https://" + TVDBArtworkHost + img
	}
	return "https://" + TVDBArtworkHost + "/" + img
}

// tvdbSeasonType is the season type of an episode order in a series' season
// list: the show's default order is its aired ("official") one.
func tvdbSeasonType(order string) string {
	if order == "default" || order == "" {
		return "official"
	}
	return order
}

// SeasonNumbers are the series' season numbers in an episode order; the aired
// order's when the series lists none of that type.
func (r *TVDBRecord) SeasonNumbers(order string) []uint32 {
	pick := func(t string) []uint32 {
		var out []uint32
		for _, s := range r.Seasons {
			if s.Type == t {
				out = append(out, s.Number)
			}
		}
		return out
	}
	if out := pick(tvdbSeasonType(order)); len(out) > 0 {
		return out
	}
	return pick("official")
}

// EpisodesCtx lists a series' episodes in an order (TheTVDB's season types:
// default, official, dvd, absolute, …) filtered by season and episode number
// (0 = any) or air date ("" = any; YYYY-MM-DD). Cached like the records; a
// series TheTVDB doesn't know is an IDNotFound. The episodes are a copy of
// the cached list, like those of EpisodeCtx and TVDBEpisodeCtx: a caller
// changing one never changes the cache.
func (c *TVDBClient) EpisodesCtx(ctx context.Context, seriesID uint64, order string, season, episode uint32, airDate string) ([]TVDBEpisode, error) {
	if c == nil {
		return nil, apperr.NewOther("TVDB client not configured")
	}
	if order == "" {
		order = "default"
	}
	q := neturl.Values{"page": {"0"}}
	if season != 0 || episode != 0 {
		q.Set("season", strconv.FormatUint(uint64(season), 10))
	}
	if episode != 0 {
		q.Set("episodeNumber", strconv.FormatUint(uint64(episode), 10))
	}
	if airDate != "" {
		q.Set("airDate", airDate)
	}
	path := fmt.Sprintf("/series/%d/episodes/%s?%s", seriesID, neturl.PathEscape(order), q.Encode())
	key := "episodes" + path
	if v, ok := c.records.Get(key); ok {
		if eps, ok := v.([]TVDBEpisode); ok {
			return slices.Clone(eps), nil
		}
		return nil, apperr.NewIDNotFound("TVDB " + path)
	}
	var out struct {
		Data *struct {
			Episodes []TVDBEpisode `json:"episodes"`
		} `json:"data"`
	}
	if err := c.getJSON(ctx, path, &out); err != nil {
		if isIDNotFound(err) {
			c.records.Set(key, false, 1)
		}
		return nil, err
	}
	var eps []TVDBEpisode
	if out.Data != nil {
		eps = out.Data.Episodes
	}
	if eps == nil {
		eps = []TVDBEpisode{}
	}
	c.records.Set(key, eps, 1)
	return slices.Clone(eps), nil
}

// EpisodeCtx returns the episode record /episodes/{id} (cached).
func (c *TVDBClient) EpisodeCtx(ctx context.Context, id uint64) (*TVDBEpisode, error) {
	if c == nil {
		return nil, apperr.NewOther("TVDB client not configured")
	}
	key := fmt.Sprintf("episode/%d", id)
	if v, ok := c.records.Get(key); ok {
		if e, ok := v.(*TVDBEpisode); ok {
			cp := *e
			return &cp, nil
		}
		return nil, apperr.NewIDNotFound("TVDB " + key)
	}
	var out struct {
		Data *TVDBEpisode `json:"data"`
	}
	if err := c.getJSON(ctx, fmt.Sprintf("/episodes/%d", id), &out); err != nil {
		if isIDNotFound(err) {
			c.records.Set(key, false, 1)
		}
		return nil, err
	}
	if out.Data == nil || out.Data.ID == 0 {
		c.records.Set(key, false, 1)
		return nil, apperr.NewIDNotFound("TVDB " + key)
	}
	c.records.Set(key, out.Data, 1)
	cp := *out.Data
	return &cp, nil
}

// TVDBEpisodeCtx finds one episode of a series by its number in an order,
// after mapping the season (MapTVDBSeason). nil, nil when TheTVDB has no such
// episode; an error when TheTVDB failed (or doesn't know the series: an
// IDNotFound).
func (c *TVDBClient) TVDBEpisodeCtx(ctx context.Context, seriesID uint64, order string, season, episode uint32, renumbered bool) (*TVDBEpisode, error) {
	rec, err := c.SeriesCtx(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	mapped, ok, gap := MapTVDBSeason(rec.SeasonNumbers(order), season, renumbered)
	if !ok {
		return nil, nil
	}
	if gap {
		slog.Info("tvdb season: literal season taken in a show with year seasons", "tvdb_id", seriesID, "requested", season, "season", mapped)
	}
	eps, err := c.EpisodesCtx(ctx, seriesID, order, mapped, episode, "")
	if err != nil {
		if isIDNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	for i := range eps {
		// The absolute order numbers episodes across seasons.
		if eps[i].Number == episode && (eps[i].SeasonNumber == mapped || order == "absolute") {
			return &eps[i], nil
		}
	}
	return nil, nil
}
