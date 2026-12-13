package services

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func RunUpgradesCtx(ctx context.Context, db *sql.DB, cacheDir string, externalCacheOnly bool) error {
	if _, err := db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS upgrades (name TEXT PRIMARY KEY, completed_at INTEGER NOT NULL)"); err != nil {
		return err
	}

	if err := runOnceCtx(ctx, db, "v001_backdrop_cache_keys", func() error {
		return upgradeV001Ctx(ctx, db, cacheDir, externalCacheOnly)
	}); err != nil {
		return err
	}

	if err := runOnceCtx(ctx, db, "v002_backdrop_position_direction_cache", func() error {
		return upgradeV002Ctx(ctx, db, cacheDir, externalCacheOnly)
	}); err != nil {
		return err
	}

	if err := runOnceCtx(ctx, db, "v003_badge_shape_background_cache", func() error {
		return upgradeV003Ctx(ctx, db, cacheDir, externalCacheOnly)
	}); err != nil {
		return err
	}

	if err := runOnceCtx(ctx, db, "v004_badge_size_int_columns", func() error {
		return upgradeV004Ctx(ctx, db)
	}); err != nil {
		return err
	}

	if err := runOnceCtx(ctx, db, "v005_rust_render_cache", func() error {
		n, f, err := sweepRenderCacheCtx(ctx, db, cacheDir, externalCacheOnly, func(_, key string) bool {
			return HasRustOnlyCacheToken(key)
		})
		slog.Info("Rust-era rendered cache removed", "db_rows", n, "files", f)
		return err
	}); err != nil {
		return err
	}

	// Render epochs: renders of old titles are never stale, so a change to
	// the render output only reaches them through this sweep. Each kind is
	// compared with its own epoch, so a bump for one kind keeps the others'
	// renders. Recorded (runOnce) only after it succeeded; a failure is
	// retried on the next boot.
	if err := runOnceCtx(ctx, db, renderEpochUpgradeName(), func() error {
		n, f, err := sweepRenderCacheCtx(ctx, db, cacheDir, externalCacheOnly, renderEpochObsolete)
		slog.Info("renders from older epochs removed", "epochs", renderEpochs, "db_rows", n, "files", f)
		return err
	}); err != nil {
		return err
	}

	return nil
}

// rustOnlyCacheTokens are cache-key segments only the Rust version wrote:
// named badge sizes, badge backgrounds, and badge positions. The Go keys use
// .bz<n>, .ba<n>, and .ly<hash> instead, so a key holding any of these can
// never be requested again.
var rustOnlyCacheTokens = map[string]bool{
	"bxs": true, "bs": true, "bm": true, "bl": true, "bxl": true,
	"bgd": true, "bgk": true, "bgt": true, "bgn": true,
	"pbc": true, "ptc": true, "pl": true, "pr": true, "ptl": true, "ptr": true, "pbl": true, "pbr": true,
}

// HasRustOnlyCacheToken reports whether a rendered cache key (or file name)
// was produced by the Rust version.
func HasRustOnlyCacheToken(key string) bool {
	for seg := range strings.SplitSeq(key, ".") {
		if rustOnlyCacheTokens[seg] {
			return true
		}
	}
	return false
}

