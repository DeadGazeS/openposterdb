package app

import (
	"database/sql"
	"reflect"
	"testing"
)

// migrationsWithoutLandscape is Migrations without the landscape entry: a
// database as it was before the landscape settings existed.
func migrationsWithoutLandscape(t *testing.T) []Migration {
	t.Helper()
	target := reflect.ValueOf(migrateLandscapeSettings).Pointer()
	var out []Migration
	found := false
	for _, m := range Migrations {
		if m.Func != nil && reflect.ValueOf(m.Func).Pointer() == target {
			found = true
			continue
		}
		out = append(out, m)
	}
	if !found {
		t.Fatal("Migrations has no migrateLandscapeSettings entry")
	}
	return out
}

func mustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func assertScalar(t *testing.T, db *sql.DB, query, want string) {
	t.Helper()
	var got sql.NullString
	if err := db.QueryRow(query).Scan(&got); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	if got.String != want {
		t.Errorf("%s = %q, want %q", query, got.String, want)
	}
}

// The landscape migration copies the backdrop values once: per key (new
// columns) and global (landscape_* keys), and a later run changes nothing.
func TestMigration_LandscapeCopiesBackdrop(t *testing.T) {
	db := newSchemaTestDB(t)
	db.SetMaxOpenConns(1)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(db, migrationsWithoutLandscape(t)); err != nil {
		t.Fatal(err)
	}
	if cols, err := tableColumnSet(t, db, "api_key_settings"); err != nil || cols["landscape_ratings_limit"] {
		t.Fatalf("landscape column before the migration (err %v)", err)
	}
	mustExec(t, db, `INSERT INTO admin_users (id, username, password_hash) VALUES (1, 'admin', 'x')`)
	mustExec(t, db, `INSERT INTO api_keys (id, name, key_hash, key_prefix, created_by) VALUES (1, 'k', 'h', 'p', 1)`)
	mustExec(t, db, `INSERT INTO api_key_settings (api_key_id) VALUES (1)`)
	mustExec(t, db, `UPDATE api_key_settings SET backdrop_ratings_limit = 2, backdrop_badge_style = 'h', backdrop_edge_inset_y = 9,
		backdrop_layout = '{"order":["top"]}', backdrop_badge_alpha = 40`)
	mustExec(t, db, `INSERT INTO global_settings(key, value) VALUES('backdrop_text_size','150')`)

	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatal(err)
	}
	assertScalar(t, db, `SELECT landscape_ratings_limit FROM api_key_settings LIMIT 1`, "2")
	assertScalar(t, db, `SELECT landscape_badge_style FROM api_key_settings LIMIT 1`, "h")
	assertScalar(t, db, `SELECT landscape_edge_inset_y FROM api_key_settings LIMIT 1`, "9")
	assertScalar(t, db, `SELECT landscape_layout FROM api_key_settings LIMIT 1`, `{"order":["top"]}`)
	assertScalar(t, db, `SELECT landscape_badge_alpha FROM api_key_settings LIMIT 1`, "40")
	// The legacy TEXT badge size column (converted by upgrade v004 after the
	// migrations) does not leak a text value into the INTEGER landscape column.
	assertScalar(t, db, `SELECT typeof(landscape_badge_size) FROM api_key_settings LIMIT 1`, "integer")
	assertScalar(t, db, `SELECT value FROM global_settings WHERE key='landscape_text_size'`, "150")

	// Once: later backdrop changes are not copied again on the next start.
	mustExec(t, db, `UPDATE api_key_settings SET backdrop_ratings_limit = 4`)
	mustExec(t, db, `UPDATE global_settings SET value = '170' WHERE key = 'backdrop_text_size'`)
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatal(err)
	}
	assertScalar(t, db, `SELECT landscape_ratings_limit FROM api_key_settings LIMIT 1`, "2")
	assertScalar(t, db, `SELECT value FROM global_settings WHERE key='landscape_text_size'`, "150")
}

// A Rust-era legacy badge size name in the TEXT column becomes its percent in
// the landscape column, as upgrade v004 does for backdrop.
func TestMigration_LandscapeLegacyBadgeSize(t *testing.T) {
	db := newSchemaTestDB(t)
	db.SetMaxOpenConns(1)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(db, migrationsWithoutLandscape(t)); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO admin_users (id, username, password_hash) VALUES (1, 'admin', 'x')`)
	mustExec(t, db, `INSERT INTO api_keys (id, name, key_hash, key_prefix, created_by) VALUES (1, 'k', 'h', 'p', 1)`)
	mustExec(t, db, `INSERT INTO api_key_settings (api_key_id, backdrop_badge_size) VALUES (1, 'xl')`)
	if err := migrateLandscapeSettings(db); err != nil {
		t.Fatal(err)
	}
	var got int
	if err := db.QueryRow(`SELECT landscape_badge_size FROM api_key_settings`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got == 100 || got == 0 {
		t.Errorf("landscape_badge_size = %d, want the percent of legacy 'xl'", got)
	}
}

// "Once" holds without relying on landscape_* keys staying around: with the
// landscape keys gone (manual cleanup, a partial writer) and backdrop keys
// present, a later start copies nothing.
func TestMigration_LandscapeGlobalsCopyOnceWithoutLandscapeKeys(t *testing.T) {
	db := newSchemaTestDB(t)
	db.SetMaxOpenConns(1)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(db, migrationsWithoutLandscape(t)); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO global_settings(key, value) VALUES('backdrop_text_size','150')`)
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatal(err)
	}
	assertScalar(t, db, `SELECT value FROM global_settings WHERE key='landscape_text_size'`, "150")

	mustExec(t, db, `DELETE FROM global_settings WHERE key LIKE 'landscape_%'`)
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatal(err)
	}
	assertScalar(t, db, `SELECT COUNT(*) FROM global_settings WHERE key LIKE 'landscape_%'`, "0")
}

// A fresh install has nothing to copy, and the copy must not happen later
// either: backdrop keys written after the first start (without landscape
// ones) stay backdrop-only.
func TestMigration_LandscapeGlobalsFreshInstallNeverCopies(t *testing.T) {
	db := newSchemaTestDB(t)
	db.SetMaxOpenConns(1)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO global_settings(key, value) VALUES('backdrop_text_size','150')`)
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatal(err)
	}
	assertScalar(t, db, `SELECT COUNT(*) FROM global_settings WHERE key LIKE 'landscape_%'`, "0")
}
