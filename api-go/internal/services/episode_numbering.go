package services

import (
	"sort"
	"strings"
)

// Episode numbering (RenderSettings.EpisodeNumbering): how the season and
// episode numbers in an episode id are counted. "tmdb" (the default) reads
// them as TMDB's; "tvdb-<order>" as TheTVDB's in that season order.
const (
	EpisodeNumberingTMDB = "tmdb"
	episodeNumberingTVDB = "tvdb-"
)

// TVDBEpisodeOrders are the TheTVDB season orders an episode id can be
// counted in ("default" is the show's aired order). altdvd / alttwo are left
// out: TheTVDB's episodes endpoint lists no episodes for them.
var TVDBEpisodeOrders = []string{"default", "official", "dvd", "absolute", "alternate", "regional"}

// ParseEpisodeNumbering maps anything unknown (and "") to the default, tmdb.
func ParseEpisodeNumbering(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if order, ok := strings.CutPrefix(s, episodeNumberingTVDB); ok {
		for _, o := range TVDBEpisodeOrders {
			if o == order {
				return s
			}
		}
	}
	return EpisodeNumberingTMDB
}

// TVDBEpisodeOrder is the TheTVDB order a numbering names; ok false for tmdb.
func TVDBEpisodeOrder(numbering string) (order string, ok bool) {
	n := ParseEpisodeNumbering(numbering)
	order, ok = strings.CutPrefix(n, episodeNumberingTVDB)
	return order, ok
}

// TVDBAiredOrder reports whether a TheTVDB order counts as aired (TheTVDB's
// "default" order is its "official" season type).
func TVDBAiredOrder(order string) bool {
	return order == "" || order == "default" || order == "official"
}

// EpisodeNumberingCacheSuffix is the rendered-image cache token of the two
// episode numbering settings; the defaults add nothing, so existing keys stay.
func EpisodeNumberingCacheSuffix(s *RenderSettings, kind string) string {
	if kind != "episode" {
		return ""
	}
	out := ""
	n := ParseEpisodeNumbering(s.EpisodeNumbering)
	if n != EpisodeNumberingTMDB {
		out += ".en" + n
		if s.SeasonsRenumbered {
			out += ".esr"
		}
	}
	return out
}

// episodeIDCacheSuffix keys an episode id's resolution by the numbering it
// was resolved under: the same id names another episode under another one.
// Joined with '@', which a title purge (MemCache.DeleteTitle) also removes.
func episodeIDCacheSuffix(idValue string, clients IDClients) string {
	if !strings.HasPrefix(idValue, "episode-") {
		return ""
	}
	out := ""
	if n := ParseEpisodeNumbering(clients.EpisodeNumbering); n != EpisodeNumberingTMDB {
		out += "@" + n
		if clients.SeasonsRenumbered {
			out += "@r"
		}
	}
	return out
}

// IDCacheKey is the ID-cache key an id is resolved under (ResolveIDCachedCtx).
func IDCacheKey(idType, idValue string, clients IDClients) string {
	return idType + "/" + idValue + episodeIDCacheSuffix(idValue, clients)
}

// yearSeasonMin: a TheTVDB season number from here on names a year.
const yearSeasonMin = 1900

// MapTVDBSeason turns a requested season number into the TheTVDB season it
// names, given the show's season numbers in the order asked for. Specials
// (0) are never renumbered.
//
//   - renumbered off: a season with exactly that number, else the season at
//     that position (season 2 = the second non-special season).
//   - renumbered on: when any season is a year (≥ 1900), always the season at
//     that position; otherwise the number as it is.
//
// ok false when neither exists. gapCase reports a mixed show (years and plain
// numbers) where the literal season was taken although the position names
// another one: the one case the two readings disagree on.
func MapTVDBSeason(seasons []uint32, requested uint32, renumbered bool) (season uint32, ok, gapCase bool) {
	if requested == 0 {
		return 0, true, false
	}
	var regular []uint32
	seen := map[uint32]bool{}
	hasYear := false
	for _, n := range seasons {
		if n == 0 || seen[n] {
			continue
		}
		seen[n] = true
		regular = append(regular, n)
		if n >= yearSeasonMin {
			hasYear = true
		}
	}
	sort.Slice(regular, func(i, j int) bool { return regular[i] < regular[j] })
	byPosition := func() (uint32, bool) {
		if int(requested) <= len(regular) {
			return regular[requested-1], true
		}
		return 0, false
	}
	if renumbered && hasYear {
		s, ok := byPosition()
		return s, ok, false
	}
	if seen[requested] {
		pos, posOK := byPosition()
		return requested, true, hasYear && posOK && pos != requested
	}
	if len(seasons) == 0 {
		// Season list unknown: ask for the number as it is.
		return requested, true, false
	}
	s, ok := byPosition()
	return s, ok, false
}

// EffectiveEpisodeNumbering is the numbering a request is resolved under:
// TheTVDB numbering needs a TheTVDB key (without one, TMDB's), and "seasons
// are renumbered" describes TheTVDB's seasons, so it counts only under
// TheTVDB numbering.
func EffectiveEpisodeNumbering(numbering string, renumbered, tvdbKey bool) (string, bool) {
	n := ParseEpisodeNumbering(numbering)
	if !tvdbKey {
		n = EpisodeNumberingTMDB
	}
	return n, renumbered && n != EpisodeNumberingTMDB
}
