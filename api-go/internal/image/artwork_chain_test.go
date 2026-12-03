package image

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	apperr "openposterdb/internal/errors"
	"openposterdb/internal/services"
)

// orderStub serves TMDB /images with the given JSON, a fanart.tv movie poster
// list with the given language, and echoes image downloads.
type orderStub struct {
	tmdbImages string
	fanartLang string
	// fanartStatus, when set, is the fanart.tv API's answer (an outage);
	// fanartCalls counts the API requests.
	fanartStatus int
	fanartCalls  int
	// tmdbImagesStatus, when set, is TMDB's /images answer (an outage);
	// tmdbImagesCalls counts those requests.
	tmdbImagesStatus int
	tmdbImagesCalls  int
}

func (s *orderStub) RoundTrip(req *http.Request) (*http.Response, error) {
	host, path := req.URL.Host, req.URL.Path
	switch {
	case strings.Contains(host, "image.tmdb.org"):
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte("tmdb:" + path))}}, nil
	case strings.Contains(host, "webservice.fanart.tv"):
		s.fanartCalls++
		if s.fanartStatus != 0 {
			// Retry-After past the retry policy: no retries within one ask.
			return &http.Response{StatusCode: s.fanartStatus, Header: http.Header{"Retry-After": []string{"3600"}}, Body: nopCloser{bytes.NewReader(nil)}}, nil
		}
		return jsonResponse(`{"movieposter":[{"id":"f1","url":"https://assets.fanart.tv/p.jpg","lang":"` + s.fanartLang + `","likes":"1"}]}`), nil
	case strings.Contains(host, "assets.fanart.tv"):
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte("fanart:" + path))}}, nil
	case strings.Contains(path, "/images"):
		s.tmdbImagesCalls++
		if s.tmdbImagesStatus != 0 {
			return &http.Response{StatusCode: s.tmdbImagesStatus, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte("{}"))}}, nil
		}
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

// The language decides before the source order: the preferred language is
// asked of every source, then English and the original language (in the
// checkbox's order), and only then each source's own fallbacks.
func TestFetchBaseArtwork_LanguageRoundsAcrossSources(t *testing.T) {
	de := `{"posters":[{"file_path":"/de.jpg","iso_639_1":"de","aspect_ratio":0.667}]}`
	en := `{"posters":[{"file_path":"/en.jpg","iso_639_1":"en","aspect_ratio":0.667}]}`
	ja := `{"posters":[{"file_path":"/ja.jpg","iso_639_1":"ja","aspect_ratio":0.667}]}`
	cases := []struct {
		name       string
		tmdb       string
		fanartLang string
		order      string
		origFirst  bool
		want       string
	}{
		{"lower source with the language beats a higher source without", en, "de", "t,f", false, "fanart:/p.jpg"},
		{"higher source wins within one language", de, "de", "t,f", false, "tmdb:/t/p/w780/de.jpg"},
		{"English before original when off", ja, "en", "t,f", false, "fanart:/p.jpg"},
		{"original before English when on", ja, "en", "f,t", true, "tmdb:/t/p/w780/ja.jpg"},
		{"English across sources before original on a lower source", en, "ja", "f,t", false, "tmdb:/t/p/w780/en.jpg"},
		{"untagged only in the last round", `{"posters":[{"file_path":"/xx.jpg","iso_639_1":null,"aspect_ratio":0.667}]}`, "de", "t,f", false, "fanart:/p.jpg"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := orderParams(t, &orderStub{tmdbImages: c.tmdb, fanartLang: c.fanartLang}, c.order)
			p.Settings.OriginalLangFirst = c.origFirst
			b, err := p.fetchBaseArtwork(jaMovie(), services.ImageSizeMedium)
			if err != nil || string(b) != c.want {
				t.Fatalf("got %q %v, want %q", b, err, c.want)
			}
		})
	}
}

// The textless pass still comes first: a textless poster on any source beats a
// poster in the preferred language.
func TestFetchBaseArtwork_TextlessBeforeLanguageRounds(t *testing.T) {
	de := `{"posters":[{"file_path":"/de.jpg","iso_639_1":"de","aspect_ratio":0.667}]}`
	p := orderParams(t, &orderStub{tmdbImages: de, fanartLang: "00"}, "t,f")
	p.Settings.Textless = true
	r, err := p.fetchBaseArtworkEx(moviePoster(), services.ImageSizeMedium)
	if err != nil || string(r.Bytes) != "fanart:/p.jpg" || !r.Textless {
		t.Fatalf("got %q textless=%v err=%v, want the textless Fanart poster", r.Bytes, r.Textless, err)
	}
}

