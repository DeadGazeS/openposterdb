package image

import (
	"bytes"
	"context"
	stderrors "errors"
	"net/http"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	apperr "openposterdb/internal/errors"
	"openposterdb/internal/services"
)

// fallbackStub routes TMDB API calls to canned results so resolveWithFallback
// can be exercised in isolation. The behaviour is per-path:
//   - /find/{id}?external_source=imdb_id → success when id starts with "tt",
//     empty results otherwise (so strict imdb calls fail for non-imdb ids).
//   - /find/{id}?external_source=tvdb_id → success when id is pure numeric,
//     empty otherwise.
//   - /tv/{N} → success for any N (series format).
//   - /movie/{N} → success for any N (movie format).
//
// Anything else → empty results, so unspecified cases look like a miss.
type fallbackStub struct{}

func (fallbackStub) RoundTrip(req *http.Request) (*http.Response, error) {
	q := req.URL.Query()
	// TmdbClient prefixes every path with /3, so /find/{id} arrives as
	// /3/find/{id}, /tv/{n} as /3/tv/{n}, /movie/{n} as /3/movie/{n}.
	path := req.URL.Path
	switch {
	case strings.Contains(path, "/find/"):
		idx := strings.Index(path, "/find/")
		id := path[idx+len("/find/"):]
		ext := q.Get("external_source")
		switch ext {
		case "imdb_id":
			if strings.HasPrefix(id, "tt") {
				return jsonResp(`{"movie_results":[{"id":278,"title":"The Shawshank Redemption","poster_path":"/abc.jpg","release_date":null,"popularity":100.0}],"tv_results":[],"tv_episode_results":[]}`), nil
			}
		case "tvdb_id":
			if isAllDigits(id) {
				return jsonResp(`{"movie_results":[],"tv_results":[{"id":1396,"poster_path":"/abc.jpg","first_air_date":null,"popularity":100.0}],"tv_episode_results":[]}`), nil
			}
		}
		return jsonResp(`{"movie_results":[],"tv_results":[],"tv_episode_results":[]}`), nil
	case strings.Contains(path, "/tv/") || strings.Contains(path, "/movie/"):
		return jsonResp(`{"imdb_id":"tt9999999","title":"Stub Title","name":"Stub Title","poster_path":"/abc.jpg","release_date":null,"first_air_date":null,"external_ids":{"imdb_id":"tt9999999"}}`), nil
	}
	return jsonResp(`{}`), nil
}

func jsonResp(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       readCloser{bytes.NewReader([]byte(body))},
	}
}

type readCloser struct{ *bytes.Reader }

func (readCloser) Close() error { return nil }

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func newResolveTestTMDB(t *testing.T) *services.TmdbClient {
	t.Helper()
	return services.NewTmdbClient("test-key", &http.Client{Transport: fallbackStub{}})
}

// TestResolveWithFallback_StrictHit verifies a strict-source success skips
// the fallback chain entirely.
func TestResolveWithFallback_StrictHit(t *testing.T) {
	tmdb := newResolveTestTMDB(t)
	resolved, err := resolveWithFallback(context.Background(), nil, services.IDTypeIMDB, "tt1234567", services.IDClients{TMDB: tmdb}, true, true)
	if err != nil {
		t.Fatalf("strict imdb hit failed: %v", err)
	}
	if resolved == nil || resolved.TMDbID != 278 {
		t.Errorf("resolved = %+v, want TMDbID=278", resolved)
	}
}

// TestResolveWithFallback_TMDBSourceSeries verifies the user's example:
// /imdb/poster-default/series-124364.jpg — strict imdb fails (no tt prefix),
// fallback tmdb succeeds via the series- prefix → /tv/124364.
func TestResolveWithFallback_TMDBSourceSeries(t *testing.T) {
	tmdb := newResolveTestTMDB(t)
	resolved, err := resolveWithFallback(context.Background(), nil, services.IDTypeIMDB, "series-124364", services.IDClients{TMDB: tmdb}, true, true)
	if err != nil {
		t.Fatalf("fallback to tmdb failed: %v", err)
	}
	if resolved == nil || resolved.TMDbID == 0 {
		t.Errorf("resolved = %+v, want non-zero TMDbID", resolved)
	}
}

