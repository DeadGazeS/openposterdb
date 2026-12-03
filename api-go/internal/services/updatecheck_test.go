package services

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTestingSha(t *testing.T) {
	cases := map[string]string{
		"1.4.0-testing-abc1234":             "abc1234",
		"1.4.0":                             "",
		"dev":                               "",
		"1.4.0-feat-artwork-rework-abc1234": "",
		"1.4.0-testing-ABC1234":             "",
	}
	for in, want := range cases {
		if got := testingSha(in); got != want {
			t.Errorf("testingSha(%q) = %q, want %q", in, got, want)
		}
	}
}

// updateFixture fakes GitHub and GHCR. compare/commits/token/manifest hold the
// canned answers; calls counts every request.
type updateFixture struct {
	compareStatus int
	compareBody   string
	headSha       string
	manifestCode  int
	calls         atomic.Int32
	sawBearer     atomic.Bool
}

func (f *updateFixture) start(t *testing.T) *UpdateChecker {
	t.Helper()
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if r.Header.Get("User-Agent") == "" {
			t.Errorf("GitHub request without User-Agent")
		}
		switch {
		case strings.Contains(r.URL.Path, "/compare/abc1234...testing"):
			w.WriteHeader(f.compareStatus)
			w.Write([]byte(f.compareBody))
		case strings.HasSuffix(r.URL.Path, "/commits/testing"):
			w.Write([]byte(`{"sha":"` + f.headSha + `"}`))
		default:
			t.Errorf("unexpected GitHub path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(gh.Close)
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		switch {
		case r.URL.Path == "/token":
			if r.URL.Query().Get("scope") != "repository:deadgazes/openposterdb:pull" {
				t.Errorf("token scope = %q", r.URL.Query().Get("scope"))
			}
			w.Write([]byte(`{"token":"tok"}`))
		case strings.HasPrefix(r.URL.Path, "/v2/deadgazes/openposterdb/manifests/"):
			if r.Method != http.MethodHead {
				t.Errorf("manifest request used %s, want HEAD", r.Method)
			}
			if r.Header.Get("Authorization") == "Bearer tok" {
				f.sawBearer.Store(true)
			}
			if tag := strings.TrimPrefix(r.URL.Path, "/v2/deadgazes/openposterdb/manifests/"); tag != f.headSha[:7] {
				t.Errorf("manifest tag = %q, want %q", tag, f.headSha[:7])
			}
			w.WriteHeader(f.manifestCode)
		default:
			t.Errorf("unexpected registry path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(reg.Close)
	u := NewUpdateChecker(http.DefaultClient, "1.4.0-testing-abc1234")
	u.githubBase, u.registryBase = gh.URL, reg.URL
	return u
}

func newFixture() *updateFixture {
	return &updateFixture{
		compareStatus: 200,
		compareBody:   `{"status":"ahead","ahead_by":3}`,
		headSha:       "def5678901234567890123456789012345678901",
		manifestCode:  200,
	}
}

func TestUpdateCheckAvailableWhenAheadAndImageExists(t *testing.T) {
	f := newFixture()
	got := f.start(t).Check(t.Context())
	if !got.Available || got.Latest != "testing +3" || got.URL == "" {
		t.Fatalf("got %+v, want available 'testing +3' with a URL", got)
	}
	if !f.sawBearer.Load() {
		t.Error("manifest request did not carry the anonymous pull token")
	}
}

func TestUpdateCheckNotAvailableUntilImageIsBuilt(t *testing.T) {
	f := newFixture()
	f.manifestCode = 404
	if got := f.start(t).Check(t.Context()); got.Available {
		t.Fatalf("badge shown before the image exists: %+v", got)
	}
}

func TestUpdateCheckNotAvailableWhenNotAhead(t *testing.T) {
	for _, body := range []string{
		`{"status":"identical","ahead_by":0}`,
		`{"status":"behind","ahead_by":0}`,
		`{"status":"diverged","ahead_by":2}`,
	} {
		f := newFixture()
		f.compareBody = body
		if got := f.start(t).Check(t.Context()); got.Available {
			t.Errorf("%s: got %+v, want not available", body, got)
		}
	}
}

func TestUpdateCheckNotAvailableOnGitHubError(t *testing.T) {
	f := newFixture()
	f.compareStatus = 403 // rate limited
	if got := f.start(t).Check(t.Context()); got.Available {
		t.Fatalf("got %+v on a GitHub error", got)
	}
}

func TestUpdateCheckNoRequestsForNonTestingBuild(t *testing.T) {
	f := newFixture()
	u := f.start(t)
	u.version = "1.4.0"
	if got := u.Check(t.Context()); got.Available {
		t.Fatalf("got %+v for a release build", got)
	}
	if n := f.calls.Load(); n != 0 {
		t.Fatalf("%d outbound requests for a non-testing build", n)
	}
}

func TestUpdateCheckCachesSuccessAndFailureSeparately(t *testing.T) {
	f := newFixture()
	u := f.start(t)
	now := time.Now()
	u.now = func() time.Time { return now }

	u.Check(t.Context())
	first := f.calls.Load()
	u.Check(t.Context())
	if f.calls.Load() != first {
		t.Fatal("a second call within the cache time hit the network")
	}
	now = now.Add(updateCheckOKTTL + time.Second)
	u.Check(t.Context())
	if f.calls.Load() == first {
		t.Fatal("the cached answer never expired")
	}

	// A failure is remembered for a shorter time, not hammered on every call.
	f2 := newFixture()
	f2.compareStatus = 500
	u2 := f2.start(t)
	n2 := time.Now()
	u2.now = func() time.Time { return n2 }
	u2.Check(t.Context())
	c := f2.calls.Load()
	u2.Check(t.Context())
	if f2.calls.Load() != c {
		t.Fatal("a failed check was retried immediately")
	}
	n2 = n2.Add(updateCheckFailTTL + time.Second)
	u2.Check(t.Context())
	if f2.calls.Load() == c {
		t.Fatal("a failed check was never retried")
	}
}
