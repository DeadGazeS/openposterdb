package image

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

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
	// Degraded: a source failed (unreachable, 5xx, timeout) during the walk
	// before Source was found: one ranked above it, or one that failed in an
	// earlier round (textless pass, language round) and might have had a
	// better image there.
	Degraded bool
}

// fetchBaseArtwork downloads the artwork to render on; see fetchBaseArtworkEx.
func (p ServeParams) fetchBaseArtwork(resolved *services.ResolvedID, imageSize services.ImageSize) ([]byte, error) {
	r, err := p.fetchBaseArtworkEx(resolved, imageSize)
	return r.Bytes, err
}

// artworkKind is the kind whose artwork a kind is fetched as: a landscape is a
// backdrop (its language rounds aside), every other kind its own.
func artworkKind(kind string) string {
	if kind == "landscape" {
		return "backdrop"
	}
	return kind
}

// fetchBaseArtworkEx walks the settings' artwork source list (artwork_order)
// and returns the first image a source has, plus whether it is a textless
// poster (the title logo goes on those only) and which source it came from.
//
//   - Episodes walk the order too, with the sources that have episode images
//     (TMDB, TheTVDB, Kitsu): see episodeArtwork.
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
		return p.episodeArtwork(resolved, imageSize)
	}

	target := p.artworkTarget(resolved)
	sources := p.Settings.ArtworkSources()
	if len(sources) == 0 {
		// Every source switched off (artwork_order "none"): nothing is asked.
		return artworkResult{}, errNoArtworkSource()
	}
	passes := []bool{false}
	if p.Kind == "poster" && p.Settings.Textless {
		passes = []bool{true, false} // textless first, then with text
	}
	// lastErr is the last upstream failure (provider unreachable, 5xx, timeout):
	// when no source has artwork it is returned (502/504) instead of a 404, so
	// an outage isn't mistaken for "no artwork" and remembered as such.
	var lastErr error
	// down: sources whose provider failed (unreachable, 5xx, timeout) during
	// this walk. Their answers aren't cached, so asking again in the next
	// round or pass would only wait for the same failure up to five times.
	down := map[string]bool{}
	ask := func(q ServeParams, src string, textlessOnly bool) ([]byte, string) {
		if down[src] {
			return nil, ""
		}
		b, verdict, err := q.artworkFromSource(src, resolved, target, imageSize, textlessOnly)
		if b == nil && err != nil && apperr.UpstreamFailureStatus(err) != 0 {
			down[src] = true
			lastErr = err
		}
		return b, verdict
	}
	// After the textless pass: one round per language across all sources, then
	// a last round with each source's own fallbacks (untagged, any poster).
	rounds := p.languageRounds(resolved)
	for _, textlessOnly := range passes {
		if !textlessOnly {
			for _, code := range rounds {
				rp := p.withLangRound(code)
				for i, src := range sources {
					if !p.answersInLangRound(sources, i) {
						continue
					}
					if b, _ := ask(rp, src, false); b != nil {
						return artworkResult{Bytes: b, Source: src, Degraded: len(down) > 0}, nil
					}
				}
			}
		}
		for _, src := range sources {
			b, verdict := ask(p, src, textlessOnly)
			if b != nil {
				safe := textlessOnly && src != services.ArtworkKitsu && src != services.ArtworkMAL
				if src == services.ArtworkKitsu || src == services.ArtworkMAL {
					// Not tagged: only a poster the text check found clean may
					// carry the title logo, and only when asked for.
					safe = verdict == services.TextVerdictClean && p.Settings.TitleLogoKitsuMAL
				}
				return artworkResult{Bytes: b, Textless: textlessOnly, TitleLogoSafe: safe, Source: src, Degraded: len(down) > 0}, nil
			}
		}
	}

	if p.Settings.ArtworkEnabled(services.ArtworkTMDB) && target.TMDbID != 0 {
		b, err := defaultTmdbArtworkCtx(p.Context, p.TMDB, p.CacheDir, p.ExternalCacheOnly, p.ImageStaleSecs, target, p.Kind, imageSize)
		if b != nil {
			return artworkResult{Bytes: b, Source: services.ArtworkTMDB, Degraded: len(down) > 0}, nil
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

// languageRounds are the language tags the walk asks every source for, one
// round each: the requested language, then the title's original language and
// English (original first when the setting says so). Posters, logos, and
// landscapes (a backdrop with the title as text) have languages; other kinds
// go straight to the last round.
func (p ServeParams) languageRounds(resolved *services.ResolvedID) []string {
	if p.Kind != "poster" && p.Kind != "logo" && p.Kind != "landscape" {
		return nil
	}
	var rounds []string
	seen := map[string]bool{}
	add := func(code string) {
		base := services.LangBase(code)
		if base == "" || seen[base] {
			return
		}
		seen[base] = true
		rounds = append(rounds, code)
	}
	add(p.Settings.Lang)
	if p.Settings.OriginalLangFirst {
		add(originalLanguage(resolved))
		add("en")
	} else {
		add("en")
		add(originalLanguage(resolved))
	}
	return rounds
}

// answersInLangRound reports whether sources[i] is asked in the language
// rounds. Kitsu/MAL have no language tag, so the KitsuMALRound setting decides:
// by default only while no TMDB/Fanart.tv/TheTVDB is ranked above them. A
// landscape wants a backdrop with text in the round's language, which an
// untagged Kitsu/MAL cover can't promise: they answer in its last round only.
func (p ServeParams) answersInLangRound(sources []string, i int) bool {
	if sources[i] != services.ArtworkKitsu && sources[i] != services.ArtworkMAL {
		return true
	}
	if p.Kind == "landscape" {
		return false
	}
	switch services.ParseKitsuMALRound(p.Settings.KitsuMALRound) {
	case services.KitsuMALAll:
		return true
	case services.KitsuMALLast:
		return false
	}
	for _, s := range sources[:i] {
		if s != services.ArtworkKitsu && s != services.ArtworkMAL {
			return false
		}
	}
	return true
}

// originalLanguage is the title's original language. A title resolved only
// through Kitsu/MAL has none of its own; the TMDB/IMDb equivalent it was
// cross-referenced to (RatingsTarget) knows it, so every id form of a title
// gets the same language rounds.
func originalLanguage(resolved *services.ResolvedID) string {
	if resolved.OriginalLanguage == "" && resolved.RatingsTarget != nil {
		return resolved.RatingsTarget.OriginalLanguage
	}
	return resolved.OriginalLanguage
}

// withLangRound is p asking its sources for one language only.
func (p ServeParams) withLangRound(code string) ServeParams {
	s := *p.Settings
	s.LangRound = code
	p.Settings = &s
	return p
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
		// No language tag: which language rounds they join is the
		// KitsuMALRound setting (answersInLangRound); they always answer in
		// the last round.
		// Kitsu/MAL don't tag text: in the textless pass their poster is
		// "unknown" and takes part at its list position, unless the text check
		// found text on it.
		return p.animeArtwork(src, resolved, textlessOnly)
	case services.ArtworkTMDB:
		if target.TMDbID == 0 {
			return nil, "", nil
		}
		b, err = selectedTmdbArtworkCtx(p.Context, p.TMDB, p.CacheDir, p.ExternalCacheOnly, p.ImageStaleSecs, target, p.Kind, p.Settings, imageSize, textlessOnly)
		return b, "", err
	case services.ArtworkFanart:
		if p.Fanart == nil {
			return nil, "", nil
		}
		b, err = fetchFanartArtworkCtx(p.Context, p.Fanart, p.TVDB, target, p.Kind, p.Settings, p.CacheDir, p.ExternalCacheOnly, textlessOnly)
		return b, "", err
	case services.ArtworkTVDB:
		b, err = p.tvdbArtwork(resolved, target, textlessOnly)
		return b, "", err
	}
	return nil, "", nil
}

// errNoArtworkSource is the answer when every artwork source is off: a 422
// (the request's settings can't give artwork), shown on the error image and
// not remembered as "no artwork for this title".
func errNoArtworkSource() error {
	return &apperr.AppError{Status: http.StatusUnprocessableEntity, Message: "no artwork source is on"}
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

// originalLangFirst is the settings' language-order option within a source's
// last-round fallback, which applies to posters and logos. A landscape's last
// round is the backdrop's (untagged first) and stays so; its language rounds
// follow the option (languageRounds).
func (p ServeParams) originalLangFirst() bool {
	return p.Settings.OriginalLangFirst && (p.Kind == "poster" || p.Kind == "logo")
}

// tvdbArtwork asks TheTVDB for the record's artwork (highest score in the
// request language, its Portuguese sibling, the original language, English).
// nil without a TVDB client or id, or when TVDB has none.
//
// In the textless pass a poster (one without a language tag) goes through the
// optional text check: a stored verdict "text" moves it out of the pass;
// without a verdict it is taken (the tag is trusted, as before) and queued.
// Other verdicts change nothing. resolved is the requested title (its title
// key and names), target the one TheTVDB is asked about.
func (p ServeParams) tvdbArtwork(requested, resolved *services.ResolvedID, textlessOnly bool) ([]byte, error) {
	if p.TVDB == nil || p.Kind == "episode" {
		return nil, nil
	}
	var tvdbID *uint64
	if resolved.MediaType == services.MediaTypeMovie {
		tvdbID = resolved.TVDBID
		if tvdbID == nil && resolved.IMDbID != nil {
			id, err := p.TVDB.RemoteIDCtx(p.Context, *resolved.IMDbID, services.MediaTypeMovie)
			if err != nil {
				return nil, err // an outage: the walk skips TheTVDB from here on
			}
			if id != 0 {
				tvdbID = &id
			}
		}
	} else {
		var err error
		if tvdbID, err = services.SeriesTVDBIDCtx(p.Context, resolved, p.TVDB); err != nil {
			return nil, err
		}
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
	var url string
	if p.Settings.LangRound != "" {
		url = services.SelectTVDBArtworkInLang(rec, artworkKind(p.Kind), p.Settings.LangRound)
	} else {
		url = services.SelectTVDBArtworkOpts(rec, artworkKind(p.Kind), p.Settings.Lang, resolved.OriginalLanguage, textlessOnly, p.originalLangFirst(), textlessOnly)
	}
	if url == "" {
		return nil, nil
	}
	checker := services.ActiveTextChecker()
	if !textlessOnly || checker == nil {
		checker = nil
	}
	profile := p.textCheckProfile(requested)
	verdict, known := "", false
	if checker != nil {
		verdict, known = checker.VerdictFor(p.Context, url, profile)
		if known && verdict == services.TextVerdictText {
			slog.Debug("TVDB textless poster has text, skipped", "id", p.IDType+"/"+p.IDValue, "url", url)
			return nil, nil
		}
	}
	b, err := fetchDirectImageBytesCtx(p.Context, p.TVDB.HTTP, url)
	if err != nil {
		slog.Info("TVDB artwork download failed", "kind", p.Kind, "url", url, "error", err)
		return nil, err
	}
	if checker != nil && !known {
		p.queueTextCheck(checker, requested, services.TextJob{URL: url, Bytes: b, TitleKey: requested.TitleKey, Profile: profile, Source: services.ArtworkTVDB})
	}
	slog.Debug("artwork from TVDB", "kind", p.Kind, "id", p.IDType+"/"+p.IDValue, "tvdb_id", *tvdbID)
	return b, nil
}

// directArtwork downloads the Kitsu/AniList image the resolver attached to a
// kitsu:/mal:-resolved title.
func (p ServeParams) directArtwork(resolved *services.ResolvedID) ([]byte, error) {
	var directURL *string
	switch artworkKind(p.Kind) {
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
	if k := artworkKind(p.Kind); k != "poster" && k != "backdrop" {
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
		// The verdict is stored for good: without the title's names (AniList
		// or Kitsu failing) a poster showing only its native title could pass
		// as "clean", so the check waits for a render when they answer again.
		p.queueTextCheck(checker, resolved, services.TextJob{URL: url, Bytes: b, TitleKey: resolved.TitleKey})
	}
	return b, verdict, err
}

// textCheckTitlesTimeout caps the title lookups a render makes for the text
// check (TMDB translations, AniList, Kitsu): they delay the response.
const textCheckTitlesTimeout = 5 * time.Second

// queueTextCheck collects the poster's titles and queues the check. Nothing is
// looked up for a poster the checker wouldn't take; when a lookup fails the
// poster waits for the retry (see TextChecker.Defer), so renders in between
// don't wait on the same failure.
func (p ServeParams) queueTextCheck(checker *services.TextChecker, resolved *services.ResolvedID, job services.TextJob) {
	if !checker.WouldQueue(job.URL, job.Profile) {
		return
	}
	ctx := p.Context
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, textCheckTitlesTimeout)
	defer cancel()
	q := p
	q.Context = ctx
	titles, complete := q.textCheckTitles(resolved)
	if !complete {
		checker.Defer(job.URL, job.Profile)
		return
	}
	job.Titles, job.Langs = titles, p.textCheckLangs(resolved)
	checker.Enqueue(job)
}

// textCheckProfile is the text check profile for a title's posters: "anime"
// for a title Kitsu/MAL or the offline anime list knows, "general" otherwise.
// Lookups only: no request goes out for it.
func (p ServeParams) textCheckProfile(resolved *services.ResolvedID) string {
	if resolved.SourceProvider != "" || resolved.KitsuID != nil || resolved.MALID != nil {
		return services.TextProfileAnime
	}
	if imdb := animeIMDbID(resolved); imdb != "" && p.Mappings != nil {
		if _, ok := p.Mappings.AnimeByIMDb(imdb); ok {
			return services.TextProfileAnime
		}
	}
	return services.TextProfileGeneral
}

// textCheckLangs are the languages the text check reads: the key's poster
// language, English, and the title's original language.
func (p ServeParams) textCheckLangs(resolved *services.ResolvedID) []string {
	langs := []string{p.Settings.Lang, "en"}
	if orig := originalLanguage(resolved); orig != "" {
		langs = append(langs, orig)
	}
	return langs
}

// textCheckTitles are the title variants to look for on a poster: the display
// name, AniList's titles (english, romaji, native, synonyms), and Kitsu's
// canonical title. complete is false when a lookup failed (not "not found").
// Never nil: the service reads a missing list as a box-only check.
func (p ServeParams) textCheckTitles(resolved *services.ResolvedID) (titles []string, complete bool) {
	titles, complete = []string{}, true
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			titles = append(titles, s)
		}
	}
	add(derefStr(resolved.Title))
	if resolved.RatingsTarget != nil {
		add(derefStr(resolved.RatingsTarget.Title))
	}
	// TMDB's own title in the poster language and in the original language:
	// the display name above is TMDB's default (English), a poster in another
	// language shows the translated one.
	if target := p.artworkTarget(resolved); p.TMDB != nil && target.TMDbID != 0 {
		mediaType := "tv"
		if target.MediaType == services.MediaTypeMovie {
			mediaType = "movie"
		}
		for _, lang := range []string{p.Settings.Lang, originalLanguage(resolved)} {
			if services.LangBase(lang) == "" || services.LangBase(lang) == "en" {
				continue
			}
			t, err := p.TMDB.TitleInLanguageCtx(p.Context, mediaType, target.TMDbID, lang)
			if err != nil && !services.IsIDNotFound(err) {
				complete = false
			}
			add(t)
		}
	}
	if id := p.malIDFor(resolved); id != 0 && p.AniList != nil {
		m, err := p.AniList.MediaByMALCtx(p.Context, id)
		if err != nil && !services.IsIDNotFound(err) {
			complete = false
		}
		if err == nil && m != nil {
			add(m.TitleEnglish)
			add(m.TitleRomaji)
			add(m.TitleNative)
			for _, s := range m.Synonyms {
				add(s)
			}
		}
	}
	if id := p.kitsuIDFor(resolved); id != 0 && p.Kitsu != nil {
		a, _, err := p.Kitsu.GetAnimeCtx(p.Context, strconv.FormatUint(id, 10))
		if err != nil && !services.IsIDNotFound(err) {
			complete = false
		}
		if err == nil && a != nil {
			add(a.CanonicalTitle)
		}
	}
	return titles, complete
}

// animeArtworkURL returns the image URL Kitsu or MAL has for the title: the
// resolver's own direct URL when the title was requested by that provider's id,
// otherwise a lookup through the ids the offline anime list links to the
// title (its IMDb id, or the other provider's id). "" when there is none; the
// error says why when the provider was asked and failed.
func (p ServeParams) animeArtworkURL(src string, resolved *services.ResolvedID) (string, error) {
	pick := func(poster, cover *string) string {
		if artworkKind(p.Kind) == "backdrop" {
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
//
// failed is true when the lookup failed (provider down, timeout) rather than
// finding no logo: the poster is then rendered without one but kept stale, so
// the logo is added on a later request instead of never.
func (p ServeParams) fetchTitleLogo(resolved *services.ResolvedID, imageSize services.ImageSize) (logo []byte, failed bool) {
	lp := p
	lp.Kind = "logo"
	r, err := lp.fetchBaseArtworkEx(resolved, imageSize)
	if err != nil {
		if services.IsIDNotFound(err) {
			slog.Debug("title logo not available", "id", p.IDType+"/"+p.IDValue, "error", err)
			return nil, false
		}
		slog.Warn("title logo lookup failed; poster kept stale", "id", p.IDType+"/"+p.IDValue, "error", err)
		return nil, true
	}
	return r.Bytes, false
}
