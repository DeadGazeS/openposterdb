package image

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"openposterdb/internal/services"
)

// textCheckServer answers every check with the given verdict.
func textCheckServer(t *testing.T, verdict string) *services.TextChecker {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"verdict":"` + verdict + `","max_box_pct":1,"title_match":0,"version":"` + services.TextCheckVersion + `"}`))
	}))
	c := services.NewTextChecker(srv.URL, nil, "", srv.Client())
	services.SetTextChecker(c)
	t.Cleanup(func() { services.SetTextChecker(nil); c.Close(); srv.Close() })
	return c
}

func waitVerdict(t *testing.T, c *services.TextChecker, url string) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if _, ok := c.Verdict(context.Background(), url); ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no verdict arrived")
}

const kitsuPosterURL = "https://media.kitsu.app/poster.jpg"

// A Kitsu poster nobody checked yet is "unknown": it wins the textless pass at
// its list position and is queued; once the check found text on it, the walk
// moves it behind the other sources' textless posters.
func TestFetchBaseArtwork_TextCheckMovesPosterWithTextOut(t *testing.T) {
	c := textCheckServer(t, services.TextVerdictText)
	stub := &errStub{orderStub: orderStub{tmdbImages: `{"posters":[{"file_path":"/xx.jpg","iso_639_1":null,"aspect_ratio":0.667}]}`}}
	walk := func() artworkResult {
		p := errParams(t, stub, "k,t,f")
		p.Settings.Textless = true
		r, err := p.fetchBaseArtworkEx(kitsuMovie(), services.ImageSizeMedium)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := walk(); r.Source != "k" || r.TitleLogoSafe {
		t.Fatalf("unknown poster: source=%q safe=%v, want the Kitsu poster, not logo-safe", r.Source, r.TitleLogoSafe)
	}
	waitVerdict(t, c, kitsuPosterURL)
	if r := walk(); r.Source != "t" || !r.TitleLogoSafe {
		t.Fatalf("poster with text: source=%q safe=%v, want the textless TMDB poster", r.Source, r.TitleLogoSafe)
	}
	// With text on every textless candidate gone, the Kitsu poster is still the
	// second-pass fallback.
	stub2 := &errStub{orderStub: orderStub{tmdbImages: `{"posters":[]}`}}
	p := errParams(t, stub2, "k,t")
	p.Settings.Textless = true
	if r, err := p.fetchBaseArtworkEx(kitsuMovie(), services.ImageSizeMedium); err != nil || r.Source != "k" || r.Textless {
		t.Fatalf("no textless anywhere: source=%q textless=%v err=%v, want the Kitsu poster from the second pass", r.Source, r.Textless, err)
	}
}

// Only a poster the check found clean may carry the title logo, and only with
// "Also on Kitsu/MAL posters" on.
func TestFetchBaseArtwork_TitleLogoOnCleanKitsuPosterOnlyWhenAsked(t *testing.T) {
	c := textCheckServer(t, services.TextVerdictClean)
	stub := &errStub{}
	walk := func(optIn bool) artworkResult {
		p := errParams(t, stub, "k,t")
		p.Settings.Textless = true
		p.Settings.TitleLogoKitsuMAL = optIn
		r, err := p.fetchBaseArtworkEx(kitsuMovie(), services.ImageSizeMedium)
		if err != nil || r.Source != "k" {
			t.Fatalf("source=%q err=%v, want Kitsu", r.Source, err)
		}
		return r
	}
	if r := walk(true); r.TitleLogoSafe {
		t.Error("an unchecked poster must not get the title logo")
	}
	waitVerdict(t, c, kitsuPosterURL)
	if r := walk(false); r.TitleLogoSafe {
		t.Error("clean poster without the option: no title logo")
	}
	if r := walk(true); !r.TitleLogoSafe {
		t.Error("clean poster with the option: title logo allowed")
	}
}

// tvdbStub serves TheTVDB's login, a movie record with one untagged (textless)
// and one English poster, and the image files; the rest goes to the order stub.
type tvdbStub struct{ errStub }

func (s *tvdbStub) RoundTrip(req *http.Request) (*http.Response, error) {
	switch {
	case req.URL.Host == "tvdb.test" && req.URL.Path == "/login":
		return jsonResponse(`{"data":{"token":"t"}}`), nil
	case req.URL.Host == "tvdb.test":
		return jsonResponse(`{"data":{"id":77,"name":"X","artworks":[
			{"id":1,"image":"https://artworks.thetvdb.com/textless.jpg","type":14,"language":null,"score":10},
			{"id":2,"image":"https://artworks.thetvdb.com/en.jpg","type":14,"language":"eng","score":5}]}}`), nil
	case req.URL.Host == "artworks.thetvdb.com":
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte("tvdb:" + req.URL.Path))}}, nil
	}
	return s.errStub.RoundTrip(req)
}

// textCheckProfileServer answers every check with verdict, in the version of
// the profile asked for, and records the profiles it was asked with.
func textCheckProfileServer(t *testing.T, verdict string) (*services.TextChecker, *[]string) {
	t.Helper()
	var mu sync.Mutex
	profiles := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Profile string `json:"profile"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		profiles = append(profiles, req.Profile)
		mu.Unlock()
		version := services.TextCheckVersion
		if req.Profile == services.TextProfileGeneral {
			version = services.TextCheckVersionGeneral
		}
		w.Write([]byte(`{"verdict":"` + verdict + `","max_box_pct":1,"title_match":0,"version":"` + version + `"}`))
	}))
	c := services.NewTextChecker(srv.URL, nil, "", srv.Client())
	services.SetTextChecker(c)
	t.Cleanup(func() { services.SetTextChecker(nil); c.Close(); srv.Close() })
	return c, &profiles
}

