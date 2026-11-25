package image

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	apperr "openposterdb/internal/errors"
	"openposterdb/internal/services"
)

// artworkResult is the base artwork a render is made on.
type artworkResult struct {
	Bytes []byte
	// Textless: the poster counts as textless for the walk (a poster known to
	// be textless, or one not known to carry text: Kitsu/MAL).
	Textless bool
	// TitleLogoSafe: the poster is known to be textless, so the title logo may
	// go on it. Never true for an unknown Kitsu/MAL poster (the title could
	// appear twice).
	TitleLogoSafe bool
	// Source is the artwork source it came from: k, m, t, f or v.
	Source string
}

// fetchBaseArtwork downloads the artwork to render on; see fetchBaseArtworkEx.
func (p ServeParams) fetchBaseArtwork(resolved *services.ResolvedID, imageSize services.ImageSize) ([]byte, error) {
	r, err := p.fetchBaseArtworkEx(resolved, imageSize)
	return r.Bytes, err
}

// fetchBaseArtworkEx walks the settings' artwork source list (artwork_order)
// and returns the first image a source has, plus whether it is a textless
// poster (the title logo goes on those only) and which source it came from.
//
//   - Episodes always come from TMDB: no other source has episode stills.
//   - Kitsu and MAL carry posters and backdrops only, and only for anime. A
//     title requested by kitsu:/mal: id has their art directly; any other id
//     reaches them through the offline anime list.
//   - A source without a key (Fanart.tv, TheTVDB) is skipped.
//   - With Textless on and a poster asked for, every source is first asked for a
//     textless poster; only if none has one does the same walk run again for a
//     poster with text.
//   - TMDB's "any image" (the title's own poster_path / backdrop_path) is the
//     last step, after every other enabled source found nothing.
//
// A failed step falls through to the next one; only a failure of the last
// step is returned. (nil, false, nil) never happens: no artwork is a 404.
func (p ServeParams) fetchBaseArtworkEx(resolved *services.ResolvedID, imageSize services.ImageSize) (artworkResult, error) {
	if p.Kind == "episode" {
		b, err := fetchTmdbArtworkCtx(p.Context, p.TMDB, p.CacheDir, p.ExternalCacheOnly, p.ImageStaleSecs, resolved, p.Kind, p.Settings, imageSize)
		if err != nil {
			return artworkResult{}, err
		}
		if b == nil {
			slog.Warn("no artwork available", "kind", p.Kind, "id", p.IDType+"/"+p.IDValue)
			return artworkResult{}, apperr.NewIDNotFound("no episode artwork available for this title")
		}
		return artworkResult{Bytes: b, Source: services.ArtworkTMDB}, nil
	}

	target := p.artworkTarget(resolved)
	sources := p.Settings.ArtworkSources()
	passes := []bool{false}
	if p.Kind == "poster" && p.Settings.Textless {
		passes = []bool{true, false} // textless first, then with text
	}
	// lastErr is the last upstream failure (provider unreachable, 5xx, timeout):
	// when no source has artwork it is returned (502/504) instead of a 404, so
	// an outage isn't mistaken for "no artwork" and remembered as such.
	var lastErr error
	for _, textlessOnly := range passes {
		for _, src := range sources {
			b, verdict, err := p.artworkFromSource(src, resolved, target, imageSize, textlessOnly)
			if b != nil {
				safe := textlessOnly && src != services.ArtworkKitsu && src != services.ArtworkMAL
				if src == services.ArtworkKitsu || src == services.ArtworkMAL {
					// Not tagged: only a poster the text check found clean may
					// carry the title logo, and only when asked for.
					safe = verdict == services.TextVerdictClean && p.Settings.TitleLogoKitsuMAL
				}
				return artworkResult{Bytes: b, Textless: textlessOnly, TitleLogoSafe: safe, Source: src}, nil
			}
			lastErr = noteUpstreamFailure(lastErr, err)
		}
	}

	if p.Settings.ArtworkEnabled(services.ArtworkTMDB) && target.TMDbID != 0 {
		b, err := defaultTmdbArtworkCtx(p.Context, p.TMDB, p.CacheDir, p.ExternalCacheOnly, p.ImageStaleSecs, target, p.Kind, imageSize)
		if b != nil {
			return artworkResult{Bytes: b, Source: services.ArtworkTMDB}, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	// Last resort: a title that only Kitsu/MAL could resolve has no other
	// artwork, so its direct image is used even when that source is off.
	if resolved.SourceProvider != "" {
		b, err := p.directArtwork(resolved)
		if b != nil {
			source := services.ArtworkKitsu
			if resolved.SourceProvider == "mal" {
				source = services.ArtworkMAL
			}
			return artworkResult{Bytes: b, Source: source}, nil
		}
		lastErr = noteUpstreamFailure(lastErr, err)
	}
	if lastErr != nil {
		return artworkResult{}, asAppError(lastErr)
	}
	if resolved.SourceProvider != "" && target.TMDbID == 0 {
		slog.Warn("no artwork for kitsu/mal-resolved title", "kind", p.Kind, "id", p.IDType+"/"+p.IDValue)
		return artworkResult{}, apperr.NewIDNotFound(fmt.Sprintf("no %s artwork available for %s/%s: Kitsu / MAL don't carry %s artwork — use an imdb / tmdb / tvdb key instead", p.Kind, p.IDType, p.IDValue, p.Kind))
	}
	slog.Warn("no artwork available", "kind", p.Kind, "id", p.IDType+"/"+p.IDValue)
	return artworkResult{}, apperr.NewIDNotFound("no " + p.Kind + " artwork available for this title")
}

// artworkTarget is the title TMDB, Fanart.tv and TheTVDB are asked about. A
// title resolved only through Kitsu/MAL carries no TMDB id; the TMDB/IMDb
// equivalent it was cross-referenced to (RatingsTarget) stands in for it.
func (p ServeParams) artworkTarget(resolved *services.ResolvedID) *services.ResolvedID {
	if resolved.SourceProvider != "" && resolved.TMDbID == 0 && resolved.RatingsTarget != nil && resolved.RatingsTarget.TMDbID != 0 {
		return resolved.RatingsTarget
	}
	return resolved
}

// artworkFromSource asks one source for the request's artwork; nil when it has
// none, has no key, or the download failed (the error says why, when the source
// was asked and failed). textlessOnly restricts a poster to textless images.
//
// verdict is the text check's verdict for a Kitsu/MAL poster ("" for every
// other source, and when there is none yet).
func (p ServeParams) artworkFromSource(src string, resolved, target *services.ResolvedID, imageSize services.ImageSize, textlessOnly bool) (b []byte, verdict string, err error) {
	switch src {
	case services.ArtworkKitsu, services.ArtworkMAL:
		// Kitsu/MAL don't tag text: in the textless pass their poster is
		// "unknown" and takes part at its list position, unless the text check
		// found text on it.
		return p.animeArtwork(src, resolved, textlessOnly)
	case services.ArtworkTMDB:
		if target.TMDbID == 0 {
			return nil, "", nil
		}
		return selectedTmdbArtworkCtx(p.Context, p.TMDB, p.CacheDir, p.ExternalCacheOnly, p.ImageStaleSecs, target, p.Kind, p.Settings, imageSize, textlessOnly), "", nil
	case services.ArtworkFanart:
		if p.Fanart == nil {
			return nil, "", nil
		}
		b, err = fetchFanartArtworkCtx(p.Context, p.Fanart, p.TVDB, target, p.Kind, p.Settings, p.CacheDir, p.ExternalCacheOnly, textlessOnly)
		return b, "", err
	case services.ArtworkTVDB:
		b, err = p.tvdbArtwork(target, textlessOnly)
		return b, "", err
	}
	return nil, "", nil
}

// noteUpstreamFailure keeps err as the walk's last failure when it is an
// upstream one (unreachable, 5xx, timeout); a plain "not found" is not.
func noteUpstreamFailure(last, err error) error {
	if err != nil && apperr.UpstreamFailureStatus(err) != 0 {
		return err
	}
	return last
}

// asAppError wraps a non-AppError so the response maps it (502/504 for an
// upstream failure) instead of a bare 500.
func asAppError(err error) error {
	var ae *apperr.AppError
	if errors.As(err, &ae) {
		return err
	}
	return apperr.NewAPIError(err)
}

// originalLangFirst is the settings' language-order option, which applies to
// posters and logos.
func (p ServeParams) originalLangFirst() bool {
	return p.Settings.OriginalLangFirst && (p.Kind == "poster" || p.Kind == "logo")
}

// tvdbArtwork asks TheTVDB for the record's artwork (highest score in the
// request language, its Portuguese sibling, the original language, English).
// nil without a TVDB client or id, or when TVDB has none.
func (p ServeParams) tvdbArtwork(resolved *services.ResolvedID, textlessOnly bool) ([]byte, error) {
	if p.TVDB == nil || p.Kind == "episode" {
		return nil, nil
	}
	var tvdbID *uint64
	if resolved.MediaType == services.MediaTypeMovie {
		tvdbID = resolved.TVDBID
		if tvdbID == nil && resolved.IMDbID != nil {
			if id, err := p.TVDB.RemoteIDCtx(p.Context, *resolved.IMDbID, services.MediaTypeMovie); err == nil && id != 0 {
				tvdbID = &id
			}
		}
	} else {
		tvdbID = services.SeriesTVDBIDCtx(p.Context, resolved, p.TVDB)
	}
	if tvdbID == nil {
		return nil, nil
	}
	var rec *services.TVDBRecord
	var err error
	if resolved.MediaType == services.MediaTypeMovie {
		rec, err = p.TVDB.MovieCtx(p.Context, *tvdbID)
	} else {
		rec, err = p.TVDB.SeriesCtx(p.Context, *tvdbID)
	}
	if err != nil {
		slog.Info("TVDB artwork lookup failed", "kind", p.Kind, "tvdb_id", *tvdbID, "error", err)
		return nil, err
	}
	textlessOnly = textlessOnly && p.Kind == "poster"
	url := services.SelectTVDBArtworkOpts(rec, p.Kind, p.Settings.Lang, resolved.OriginalLanguage, textlessOnly, p.originalLangFirst(), textlessOnly)
	if url == "" {
		return nil, nil
	}
	b, err := fetchDirectImageBytesCtx(p.Context, p.TVDB.HTTP, url)
	if err != nil {
		slog.Info("TVDB artwork download failed", "kind", p.Kind, "url", url, "error", err)
		return nil, err
	}
	slog.Debug("artwork from TVDB", "kind", p.Kind, "id", p.IDType+"/"+p.IDValue, "tvdb_id", *tvdbID)
	return b, nil
}

// directArtwork downloads the Kitsu/AniList image the resolver attached to a
// kitsu:/mal:-resolved title.
func (p ServeParams) directArtwork(resolved *services.ResolvedID) ([]byte, error) {
	var directURL *string
	switch p.Kind {
	case "poster":
		directURL = resolved.DirectPosterURL
	case "backdrop":
		directURL = resolved.DirectCoverURL
	}
	if directURL == nil || *directURL == "" {
		return nil, nil
	}
	return p.downloadDirect(*directURL)
}

func (p ServeParams) downloadDirect(url string) ([]byte, error) {
	httpClient := http.DefaultClient
	if p.TMDB != nil && p.TMDB.HTTP != nil {
		httpClient = p.TMDB.HTTP
	}
	b, err := fetchDirectImageBytesCtx(p.Context, httpClient, url)
	if err != nil {
		slog.Warn("direct image fetch failed", "kind", p.Kind, "url", url, "error", err)
		return nil, err
	}
	return b, nil
}

// animeArtwork is the Kitsu ("k") or MAL ("m", images from AniList) step:
// posters and backdrops of anime only.
//
// A poster goes through the optional text check: a stored verdict "text" moves
// it out of the textless pass; without a verdict it counts as unknown, is taken
// and queued for the check.
func (p ServeParams) animeArtwork(src string, resolved *services.ResolvedID, textlessOnly bool) ([]byte, string, error) {
	if p.Kind != "poster" && p.Kind != "backdrop" {
		return nil, "", nil
	}
	url, err := p.animeArtworkURL(src, resolved)
	if url == "" {
		return nil, "", err
	}
	checker := services.ActiveTextChecker()
	if p.Kind != "poster" || checker == nil {
		b, err := p.downloadDirect(url)
		return b, "", err
	}
	verdict, known := checker.Verdict(p.Context, url)
	if known && verdict == services.TextVerdictText && textlessOnly {
		return nil, verdict, nil
	}
	b, err := p.downloadDirect(url)
	if b != nil && !known {
		checker.Enqueue(services.TextJob{URL: url, Bytes: b, Langs: p.textCheckLangs(resolved), Titles: p.textCheckTitles(resolved), TitleKey: resolved.TitleKey})
	}
	return b, verdict, err
}

// textCheckLangs are the languages the text check reads: the key's poster
// language, English and the title's original language.
func (p ServeParams) textCheckLangs(resolved *services.ResolvedID) []string {
	langs := []string{p.Settings.Lang, "en"}
	if resolved.OriginalLanguage != "" {
		langs = append(langs, resolved.OriginalLanguage)
	}
	return langs
}

// textCheckTitles are the title variants to look for on a poster: the display
// name, AniList's titles (english, romaji, native, synonyms) and Kitsu's
// canonical title.
func (p ServeParams) textCheckTitles(resolved *services.ResolvedID) []string {
	var titles []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			titles = append(titles, s)
		}
	}
	add(derefStr(resolved.Title))
	if resolved.RatingsTarget != nil {
		add(derefStr(resolved.RatingsTarget.Title))
	}
	if id := p.malIDFor(resolved); id != 0 && p.AniList != nil {
		if m, err := p.AniList.MediaByMALCtx(p.Context, id); err == nil && m != nil {
			add(m.TitleEnglish)
			add(m.TitleRomaji)
			add(m.TitleNative)
			for _, s := range m.Synonyms {
				add(s)
			}
		}
	}
	if id := p.kitsuIDFor(resolved); id != 0 && p.Kitsu != nil {
		if a, _, err := p.Kitsu.GetAnimeCtx(p.Context, strconv.FormatUint(id, 10)); err == nil && a != nil {
			add(a.CanonicalTitle)
		}
	}
	return titles
}

