package image

import (
	"bytes"
	"context"
	"image/jpeg"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"openposterdb/internal/services"
)

func TestKindTables_Landscape(t *testing.T) {
	if ImageDbValue("landscape") != "a" || services.ImageSubdir("a") != "landscapes" || services.ImageSubdir("landscape") != "landscapes" {
		t.Fatal("landscape kind tables")
	}
	if services.ImageExt("landscape") != "jpg" || services.ImageExt("a") != "jpg" {
		t.Fatalf("landscape ext = %q", services.ImageExt("landscape"))
	}
	if ImageContentType("landscape") != "image/jpeg" {
		t.Fatalf("landscape content type = %q", ImageContentType("landscape"))
	}
}

// Fetching treats a landscape as a backdrop (Task 3 adds its language rounds).
func TestArtworkKind(t *testing.T) {
	for in, want := range map[string]string{"landscape": "backdrop", "backdrop": "backdrop", "poster": "poster", "logo": "logo", "episode": "episode"} {
		if got := artworkKind(in); got != want {
			t.Errorf("artworkKind(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestErrorImage_LandscapeIs16by9(t *testing.T) {
	loadTestFont(t)
	for _, size := range []services.ImageSize{services.ImageSizeSmall, services.ImageSizeMedium, services.ImageSizeLarge} {
		lb, ct := ErrorImage("landscape", "x", size)
		if ct != "image/jpeg" {
			t.Fatalf("content type %q", ct)
		}
		bb, _ := ErrorImage("backdrop", "x", size)
		l, err := jpeg.Decode(bytes.NewReader(lb))
		if err != nil {
			t.Fatal(err)
		}
		b, err := jpeg.Decode(bytes.NewReader(bb))
		if err != nil {
			t.Fatal(err)
		}
		w, h := l.Bounds().Dx(), l.Bounds().Dy()
		if w*9/16 != h || l.Bounds() != b.Bounds() {
			t.Errorf("%v: landscape %dx%d, backdrop %v", size, w, h, b.Bounds())
		}
	}
}

func TestRatingsLimitForKind_Landscape(t *testing.T) {
	s := services.DefaultRenderSettings()
	if got := ratingsLimitForKind("landscape", &s, nil); got != 5 {
		t.Fatalf("default landscape limit = %d, want 5", got)
	}
	s.LandscapeLayout = services.ImageLayout{}
	if got := ratingsLimitForKind("landscape", &s, nil); got != 0 {
		t.Fatalf("empty landscape layout: limit = %d, want 0", got)
	}
	if got := ratingsLimitForKind("backdrop", &s, nil); got != 5 {
		t.Fatalf("backdrop limit follows its own layout: %d, want 5", got)
	}
}

func TestCacheVariant_Landscape(t *testing.T) {
	s := services.DefaultRenderSettings()
	if got := cacheVariant("landscape", &s, false); got != "_a_t" {
		t.Errorf("tmdb primary: %q", got)
	}
	if got := cacheVariant("landscape", &s, true); got != "_a_f" {
		t.Errorf("fanart primary: %q", got)
	}
}

// The landscape render reads the Landscape* settings, not the Backdrop* ones.
func TestGenerateImage_LandscapeUsesLandscapeSettings(t *testing.T) {
	loadTestFont(t)
	badges := []services.RatingBadge{
		{Source: services.SourceImdb, Value: "8.8"},
		{Source: services.SourceTmdb, Value: "84%"},
	}
	s := services.DefaultRenderSettings()
	render := func(kind string) []byte {
		t.Helper()
		b, err := GenerateImage(SampleBackdropPNG, badges, &s, kind, 85, nil)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		return b
	}
	if !bytes.Equal(render("landscape"), render("backdrop")) {
		t.Fatal("equal settings: landscape and backdrop should render alike")
	}
	s.LandscapeBadgeSize = 200
	s.LandscapeEdgeInsetX = 40
	landscape := render("landscape")
	if bytes.Equal(landscape, render("backdrop")) {
		t.Fatal("landscape ignored its own badge size / edge inset")
	}
	s.BackdropBadgeSize, s.BackdropEdgeInsetX = 200, 40
	if !bytes.Equal(landscape, render("backdrop")) {
		t.Fatal("landscape and backdrop with the same values should render alike")
	}
}

// landscapeStub is a TMDB stub whose title has a backdrop.
type landscapeStub struct{}

func (landscapeStub) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.Contains(req.URL.Host, "image.tmdb.org") {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"image/png"}},
			Body: nopCloser{bytes.NewReader(SampleBackdropPNG)}}, nil
	}
	switch {
	case strings.Contains(req.URL.Path, "/find/"):
		return jsonResponse(`{"movie_results":[{"id":278,"poster_path":"/abc.jpg","backdrop_path":"/bd.jpg","release_date":null,"popularity":100.0}],"tv_results":[]}`), nil
	case strings.Contains(req.URL.Path, "/movie/278/images"):
		return jsonResponse(`{"posters":[],"backdrops":[{"file_path":"/bd.jpg","aspect_ratio":1.778,"iso_639_1":null,"vote_average":1.0,"width":1920,"height":1080}]}`), nil
	}
	return jsonResponse(`{"status_code":34}`), nil
}

// A landscape renders from the backdrop artwork and is cached on its own:
// landscapes/ directory, image_type "a", variant "_a_t".
func TestServeImage_Landscape(t *testing.T) {
	loadTestFont(t)
	db := newServeTestDB(t)
	cacheDir := t.TempDir()
	// After TempDir, so it runs first: the cross-id copy finishes before the
	// cache dir is removed.
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		WaitIdle(ctx)
	})
	p := serveParams(t, db, cacheDir)
	p.TMDB = services.NewTmdbClient("test-key", &http.Client{Transport: landscapeStub{}})
	p.Kind = "landscape"
	s := services.DefaultRenderSettings()
	p.Settings = &s
	b, ct, err := ServeImage(p)
	if err != nil || ct != "image/jpeg" || len(b) == 0 {
		t.Fatalf("landscape: %d bytes, %q, %v", len(b), ct, err)
	}
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if w := img.Bounds().Dx(); w != 1920 {
		t.Errorf("width %d, want the backdrop's 1920", w)
	}
	files, _ := filepath.Glob(filepath.Join(cacheDir, "landscapes", "imdb", "tt0111161_a_t*"))
	if len(files) != 1 {
		t.Fatalf("landscape cache files: %v", files)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM image_meta WHERE image_type = 'a' AND cache_key LIKE 'imdb/tt0111161_a_t%'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("image_meta rows for landscape: %d (%v)", n, err)
	}
	if bd, _ := filepath.Glob(filepath.Join(cacheDir, "backdrops", "*", "*")); len(bd) != 0 {
		t.Fatalf("landscape written under backdrops/: %v", bd)
	}
}
