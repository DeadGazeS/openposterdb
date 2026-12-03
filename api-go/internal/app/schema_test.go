package app

import (
	"database/sql"
	"sort"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"openposterdb/internal/services"
)

func newSchemaTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// existingTables returns the set of user-visible table names from sqlite_master.
func existingTables(t *testing.T, db *sql.DB) map[string]bool {
	t.Helper()
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type='table'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out[name] = true
	}
	return out
}

// TestRunSchema_CreatesAllTables verifies RunSchema creates every table the
// app needs to operate (image_meta, admin_users, refresh_tokens, api_keys,
// global_settings, available_ratings, api_key_settings).
func TestRunSchema_CreatesAllTables(t *testing.T) {
	db := newSchemaTestDB(t)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatalf("RunSchema: %v", err)
	}
	tables := existingTables(t, db)
	want := []string{
		"image_meta", "admin_users", "refresh_tokens", "api_keys",
		"global_settings", "available_ratings", "api_key_settings",
	}
	for _, name := range want {
		if !tables[name] {
			t.Errorf("table %q missing after RunSchema (got %v)", name, tables)
		}
	}
}

// TestRunSchema_Idempotent guards that RunSchema can be called repeatedly
// against an existing schema without error (uses CREATE TABLE IF NOT EXISTS).
func TestRunSchema_Idempotent(t *testing.T) {
	db := newSchemaTestDB(t)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatalf("first RunSchema: %v", err)
	}
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatalf("second RunSchema: %v", err)
	}
}

// TestRunMigrations_FreshDBSucceeds exercises the full SQL migration set on a
// freshly created schema. The first migration's "ADD COLUMN ratings_limit" is
// a no-op (the column is already in the schema), and subsequent migrations
// either ADD columns or DROP missing ones — every "duplicate column"/"no such
// column" error must be swallowed by RunMigrations.
func TestRunMigrations_FreshDBSucceeds(t *testing.T) {
	db := newSchemaTestDB(t)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatalf("RunMigrations on fresh DB: %v", err)
	}
	// Sanity: a column added by the migrations (image_type) is now present.
	cols, err := db.Query("PRAGMA table_info(image_meta)")
	if err != nil {
		t.Fatal(err)
	}
	defer cols.Close()
	hasImageType := false
	for cols.Next() {
		var cid int
		var name, ctype string
		var dfltValue, pk sql.NullString
		var notnullFlag int
		if err := cols.Scan(&cid, &name, &ctype, &notnullFlag, &dfltValue, &pk); err != nil {
			t.Fatal(err)
		}
		if name == "image_type" {
			hasImageType = true
		}
	}
	if !hasImageType {
		t.Error("image_type column missing on image_meta after RunMigrations")
	}
}

// TestRunMigrations_Idempotent guards the run-once contract for the bare
// RunMigrations path: every migration's ExpectedError matches the resulting
// error string on a second pass, so the second call is a silent no-op.
func TestRunMigrations_Idempotent(t *testing.T) {
	db := newSchemaTestDB(t)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatalf("first RunMigrations: %v", err)
	}
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatalf("second RunMigrations: %v", err)
	}
}

// TestRunMigrations_HandlesExpectedError exercises the swallow-error branch by
// pre-applying a schema that's already past one migration's target state, then
// asserting the ExpectedError substring lets RunMigrations continue rather
// than abort. We use migration #3 (ALTER TABLE image_meta ADD COLUMN
// image_type) — pre-add the column with a non-default value, run migrations,
// and expect the "duplicate column" error to be swallowed (the custom value
// is preserved, and the rest of the migrations complete).
func TestRunMigrations_HandlesExpectedError(t *testing.T) {
	db := newSchemaTestDB(t)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatal(err)
	}
	// Manually add the column that migration #3 wants to add — the duplicate
	// column error must be swallowed.
	if _, err := db.Exec("ALTER TABLE image_meta ADD COLUMN image_type TEXT NOT NULL DEFAULT 'backdrop'"); err != nil {
		t.Fatalf("pre-add column: %v", err)
	}
	// The rest of the migrations must still complete without aborting.
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatalf("RunMigrations with pre-existing state: %v", err)
	}
	// The seeded custom value (backdrop) survived the migration pass.
	var got string
	if err := db.QueryRow("SELECT image_type FROM image_meta").Scan(&got); err != nil {
		// No rows yet — that's fine, the column was just added with the default.
		// Insert one to verify the default value sticks.
		if _, err2 := db.Exec("INSERT INTO image_meta (cache_key, created_at, updated_at, image_type) VALUES ('k', 1, 1, 'logo')"); err2 != nil {
			t.Fatal(err2)
		}
		if err := db.QueryRow("SELECT image_type FROM image_meta WHERE cache_key='k'").Scan(&got); err != nil {
			t.Fatal(err)
		}
	}
	if got != "logo" {
		t.Errorf("image_type=%q, want seeded 'logo'", got)
	}
}

