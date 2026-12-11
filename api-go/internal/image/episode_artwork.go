package image

import (
	"log/slog"

	apperr "openposterdb/internal/errors"
	"openposterdb/internal/services"
)

// episodeArtwork walks the artwork order for an episode image. Only TMDB (the
// still), TheTVDB (the episode image) and Kitsu (the episode thumbnail, anime
// only) have them; Fanart.tv and MAL are skipped. When none has one, TMDB's
// show poster is the last resort (as before), if TMDB is on.
func (p ServeParams) episodeArtwork(resolved *services.ResolvedID, imageSize services.ImageSize) (artworkResult, error) {
	sources := p.Settings.ArtworkSources()
	if len(sources) == 0 {
		return artworkResult{}, errNoArtworkSource()
	}
	var lastErr error
	for _, src := range sources {
		var b []byte
		var err error
		switch src {
		case services.ArtworkTMDB:
			if resolved.Episode != nil && resolved.Episode.StillPath != nil && p.TMDB != nil {
				b, err = selectedTmdbArtworkCtx(p.Context, p.TMDB, p.CacheDir, p.ExternalCacheOnly, p.ImageStaleSecs, resolved, p.Kind, p.Settings, imageSize, false)
			}
		case services.ArtworkTVDB:
			b, err = p.tvdbEpisodeArtwork(resolved)
		case services.ArtworkKitsu:
			b, err = p.kitsuEpisodeArtwork(resolved)
		}
		if b != nil {
			return artworkResult{Bytes: b, Source: src, Degraded: lastErr != nil}, nil
		}
		lastErr = noteUpstreamFailure(lastErr, err)
	}
	if p.Settings.ArtworkEnabled(services.ArtworkTMDB) && p.TMDB != nil {
		b, err := defaultTmdbArtworkCtx(p.Context, p.TMDB, p.CacheDir, p.ExternalCacheOnly, p.ImageStaleSecs, resolved, p.Kind, imageSize)
		if b != nil {
			return artworkResult{Bytes: b, Source: services.ArtworkTMDB, Degraded: lastErr != nil}, nil
		}
		lastErr = noteUpstreamFailure(lastErr, err)
	}
	if lastErr != nil {
		return artworkResult{}, asAppError(lastErr)
	}
	slog.Warn("no artwork available", "kind", p.Kind, "id", p.IDType+"/"+p.IDValue)
	return artworkResult{}, apperr.NewIDNotFound("no episode artwork available for this title")
}

// tvdbEpisodeArtwork downloads TheTVDB's image of the episode: the one the
// resolver found, else the episode matched to the TMDB one
// (services.MatchTVDBEpisodeCtx). nil without a TheTVDB key or match.
func (p ServeParams) tvdbEpisodeArtwork(resolved *services.ResolvedID) ([]byte, error) {
	if p.TVDB == nil || resolved.Episode == nil {
		return nil, nil
	}
	url := resolved.Episode.TVDBImage
	if url == "" && resolved.Episode.InTMDB {
		ep, err := services.MatchTVDBEpisodeCtx(p.Context, p.TVDB, p.Mappings, resolved, p.Settings.SeasonsRenumbered)
		if err != nil {
			slog.Info("TVDB episode match failed", "id", p.IDType+"/"+p.IDValue, "error", err)
			return nil, err
		}
		if ep != nil {
			url = ep.ImageURL()
		}
	}
	if url == "" {
		return nil, nil
	}
	b, err := fetchDirectImageBytesCtx(p.Context, p.TVDB.HTTP, url)
	if err != nil {
		slog.Info("TVDB episode image download failed", "url", url, "error", err)
		return nil, err
	}
	return b, nil
}

// kitsuEpisodeArtwork downloads Kitsu's thumbnail of the episode, found
// through the anime list's season and episode offset. nil for non-anime.
func (p ServeParams) kitsuEpisodeArtwork(resolved *services.ResolvedID) ([]byte, error) {
	if p.Kitsu == nil || resolved.Episode == nil {
		return nil, nil
	}
	a, ok := services.AnimeEpisodeFor(p.Mappings, resolved.Episode)
	if !ok || a.Entry.Kitsu == 0 {
		return nil, nil
	}
	url, err := p.Kitsu.EpisodeThumbnailCtx(p.Context, a.Entry.Kitsu, a.Episode)
	if err != nil || url == "" {
		return nil, err
	}
	return p.downloadDirect(url)
}
