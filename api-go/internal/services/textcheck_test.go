package services

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func newTextCheckTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`
CREATE TABLE image_meta (cache_key TEXT PRIMARY KEY, image_type TEXT NOT NULL DEFAULT 'p', title_key TEXT NOT NULL DEFAULT '', artwork_source TEXT NOT NULL DEFAULT '');
CREATE TABLE artwork_text_check (image_url TEXT PRIMARY KEY, version TEXT NOT NULL, verdict TEXT NOT NULL,
	box_pct REAL NOT NULL DEFAULT 0, title_match INTEGER NOT NULL DEFAULT 0, checked_at INTEGER NOT NULL);`); err != nil {
		t.Fatal(err)
	}
	return db
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestTextChecker_StoresVerdictAndMarksRendersStale(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write([]byte(`{"verdict":"text","max_box_pct":3.4,"title_match":92,"version":"` + TextCheckVersion + `","ms":5}`))
	}))
	defer srv.Close()

	db := newTextCheckTestDB(t)
	cacheDir := t.TempDir()
	// A Kitsu render of the title, a TMDB render of it, and a Kitsu render of another title.
	kitsu, tmdb, other := "tmdb/movie-1.k", "tmdb/movie-1.t", "tmdb/movie-2.k"
	for _, r := range [][3]string{{kitsu, "mal:1", "k"}, {tmdb, "mal:1", "t"}, {other, "mal:2", "k"}} {
		if _, err := db.Exec(`INSERT INTO image_meta (cache_key, title_key, artwork_source) VALUES (?, ?, ?)`, r[0], r[1], r[2]); err != nil {
			t.Fatal(err)
		}
		path, _ := TypedCachePath(cacheDir, ImageSubdir("poster"), "tmdb", r[0][len("tmdb/"):], ImageExt("poster"))
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte("x"), 0o644)
	}

	c := NewTextChecker(srv.URL, db, cacheDir, srv.Client())
	defer c.Close()
	if _, ok := c.Verdict(context.Background(), "https://media.kitsu.app/p.jpg"); ok {
		t.Fatal("no verdict expected before the check")
	}
	c.Enqueue(TextJob{URL: "https://media.kitsu.app/p.jpg", Bytes: []byte("img"), Langs: []string{"en"}, Titles: []string{"Fairy Tail"}, TitleKey: "mal:1"})
	waitFor(t, "the verdict", func() bool { _, ok := c.Verdict(context.Background(), "https://media.kitsu.app/p.jpg"); return ok })

	if v, _ := c.Verdict(context.Background(), "https://media.kitsu.app/p.jpg"); v != TextVerdictText {
		t.Fatalf("verdict %q, want text", v)
	}
	mtime := func(key string) time.Time {
		path, _ := TypedCachePath(cacheDir, ImageSubdir("poster"), "tmdb", key[len("tmdb/"):], ImageExt("poster"))
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return fi.ModTime()
	}
	if !mtime(kitsu).Equal(time.Unix(0, 0)) {
		t.Error("the title's Kitsu render must be marked stale")
	}
	if mtime(tmdb).Equal(time.Unix(0, 0)) || mtime(other).Equal(time.Unix(0, 0)) {
		t.Error("renders from other sources or other titles must stay as they are")
	}

	// The verdict is stored: a fresh checker (restart) finds it without the service.
	c2 := NewTextChecker(srv.URL, db, cacheDir, srv.Client())
	defer c2.Close()
	if v, ok := c2.Verdict(context.Background(), "https://media.kitsu.app/p.jpg"); !ok || v != TextVerdictText {
		t.Errorf("stored verdict: got %q %v", v, ok)
	}
	// A checked poster is not queued again.
	n := calls.Load()
	c2.Enqueue(TextJob{URL: "https://media.kitsu.app/p.jpg", Bytes: []byte("img")})
	time.Sleep(50 * time.Millisecond)
	if calls.Load() != n {
		t.Error("an already checked poster must not be sent again")
	}
}

