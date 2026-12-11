package image

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"openposterdb/internal/services"
)

// logoDownStub serves the TMDB pipeline (a textless poster, no logos) and
// answers fanart.tv with an outage, so the title logo lookup fails.
type logoDownStub struct{ tmdbStub }

func (s *logoDownStub) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.Contains(req.URL.Host, "fanart.tv") {
		// Retry-After past the retry policy: no retries in the test.
		return &http.Response{StatusCode: http.StatusServiceUnavailable, Header: http.Header{"Retry-After": []string{"3600"}},
			Body: nopCloser{bytes.NewReader(nil)}}, nil
	}
	return s.tmdbStub.RoundTrip(req)
}

// A render whose title logo lookup failed is retried later, not on the next
// request: its key is backed off like a failed refresh, and a background
// refresh that fails the logo again leaves the back-off in place. Its bytes
// aren't copied to the other id forms (they wouldn't be marked for the retry).
func TestRenderArtwork_TitleLogoFailureBacksOff(t *testing.T) {
	loadTestFont(t)
	db := newServeTestDB(t)
	cacheDir := t.TempDir()
	newParams := func() ServeParams {
		p := serveParams(t, db, cacheDir)
		client := &http.Client{Transport: &logoDownStub{tmdbStub{poster: SamplePosterPNG}}}
		p.TMDB = services.NewTmdbClient("test-key", client)
		p.Fanart = services.NewFanartClient([]string{"k"}, client)
		p.Settings = &services.RenderSettings{ImageSource: "t", ArtworkOrder: "t,f", Lang: "en", Textless: true, TitleLogo: true, TitleLogoSize: services.TitleLogoDefaultSize}
		return p
	}
	if _, _, err := ServeImage(newParams()); err != nil {
		t.Fatalf("render: %v", err)
	}
	primary, _ := filepath.Glob(filepath.Join(cacheDir, "posters", "imdb", "*"))
	if len(primary) != 1 {
		t.Fatalf("want 1 primary cache file, got %v", primary)
	}
	var key string
	if err := db.QueryRow(`SELECT cache_key FROM image_meta WHERE cache_key LIKE 'imdb/%'`).Scan(&key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { refreshFailures.succeeded(key) })
	if !refreshFailures.blocked(key, time.Now()) {
		t.Fatal("a render without its title logo must back off its refresh")
	}

	// The background refresh fails the logo again: the back-off stays.
	refreshFailures.succeeded(key) // let the refresh run
	p := newParams()
	p.Context = context.Background()
	resolved, err := p.resolveTitle(services.IDTypeIMDB)
	if err != nil {
		t.Fatal(err)
	}
	p.refreshStale(resolved, services.ImageSizeMedium, key)
	if !refreshFailures.blocked(key, time.Now()) {
		t.Fatal("a refresh that failed the title logo again must keep the back-off")
	}

	time.Sleep(200 * time.Millisecond) // a cross-id write would have landed
	if alt, _ := filepath.Glob(filepath.Join(cacheDir, "posters", "tmdb", "*")); len(alt) != 0 {
		t.Fatalf("a render without its title logo was copied to other id forms: %v", alt)
	}
}

// A render made while a source ranked above the artwork's was down is
// treated the same way: backed off, redone later, not copied.
func TestRenderArtwork_SourceDownIsRedoneLater(t *testing.T) {
	loadTestFont(t)
	db := newServeTestDB(t)
	cacheDir := t.TempDir()
	p := serveParams(t, db, cacheDir)
	client := &http.Client{Transport: &logoDownStub{tmdbStub{poster: SamplePosterPNG}}}
	p.TMDB = services.NewTmdbClient("test-key", client)
	p.Fanart = services.NewFanartClient([]string{"k"}, client)
	p.Settings = &services.RenderSettings{ImageSource: "t", ArtworkOrder: "f,t", Lang: "en"}
	if _, _, err := ServeImage(p); err != nil {
		t.Fatalf("render: %v", err)
	}
	var key string
	if err := db.QueryRow(`SELECT cache_key FROM image_meta WHERE cache_key LIKE 'imdb/%'`).Scan(&key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { refreshFailures.succeeded(key) })
	if !refreshFailures.blocked(key, time.Now()) {
		t.Fatal("a render made while Fanart.tv was down must be redone later")
	}
	time.Sleep(200 * time.Millisecond)
	if alt, _ := filepath.Glob(filepath.Join(cacheDir, "posters", "tmdb", "*")); len(alt) != 0 {
		t.Fatalf("a degraded render was copied to other id forms: %v", alt)
	}
}
