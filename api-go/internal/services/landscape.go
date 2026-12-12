package services

import (
	"context"
	"database/sql"
	"log/slog"
	"reflect"
	"slices"
	"strings"
)

// The landscape kind has one setting per backdrop setting (Landscape* /
// landscape_* next to Backdrop* / backdrop_*). Where a stored configuration
// predates landscape — an upgraded database, an older backup — landscape
// starts from the backdrop values instead of the defaults.

// copyBackdropFields sets every Landscape<X> field of the struct v points to
// to its Backdrop<X> field.
func copyBackdropFields(v reflect.Value) {
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		rest, ok := strings.CutPrefix(t.Field(i).Name, "Landscape")
		if !ok {
			continue
		}
		if src := v.FieldByName("Backdrop" + rest); src.IsValid() {
			v.Field(i).Set(src)
		}
	}
}

// CopyBackdropToLandscape sets every landscape setting to its backdrop value.
func (s *RenderSettings) CopyBackdropToLandscape() {
	copyBackdropFields(reflect.ValueOf(s).Elem())
	s.LandscapeLayout.Order = slices.Clone(s.BackdropLayout.Order) // no shared backing array
}

// CopyBackdropToLandscape sets every per-key landscape column to its backdrop
// value.
func (s *APIKeySettings) CopyBackdropToLandscape() {
	copyBackdropFields(reflect.ValueOf(s).Elem())
}

// LandscapeUnset reports whether every landscape field of the row is empty:
// a row (or backup entry) from before landscape. A row saved since always has
// a badge style and a layout.
func (s *APIKeySettings) LandscapeUnset() bool {
	v := reflect.ValueOf(s).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		if strings.HasPrefix(t.Field(i).Name, "Landscape") && !v.Field(i).IsZero() {
			return false
		}
	}
	return true
}

// LandscapeGlobalsFromBackdrop returns the landscape_* global settings that
// carry the backdrop values of globals (legacy backdrop keys resolved as
// ParseGlobalRenderSettings does), or nil when globals already hold a
// landscape_* key or hold no backdrop_* key.
func LandscapeGlobalsFromBackdrop(globals map[string]string) map[string]string {
	hasBackdrop := false
	for k := range globals {
		if strings.HasPrefix(k, "landscape_") {
			return nil
		}
		if strings.HasPrefix(k, "backdrop_") {
			hasBackdrop = true
		}
	}
	if !hasBackdrop {
		return nil
	}
	s := ParseGlobalRenderSettings(globals)
	s.CopyBackdropToLandscape()
	all := RenderSettingsToMap(&s)
	out := make(map[string]string, 14)
	for _, spec := range RenderSettingFields {
		if spec.Kind == "landscape" {
			out[spec.JSONName] = all[spec.JSONName]
		}
	}
	return out
}

// landscapeColumnDDL is the column definition of each per-key landscape
// column: the backdrop column's type and default.
var landscapeColumnDDL = []struct{ name, ddl string }{
	{"landscape_ratings_limit", "INTEGER NOT NULL DEFAULT 5"},
	{"landscape_badge_style", "TEXT NOT NULL DEFAULT 'v'"},
	{"landscape_label_style", "TEXT NOT NULL DEFAULT 'i'"},
	{"landscape_text_size", "INTEGER NOT NULL DEFAULT 100"},
	{"landscape_badge_size", "INTEGER NOT NULL DEFAULT 100"},
	{"landscape_badge_width", "INTEGER NOT NULL DEFAULT 100"},
	{"landscape_badge_height", "INTEGER NOT NULL DEFAULT 100"},
	{"landscape_logo_size", "INTEGER NOT NULL DEFAULT 100"},
	{"landscape_layout", `TEXT NOT NULL DEFAULT '{"top":{"per_row":5,"rows":1,"start":"r"},"right":{"per_row":0,"rows":0,"start":"c"},"bottom":{"per_row":0,"rows":0,"start":"c"},"left":{"per_row":0,"rows":0,"start":"c"},"order":["bottom","top","left","right"]}'`},
	{"landscape_badge_direction", "TEXT NOT NULL DEFAULT 'v'"},
	{"landscape_edge_inset_x", "INTEGER NOT NULL DEFAULT 0"},
	{"landscape_edge_inset_y", "INTEGER NOT NULL DEFAULT 0"},
	{"landscape_badge_shape", "TEXT NOT NULL DEFAULT 'r'"},
	{"landscape_badge_alpha", "INTEGER NOT NULL DEFAULT 80"},
}

