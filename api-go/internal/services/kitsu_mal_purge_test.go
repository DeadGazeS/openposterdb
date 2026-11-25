package services

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestPurgeKitsuMALRendersOnce(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	if _, err := db.Exec(`
CREATE TABLE global_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE image_meta (cache_key TEXT PRIMARY KEY, image_type TEXT NOT NULL DEFAULT 'p');
INSERT INTO image_meta VALUES ('kitsu/1', 'p'), ('mal/2_t_en', 'b'), ('imdb/tt1', 'p'), ('kitsus/1', 'p');`); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(rel string) string {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
		return p
	}
	gone := []string{write("posters/kitsu/1.jpg"), write("backdrops/mal/2.jpg"), write("posters/mal/3.jpg")}
	kept := []string{write("posters/imdb/tt1.jpg"), write("logos/kitsu/1.png"), write("base/x.jpg")}

	ctx := context.Background()
	ran, err := PurgeKitsuMALRendersOnce(ctx, db, dir)
	if err != nil || !ran {
		t.Fatalf("first run: ran=%v err=%v", ran, err)
	}
	for _, p := range gone {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s should be removed", p)
		}
	}
	for _, p := range kept {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s should stay: %v", p, err)
		}
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM image_meta`).Scan(&n)
	if n != 2 {
		t.Errorf("image_meta rows left = %d, want 2 (imdb/tt1, kitsus/1)", n)
	}

	// Once only: a new Kitsu render made after the upgrade stays.
	fresh := write("posters/kitsu/9.jpg")
	if ran, err := PurgeKitsuMALRendersOnce(ctx, db, dir); err != nil || ran {
		t.Fatalf("second run: ran=%v err=%v", ran, err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("the second start must not purge again")
	}
}