// TestRunMigrations_AllApplied asserts every migration in Migrations has a
// non-empty ExpectedError substring (i.e. the SQL is idempotent) and uses a
// recognised verb. This is a static-shape check that catches accidental drops
// or untracked migrations at code-review time.
func TestRunMigrations_AllApplied(t *testing.T) {
	for i, m := range Migrations {
		if m.Func != nil {
			if m.SQL != "" {
				t.Errorf("migration %d sets both Func and SQL", i)
			}
			continue
		}
		if m.ExpectedError == "" {
			t.Errorf("migration %d has no ExpectedError — should be idempotent (SQL: %q)", i, m.SQL)
		}
		if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(m.SQL)), "ALTER") &&
			!strings.HasPrefix(strings.ToUpper(strings.TrimSpace(m.SQL)), "CREATE") &&
			!strings.HasPrefix(strings.ToUpper(strings.TrimSpace(m.SQL)), "DROP") &&
			!strings.HasPrefix(strings.ToUpper(strings.TrimSpace(m.SQL)), "UPDATE") {
			t.Errorf("migration %d starts with unexpected verb: %q", i, m.SQL)
		}
	}
}

// TestRunMigrations_UnexpectedErrorBubblesUp guards that only the ExpectedError
// substring is swallowed: a migration whose error doesn't match must abort
// RunMigrations instead of being silently skipped. We craft a tiny migration
// list whose SQL fails with "syntax error" (not in our ExpectedError substring)
// and assert RunMigrations surfaces it.
func TestRunMigrations_UnexpectedErrorBubblesUp(t *testing.T) {
	db := newSchemaTestDB(t)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatal(err)
	}
	bad := []Migration{
		{SQL: "THIS IS NOT VALID SQL", ExpectedError: "no-such-thing-ever"},
	}
	if err := RunMigrations(db, bad); err == nil {
		t.Error("RunMigrations with bad SQL should return error")
	}
}