// renderEpochUpgradeName names the sweep after every kind's epoch, so a
// bump of any one of them runs it again. Single-epoch names (render_epoch_1)
// were used before epochs were per kind.
func renderEpochUpgradeName() string {
	kinds := make([]string, 0, len(renderEpochs))
	for k := range renderEpochs {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	var b strings.Builder
	b.WriteString("render_epochs")
	for _, k := range kinds {
		fmt.Fprintf(&b, "_%s%d", k, renderEpochs[k])
	}
	return b.String()
}

// renderEpochObsolete reports whether a render of kind (single letter, as
// image_meta.image_type) is from an older epoch than its kind's current one.
// A render of no known kind is obsolete only below every current epoch.
func renderEpochObsolete(kind, key string) bool {
	e := cacheKeyRenderEpoch(key)
	if cur := RenderEpochFor(kind); cur > 0 {
		return e != cur
	}
	for _, cur := range renderEpochs {
		if e >= cur {
			return false
		}
	}
	return true
}

// cacheKeyRenderEpoch returns the render epoch recorded in a cache key (the
// ".re<n>" segment), or 0 for keys written before epochs existed.
func cacheKeyRenderEpoch(key string) int {
	epoch := 0
	for seg := range strings.SplitSeq(key, ".") {
		if len(seg) > 2 && strings.HasPrefix(seg, "re") {
			if n, err := strconv.Atoi(seg[2:]); err == nil && n > 0 {
				epoch = n
			}
		}
	}
	return epoch
}

// renderSubdirs hold rendered images; base/ (downloaded artwork) and
// preview/ are not part of the rendered cache sweeps.
var renderSubdirs = []string{"posters", "logos", "backdrops", "landscapes", "episodes"}

// sweepRenderCacheCtx deletes image_meta rows and rendered files whose kind
// (single letter, "" when a row has none) and key match obsolete. Files are
// skipped under externalCacheOnly.
func sweepRenderCacheCtx(ctx context.Context, db *sql.DB, cacheDir string, externalCacheOnly bool, obsolete func(kind, key string) bool) (dbRows, files int64, err error) {
	rows, err := db.QueryContext(ctx, "SELECT cache_key, COALESCE(image_type, '') FROM image_meta")
	if err != nil {
		return 0, 0, err
	}
	var doomed []string
	for rows.Next() {
		var key, kind string
		if err := rows.Scan(&key, &kind); err != nil {
			rows.Close()
			return 0, 0, err
		}
		if obsolete(kind, key) {
			doomed = append(doomed, key)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	if len(doomed) > 0 {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return 0, 0, err
		}
		stmt, err := tx.PrepareContext(ctx, "DELETE FROM image_meta WHERE cache_key = ?")
		if err != nil {
			tx.Rollback()
			return 0, 0, err
		}
		for _, key := range doomed {
			res, err := stmt.ExecContext(ctx, key)
			if err != nil {
				stmt.Close()
				tx.Rollback()
				return 0, 0, err
			}
			n, _ := res.RowsAffected()
			dbRows += n
		}
		stmt.Close()
		if err := tx.Commit(); err != nil {
			return 0, 0, err
		}
	}

	if externalCacheOnly {
		return dbRows, 0, nil
	}
	for _, sub := range renderSubdirs {
		root := filepath.Join(cacheDir, sub)
		kind := renderedSubdirs[sub]
		werr := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return filepath.SkipDir
				}
				return err
			}
			if d.IsDir() || strings.HasPrefix(d.Name(), ".tmp-") {
				return nil
			}
			name := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			if !obsolete(kind, name) {
				return nil
			}
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
			files++
			return nil
		})
		if werr != nil {
			return dbRows, files, werr
		}
	}
	if files > 0 {
		notePurge()
	}
	return dbRows, files, nil
}

func RunUpgrades(db *sql.DB, cacheDir string, externalCacheOnly bool) error {
	return RunUpgradesCtx(context.Background(), db, cacheDir, externalCacheOnly)
}

// v001: Migrate backdrop cache keys from `_b@` to `_b_f@`
func upgradeV001Ctx(ctx context.Context, db *sql.DB, cacheDir string, externalCacheOnly bool) error {
	// DB step
	result, err := db.ExecContext(ctx,
		"UPDATE image_meta SET cache_key = replace(cache_key, '_b@', '_b_f@') "+
			"WHERE image_type = 'b' AND instr(cache_key, '_b@') > 0",
	)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	slog.Info("backdrop cache keys migrated in DB (_b@ → _b_f@)", "db_rows", rows)

	// Filesystem step
	if externalCacheOnly {
		slog.Info("backdrop filesystem rename skipped (external_cache_only)")
		return nil
	}

	backdropDir := filepath.Join(cacheDir, "backdrops")
	renamed, err := renameFilesV001(backdropDir)
	if err != nil {
		return err
	}
	slog.Info("backdrop cache files renamed (_b@ → _b_f@)", "fs_renamed", renamed)
	return nil
}

