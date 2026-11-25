package services

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
)

// kitsuMALPurgedKey marks in global_settings that the one-time purge below ran.
const kitsuMALPurgedKey = "artwork_order_kitsu_mal_purged"

// PurgeKitsuMALRendersOnce removes, once per install, the cached poster and
// backdrop renders requested by kitsu:/mal: id. Before the artwork source list
// those always used Kitsu/MAL art ("match the ID"); now the list decides, and
// with Kitsu/MAL off (the default) they get TMDB art. The cache key didn't
// change, so without this the old renders would stay until they refresh.
// Reports whether it ran.
func PurgeKitsuMALRendersOnce(ctx context.Context, db *sql.DB, cacheDir string) (bool, error) {
	if db == nil {
		return false, nil
	}
	done, err := GetGlobalSettingCtx(ctx, db, kitsuMALPurgedKey)
	if err != nil || done != "" {
		return false, err
	}
	if cacheDir != "" {
		for _, sub := range []string{ImageSubdir("poster"), ImageSubdir("backdrop")} {
			for _, idType := range []string{"kitsu", "mal"} {
				if err := os.RemoveAll(filepath.Join(cacheDir, sub, idType)); err != nil {
					return false, err
				}
			}
		}
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM image_meta WHERE image_type IN ('p', 'b') AND (cache_key LIKE 'kitsu/%' OR cache_key LIKE 'mal/%')`); err != nil {
		return false, err
	}
	return true, SetGlobalSettingCtx(ctx, db, kitsuMALPurgedKey, "1")
}
