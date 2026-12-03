package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

const imageMetaTestSchema = `
CREATE TABLE IF NOT EXISTS image_meta (
	cache_key TEXT PRIMARY KEY,
	release_date TEXT,
	image_type TEXT NOT NULL DEFAULT 'poster',
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	last_accessed INTEGER NOT NULL DEFAULT 0,
	title_key TEXT NOT NULL DEFAULT '',
	title TEXT,
	artwork_source TEXT NOT NULL DEFAULT '',
	last_key_id INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS api_keys (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS base_access (
	path TEXT PRIMARY KEY,
	last_accessed INTEGER NOT NULL
);
`

func newImageMetaTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(imageMetaTestSchema); err != nil {
		t.Fatal(err)
	}
	return db
}

// seedImageMetaRow inserts a single image_meta row with the given fields.
// Caller is responsible for unique cache_keys across the test.
func seedImageMetaRow(t *testing.T, db *sql.DB, cacheKey, imageType string, releaseDate *string, createdAt, updatedAt, lastAccessed int64) {
	t.Helper()
	var rd interface{}
	if releaseDate != nil {
		rd = *releaseDate
	}
	if _, err := db.Exec(
		`INSERT INTO image_meta (cache_key, image_type, release_date, created_at, updated_at, last_accessed) VALUES (?, ?, ?, ?, ?, ?)`,
		cacheKey, imageType, rd, createdAt, updatedAt, lastAccessed,
	); err != nil {
		t.Fatalf("seed %q: %v", cacheKey, err)
	}
}

func readLastAccessed(t *testing.T, db *sql.DB, cacheKey string) int64 {
	t.Helper()
	var v int64
	if err := db.QueryRow("SELECT last_accessed FROM image_meta WHERE cache_key = ?", cacheKey).Scan(&v); err != nil {
		t.Fatalf("read last_accessed %q: %v", cacheKey, err)
	}
	return v
}

func TestTouchImageAccess_Throttle(t *testing.T) {
	db := newImageMetaTestDB(t)
	defer db.Close()

	now := nowUnix()
	seedImageMetaRow(t, db, "k1", "poster", nil, now, now, now)

	if err := TouchImageAccess(db, "k1"); err != nil {
		t.Fatalf("TouchImageAccess: %v", err)
	}
	if got := readLastAccessed(t, db, "k1"); got != now {
		t.Errorf("last_accessed changed within throttle window: got %d, want %d", got, now)
	}
}

func TestTouchImageAccess_FiresAfter60s(t *testing.T) {
	db := newImageMetaTestDB(t)
	defer db.Close()

	now := nowUnix()
	stale := now - 120
	seedImageMetaRow(t, db, "k1", "poster", nil, now, now, stale)

	before := nowUnix()
	if err := TouchImageAccess(db, "k1"); err != nil {
		t.Fatalf("TouchImageAccess: %v", err)
	}
	after := nowUnix()
	if got := readLastAccessed(t, db, "k1"); got != stale {
		t.Fatalf("touch must not write on the request path: got %d, want %d", got, stale)
	}
	FlushImageAccess(db)

	got := readLastAccessed(t, db, "k1")
	if got < before || got > after {
		t.Errorf("last_accessed not refreshed into [before, after] window: got %d, want in [%d, %d]", got, before, after)
	}
}

func TestTouchImageAccess_NoRow(t *testing.T) {
	db := newImageMetaTestDB(t)
	defer db.Close()

	if err := TouchImageAccess(db, "nonexistent"); err != nil {
		t.Errorf("TouchImageAccess on missing key should be a no-op, got: %v", err)
	}
	FlushImageAccess(db) // a missing row is simply not updated
}

// Touches are written in one batch once the interval has elapsed, triggered
// by a later touch, without blocking the caller.
func TestTouchImageAccess_BatchedFlush(t *testing.T) {
	db := newImageMetaTestDB(t)
	defer db.Close()
	db.SetMaxOpenConns(1) // :memory: is per connection; the flush runs on another goroutine
	old := imageAccessFlushInterval
	imageAccessFlushInterval = 0
	defer func() { imageAccessFlushInterval = old }()

	seedImageMetaRow(t, db, "a", "poster", nil, 1, 1, 1)
	seedImageMetaRow(t, db, "b", "poster", nil, 1, 1, 1)
	TouchImageAccess(db, "a")
	TouchImageAccess(db, "b")
	deadline := time.Now().Add(3 * time.Second)
	for readLastAccessed(t, db, "a") == 1 || readLastAccessed(t, db, "b") == 1 {
		if time.Now().After(deadline) {
			t.Fatal("background flush never wrote the touches")
		}
		time.Sleep(10 * time.Millisecond)
	}
	r := accessRecorderFor(db)
	for r.flushing.Load() {
		time.Sleep(time.Millisecond)
	}
}

