package app

import (
	"database/sql"
	"fmt"
)

// migrateTextCheckProfile rebuilds an artwork_text_check table that is keyed
// by image_url alone into one keyed by (image_url, profile). An old row's
// profile follows from its check version: "g…" is "general", anything else
// "anime". A no-op once the column exists (the migration list replays on every
// boot).
func migrateTextCheckProfile(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(artwork_text_check)`)
	if err != nil {
		return err
	}
	hasTable, hasProfile := false, false
	for rows.Next() {
		var (
			cid, notNull, pk int
			name, typ        string
			dflt             sql.NullString
		)
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		hasTable = true
		if name == "profile" {
			hasProfile = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if !hasTable || hasProfile {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	for _, stmt := range []string{
		`CREATE TABLE artwork_text_check_new (
			image_url   TEXT NOT NULL,
			profile     TEXT NOT NULL DEFAULT 'anime',
			version     TEXT NOT NULL,
			verdict     TEXT NOT NULL,
			box_pct     REAL NOT NULL DEFAULT 0,
			title_match INTEGER NOT NULL DEFAULT 0,
			checked_at  INTEGER NOT NULL,
			PRIMARY KEY (image_url, profile)
		)`,
		`INSERT INTO artwork_text_check_new (image_url, profile, version, verdict, box_pct, title_match, checked_at)
			SELECT image_url, CASE WHEN version LIKE 'g%' THEN 'general' ELSE 'anime' END,
				version, verdict, box_pct, title_match, checked_at
			FROM artwork_text_check`,
		`DROP TABLE artwork_text_check`,
		`ALTER TABLE artwork_text_check_new RENAME TO artwork_text_check`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("artwork_text_check profile migration: %w", err)
		}
	}
	return tx.Commit()
}