func TestTextChecker_TextlessVerdictLeavesRendersAlone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"verdict":"textless","max_box_pct":0.5,"title_match":0,"version":"` + TextCheckVersion + `"}`))
	}))
	defer srv.Close()
	db := newTextCheckTestDB(t)
	cacheDir := t.TempDir()
	db.Exec(`INSERT INTO image_meta (cache_key, title_key, artwork_source) VALUES ('tmdb/movie-1.k', 'mal:1', 'k')`)
	path, _ := TypedCachePath(cacheDir, ImageSubdir("poster"), "tmdb", "movie-1.k", ImageExt("poster"))
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("x"), 0o644)

	c := NewTextChecker(srv.URL, db, cacheDir, srv.Client())
	defer c.Close()
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img"), TitleKey: "mal:1"})
	waitFor(t, "the verdict", func() bool { _, ok := c.Verdict(context.Background(), "u"); return ok })
	if fi, _ := os.Stat(path); fi.ModTime().Equal(time.Unix(0, 0)) {
		t.Error("a textless verdict changes no render")
	}
}

func TestTextChecker_CleanVerdictMarksOnlyTitleLogoRenders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"verdict":"clean","max_box_pct":0,"title_match":0,"version":"` + TextCheckVersion + `"}`))
	}))
	defer srv.Close()
	db := newTextCheckTestDB(t)
	cacheDir := t.TempDir()
	// Same title, Kitsu poster: one render with the title logo on Kitsu/MAL
	// posters, one with the title logo for tagged posters only, one without it.
	withLogo, tmdbOnlyLogo, noLogo := "tmdb/movie-1.tla70k", "tmdb/movie-1.tla70", "tmdb/movie-1.x"
	paths := map[string]string{}
	for _, key := range []string{withLogo, tmdbOnlyLogo, noLogo} {
		db.Exec(`INSERT INTO image_meta (cache_key, title_key, artwork_source) VALUES (?, 'mal:1', 'k')`, key)
		path, _ := TypedCachePath(cacheDir, ImageSubdir("poster"), "tmdb", key[len("tmdb/"):], ImageExt("poster"))
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte("x"), 0o644)
		paths[key] = path
	}

	c := NewTextChecker(srv.URL, db, cacheDir, srv.Client())
	defer c.Close()
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img"), TitleKey: "mal:1"})
	waitFor(t, "the verdict", func() bool { _, ok := c.Verdict(context.Background(), "u"); return ok })
	stale := func(key string) bool { fi, _ := os.Stat(paths[key]); return fi.ModTime().Equal(time.Unix(0, 0)) }
	if !stale(withLogo) {
		t.Error("a render with the title logo on Kitsu/MAL posters must be refreshed on a clean verdict")
	}
	if stale(tmdbOnlyLogo) || stale(noLogo) {
		t.Error("a clean verdict changes no render without the title logo on Kitsu/MAL posters")
	}
}

func TestTextChecker_FailureBacksOffAndNeverBlocks(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "boom", 500)
	}))
	defer srv.Close()
	c := NewTextChecker(srv.URL, newTextCheckTestDB(t), t.TempDir(), srv.Client())
	defer c.Close()
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img")})
	waitFor(t, "the first attempt", func() bool { return calls.Load() == 1 })
	waitFor(t, "the job to leave the queue", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return !c.pending["u"]
	})
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img")}) // inside the back-off: not sent
	time.Sleep(50 * time.Millisecond)
	if calls.Load() != 1 {
		t.Errorf("service called %d times, want 1 (back-off)", calls.Load())
	}
	if _, ok := c.Verdict(context.Background(), "u"); ok {
		t.Error("a failed check must leave the poster unknown")
	}
}

func TestTextChecker_OtherVersionNotUsed(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write([]byte(`{"verdict":"text","version":"999"}`))
	}))
	defer srv.Close()
	c := NewTextChecker(srv.URL, newTextCheckTestDB(t), t.TempDir(), srv.Client())
	defer c.Close()
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img")})
	waitFor(t, "the call", func() bool { return calls.Load() == 1 })
	time.Sleep(50 * time.Millisecond)
	if _, ok := c.Verdict(context.Background(), "u"); ok {
		t.Error("a result of another check version must not be used")
	}
}

func TestTextChecker_Status(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":true,"animetext":true}`))
	}))
	c := NewTextChecker(srv.URL, nil, "", srv.Client())
	defer c.Close()
	if st := c.Status(context.Background()); !st.Enabled || !st.Reachable || !st.AnimeText {
		t.Errorf("status %+v", st)
	}
	srv.Close()
	// The last answer is reused for a few seconds (a settings page doesn't
	// wait on the service every time), then asked again.
	if st := c.Status(context.Background()); !st.Reachable {
		t.Errorf("cached status %+v", st)
	}
	c.mu.Lock()
	c.healthAt = time.Time{}
	c.mu.Unlock()
	if st := c.Status(context.Background()); !st.Enabled || st.Reachable {
		t.Errorf("service down: status %+v", st)
	}
	var off *TextChecker
	if st := off.Status(context.Background()); st.Enabled || off.Verdict2() {
		t.Errorf("off: status %+v", st)
	}
}

// Verdict2 exists so the test above can check the nil receiver is safe.
func (c *TextChecker) Verdict2() bool {
	_, ok := c.Verdict(context.Background(), "x")
	c.Enqueue(TextJob{URL: "x", Bytes: []byte("y")})
	return ok
}

func TestNewTextChecker_EmptyURLIsOff(t *testing.T) {
	if NewTextChecker("  ", nil, "", http.DefaultClient) != nil {
		t.Error("an empty OCR_URL must switch the check off")
	}
}
