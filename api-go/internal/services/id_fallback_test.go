package services

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type tmdbDownStub struct{}

func (tmdbDownStub) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("down"))}, nil
}

// TMDB down: a tmdb series id resolves through the lists' TheTVDB id, keeps
// its TMDB id and is marked Degraded (short ID-cache life).
func TestResolveTMDB_DownFallsBackToTVDB(t *testing.T) {
	saved := TMDBAPIRetry
	TMDBAPIRetry.BaseDelay, TMDBAPIRetry.MaxDelay = time.Millisecond, time.Millisecond
	t.Cleanup(func() { TMDBAPIRetry = saved })

	m := NewIDMappings(nil, "")
	if err := m.LoadTables([]byte("imdb_id,tmdb_id,tvdb_id\ntt0903747,1396,81189\n"), nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	tvdb, _ := newFakeTVDB(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/series/81189/extended" {
			w.Write([]byte(seriesExtendedJSON))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	clients := IDClients{TMDB: NewTmdbClient("k", &http.Client{Transport: tmdbDownStub{}}), TVDB: tvdb, Mappings: m}
	r, err := ResolveIDCtx(t.Context(), IDTypeTMDB, "series-1396", clients)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Degraded || r.TMDbID != 1396 || r.TVDBID == nil || *r.TVDBID != 81189 || r.IMDbID == nil || *r.IMDbID != "tt0903747" {
		t.Fatalf("got %+v", r)
	}
	if idRefreshAge(r) != idNotFoundTTL || idRefreshAge(&ResolvedID{}) != idRefreshAfter {
		t.Error("a degraded resolution must be refreshed soon")
	}
	// Not in the lists: TMDB's outage is the answer.
	if _, err := ResolveIDCtx(t.Context(), IDTypeTMDB, "series-1", clients); err == nil || IsIDNotFound(err) {
		t.Fatalf("unknown id: err = %v, want the outage", err)
	}
}
