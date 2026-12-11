package services

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// failStub answers the listed TMDB paths and fails every other call with a
// 502, as TMDB does during an outage.
type failStub map[string]string

func (s failStub) RoundTrip(req *http.Request) (*http.Response, error) {
	if body, ok := s[strings.TrimPrefix(req.URL.Path, "/3")]; ok {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	return &http.Response{StatusCode: 502, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
}

// TMDB failing while a TheTVDB episode is matched to TMDB's copy: whichever
// call fails, TheTVDB's episode is kept and marked degraded (redone later),
// never an error and never cached as TheTVDB-only for good.
func TestResolveEpisode_TMDBDownDuringMatch(t *testing.T) {
	for name, tmdb := range map[string]failStub{
		"show lookup fails":    {},
		"episode lookup fails": {"/find/77": `{"tv_results":[{"id":10918}]}`},
	} {
		t.Run(name, func(t *testing.T) {
			var calls []string
			r, err := ResolveIDCtx(t.Context(), IDTypeTVDB, "episode-77-S38E1", IDClients{
				TMDB: NewTmdbClient("k", &http.Client{Transport: tmdb}), TVDB: wettenTVDB(t, &calls), EpisodeNumbering: "tvdb-default",
			})
			if err != nil {
				t.Fatalf("err = %v, want TheTVDB's episode", err)
			}
			if !r.Degraded || r.Episode.TVDBEpisodeID != 901 || r.Episode.InTMDB {
				t.Fatalf("degraded=%v episode=%+v", r.Degraded, r.Episode)
			}
		})
	}
}

// matchTVDB resolves episode-77-S38E1 under TheTVDB numbering against the
// given TMDB answers (show 77 is TMDB's 10918).
func matchTVDB(t *testing.T, tmdb map[string]string) *ResolvedID {
	t.Helper()
	routes := exactStub{"/find/77": `{"tv_results":[{"id":10918}]}`}
	for k, v := range tmdb {
		routes[k] = v
	}
	var calls []string
	r, err := ResolveIDCtx(t.Context(), IDTypeTVDB, "episode-77-S38E1", IDClients{
		TMDB: NewTmdbClient("k", &http.Client{Transport: routes}), TVDB: wettenTVDB(t, &calls), EpisodeNumbering: "tvdb-default",
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Step 1: TMDB's link to the TheTVDB episode, whatever TMDB numbers it.
func TestMatchTMDB_Link(t *testing.T) {
	r := matchTVDB(t, map[string]string{
		"/find/901":                      `{"tv_episode_results":[{"show_id":10918,"season_number":37,"episode_number":12}]}`,
		"/tv/10918/season/37/episode/12": `{"still_path":"/l.jpg","air_date":"2023-11-25"}`,
	})
	if !r.Episode.InTMDB || r.Episode.SeasonNumber != 37 || r.Episode.EpisodeNumber != 12 {
		t.Fatalf("episode = %+v, want TMDB S37E12", r.Episode)
	}
}

// Step 2: the air date, in the TMDB season running on that day.
func TestMatchTMDB_AirDate(t *testing.T) {
	r := matchTVDB(t, map[string]string{
		"/tv/10918":                     `{"seasons":[{"season_number":0,"air_date":"2001-01-01"},{"season_number":37,"air_date":"2022-01-01"},{"season_number":38,"air_date":"2023-02-01"},{"season_number":39,"air_date":"2024-02-01"}]}`,
		"/tv/10918/season/38":           `{"episodes":[{"episode_number":4,"air_date":"2023-10-01","name":"Okt"},{"episode_number":5,"air_date":"2023-11-25","name":"Nov"}]}`,
		"/tv/10918/season/38/episode/5": `{"still_path":"/d.jpg","air_date":"2023-11-25"}`,
	})
	if !r.Episode.InTMDB || r.Episode.SeasonNumber != 38 || r.Episode.EpisodeNumber != 5 {
		t.Fatalf("episode = %+v, want TMDB S38E5", r.Episode)
	}
}

// Step 4: the same number counts only when both air dates are known and
// equal; a missing or different date is no match (no guessed episode).
func TestMatchTMDB_PlainNumberNeedsEqualDates(t *testing.T) {
	for date, want := range map[string]bool{"2023-11-25": true, "": false, "2023-11-26": false} {
		r := matchTVDB(t, map[string]string{
			"/tv/10918/season/38/episode/1": `{"still_path":"/p.jpg","air_date":"` + date + `"}`,
		})
		if r.Episode.InTMDB != want {
			t.Errorf("TMDB air date %q: matched=%v, want %v", date, r.Episode.InTMDB, want)
		}
	}
}

// Other orders count other numbers: the episode keeps its aired numbers
// (the anime list and the title key count in aired order).
func TestResolveEpisode_NonAiredOrderKeepsAiredNumbers(t *testing.T) {
	tvdb, _ := newFakeTVDB(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/series/77/extended":
			w.Write([]byte(`{"data":{"id":77,"seasons":[{"number":1,"type":{"type":"dvd"}},{"number":2,"type":{"type":"official"}}]}}`))
		case r.URL.Path == "/series/77/episodes/dvd":
			w.Write([]byte(`{"data":{"episodes":[{"id":901,"seriesId":77,"aired":"2023-11-25","number":3,"seasonNumber":1}]}}`))
		case r.URL.Path == "/episodes/901":
			w.Write([]byte(`{"data":{"id":901,"seriesId":77,"aired":"2023-11-25","number":1,"seasonNumber":2}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	r, err := ResolveIDCtx(t.Context(), IDTypeTVDB, "episode-77-S1E3", IDClients{TVDB: tvdb, EpisodeNumbering: "tvdb-dvd"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Episode.TVDBEpisodeID != 901 || r.Episode.TVDBSeason != 2 || r.Episode.TVDBEpisode != 1 {
		t.Fatalf("episode = %+v, want TheTVDB aired S2E1", r.Episode)
	}
}

// "Season numbers are renumbered" describes TheTVDB's seasons: it counts
// only under TheTVDB numbering, and TheTVDB numbering only with a key.
func TestEffectiveEpisodeNumbering(t *testing.T) {
	cases := []struct {
		numbering  string
		renumbered bool
		key        bool
		want       string
		wantRen    bool
	}{
		{"tmdb", true, true, "tmdb", false},
		{"tvdb-dvd", true, true, "tvdb-dvd", true},
		{"tvdb-dvd", true, false, "tmdb", false},
		{"bogus", false, true, "tmdb", false},
	}
	for _, c := range cases {
		n, ren := EffectiveEpisodeNumbering(c.numbering, c.renumbered, c.key)
		if n != c.want || ren != c.wantRen {
			t.Errorf("%+v: got (%q, %v)", c, n, ren)
		}
	}
	if s := EpisodeNumberingCacheSuffix(&RenderSettings{SeasonsRenumbered: true}, "episode"); s != "" {
		t.Errorf("TMDB numbering with renumbered: image cache suffix %q, want none", s)
	}
	if k := IDCacheKey("imdb", "episode-tt1-S1E1", IDClients{SeasonsRenumbered: true}); k != "imdb/episode-tt1-S1E1" {
		t.Errorf("TMDB numbering with renumbered: ID cache key %q", k)
	}
}

// Episodes handed out are copies: changing one must not change the cache.
func TestTVDBEpisodes_ReturnCopies(t *testing.T) {
	var calls []string
	tvdb := wettenTVDB(t, &calls)
	e, err := tvdb.TVDBEpisodeCtx(t.Context(), 77, "default", 38, 1, false)
	if err != nil || e == nil {
		t.Fatal(e, err)
	}
	e.Name = "changed"
	again, _ := tvdb.TVDBEpisodeCtx(t.Context(), 77, "default", 38, 1, false)
	if again.Name != "Nov 2023" {
		t.Errorf("cached episode changed through a returned one: %q", again.Name)
	}
}

// The same rule towards TheTVDB: the same numbers count only when both air
// dates are known and equal.
func TestMatchTVDBEpisode_PlainNumberNeedsEqualDates(t *testing.T) {
	var calls []string
	tvdb := wettenTVDB(t, &calls)
	for date, want := range map[string]uint64{"2023-11-25": 901, "": 0, "2023-11-26": 0} {
		r := &ResolvedID{Episode: &EpisodeInfo{ShowTVDBID: 77, SeasonNumber: 38, EpisodeNumber: 1}}
		if date != "" {
			r.ReleaseDate = &date
		}
		e, err := MatchTVDBEpisodeCtx(t.Context(), tvdb, nil, r)
		if err != nil {
			t.Fatal(err)
		}
		got := uint64(0)
		if e != nil {
			got = e.ID
		}
		if got != want {
			t.Errorf("TMDB air date %q: matched %d, want %d", date, got, want)
		}
	}
}
