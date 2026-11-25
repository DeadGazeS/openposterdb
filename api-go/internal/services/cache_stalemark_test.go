package services

import (
	"os"
	"path/filepath"
	"testing"
)

// A render the text check marked stale (mtime at the epoch) must count as
// stale even for an old title, whose stale window is 0 ("never stale").
func TestReadCache_StaleMarkWinsOverNeverStale(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.jpg")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if e, err := ReadCache(path, 0); err != nil || e.IsStale {
		t.Fatalf("a fresh file with staleSecs 0 is not stale: %+v %v", e, err)
	}
	if err := MarkCacheStale(path); err != nil {
		t.Fatal(err)
	}
	if e, err := ReadCache(path, 0); err != nil || !e.IsStale {
		t.Fatalf("a marked file must be stale with staleSecs 0: %+v %v", e, err)
	}
	if stale, err := CacheIsStale(path, 0); err != nil || !stale {
		t.Fatalf("CacheIsStale must see the mark: %v %v", stale, err)
	}
}
