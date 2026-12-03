package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// A service of another check version gives no verdict; the poster must back
// off like a failure instead of being sent again on every render.
func TestTextChecker_VersionMismatchBacksOff(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write([]byte(`{"verdict":"text","version":"other"}`))
	}))
	defer srv.Close()
	c := NewTextChecker(srv.URL, newTextCheckTestDB(t), t.TempDir(), srv.Client())
	defer c.Close()
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img")})
	waitFor(t, "the call", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return calls.Load() == 1 && !c.pending["u"]
	})
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img")})
	time.Sleep(50 * time.Millisecond)
	if n := calls.Load(); n != 1 {
		t.Errorf("calls = %d, want 1 (backoff after a version mismatch)", n)
	}
	if _, ok := c.Verdict(context.Background(), "u"); ok {
		t.Error("a result of another version must not be used")
	}
}

// Close must not wait for a hanging service or the queued checks.
func TestTextChecker_CloseDoesNotWaitForQueue(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	c := NewTextChecker(srv.URL, nil, "", srv.Client())
	for _, u := range []string{"a", "b", "c", "d"} {
		c.Enqueue(TextJob{URL: u, Bytes: []byte("img")})
	}
	time.Sleep(50 * time.Millisecond)
	done := make(chan struct{})
	go func() { c.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Close waited for the checks in the queue")
	}
}

// A poster the service refused itself (413 too big, 422 not an image) waits a
// day; a server error keeps the short retry.
func TestTextChecker_RejectedPosterWaitsADay(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   time.Duration
	}{
		{http.StatusRequestEntityTooLarge, textCheckRejectWait},
		{http.StatusUnprocessableEntity, textCheckRejectWait},
		{http.StatusBadRequest, textCheckRejectWait},
		{http.StatusInternalServerError, textCheckRetryWait},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, `{"error":"x"}`, tc.status)
		}))
		c := NewTextChecker(srv.URL, nil, "", srv.Client())
		start := time.Now()
		c.Enqueue(TextJob{URL: "u", Bytes: []byte("img")})
		waitFor(t, "the backoff", func() bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			return !c.retry["u"].IsZero()
		})
		c.mu.Lock()
		got := c.retry["u"].Sub(start)
		c.mu.Unlock()
		if got < tc.want-time.Minute || got > tc.want+time.Minute {
			t.Errorf("status %d: retry after %v, want about %v", tc.status, got, tc.want)
		}
		if c.Status(context.Background()).Slow {
			t.Errorf("status %d must not count as slow", tc.status)
		}
		c.Close()
		srv.Close()
	}
}

// The service's "time cap" answer marks the check as slow for the settings.
func TestTextChecker_TimeCapMarksSlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Write([]byte(`{"ok":true}`))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(`{"error":"time cap","capped":true}`))
	}))
	defer srv.Close()
	c := NewTextChecker(srv.URL, nil, "", srv.Client())
	defer c.Close()
	if c.Status(context.Background()).Slow {
		t.Fatal("not slow before any check")
	}
	c.Enqueue(TextJob{URL: "u", Bytes: []byte("img")})
	waitFor(t, "the slow flag", func() bool { return c.Status(context.Background()).Slow })
	c.mu.Lock()
	wait := time.Until(c.retry["u"])
	c.mu.Unlock()
	if wait > textCheckRetryWait {
		t.Errorf("a timed-out check retries after %v, want the short retry", wait)
	}
}

// Defer holds a poster back like a failed check; WouldQueue tells a render
// whether collecting the poster's titles is worth it.
func TestTextChecker_DeferAndWouldQueue(t *testing.T) {
	c := NewTextChecker("http://127.0.0.1:9", nil, t.TempDir(), &http.Client{Timeout: time.Second})
	t.Cleanup(c.Close)
	if !c.WouldQueue("u", TextProfileAnime) {
		t.Fatal("unknown poster: should queue")
	}
	c.Defer("u", TextProfileAnime)
	if c.WouldQueue("u", TextProfileAnime) {
		t.Error("deferred poster: should wait")
	}
	if !c.WouldQueue("u", TextProfileGeneral) {
		t.Error("the other profile is a separate check")
	}
	c.mu.Lock()
	c.known[textCheckKey("k", TextProfileAnime)] = TextVerdictClean
	c.mu.Unlock()
	if c.WouldQueue("k", TextProfileAnime) {
		t.Error("known verdict: nothing to queue")
	}
}

// known and retry stay bounded: the DB holds every verdict, the maps only
// spare it the lookups.
func TestTextChecker_MapsBounded(t *testing.T) {
	c := NewTextChecker("http://127.0.0.1:9", nil, t.TempDir(), &http.Client{Timeout: time.Second})
	t.Cleanup(c.Close)
	for i := 0; i < textCheckMapMax+100; i++ {
		u := "u" + strconv.Itoa(i)
		c.mu.Lock()
		c.rememberVerdict(textCheckKey(u, TextProfileAnime), TextVerdictClean)
		c.backOff(textCheckKey(u, TextProfileAnime), &textCheckStatusError{status: 422})
		c.mu.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.known) > textCheckMapMax || len(c.retry) > textCheckMapMax {
		t.Errorf("known %d, retry %d entries, want at most %d", len(c.known), len(c.retry), textCheckMapMax)
	}
}

// A settings request the browser gives up on must not leave "unreachable"
// cached for the next loads: the health check doesn't follow its cancel.
func TestTextChecker_StatusIgnoresCancelledRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":true,"version":"` + TextCheckVersion + `","versions":{"anime":"` + TextCheckVersion + `","general":"` + TextCheckVersionGeneral + `"}}`))
	}))
	defer srv.Close()
	c := NewTextChecker(srv.URL, nil, "", srv.Client())
	defer c.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if st := c.Status(ctx); !st.Reachable {
		t.Errorf("cancelled request: status %+v, want reachable", st)
	}
}
