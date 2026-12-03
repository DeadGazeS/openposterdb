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
// title logo) and "clean" (nothing found). Of Kitsu/MAL posters only "clean"
// ones may get the title logo; a TheTVDB poster picked as textless gets it
// unless the check says "text" (its missing language tag is trusted).
const (
	TextVerdictText     = "text"
	TextVerdictTextless = "textless"
	TextVerdictClean    = "clean"
)

// TextCheckVersion must match the service's check version (ocr/check.py): a
// stored result of another version is checked again. TextCheckVersionGeneral
// is the same for the "general" profile (GENERAL_VERSION).
const (
	TextCheckVersion        = "3"
	TextCheckVersionGeneral = "g1"
)

// Text check profiles (ocr/check.py): "anime" for anime posters (Kitsu/MAL, and
// TheTVDB's for an anime title), "general" for every other poster. "general"
// reads a large box before it counts as text (faces and smoke get boxed too)
// and also detects at small sizes (large stylised titles).
const (
	TextProfileAnime   = "anime"
	TextProfileGeneral = "general"
)

// textCheckVersionFor is the check version a profile's stored result must have.
func textCheckVersionFor(profile string) string {
	if profile == TextProfileGeneral {
		return TextCheckVersionGeneral
	}
	return TextCheckVersion
}

// textCheckProfile is a job's profile as stored: "" counts as anime.
func textCheckProfile(profile string) string {
	if profile == TextProfileGeneral {
		return TextProfileGeneral
	}
	return TextProfileAnime
}

// textCheckKey keys the in-memory maps: the same URL may be checked under both
// profiles (a title the anime list starts or stops listing).
func textCheckKey(url, profile string) string {
	if profile == TextProfileGeneral {
		return "general\x00" + url
	}
	return url
}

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
	TitleKey string   // image_meta.title_key: its renders from Source are refreshed on a verdict
	// Profile: TextProfileAnime ("" counts as anime) or TextProfileGeneral.
	Profile string
	// Source is the artwork source the poster came from (ArtworkKitsu, ArtworkMAL,
	// ArtworkTVDB): which of the title's renders a verdict makes stale. "" is
	// Kitsu/MAL.
	Source string
}

func (j TextJob) key() string { return textCheckKey(j.URL, j.Profile) }

// TextCheckStatus is what the admin settings show.
type TextCheckStatus struct {
	Enabled   bool `json:"enabled"`
	Reachable bool `json:"reachable"`
	// Slow: a check ran out of time within the last hour (the service's time
	// cap or the app's timeout); those posters stay unchecked.
	Slow      bool `json:"slow"`
	AnimeText bool `json:"animetext"`
	// Outdated: the service runs another check version than this build
	// (its image wasn't rebuilt): every result is discarded.
	Outdated bool `json:"outdated"`
}

// TextChecker asks the optional OCR service whether a poster carries text:
// Kitsu/MAL posters, and TheTVDB posters picked as textless. Renders never wait for it: they use the stored verdict, or treat the
// poster as unknown and queue the check.
type TextChecker struct {
	url      string
	client   *http.Client
	db       *sql.DB
	cacheDir string

	queue chan TextJob

	mu      sync.Mutex
	known   map[string]string    // textCheckKey → verdict (this version)
	pending map[string]bool      // queued or being checked (textCheckKey)
	retry   map[string]time.Time // textCheckKey → no new attempt before
	// decided: title key → the verdicts that changed renders, with when each
	// was stored (all of them: a TheTVDB verdict must not hide a Kitsu one).
	// A render that read "unknown" and wrote its file after that moment is
	// marked stale by RecheckAfterRender (MarkKitsuMALStale ran too early for it).
	decided map[string][]decision
	wg      sync.WaitGroup
	closed  bool

	slowUntil time.Time // see TextCheckStatus.Slow

	// The last /health answer, reused for textCheckHealthTTL so a settings
	// page doesn't wait on a down service every time it loads.
	healthAt                  time.Time
	healthOK, healthAnimeText bool
	healthOutdated            bool

	// ctx is cancelled by Close: the check in flight stops, queued ones are dropped.
	ctx    context.Context
	cancel context.CancelFunc
}

