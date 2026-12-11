package services

import (
	"context"
	"fmt"
	"log/slog"
	neturl "net/url"
	"strconv"
	"strings"

	apperr "openposterdb/internal/errors"
)

// episodeShow is the show an episode id names, with the ids learned so far.
type episodeShow struct {
	ctx     context.Context
	clients IDClients
	idType  IDType
	raw     string // the show id as written in the episode id

	tmdb, tvdb uint64
	imdb       string

	triedTMDB, triedTVDB bool
	tmdbErr, tvdbErr     error // upstream failures while looking the show up
}

func newEpisodeShow(ctx context.Context, idType IDType, raw string, clients IDClients) *episodeShow {
	s := &episodeShow{ctx: ctx, clients: clients, idType: idType, raw: raw}
	switch idType {
	case IDTypeIMDB:
		s.imdb = raw
	case IDTypeTMDB:
		s.tmdb, _ = strconv.ParseUint(raw, 10, 64)
		s.triedTMDB = true
	case IDTypeTVDB:
		s.tvdb, _ = strconv.ParseUint(raw, 10, 64)
		s.triedTVDB = true
	}
	if m, ok := clients.Mappings.Lookup(MediaTypeTV, idType, raw); ok {
		if s.tmdb == 0 {
			s.tmdb = m.TMDB
		}
		if s.tvdb == 0 {
			s.tvdb = m.TVDB
		}
		if s.imdb == "" {
			s.imdb = m.IMDb
		}
	}
	return s
}

// tmdbID is the show's TMDB id (0 unknown), looked up on TMDB once.
func (s *episodeShow) tmdbID() uint64 {
	if s.tmdb != 0 || s.triedTMDB || s.clients.TMDB == nil {
		return s.tmdb
	}
	s.triedTMDB = true
	source, value := "", ""
	switch {
	case s.imdb != "":
		source, value = "imdb_id", s.imdb
	case s.tvdb != 0:
		source, value = "tvdb_id", strconv.FormatUint(s.tvdb, 10)
	default:
		return 0
	}
	var result findResult
	if err := s.clients.TMDB.GetCtx(s.ctx, "/find/"+neturl.PathEscape(value), map[string]string{"external_source": source}, &result); err != nil {
		if !isIDNotFound(err) {
			s.tmdbErr = err
		}
		return 0
	}
	if len(result.TVResults) > 0 {
		s.tmdb = result.TVResults[0].ID
	}
	return s.tmdb
}

// tvdbID is the show's TheTVDB id (0 unknown), looked up once: through TMDB's
// external ids, else TheTVDB's IMDb search.
func (s *episodeShow) tvdbID() uint64 {
	if s.tvdb != 0 || s.triedTVDB {
		return s.tvdb
	}
	s.triedTVDB = true
	if id := s.tmdbID(); id != 0 && s.clients.TMDB != nil {
		if d, err := getTVDetailsCtx(s.ctx, s.clients.TMDB, id); err == nil {
			if t := d.tvdbID(); t != nil {
				s.tvdb = *t
			}
			if s.imdb == "" {
				if i := d.imdbID(); i != nil {
					s.imdb = *i
				}
			}
		} else if !isIDNotFound(err) {
			s.tmdbErr = err
		}
	}
	if s.tvdb == 0 && s.imdb != "" && s.clients.TVDB != nil {
		id, err := s.clients.TVDB.RemoteIDCtx(s.ctx, s.imdb, MediaTypeTV)
		if err != nil {
			s.tvdbErr = err
		}
		s.tvdb = id
	}
	return s.tvdb
}

