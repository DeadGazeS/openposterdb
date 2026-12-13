package image

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"openposterdb/internal/services"
)

// landscapeParams is orderParams for the landscape kind.
func landscapeParams(t *testing.T, stub *orderStub, order, lang string) ServeParams {
	t.Helper()
	p := orderParams(t, stub, order)
	p.Kind = "landscape"
	p.Settings.Lang = lang
	return p
}

func wantFile(t *testing.T, label string, b []byte, err error, file string) {
	t.Helper()
	if err != nil || !strings.HasPrefix(string(b), "tmdb:") || !strings.HasSuffix(string(b), file) {
		t.Fatalf("%s: got %q %v, want TMDB %s", label, b, err, file)
	}
}

const landscapeBackdrops = `{"backdrops":[
	{"file_path":"/untagged.jpg","iso_639_1":null,"vote_average":9,"aspect_ratio":1.778},
	{"file_path":"/de.jpg","iso_639_1":"de","vote_average":5,"aspect_ratio":1.778},
	{"file_path":"/en.jpg","iso_639_1":"en","vote_average":7,"aspect_ratio":1.778}]}`

// A landscape prefers a backdrop with text in the requested language, then
// English; the backdrop kind keeps the untagged one first.
func TestLandscape_PrefersBackdropWithTextInLanguage(t *testing.T) {
	b, err := landscapeParams(t, &orderStub{tmdbImages: landscapeBackdrops}, "t", "de").fetchBaseArtwork(moviePoster(), services.ImageSizeMedium)
	wantFile(t, "landscape de", b, err, "/de.jpg")

	b, err = landscapeParams(t, &orderStub{tmdbImages: landscapeBackdrops}, "t", "fr").fetchBaseArtwork(moviePoster(), services.ImageSizeMedium)
	wantFile(t, "landscape fr", b, err, "/en.jpg")

	p := landscapeParams(t, &orderStub{tmdbImages: landscapeBackdrops}, "t", "de")
	p.Kind = "backdrop"
	if got := p.languageRounds(moviePoster()); len(got) != 0 {
		t.Errorf("backdrop rounds = %v, want none", got)
	}
	b, err = p.fetchBaseArtwork(moviePoster(), services.ImageSizeMedium)
	wantFile(t, "backdrop de", b, err, "/untagged.jpg")
}

// Without a backdrop tagged in a round language, the last round gives the
// untagged backdrop, as for the backdrop kind. Both images are untagged:
// null and "xx" (TMDB's no-language tag) alike; /b.jpg wins on its votes.
func TestLandscape_FallsBackToUntaggedWhenNoTextedBackdrop(t *testing.T) {
	images := `{"backdrops":[
		{"file_path":"/a.jpg","iso_639_1":null,"vote_average":3,"aspect_ratio":1.778},
		{"file_path":"/b.jpg","iso_639_1":"xx","vote_average":8,"aspect_ratio":1.778}]}`
	b, err := landscapeParams(t, &orderStub{tmdbImages: images}, "t", "de").fetchBaseArtwork(moviePoster(), services.ImageSizeMedium)
	wantFile(t, "untagged only", b, err, "/b.jpg")
}

// Kitsu/MAL have no language tags: in a landscape's language rounds they are
// not asked, whatever kitsu_mal_round says, so a lower TMDB backdrop with text
// beats a higher-ranked Kitsu cover.
func TestLandscape_KitsuMALOnlyInLastRound(t *testing.T) {
	en := `{"backdrops":[{"file_path":"/en.jpg","iso_639_1":"en","vote_average":5,"aspect_ratio":1.778}]}`
	for _, round := range []string{"", services.KitsuMALAll} {
		stub := &errStub{orderStub: orderStub{tmdbImages: en}}
		p := errParams(t, stub, "k,t")
		p.Kind = "landscape"
		p.Settings.KitsuMALRound = round
		title := kitsuMovie()
		cover := "https://media.kitsu.app/cover.jpg"
		title.DirectCoverURL = &cover
		r, err := p.fetchBaseArtworkEx(title, services.ImageSizeMedium)
		if err != nil || r.Source != services.ArtworkTMDB || !strings.HasSuffix(string(r.Bytes), "/en.jpg") {
			t.Fatalf("kitsu_mal_round %q: got %q source=%q err=%v, want TMDB's en backdrop", round, r.Bytes, r.Source, err)
		}
	}
	// Nothing tagged anywhere: the Kitsu cover in the last round.
	stub := &errStub{orderStub: orderStub{tmdbImages: `{"backdrops":[]}`}}
	p := errParams(t, stub, "k,t")
	p.Kind = "landscape"
	title := kitsuMovie()
	cover := "https://media.kitsu.app/cover.jpg"
	title.DirectCoverURL = &cover
	r, err := p.fetchBaseArtworkEx(title, services.ImageSizeMedium)
	if err != nil || string(r.Bytes) != "kitsu:/cover.jpg" {
		t.Fatalf("no tagged backdrop: got %q source=%q err=%v, want the Kitsu cover", r.Bytes, r.Source, err)
	}
}

