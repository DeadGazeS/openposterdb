package services

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Text check verdicts of the OCR service (ocr/): "text" (a title or large text
// is on the poster), "textless" (no large text, but not clean enough for the
// title logo) and "clean" (nothing found; only these may get the title logo).
const (
	TextVerdictText     = "text"
	TextVerdictTextless = "textless"
	TextVerdictClean    = "clean"
)

// TextCheckVersion must match the service's check version (ocr/check.py): a
// stored result of another version is checked again.
const TextCheckVersion = "2"

const (
	textCheckQueueSize = 32
	textCheckTimeout   = 10 * time.Second
	textCheckRetryWait = 5 * time.Minute
	// textCheckRejectWait: the service refused the poster itself (too big, not
	// an image): the same bytes fail again, so they wait a day, not 5 minutes.
	textCheckRejectWait = 24 * time.Hour
	// textCheckSlowFor: after a check ran out of time, the settings warn that
	// the service is too slow for this long.
	textCheckSlowFor = time.Hour
	// textCheckHealthTTL: how long a /health answer is reused.
	textCheckHealthTTL = 15 * time.Second
	textCheckMaxBody   = 1 << 20
)

// TextJob is one poster to check in the background.
type TextJob struct {
	URL      string // the poster's source URL: the key of the stored verdict
	Bytes    []byte
	Langs    []string // languages to read: the key's, English, the title's original
	Titles   []string // title variants to look for
	TitleKey string   // image_meta.title_key: its Kitsu/MAL renders are refreshed on a verdict
}

// TextCheckStatus is what the admin settings show.
type TextCheckStatus struct {
	Enabled   bool `json:"enabled"`
	Reachable bool `json:"reachable"`
	// Slow: a check ran out of time within the last hour (the service's time
	// cap or the app's timeout); those posters stay unchecked.
	Slow      bool `json:"slow"`
	AnimeText bool `json:"animetext"`
}

// TextChecker asks the optional OCR service whether Kitsu/MAL posters carry
// text. Renders never wait for it: they use the stored verdict, or treat the
// poster as unknown and queue the check.
type TextChecker struct {
	url      string
	client   *http.Client
	db       *sql.DB
	cacheDir string

	queue chan TextJob

	mu      sync.Mutex
	known   map[string]string    // URL → verdict (this version)
	pending map[string]bool      // queued or being checked
	retry   map[string]time.Time // URL → no new attempt before
	wg      sync.WaitGroup
	closed  bool

	slowUntil time.Time // see TextCheckStatus.Slow

	// The last /health answer, reused for textCheckHealthTTL so a settings
	// page doesn't wait on a down service every time it loads.
	healthAt                  time.Time
	healthOK, healthAnimeText bool

	// ctx is cancelled by Close: the check in flight stops, queued ones are dropped.
	ctx    context.Context
	cancel context.CancelFunc
}

var activeTextChecker atomic.Pointer[TextChecker]

// SetTextChecker installs the process-wide checker (nil switches the check off).
func SetTextChecker(c *TextChecker) { activeTextChecker.Store(c) }

// ActiveTextChecker is the installed checker, nil when OCR_URL is not set.
func ActiveTextChecker() *TextChecker { return activeTextChecker.Load() }

// NewTextChecker starts the single background worker. url is the service's
// base URL ("" returns nil: the check is off).
func NewTextChecker(url string, db *sql.DB, cacheDir string, client *http.Client) *TextChecker {
	url = strings.TrimRight(strings.TrimSpace(url), "/")
	if url == "" {
		return nil
	}
	c := &TextChecker{
		url: url, client: client, db: db, cacheDir: cacheDir,
		queue: make(chan TextJob, textCheckQueueSize),
		known: map[string]string{}, pending: map[string]bool{}, retry: map[string]time.Time{},
	}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	c.wg.Add(1)
	go c.worker()
	return c
}

// Close stops the worker: the check in progress is cancelled and queued ones
// are dropped (they are queued again by a later request), so shutdown never
// waits on the OCR service.
func (c *TextChecker) Close() {
	if c == nil {
		return
	}
	c.cancel()
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		close(c.queue)
	}
	c.mu.Unlock()
	c.wg.Wait()
}