// resolveEpisodeCtx resolves "episode-<show>-S<s>E<e>" for an IMDb, TMDB or
// TheTVDB show id. The numbers are counted as clients.EpisodeNumbering says;
// an episode that source doesn't have is looked up in the other one by the
// same numbers (TMDB lacks some TheTVDB seasons and the reverse). A source
// failure (not a "not found") ends the lookup with that error, so a fallback
// never stands in for an episode the configured source might have.
func resolveEpisodeCtx(ctx context.Context, idType IDType, rest, fullID string, clients IDClients) (*ResolvedID, error) {
	showRaw, season, episode := parseEpisodeExternal(rest, fullID)
	if showRaw == "" {
		return nil, apperr.NewInvalidIDType(fullID)
	}
	if idType != IDTypeIMDB {
		if _, err := strconv.ParseUint(showRaw, 10, 64); err != nil {
			return nil, apperr.NewInvalidIDType(fullID)
		}
	}
	show := newEpisodeShow(ctx, idType, showRaw, clients)
	order, tvdbFirst := TVDBEpisodeOrder(clients.EpisodeNumbering)
	if !tvdbFirst {
		order = "default"
	}

	viaTMDB := func() (*ResolvedID, error) {
		if clients.TMDB == nil {
			return nil, nil
		}
		id := show.tmdbID()
		if id == 0 {
			return nil, show.tmdbErr
		}
		r, err := resolveEpisodeDetailsCtx(ctx, clients.TMDB, id, season, episode, nil, nil)
		if err != nil {
			if isIDNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		show.fillEpisode(r)
		return r, nil
	}
	viaTVDB := func() (*ResolvedID, error) {
		if clients.TVDB == nil {
			return nil, nil
		}
		id := show.tvdbID()
		if id == 0 {
			return nil, show.tvdbErr
		}
		ep, err := clients.TVDB.TVDBEpisodeCtx(ctx, id, order, season, episode, clients.SeasonsRenumbered)
		if err != nil {
			if isIDNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		if ep == nil {
			return nil, nil
		}
		return show.fromTVDBEpisode(ep, season, episode)
	}

	steps := []func() (*ResolvedID, error){viaTMDB, viaTVDB}
	if tvdbFirst {
		steps = []func() (*ResolvedID, error){viaTVDB, viaTMDB}
	}
	for _, step := range steps {
		r, err := step()
		if err != nil {
			return nil, err
		}
		if r != nil {
			return r, nil
		}
	}
	return nil, apperr.NewIDNotFound(fmt.Sprintf("%s (no such episode on TMDB or TheTVDB)", fullID))
}

// fillEpisode adds the show ids known so far to a TMDB-resolved episode.
func (s *episodeShow) fillEpisode(r *ResolvedID) {
	if r.Episode == nil {
		return
	}
	r.Episode.ShowTVDBID = s.tvdb
	r.Episode.ShowIMDbID = s.imdb
}

// fromTVDBEpisode builds the result of an episode TheTVDB has, matched to
// TMDB's copy when there is one (its still, ids and numbers for ratings).
func (s *episodeShow) fromTVDBEpisode(ep *TVDBEpisode, reqSeason, reqEpisode uint32) (*ResolvedID, error) {
	info := &EpisodeInfo{
		SeasonNumber:  reqSeason,
		EpisodeNumber: reqEpisode,
		ShowTVDBID:    s.tvdb,
		ShowIMDbID:    s.imdb,
		TVDBEpisodeID: ep.ID,
		TVDBSeason:    ep.SeasonNumber,
		TVDBEpisode:   ep.Number,
		TVDBImage:     ep.ImageURL(),
	}
	epID := ep.ID
	r := &ResolvedID{
		TVDBID:    &epID,
		MediaType: MediaTypeEpisode,
		Title:     nonEmptyPtr(strings.TrimSpace(ep.Name)),
		Episode:   info,
	}
	if ep.Aired != "" {
		aired := ep.Aired
		r.ReleaseDate = &aired
	}
	if tm, err := s.matchTMDB(ep, reqSeason, reqEpisode); err != nil {
		return nil, err
	} else if tm != nil && tm.Episode != nil {
		info.InTMDB = true
		info.ShowTMDbID = tm.Episode.ShowTMDbID
		info.SeasonNumber = tm.Episode.SeasonNumber
		info.EpisodeNumber = tm.Episode.EpisodeNumber
		info.StillPath = tm.Episode.StillPath
		r.TMDbID = tm.TMDbID
		r.IMDbID = tm.IMDbID
		r.PosterPath = tm.PosterPath
		if r.ReleaseDate == nil {
			r.ReleaseDate = tm.ReleaseDate
		}
		if r.Title == nil {
			r.Title = tm.Title
		}
	} else {
		info.ShowTMDbID = s.tmdb
	}
	return r, nil
}

// matchTMDB finds TMDB's copy of a TheTVDB episode: the anime list's season
// and offsets, then the same numbers (TheTVDB's, then the requested ones).
// A candidate counts only when its air date doesn't contradict TheTVDB's.
// nil when TMDB has none.
func (s *episodeShow) matchTMDB(ep *TVDBEpisode, reqSeason, reqEpisode uint32) (*ResolvedID, error) {
	tmdbClient := s.clients.TMDB
	if tmdbClient == nil {
		return nil, nil
	}
	show := s.tmdbID()
	if show == 0 {
		return nil, nil
	}
	type cand struct{ season, episode uint32 }
	var cands []cand
	if a, ok := s.clients.Mappings.AnimeEpisodeByTVDB(s.tvdb, ep.SeasonNumber, ep.Number); ok && a.Entry.HasTMDBSeason && a.Entry.TMDB == show {
		cands = append(cands, cand{a.Entry.TMDBSeason, a.Episode + a.Entry.TMDBOffset})
	}
	cands = append(cands, cand{ep.SeasonNumber, ep.Number}, cand{reqSeason, reqEpisode})
	seen := map[cand]bool{}
	for _, c := range cands {
		if seen[c] || c.episode == 0 {
			continue
		}
		seen[c] = true
		r, err := resolveEpisodeDetailsCtx(s.ctx, tmdbClient, show, c.season, c.episode, nil, nil)
		if err != nil {
			if isIDNotFound(err) {
				continue
			}
			return nil, err
		}
		if ep.Aired != "" && r.ReleaseDate != nil && *r.ReleaseDate != "" && *r.ReleaseDate != ep.Aired {
			continue
		}
		return r, nil
	}
	return nil, nil
}

// MatchTVDBEpisodeCtx finds TheTVDB's copy of an episode resolved through
// TMDB, in this order: TMDB's link to it, the air date (unique, or the one
// with the same name), the anime list's season and offsets, the same numbers
// in the aired order (when the air dates don't contradict). nil when there is
// no match: a guess is worse than no image.
func MatchTVDBEpisodeCtx(ctx context.Context, tvdb *TVDBClient, m *IDMappings, r *ResolvedID, renumbered bool) (*TVDBEpisode, error) {
	ep := r.Episode
	if tvdb == nil || ep == nil {
		return nil, nil
	}
	if ep.TVDBEpisodeID != 0 {
		e, err := tvdb.EpisodeCtx(ctx, ep.TVDBEpisodeID)
		if err == nil {
			return e, nil
		}
		if !isIDNotFound(err) {
			return nil, err
		}
	}
	show := ep.ShowTVDBID
	if show == 0 {
		if mp, ok := m.Lookup(MediaTypeTV, IDTypeTMDB, strconv.FormatUint(ep.ShowTMDbID, 10)); ok {
			show = mp.TVDB
		}
	}
	if show == 0 && ep.ShowIMDbID != "" {
		id, err := tvdb.RemoteIDCtx(ctx, ep.ShowIMDbID, MediaTypeTV)
		if err != nil {
			return nil, err
		}
		show = id
	}
	if show == 0 {
		return nil, nil
	}
	airDate := ""
	if r.ReleaseDate != nil {
		airDate = *r.ReleaseDate
	}
	if airDate != "" {
		eps, err := tvdb.EpisodesCtx(ctx, show, "default", 0, 0, airDate)
		if err != nil && !isIDNotFound(err) {
			return nil, err
		}
		var sameDay []TVDBEpisode
		for _, e := range eps {
			if e.Aired == airDate {
				sameDay = append(sameDay, e)
			}
		}
		switch {
		case len(sameDay) == 1:
			return &sameDay[0], nil
		case len(sameDay) > 1:
			name := ""
			if r.Title != nil {
				name = strings.ToLower(strings.TrimSpace(*r.Title))
			}
			for i := range sameDay {
				if name != "" && strings.ToLower(strings.TrimSpace(sameDay[i].Name)) == name {
					return &sameDay[i], nil
				}
			}
			slog.Info("tvdb episode match: several episodes on one air date, none by name", "tvdb_id", show, "air_date", airDate)
			return nil, nil
		}
	}
	if a, ok := m.AnimeEpisodeByTMDB(ep.ShowTMDbID, ep.SeasonNumber, ep.EpisodeNumber); ok && a.Entry.HasTVDBSeason && a.Entry.TVDB == show {
		e, err := tvdb.TVDBEpisodeCtx(ctx, show, "default", a.Entry.TVDBSeason, a.Episode+a.Entry.TVDBOffset, false)
		if err != nil && !isIDNotFound(err) {
			return nil, err
		}
		if e != nil {
			return e, nil
		}
	}
	e, err := tvdb.TVDBEpisodeCtx(ctx, show, "default", ep.SeasonNumber, ep.EpisodeNumber, renumbered)
	if err != nil {
		if isIDNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if e != nil && airDate != "" && e.Aired != "" && e.Aired != airDate {
		return nil, nil
	}
	return e, nil
}

// AnimeEpisodeFor is the anime-list entry and episode number of an episode,
// from its TheTVDB numbers when known, else its TMDB ones.
func AnimeEpisodeFor(m *IDMappings, ep *EpisodeInfo) (AnimeEpisode, bool) {
	if ep == nil {
		return AnimeEpisode{}, false
	}
	if ep.ShowTVDBID != 0 && ep.TVDBEpisode != 0 {
		if a, ok := m.AnimeEpisodeByTVDB(ep.ShowTVDBID, ep.TVDBSeason, ep.TVDBEpisode); ok {
			return a, true
		}
	}
	if ep.InTMDB && ep.ShowTMDbID != 0 {
		return m.AnimeEpisodeByTMDB(ep.ShowTMDbID, ep.SeasonNumber, ep.EpisodeNumber)
	}
	return AnimeEpisode{}, false
}