// A title resolved only through Kitsu/MAL gets the original-language round of
// the title it was cross-referenced to, like the same title by IMDb id does.
func TestFetchBaseArtwork_KitsuResolvedGetsOriginalLanguageRound(t *testing.T) {
	ja := `{"posters":[{"file_path":"/ja.jpg","iso_639_1":"ja","aspect_ratio":0.667}]}`
	p := orderParams(t, &orderStub{tmdbImages: ja, fanartLang: "00"}, "f,t")
	kitsu := &services.ResolvedID{SourceProvider: "kitsu", MediaType: services.MediaTypeMovie, RatingsTarget: jaMovie()}
	if got := p.languageRounds(kitsu); len(got) != 3 || got[2] != "ja" {
		t.Fatalf("rounds = %v, want [de en ja]", got)
	}
	b, err := p.fetchBaseArtwork(kitsu, services.ImageSizeMedium)
	if err != nil || string(b) != "tmdb:/t/p/w780/ja.jpg" {
		t.Fatalf("got %q %v, want the ja TMDB poster from the ja round", b, err)
	}
}

// A provider that fails is asked once per walk, not again in every language
// round and pass; the walk still ends with its error when nothing else has art.
func TestFetchBaseArtwork_FailedSourceAskedOncePerWalk(t *testing.T) {
	none := `{"posters":[]}`
	stub := &orderStub{tmdbImages: none, fanartStatus: 503}
	p := orderParams(t, stub, "f")
	p.Settings.Textless = true
	// One ask, for the baseline (the client may retry within it).
	if _, _, err := p.artworkFromSource(services.ArtworkFanart, jaMovie(), jaMovie(), services.ImageSizeMedium, true); err == nil {
		t.Fatal("want the outage as an error")
	}
	perAsk := stub.fanartCalls
	stub.fanartCalls = 0

	p = orderParams(t, stub, "f")
	p.Settings.Textless = true
	_, err := p.fetchBaseArtworkEx(jaMovie(), services.ImageSizeMedium)
	if err == nil {
		t.Fatal("want the upstream error when no source has art")
	}
	if stub.fanartCalls != perAsk {
		t.Errorf("fanart.tv asked %d times in one walk, want %d (one ask)", stub.fanartCalls, perAsk)
	}
}

// In the English round of an English key, TMDB's main poster (poster_path)
// wins over a higher-voted English image when the list tags it English, as it
// did before the rounds; a main poster in another language isn't taken there.
func TestFetchBaseArtwork_MainPosterInItsLanguageRound(t *testing.T) {
	images := `{"posters":[
		{"file_path":"/top.jpg","iso_639_1":"en","vote_average":9,"aspect_ratio":0.667},
		{"file_path":"/default.jpg","iso_639_1":"en","vote_average":1,"aspect_ratio":0.667}]}`
	p := orderParams(t, &orderStub{tmdbImages: images}, "t")
	p.Settings.Lang = "en"
	b, err := p.fetchBaseArtwork(moviePoster(), services.ImageSizeMedium)
	if err != nil || string(b) != "tmdb:/t/p/w780/default.jpg" {
		t.Fatalf("got %q %v, want the main poster", b, err)
	}

	jaMain := `{"posters":[
		{"file_path":"/top.jpg","iso_639_1":"en","vote_average":9,"aspect_ratio":0.667},
		{"file_path":"/default.jpg","iso_639_1":"ja","vote_average":1,"aspect_ratio":0.667}]}`
	p = orderParams(t, &orderStub{tmdbImages: jaMain}, "t")
	p.Settings.Lang = "en"
	b, err = p.fetchBaseArtwork(moviePoster(), services.ImageSizeMedium)
	if err != nil || string(b) != "tmdb:/t/p/w780/top.jpg" {
		t.Fatalf("got %q %v, want the top English poster (the main one is Japanese)", b, err)
	}
}