func TestListImageMetaByKind_Sort(t *testing.T) {
	type columnCase struct {
		name   string
		sortBy string
		// build inserts three rows with ascending keys ["a", "b", "c"] whose
		// sort-column values are ascending low→high. The test asserts that
		// ListImageMetaByKind returns them in either the same or the reverse
		// order, depending on the requested direction.
		ascLow, ascMid, ascHigh any
		// set when the sort column is release_date (TEXT).
		ascLowStr, ascMidStr, ascHighStr string
	}

	cases := []columnCase{
		{name: "release_date", sortBy: "release_date",
			ascLowStr: "2020-01-01", ascMidStr: "2021-01-01", ascHighStr: "2022-01-01"},
		{name: "created_at", sortBy: "created_at",
			ascLow: int64(100), ascMid: int64(200), ascHigh: int64(300)},
		{name: "updated_at", sortBy: "updated_at",
			ascLow: int64(100), ascMid: int64(200), ascHigh: int64(300)},
		{name: "last_accessed", sortBy: "last_accessed",
			ascLow: int64(0), ascMid: int64(120), ascHigh: int64(240)},
	}

	for _, cc := range cases {
		for _, dir := range []string{"ASC", "DESC"} {
			t.Run(cc.name+"_"+dir, func(t *testing.T) {
				db := newImageMetaTestDB(t)
				defer db.Close()

				// Constants for the non-sorted columns.
				const otherRelease = "2010-01-01"
				const otherInt int64 = 50

				seedOne := func(key string, sortVal any) {
					var rd *string
					var createdAt, updatedAt, lastAccessed int64 = otherInt, otherInt, otherInt
					if rdStr := otherRelease; rdStr != "" {
						rd = &rdStr
					}
					switch cc.sortBy {
					case "release_date":
						rd = &cc.ascLowStr
						if key == "b" {
							rd = &cc.ascMidStr
						} else if key == "c" {
							rd = &cc.ascHighStr
						}
					case "created_at":
						createdAt = cc.ascLow.(int64)
						if key == "b" {
							createdAt = cc.ascMid.(int64)
						} else if key == "c" {
							createdAt = cc.ascHigh.(int64)
						}
					case "updated_at":
						updatedAt = cc.ascLow.(int64)
						if key == "b" {
							updatedAt = cc.ascMid.(int64)
						} else if key == "c" {
							updatedAt = cc.ascHigh.(int64)
						}
					case "last_accessed":
						lastAccessed = cc.ascLow.(int64)
						if key == "b" {
							lastAccessed = cc.ascMid.(int64)
						} else if key == "c" {
							lastAccessed = cc.ascHigh.(int64)
						}
					}
					seedImageMetaRow(t, db, key, "poster", rd, createdAt, updatedAt, lastAccessed)
				}

				seedOne("a", nil)
				seedOne("b", nil)
				seedOne("c", nil)

				items, _, err := ListImageMetaByKind(db, "poster", cc.sortBy, dir, 1, 10)
				if err != nil {
					t.Fatalf("ListImageMetaByKind: %v", err)
				}
				if len(items) != 3 {
					t.Fatalf("got %d items, want 3", len(items))
				}

				want := []string{"a", "b", "c"}
				if dir == "DESC" {
					want = []string{"c", "b", "a"}
				}
				for i, key := range want {
					if items[i].CacheKey != key {
						keys := []string{items[0].CacheKey, items[1].CacheKey, items[2].CacheKey}
						t.Errorf("%s %s: order %v, want %v", cc.sortBy, dir, keys, want)
						break
					}
				}
			})
		}
	}

	t.Run("invalid_sort_by_defaults_to_created_at_DESC", func(t *testing.T) {
		db := newImageMetaTestDB(t)
		defer db.Close()

		// created_at: a=oldest, b=mid, c=newest. Bad sort_by should fall back
		// to created_at DESC → [c, b, a].
		release := "2020-01-01"
		seedImageMetaRow(t, db, "a", "poster", &release, 100, 100, 0)
		seedImageMetaRow(t, db, "b", "poster", &release, 200, 200, 0)
		seedImageMetaRow(t, db, "c", "poster", &release, 300, 300, 0)

		items, _, err := ListImageMetaByKind(db, "poster", "not_a_column", "DESC", 1, 10)
		if err != nil {
			t.Fatalf("ListImageMetaByKind: %v", err)
		}
		want := []string{"c", "b", "a"}
		for i, key := range want {
			if items[i].CacheKey != key {
				t.Errorf("order: got %v, want %v", keys(items), want)
				break
			}
		}
	})

	t.Run("invalid_sort_dir_defaults_to_DESC", func(t *testing.T) {
		db := newImageMetaTestDB(t)
		defer db.Close()

		release := "2020-01-01"
		seedImageMetaRow(t, db, "a", "poster", &release, 100, 100, 0)
		seedImageMetaRow(t, db, "b", "poster", &release, 200, 200, 0)
		seedImageMetaRow(t, db, "c", "poster", &release, 300, 300, 0)

		items, _, err := ListImageMetaByKind(db, "poster", "created_at", "garbage", 1, 10)
		if err != nil {
			t.Fatalf("ListImageMetaByKind: %v", err)
		}
		want := []string{"c", "b", "a"}
		for i, key := range want {
			if items[i].CacheKey != key {
				t.Errorf("order: got %v, want %v", keys(items), want)
				break
			}
		}
	})

	// Tied sort-column values fall back to `cache_key <dir>` so that flipping
	// the direction visibly reverses the list even when every row ties on the
	// sort column (e.g. same-second created_at, or last_accessed = 0).
	t.Run("ties_fall_back_to_cache_key_in_sort_direction", func(t *testing.T) {
		db := newImageMetaTestDB(t)
		defer db.Close()

		release := "2020-01-01"
		// Identical created_at AND updated_at AND last_accessed on all rows.
		seedImageMetaRow(t, db, "a", "poster", &release, 100, 100, 0)
		seedImageMetaRow(t, db, "b", "poster", &release, 100, 100, 0)
		seedImageMetaRow(t, db, "c", "poster", &release, 100, 100, 0)

		for _, sortBy := range []string{"created_at", "updated_at", "last_accessed"} {
			items, _, err := ListImageMetaByKind(db, "poster", sortBy, "ASC", 1, 10)
			if err != nil {
				t.Fatalf("ListImageMetaByKind: %v", err)
			}
			if got := keys(items); got[0] != "a" || got[1] != "b" || got[2] != "c" {
				t.Errorf("%s ASC ties: got %v, want [a b c]", sortBy, got)
			}

			items, _, err = ListImageMetaByKind(db, "poster", sortBy, "DESC", 1, 10)
			if err != nil {
				t.Fatalf("ListImageMetaByKind: %v", err)
			}
			if got := keys(items); got[0] != "c" || got[1] != "b" || got[2] != "a" {
				t.Errorf("%s DESC ties: got %v, want [c b a]", sortBy, got)
			}
		}
	})

	// Regression (2026-08-11): the web UI sends lowercase "asc"/"desc", but
	// the allowlist only held uppercase — every UI direction flip silently
	// fell back to DESC and sorting appeared broken in the live app while
	// the uppercase-only unit tests stayed green.
	t.Run("lowercase_direction_is_normalized", func(t *testing.T) {
		db := newImageMetaTestDB(t)
		defer db.Close()

		release := "2020-01-01"
		seedImageMetaRow(t, db, "a", "poster", &release, 100, 100, 0)
		seedImageMetaRow(t, db, "b", "poster", &release, 200, 200, 0)
		seedImageMetaRow(t, db, "c", "poster", &release, 300, 300, 0)

		items, _, err := ListImageMetaByKind(db, "poster", "created_at", "asc", 1, 10)
		if err != nil {
			t.Fatalf("ListImageMetaByKind: %v", err)
		}
		if got := keys(items); got[0] != "a" || got[1] != "b" || got[2] != "c" {
			t.Errorf("created_at asc (lowercase): got %v, want [a b c]", got)
		}

		items, _, err = ListImageMetaByKind(db, "poster", "created_at", "desc", 1, 10)
		if err != nil {
			t.Fatalf("ListImageMetaByKind: %v", err)
		}
		if got := keys(items); got[0] != "c" || got[1] != "b" || got[2] != "a" {
			t.Errorf("created_at desc (lowercase): got %v, want [c b a]", got)
		}
	})

	// Lock in SQLite NULL ordering for release_date so the frontend's
	// within-group comparator can mirror it: NULLs sort FIRST in ASC and LAST
	// in DESC.
	t.Run("release_date_nulls_first_in_asc_last_in_desc", func(t *testing.T) {
		db := newImageMetaTestDB(t)
		defer db.Close()

		early := "2020-01-01"
		late := "2022-01-01"
		seedImageMetaRow(t, db, "null-row", "poster", nil, 100, 100, 0)
		seedImageMetaRow(t, db, "early-row", "poster", &early, 100, 100, 0)
		seedImageMetaRow(t, db, "late-row", "poster", &late, 100, 100, 0)

		items, _, err := ListImageMetaByKind(db, "poster", "release_date", "ASC", 1, 10)
		if err != nil {
			t.Fatalf("ListImageMetaByKind: %v", err)
		}
		if got := keys(items); got[0] != "null-row" || got[1] != "early-row" || got[2] != "late-row" {
			t.Errorf("release_date ASC: got %v, want [null-row early-row late-row]", got)
		}

		items, _, err = ListImageMetaByKind(db, "poster", "release_date", "DESC", 1, 10)
		if err != nil {
			t.Fatalf("ListImageMetaByKind: %v", err)
		}
		if got := keys(items); got[0] != "late-row" || got[1] != "early-row" || got[2] != "null-row" {
			t.Errorf("release_date DESC: got %v, want [late-row early-row null-row]", got)
		}
	})
}

