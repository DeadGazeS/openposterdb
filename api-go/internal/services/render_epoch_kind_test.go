package services

import (
	"os"
	"path/filepath"
	"testing"
)

// Only backdrop and landscape output changed in epoch 2: posters, logos, and
// episodes keep epoch 1, so their renders survive the upgrade.
func TestRenderEpochFor_PerKind(t *testing.T) {
	want := map[string]int{"poster": 1, "logo": 1, "episode": 1, "backdrop": 2, "landscape": 2}
	for kind, epoch := range want {
		if got := RenderEpochFor(kind); got != epoch {
			t.Errorf("RenderEpochFor(%q) = %d, want %d", kind, got, epoch)
		}
		s := DefaultRenderSettings()
		if got := cacheKeyRenderEpoch("imdb/tt1" + SettingsCacheSuffix(&s, kind, nil)); got != epoch {
			t.Errorf("%s key carries epoch %d, want %d", kind, got, epoch)
		}
	}
}

// The epoch sweep removes only renders whose own kind moved on: an epoch-1
// poster stays, an epoch-1 backdrop goes (row and file).
func TestRunUpgrades_EpochSweepIsPerKind(t *testing.T) {
	db := upgradeTestDB(t)
	cacheDir := t.TempDir()
	if err := RunUpgrades(db, cacheDir, false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM upgrades WHERE name = ?", renderEpochUpgradeName()); err != nil {
		t.Fatal(err)
	}
	type entry struct{ typ, sub, key string }
	poster := entry{"p", "posters", "imdb/tt1@mil.sv.zm.re1"}
	backdrop := entry{"b", "backdrops", "imdb/tt1_b_f@mil.sv.zm.re1"}
	for _, e := range []entry{poster, backdrop} {
		p := filepath.Join(cacheDir, e.sub, filepath.FromSlash(e.key)+".jpg")
		os.MkdirAll(filepath.Dir(p), 0755)
		if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO image_meta (cache_key, image_type, created_at, updated_at) VALUES (?, ?, 1, 1)`,
			e.key, e.typ); err != nil {
			t.Fatal(err)
		}
	}
	if err := RunUpgrades(db, cacheDir, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "posters", filepath.FromSlash(poster.key)+".jpg")); err != nil {
		t.Errorf("epoch-1 poster file removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "backdrops", filepath.FromSlash(backdrop.key)+".jpg")); !os.IsNotExist(err) {
		t.Errorf("epoch-1 backdrop file kept (err %v)", err)
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM image_meta WHERE image_type = 'p'`).Scan(&n)
	if n != 1 {
		t.Errorf("poster rows = %d, want 1", n)
	}
	db.QueryRow(`SELECT COUNT(*) FROM image_meta WHERE image_type = 'b'`).Scan(&n)
	if n != 0 {
		t.Errorf("backdrop rows = %d, want 0", n)
	}
}

// Bumping any kind's epoch must change the /c/ hash, or CDN edges keep the
// old renders for their whole max-age.
func TestSettingsHash_ChangesWithRenderEpochs(t *testing.T) {
	s := DefaultRenderSettings()
	before := SettingsHash(&s)
	old := renderEpochs["poster"]
	renderEpochs["poster"] = old + 1
	defer func() { renderEpochs["poster"] = old }()
	if SettingsHash(&s) == before {
		t.Error("SettingsHash unchanged after a render-epoch bump")
	}
}