func renameFilesV001(dir string) (uint64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	var count uint64
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			n, err := renameFilesV001(path)
			if err != nil {
				return count, err
			}
			count += n
		} else {
			name := entry.Name()
			if strings.Contains(name, "_b@") && !strings.Contains(name, "_b_f@") && !strings.Contains(name, "_b_t@") {
				newName := strings.Replace(name, "_b@", "_b_f@", 1)
				newPath := filepath.Join(dir, newName)
				if err := os.Rename(path, newPath); err != nil {
					return count, err
				}
				count++
			}
		}
	}
	return count, nil
}

// v002: Insert `.ptr` (TopRight) and `.dv` (Vertical) into backdrop cache keys
func upgradeV002Ctx(ctx context.Context, db *sql.DB, cacheDir string, externalCacheOnly bool) error {
	// DB step
	var total uint64

	// Same patterns as the Rust upgrade
	// (upgrade/v002_backdrop_position_direction_cache.rs): ".sv.l" →
	// ".ptr.sv.l" and ".lt.b" → ".lt.dv.b", first occurrence only.
	for _, style := range []string{"sv", "sh", "sd"} {
		old := "." + style + ".l"
		newVal := ".ptr." + style + ".l"
		oldLen := len(old)
		result, err := db.ExecContext(ctx,
			"UPDATE image_meta SET cache_key = "+
				"substr(cache_key, 1, instr(cache_key, '"+old+"') - 1) || '"+newVal+"' || "+
				"substr(cache_key, instr(cache_key, '"+old+"') + "+strconv.Itoa(oldLen)+") "+
				"WHERE image_type = 'b' AND instr(cache_key, '"+old+"') > 0 AND instr(cache_key, '.ptr.') = 0",
		)
		if err != nil {
			return err
		}
		n, _ := result.RowsAffected()
		total += uint64(n)
	}

	for _, label := range []string{"lt", "li", "lo"} {
		old := "." + label + ".b"
		newVal := "." + label + ".dv.b"
		oldLen := len(old)
		result, err := db.ExecContext(ctx,
			"UPDATE image_meta SET cache_key = "+
				"substr(cache_key, 1, instr(cache_key, '"+old+"') - 1) || '"+newVal+"' || "+
				"substr(cache_key, instr(cache_key, '"+old+"') + "+strconv.Itoa(oldLen)+") "+
				"WHERE image_type = 'b' AND instr(cache_key, '"+old+"') > 0 AND instr(cache_key, '.dv.') = 0",
		)
		if err != nil {
			return err
		}
		n, _ := result.RowsAffected()
		total += uint64(n)
	}

	slog.Info("backdrop cache keys migrated (added position/direction suffixes)", "db_rows", total)

	// Filesystem step
	if externalCacheOnly {
		slog.Info("backdrop position/direction filesystem rename skipped")
		return nil
	}

	backdropDir := filepath.Join(cacheDir, "backdrops")
	renamed, err := renameFilesV002(backdropDir)
	if err != nil {
		return err
	}
	slog.Info("backdrop cache files renamed (added position/direction suffixes)", "fs_renamed", renamed)
	return nil
}

func renameFilesV002(dir string) (uint64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	var count uint64
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			n, err := renameFilesV002(path)
			if err != nil {
				return count, err
			}
			count += n
		} else {
			name := entry.Name()
			if newName := migrateNameV002(name); newName != nil {
				newPath := filepath.Join(dir, *newName)
				if err := os.Rename(path, newPath); err != nil {
					return count, err
				}
				count++
			}
		}
	}
	return count, nil
}

