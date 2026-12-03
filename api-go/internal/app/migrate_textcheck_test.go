package app

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

// An artwork_text_check table from before the profile column is rebuilt keyed
// by (image_url, profile); old rows keep their verdicts, their profile taken
// from the version. Running it again changes nothing.
func TestMigrateTextCheckProfile(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE artwork_text_check (image_url TEXT PRIMARY KEY, version TEXT NOT NULL, verdict TEXT NOT NULL,
		box_pct REAL NOT NULL DEFAULT 0, title_match INTEGER NOT NULL DEFAULT 0, checked_at INTEGER NOT NULL);
		INSERT INTO artwork_text_check (image_url, version, verdict, checked_at) VALUES ('a', '2', 'clean', 1), ('b', 'g1', 'text', 2);`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := migrateTextCheckProfile(db); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	for url, want := range map[string]string{"a": "anime/clean", "b": "general/text"} {
		var profile, verdict string
		if err := db.QueryRow(`SELECT profile, verdict FROM artwork_text_check WHERE image_url = ?`, url).Scan(&profile, &verdict); err != nil {
			t.Fatal(err)
		}
		if got := profile + "/" + verdict; got != want {
			t.Errorf("%s: got %s, want %s", url, got, want)
		}
	}
	// Both profiles of one URL now fit.
	if _, err := db.Exec(`INSERT INTO artwork_text_check (image_url, profile, version, verdict, checked_at) VALUES ('a', 'general', 'g1', 'text', 3)`); err != nil {
		t.Fatalf("second profile row: %v", err)
	}
}

// A fresh database gets the new table from the schema; the migration is a no-op.
func TestMigrateTextCheckProfile_FreshSchema(t *testing.T) {
	db := newSchemaTestDB(t)
	db.SetMaxOpenConns(1)
	if err := RunSchema(db, SchemaSQL); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(db, Migrations); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO artwork_text_check (image_url, profile, version, verdict, checked_at) VALUES ('a', 'anime', '2', 'clean', 1), ('a', 'general', 'g1', 'text', 1)`); err != nil {
		t.Fatal(err)
	}
}
