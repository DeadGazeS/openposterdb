package services

import (
	"container/list"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type memEntry struct {
	key         string
	value       any
	weight      int64
	inserted    time.Time
	lastUsed    time.Time
	lastChecked time.Time
	elem        *list.Element
}

// MemCache is a thread-safe in-memory cache with weight-based capacity, TTL, and
// idle-TTL eviction — the Go counterpart of the Rust implementation's moka
// caches. A zero maxBytes/maxEntries means "unlimited" for that dimension.
type MemCache struct {
	mu              sync.Mutex
	maxBytes        int64
	maxEntries      int
	ttl             time.Duration
	idleTTL         time.Duration
	revalidateAfter time.Duration
	entries         map[string]*memEntry
	lru             *list.List // front = most recently used
	totalBytes      int64

	// Lookup counters since process start (dashboard hit rate). Atomic so
	// reading them never takes the cache lock; Clear leaves them alone.
	hits, misses atomic.Int64
}

// NewMemCache creates a cache. ttl is the entry lifetime from insertion;
// idleTTL additionally expires entries not accessed for that long (0 disables
// either). Entries are evicted least-recently-used once capacity is exceeded.
func NewMemCache(maxBytes int64, maxEntries int, ttl, idleTTL time.Duration) *MemCache {
	return &MemCache{
		maxBytes:   maxBytes,
		maxEntries: maxEntries,
		ttl:        ttl,
		idleTTL:    idleTTL,
		entries:    make(map[string]*memEntry),
		lru:        list.New(),
	}
}

// SetRevalidateAfter configures how often GetDue reports an entry as needing
// its staleness re-checked (mirrors the Rust image_mem_cache's 60s
// last_checked window). 0 disables revalidation.
func (c *MemCache) SetRevalidateAfter(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.revalidateAfter = d
}

// Get returns the cached value, refreshing its idle timer. Expired entries are
// removed on access.
func (c *MemCache) Get(key string) (any, bool) {
	v, ok, _ := c.get(key)
	return v, ok
}

// GetDue behaves like Get but additionally reports whether the entry's
// staleness should be re-checked: true when revalidateAfter is configured and
// the entry was last checked longer ago than the window. Callers that re-check
// must call Touch to reset the clock. It is used by the image mem cache so
// release-date staleness is honoured even on hot in-memory hits (mirrors the
// Rust check_caches revalidation).
func (c *MemCache) GetDue(key string) (any, bool, bool) {
	return c.get(key)
}

func (c *MemCache) get(key string) (any, bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		c.misses.Add(1)
		return nil, false, false
	}
	now := time.Now()
	if c.expired(e, now) {
		c.remove(e)
		c.misses.Add(1)
		return nil, false, false
	}
	c.hits.Add(1)
	e.lastUsed = now
	c.lru.MoveToFront(e.elem)
	due := c.revalidateAfter > 0 && now.Sub(e.lastChecked) >= c.revalidateAfter
	return e.value, true, due
}

// Touch resets an entry's lastChecked clock (after the caller re-validated
// its staleness). No-op when the key is absent.
func (c *MemCache) Touch(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok {
		e.lastChecked = time.Now()
	}
}

// Set inserts or replaces an entry with the given weight (typically bytes for
// image data), then evicts expired and least-recently-used entries until within
// capacity.
func (c *MemCache) Set(key string, value any, weight int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if e, ok := c.entries[key]; ok {
		c.totalBytes += weight - e.weight
		e.value = value
		e.weight = weight
		e.inserted = now
		e.lastUsed = now
		e.lastChecked = now
		c.lru.MoveToFront(e.elem)
	} else {
		e := &memEntry{key: key, value: value, weight: weight, inserted: now, lastUsed: now, lastChecked: now}
		e.elem = c.lru.PushFront(e)
		c.entries[key] = e
		c.totalBytes += weight
	}
	c.evict(now)
}