func tvdbParams(t *testing.T) ServeParams {
	t.Helper()
	stub := &tvdbStub{errStub{orderStub: orderStub{tmdbImages: `{"posters":[{"file_path":"/xx.jpg","iso_639_1":null,"aspect_ratio":0.667}]}`}}}
	p := errParams(t, &stub.errStub, "v,t")
	client := &http.Client{Transport: stub}
	p.TVDB = services.NewTVDBClient("k", client)
	p.TVDB.BaseURL = "https://tvdb.test"
	p.Settings.Textless = true
	return p
}

func tvdbMovie() *services.ResolvedID {
	r := moviePoster()
	id := uint64(77)
	r.TVDBID = &id
	r.TitleKey = "tmdb:movie:278"
	return r
}

const tvdbTextlessURL = "https://artworks.thetvdb.com/textless.jpg"

func waitVerdictFor(t *testing.T, c *services.TextChecker, url, profile string) string {
	t.Helper()
	for i := 0; i < 300; i++ {
		if v, ok := c.VerdictFor(context.Background(), url, profile); ok {
			return v
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no verdict arrived")
	return ""
}

// A TheTVDB poster tagged textless is trusted until checked (title logo as
// before); once the "general" check found text on it, the textless pass moves
// on to the next source.
func TestFetchBaseArtwork_TextCheckMovesTVDBPosterWithTextOut(t *testing.T) {
	c, profiles := textCheckProfileServer(t, services.TextVerdictText)
	walk := func() artworkResult {
		r, err := tvdbParams(t).fetchBaseArtworkEx(tvdbMovie(), services.ImageSizeMedium)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := walk(); r.Source != "v" || !r.Textless || !r.TitleLogoSafe || string(r.Bytes) != "tvdb:/textless.jpg" {
		t.Fatalf("unchecked: source=%q textless=%v safe=%v bytes=%q, want TheTVDB's textless poster as before", r.Source, r.Textless, r.TitleLogoSafe, r.Bytes)
	}
	waitVerdictFor(t, c, tvdbTextlessURL, services.TextProfileGeneral)
	if r := walk(); r.Source != "t" || !r.Textless {
		t.Fatalf("poster with text: source=%q textless=%v, want TMDB's textless poster", r.Source, r.Textless)
	}
	if len(*profiles) != 1 || (*profiles)[0] != services.TextProfileGeneral {
		t.Fatalf("profiles asked: %v, want one general check", *profiles)
	}
}

// Any other verdict leaves the walk as it was: the poster keeps its title logo.
func TestFetchBaseArtwork_TVDBTextlessVerdictChangesNothing(t *testing.T) {
	c, _ := textCheckProfileServer(t, services.TextVerdictTextless)
	p := tvdbParams(t)
	if _, err := p.fetchBaseArtworkEx(tvdbMovie(), services.ImageSizeMedium); err != nil {
		t.Fatal(err)
	}
	waitVerdictFor(t, c, tvdbTextlessURL, services.TextProfileGeneral)
	if r, err := p.fetchBaseArtworkEx(tvdbMovie(), services.ImageSizeMedium); err != nil || r.Source != "v" || !r.TitleLogoSafe {
		t.Fatalf("source=%q safe=%v err=%v, want TheTVDB's poster with the title logo", r.Source, r.TitleLogoSafe, err)
	}
}

// An anime title's TheTVDB poster is checked with the anime profile; the
// second pass (posters with text) is not checked at all.
func TestFetchBaseArtwork_TVDBTextCheckProfileAndPass(t *testing.T) {
	c, profiles := textCheckProfileServer(t, services.TextVerdictClean)
	anime := tvdbMovie()
	mal := uint64(5)
	anime.MALID = &mal
	if _, err := tvdbParams(t).fetchBaseArtworkEx(anime, services.ImageSizeMedium); err != nil {
		t.Fatal(err)
	}
	waitVerdictFor(t, c, tvdbTextlessURL, services.TextProfileAnime)
	if len(*profiles) != 1 || (*profiles)[0] != services.TextProfileAnime {
		t.Fatalf("profiles asked: %v, want one anime check", *profiles)
	}
	p := tvdbParams(t)
	p.Settings.Textless = false
	if r, err := p.fetchBaseArtworkEx(tvdbMovie(), services.ImageSizeMedium); err != nil || r.Source != "v" {
		t.Fatalf("source=%q err=%v", r.Source, err)
	}
	time.Sleep(50 * time.Millisecond)
	if len(*profiles) != 1 {
		t.Fatalf("a poster outside the textless pass was checked: %v", *profiles)
	}
}

// remoteIDDownStub: TheTVDB's remote-id search fails (503), and counts.
type remoteIDDownStub struct {
	tvdbStub
	remoteCalls int
}

func (s *remoteIDDownStub) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host == "tvdb.test" && strings.HasPrefix(req.URL.Path, "/search/remoteid/") {
		s.remoteCalls++
		return &http.Response{StatusCode: 503, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte("{}"))}}, nil
	}
	return s.tvdbStub.RoundTrip(req)
}

