package services

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func verdictServer(t *testing.T, verdict string) *httptest.Server {
	t.Helper()
	return verdictServerVersion(t, verdict, TextCheckVersion)
}

func verdictServerVersion(t *testing.T, verdict, version string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"verdict":"` + verdict + `","max_box_pct":3,"title_match":0,"version":"` + version + `"}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func writeRender(t *testing.T, db *sql.DB, cacheDir, key, titleKey, source string) string {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO image_meta (cache_key, title_key, artwork_source) VALUES (?, ?, ?)`, key, titleKey, source); err != nil {
		t.Fatal(err)
	}
	path, _ := TypedCachePath(cacheDir, ImageSubdir("poster"), "tmdb", key[len("tmdb/"):], ImageExt("poster"))
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func isStaleMarked(t *testing.T, path string) bool {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.ModTime().Equal(time.Unix(0, 0))
}

// The render queued the check, the verdict came back before the render wrote
// its file: the stale marking found nothing, so the render must mark itself.
func TestTextChecker_RecheckAfterRender_FileWrittenAfterVerdict(t *testing.T) {
	db := newTextCheckTestDB(t)
	cacheDir := t.TempDir()
	c := NewTextChecker(verdictServer(t, TextVerdictText).URL, db, cacheDir, http.DefaultClient)
	defer c.Close()

	started := time.Now()
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img"), TitleKey: "mal:1"})
	waitFor(t, "the verdict", func() bool { _, ok := c.Verdict(context.Background(), "u"); return ok })
	path := writeRender(t, db, cacheDir, "tmdb/movie-1.k", "mal:1", "k") // written late

	c.RecheckAfterRender("mal:1", started)
	if !isStaleMarked(t, path) {
		t.Error("a render that read 'unknown' and wrote after the verdict must be marked stale")
	}

	// A render that began after the verdict used it: nothing to fix.
	fresh := writeRender(t, db, cacheDir, "tmdb/movie-1.k2", "mal:1", "k")
	c.RecheckAfterRender("mal:1", time.Now())
	if isStaleMarked(t, fresh) {
		t.Error("a render started after the verdict must stay as it is")
	}
}

func TestTextChecker_RecheckAfterRender_TextlessChangesNothing(t *testing.T) {
	db := newTextCheckTestDB(t)
	cacheDir := t.TempDir()
	c := NewTextChecker(verdictServer(t, TextVerdictTextless).URL, db, cacheDir, http.DefaultClient)
	defer c.Close()
	started := time.Now()
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img"), TitleKey: "mal:1"})
	waitFor(t, "the verdict", func() bool { _, ok := c.Verdict(context.Background(), "u"); return ok })
	path := writeRender(t, db, cacheDir, "tmdb/movie-1.k", "mal:1", "k")
	c.RecheckAfterRender("mal:1", started)
	if isStaleMarked(t, path) {
		t.Error("a textless verdict changes no render")
	}
}

// After a check version bump the verdict flips from "text" to "textless": the
// cached render came from TMDB (Kitsu was skipped for its text) and must be
// refreshed so the Kitsu poster comes back.
func TestTextChecker_VersionBumpVerdictChangeRefreshesAllSources(t *testing.T) {
	db := newTextCheckTestDB(t)
	cacheDir := t.TempDir()
	if _, err := db.Exec(`INSERT INTO artwork_text_check (image_url, version, verdict, checked_at) VALUES ('u', 'old', 'text', 1)`); err != nil {
		t.Fatal(err)
	}
	fromTMDB := writeRender(t, db, cacheDir, "tmdb/movie-1.t", "mal:1", "t")
	otherTitle := writeRender(t, db, cacheDir, "tmdb/movie-2.t", "mal:2", "t")

	c := NewTextChecker(verdictServer(t, TextVerdictTextless).URL, db, cacheDir, http.DefaultClient)
	defer c.Close()
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img"), TitleKey: "mal:1"})
	waitFor(t, "the verdict", func() bool { _, ok := c.Verdict(context.Background(), "u"); return ok })
	if !isStaleMarked(t, fromTMDB) {
		t.Error("a verdict that changed with the version must refresh the title's renders")
	}
	if isStaleMarked(t, otherTitle) {
		t.Error("other titles stay as they are")
	}
}

// Same verdict after a version bump: nothing to refresh.
func TestTextChecker_VersionBumpSameVerdictLeavesRenders(t *testing.T) {
	db := newTextCheckTestDB(t)
	cacheDir := t.TempDir()
	db.Exec(`INSERT INTO artwork_text_check (image_url, version, verdict, checked_at) VALUES ('u', 'old', 'textless', 1)`)
	path := writeRender(t, db, cacheDir, "tmdb/movie-1.t", "mal:1", "t")
	c := NewTextChecker(verdictServer(t, TextVerdictTextless).URL, db, cacheDir, http.DefaultClient)
	defer c.Close()
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img"), TitleKey: "mal:1"})
	waitFor(t, "the verdict", func() bool { _, ok := c.Verdict(context.Background(), "u"); return ok })
	if isStaleMarked(t, path) {
		t.Error("an unchanged verdict changes no render")
	}
}

// The same poster checked under both profiles keeps both verdicts: neither
// overwrites the other, and the second one is not read as a re-check whose
// verdict changed (which would refresh every poster of the title).
func TestTextChecker_ProfilesKeepTheirOwnVerdicts(t *testing.T) {
	db := newTextCheckTestDB(t)
	cacheDir := t.TempDir()
	path := writeRender(t, db, cacheDir, "tmdb/movie-1.t", "mal:1", "t")

	anime := NewTextChecker(verdictServer(t, TextVerdictTextless).URL, db, cacheDir, http.DefaultClient)
	anime.Enqueue(TextJob{URL: "u", Bytes: []byte("img"), TitleKey: "mal:1"})
	waitFor(t, "the anime verdict", func() bool { _, ok := anime.Verdict(context.Background(), "u"); return ok })
	anime.Close()

	general := NewTextChecker(verdictServerVersion(t, TextVerdictText, TextCheckVersionGeneral).URL, db, cacheDir, http.DefaultClient)
	defer general.Close()
	general.Enqueue(TextJob{URL: "u", Bytes: []byte("img"), TitleKey: "tvdb:1", Profile: TextProfileGeneral, Source: ArtworkTVDB})
	waitFor(t, "the general verdict", func() bool {
		_, ok := general.VerdictFor(context.Background(), "u", TextProfileGeneral)
		return ok
	})

	// A fresh checker reads both from the database.
	fresh := NewTextChecker("http://127.0.0.1:9", db, cacheDir, http.DefaultClient)
	defer fresh.Close()
	if v, ok := fresh.VerdictFor(context.Background(), "u", TextProfileAnime); !ok || v != TextVerdictTextless {
		t.Errorf("anime verdict = %q %v, want textless", v, ok)
	}
	if v, ok := fresh.VerdictFor(context.Background(), "u", TextProfileGeneral); !ok || v != TextVerdictText {
		t.Errorf("general verdict = %q %v, want text", v, ok)
	}
	if isStaleMarked(t, path) {
		t.Error("a verdict of the other profile is no re-check: mal:1's renders stay")
	}
}

// Two verdicts on one title (a Kitsu poster, then a TheTVDB one): the second
// doesn't hide the first from a Kitsu render that was in flight.
func TestTextChecker_RecheckAfterRender_KeepsEveryDecisionOfTheTitle(t *testing.T) {
	db := newTextCheckTestDB(t)
	cacheDir := t.TempDir()
	c := NewTextChecker(verdictServer(t, TextVerdictText).URL, db, cacheDir, http.DefaultClient)
	defer c.Close()

	started := time.Now()
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img"), TitleKey: "mal:1"})
	waitFor(t, "the Kitsu verdict", func() bool { _, ok := c.Verdict(context.Background(), "u"); return ok })
	// The source decides which renders change; the profile doesn't matter here.
	c.Enqueue(TextJob{URL: "u2", Bytes: []byte("img"), TitleKey: "mal:1", Source: ArtworkTVDB})
	waitFor(t, "the TheTVDB verdict", func() bool { _, ok := c.Verdict(context.Background(), "u2"); return ok })
	path := writeRender(t, db, cacheDir, "tmdb/movie-1.k", "mal:1", "k") // the Kitsu render, written late

	c.RecheckAfterRender("mal:1", started)
	if !isStaleMarked(t, path) {
		t.Error("the Kitsu render must be marked stale after a later TheTVDB verdict on the same title")
	}
}