// evict runs on every Set, so it must stay O(evicted), not O(entries): it
// only trims from the LRU back — expired entries there, then anything over
// capacity. Expired entries elsewhere in the list are dropped on access
// (get) or by SweepExpired.
func (c *MemCache) evict(now time.Time) {
	for back := c.lru.Back(); back != nil; back = c.lru.Back() {
		e := back.Value.(*memEntry)
		if !c.expired(e, now) {
			break
		}
		c.remove(e)
	}
	for (c.maxBytes > 0 && c.totalBytes > c.maxBytes) || (c.maxEntries > 0 && len(c.entries) > c.maxEntries) {
		back := c.lru.Back()
		if back == nil {
			break
		}
		c.remove(back.Value.(*memEntry))
	}
}

func (c *MemCache) expired(e *memEntry, now time.Time) bool {
	return (c.ttl > 0 && now.Sub(e.inserted) > c.ttl) || (c.idleTTL > 0 && now.Sub(e.lastUsed) > c.idleTTL)
}

// SweepExpired removes every expired entry (a full scan — call it from a
// periodic janitor, not per request). Returns the number removed. Nil-safe.
func (c *MemCache) SweepExpired() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ttl <= 0 && c.idleTTL <= 0 {
		return 0
	}
	now := time.Now()
	n := 0
	for _, e := range c.entries {
		if c.expired(e, now) {
			c.remove(e)
			n++
		}
	}
	return n
}

// SweepExpired sweeps all caches in the set. Nil-safe.
func (s *MemCacheSet) SweepExpired() {
	if s == nil {
		return
	}
	s.ImageMem.SweepExpired()
	s.IDs.SweepExpired()
	s.Ratings.SweepExpired()
}

func (c *MemCache) remove(e *memEntry) {
	c.lru.Remove(e.elem)
	delete(c.entries, e.key)
	c.totalBytes -= e.weight
}

// Delete removes one entry.
func (c *MemCache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok {
		c.remove(e)
	}
}

// DeletePrefix removes every entry whose key starts with prefix (used by
// per-title / per-kind cache purges).
func (c *MemCache) DeletePrefix(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.entries {
		if strings.HasPrefix(k, prefix) {
			c.remove(e)
		}
	}
}

// DeleteTitle removes the entries of one title: the key itself and keys that
// continue it with a variant ('_') or ratings ('@') suffix — not every key
// that merely shares the prefix (purging tt123 must not evict tt1234567).
func (c *MemCache) DeleteTitle(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.entries {
		if k == key || strings.HasPrefix(k, key) && (k[len(key)] == '_' || k[len(key)] == '@') {
			c.remove(e)
		}
	}
}

// PeekTitle returns the values of one title's entries (the keys DeleteTitle
// removes), without touching their recency.
func (c *MemCache) PeekTitle(key string) []any {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []any
	now := time.Now()
	for k, e := range c.entries {
		if (k == key || strings.HasPrefix(k, key) && (k[len(key)] == '_' || k[len(key)] == '@')) && !c.expired(e, now) {
			out = append(out, e.value)
		}
	}
	return out
}

// Clear removes all entries.
func (c *MemCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[string]*memEntry)
	c.lru.Init()
	c.totalBytes = 0
}

// Peek returns a live entry without updating its LRU position or the
// hit/miss counters (for lookups whose request was already counted).
func (c *MemCache) Peek(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || c.expired(e, time.Now()) {
		return nil, false
	}
	return e.value, true
}

// HitsMisses returns the Get/GetDue hit and miss counts since start.
func (c *MemCache) HitsMisses() (hits, misses int64) {
	return c.hits.Load(), c.misses.Load()
}

// Len returns the number of cached entries.
func (c *MemCache) Len() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return int64(len(c.entries))
}

// WeightedBytes returns the total weight of all entries (bytes for image data).
func (c *MemCache) WeightedBytes() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.totalBytes
}

// MemCacheSet bundles the three in-memory caches shared across the process:
// rendered images, ID resolutions, and fetched ratings. All fields may be nil
// (caching disabled).
type MemCacheSet struct {
	ImageMem *MemCache
	IDs      *MemCache
	Ratings  *MemCache
}