// A failed TVDB id lookup is a TheTVDB outage: the source says so, and the
// walk doesn't ask again in every round.
func TestTVDBArtwork_RemoteIDFailureIsAnOutage(t *testing.T) {
	stub := &remoteIDDownStub{tvdbStub: tvdbStub{errStub{orderStub: orderStub{tmdbImages: `{"posters":[]}`}}}}
	p := errParams(t, &stub.errStub, "v")
	p.TVDB = services.NewTVDBClient("k", &http.Client{Transport: stub})
	p.TVDB.BaseURL = "https://tvdb.test"
	r := moviePoster()
	imdb := "tt0068646"
	r.IMDbID = &imdb
	if _, _, err := p.artworkFromSource(services.ArtworkTVDB, r, r, services.ImageSizeMedium, false); err == nil {
		t.Fatal("want the remote-id failure as an error")
	}
	stub.remoteCalls = 0
	p.TVDB = services.NewTVDBClient("k", &http.Client{Transport: stub})
	p.TVDB.BaseURL = "https://tvdb.test"
	p.Settings.Textless = true
	p.Kind = "logo"
	if _, err := p.fetchBaseArtworkEx(r, services.ImageSizeMedium); err == nil || services.IsIDNotFound(err) {
		t.Fatalf("got %v, want the TheTVDB outage", err)
	}
	if stub.remoteCalls != 1 {
		t.Errorf("remote-id asked %d times in one walk, want 1", stub.remoteCalls)
	}
}
