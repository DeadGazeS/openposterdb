package app

// SchemaSQL and Migrations are the canonical, version-controlled bootstrap for
// the database. They were lifted out of cmd/server/schema.go so internal tests
// can drive RunSchema/RunMigrations against an in-memory SQLite (the cmd
// package's main-only files aren't importable from tests).
//
// Keep these two variables in sync with the on-disk schema — RunSchema is
// idempotent, but adding a new table or column means appending to this file.

import (
	"context"
	"database/sql"

	"openposterdb/internal/services"
)

var SchemaSQL = []string{
	`CREATE TABLE IF NOT EXISTS image_meta (
		cache_key TEXT PRIMARY KEY,
		release_date TEXT,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		last_accessed INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS admin_users (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		username      TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		created_at    TEXT NOT NULL DEFAULT (datetime('now'))
	)`,
	`CREATE TABLE IF NOT EXISTS refresh_tokens (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id     INTEGER NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
		token_hash  TEXT NOT NULL UNIQUE,
		expires_at  TEXT NOT NULL,
		created_at  TEXT NOT NULL DEFAULT (datetime('now'))
	)`,
	`CREATE TABLE IF NOT EXISTS api_keys (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		name         TEXT NOT NULL,
		key_hash     TEXT NOT NULL UNIQUE,
		key_prefix   TEXT NOT NULL,
		created_by   INTEGER NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
		created_at   TEXT NOT NULL DEFAULT (datetime('now')),
		last_used_at TEXT
	)`,
	`CREATE TABLE IF NOT EXISTS global_settings (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS available_ratings (
		id_key       TEXT PRIMARY KEY,
		sources      TEXT NOT NULL,
		updated_at   INTEGER NOT NULL,
		release_date TEXT
	)`,
	`CREATE TABLE IF NOT EXISTS api_key_settings (
		api_key_id             INTEGER PRIMARY KEY REFERENCES api_keys(id) ON DELETE CASCADE,
		image_source           TEXT NOT NULL DEFAULT 't',
		lang                   TEXT NOT NULL DEFAULT 'en',
		textless               INTEGER NOT NULL DEFAULT 0,
		ratings_limit          INTEGER NOT NULL DEFAULT 3,
		ratings_order          TEXT NOT NULL DEFAULT 'mal,imdb,lb,rt,mc,rta,tmdb,trakt,mdblist,ebert',
		logo_ratings_limit     INTEGER NOT NULL DEFAULT 5,
		backdrop_ratings_limit INTEGER NOT NULL DEFAULT 5,
		poster_badge_style     TEXT NOT NULL DEFAULT 'h',
		logo_badge_style       TEXT NOT NULL DEFAULT 'v',
		backdrop_badge_style   TEXT NOT NULL DEFAULT 'v',
		poster_label_style     TEXT NOT NULL DEFAULT 'i',
		logo_label_style       TEXT NOT NULL DEFAULT 'i',
		backdrop_label_style   TEXT NOT NULL DEFAULT 'i',
		poster_badge_direction TEXT NOT NULL DEFAULT 'd',
		poster_layout TEXT NOT NULL DEFAULT '{"top":{"per_row":0,"rows":0,"start":"c"},"right":{"per_row":0,"rows":0,"start":"c"},"bottom":{"per_row":3,"rows":1,"start":"c"},"left":{"per_row":0,"rows":0,"start":"c"},"order":["bottom","top","left","right"]}',
		logo_layout TEXT NOT NULL DEFAULT '{"top":{"per_row":0,"rows":0,"start":"c"},"right":{"per_row":0,"rows":0,"start":"c"},"bottom":{"per_row":5,"rows":1,"start":"c"},"left":{"per_row":0,"rows":0,"start":"c"},"order":["bottom","top","left","right"]}',
		backdrop_layout TEXT NOT NULL DEFAULT '{"top":{"per_row":5,"rows":1,"start":"r"},"right":{"per_row":0,"rows":0,"start":"c"},"bottom":{"per_row":0,"rows":0,"start":"c"},"left":{"per_row":0,"rows":0,"start":"c"},"order":["bottom","top","left","right"]}',
		episode_layout TEXT NOT NULL DEFAULT '{"top":{"per_row":0,"rows":0,"start":"c"},"right":{"per_row":1,"rows":1,"start":"t"},"bottom":{"per_row":0,"rows":0,"start":"c"},"left":{"per_row":0,"rows":0,"start":"c"},"order":["bottom","top","left","right"]}'
	)`,
	// Last read of each base/ artwork file (path relative to the cache dir),
	// the CACHE_MAX_SIZE sweep's LRU order for base/ (services/cachecap.go).
	`CREATE TABLE IF NOT EXISTS base_access (
		path          TEXT PRIMARY KEY,
		last_accessed INTEGER NOT NULL
	)`,
	// Verdicts of the optional OCR text check (services/textcheck.go): one row
	// per poster URL and profile ("anime", "general"); a re-check of a newer
	// version overwrites it.
	`CREATE TABLE IF NOT EXISTS artwork_text_check (
		image_url   TEXT NOT NULL,
		profile     TEXT NOT NULL DEFAULT 'anime',
		version     TEXT NOT NULL,
		verdict     TEXT NOT NULL,
		box_pct     REAL NOT NULL DEFAULT 0,
		title_match INTEGER NOT NULL DEFAULT 0,
		checked_at  INTEGER NOT NULL,
		PRIMARY KEY (image_url, profile)
	)`,
}

