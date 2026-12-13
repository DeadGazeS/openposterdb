package handlers

import (
	"bytes"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"openposterdb/internal/services"
)

// The landscape route parses to kind "landscape": without a TMDB key it is
// the 16:9 error image a backdrop gets, not a 400 for an unknown path.
func TestImageRoute_LandscapeParses(t *testing.T) {
	db := newHandlersTestDB(t)
	raw, hash, prefix := services.GenerateAPIKey()
	if _, err := services.CreateAPIKey(db, "test", hash, prefix, "", 1); err != nil {
		t.Fatal(err)
	}
	deps := ImageDeps{DB: db, Config: &ImageServeConfig{}}
	mux := http.NewServeMux()
	mux.Handle("/{apiKey}/{rest...}", HandleImage(func() ImageDeps { return deps }, func() (bool, error) { return false, nil }))

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+raw+"/imdb/landscape-default/tt0137523.jpg", nil))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("got %d %q: %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	img, err := jpeg.Decode(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 1920 || b.Dy() != 1080 {
		t.Fatalf("error image %v, want the backdrop's 1920x1080", b)
	}
}

func TestKindFromType_Landscape(t *testing.T) {
	if k, ok := kindFromType("a"); !ok || k != "landscape" {
		t.Fatalf("kindFromType(a) = %q %v", k, ok)
	}
}

func TestCDNHandler_LandscapePathParses(t *testing.T) {
	reg := services.NewHashRegistry()
	mux := http.NewServeMux()
	mux.HandleFunc("/c/{hash}/{rest...}", HandleCDNImage(func() ImageDeps { return ImageDeps{} }, reg))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/c/deadbeef/imdb/landscape-default/tt0137523.jpg", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d want 404 (a hash miss, not an unknown path): %s", rec.Code, rec.Body.String())
	}
}

// The authed landscape URL redirects to /c/…/landscape-default/… and that
// serves the render, cached under landscapes/.
func TestCDNRedirect_Landscape(t *testing.T) {
	deps, apiKey := newCDNFlowDeps(t)
	deps.TMDB = services.NewTmdbClient("test-key", &http.Client{Transport: landscapeFindStub{}})
	get := func() ImageDeps { return deps }
	mux := http.NewServeMux()
	mux.HandleFunc("/c/{hash}/{rest...}", HandleCDNImage(get, deps.CDNHashes))
	mux.HandleFunc("/{apiKey}/{rest...}", HandleImage(get, func() (bool, error) { return false, nil }))

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+apiKey+"/imdb/landscape-default/tt0111161.jpg", nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("authed URL: got %d want 302 (%s)", rec.Code, rec.Body.String())
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || !strings.Contains(loc.Path, "/imdb/landscape-default/tt0111161.jpg") {
		t.Fatalf("bad Location %q", rec.Header().Get("Location"))
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, loc.String(), nil))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("CDN URL: got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if files, _ := filepath.Glob(filepath.Join(deps.Config.CacheDir, "landscapes", "imdb", "*")); len(files) != 1 {
		t.Fatalf("landscape cache files: %v", files)
	}
}

// landscapeFindStub answers /find/ with a backdrop_path, so the title has a
// backdrop; everything else as cdnTmdbStub.
type landscapeFindStub struct{}

func (landscapeFindStub) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.Contains(req.URL.Path, "/find/") {
		body := `{"movie_results":[{"id":278,"poster_path":"/abc.jpg","backdrop_path":"/bd.jpg","release_date":null,"popularity":100.0}],"tv_results":[]}`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	return cdnTmdbStub{}.RoundTrip(req)
}

func TestHandleStats_CachedLandscapes(t *testing.T) {
	db := newHandlersTestDB(t)
	for key, typ := range map[string]string{"imdb/tt1_a_t": "a", "imdb/tt2_a_t": "a", "imdb/tt1_b_t": "b"} {
		if err := services.UpsertImageMeta(db, key, nil, typ, "", nil); err != nil {
			t.Fatal(err)
		}
	}
	out := getStats(t, HandleStats(db, t.TempDir(), false, nil))
	if out["cached_landscapes"] != float64(2) || out["cached_backdrops"] != float64(1) || out["total_images"] != float64(3) {
		t.Fatalf("landscapes %v backdrops %v total %v", out["cached_landscapes"], out["cached_backdrops"], out["total_images"])
	}
}
