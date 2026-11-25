package image

import (
	"context"
	"net/http"
	"net/http/httptest"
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
	stub2 := &errStub{orderStub: orderStub{tmdbImages: `{"posters":[{"file_path":"/de.jpg","iso_639_1":"de","aspect_ratio":0.667}]}`}}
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