type decision struct {
	at            time.Time
	onlyTitleLogo bool
	sources       []string // the artwork sources whose renders the verdict changes
}

// decidedKeep bounds the decided map: no render takes this long.
const decidedKeep = 10 * time.Minute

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
		decided: map[string][]decision{},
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

// Verdict returns the stored "anime" verdict for a poster URL; see VerdictFor.
func (c *TextChecker) Verdict(ctx context.Context, imageURL string) (string, bool) {
	return c.VerdictFor(ctx, imageURL, TextProfileAnime)
}

// VerdictFor returns the stored verdict for a poster URL, if one of the
// profile's current check version exists.
func (c *TextChecker) VerdictFor(ctx context.Context, imageURL, profile string) (string, bool) {
	if c == nil {
		return "", false
	}
	key := textCheckKey(imageURL, profile)
	c.mu.Lock()
	v, ok := c.known[key]
	c.mu.Unlock()
	if ok {
		return v, true
	}
	if c.db == nil {
		return "", false
	}
	var verdict, version string
	err := c.db.QueryRowContext(ctx, `SELECT verdict, version FROM artwork_text_check WHERE image_url = ? AND profile = ?`, imageURL, textCheckProfile(profile)).Scan(&verdict, &version)
	if err != nil || version != textCheckVersionFor(profile) {
		return "", false
	}
	c.mu.Lock()
	c.rememberVerdict(key, verdict)
	c.mu.Unlock()
	return verdict, true
}

// textCheckMapMax bounds known and retry. The DB holds every verdict; the maps
// only spare it lookups, so dropping entries costs a query, not a check.
const textCheckMapMax = 4096

// rememberVerdict keeps a verdict in memory; a full map starts over. c.mu must be held.
func (c *TextChecker) rememberVerdict(key, verdict string) {
	if _, ok := c.known[key]; !ok && len(c.known) >= textCheckMapMax {
		c.known = map[string]string{}
	}
	c.known[key] = verdict
}

// WouldQueue reports whether Enqueue would take the poster now: no verdict
// yet, not queued, not waiting after a failure. A render asks it before
// collecting the poster's titles, which costs provider lookups.
func (c *TextChecker) WouldQueue(url, profile string) bool {
	if c == nil {
		return false
	}
	key := textCheckKey(url, profile)
	c.mu.Lock()
	defer c.mu.Unlock()
	_, done := c.known[key]
	return !done && !c.closed && !c.pending[key] && !time.Now().Before(c.retry[key])
}

// Defer holds a poster back for textCheckRetryWait, as a failed check does:
// its titles couldn't be collected (a provider failing), and the next render
// shouldn't wait on the same failure.
func (c *TextChecker) Defer(url, profile string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.backOff(textCheckKey(url, profile), nil)
	c.mu.Unlock()
}