// animeArtworkURL returns the image URL Kitsu or MAL has for the title: the
// resolver's own direct URL when the title was requested by that provider's id,
// otherwise a lookup through the ids the offline anime list links to the
// title (its IMDb id, or the other provider's id). "" when there is none; the
// error says why when the provider was asked and failed.
func (p ServeParams) animeArtworkURL(src string, resolved *services.ResolvedID) (string, error) {
	pick := func(poster, cover *string) string {
		if p.Kind == "backdrop" {
			return derefStr(cover)
		}
		return derefStr(poster)
	}
	switch src {
	case services.ArtworkKitsu:
		if resolved.SourceProvider == "kitsu" {
			if u := pick(resolved.DirectPosterURL, resolved.DirectCoverURL); u != "" {
				return u, nil
			}
		}
		if p.Kitsu == nil {
			return "", nil
		}
		id := p.kitsuIDFor(resolved)
		if id == 0 {
			return "", nil
		}
		anime, _, err := p.Kitsu.GetAnimeCtx(p.Context, strconv.FormatUint(id, 10))
		if err != nil || anime == nil {
			slog.Info("kitsu artwork lookup failed", "id", p.IDType+"/"+p.IDValue, "kitsu_id", id, "error", err)
			return "", err
		}
		return pick(anime.PosterImageOriginal, anime.CoverImageOriginal), nil
	case services.ArtworkMAL:
		if resolved.SourceProvider == "mal" {
			if u := pick(resolved.DirectPosterURL, resolved.DirectCoverURL); u != "" {
				return u, nil
			}
		}
		if p.AniList == nil {
			return "", nil
		}
		id := p.malIDFor(resolved)
		if id == 0 {
			return "", nil
		}
		media, err := p.AniList.MediaByMALCtx(p.Context, id)
		if err != nil || media == nil {
			slog.Info("mal artwork lookup failed", "id", p.IDType+"/"+p.IDValue, "mal_id", id, "error", err)
			return "", err
		}
		return pick(media.CoverImageExtra, media.BannerImage), nil
	}
	return "", nil
}

