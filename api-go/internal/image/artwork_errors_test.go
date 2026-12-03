package image

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	apperr "openposterdb/internal/errors"
	"openposterdb/internal/services"
)

// errStub wraps orderStub: fanart.tv fails as configured, Kitsu's CDN echoes.
type errStub struct {
	orderStub
	fanartStatus int
	fanartErr    error
}

func (s *errStub) RoundTrip(req *http.Request) (*http.Response, error) {
	host, path := req.URL.Host, req.URL.Path
	switch {
	case strings.Contains(host, "kitsu.app"):
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte("kitsu:" + path))}}, nil
	case strings.Contains(host, "webservice.fanart.tv") && s.fanartErr != nil:
		return nil, s.fanartErr
	case strings.Contains(host, "webservice.fanart.tv") && s.fanartStatus != 0:
		return &http.Response{StatusCode: s.fanartStatus, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte("{}"))}}, nil
	}
	return s.orderStub.RoundTrip(req)
}

func errParams(t *testing.T, stub *errStub, order string) ServeParams {
	t.Helper()
	p := orderParams(t, &stub.orderStub, order)
	client := &http.Client{Transport: stub}
	p.TMDB = services.NewTmdbClient("k", client)
	p.Fanart = services.NewFanartClient([]string{"k"}, client)
	return p
}

// kitsuMovie is a title requested by Kitsu id that TMDB knows as well.
func kitsuMovie() *services.ResolvedID {
	r := moviePoster()
	id := uint64(3936)
	r.KitsuID = &id
	r.SourceProvider = "kitsu"
	u := "https://media.kitsu.app/poster.jpg"
	r.DirectPosterURL = &u
	return r
}

// Kitsu takes part in the walk at its list position, and a title that only
// Kitsu knows still gets its own image when the source is off.
func TestFetchBaseArtwork_KitsuInTheWalk(t *testing.T) {
	stub := &errStub{orderStub: orderStub{tmdbImages: `{"posters":[{"file_path":"/de.jpg","iso_639_1":"de","aspect_ratio":0.667}]}`, fanartLang: "de"}}
	// The list position decides: Kitsu is first, so its poster is used even
	// though TMDB has one in the requested language.
	r, err := errParams(t, stub, "k,t,f").fetchBaseArtworkEx(kitsuMovie(), services.ImageSizeMedium)
	if err != nil || r.Source != "k" {
		t.Fatalf("k first, TMDB has the language: got %q source=%q err=%v", r.Bytes, r.Source, err)
	}
	// Nobody has the language: Kitsu's poster (no tag) comes before TMDB's default.
	bare := &errStub{orderStub: orderStub{tmdbImages: `{"posters":[]}`}}
	r, err = errParams(t, bare, "k,t,f").fetchBaseArtworkEx(kitsuMovie(), services.ImageSizeMedium)
	if err != nil || string(r.Bytes) != "kitsu:/poster.jpg" || r.Source != "k" {
		t.Fatalf("k first, no language anywhere: got %q source=%q err=%v", r.Bytes, r.Source, err)
	}
	r, err = errParams(t, stub, "t,k,f").fetchBaseArtworkEx(kitsuMovie(), services.ImageSizeMedium)
	if err != nil || r.Source != "t" {
		t.Fatalf("t before k: got %q source=%q err=%v", r.Bytes, r.Source, err)
	}
	r, err = errParams(t, stub, "t,f,v").fetchBaseArtworkEx(kitsuMovie(), services.ImageSizeMedium)
	if err != nil || r.Source != "t" {
		t.Fatalf("k off: got %q source=%q err=%v", r.Bytes, r.Source, err)
	}
	only := kitsuMovie()
	only.TMDbID = 0
	only.PosterPath = nil
	r, err = errParams(t, stub, "t,f,v").fetchBaseArtworkEx(only, services.ImageSizeMedium)
	if err != nil || string(r.Bytes) != "kitsu:/poster.jpg" || r.Source != "k" {
		t.Fatalf("kitsu-only title, k off: got %q source=%q err=%v", r.Bytes, r.Source, err)
	}
}

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