// Q4: with Textless on and no textless poster anywhere, the higher-ranked of
// TMDB and Fanart.tv gives the English poster.
func TestFetchBaseArtwork_TextlessEnglishFallbackFollowsOrder(t *testing.T) {
	en := `{"posters":[{"file_path":"/en.jpg","iso_639_1":"en","aspect_ratio":0.667}]}`
	for order, want := range map[string]string{"t,f": "tmdb:/t/p/w780/en.jpg", "f,t": "fanart:/p.jpg"} {
		p := orderParams(t, &orderStub{tmdbImages: en, fanartLang: "en"}, order)
		p.Settings.Textless = true
		r, err := p.fetchBaseArtworkEx(moviePoster(), services.ImageSizeMedium)
		if err != nil || string(r.Bytes) != want || r.Textless {
			t.Errorf("%s: got %q textless=%v err=%v, want %q", order, r.Bytes, r.Textless, err, want)
		}
	}
}

func fastTMDBRetry(t *testing.T) {
	t.Helper()
	saved := services.TMDBAPIRetry
	services.TMDBAPIRetry.BaseDelay, services.TMDBAPIRetry.MaxDelay = time.Millisecond, time.Millisecond
	t.Cleanup(func() { services.TMDBAPIRetry = saved })
}

// A TMDB image list that fails is an outage like any other source's: asked
// once per walk, and the walk's failure when nothing has art.
func TestFetchBaseArtwork_FailedTMDBAskedOncePerWalk(t *testing.T) {
	fastTMDBRetry(t)
	stub := &orderStub{tmdbImagesStatus: 503}
	p := orderParams(t, stub, "t")
	p.Settings.Textless = true
	if _, _, err := p.artworkFromSource(services.ArtworkTMDB, jaMovie(), jaMovie(), services.ImageSizeMedium, true); err == nil {
		t.Fatal("want the TMDB outage as an error")
	}
	perAsk := stub.tmdbImagesCalls
	stub.tmdbImagesCalls = 0

	p = orderParams(t, stub, "t")
	p.Settings.Textless = true
	p.Kind = "logo" // no poster_path fallback: nothing has art
	_, err := p.fetchBaseArtworkEx(jaMovie(), services.ImageSizeMedium)
	if err == nil || services.IsIDNotFound(err) {
		t.Fatalf("got %v, want the TMDB outage, not 'no artwork'", err)
	}
	if stub.tmdbImagesCalls != perAsk {
		t.Errorf("TMDB /images asked %d times in one walk, want %d (one ask)", stub.tmdbImagesCalls, perAsk)
	}
}

// A title logo lookup whose TMDB image list failed is a failure, not "no
// logo": the poster is kept stale and gets its logo later.
func TestFetchTitleLogo_TMDBDownIsAFailure(t *testing.T) {
	fastTMDBRetry(t)
	p := orderParams(t, &orderStub{tmdbImagesStatus: 503}, "t")
	if logo, failed := p.fetchTitleLogo(moviePoster(), services.ImageSizeMedium); logo != nil || !failed {
		t.Errorf("TMDB down: logo=%v failed=%v, want failed", logo != nil, failed)
	}
}

// Every source off: no provider is asked, and the error says why (a 422,
// shown on the error image, not remembered as "no artwork for this title").
func TestFetchBaseArtwork_NoSourceOn(t *testing.T) {
	stub := &orderStub{tmdbImages: `{"posters":[{"file_path":"/de.jpg","iso_639_1":"de","aspect_ratio":0.667}]}`}
	p := orderParams(t, stub, "none")
	_, err := p.fetchBaseArtworkEx(kitsuMovie(), services.ImageSizeMedium)
	var ae *apperr.AppError
	if !errors.As(err, &ae) || ae.Status != http.StatusUnprocessableEntity {
		t.Fatalf("got %v, want a 422", err)
	}
	if got := ErrorImageMessage(err); got != "No artwork source is on" {
		t.Errorf("error image text %q", got)
	}
	if stub.tmdbImagesCalls != 0 {
		t.Errorf("TMDB asked %d times", stub.tmdbImagesCalls)
	}
	// Episodes too: they only ever come from TMDB, but "none" means none.
	p.Kind = "episode"
	_, err = p.fetchBaseArtworkEx(moviePoster(), services.ImageSizeMedium)
	if !errors.As(err, &ae) || ae.Status != http.StatusUnprocessableEntity {
		t.Fatalf("episode: got %v, want a 422", err)
	}
}
