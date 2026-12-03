package image

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"openposterdb/internal/services"
)

type statusRT int

func (s statusRT) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: int(s), Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte(`{}`))}}, nil
}

// The title list goes to the service as JSON: never null (the service would
// refuse it), and a failed name lookup holds the check back (its verdict is
// stored for good).
func TestTextCheckTitles(t *testing.T) {
	saved := services.KitsuRetry
	services.KitsuRetry.BaseDelay, services.KitsuRetry.MaxDelay = time.Millisecond, time.Millisecond
	t.Cleanup(func() { services.KitsuRetry = saved })
	p := errParams(t, &errStub{}, "k,t")
	r := kitsuMovie()
	r.Title = nil
	r.RatingsTarget = nil

	p.Kitsu = nil
	titles, complete := p.textCheckTitles(r)
	if raw, _ := json.Marshal(titles); string(raw) != "[]" || !complete {
		t.Errorf("no names: got %s complete=%v, want [] and complete", raw, complete)
	}

	p.Kitsu = services.NewKitsuClient(&http.Client{Transport: statusRT(http.StatusServiceUnavailable)})
	if _, complete := p.textCheckTitles(r); complete {
		t.Error("Kitsu failing: the title list must count as incomplete")
	}

	p.Kitsu = services.NewKitsuClient(&http.Client{Transport: statusRT(http.StatusNotFound)})
	if _, complete := p.textCheckTitles(r); !complete {
		t.Error("Kitsu answering 'not found' is a complete answer")
	}
}

// A logo lookup that failed (provider down) is told apart from "no logo", so
// the poster rendered without it is kept stale and gets the logo later.
func TestFetchTitleLogo_FailureVersusNoLogo(t *testing.T) {
	saved := services.FanartRetry
	services.FanartRetry.BaseDelay, services.FanartRetry.MaxDelay = time.Millisecond, time.Millisecond
	t.Cleanup(func() { services.FanartRetry = saved })
	down := &errStub{fanartStatus: http.StatusBadGateway}
	down.tmdbImages = `{"logos":[]}`
	if logo, failed := errParams(t, down, "t,f").fetchTitleLogo(moviePoster(), services.ImageSizeMedium); logo != nil || !failed {
		t.Errorf("Fanart.tv down, TMDB without logo: logo=%v failed=%v, want failed", logo != nil, failed)
	}
	none := &errStub{}
	none.tmdbImages = `{"logos":[]}`
	if logo, failed := errParams(t, none, "t").fetchTitleLogo(moviePoster(), services.ImageSizeMedium); logo != nil || failed {
		t.Errorf("no logo anywhere: logo=%v failed=%v, want neither", logo != nil, failed)
	}
}

type translationsRT struct {
	body   string
	status int
}

func (s translationsRT) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, "/translations") {
		return &http.Response{StatusCode: s.status, Header: http.Header{"Content-Type": {"application/json"}}, Body: nopCloser{bytes.NewReader([]byte(s.body))}}, nil
	}
	return jsonResponse(`{}`), nil
}

// A poster in the request language shows TMDB's translated title, not the
// English display name: the check looks for it too.
func TestTextCheckTitles_TMDBTranslation(t *testing.T) {
	const body = `{"translations":[
		{"iso_639_1":"fr","iso_3166_1":"FR","data":{"title":"Le Parrain","name":""}},
		{"iso_639_1":"de","iso_3166_1":"DE","data":{"title":"Der Pate","name":""}}]}`
	p := errParams(t, &errStub{}, "t")
	p.TMDB = services.NewTmdbClient("k", &http.Client{Transport: translationsRT{body: body, status: 200}})
	r := moviePoster()
	en := "The Godfather"
	r.Title = &en
	r.OriginalLanguage = "fr"

	titles, complete := p.textCheckTitles(r)
	if !complete || strings.Join(titles, "|") != "The Godfather|Der Pate|Le Parrain" {
		t.Errorf("got %v complete=%v, want the English title plus the German and French ones", titles, complete)
	}

	// English needs no translation call.
	p.Settings.Lang = "en"
	r.OriginalLanguage = ""
	p.TMDB = services.NewTmdbClient("k", &http.Client{Transport: translationsRT{body: `{}`, status: 500}})
	if titles, complete := p.textCheckTitles(r); !complete || len(titles) != 1 {
		t.Errorf("English: got %v complete=%v", titles, complete)
	}

	// A failing lookup holds the check back; "not found" doesn't.
	p.Settings.Lang = "de"
	p.TMDB = services.NewTmdbClient("k", &http.Client{Transport: translationsRT{body: `{}`, status: 404}})
	if _, complete := p.textCheckTitles(r); !complete {
		t.Error("404 on translations is a complete answer")
	}
	saved := services.TMDBAPIRetry
	services.TMDBAPIRetry.MaxRetries = 0
	t.Cleanup(func() { services.TMDBAPIRetry = saved })
	p.TMDB = services.NewTmdbClient("k", &http.Client{Transport: translationsRT{body: `{}`, status: 500}})
	if _, complete := p.textCheckTitles(r); complete {
		t.Error("translations failing: the title list must count as incomplete")
	}
}

// countingTranslationsRT answers /translations with status and counts the calls.
type countingTranslationsRT struct {
	status int
	calls  *int
}

func (s countingTranslationsRT) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, "/translations") {
		*s.calls++
		return &http.Response{StatusCode: s.status, Header: http.Header{"Content-Type": {"application/json"}}, Body: nopCloser{bytes.NewReader([]byte(`{}`))}}, nil
	}
	return jsonResponse(`{}`), nil
}

// The title lookups run on the render path: a failed one holds the poster back
// for the retry wait (the next render doesn't wait on the same failure), and a
// poster the checker wouldn't queue anyway costs no lookup at all.
func TestQueueTextCheck_TitleLookupFailureIsNotRepeated(t *testing.T) {
	saved := services.TMDBAPIRetry
	services.TMDBAPIRetry.MaxRetries = 0
	t.Cleanup(func() { services.TMDBAPIRetry = saved })
	calls := 0
	p := errParams(t, &errStub{}, "t")
	p.TMDB = services.NewTmdbClient("k", &http.Client{Transport: countingTranslationsRT{status: 500, calls: &calls}})
	r := moviePoster()
	r.OriginalLanguage = "fr"
	checker := services.NewTextChecker("http://127.0.0.1:9", nil, t.TempDir(), &http.Client{Timeout: time.Second})
	t.Cleanup(checker.Close)
	job := services.TextJob{URL: "https://img.example/p.jpg", Bytes: []byte("x"), Profile: services.TextProfileGeneral}

	p.queueTextCheck(checker, r, job)
	if calls == 0 {
		t.Fatal("expected a translation lookup on the first render")
	}
	first := calls
	p.queueTextCheck(checker, r, job)
	if calls != first {
		t.Errorf("failed title lookup repeated on the next render: %d calls, want %d", calls, first)
	}
	if checker.WouldQueue(job.URL, job.Profile) {
		t.Error("poster with incomplete titles must wait for the retry")
	}
}