// animeIMDbID is the IMDb id the anime list is searched by.
func animeIMDbID(resolved *services.ResolvedID) string {
	if resolved.IMDbID != nil && *resolved.IMDbID != "" {
		return *resolved.IMDbID
	}
	if resolved.RatingsTarget != nil && resolved.RatingsTarget.IMDbID != nil {
		return *resolved.RatingsTarget.IMDbID
	}
	return ""
}

func (p ServeParams) kitsuIDFor(resolved *services.ResolvedID) uint64 {
	if resolved.KitsuID != nil {
		return *resolved.KitsuID
	}
	if resolved.MALID != nil {
		if id := kitsuForMAL(p.Context, p.Mappings, p.Kitsu, *resolved.MALID); id != nil {
			return *id
		}
	}
	if imdb := animeIMDbID(resolved); imdb != "" {
		if a, ok := p.Mappings.AnimeByIMDb(imdb); ok {
			return a.Kitsu
		}
	}
	return 0
}

func (p ServeParams) malIDFor(resolved *services.ResolvedID) uint64 {
	if resolved.MALID != nil {
		return *resolved.MALID
	}
	if resolved.KitsuID != nil {
		if a, ok := p.Mappings.AnimeByKitsu(*resolved.KitsuID); ok && a.MAL != 0 {
			return a.MAL
		}
	}
	if imdb := animeIMDbID(resolved); imdb != "" {
		if a, ok := p.Mappings.AnimeByIMDb(imdb); ok {
			return a.MAL
		}
	}
	return 0
}

// fetchTitleLogo downloads the title's logo for the overlay on a textless
// poster: the logo walk of the same source and language order. nil when there
// is none (the poster then stays without a title).
func (p ServeParams) fetchTitleLogo(resolved *services.ResolvedID, imageSize services.ImageSize) []byte {
	lp := p
	lp.Kind = "logo"
	r, err := lp.fetchBaseArtworkEx(resolved, imageSize)
	if err != nil {
		slog.Debug("title logo not available", "id", p.IDType+"/"+p.IDValue, "error", err)
		return nil
	}
	return r.Bytes
}