func migrateNameV002(name string) *string {
	if strings.Contains(name, ".ptr.") && strings.Contains(name, ".dv.") {
		return nil
	}

	result := name
	modified := false

	if !strings.Contains(result, ".ptr.") {
		for _, style := range []string{".sv.l", ".sh.l", ".sd.l"} {
			if idx := strings.Index(result, style); idx >= 0 {
				result = result[:idx] + ".ptr" + result[idx:]
				modified = true
				break
			}
		}
	}

	if !strings.Contains(result, ".dv.") {
		pairs := [][2]string{
			{".lt.b", ".lt.dv.b"},
			{".li.b", ".li.dv.b"},
			{".lo.b", ".lo.dv.b"},
		}
		for _, p := range pairs {
			if strings.Contains(result, p[0]) {
				result = strings.Replace(result, p[0], p[1], 1)
				modified = true
				break
			}
		}
	}

	if modified {
		return &result
	}
	return nil
}

// v003: Insert `.shr.bgd` (default rounded shape + default background) after badge size token
func upgradeV003Ctx(ctx context.Context, db *sql.DB, cacheDir string, externalCacheOnly bool) error {
	// DB step
	sizeTokens := []string{".bxs.", ".bs.", ".bm.", ".bl.", ".bxl."}
	defaultSuffix := "shr.bgd."
	var total uint64

	for _, token := range sizeTokens {
		newToken := token + defaultSuffix
		oldLen := len(token)
		result, err := db.ExecContext(ctx,
			"UPDATE image_meta SET cache_key = "+
				"substr(cache_key, 1, instr(cache_key, '"+token+"') - 1) || '"+newToken+"' || "+
				"substr(cache_key, instr(cache_key, '"+token+"') + "+strconv.Itoa(oldLen)+") "+
				"WHERE instr(cache_key, '"+token+"') > 0 AND instr(cache_key, '.bg') = 0",
		)
		if err != nil {
			return err
		}
		n, _ := result.RowsAffected()
		total += uint64(n)
	}

	slog.Info("cache keys migrated (added shape/background suffixes)", "db_rows", total)

	// Filesystem step
	if externalCacheOnly {
		slog.Info("shape/background filesystem rename skipped")
		return nil
	}

	subdirs := []string{"posters", "logos", "backdrops", "episodes"}
	var renamed uint64
	for _, sub := range subdirs {
		n, err := renameFilesV003(filepath.Join(cacheDir, sub))
		if err != nil {
			return err
		}
		renamed += n
	}
	slog.Info("cache files renamed (added shape/background suffixes)", "fs_renamed", renamed)
	return nil
}

func renameFilesV003(dir string) (uint64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	var count uint64
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			n, err := renameFilesV003(path)
			if err != nil {
				return count, err
			}
			count += n
		} else {
			name := entry.Name()
			if newName := migrateNameV003(name); newName != nil {
				newPath := filepath.Join(dir, *newName)
				if err := os.Rename(path, newPath); err != nil {
					return count, err
				}
				count++
			}
		}
	}
	return count, nil
}

func migrateNameV003(name string) *string {
	if strings.Contains(name, ".bg") {
		return nil
	}

	sizeTokens := []string{".bxs.", ".bs.", ".bm.", ".bl.", ".bxl."}
	defaultSuffix := "shr.bgd."
	for _, token := range sizeTokens {
		if strings.Contains(name, token) {
			newToken := token + defaultSuffix
			result := strings.Replace(name, token, newToken, 1)
			return &result
		}
	}
	return nil
}