// Verdict returns the stored verdict for a poster URL, if one of the current
// check version exists.
func (c *TextChecker) Verdict(ctx context.Context, imageURL string) (string, bool) {
	if c == nil {
		return "", false
	}
	c.mu.Lock()
	v, ok := c.known[imageURL]
	c.mu.Unlock()
	if ok {
		return v, true
	}
	if c.db == nil {
		return "", false
	}
	var verdict, version string
	err := c.db.QueryRowContext(ctx, `SELECT verdict, version FROM artwork_text_check WHERE image_url = ?`, imageURL).Scan(&verdict, &version)
	if err != nil || version != TextCheckVersion {
		return "", false
	}
	c.mu.Lock()
	c.known[imageURL] = verdict
	c.mu.Unlock()
	return verdict, true
}

// Enqueue queues a poster for the check unless it is queued already, failed
// moments ago, or the queue is full (the next request tries again).
func (c *TextChecker) Enqueue(job TextJob) {
	if c == nil || job.URL == "" || len(job.Bytes) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, done := c.known[job.URL]; done || c.closed || c.pending[job.URL] || time.Now().Before(c.retry[job.URL]) {
		return
	}
	select {
	case c.queue <- job:
		c.pending[job.URL] = true
	default:
		slog.Debug("text check queue full, poster not queued", "url", job.URL)
	}
}

func (c *TextChecker) worker() {
	defer c.wg.Done()
	for job := range c.queue {
		if c.ctx.Err() != nil {
			continue // closing: drop the rest of the queue
		}
		res, err := c.call(job)
		if err == nil && res.Version != TextCheckVersion {
			err = fmt.Errorf("text check service version %q differs from this build's %q; result not used", res.Version, TextCheckVersion)
		}
		if err != nil {
			c.mu.Lock()
			delete(c.pending, job.URL)
			c.backOff(job.URL, err)
			c.mu.Unlock()
			if c.ctx.Err() == nil {
				slog.Info("text check failed, will retry later", "url", job.URL, "error", err)
			}
			continue
		}
		// store records the verdict before pending is cleared, so a render in
		// between doesn't queue the poster a second time.
		c.store(job, res)
		c.mu.Lock()
		delete(c.pending, job.URL)
		c.mu.Unlock()
	}
}

// backOff keeps url from being queued again for textCheckRetryWait (a day
// when the service rejected the poster itself) and notes a check that ran out
// of time. Expired entries are dropped once the map grows, so it stays bounded
// without resetting the backoff of the posters still failing. c.mu must be held.
func (c *TextChecker) backOff(url string, err error) {
	now := time.Now()
	wait := textCheckRetryWait
	var se *textCheckStatusError
	switch {
	case errors.As(err, &se) && se.rejected():
		wait = textCheckRejectWait
	case errors.As(err, &se) && se.capped, c.ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded):
		c.slowUntil = now.Add(textCheckSlowFor)
	}
	if len(c.retry) >= 4096 {
		for u, until := range c.retry {
			if !now.Before(until) {
				delete(c.retry, u)
			}
		}
	}
	c.retry[url] = now.Add(wait)
}

// textCheckStatusError is a non-200 answer of the service.
type textCheckStatusError struct {
	status int
	capped bool // 503 "time cap": the check ran out of time
}

func (e *textCheckStatusError) Error() string {
	if e.capped {
		return "text check service ran out of time (OCR_MAX_SECONDS)"
	}
	return fmt.Sprintf("text check service answered %d", e.status)
}

// rejected: the service refused this poster itself (malformed request, too
// big, not an image); sending the same bytes again can't help.
func (e *textCheckStatusError) rejected() bool {
	return e.status == http.StatusBadRequest || e.status == http.StatusRequestEntityTooLarge || e.status == http.StatusUnprocessableEntity
}

type textCheckResult struct {
	Verdict    string  `json:"verdict"`
	MaxBoxPct  float64 `json:"max_box_pct"`
	TitleMatch int     `json:"title_match"`
	Version    string  `json:"version"`
	MS         int     `json:"ms"`
}