func keys(items []ImageMetaItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.CacheKey
	}
	return out
}

// TestListImageMetaByKind_EmptyIsNonNil guards the admin list contract: an
// empty kind (e.g. right after "Clear posters") must return a non-nil empty
// slice so the handler encodes "items": [] rather than null — the web list
// view iterates items directly and kept showing stale rows on null.
func TestListImageMetaByKind_EmptyIsNonNil(t *testing.T) {
	db := newImageMetaTestDB(t)
	items, total, err := ListImageMetaByKind(db, "poster", "", "", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if items == nil || len(items) != 0 || total != 0 {
		t.Fatalf("got items=%#v total=%d, want non-nil empty slice and 0", items, total)
	}
	b, _ := json.Marshal(map[string]any{"items": items})
	if string(b) != `{"items":[]}` {
		t.Errorf("encoded %s, want {\"items\":[]}", b)
	}
}

// TestImageMeta_TitleKeyRoundTrip: title_key is written on insert, updated
// on conflict, and returned by the admin list.
func TestImageMeta_TitleKeyRoundTrip(t *testing.T) {
	db := newImageMetaTestDB(t)
	if err := UpsertImageMeta(db, "kitsu/13658_x", nil, "poster", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := UpsertImageMeta(db, "kitsu/13658_x", nil, "poster", "tmdb:series-46261", strPtr("Fairy Tail: Final Series")); err != nil {
		t.Fatal(err)
	}
	items, _, err := ListImageMetaByKind(db, "poster", "", "", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].TitleKey != "tmdb:series-46261" {
		t.Fatalf("got %+v, want one row with title_key tmdb:series-46261", items)
	}
	if items[0].Title == nil || *items[0].Title != "Fairy Tail: Final Series" {
		t.Errorf("title = %v, want Fairy Tail: Final Series", items[0].Title)
	}
}

func strPtr(s string) *string { return &s }

// A failed flush keeps its touches for the next one (they used to be dropped).
func TestTouchImageAccess_FailedFlushRetried(t *testing.T) {
	db := newImageMetaTestDB(t)
	defer db.Close()
	db.SetMaxOpenConns(1)
	seedImageMetaRow(t, db, "a", "poster", nil, 1, 1, 1)
	TouchImageAccess(db, "a")
	if _, err := db.Exec(`ALTER TABLE image_meta RENAME TO image_meta_away`); err != nil {
		t.Fatal(err)
	}
	FlushImageAccess(db) // fails: table missing
	if _, err := db.Exec(`ALTER TABLE image_meta_away RENAME TO image_meta`); err != nil {
		t.Fatal(err)
	}
	FlushImageAccess(db)
	if got := readLastAccessed(t, db, "a"); got == 1 {
		t.Fatal("the touch from the failed flush was lost")
	}
}

func TestImageMeta_ArtworkSourceRoundTrip(t *testing.T) {
	db := newImageMetaTestDB(t)
	if err := UpsertImageMeta(db, "imdb/tt1_x", nil, "poster", "tmdb:movie-1", nil); err != nil {
		t.Fatal(err)
	}
	items, _, err := ListImageMetaByKind(db, "poster", "", "", 1, 10)
	if err != nil || len(items) != 1 || items[0].ArtworkSource != "" {
		t.Fatalf("before: %+v %v", items, err)
	}
	if err := SetImageArtworkSourceCtx(context.Background(), db, "imdb/tt1_x", "f"); err != nil {
		t.Fatal(err)
	}
	// A later re-upsert (re-render) keeps the column until the source is set again.
	if err := UpsertImageMeta(db, "imdb/tt1_x", nil, "poster", "tmdb:movie-1", nil); err != nil {
		t.Fatal(err)
	}
	items, _, _ = ListImageMetaByKind(db, "poster", "", "", 1, 10)
	if len(items) != 1 || items[0].ArtworkSource != "f" {
		t.Fatalf("after: %+v", items)
	}
}

func TestImageMeta_LastKeyRecorded(t *testing.T) {
	db := newImageMetaTestDB(t)
	if _, err := db.Exec("INSERT INTO api_keys (id, name) VALUES (7, 'plex')"); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"imdb/tt1_x", "imdb/tt2_x", "imdb/tt3_x", "imdb/tt4_x", "imdb/tt5_x"} {
		if err := UpsertImageMeta(db, k, nil, "poster", "t:"+k, nil); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	_ = TouchImageAccessByCtx(ctx, db, "imdb/tt1_x", 7)
	_ = TouchImageAccessByCtx(ctx, db, "imdb/tt2_x", FreeKeyID)
	_ = TouchImageAccessByCtx(ctx, db, "imdb/tt3_x", 99) // key since deleted
	_ = TouchImageAccessCtx(ctx, db, "imdb/tt4_x")       // no key known
	_ = TouchImageAccessByCtx(ctx, db, "imdb/tt5_x", AdminFetchID)
	// No explicit flush: listing writes the pending serves first.
	items, _, err := ListImageMetaByKind(db, "poster", "", "", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, it := range items {
		name := "<nil>"
		if it.LastKeyName != nil {
			name = *it.LastKeyName
		}
		got[it.CacheKey] = name
	}
	want := map[string]string{"imdb/tt1_x": "plex", "imdb/tt2_x": "Free key", "imdb/tt3_x": "<nil>", "imdb/tt4_x": "<nil>", "imdb/tt5_x": "Admin fetch"}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: last key %q, want %q", k, got[k], w)
		}
	}
	// A later request without a key (e.g. a background refresh) keeps the stored key.
	time.Sleep(1100 * time.Millisecond)
	_ = TouchImageAccessCtx(ctx, db, "imdb/tt1_x")
	FlushImageAccess(db)
	items, _, _ = ListImageMetaByKind(db, "poster", "", "", 1, 10)
	for _, it := range items {
		if it.CacheKey == "imdb/tt1_x" && (it.LastKeyName == nil || *it.LastKeyName != "plex") {
			t.Errorf("a touch without a key cleared the last key: %+v", it)
		}
	}
}

// TestImageMetaForTitle: the key itself and its variants, newest first; not a
// longer id that merely shares the prefix, not another kind.
func TestImageMetaForTitle(t *testing.T) {
	db := newImageMetaTestDB(t)
	for _, r := range []struct {
		key, kind string
		updated   int64
	}{
		{"imdb/tt1", "p", 100}, {"imdb/tt1_t_en@x", "p", 300}, {"imdb/tt12", "p", 400},
		{"imdb/tt1_f", "b", 500}, {"tmdb/movie-1", "p", 600},
	} {
		if _, err := db.Exec(`INSERT INTO image_meta (cache_key, image_type, created_at, updated_at) VALUES (?, ?, 0, ?)`, r.key, r.kind, r.updated); err != nil {
			t.Fatal(err)
		}
	}
	items, err := ImageMetaForTitleCtx(context.Background(), db, "p", "imdb/tt1")
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, it := range items {
		keys = append(keys, it.CacheKey)
	}
	if strings.Join(keys, ",") != "imdb/tt1_t_en@x,imdb/tt1" {
		t.Errorf("got %v, want [imdb/tt1_t_en@x imdb/tt1]", keys)
	}
	if items, _ := ImageMetaForTitleCtx(context.Background(), db, "p", "imdb/tt9"); items == nil || len(items) != 0 {
		t.Errorf("unknown id: got %#v, want empty non-nil", items)
	}
}