// original_lang_first orders the English and original-language rounds.
func TestLandscape_OriginalLangFirstOrder(t *testing.T) {
	images := `{"backdrops":[
		{"file_path":"/ja.jpg","iso_639_1":"ja","vote_average":5,"aspect_ratio":1.778},
		{"file_path":"/en.jpg","iso_639_1":"en","vote_average":5,"aspect_ratio":1.778}]}`
	p := landscapeParams(t, &orderStub{tmdbImages: images}, "t", "de")
	p.Settings.OriginalLangFirst = true
	b, err := p.fetchBaseArtwork(jaMovie(), services.ImageSizeMedium)
	wantFile(t, "original first", b, err, "/ja.jpg")

	p = landscapeParams(t, &orderStub{tmdbImages: images}, "t", "de")
	b, err = p.fetchBaseArtwork(jaMovie(), services.ImageSizeMedium)
	wantFile(t, "English first", b, err, "/en.jpg")
}

// Fanart.tv backgrounds in the round language count for a landscape; the
// backdrop kind keeps the textless one.
func TestLandscape_FanartBackgroundInLanguage(t *testing.T) {
	stub := &landscapeFanartStub{}
	p := orderParams(t, &stub.orderStub, "f")
	p.Fanart = services.NewFanartClient([]string{"k"}, &http.Client{Transport: stub})
	p.Kind = "landscape"
	b, err := p.fetchBaseArtwork(moviePoster(), services.ImageSizeMedium)
	if err != nil || string(b) != "fanart:/de.jpg" {
		t.Fatalf("landscape: got %q %v, want the German background", b, err)
	}
	p = orderParams(t, &stub.orderStub, "f")
	p.Fanart = services.NewFanartClient([]string{"k"}, &http.Client{Transport: stub})
	p.Kind = "backdrop"
	b, err = p.fetchBaseArtwork(moviePoster(), services.ImageSizeMedium)
	if err != nil || string(b) != "fanart:/none.jpg" {
		t.Fatalf("backdrop: got %q %v, want the textless background", b, err)
	}
}

// landscapeFanartStub serves fanart.tv movie backgrounds: a textless one
// ("00", most liked) and a German one.
type landscapeFanartStub struct{ orderStub }

func (s *landscapeFanartStub) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.Contains(req.URL.Host, "webservice.fanart.tv") {
		return jsonResponse(`{"moviebackground":[
			{"id":"b0","url":"https://assets.fanart.tv/none.jpg","lang":"00","likes":"9"},
			{"id":"b1","url":"https://assets.fanart.tv/de.jpg","lang":"de","likes":"1"}]}`), nil
	}
	return s.orderStub.RoundTrip(req)
}

// landscapeTVDBStub serves a TheTVDB movie record with an untagged background
// (most liked) and a German one, and the image files; TMDB has only an
// untagged backdrop.
type landscapeTVDBStub struct{ errStub }

func (s *landscapeTVDBStub) RoundTrip(req *http.Request) (*http.Response, error) {
	switch {
	case req.URL.Host == "tvdb.test" && req.URL.Path == "/login":
		return jsonResponse(`{"data":{"token":"t"}}`), nil
	case req.URL.Host == "tvdb.test":
		return jsonResponse(`{"data":{"id":77,"name":"X","artworks":[
			{"id":1,"image":"https://artworks.thetvdb.com/none.jpg","type":15,"language":null,"score":10},
			{"id":2,"image":"https://artworks.thetvdb.com/de.jpg","type":15,"language":"deu","score":1}]}}`), nil
	case req.URL.Host == "artworks.thetvdb.com":
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte("tvdb:" + req.URL.Path))}}, nil
	}
	return s.errStub.RoundTrip(req)
}

// A TheTVDB background in the round language beats a higher-ranked source's
// untagged backdrop for a landscape (language before source rank); the
// backdrop kind keeps TMDB's untagged one.
func TestLandscape_TVDBBackgroundInLanguage(t *testing.T) {
	params := func(kind string) ServeParams {
		stub := &landscapeTVDBStub{errStub{orderStub: orderStub{tmdbImages: `{"backdrops":[
			{"file_path":"/untagged.jpg","iso_639_1":null,"vote_average":9,"aspect_ratio":1.778}]}`}}}
		p := errParams(t, &stub.errStub, "t,v")
		p.TVDB = services.NewTVDBClient("k", &http.Client{Transport: stub})
		p.TVDB.BaseURL = "https://tvdb.test"
		p.Kind = kind
		p.Settings.Lang = "de"
		return p
	}
	b, err := params("landscape").fetchBaseArtwork(tvdbMovie(), services.ImageSizeMedium)
	if err != nil || string(b) != "tvdb:/de.jpg" {
		t.Fatalf("landscape: got %q %v, want TheTVDB's German background", b, err)
	}
	b, err = params("backdrop").fetchBaseArtwork(tvdbMovie(), services.ImageSizeMedium)
	wantFile(t, "backdrop", b, err, "/untagged.jpg")
}
