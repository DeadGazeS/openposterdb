package services

import (
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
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

// A newer dataset replaces the open file and lookups answer from it. The
// file is closed before it is replaced: Windows refuses to replace an open
// file (Linux allows it, so there this passes either way).
func TestIMDbEpisodes_RefreshReplacesOpenFile(t *testing.T) {
	version := "1"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"`+version+`"`)
		if version == "1" {
			w.Write(gz(t, imdbEpisodeTSV))
			return
		}
		w.Write(gz(t, "tconst\tparentTconst\tseasonNumber\tepisodeNumber\ntt0000300\ttt0081961\t39\t2\n"))
	}))
	t.Cleanup(srv.Close)
	d := NewIMDbEpisodes(srv.Client(), filepath.Join(t.TempDir(), "imdb-episodes.bin"))
	d.URL = srv.URL
	if err := d.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	version = "2"
	if err := d.Refresh(t.Context()); err != nil {
		t.Fatalf("refresh over the open file: %v", err)
	}
	if e, ok := d.Lookup("tt0000300"); !ok || e.Season != 39 || e.Episode != 2 || d.Size() != 1 {
		t.Fatalf("after refresh: %+v %v size %d, want S39E2 of 1", e, ok, d.Size())
	}
	if _, ok := d.Lookup("tt0000100"); ok {
		t.Error("an episode of the old file is still found")
	}
}

// Rows are sorted by episode id even when the dataset is not (IMDb sorts its
// ids as text: tt10000000 before tt1000001).
func TestParseIMDbEpisodes_SortsNumerically(t *testing.T) {
	rows, err := parseIMDbEpisodes(strings.NewReader("tconst\tparentTconst\tseasonNumber\tepisodeNumber\n" +
		"tt10000000\ttt0000001\t1\t1\ntt1000001\ttt0000001\t1\t2\ntt0000005\ttt0000001\t1\t3\n"))
	if err != nil {
		t.Fatal(err)
	}
	var got []uint32
	for i := 0; i < len(rows); i += imdbEpisodeRowLen {
		got = append(got, binary.LittleEndian.Uint32(rows[i:]))
	}
	if len(got) != 3 || got[0] != 5 || got[1] != 1000001 || got[2] != 10000000 {
		t.Fatalf("ids %v, want 5, 1000001, 10000000", got)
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
