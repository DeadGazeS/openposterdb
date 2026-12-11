package services

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

const imdbEpisodeTSV = "tconst\tparentTconst\tseasonNumber\tepisodeNumber\n" +
	"tt0000300\ttt0081961\t38\t1\n" +
	"tt0000100\ttt0000001\t1\t2\n" + // out of order: sorted on load
	"tt0000200\ttt0000001\t\\N\t\\N\n" // no numbers: left out

func loadedIMDbEpisodes(t *testing.T) *IMDbEpisodes {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"e1"`)
		if r.Header.Get("If-None-Match") == `"e1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Write(gz(t, imdbEpisodeTSV))
	}))
	t.Cleanup(srv.Close)
	d := NewIMDbEpisodes(srv.Client(), filepath.Join(t.TempDir(), "imdb-episodes.bin"))
	d.URL = srv.URL
	if err := d.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestIMDbEpisodes_LoadAndLookup(t *testing.T) {
	d := loadedIMDbEpisodes(t)
	if d.Size() != 2 {
		t.Fatalf("size %d, want 2", d.Size())
	}
	if e, ok := d.Lookup("tt0000300"); !ok || e.ShowIMDbID != "tt0081961" || e.Season != 38 || e.Episode != 1 {
		t.Errorf("tt0000300: %+v %v", e, ok)
	}
	if e, ok := d.Lookup("tt0000100"); !ok || e.ShowIMDbID != "tt0000001" || e.Episode != 2 {
		t.Errorf("tt0000100: %+v %v", e, ok)
	}
	for _, id := range []string{"tt0000200", "tt9999999", "nope"} {
		if _, ok := d.Lookup(id); ok {
			t.Errorf("%s found", id)
		}
	}
	// Unchanged upstream (ETag): kept; a fresh instance reopens the file.
	if err := d.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	again := NewIMDbEpisodes(nil, d.Path)
	if err := again.open(); err != nil || again.Size() != 2 {
		t.Fatalf("reopen: %v size %d", err, again.Size())
	}
}

// An episode's own IMDb id TMDB doesn't know resolves through the dataset
// (here to an episode only TheTVDB has) and keeps that id.
func TestResolveIMDB_EpisodeViaDataset(t *testing.T) {
	SetIMDbEpisodeDataset(loadedIMDbEpisodes(t))
	t.Cleanup(func() { SetIMDbEpisodeDataset(nil) })
	var calls []string
	r, err := ResolveIDCtx(t.Context(), IDTypeIMDB, "tt0000300", IDClients{TMDB: wettenTMDB(), TVDB: wettenTVDB(t, &calls)})
	if err != nil {
		t.Fatal(err)
	}
	if r.MediaType != MediaTypeEpisode || r.Episode.TVDBEpisodeID != 901 || r.IMDbID == nil || *r.IMDbID != "tt0000300" {
		t.Fatalf("got %+v / %+v", r, r.Episode)
	}
}