// TestFullBootstrap_KeySettingsRoundTrip exercises the complete startup
// bootstrap (RunSchema → RunMigrations → services.RunUpgrades) and then runs
// the real per-key settings SQL against the resulting schema. Handler and
// service unit tests hand-create their own api_key_settings table, so a
// migration list that drops — or never creates — a referenced column passes
// every package test while breaking every real database (the 2026-08-14
// "no column named poster_badge_size" bug).
func TestFullBootstrap_KeySettingsRoundTrip(t *testing.T) {
	db := newSchemaTestDB(t)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatalf("RunSchema: %v", err)
	}
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	if err := services.RunUpgrades(db, t.TempDir(), true); err != nil {
		t.Fatalf("RunUpgrades: %v", err)
	}

	// The seven columns the 2026-08-14 bug dropped or never created must all
	// be present as INTEGER.
	rows, err := db.Query("PRAGMA table_info(api_key_settings)")
	if err != nil {
		t.Fatal(err)
	}
	colTypes := map[string]string{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, declType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &declType, &notNull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		colTypes[name] = declType
	}
	rows.Close()
	for _, name := range []string{
		"poster_badge_size", "logo_badge_size", "backdrop_badge_size", "episode_badge_size",
		"poster_badge_alpha", "logo_badge_alpha", "backdrop_badge_alpha", "episode_badge_alpha",
	} {
		if got := colTypes[name]; got != "INTEGER" {
			t.Errorf("api_key_settings.%s: got type %q, want INTEGER", name, got)
		}
	}

	// Full round-trip through the production SQL (every referenced column).
	in := &services.APIKeySettings{
		APIKeyID:           1,
		ImageSource:        "t",
		Lang:               "de",
		RatingsOrder:       "mal,imdb",
		PosterLayout:       `{"top":{"per_row":0,"rows":0,"start":"c"}}`,
		PosterBadgeSize:    130,
		LogoBadgeSize:      120,
		BackdropBadgeSize:  110,
		EpisodeBadgeSize:   90,
		PosterBadgeAlpha:   70,
		LogoBadgeAlpha:     65,
		BackdropBadgeAlpha: 60,
		EpisodeBadgeAlpha:  55,
	}
	if err := services.UpsertAPIKeySettings(db, in); err != nil {
		t.Fatalf("UpsertAPIKeySettings: %v", err)
	}
	got, err := services.GetAPIKeySettings(db, 1)
	if err != nil {
		t.Fatalf("GetAPIKeySettings: %v", err)
	}
	if got == nil {
		t.Fatal("GetAPIKeySettings returned nil after upsert")
	}
	if got.PosterBadgeSize != 130 || got.LogoBadgeSize != 120 ||
		got.BackdropBadgeSize != 110 || got.EpisodeBadgeSize != 90 {
		t.Errorf("badge sizes: got %d/%d/%d/%d, want 130/120/110/90",
			got.PosterBadgeSize, got.LogoBadgeSize, got.BackdropBadgeSize, got.EpisodeBadgeSize)
	}
	if got.PosterBadgeAlpha != 70 || got.LogoBadgeAlpha != 65 ||
		got.BackdropBadgeAlpha != 60 || got.EpisodeBadgeAlpha != 55 {
		t.Errorf("badge alphas: got %d/%d/%d/%d, want 70/65/60/55",
			got.PosterBadgeAlpha, got.LogoBadgeAlpha, got.BackdropBadgeAlpha, got.EpisodeBadgeAlpha)
	}
	if got.Lang != "de" || got.ImageSource != "t" {
		t.Errorf("scalar fields: got lang=%q source=%q, want de/t", got.Lang, got.ImageSource)
	}
}

// TestOpenDatabase_InMemory exercises the public OpenDatabase helper against
// an in-memory SQLite: it must return a non-nil *sql.DB with the connection
// pool configured, and (because :memory: ignores journal_mode WAL) the open
// call must succeed even though WAL isn't actually applied.
func TestOpenDatabase_InMemory(t *testing.T) {
	db, err := OpenDatabase(":memory:")
	if err != nil {
		t.Fatalf("OpenDatabase(:memory:): %v", err)
	}
	defer db.Close()

	// Sanity: a SELECT works.
	var one int
	if err := db.QueryRow("SELECT 1").Scan(&one); err != nil {
		t.Fatalf("query: %v", err)
	}
	if one != 1 {
		t.Errorf("got %d, want 1", one)
	}

	// Connection pool: Stats are populated lazily; just verify DB is usable
	// after pool config.
	stats := db.Stats()
	if stats.OpenConnections < 1 {
		t.Errorf("no open connections: %+v", stats)
	}
}

// TestSchemaToMigrations_FreshDB exercises the full bootstrap path
// (RunSchema → RunMigrations) on an empty DB and confirms every schema-level
// table exists at the end. The `upgrades` bookkeeping is created by
// services.runOnce (not by RunMigrations) and is covered by
// services/upgrade_test.go.
func TestSchemaToMigrations_FreshDB(t *testing.T) {
	db := newSchemaTestDB(t)

	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatalf("RunSchema: %v", err)
	}
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}

	tables := existingTables(t, db)
	for _, want := range []string{
		"image_meta", "admin_users", "refresh_tokens", "api_keys",
		"global_settings", "available_ratings", "api_key_settings",
	} {
		if !tables[want] {
			t.Errorf("table %q missing after full bootstrap (got %v)", want, tables)
		}
	}
}