// Enqueue queues a poster for the check unless it is queued already, failed
// moments ago, or the queue is full (the next request tries again).
func (c *TextChecker) Enqueue(job TextJob) {
	if c == nil || job.URL == "" || len(job.Bytes) == 0 {
		return
	}
	key := job.key()
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, done := c.known[key]; done || c.closed || c.pending[key] || time.Now().Before(c.retry[key]) {
		return
	}
	select {
	case c.queue <- job:
		c.pending[key] = true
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
		if want := textCheckVersionFor(job.Profile); err == nil && res.Version != want {
			err = fmt.Errorf("text check service version %q differs from this build's %q; result not used", res.Version, want)
		}
		if err != nil {
			c.mu.Lock()
			delete(c.pending, job.key())
			c.backOff(job.key(), err)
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
		delete(c.pending, job.key())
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
	if _, ok := c.retry[url]; !ok && len(c.retry) >= textCheckMapMax {
		for u, until := range c.retry {
			if !now.Before(until) {
				delete(c.retry, u)
			}
		}
		// Still full (a day's worth of rejected posters): drop some at random;
		// such a poster is only checked once more.
		for u := range c.retry {
			if len(c.retry) < textCheckMapMax {
				break
			}
			delete(c.retry, u)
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
	profile := textCheckProfile(job.Profile)
	body, err := json.Marshal(map[string]any{
		"image": base64.StdEncoding.EncodeToString(job.Bytes), "langs": job.Langs, "titles": job.Titles,
		"profile": profile,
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
	// A verdict of an older check version that differs from the new one: the
	// renders built on it may come from any source (an old "text" sent the
	// poster to TMDB; an old "clean" added the logo), so all of the title's
	// poster renders are refreshed once.
	var prevVerdict, prevVersion string
	if c.db != nil {
		_ = c.db.QueryRow(`SELECT verdict, version FROM artwork_text_check WHERE image_url = ? AND profile = ?`, job.URL, textCheckProfile(job.Profile)).Scan(&prevVerdict, &prevVersion)
	}
	if c.db != nil {
		_, err := c.db.Exec(`INSERT INTO artwork_text_check (image_url, profile, version, verdict, box_pct, title_match, checked_at) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(image_url, profile) DO UPDATE SET version = excluded.version, verdict = excluded.verdict, box_pct = excluded.box_pct,
			title_match = excluded.title_match, checked_at = excluded.checked_at`,
			job.URL, textCheckProfile(job.Profile), res.Version, res.Verdict, res.MaxBoxPct, res.TitleMatch, time.Now().Unix())
		if err != nil {
			slog.Warn("storing the text check result failed", "url", job.URL, "error", err)
		}
	}
	// Which renders the verdict changes. Kitsu/MAL: "text" moves the poster to
	// the second pass, so the title's Kitsu/MAL renders are out of date; "clean"
	// only adds the title logo, so only renders made with the logo on Kitsu/MAL
	// posters change. TheTVDB (a poster tagged textless): only "text" changes
	// anything, it moves the poster out of the textless pass.
	sources, onlyTitleLogo := []string{ArtworkKitsu, ArtworkMAL}, res.Verdict == TextVerdictClean
	changes := res.Verdict != TextVerdictTextless
	if job.Source == ArtworkTVDB {
		sources, onlyTitleLogo, changes = []string{ArtworkTVDB}, false, res.Verdict == TextVerdictText
	}
	changes = changes && job.TitleKey != ""
	c.mu.Lock()
	c.rememberVerdict(job.key(), res.Verdict)
	if changes {
		now := time.Now()
		for k, ds := range c.decided {
			kept := ds[:0]
			for _, d := range ds {
				if now.Sub(d.at) <= decidedKeep {
					kept = append(kept, d)
				}
			}
			if len(kept) == 0 {
				delete(c.decided, k)
			} else {
				c.decided[k] = kept
			}
		}
		c.decided[job.TitleKey] = append(c.decided[job.TitleKey], decision{at: now, onlyTitleLogo: onlyTitleLogo, sources: sources})
	}
	c.mu.Unlock()
	slog.Debug("text check", "url", job.URL, "profile", job.Profile, "verdict", res.Verdict, "box_pct", res.MaxBoxPct, "title_match", res.TitleMatch, "ms", res.MS)
	if changes {
		if n, err := markPostersStale(context.Background(), c.db, c.cacheDir, job.TitleKey, sources, onlyTitleLogo); err != nil {
			slog.Warn("marking renders stale failed", "title", job.TitleKey, "sources", sources, "error", err)
		} else if n > 0 {
			slog.Info("text check changed the outcome, renders marked stale", "title", job.TitleKey, "verdict", res.Verdict, "renders", n)
		}
	}
	if prevVersion != "" && prevVersion != res.Version && prevVerdict != res.Verdict && job.TitleKey != "" {
		if n, err := MarkTitlePostersStale(context.Background(), c.db, c.cacheDir, job.TitleKey); err != nil {
			slog.Warn("marking poster renders stale failed", "title", job.TitleKey, "error", err)
		} else if n > 0 {
			slog.Info("re-check changed the verdict, renders marked stale", "title", job.TitleKey, "was", prevVerdict, "now", res.Verdict, "renders", n)
		}
	}
}

// RecheckAfterRender closes the gap between a render and the check it queued:
// the render read "unknown", the verdict arrived while it was still working,
// and the stale marking found its file not written yet. Called after a poster
// render on a checked poster (Kitsu/MAL, TheTVDB textless) has written its
// file(s); started is when the render began. If a verdict that changes renders
// came in since, the renders it concerns are marked stale (again).
func (c *TextChecker) RecheckAfterRender(titleKey string, started time.Time) {
	if c == nil || titleKey == "" {
		return
	}
	c.mu.Lock()
	ds := append([]decision(nil), c.decided[titleKey]...)
	c.mu.Unlock()
	for _, d := range ds {
		if d.at.Before(started) {
			continue
		}
		if _, err := markPostersStale(context.Background(), c.db, c.cacheDir, titleKey, d.sources, d.onlyTitleLogo); err != nil {
			slog.Warn("marking renders stale failed", "title", titleKey, "sources", d.sources, "error", err)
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
		st.Reachable, st.AnimeText, st.Outdated = c.healthOK, c.healthAnimeText, c.healthOutdated
		c.mu.Unlock()
		return st
	}
	c.mu.Unlock()
	// The answer is cached for everyone: a request cancelled mid-check (the
	// browser left the page) must not store "unreachable". health has its own
	// timeout.
	st.Reachable, st.AnimeText, st.Outdated = c.health(context.WithoutCancel(ctx))
	c.mu.Lock()
	c.healthAt, c.healthOK, c.healthAnimeText, c.healthOutdated = time.Now(), st.Reachable, st.AnimeText, st.Outdated
	c.mu.Unlock()
	return st
}

// health asks the service's /health: reachable, whether AnimeText is on, and
// whether it runs another check version than this build.
func (c *TextChecker) health(ctx context.Context) (ok, animeText, outdated bool) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+"/health", nil)
	if err != nil {
		return false, false, false
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return false, false, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, false, false
	}
	var h struct {
		OK        bool              `json:"ok"`
		AnimeText bool              `json:"animetext"`
		Version   string            `json:"version"`
		Versions  map[string]string `json:"versions"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, textCheckMaxBody)).Decode(&h) == nil && h.OK {
		// A service without the "general" profile (no versions list) is an old
		// image too: its TheTVDB results would all be discarded.
		outdated = (h.Version != "" && h.Version != TextCheckVersion) ||
			(h.Version != "" && h.Versions[TextProfileGeneral] != TextCheckVersionGeneral)
		return true, h.AnimeText, outdated
	}
	return false, false, false
}

// titleLogoKitsuMALToken matches the cache key token of a render whose
// settings put the title logo on Kitsu/MAL posters too (TitleLogoCacheSuffix).
var titleLogoKitsuMALToken = regexp.MustCompile(`\.tl[atcb]\d+k`)

// MarkKitsuMALStale makes the cached poster renders of a title whose artwork
// came from Kitsu or MAL stale (file time set to the epoch), so they are
// refreshed like any stale render. onlyTitleLogo limits it to renders made
// with the title logo on Kitsu/MAL posters. Returns how many files were marked.
func MarkKitsuMALStale(ctx context.Context, db *sql.DB, cacheDir, titleKey string, onlyTitleLogo bool) (int, error) {
	return markPostersStale(ctx, db, cacheDir, titleKey, []string{ArtworkKitsu, ArtworkMAL}, onlyTitleLogo)
}

// MarkTitlePostersStale marks every cached poster render of a title stale,
// whatever source its artwork came from.
func MarkTitlePostersStale(ctx context.Context, db *sql.DB, cacheDir, titleKey string) (int, error) {
	return markPostersStale(ctx, db, cacheDir, titleKey, nil, false)
}

// markPostersStale marks the title's poster renders stale; sources limits it
// to renders whose artwork came from one of them (nil: every source).
func markPostersStale(ctx context.Context, db *sql.DB, cacheDir, titleKey string, sources []string, onlyTitleLogo bool) (int, error) {
	if db == nil || cacheDir == "" {
		return 0, nil
	}
	q := `SELECT cache_key FROM image_meta WHERE title_key = ? AND image_type = 'p'`
	args := []any{titleKey}
	if len(sources) > 0 {
		q += ` AND artwork_source IN (?` + strings.Repeat(`, ?`, len(sources)-1) + `)`
		for _, s := range sources {
			args = append(args, s)
		}
	}
	rows, err := db.QueryContext(ctx, q, args...)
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