// TestResolveWithFallback_IMDBSourceFromTMDB verifies the inverse direction:
// /tmdb/poster-default/tt1234567.jpg — strict tmdb fails (needs movie-/
// series-/episode- prefix), fallback imdb succeeds via /find/tt... with
// external_source=imdb_id.
func TestResolveWithFallback_IMDBSourceFromTMDB(t *testing.T) {
	tmdb := newResolveTestTMDB(t)
	resolved, err := resolveWithFallback(context.Background(), nil, services.IDTypeTMDB, "tt1234567", services.IDClients{TMDB: tmdb}, true, true)
	if err != nil {
		t.Fatalf("fallback to imdb failed: %v", err)
	}
	if resolved == nil || resolved.TMDbID != 278 {
		t.Errorf("resolved = %+v, want TMDbID=278 from imdb /find", resolved)
	}
}

// TestResolveWithFallback_BareNumberNeedsItsType: a plain number is no IMDb
// id, and whether TVDB, Kitsu, or MAL is meant can't be told from the form,
// so imdb/81189 is a 400 without any lookup (the old blind chain guessed
// TVDB after two wasted lookups). tvdb/81189 resolves.
func TestResolveWithFallback_BareNumberNeedsItsType(t *testing.T) {
	var hits []string
	tmdb := services.NewTmdbClient("test-key", &http.Client{Transport: &orderTrackingStub{hits: &hits}})
	_, err := resolveWithFallback(context.Background(), nil, services.IDTypeIMDB, "81189", services.IDClients{TMDB: tmdb}, true, true)
	var appErr *apperr.AppError
	if !stderrors.As(err, &appErr) || appErr.Status != http.StatusBadRequest {
		t.Fatalf("imdb/81189: got %v, want a 400", err)
	}
	if len(hits) != 0 {
		t.Errorf("imdb/81189 made lookups: %v", hits)
	}

	resolved, err := resolveWithFallback(context.Background(), nil, services.IDTypeTVDB, "81189", services.IDClients{TMDB: newResolveTestTMDB(t)}, true, true)
	if err != nil || resolved == nil || resolved.TMDbID != 1396 {
		t.Errorf("tvdb/81189: resolved = %+v, err %v; want TMDbID=1396", resolved, err)
	}
}

// TestResolveWithFallback_AllMiss verifies that when no source resolves
// the idValue, the helper returns the strict error (the most informative
// for the original request) and never an empty ResolvedID.
func TestResolveWithFallback_AllMiss(t *testing.T) {
	tmdb := newResolveTestTMDB(t)
	resolved, err := resolveWithFallback(context.Background(), nil, services.IDTypeIMDB, "garbage", services.IDClients{TMDB: tmdb}, true, true)
	if err == nil {
		t.Fatalf("expected error, got resolved = %+v", resolved)
	}
	if resolved != nil {
		t.Errorf("expected nil resolved on all-miss, got %+v", resolved)
	}
}

// TestResolveWithFallback_OneLookupByForm: imdb/movie-99 is resolved as the
// TMDB id its form names, with exactly one lookup. A miss is not retried as
// other id types (the old chain tried imdb, tmdb, and tvdb in turn, which
// doubled the wait while a provider was unreachable).
func TestResolveWithFallback_OneLookupByForm(t *testing.T) {
	var hits []string
	tracker := &orderTrackingStub{hits: &hits}
	tmdb := services.NewTmdbClient("test-key", &http.Client{Transport: tracker})

	_, _ = resolveWithFallback(context.Background(), nil, services.IDTypeIMDB, "movie-99", services.IDClients{TMDB: tmdb}, true, true)
	want := []string{"movie/series"}
	if len(hits) != len(want) {
		t.Fatalf("expected %d hits %v, got %d: %v", len(want), want, len(hits), hits)
	}
	for i, h := range want {
		if hits[i] != h {
			t.Errorf("hits[%d] = %q, want %q (order is wrong)", i, hits[i], h)
		}
	}
}

// orderTrackingStub records which /find external_source was hit (or which
// /tv|/movie fallback was used) so the fallback order can be asserted.
// /find returns empty results (miss); /tv and /movie return 404 (tmdb
// source fails without triggering the retry logic, so the chain proceeds
// to the tvdb fallback).
type orderTrackingStub struct {
	hits *[]string
}