var Migrations = []Migration{
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN ratings_limit INTEGER NOT NULL DEFAULT 3",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN ratings_order TEXT NOT NULL DEFAULT 'mal,imdb,lb,rt,rta,mc,tmdb,trakt'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE image_meta ADD COLUMN image_type TEXT NOT NULL DEFAULT 'poster'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_position TEXT NOT NULL DEFAULT 'bc'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_ratings_limit INTEGER NOT NULL DEFAULT 5",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_ratings_limit INTEGER NOT NULL DEFAULT 5",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_badge_style TEXT NOT NULL DEFAULT 'h'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_badge_style TEXT NOT NULL DEFAULT 'v'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_badge_style TEXT NOT NULL DEFAULT 'v'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_label_style TEXT NOT NULL DEFAULT 'i'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_label_style TEXT NOT NULL DEFAULT 'i'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_label_style TEXT NOT NULL DEFAULT 'i'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_badge_direction TEXT NOT NULL DEFAULT 'd'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE available_ratings ADD COLUMN release_date TEXT",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "CREATE INDEX IF NOT EXISTS idx_available_ratings_updated_at ON available_ratings(updated_at)",
		ExpectedError: "already exists",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_badge_size TEXT NOT NULL DEFAULT 'm'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_badge_size TEXT NOT NULL DEFAULT 'm'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_badge_size TEXT NOT NULL DEFAULT 'm'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "DROP INDEX IF EXISTS idx_image_meta_type",
		ExpectedError: "no such index",
	},
	{
		SQL:           "ALTER TABLE api_key_settings RENAME COLUMN poster_source TO image_source",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings RENAME COLUMN fanart_lang TO lang",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings RENAME COLUMN fanart_textless TO textless",
		ExpectedError: "no such column",
	},
	{
		SQL:           "UPDATE global_settings SET key = 'image_source' WHERE key = 'poster_source'",
		ExpectedError: "no such table",
	},
	{
		SQL:           "UPDATE global_settings SET key = 'lang' WHERE key = 'fanart_lang'",
		ExpectedError: "no such table",
	},
	{
		SQL:           "UPDATE global_settings SET key = 'textless' WHERE key = 'fanart_textless'",
		ExpectedError: "no such table",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_ratings_limit INTEGER NOT NULL DEFAULT 1",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_badge_style TEXT NOT NULL DEFAULT 'v'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_label_style TEXT NOT NULL DEFAULT 'o'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_badge_size TEXT NOT NULL DEFAULT 'l'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_position TEXT NOT NULL DEFAULT 'tr'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_badge_direction TEXT NOT NULL DEFAULT 'v'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_blur INTEGER NOT NULL DEFAULT 0",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_position TEXT NOT NULL DEFAULT 'tr'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_badge_direction TEXT NOT NULL DEFAULT 'v'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN ratings_exclude TEXT NOT NULL DEFAULT ''",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_badge_shape TEXT NOT NULL DEFAULT 'r'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_badge_shape TEXT NOT NULL DEFAULT 'r'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_badge_shape TEXT NOT NULL DEFAULT 'r'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_badge_shape TEXT NOT NULL DEFAULT 'r'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_badge_alpha INTEGER NOT NULL DEFAULT 80",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_badge_alpha INTEGER NOT NULL DEFAULT 80",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_badge_alpha INTEGER NOT NULL DEFAULT 80",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_badge_alpha INTEGER NOT NULL DEFAULT 80",
		ExpectedError: "duplicate column",
	},
	{
		// Rust-era *_badge_background enums → *_badge_alpha, before the DROPs
		// below remove them. No-op once the columns are gone.
		Func: func(db *sql.DB) error {
			return services.ConvertLegacyBadgeBackgroundsCtx(context.Background(), db)
		},
	},
	{
		// Drop the old enum columns (converted to alpha just above).
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN poster_badge_background",
		ExpectedError: "no such column",
	},
	{
		// The logo/backdrop/episode_badge_background columns were added by a
		// later migration but nothing ever reads or writes them (the alpha
		// replaced the background enum). Drop them for DBs that already ran the
		// ADD; fresh DBs never had them and tolerate the failed DROP.
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN logo_badge_background",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN backdrop_badge_background",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN episode_badge_background",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_badge_split INTEGER NOT NULL DEFAULT 0",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_fit TEXT NOT NULL DEFAULT 'native'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_edge_inset_x INTEGER NOT NULL DEFAULT 0",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_edge_inset_y INTEGER NOT NULL DEFAULT 0",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_text_size INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_text_size INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_text_size INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_text_size INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	// NOTE: the four *_badge_size columns exist on every real database either
	// as legacy TEXT (added above) or as INTEGER (created/converted by the
	// one-time v004 upgrade in internal/services/upgrade.go), so these ADDs
	// always no-op on "duplicate column". Do NOT add DROP entries for them to
	// this list: it replays in full on every boot, so a DROP positioned after
	// the ADD deletes the live column on every database (the 2026-08-14
	// "table api_key_settings has no column named poster_badge_size" bug).
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_badge_size INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_badge_size INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_badge_size INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_badge_size INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_badge_width INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_badge_height INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_badge_width INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_badge_height INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_badge_width INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_badge_height INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_badge_width INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_badge_height INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN poster_logo_size INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_logo_size INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN backdrop_logo_size INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_logo_size INTEGER NOT NULL DEFAULT 100",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_position TEXT NOT NULL DEFAULT 'bc'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN logo_badge_split INTEGER NOT NULL DEFAULT 0",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           `ALTER TABLE api_key_settings ADD COLUMN poster_layout TEXT NOT NULL DEFAULT '{"top":{"per_row":0,"rows":0,"start":"c"},"right":{"per_row":0,"rows":0,"start":"c"},"bottom":{"per_row":3,"rows":1,"start":"c"},"left":{"per_row":0,"rows":0,"start":"c"},"order":["bottom","top","left","right"]}'`,
		ExpectedError: "duplicate column",
	},
	{
		SQL:           `ALTER TABLE api_key_settings ADD COLUMN logo_layout TEXT NOT NULL DEFAULT '{"top":{"per_row":0,"rows":0,"start":"c"},"right":{"per_row":0,"rows":0,"start":"c"},"bottom":{"per_row":5,"rows":1,"start":"c"},"left":{"per_row":0,"rows":0,"start":"c"},"order":["bottom","top","left","right"]}'`,
		ExpectedError: "duplicate column",
	},
	{
		SQL:           `ALTER TABLE api_key_settings ADD COLUMN backdrop_layout TEXT NOT NULL DEFAULT '{"top":{"per_row":5,"rows":1,"start":"r"},"right":{"per_row":0,"rows":0,"start":"c"},"bottom":{"per_row":0,"rows":0,"start":"c"},"left":{"per_row":0,"rows":0,"start":"c"},"order":["bottom","top","left","right"]}'`,
		ExpectedError: "duplicate column",
	},
	{
		SQL:           `ALTER TABLE api_key_settings ADD COLUMN episode_layout TEXT NOT NULL DEFAULT '{"top":{"per_row":0,"rows":0,"start":"c"},"right":{"per_row":1,"rows":1,"start":"t"},"bottom":{"per_row":0,"rows":0,"start":"c"},"left":{"per_row":0,"rows":0,"start":"c"},"order":["bottom","top","left","right"]}'`,
		ExpectedError: "duplicate column",
	},
	{
		// Rust-era position / direction / split → *_layout, before the DROPs
		// below remove them. No-op once the columns are gone.
		Func: func(db *sql.DB) error {
			return services.ConvertLegacyBadgeLayoutsCtx(context.Background(), db)
		},
	},
	{
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN poster_position",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN logo_position",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN backdrop_position",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN episode_position",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN poster_badge_split",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN logo_badge_split",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN poster_badges_per_row",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN logo_badges_per_row",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN backdrop_badges_per_row",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings DROP COLUMN episode_badges_per_row",
		ExpectedError: "no such column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN colors TEXT NOT NULL DEFAULT ''",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE admin_users ADD COLUMN prefs TEXT NOT NULL DEFAULT '{}'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE image_meta ADD COLUMN last_accessed INTEGER NOT NULL DEFAULT 0",
		ExpectedError: "duplicate column",
	},
	{
		// Stores the raw key in v2 envelope form (same scheme as source keys
		// — encryptSecret → "v2:<b64(wrappedDEK)>:<b64(nonce||ciphertext)>")
		// so the admin UI can reveal the full key after the create banner is
		// dismissed. Existing rows have NULL here: those keys can never be
		// revealed (the raw is gone with the dismissed banner) and the UI
		// shows the prefix-only fallback.
		SQL:           "ALTER TABLE api_keys ADD COLUMN encrypted_key TEXT",
		ExpectedError: "duplicate column",
	},
	{
		// Per-key override for RenderSettings.UseKitsu (see NOTES.md #13/#14):
		// previously not modelled per-key at all, so the checkbox on a per-key
		// settings form silently no-opped regardless of what was saved.
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN use_kitsu INTEGER NOT NULL DEFAULT 1",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN use_mal INTEGER NOT NULL DEFAULT 1",
		ExpectedError: "duplicate column",
	},
	{
		// Per-key RenderSettings.AnimeArtwork ("id" / "kitsu" / "mal"),
		// see NOTES.md #7.
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN anime_artwork TEXT NOT NULL DEFAULT 'id'",
		ExpectedError: "duplicate column",
	},
	{
		// Artwork source list (artwork_order: k,m,t,f,v) replacing image_source,
		// use_kitsu, use_mal, and anime_artwork. '' = derive from those columns.
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN artwork_order TEXT NOT NULL DEFAULT ''",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN original_lang_first INTEGER NOT NULL DEFAULT 0",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN title_logo INTEGER NOT NULL DEFAULT 0",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN title_logo_position TEXT NOT NULL DEFAULT 'auto'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN title_logo_size INTEGER NOT NULL DEFAULT 70",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN title_logo_kitsu_mal INTEGER NOT NULL DEFAULT 0",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN kitsu_mal_round TEXT NOT NULL DEFAULT 'top'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_numbering TEXT NOT NULL DEFAULT 'tmdb'",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "ALTER TABLE api_key_settings ADD COLUMN episode_seasons_renumbered INTEGER NOT NULL DEFAULT 0",
		ExpectedError: "duplicate column",
	},
	{
		// image_meta.last_key_id: the API key that requested the image last
		// (api_keys.id; -1 the public free key, 0 unknown / not recorded).
		SQL:           "ALTER TABLE image_meta ADD COLUMN last_key_id INTEGER NOT NULL DEFAULT 0",
		ExpectedError: "duplicate column",
	},
	{
		// image_meta.artwork_source: which source the base artwork of a render
		// came from (k/m/t/f/v, see services.ArtworkSources); '' for renders
		// made before the column existed.
		SQL:           "ALTER TABLE image_meta ADD COLUMN artwork_source TEXT NOT NULL DEFAULT ''",
		ExpectedError: "duplicate column",
	},
	{
		// image_meta.title_key groups every cached image of one title in the
		// admin list (NOTES.md #8). '' for rows written before this column.
		SQL:           "ALTER TABLE image_meta ADD COLUMN title_key TEXT NOT NULL DEFAULT ''",
		ExpectedError: "duplicate column",
	},
	{
		// image_meta.title — display name shown in the admin lists (NOTES.md #9).
		SQL:           "ALTER TABLE image_meta ADD COLUMN title TEXT",
		ExpectedError: "duplicate column",
	},
	// Admin image list: one index per allowlisted sort (with the cache_key
	// tiebreaker, scannable in either direction) — the default sort
	// (last_accessed) used to scan and temp-sort every row of the kind.
	{
		SQL:           "CREATE INDEX IF NOT EXISTS idx_image_meta_type_accessed ON image_meta(image_type, last_accessed, cache_key)",
		ExpectedError: "already exists",
	},
	{
		SQL:           "CREATE INDEX IF NOT EXISTS idx_image_meta_type_updated ON image_meta(image_type, updated_at, cache_key)",
		ExpectedError: "already exists",
	},
	{
		SQL:           "CREATE INDEX IF NOT EXISTS idx_image_meta_type_release ON image_meta(image_type, release_date, cache_key)",
		ExpectedError: "already exists",
	},
	{
		SQL:           "CREATE INDEX IF NOT EXISTS idx_image_meta_type_created_key ON image_meta(image_type, created_at, cache_key)",
		ExpectedError: "already exists",
	},
	// Refresh tokens are marked used on rotation (not deleted) so a replayed
	// token can be detected (handlers.RefreshHandler).
	{
		SQL:           "ALTER TABLE refresh_tokens ADD COLUMN used_at INTEGER",
		ExpectedError: "duplicate column",
	},
	{
		SQL:           "DROP INDEX IF EXISTS idx_image_meta_type_created", // superseded (no tiebreaker column)
		ExpectedError: "no such index",
	},
	// Stale marking after a text-check verdict looks a title's posters up by
	// title_key; without this it read every poster row.
	{
		SQL:           "CREATE INDEX IF NOT EXISTS idx_image_meta_title_type ON image_meta(title_key, image_type)",
		ExpectedError: "already exists",
	},
	{
		// artwork_text_check keyed by URL alone: a poster checked under both
		// profiles overwrote the other's verdict. Rebuilt with the profile in
		// the key; the profile of an old row follows from its version.
		Func: migrateTextCheckProfile,
	},
	{
		// Landscape image kind: 14 per-key landscape_* columns filled from
		// the backdrop_* ones, and the global backdrop_* keys copied to
		// landscape_* while none exists (services.MigrateLandscapeSettingsCtx).
		Func: migrateLandscapeSettings,
	},
}

func migrateLandscapeSettings(db *sql.DB) error {
	return services.MigrateLandscapeSettingsCtx(context.Background(), db)
}