func (c *TextChecker) call(job TextJob) (*textCheckResult, error) {
	body, err := json.Marshal(map[string]any{
		"image": base64.StdEncoding.EncodeToString(job.Bytes), "langs": job.Langs, "titles": job.Titles,
	})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(c.ctx, textCheckTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/check", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, textCheckMaxBody))
	if resp.StatusCode != http.StatusOK {
		se := &textCheckStatusError{status: resp.StatusCode}
		if resp.StatusCode == http.StatusServiceUnavailable {
			var body struct {
				Capped bool `json:"capped"`
			}
			se.capped = json.Unmarshal(raw, &body) == nil && body.Capped
		}
		return nil, se
	}
	var res textCheckResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	switch res.Verdict {
	case TextVerdictText, TextVerdictTextless, TextVerdictClean:
	default:
		return nil, fmt.Errorf("text check service gave verdict %q", res.Verdict)
	}
	return &res, nil
}

func (c *TextChecker) store(job TextJob, res *textCheckResult) {
	if c.db != nil {
		_, err := c.db.Exec(`INSERT INTO artwork_text_check (image_url, version, verdict, box_pct, title_match, checked_at) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(image_url) DO UPDATE SET version = excluded.version, verdict = excluded.verdict, box_pct = excluded.box_pct,
			title_match = excluded.title_match, checked_at = excluded.checked_at`,
			job.URL, res.Version, res.Verdict, res.MaxBoxPct, res.TitleMatch, time.Now().Unix())
		if err != nil {
			slog.Warn("storing the text check result failed", "url", job.URL, "error", err)
		}
	}
	c.mu.Lock()
	c.known[job.URL] = res.Verdict
	c.mu.Unlock()
	slog.Debug("text check", "url", job.URL, "verdict", res.Verdict, "box_pct", res.MaxBoxPct, "title_match", res.TitleMatch, "ms", res.MS)
	// "text" moves the poster to the second pass: the title's Kitsu/MAL renders
	// are out of date. "clean" only adds the title logo, so only renders made
	// with the logo on Kitsu/MAL posters change.
	if res.Verdict != TextVerdictTextless && job.TitleKey != "" {
		onlyTitleLogo := res.Verdict == TextVerdictClean
		if n, err := MarkKitsuMALStale(context.Background(), c.db, c.cacheDir, job.TitleKey, onlyTitleLogo); err != nil {
			slog.Warn("marking Kitsu/MAL renders stale failed", "title", job.TitleKey, "error", err)
		} else if n > 0 {
			slog.Info("text check changed the outcome, renders marked stale", "title", job.TitleKey, "verdict", res.Verdict, "renders", n)
		}
	}
}

// Status asks the service's /health; Enabled is false for a nil checker.
func (c *TextChecker) Status(ctx context.Context) TextCheckStatus {
	if c == nil {
		return TextCheckStatus{}
	}
	c.mu.Lock()
	st := TextCheckStatus{Enabled: true, Slow: time.Now().Before(c.slowUntil)}
	if time.Since(c.healthAt) < textCheckHealthTTL {
		st.Reachable, st.AnimeText = c.healthOK, c.healthAnimeText
		c.mu.Unlock()
		return st
	}
	c.mu.Unlock()
	st.Reachable, st.AnimeText = c.health(ctx)
	c.mu.Lock()
	c.healthAt, c.healthOK, c.healthAnimeText = time.Now(), st.Reachable, st.AnimeText
	c.mu.Unlock()
	return st
}

// health asks the service's /health: reachable, and whether AnimeText is on.
func (c *TextChecker) health(ctx context.Context) (ok, animeText bool) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+"/health", nil)
	if err != nil {
		return false, false
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return false, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, false
	}
	var h struct {
		OK        bool `json:"ok"`
		AnimeText bool `json:"animetext"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, textCheckMaxBody)).Decode(&h) == nil && h.OK {
		return true, h.AnimeText
	}
	return false, false
}

// titleLogoKitsuMALToken matches the cache key token of a render whose
// settings put the title logo on Kitsu/MAL posters too (TitleLogoCacheSuffix).
var titleLogoKitsuMALToken = regexp.MustCompile(`\.tl[atcb]\d+k`)

// MarkKitsuMALStale makes the cached poster renders of a title whose artwork
// came from Kitsu or MAL stale (file time set to the epoch), so they are
// refreshed like any stale render. onlyTitleLogo limits it to renders made
// with the title logo on Kitsu/MAL posters. Returns how many files were marked.
func MarkKitsuMALStale(ctx context.Context, db *sql.DB, cacheDir, titleKey string, onlyTitleLogo bool) (int, error) {
	if db == nil || cacheDir == "" {
		return 0, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT cache_key FROM image_meta WHERE title_key = ? AND image_type = 'p' AND artwork_source IN ('k', 'm')`, titleKey)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return 0, err
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, key := range keys {
		if onlyTitleLogo && !titleLogoKitsuMALToken.MatchString(key) {
			continue
		}
		idType, value, ok := strings.Cut(key, "/")
		if !ok {
			continue
		}
		path, err := TypedCachePath(cacheDir, ImageSubdir("poster"), idType, value, ImageExt("poster"))
		if err != nil {
			continue
		}
		if err := MarkCacheStale(path); err == nil {
			n++
		} else if !os.IsNotExist(err) {
			return n, err
		}
	}
	return n, nil
}