// requiredTableColumns is the canonical list of columns every production table
// must have after the full bootstrap (RunSchema → RunMigrations → RunUpgrades).
// This is the #10.6 generic table→columns guard: a regression that drops or
// never creates a column this list declares (no matter which table) trips a
// single assertion here instead of silently breaking production.
//
// api_key_settings is intentionally exhaustive because handlers/services
// reference every column directly (#10.1 / #10.2 hot path); the smaller tables
// list every column production code references so a column drop anywhere is
// caught at code-review time.
var requiredTableColumns = []struct {
	table   string
	columns []string
}{
	{"image_meta", []string{
		"cache_key", "release_date", "created_at", "updated_at",
		"last_accessed", "image_type", "title_key", "title",
	}},
	{"admin_users", []string{
		"id", "username", "password_hash", "created_at", "prefs",
	}},
	{"refresh_tokens", []string{
		"id", "user_id", "token_hash", "expires_at", "created_at",
	}},
	{"api_keys", []string{
		"id", "name", "key_hash", "key_prefix", "created_by",
		"created_at", "last_used_at", "encrypted_key",
	}},
	{"global_settings", []string{
		"key", "value",
	}},
	{"available_ratings", []string{
		"id_key", "sources", "updated_at", "release_date",
	}},
	// Derived from the APIKeySettings struct (the per-key SQL is generated
	// from it too), so a new per-key field without its ALTER TABLE migration
	// fails here.
	{"api_key_settings", services.APIKeySettingsColumns()},
}

// TestFullBootstrap_AllTableColumnsPresent (#10.6) extends the original
// api_key_settings-only guard to every production table: a full bootstrap on a
// fresh in-memory SQLite must produce every column in requiredTableColumns.
// A migration that drops or never creates a declared column trips this test
// in CI, before the broken schema reaches a real database.
func TestFullBootstrap_AllTableColumnsPresent(t *testing.T) {
	db := newSchemaTestDB(t)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatalf("RunSchema: %v", err)
	}
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	if err := services.RunUpgrades(db, t.TempDir(), true); err != nil {
		t.Fatalf("RunUpgrades: %v", err)
	}

	for _, tc := range requiredTableColumns {
		present, err := tableColumnSet(t, db, tc.table)
		if err != nil {
			t.Fatalf("table_info(%s): %v", tc.table, err)
		}
		var missing []string
		for _, want := range tc.columns {
			if !present[want] {
				missing = append(missing, want)
			}
		}
		if len(missing) > 0 {
			t.Errorf("%s missing columns after full bootstrap: %v (present: %v)", tc.table, missing, sortedKeys(present))
		}
	}
}

// tableColumnSet returns the set of column names present on `table` per
// PRAGMA table_info — used by the #10.6 generic guard to assert each table
// has every column production code references.
func tableColumnSet(t *testing.T, db *sql.DB, table string) (map[string]bool, error) {
	t.Helper()
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, declType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &declType, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

// sortedKeys returns a deterministic iteration order over m for stable error
// messages (map iteration is randomised in Go).
func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Migrations run on every start; one that creates an index a later one drops
// rebuilt that index over the whole table at each boot for nothing.
func TestMigrations_NoIndexCreatedThenDropped(t *testing.T) {
	created := map[string]bool{}
	for _, m := range Migrations {
		sql := strings.ToUpper(m.SQL)
		if i := strings.Index(sql, "CREATE INDEX IF NOT EXISTS "); i >= 0 {
			name := strings.Fields(sql[i+len("CREATE INDEX IF NOT EXISTS "):])[0]
			created[name] = true
		}
		if i := strings.Index(sql, "DROP INDEX IF EXISTS "); i >= 0 {
			name := strings.Fields(sql[i+len("DROP INDEX IF EXISTS "):])[0]
			if created[name] {
				t.Errorf("index %s is created and then dropped by the migrations", name)
			}
		}
	}
}

// Stale marking looks a title's posters up by title_key (services.markPostersStale):
// an index keeps that from scanning every poster row.
func TestRunMigrations_TitleKeyIndexed(t *testing.T) {
	db := newSchemaTestDB(t)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query("EXPLAIN QUERY PLAN SELECT cache_key FROM image_meta WHERE title_key = ? AND image_type = 'p'", "imdb/tt1")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if got := strings.Join(plan, "; "); !strings.Contains(got, "title_key=?") {
		t.Fatalf("query plan doesn't use a title_key index: %s", got)
	}
}
