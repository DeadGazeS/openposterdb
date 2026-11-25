package image

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"openposterdb/internal/services"
)

// orderStub serves TMDB /images with the given JSON, a fanart.tv movie poster
// list with the given language, and echoes image downloads.
type orderStub struct {
	tmdbImages string
	fanartLang string
}

func (s *orderStub) RoundTrip(req *http.Request) (*http.Response, error) {
	host, path := req.URL.Host, req.URL.Path
	switch {
	case strings.Contains(host, "image.tmdb.org"):
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte("tmdb:" + path))}}, nil
	case strings.Contains(host, "webservice.fanart.tv"):
		return jsonResponse(`{"movieposter":[{"id":"f1","url":"https://assets.fanart.tv/p.jpg","lang":"` + s.fanartLang + `","likes":"1"}]}`), nil
	case strings.Contains(host, "assets.fanart.tv"):
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte("fanart:" + path))}}, nil
	case strings.Contains(path, "/images"):
		return jsonResponse(s.tmdbImages), nil
	}
	return jsonResponse(`{}`), nil
}

func orderParams(t *testing.T, stub *orderStub, order string) ServeParams {
	t.Helper()
	client := &http.Client{Transport: stub}
	s := services.DefaultRenderSettings()
	s.Lang = "de"
	s.ArtworkOrder = order
	return ServeParams{
		Context:  context.Background(),
		TMDB:     services.NewTmdbClient("k", client),
		Fanart:   services.NewFanartClient([]string{"k"}, client),
		Kind:     "poster",
		Settings: &s,
		CacheDir: t.TempDir(),
	}
}

func jaMovie() *services.ResolvedID {
	r := moviePoster()
	r.OriginalLanguage = "ja"
	return r
}

// With Textless on, every source is asked for a textless poster before any
// poster with text is used.
func TestFetchBaseArtwork_TextlessAskedOfEverySourceFirst(t *testing.T) {
	// TMDB has only a German poster; Fanart.tv has a textless one.
	stub := &orderStub{tmdbImages: `{"posters":[{"file_path":"/de.jpg","iso_639_1":"de","aspect_ratio":0.667}]}`, fanartLang: "00"}
	p := orderParams(t, stub, "t,f,v")
	p.Settings.Textless = true
	r, err := p.fetchBaseArtworkEx(moviePoster(), services.ImageSizeMedium)
	if err != nil || string(r.Bytes) != "fanart:/p.jpg" || !r.Textless || r.Source != "f" {
		t.Fatalf("got %q textless=%v source=%q err=%v, want the textless Fanart poster", r.Bytes, r.Textless, r.Source, err)
	}

	// Nobody has a textless poster: the TMDB poster with text, not flagged textless.
	stub = &orderStub{tmdbImages: stub.tmdbImages, fanartLang: "en"} // fresh clients: Fanart caches its answers
	p = orderParams(t, stub, "t,f,v")
	p.Settings.Textless = true
	r, err = p.fetchBaseArtworkEx(moviePoster(), services.ImageSizeMedium)
	if err != nil || string(r.Bytes) != "tmdb:/t/p/w780/de.jpg" || r.Textless || r.Source != "t" {
		t.Fatalf("got %q textless=%v source=%q err=%v, want the TMDB German poster with text", r.Bytes, r.Textless, r.Source, err)
	}
}

// The source order decides who is asked first, and a source that is off is
// never asked, TMDB's default poster included.
func TestFetchBaseArtwork_SourceOrderAndOff(t *testing.T) {
	stub := &orderStub{tmdbImages: `{"posters":[{"file_path":"/de.jpg","iso_639_1":"de","aspect_ratio":0.667}]}`, fanartLang: "de"}
	if b, err := orderParams(t, stub, "f,t,v").fetchBaseArtwork(moviePoster(), services.ImageSizeMedium); err != nil || string(b) != "fanart:/p.jpg" {
		t.Fatalf("f first: got %q %v", b, err)
	}
	if b, err := orderParams(t, stub, "t,f,v").fetchBaseArtwork(moviePoster(), services.ImageSizeMedium); err != nil || string(b) != "tmdb:/t/p/w780/de.jpg" {
		t.Fatalf("t first: got %q %v", b, err)
	}
	// Fanart only, and it has nothing: TMDB is off, so no artwork at all.
	stub.fanartLang = ""
	p := orderParams(t, stub, "f")
	p.Fanart = nil
	if b, err := p.fetchBaseArtwork(moviePoster(), services.ImageSizeMedium); err == nil {
		t.Fatalf("TMDB off and no Fanart client: got %q, want not found", b)
	}
}

// TMDB's "any image" step comes after every other enabled source.
func TestFetchBaseArtwork_TMDBDefaultComesLast(t *testing.T) {
	// /images has nothing; the default poster_path is the title's own poster.
	stub := &orderStub{tmdbImages: `{"posters":[]}`, fanartLang: "de"}
	p := orderParams(t, stub, "t,f,v")
	b, err := p.fetchBaseArtwork(moviePoster(), services.ImageSizeMedium)
	if err != nil || string(b) != "fanart:/p.jpg" {
		t.Fatalf("got %q %v, want Fanart before TMDB's default poster", b, err)
	}
	p.Fanart = nil
	if b, err = p.fetchBaseArtwork(moviePoster(), services.ImageSizeMedium); err != nil || string(b) != "tmdb:/t/p/w780/default.jpg" {
		t.Fatalf("got %q %v, want the default poster", b, err)
	}
}

// Original language before English: off keeps Preferred -> English -> Original.
func TestFetchBaseArtwork_OriginalLanguageFirst(t *testing.T) {
	images := `{"posters":[{"file_path":"/en.jpg","iso_639_1":"en","aspect_ratio":0.667},{"file_path":"/ja.jpg","iso_639_1":"ja","aspect_ratio":0.667}]}`
	stub := &orderStub{tmdbImages: images}
	p := orderParams(t, stub, "t")
	if b, err := p.fetchBaseArtwork(jaMovie(), services.ImageSizeMedium); err != nil || string(b) != "tmdb:/t/p/w780/en.jpg" {
		t.Fatalf("off: got %q %v, want English", b, err)
	}
	p.Settings.OriginalLangFirst = true
	if b, err := p.fetchBaseArtwork(jaMovie(), services.ImageSizeMedium); err != nil || string(b) != "tmdb:/t/p/w780/ja.jpg" {
		t.Fatalf("on: got %q %v, want the original language", b, err)
	}
}

// Episodes always come from TMDB, whatever the order says.
func TestFetchBaseArtwork_EpisodeAlwaysTMDB(t *testing.T) {
	stub := &orderStub{tmdbImages: `{}`, fanartLang: "en"}
	p := orderParams(t, stub, "f,v")
	p.Kind = "episode"
	still := "/still.jpg"
	r := &services.ResolvedID{TMDbID: 1, MediaType: services.MediaTypeEpisode, Episode: &services.EpisodeInfo{StillPath: &still}}
	if b, err := p.fetchBaseArtwork(r, services.ImageSizeMedium); err != nil || string(b) != "tmdb:/t/p/w780/still.jpg" {
		t.Fatalf("got %q %v, want the TMDB still", b, err)
	}
}