// v004: ensure the four per-kind *_badge_size columns on api_key_settings
// exist as INTEGER NOT NULL DEFAULT 100 (percent scale).
//
// Historical context: the flat schema migration list
// (internal/app/schema_data.go) still carries the legacy TEXT enum ADDs for
// these columns, and once carried DROP entries that ran *after* the INTEGER
// ADDs — in a list that replays in full on every boot, so every database
// ended up with no *_badge_size columns at all (the 2026-08-14 "no column
// named poster_badge_size" bug). The INTEGER ADDs in the flat list can never
// fire (a TEXT or v004-created column always exists first), so the conversion
// lives here as a one-shot upgrade:
//   - missing          → ADD COLUMN ... INTEGER NOT NULL DEFAULT 100
//   - present as TEXT  → DROP + re-ADD; Rust-era size names ("xs".."xl") are
//     read first and written back as percents (PercentFromLegacySize)
//   - present INTEGER  → no-op
//
// It all runs in one transaction (SQLite DDL is transactional): a crash or
// error after a DROP rolls back to the TEXT column and its Rust-era values,
// and the upgrade, not yet recorded, runs again on the next boot.
func upgradeV004Ctx(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := upgradeV004Tx(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func upgradeV004Tx(ctx context.Context, db dbtx) error {
	cols, err := tableColumnTypes(ctx, db, "api_key_settings")
	if err != nil {
		return err
	}
	var created, converted int
	for _, kind := range []string{"poster", "logo", "backdrop", "episode"} {
		name := kind + "_badge_size"
		declType, exists := cols[name]
		if exists && strings.EqualFold(declType, "INTEGER") {
			continue
		}
		// The DROP/ADD pair tolerates its expected failures ("no such
		// column" / "duplicate column") instead of erroring: RunUpgrades
		// admits concurrent callers (runOnceCtx only dedups the
		// bookkeeping insert), so a racer may drop or create the column
		// between our pragma read and these statements. The end state —
		// exactly one INTEGER column — is the same either way.
		// Rust-era values ("xs".."xl") are read before the DROP and written
		// back as percents once the INTEGER column exists.
		var legacy map[int64]ScalePercent
		if exists {
			legacy, err = readLegacyBadgeSizes(ctx, db, kind, name)
			if err != nil {
				return err
			}
			if _, err := db.ExecContext(ctx, "ALTER TABLE api_key_settings DROP COLUMN "+name); err != nil {
				if !strings.Contains(strings.ToLower(err.Error()), "no such column") {
					return err
				}
			}
			converted++
		} else {
			created++
		}
		if _, err := db.ExecContext(ctx, "ALTER TABLE api_key_settings ADD COLUMN "+name+" INTEGER NOT NULL DEFAULT 100"); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				return err
			}
		}
		for id, pct := range legacy {
			if _, err := db.ExecContext(ctx, "UPDATE api_key_settings SET "+name+" = ? WHERE api_key_id = ?", int32(pct), id); err != nil {
				return err
			}
		}
	}
	slog.Info("api_key_settings badge_size columns ensured INTEGER", "created", created, "converted", converted)
	return nil
}

// readLegacyBadgeSizes returns the non-default percent for every row whose
// TEXT badge_size column holds a Rust-era size name.
func readLegacyBadgeSizes(ctx context.Context, db dbtx, kind, column string) (map[int64]ScalePercent, error) {
	rows, err := db.QueryContext(ctx, "SELECT api_key_id, CAST("+column+" AS TEXT) FROM api_key_settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]ScalePercent{}
	for rows.Next() {
		var id int64
		var v sql.NullString
		if err := rows.Scan(&id, &v); err != nil {
			return nil, err
		}
		if pct, ok := PercentFromLegacySize(kind, v.String); ok && pct != DefaultScalePercent() {
			out[id] = pct
		}
	}
	return out, rows.Err()
}

// tableColumnTypes returns the declared column types of the given table as
// reported by PRAGMA table_info, keyed by column name. Callers pass a fixed
// table name — the PRAGMA form does not support bound parameters.
func tableColumnTypes(ctx context.Context, db dbtx, table string) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, "PRAGMA table_info("+table+")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, declType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &declType, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		out[name] = declType
	}
	return out, rows.Err()
}

func runOnceCtx(ctx context.Context, db *sql.DB, name string, f func() error) error {
	var exists int
	if err := db.QueryRowContext(ctx, "SELECT 1 FROM upgrades WHERE name = ?", name).Scan(&exists); err == nil {
		return nil
	}
	slog.Info("running data upgrade", "name", name)
	if err := f(); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO upgrades (name, completed_at) VALUES (?, unixepoch())", name); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "unique") &&
			!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			return err
		}
	}
	slog.Info("data upgrade complete", "name", name)
	return nil
}