func (o *orderTrackingStub) RoundTrip(req *http.Request) (*http.Response, error) {
	q := req.URL.Query()
	path := req.URL.Path
	switch {
	case strings.Contains(path, "/find/"):
		ext := q.Get("external_source")
		*o.hits = append(*o.hits, ext)
		return jsonResp(`{"movie_results":[],"tv_results":[],"tv_episode_results":[]}`), nil
	case strings.Contains(path, "/tv/") || strings.Contains(path, "/movie/"):
		*o.hits = append(*o.hits, "movie/series")
		// 404 isn't retried (5xx is), and the TMDB client surfaces non-200
		// as an error → tmdb source fails → fallback chain proceeds.
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Header:     http.Header{"Content-Type": []string{"text/plain"}},
			Body:       readCloser{bytes.NewReader([]byte("orderTrackingStub: forced 404"))},
		}, nil
	}
	return jsonResp(`{}`), nil
}

// crossRefAnimeList is the offline anime list (Fribb format) the cross-ref
// tests use: kitsu 3936 = MAL 5114 → tt0000278; kitsu 5000 → tt7777777.
const crossRefAnimeList = `[
 {"kitsu_id":3936,"mal_id":5114,"imdb_id":"tt0000278","type":"TV"},
 {"kitsu_id":5000,"imdb_id":"tt7777777","type":"MOVIE"}
]`

// crossRefStub serves the hosts ratingsTargetFor touches: Kitsu's /mappings
// endpoint (MAL 5114 → kitsu 3936, anything else → no rows), and TMDB
// (delegated to fallbackStub: /find tt… → movie 278).
type crossRefStub struct{}

func (crossRefStub) RoundTrip(req *http.Request) (*http.Response, error) {
	switch {
	case req.URL.Host == "kitsu.io" && strings.HasSuffix(req.URL.Path, "/mappings"):
		q := req.URL.Query()
		if q.Get("filter[externalId]") != "5114" {
			return jsonResp(`{"data":[]}`), nil
		}
		// Like the real API (verified 2026-09-24): relationship linkage
		// data is only present with include=item; otherwise links only.
		if q.Get("include") == "item" {
			return jsonResp(`{"data":[{"id":"412","type":"mappings","relationships":{"item":{"data":{"type":"anime","id":"3936"}}}}]}`), nil
		}
		return jsonResp(`{"data":[{"id":"412","type":"mappings","relationships":{"item":{"links":{"related":"https://kitsu.io/api/edge/mappings/412/item"}}}}]}`), nil
	case req.URL.Host == "kitsu.io" && strings.HasSuffix(req.URL.Path, "/anime") && req.URL.Query().Get("filter[slug]") == "fmab":
		return jsonResp(`{"data":[{"id":"3936","type":"anime","attributes":{"slug":"fmab","canonicalTitle":"FMA:B","subtype":"TV","posterImage":{"original":"https://kitsu.test/poster.jpg"},"coverImage":{"original":"https://kitsu.test/cover.jpg"}}}],"included":[]}`), nil
	case req.URL.Host == "kitsu.io" && strings.HasSuffix(req.URL.Path, "/anime/5000"):
		// An anime movie TMDB doesn't know by its IMDb id (tt7777777). Kitsu
		// sends the subtype lowercase ("movie").
		return jsonResp(`{"data":{"id":"5000","type":"anime","attributes":{"slug":"anime-movie","canonicalTitle":"Anime Movie","subtype":"movie","startDate":"2023-06-09","posterImage":{"original":"https://kitsu.test/movie.jpg"},"coverImage":{"original":null}}},"included":[]}`), nil
	case strings.Contains(req.URL.Path, "/find/tt7777777"):
		return jsonResp(`{"movie_results":[],"tv_results":[],"tv_episode_results":[]}`), nil
	case req.URL.Host == "kitsu.io" && strings.HasSuffix(req.URL.Path, "/anime/3936"):
		return jsonResp(`{"data":{"id":"3936","type":"anime","attributes":{"slug":"fmab","canonicalTitle":"FMA:B","subtype":"TV","startDate":"2009-04-05","posterImage":{"original":"https://kitsu.test/poster.jpg"},"coverImage":{"original":"https://kitsu.test/cover.jpg"}}},"included":[{"id":"1","type":"mappings","attributes":{"externalSite":"myanimelist/anime","externalId":"5114"}}]}`), nil
	case req.URL.Host == "graphql.anilist.co":
		return jsonResp(`{"data":{"Media":{"id":5114,"idMal":5114,"title":{"romaji":"FMA:B"},"coverImage":{"extraLarge":"https://anilist.test/cover.jpg"},"bannerImage":"https://anilist.test/banner.jpg","startDate":{"year":2009,"month":4,"day":5},"externalLinks":[]}}}`), nil
	}
	return fallbackStub{}.RoundTrip(req)
}