// MigrateLandscapeSettingsCtx adds the per-key landscape columns and fills
// each one it adds with the row's backdrop value, then gives the global
// settings landscape_* keys from the backdrop ones (LandscapeGlobalsFromBackdrop).
// Migrations replay on every start: a column that exists is left alone, and
// the globals are copied only on the first run (landscapeGlobalsMigratedKey),
// so the copy happens once. One transaction, so a failure leaves nothing half-copied.
func MigrateLandscapeSettingsCtx(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if err := migrateLandscapeKeys(ctx, tx); err != nil {
		return err
	}
	if err := migrateLandscapeGlobals(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func migrateLandscapeKeys(ctx context.Context, tx *sql.Tx) error {
	cols, err := tableColumnTypes(ctx, tx, "api_key_settings")
	if err != nil {
		return err
	}
	if len(cols) == 0 { // no table yet
		return nil
	}
	var sets []string
	legacySize := false // landscape_badge_size still to be set from size names
	for _, c := range landscapeColumnDDL {
		if _, ok := cols[c.name]; ok {
			continue
		}
		if _, err := tx.ExecContext(ctx, "ALTER TABLE api_key_settings ADD COLUMN "+c.name+" "+c.ddl); err != nil {
			return err
		}
		src := "backdrop_" + strings.TrimPrefix(c.name, "landscape_")
		if _, ok := cols[src]; !ok {
			continue // nothing to copy: the column keeps its default
		}
		if c.name == "landscape_badge_size" {
			// Before upgrade v004 (which runs after the migrations) the
			// backdrop column may still be the Rust-era TEXT enum: only an
			// integer is copied here, the size names below.
			sets = append(sets, c.name+" = CASE WHEN typeof("+src+") = 'integer' THEN "+src+" ELSE 100 END")
			legacySize = !strings.EqualFold(cols[src], "INTEGER")
			continue
		}
		sets = append(sets, c.name+" = "+src)
	}
	if len(sets) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "UPDATE api_key_settings SET "+strings.Join(sets, ", ")); err != nil {
		return err
	}
	if legacySize {
		legacy, err := readLegacyBadgeSizes(ctx, tx, "backdrop", "backdrop_badge_size")
		if err != nil {
			return err
		}
		for id, pct := range legacy {
			if _, err := tx.ExecContext(ctx, "UPDATE api_key_settings SET landscape_badge_size = ? WHERE api_key_id = ?", int32(pct), id); err != nil {
				return err
			}
		}
	}
	slog.Info("api_key_settings landscape columns added from backdrop", "columns", len(sets))
	return nil
}

// landscapeGlobalsMigratedKey marks in global_settings that the global
// landscape settings were set up (copied from backdrop, or nothing to copy).
// No "landscape_" prefix: LandscapeGlobalsFromBackdrop would take it for a
// landscape setting.
const landscapeGlobalsMigratedKey = "migrated_landscape_from_backdrop"

func migrateLandscapeGlobals(ctx context.Context, tx *sql.Tx) error {
	var done int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM global_settings WHERE key = ?", landscapeGlobalsMigratedKey).Scan(&done); err != nil {
		return err
	}
	if done > 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, "SELECT key, value FROM global_settings")
	if err != nil {
		return err
	}
	globals := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			rows.Close()
			return err
		}
		globals[k] = v
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	add := LandscapeGlobalsFromBackdrop(globals)
	for k, v := range add {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO global_settings (key, value) VALUES (?, ?)", k, v); err != nil {
			return err
		}
	}
	if len(add) > 0 {
		slog.Info("global landscape settings copied from backdrop", "keys", len(add))
	}
	_, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO global_settings (key, value) VALUES (?, '1')", landscapeGlobalsMigratedKey)
	return err
}