// When no source has artwork, an upstream failure is returned (502/504), not a
// 404 that would be remembered as "no artwork"; a plain miss stays a 404.
func TestFetchBaseArtwork_UpstreamFailureIsNotNotFound(t *testing.T) {
	saved := services.FanartRetry
	services.FanartRetry.BaseDelay, services.FanartRetry.MaxDelay = time.Millisecond, time.Millisecond
	t.Cleanup(func() { services.FanartRetry = saved })
	cases := []struct {
		name   string
		stub   *errStub
		status int // UpstreamFailureStatus of the returned error; 0 = a 404
	}{
		{"fanart 503", &errStub{fanartStatus: 503}, 502},
		{"fanart unreachable", &errStub{fanartErr: errors.New("connection refused")}, 502},
		{"fanart timeout", &errStub{fanartErr: timeoutErr{}}, 504},
		{"fanart 401 (bad key)", &errStub{fanartStatus: 401}, 0},
		{"fanart 404 (no images)", &errStub{fanartStatus: 404}, 0},
	}
	tvdbID := uint64(81189)
	series := func() *services.ResolvedID {
		poster := "/default.jpg"
		return &services.ResolvedID{TMDbID: 1396, TVDBID: &tvdbID, MediaType: services.MediaTypeTV, PosterPath: &poster}
	}
	for _, title := range []struct {
		name string
		r    func() *services.ResolvedID
	}{{"movie", moviePoster}, {"series", series}} {
		for _, c := range cases {
			c.name = title.name + ": " + c.name
			p := errParams(t, c.stub, "f") // Fanart.tv only; TMDB is off
			_, err := p.fetchBaseArtworkEx(title.r(), services.ImageSizeMedium)
			if err == nil {
				t.Fatalf("%s: expected an error", c.name)
			}
			var ae *apperr.AppError
			if !errors.As(err, &ae) {
				t.Fatalf("%s: %T is not an AppError, the response would be a bare 500", c.name, err)
			}
			if got := apperr.UpstreamFailureStatus(err); got != c.status {
				t.Errorf("%s: upstream status %d, want %d (error: %v)", c.name, got, c.status, err)
			}
			if c.status == 0 && ae.Status != 404 {
				t.Errorf("%s: status %d, want 404", c.name, ae.Status)
			}
		}
	}
	// A later source with artwork wins over an earlier failure.
	stub := &errStub{fanartStatus: 503, orderStub: orderStub{tmdbImages: `{"posters":[{"file_path":"/de.jpg","iso_639_1":"de","aspect_ratio":0.667}]}`}}
	if r, err := errParams(t, stub, "f,t").fetchBaseArtworkEx(moviePoster(), services.ImageSizeMedium); err != nil || r.Source != "t" {
		t.Errorf("failure then TMDB: got source=%q err=%v", r.Source, err)
	}
}

// With Textless on, Kitsu/MAL posters are "unknown": they take part in the
// textless pass at their list position, but never get the title logo.
func TestFetchBaseArtwork_KitsuInTextlessPass(t *testing.T) {
	stub := &errStub{orderStub: orderStub{tmdbImages: `{"posters":[{"file_path":"/xx.jpg","iso_639_1":null,"aspect_ratio":0.667}]}`, fanartLang: "00"}}
	p := errParams(t, stub, "k,t,f")
	p.Settings.Textless = true
	r, err := p.fetchBaseArtworkEx(kitsuMovie(), services.ImageSizeMedium)
	if err != nil || r.Source != "k" || !r.Textless || r.TitleLogoSafe {
		t.Fatalf("k first: got source=%q textless=%v safe=%v err=%v, want the Kitsu poster, not logo-safe", r.Source, r.Textless, r.TitleLogoSafe, err)
	}
	p = errParams(t, stub, "t,k,f")
	p.Settings.Textless = true
	r, err = p.fetchBaseArtworkEx(kitsuMovie(), services.ImageSizeMedium)
	if err != nil || r.Source != "t" || !r.TitleLogoSafe {
		t.Fatalf("t first: got source=%q safe=%v err=%v, want the textless TMDB poster, logo-safe", r.Source, r.TitleLogoSafe, err)
	}
}