func newCrossRefParams(t *testing.T) ServeParams {
	t.Helper()
	httpClient := &http.Client{Transport: crossRefStub{}}
	mappings := services.NewIDMappings(httpClient, "")
	if err := mappings.LoadAnimeList([]byte(crossRefAnimeList)); err != nil {
		t.Fatalf("anime list load: %v", err)
	}
	return ServeParams{
		Context:  context.Background(),
		TMDB:     services.NewTmdbClient("test-key", httpClient),
		Kitsu:    services.NewKitsuClient(httpClient),
		Mappings: mappings,
		Caches:   &services.MemCacheSet{},
		IDType:   "kitsu",
		IDValue:  "3936",
	}
}

// TestRatingsTargetFor_KitsuMapped: a kitsu-resolved title in the anime
// list cross-references to its TMDB title so rating badges can be fetched.
func TestRatingsTargetFor_KitsuMapped(t *testing.T) {
	p := newCrossRefParams(t)
	kitsuID := uint64(3936)
	target, _ := p.ratingsTargetFor(&services.ResolvedID{KitsuID: &kitsuID, SourceProvider: "kitsu"})
	if target == nil || target.TMDbID != 278 {
		t.Fatalf("target = %+v, want TMDbID=278", target)
	}
}

// TestRatingsTargetFor_MALViaKitsuMapping: a mal-resolved title (no Kitsu id)
// goes MAL → anime list → IMDb → TMDB.
func TestRatingsTargetFor_MALViaKitsuMapping(t *testing.T) {
	p := newCrossRefParams(t)
	malID := uint64(5114)
	target, _ := p.ratingsTargetFor(&services.ResolvedID{MALID: &malID, SourceProvider: "mal"})
	if target == nil || target.TMDbID != 278 {
		t.Fatalf("target = %+v, want TMDbID=278", target)
	}
}

// TestRatingsTargetFor_NoMatch: no mapping anywhere → nil, so prepareRender
// skips ratings exactly as before.
func TestRatingsTargetFor_NoMatch(t *testing.T) {
	p := newCrossRefParams(t)
	kitsuID := uint64(1)
	malID := uint64(1)
	if target, _ := p.ratingsTargetFor(&services.ResolvedID{KitsuID: &kitsuID, SourceProvider: "kitsu"}); target != nil {
		t.Errorf("unmapped kitsu: target = %+v, want nil", target)
	}
	if target, _ := p.ratingsTargetFor(&services.ResolvedID{MALID: &malID, SourceProvider: "mal"}); target != nil {
		t.Errorf("unmapped mal: target = %+v, want nil", target)
	}
}

func strp(s string) *string { return &s }

func animeParams(t *testing.T, order string) ServeParams {
	t.Helper()
	p := newCrossRefParams(t)
	p.AniList = services.NewAniListClient(&http.Client{Transport: crossRefStub{}})
	s := services.DefaultRenderSettings()
	s.ArtworkOrder = order
	p.Settings = &s
	p.Kind = "poster"
	return p
}

// malResolved / kitsuResolved mimic resolveMALCtx / resolveKitsuCtx output.
func malResolved() *services.ResolvedID {
	malID := uint64(5114)
	return &services.ResolvedID{MALID: &malID, SourceProvider: "mal",
		DirectPosterURL: strp("https://anilist.test/cover.jpg"), DirectCoverURL: strp("https://anilist.test/banner.jpg")}
}

