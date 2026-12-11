package services

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestParseEpisodeNumbering(t *testing.T) {
	for in, want := range map[string]string{
		"": "tmdb", "tmdb": "tmdb", "TVDB-DVD": "tvdb-dvd", "tvdb-default": "tvdb-default",
		"tvdb-alttwo": "tmdb", "tvdb-": "tmdb", "bogus": "tmdb",
	} {
		if got := ParseEpisodeNumbering(in); got != want {
			t.Errorf("ParseEpisodeNumbering(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMapTVDBSeason(t *testing.T) {
	normal := []uint32{0, 1, 2, 3}
	years := []uint32{0, 2015, 2016, 2017}
	mixed := []uint32{1, 2, 3, 2010, 2011}
	gaps := []uint32{1, 2, 5, 2010, 2011}
	cases := []struct {
		name       string
		seasons    []uint32
		req        uint32
		renumbered bool
		want       uint32
		ok, gap    bool
	}{
		{"normal exact", normal, 2, false, 2, true, false},
		{"normal missing", normal, 9, false, 0, false, false},
		{"normal renumbered on: as is", normal, 3, true, 3, true, false},
		{"specials", years, 0, true, 0, true, false},
		{"years: year asked", years, 2016, false, 2016, true, false},
		{"years: position", years, 2, false, 2016, true, false},
		{"years renumbered: position", years, 2, true, 2016, true, false},
		{"mixed exact", mixed, 2, false, 2, true, false},
		{"mixed position", mixed, 4, false, 2010, true, false},
		{"mixed year", mixed, 2010, false, 2010, true, false},
		{"gaps off: literal taken, flagged", gaps, 5, false, 5, true, true},
		{"gaps on: position", gaps, 5, true, 2011, true, false},
		{"gaps on: 3rd season", gaps, 3, true, 5, true, false},
		{"unknown list", nil, 7, false, 7, true, false},
	}
	for _, c := range cases {
		got, ok, gap := MapTVDBSeason(c.seasons, c.req, c.renumbered)
		if got != c.want || ok != c.ok || gap != c.gap {
			t.Errorf("%s: got (%d, %v, %v), want (%d, %v, %v)", c.name, got, ok, gap, c.want, c.ok, c.gap)
		}
	}
}

// The numbering is part of an episode id's cache key (and of nothing else's).
func TestIDCacheKey_EpisodeNumbering(t *testing.T) {
	def := IDCacheKey("imdb", "episode-tt1-S1E1", IDClients{})
	tvdb := IDCacheKey("imdb", "episode-tt1-S1E1", IDClients{EpisodeNumbering: "tvdb-default"})
	ren := IDCacheKey("imdb", "episode-tt1-S1E1", IDClients{EpisodeNumbering: "tvdb-default", SeasonsRenumbered: true})
	if def != "imdb/episode-tt1-S1E1" || def == tvdb || tvdb == ren {
		t.Errorf("keys %q %q %q must differ, the default unchanged", def, tvdb, ren)
	}
	if k := IDCacheKey("imdb", "tt1", IDClients{EpisodeNumbering: "tvdb-dvd"}); k != "imdb/tt1" {
		t.Errorf("non-episode key %q changed", k)
	}
	s := DefaultRenderSettings()
	if EpisodeNumberingCacheSuffix(&s, "episode") != "" {
		t.Error("default settings must add no image cache token")
	}
	s.EpisodeNumbering, s.SeasonsRenumbered = "tvdb-dvd", true
	if EpisodeNumberingCacheSuffix(&s, "episode") == "" || EpisodeNumberingCacheSuffix(&s, "poster") != "" {
		t.Error("token only for episodes with non-default numbering")
	}
}

// wettenTVDB serves a show with seasons 1–39 whose S38E1 only TheTVDB has.
func wettenTVDB(t *testing.T, calls *[]string) *TVDBClient {
	c, _ := newFakeTVDB(t, func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, r.URL.Path+"?"+r.URL.RawQuery)
		switch {
		case r.URL.Path == "/series/77/extended":
			seasons := ""
			for n := 0; n <= 39; n++ {
				if n > 0 {
					seasons += ","
				}
				seasons += `{"number":` + itoa(n) + `,"type":{"type":"official"}}`
			}
			w.Write([]byte(`{"data":{"id":77,"name":"Wetten","seasons":[` + seasons + `]}}`))
		case r.URL.Path == "/series/77/episodes/default" && r.URL.Query().Get("season") == "38":
			w.Write([]byte(`{"data":{"episodes":[{"id":901,"seriesId":77,"name":"Nov 2023","aired":"2023-11-25","number":1,"seasonNumber":38,"image":"/banners/v4/episode/901.jpg"}]}}`))
		case r.URL.Path == "/series/77/episodes/default":
			w.Write([]byte(`{"data":{"episodes":[]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	return c
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

// exactStub answers TMDB API calls by exact path (404 otherwise).
type exactStub map[string]string

func (s exactStub) RoundTrip(req *http.Request) (*http.Response, error) {
	path := strings.TrimPrefix(req.URL.Path, "/3")
	if body, ok := s[path]; ok {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	return &http.Response{StatusCode: 404, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
}

func wettenTMDB() *TmdbClient {
	return NewTmdbClient("k", &http.Client{Transport: exactStub{
		"/find/tt0081961":               `{"tv_results":[{"id":10918,"name":"Wetten"}]}`,
		"/tv/10918/season/39/episode/1": `{"still_path":"/s39.jpg","air_date":"2026-12-05","name":"Halle","external_ids":{"imdb_id":"tt999","tvdb_id":950}}`,
		"/tv/10918":                     `{"external_ids":{"tvdb_id":77,"imdb_id":"tt0081961"}}`,
	}})
}

// Default numbering (TMDB): an episode TMDB lacks is looked up on TheTVDB by
// the same numbers, and carries TheTVDB's image and a tvdb identity.
func TestResolveEpisode_TMDBMissingFallsBackToTVDB(t *testing.T) {
	var calls []string
	r, err := ResolveIDCtx(t.Context(), IDTypeIMDB, "episode-tt0081961-S38E1", IDClients{TMDB: wettenTMDB(), TVDB: wettenTVDB(t, &calls)})
	if err != nil {
		t.Fatal(err)
	}
	ep := r.Episode
	if ep == nil || ep.InTMDB || ep.ShowTVDBID != 77 || ep.TVDBSeason != 38 || ep.TVDBEpisode != 1 ||
		ep.TVDBImage != "https://artworks.thetvdb.com/banners/v4/episode/901.jpg" || ep.ShowTMDbID != 10918 {
		t.Fatalf("episode = %+v", ep)
	}
	if r.ReleaseDate == nil || *r.ReleaseDate != "2023-11-25" {
		t.Errorf("release date %v", r.ReleaseDate)
	}
}

// TMDB has the episode: unchanged, no TheTVDB call while resolving.
func TestResolveEpisode_TMDBHasIt(t *testing.T) {
	var calls []string
	r, err := ResolveIDCtx(t.Context(), IDTypeIMDB, "episode-tt0081961-S39E1", IDClients{TMDB: wettenTMDB(), TVDB: wettenTVDB(t, &calls)})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Episode.InTMDB || r.Episode.StillPath == nil || *r.Episode.StillPath != "/s39.jpg" || r.Episode.TVDBEpisodeID != 950 {
		t.Fatalf("episode = %+v", r.Episode)
	}
	if len(calls) != 0 {
		t.Errorf("TheTVDB asked %v while TMDB had the episode", calls)
	}
}

// TheTVDB numbering: TheTVDB is asked first, TMDB's episode endpoint not
// for the number (only to match it).
func TestResolveEpisode_TVDBNumbering(t *testing.T) {
	var calls []string
	r, err := ResolveIDCtx(t.Context(), IDTypeTVDB, "episode-77-S38E1", IDClients{TMDB: wettenTMDB(), TVDB: wettenTVDB(t, &calls), EpisodeNumbering: "tvdb-default"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Episode.TVDBEpisodeID != 901 || r.Episode.InTMDB {
		t.Fatalf("episode = %+v", r.Episode)
	}
	if len(calls) == 0 || !strings.Contains(calls[len(calls)-1], "season=38") {
		t.Errorf("calls %v", calls)
	}
}

// Neither source has it: a 404 (cached as a miss), not an outage.
func TestResolveEpisode_NowhereIsNotFound(t *testing.T) {
	var calls []string
	_, err := ResolveIDCtx(t.Context(), IDTypeIMDB, "episode-tt0081961-S5E99", IDClients{TMDB: wettenTMDB(), TVDB: wettenTVDB(t, &calls)})
	if !IsIDNotFound(err) {
		t.Fatalf("err = %v, want not found", err)
	}
}

// TheTVDB down while TMDB lacks the episode: the outage, not a 404.
func TestResolveEpisode_TVDBDownIsUpstreamError(t *testing.T) {
	tvdb, _ := newFakeTVDB(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	_, err := ResolveIDCtx(t.Context(), IDTypeIMDB, "episode-tt0081961-S38E1", IDClients{TMDB: wettenTMDB(), TVDB: tvdb})
	if err == nil || IsIDNotFound(err) {
		t.Fatalf("err = %v, want an upstream error", err)
	}
}

// Fribb's season and offset map an episode to its anime entry.
func TestAnimeEpisodeByTVDB(t *testing.T) {
	m := NewIDMappings(nil, "")
	list := `[
	 {"kitsu_id":1,"tvdb_id":500,"themoviedb_id":{"tv":600},"type":"TV","season":{"tvdb":1,"tmdb":1}},
	 {"kitsu_id":2,"tvdb_id":500,"themoviedb_id":{"tv":600},"type":"TV","season":{"tvdb":1,"tmdb":2},"episode_offset":{"tvdb":12}},
	 {"kitsu_id":3,"tvdb_id":500,"type":"MOVIE","season":{"tvdb":1}}
	]`
	if err := m.LoadAnimeList([]byte(list)); err != nil {
		t.Fatal(err)
	}
	if a, ok := m.AnimeEpisodeByTVDB(500, 1, 5); !ok || a.Entry.Kitsu != 1 || a.Episode != 5 {
		t.Errorf("ep 5: %+v %v", a, ok)
	}
	if a, ok := m.AnimeEpisodeByTVDB(500, 1, 15); !ok || a.Entry.Kitsu != 2 || a.Episode != 3 || a.Entry.TMDBSeason != 2 {
		t.Errorf("ep 15: %+v %v", a, ok)
	}
	if _, ok := m.AnimeEpisodeByTVDB(500, 2, 1); ok {
		t.Error("season 2 has no entry")
	}
	if a, ok := m.AnimeEpisodeByTMDB(600, 2, 3); !ok || a.Entry.Kitsu != 2 {
		t.Errorf("tmdb: %+v %v", a, ok)
	}
}

// Matching a TMDB episode on TheTVDB: TMDB's link first, else the air date,
// and two episodes on one day without a matching name are no match.
func TestMatchTVDBEpisode(t *testing.T) {
	tvdb, _ := newFakeTVDB(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/episodes/950":
			w.Write([]byte(`{"data":{"id":950,"aired":"2026-12-05","number":1,"seasonNumber":39,"image":"/a.jpg"}}`))
		case r.URL.Query().Get("airDate") == "2020-01-01":
			w.Write([]byte(`{"data":{"episodes":[{"id":1,"aired":"2020-01-01","name":"One"},{"id":2,"aired":"2020-01-01","name":"Two"}]}}`))
		case r.URL.Query().Get("airDate") == "2020-02-02":
			w.Write([]byte(`{"data":{"episodes":[{"id":3,"aired":"2020-02-02","name":"Only"}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	date := func(s string) *string { return &s }
	name := func(s string) *string { return &s }
	cases := []struct {
		r    *ResolvedID
		want uint64
	}{
		{&ResolvedID{Episode: &EpisodeInfo{TVDBEpisodeID: 950, ShowTVDBID: 77}}, 950},
		{&ResolvedID{ReleaseDate: date("2020-02-02"), Episode: &EpisodeInfo{ShowTVDBID: 77}}, 3},
		{&ResolvedID{ReleaseDate: date("2020-01-01"), Title: name("two"), Episode: &EpisodeInfo{ShowTVDBID: 77}}, 2},
		{&ResolvedID{ReleaseDate: date("2020-01-01"), Title: name("other"), Episode: &EpisodeInfo{ShowTVDBID: 77}}, 0},
	}
	for i, c := range cases {
		e, err := MatchTVDBEpisodeCtx(t.Context(), tvdb, nil, c.r, false)
		if err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		got := uint64(0)
		if e != nil {
			got = e.ID
		}
		if got != c.want {
			t.Errorf("%d: matched %d, want %d", i, got, c.want)
		}
	}
}

func TestTVDBEpisodeImageURL(t *testing.T) {
	for in, want := range map[string]string{
		"":                        "",
		"/banners/x.jpg":          "https://artworks.thetvdb.com/banners/x.jpg",
		"banners/x.jpg":           "https://artworks.thetvdb.com/banners/x.jpg",
		"https://a.example/x.jpg": "https://a.example/x.jpg",
	} {
		if got := (&TVDBEpisode{Image: in}).ImageURL(); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