func kitsuResolved() *services.ResolvedID {
	kitsuID, malID := uint64(3936), uint64(5114)
	return &services.ResolvedID{KitsuID: &kitsuID, MALID: &malID, SourceProvider: "kitsu",
		DirectPosterURL: strp("https://kitsu.test/poster.jpg"), DirectCoverURL: strp("https://kitsu.test/cover.jpg")}
}

// TestAnimeArtworkURL_KitsuForMAL: a mal: title gets Kitsu's art through the
// anime list (MAL -> Kitsu id, then /anime/{id}).
func TestAnimeArtworkURL_KitsuForMAL(t *testing.T) {
	p := animeParams(t, "k,m,t,f,v")
	if got := animeURL(p, "k", malResolved()); got != "https://kitsu.test/poster.jpg" {
		t.Fatalf("got %q, want the Kitsu poster", got)
	}
	p.Kind = "backdrop"
	if got := animeURL(p, "k", malResolved()); got != "https://kitsu.test/cover.jpg" {
		t.Fatalf("backdrop: got %q, want the Kitsu cover", got)
	}
}

// TestAnimeArtworkURL_MALForKitsu: a kitsu: title gets AniList art through
// the MAL id Kitsu's mappings carry.
func TestAnimeArtworkURL_MALForKitsu(t *testing.T) {
	p := animeParams(t, "m,k,t,f,v")
	if got := animeURL(p, "m", kitsuResolved()); got != "https://anilist.test/cover.jpg" {
		t.Fatalf("got %q, want the AniList cover", got)
	}
}

// TestAnimeArtworkURL_OwnProvider: a title requested by that provider's own
// id uses the URL its resolver attached, without a lookup.
func TestAnimeArtworkURL_OwnProvider(t *testing.T) {
	p := animeParams(t, "k,m,t,f,v")
	if got := animeURL(p, "k", kitsuResolved()); got != "https://kitsu.test/poster.jpg" {
		t.Errorf("kitsu: got %q", got)
	}
	if got := animeURL(p, "m", malResolved()); got != "https://anilist.test/cover.jpg" {
		t.Errorf("mal: got %q", got)
	}
}

// TestAnimeArtworkURL_ViaIMDb: a title requested by IMDb/TMDB/TVDB id reaches
// Kitsu through the anime list's IMDb link.
func TestAnimeArtworkURL_ViaIMDb(t *testing.T) {
	p := animeParams(t, "k,t,f,v")
	imdb := "tt0000278"
	if got := animeURL(p, "k", &services.ResolvedID{TMDbID: 278, IMDbID: &imdb}); got != "https://kitsu.test/poster.jpg" {
		t.Fatalf("got %q, want the Kitsu poster", got)
	}
}

// TestAnimeArtworkURL_NoMatch: no mapping, no art; logos and episodes never.
func TestAnimeArtworkURL_NoMatch(t *testing.T) {
	p := animeParams(t, "k,m,t,f,v")
	id := uint64(1) // not mapped by the stub
	r := malResolved()
	r.MALID, r.DirectPosterURL, r.DirectCoverURL = &id, nil, nil
	if got := animeURL(p, "k", r); got != "" {
		t.Errorf("unmapped mal: got %q, want none", got)
	}
	if got := animeURL(p, "k", &services.ResolvedID{TMDbID: 278}); got != "" {
		t.Errorf("normal title without IMDb id: got %q, want none", got)
	}
	p.Kind = "logo"
	if b, _, _ := p.animeArtwork("k", kitsuResolved(), false); b != nil {
		t.Error("logo: Kitsu has no logos")
	}
}

// TestFilterAnimeAlternates: kitsu/mal cross copies are written only when a
// request under that ID would render the same artwork.
func TestFilterAnimeAlternates(t *testing.T) {
	alts := []altID{{"kitsu", "3936"}, {"mal", "5114"}, {"imdb", "tt1"}}
	types := func(a []altID) string {
		var s []string
		for _, x := range a {
			s = append(s, x.idType)
		}
		return strings.Join(s, ",")
	}
	cases := []struct {
		name     string
		order    string
		resolved *services.ResolvedID
		want     string
	}{
		{"kitsu first, kitsu render", "k,m,t,f,v", kitsuResolved(), "kitsu,mal,imdb"},
		{"kitsu first but fell back to mal art", "k,m,t,f,v", malResolved(), "imdb"},
		{"mal first, mal render", "m,k,t,f,v", malResolved(), "kitsu,mal,imdb"},
		{"only kitsu on, kitsu render", "k,t,f,v", kitsuResolved(), "kitsu,mal,imdb"},
		{"anime sources off", "t,f,v", kitsuResolved(), "imdb"},
		{"tmdb before kitsu", "t,k,f,v", kitsuResolved(), "imdb"},
		{"normal title keeps all", "k,m,t,f,v", &services.ResolvedID{TMDbID: 278}, "kitsu,mal,imdb"},
	}
	for _, c := range cases {
		s := services.DefaultRenderSettings()
		s.ArtworkOrder = c.order
		p := ServeParams{Settings: &s}
		if got := types(p.filterAnimeAlternates(c.resolved, alts)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// TestWithTitleIdentity: every image of one title gets the same TitleKey so
// the admin list can group them; the input (memcached) is never mutated.
func TestWithTitleIdentity(t *testing.T) {
	p := animeParams(t, "k,m,t,f,v")

	tmdb := p.withTitleIdentity(&services.ResolvedID{TMDbID: 278, MediaType: services.MediaTypeMovie})
	if tmdb.TitleKey != "tmdb:movie-278" {
		t.Errorf("tmdb title: TitleKey %q, want tmdb:movie-278", tmdb.TitleKey)
	}

	// kitsu 3936 → tt0000278 (mapper) → TMDB movie 278: same key as above.
	in := kitsuResolved()
	in.ReleaseDate = nil
	k := p.withTitleIdentity(in)
	if k.TitleKey != "tmdb:movie-278" || k.RatingsTarget == nil || k.RatingsTarget.TMDbID != 278 {
		t.Errorf("mapped kitsu: TitleKey %q target %+v, want tmdb:movie-278 / 278", k.TitleKey, k.RatingsTarget)
	}
	if in.TitleKey != "" || in.RatingsTarget != nil {
		t.Error("input ResolvedID was mutated")
	}

	// mal 5114 → kitsu 3936 → same title.
	if m := p.withTitleIdentity(malResolved()); m.TitleKey != "tmdb:movie-278" {
		t.Errorf("mapped mal: TitleKey %q, want tmdb:movie-278", m.TitleKey)
	}

	// No cross-ref: fall back to the provider id.
	kitsuID, malID := uint64(1), uint64(1)
	if u := p.withTitleIdentity(&services.ResolvedID{KitsuID: &kitsuID, SourceProvider: "kitsu"}); u.TitleKey != "kitsu:1" || u.RatingsTarget != nil {
		t.Errorf("unmapped kitsu: TitleKey %q target %v, want kitsu:1 / nil", u.TitleKey, u.RatingsTarget)
	}
	if u := p.withTitleIdentity(&services.ResolvedID{MALID: &malID, SourceProvider: "mal"}); u.TitleKey != "mal:1" {
		t.Errorf("unmapped mal: TitleKey %q, want mal:1", u.TitleKey)
	}
}

// TestKitsuMALReleaseDate: resolvers carry the entry's own start date.
func TestKitsuMALReleaseDate(t *testing.T) {
	httpClient := &http.Client{Transport: crossRefStub{}}
	clients := services.IDClients{TMDB: services.NewTmdbClient("k", httpClient), Kitsu: services.NewKitsuClient(httpClient), AniList: services.NewAniListClient(httpClient)}
	for _, c := range []struct {
		idType services.IDType
		value  string
	}{{services.IDTypeKitsu, "3936"}, {services.IDTypeMAL, "5114"}} {
		r, err := services.ResolveIDCtx(context.Background(), c.idType, c.value, clients)
		if err != nil {
			t.Fatalf("%v %s: %v", c.idType, c.value, err)
		}
		if r.ReleaseDate == nil || *r.ReleaseDate != "2009-04-05" {
			t.Errorf("%v %s: ReleaseDate %v, want 2009-04-05", c.idType, c.value, r.ReleaseDate)
		}
	}
}

// TestResolverTitles: every resolver keeps the display name it already gets
// (TMDB title/name, Kitsu canonicalTitle, AniList English → romaji), and a
// Kitsu/MAL entry without one borrows the cross-referenced TMDB title.
func TestResolverTitles(t *testing.T) {
	httpClient := &http.Client{Transport: crossRefStub{}}
	clients := services.IDClients{TMDB: services.NewTmdbClient("k", httpClient), Kitsu: services.NewKitsuClient(httpClient), AniList: services.NewAniListClient(httpClient)}
	for _, c := range []struct {
		idType services.IDType
		value  string
		want   string
	}{
		{services.IDTypeIMDB, "tt0111161", "The Shawshank Redemption"},
		{services.IDTypeTMDB, "movie-278", "Stub Title"},
		{services.IDTypeKitsu, "3936", "FMA:B"},
		{services.IDTypeMAL, "5114", "FMA:B"}, // no English title in the stub → romaji
	} {
		r, err := services.ResolveIDCtx(context.Background(), c.idType, c.value, clients)
		if err != nil {
			t.Fatalf("%v %s: %v", c.idType, c.value, err)
		}
		if r.Title == nil || *r.Title != c.want {
			t.Errorf("%v %s: Title %v, want %q", c.idType, c.value, r.Title, c.want)
		}
	}

	p := animeParams(t, "k,m,t,f,v")
	in := kitsuResolved() // no Title set
	if out := p.withTitleIdentity(in); out.Title == nil || *out.Title != "The Shawshank Redemption" {
		t.Errorf("cross-ref title fallback: got %v, want the TMDB title", out.Title)
	}
}

// TestKitsuSlugTranslatesWithToggleOff: with "Use Kitsu artwork" off, a
// Kitsu slug is translated to its IMDb/TMDB title like a numeric id
// (previously only numeric ids translated; slugs fell back to Kitsu art).
func TestKitsuSlugTranslatesWithToggleOff(t *testing.T) {
	p := newCrossRefParams(t)
	clients := services.IDClients{TMDB: p.TMDB, Kitsu: p.Kitsu, Mappings: p.Mappings}
	for _, id := range []string{"3936", "fmab"} {
		r, err := resolveKitsuMalCtx(context.Background(), nil, services.IDTypeKitsu, id, clients, false, true)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if r.SourceProvider != "" || r.TMDbID != 278 {
			t.Errorf("%s: got provider=%q tmdb=%d, want the TMDB title 278", id, r.SourceProvider, r.TMDbID)
		}
	}
}

// TestIMDbNotOnTMDB_FallsBackToAnimeTable: an IMDb id TMDB doesn't know (some
// anime movies, e.g. tt19861160 Sailor Moon Cosmos) used to 404 silently, so
// the media server showed its own poster. Now the anime table maps it to its
// Kitsu entry (artwork) and the IMDb id is kept for ratings.
func TestIMDbNotOnTMDB_FallsBackToAnimeTable(t *testing.T) {
	p := newCrossRefParams(t)
	clients := services.IDClients{TMDB: p.TMDB, Kitsu: p.Kitsu, Mappings: p.Mappings}
	r, err := resolveWithFallback(context.Background(), nil, services.IDTypeIMDB, "tt7777777", clients, true, true)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if r.SourceProvider != "kitsu" || r.KitsuID == nil || *r.KitsuID != 5000 {
		t.Fatalf("got provider=%q kitsu=%v, want the Kitsu entry 5000", r.SourceProvider, r.KitsuID)
	}
	if r.MediaType != services.MediaTypeMovie {
		t.Errorf("MediaType = %v, want movie (Kitsu subtype \"movie\" is lowercase)", r.MediaType)
	}
	if r.IMDbID == nil || *r.IMDbID != "tt7777777" {
		t.Errorf("IMDbID = %v, want the requested tt7777777", r.IMDbID)
	}

	// Ratings: TMDB has no match, so the target is IMDb-only (OMDb /
	// MDBList / Trakt work from the IMDb id; the TMDB rating is skipped).
	p.IDType, p.IDValue = "imdb", "tt7777777"
	s := services.DefaultRenderSettings()
	p.Settings = &s
	out := p.withTitleIdentity(r)
	tg := out.RatingsTarget
	if tg == nil || tg.TMDbID != 0 || tg.IMDbID == nil || *tg.IMDbID != "tt7777777" || tg.MediaType != services.MediaTypeMovie {
		t.Fatalf("ratings target = %+v, want IMDb-only tt7777777 movie", tg)
	}
	if out.TitleKey != "imdb:tt7777777" {
		t.Errorf("TitleKey = %q, want imdb:tt7777777", out.TitleKey)
	}

	// Not in the anime table → still an error (no change for other titles).
	if _, err := resolveWithFallback(context.Background(), nil, services.IDTypeIMDB, "notanid", clients, true, true); err == nil {
		t.Error("an id in neither TMDB nor the anime table should still fail")
	}
}

// animeURL is animeArtworkURL without the error.
func animeURL(p ServeParams, src string, r *services.ResolvedID) string {
	u, _ := p.animeArtworkURL(src, r)
	return u
}

// An IMDb id TMDB doesn't know is served from its anime-list entry: a MAL-only
// entry (no Kitsu id) as well as a Kitsu one, and with both ids the source
// that is switched on is asked first (Kitsu when both or neither are on).
func TestIMDbNotOnTMDB_FallsBackToMALEntry(t *testing.T) {
	httpClient := &http.Client{Transport: animeTableStub{}}
	mappings := services.NewIDMappings(httpClient, "")
	if err := mappings.LoadAnimeList([]byte(`[
 {"mal_id":5114,"imdb_id":"tt8888888","type":"MOVIE"},
 {"kitsu_id":6000,"mal_id":5114,"imdb_id":"tt9999999","type":"MOVIE"}
]`)); err != nil {
		t.Fatalf("anime list load: %v", err)
	}
	clients := services.IDClients{
		TMDB:     services.NewTmdbClient("test-key", httpClient),
		Kitsu:    services.NewKitsuClient(httpClient),
		AniList:  services.NewAniListClient(httpClient),
		Mappings: mappings,
	}
	for _, tc := range []struct {
		imdb             string
		useKitsu, useMAL bool
		want             string
	}{
		{"tt8888888", true, true, "mal"}, // MAL-only entry
		{"tt9999999", false, true, "mal"},
		{"tt9999999", true, false, "kitsu"},
		{"tt9999999", true, true, "kitsu"},
		{"tt9999999", false, false, "kitsu"},
	} {
		r, err := resolveWithFallback(context.Background(), nil, services.IDTypeIMDB, tc.imdb, clients, tc.useKitsu, tc.useMAL)
		if err != nil {
			t.Fatalf("%s kitsu=%v mal=%v: %v", tc.imdb, tc.useKitsu, tc.useMAL, err)
		}
		if r.SourceProvider != tc.want {
			t.Errorf("%s kitsu=%v mal=%v: provider %q, want %q", tc.imdb, tc.useKitsu, tc.useMAL, r.SourceProvider, tc.want)
		}
		if r.IMDbID == nil || *r.IMDbID != tc.imdb {
			t.Errorf("%s: IMDbID = %v, want the requested id", tc.imdb, r.IMDbID)
		}
	}
}

// animeTableStub: TMDB knows neither IMDb id; Kitsu knows 6000, AniList MAL 5114.
type animeTableStub struct{}

func (animeTableStub) RoundTrip(req *http.Request) (*http.Response, error) {
	switch {
	case strings.Contains(req.URL.Path, "/find/"):
		return jsonResp(`{"movie_results":[],"tv_results":[],"tv_episode_results":[]}`), nil
	case req.URL.Host == "kitsu.io" && strings.HasSuffix(req.URL.Path, "/anime/6000"):
		return jsonResp(`{"data":{"id":"6000","type":"anime","attributes":{"slug":"y","canonicalTitle":"Y","subtype":"movie","posterImage":{"original":"https://kitsu.test/y.jpg"},"coverImage":{"original":null}}},"included":[]}`), nil
	case req.URL.Host == "graphql.anilist.co":
		return jsonResp(`{"data":{"Media":{"id":5114,"idMal":5114,"format":"MOVIE","title":{"romaji":"X"},"coverImage":{"extraLarge":"https://anilist.test/cover.jpg"},"externalLinks":[]}}}`), nil
	}
	return jsonResp(`{}`), nil
}
