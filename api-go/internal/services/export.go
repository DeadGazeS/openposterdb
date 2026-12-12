package services

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"strings"
	"time"

	"golang.org/x/crypto/pbkdf2"
)

// ExportPayload is the JSON structure used for settings backup/restore. The
// `settings` map holds every global_settings row except the encrypted service
// keys, which are exported (decrypted) separately under `service_keys` when the
// user opts in. API keys carry their encrypted_key (the v2 envelope that the
// admin Reveal flow decrypts), key_prefix, and key_hash so a round-trip onto
// an instance with the same SECRETS_KEY preserves the exact raw key value
// (Reveal works) and onto any instance with the same hash preserves auth
// (SHA-256 is one-way; the hash alone is enough for /api/key/me to validate).
// If neither encrypted_key nor key_hash is present (legacy export, or a target
// with a different SECRETS_KEY and no hash carried), the importer regenerates
// the key with a fresh raw value the way it always has.
//
// Version is the export-format version: bump whenever the per-key settings
// shape changes in a way that would lose data on import. The import path uses
// MinExportVersion to detect pre-fix exports (e.g. v1 didn't carry badge_size
// /badge_alpha — the 2026-08-14 outage class — so v1 imports merge with the
// existing row instead of zero-filling).
type ExportPayload struct {
	Kind        string            `json:"kind"`
	Version     int               `json:"version"`
	ExportedAt  string            `json:"exported_at"`
	Settings    map[string]string `json:"settings"`
	ServiceKeys map[string]string `json:"service_keys,omitempty"`
	APIKeys     []ExportedAPIKey  `json:"api_keys,omitempty"`
}

// MinExportVersion is the lowest export-format version the current import path
// can read without losing data. Exports with Version < MinExportVersion trigger
// a non-zero overlay merge (preserve existing settings on any field absent
// from the export) instead of a zero-fill upsert.
const MinExportVersion = 2

// EncryptedExport wraps an ExportPayload with a passphrase-derived AES-256-GCM
// seal when the user opts in. The on-disk file carries `kind =
// "openposterdb/settings-encrypted"` so the import endpoint can route it
// through DecryptPayload instead of treating it as plain JSON.
type EncryptedExport struct {
	Kind          string `json:"kind"`
	Version       int    `json:"version"`
	KDF           string `json:"kdf"`
	KDFIterations int    `json:"kdf_iterations"`
	Salt          string `json:"salt"`
	Ciphertext    string `json:"ciphertext"`
}

// pbkdf2Iterations is the iteration count for the passphrase-derived KEK.
// 600k is the OWASP 2023 recommendation for PBKDF2-HMAC-SHA256.
const pbkdf2Iterations = 600_000

// maxPBKDF2Iterations bounds the count an imported file may ask for (it is
// attacker-controlled input); 10x today's value leaves room to raise it.
const maxPBKDF2Iterations = 10 * pbkdf2Iterations

// EncryptPayload seals an ExportPayload with a passphrase-derived AES-256-GCM
// key. The passphrase is required to decrypt on import; the file itself carries
// only the salt + ciphertext, so leaking the file without the passphrase is
// inert. PBKDF2-HMAC-SHA256 with 600k iterations is the 2023 OWASP floor.
func EncryptPayload(payload *ExportPayload, passphrase string) (*EncryptedExport, error) {
	if passphrase == "" {
		return nil, errors.New("passphrase must not be empty")
	}
	plain, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key := pbkdf2.Key([]byte(passphrase), salt, pbkdf2Iterations, 32, sha256.New)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nonce, nonce, plain, nil)
	return &EncryptedExport{
		Kind:          "openposterdb/settings-encrypted",
		Version:       1,
		KDF:           "pbkdf2-sha256",
		KDFIterations: pbkdf2Iterations,
		Salt:          base64.StdEncoding.EncodeToString(salt),
		Ciphertext:    base64.StdEncoding.EncodeToString(ct),
	}, nil
}

// DecryptPayload is the inverse of EncryptPayload. Returns an error on a wrong
// passphrase (GCM auth failure) so the import endpoint can surface a clear
// message instead of a generic JSON parse error.
func DecryptPayload(enc *EncryptedExport, passphrase string) (*ExportPayload, error) {
	if enc == nil {
		return nil, errors.New("nil encrypted payload")
	}
	if passphrase == "" {
		return nil, errors.New("passphrase required for encrypted export")
	}
	salt, err := base64.StdEncoding.DecodeString(enc.Salt)
	if err != nil {
		return nil, fmt.Errorf("salt base64: %w", err)
	}
	ct, err := base64.StdEncoding.DecodeString(enc.Ciphertext)
	if err != nil {
		return nil, fmt.Errorf("ciphertext base64: %w", err)
	}
	iter := enc.KDFIterations
	if iter <= 0 {
		iter = pbkdf2Iterations
	}
	if iter > maxPBKDF2Iterations {
		return nil, fmt.Errorf("kdf_iterations %d exceeds the maximum of %d", iter, maxPBKDF2Iterations)
	}
	key := pbkdf2.Key([]byte(passphrase), salt, iter, 32, sha256.New)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(ct) < nonceSize {
		return nil, errors.New("ciphertext too short")
	}
	nonce, sealed := ct[:nonceSize], ct[nonceSize:]
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return nil, errors.New("decryption failed — wrong passphrase or corrupted file")
	}
	var payload ExportPayload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return nil, fmt.Errorf("decrypted payload is not valid JSON: %w", err)
	}
	return &payload, nil
}

// ExportedAPIKey is one API key's importable metadata + per-key settings.
// EncryptedKey (the v2 envelope form of the raw key, decryptable via
// DecryptAPIKey when the target's SECRETS_KEY matches the source's), KeyHash
// (SHA-256 of the raw key — enough for /api/key/me to authenticate even on
// a target with a different SECRETS_KEY), and KeyPrefix (the 8-char display
// prefix shown in the admin UI) are all carried so a round-trip onto an
// instance with the same SECRETS_KEY restores the exact raw value (Reveal
// works) and onto any instance preserves auth (the hash is one-way).
type ExportedAPIKey struct {
	Name         string          `json:"name"`
	Settings     *APIKeySettings `json:"settings,omitempty"`
	EncryptedKey *string         `json:"encrypted_key,omitempty"`
	KeyHash      *string         `json:"key_hash,omitempty"`
	KeyPrefix    *string         `json:"key_prefix,omitempty"`
}

// RegeneratedKey reports a freshly-created API key value so the admin can
// distribute it (existing key values cannot be recovered from their hash).
type RegeneratedKey struct {
	Name      string `json:"name"`
	Key       string `json:"key"`
	KeyPrefix string `json:"key_prefix"`
}

// ImportResult summarises what ApplyImportPayload restored.
type ImportResult struct {
	RestoredSettings int              `json:"restored_settings"`
	RestoredKeys     int              `json:"restored_keys"`
	RegeneratedKeys  []RegeneratedKey `json:"regenerated_keys"`
	// Committed reports whether settings and API keys were written (a later
	// service-key failure then still returns them).
	Committed bool `json:"committed"`
}

// GenerateAPIKey creates a new random API key and returns its raw value, hash,
// and 8-char prefix. The raw value is only returned once (at creation).
func GenerateAPIKey() (raw, hash, prefix string) {
	b := make([]byte, 32)
	rand.Read(b)
	raw = hex.EncodeToString(b)
	h := sha256.Sum256([]byte(raw))
	hash = hex.EncodeToString(h[:])
	prefix = raw[:8]
	return
}

// HashAPIKey returns the SHA-256 hex hash used to store API keys.
func HashAPIKey(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

// BuildExportPayloadCtx collects the current settings into an export payload.
// Service keys are decrypted and included only when includeServiceKeys is set;
// API keys (name + per-key settings) only when includeAPIKeys is set.
func BuildExportPayloadCtx(ctx context.Context, db *sql.DB, keys *ServiceKeyManager, includeServiceKeys, includeAPIKeys bool) (*ExportPayload, error) {
	globals, err := GetGlobalSettingsCtx(ctx, db)
	if err != nil {
		return nil, err
	}
	settings := make(map[string]string, len(globals))
	for k, v := range globals {
		if strings.HasPrefix(k, "service_key_") {
			continue
		}
		settings[k] = v
	}
	p := &ExportPayload{
		Kind:       "openposterdb/settings",
		Version:    MinExportVersion,
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Settings:   settings,
	}
	if includeServiceKeys && keys != nil {
		p.ServiceKeys = keys.PlaintextKeys()
	}
	if includeAPIKeys {
		apiKeys, err := ListAPIKeysCtx(ctx, db)
		if err != nil {
			return nil, err
		}
		for _, k := range apiKeys {
			ek := ExportedAPIKey{Name: k.Name}
			if s, err := GetAPIKeySettingsCtx(ctx, db, k.ID); err == nil && s != nil {
				ek.Settings = s
			}
			if k.EncryptedKey != nil && *k.EncryptedKey != "" {
				v := *k.EncryptedKey
				ek.EncryptedKey = &v
			}
			if k.KeyHash != "" {
				v := k.KeyHash
				ek.KeyHash = &v
			}
			if k.KeyPrefix != "" {
				v := k.KeyPrefix
				ek.KeyPrefix = &v
			}
			p.APIKeys = append(p.APIKeys, ek)
		}
	}
	return p, nil
}

// BuildExportPayload collects the current settings into an export payload.
// Service keys are decrypted and included only when includeServiceKeys is set;
// API keys (name + per-key settings) only when includeAPIKeys is set.
func BuildExportPayload(db *sql.DB, keys *ServiceKeyManager, includeServiceKeys, includeAPIKeys bool) (*ExportPayload, error) {
	return BuildExportPayloadCtx(context.Background(), db, keys, includeServiceKeys, includeAPIKeys)
}

// importArtworkAvailable tells whether Fanart.tv and TheTVDB have a key once
// the import is applied: the backup's own (an empty one clears the stored
// key), else the server's. An import is a settings save, so a source without
// a key is dropped from the imported artwork orders, as on every other save.
// Without a key manager nothing can be judged and nothing is dropped.
func importArtworkAvailable(keys *ServiceKeyManager, p *ExportPayload) (fanart, tvdb bool) {
	if keys == nil {
		return true, true
	}
	fanart, tvdb = len(keys.FanartKeys()) > 0, keys.TVDBKey() != ""
	if v, ok := p.ServiceKeys["fanart"]; ok && !keys.EnvLocked("fanart") {
		fanart = strings.TrimSpace(v) != ""
	}
	if v, ok := p.ServiceKeys["tvdb"]; ok && !keys.EnvLocked("tvdb") {
		tvdb = strings.TrimSpace(v) != ""
	}
	return fanart, tvdb
}

// ApplyImportPayloadCtx restores a settings export. Global settings are upserted
// (service_key_* rows are ignored — they're handled below), service keys are
// re-encrypted and stored for non-env-locked services, and each exported API
// key is matched by name (updating its settings) or recreated with a fresh key
// value. Returns a summary including any regenerated key values.
func ApplyImportPayloadCtx(ctx context.Context, db *sql.DB, keys *ServiceKeyManager, p *ExportPayload) (ImportResult, error) {
	var result ImportResult
	if p == nil {
		return result, nil
	}

	// Global settings and API keys are written in one transaction: a failure
	// part-way (e.g. a carried-over key_hash hitting the UNIQUE constraint)
	// used to leave a half-applied import — and drop keys already
	// regenerated, whose raw values exist only in the result. Service keys
	// go through the ServiceKeyManager (own writes + reload) after commit.
	defer bumpSettingsGen(db) // invalidate the settings cache (settingscache.go)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ImportResult{}, err
	}
	defer tx.Rollback()

	fanartOK, tvdbOK := importArtworkAvailable(keys, p)

	if len(p.Settings) > 0 {
		batch := make(map[string]string, len(p.Settings))
		for k, v := range p.Settings {
			if strings.HasPrefix(k, "service_key_") {
				continue
			}
			batch[k] = v
		}
		// A backup from before the artwork source list carries only the old
		// fields; a stored artwork_order would win over them, so it is cleared
		// and the order derived from the backup (ParseGlobalRenderSettings).
		if _, ok := batch["artwork_order"]; !ok && hasLegacyArtworkGlobals(batch) {
			batch["artwork_order"] = ""
		}
		if v, ok := batch["artwork_order"]; ok && v != "" && ValidateArtworkOrder(v) != nil {
			slog.Warn("ApplyImportPayloadCtx: invalid artwork_order in backup ignored", "artwork_order", v)
			batch["artwork_order"] = ""
		}
		if v := batch["artwork_order"]; v != "" {
			batch["artwork_order"] = WithoutUnavailableArtwork(v, fanartOK, tvdbOK)
		}
		restored := len(batch)
		// A backup from before landscape: landscape takes its backdrop
		// values, not the settings this instance had.
		maps.Copy(batch, LandscapeGlobalsFromBackdrop(batch))
		if err := setGlobalSettings(ctx, tx, batch); err != nil {
			return ImportResult{}, err
		}
		result.RestoredSettings = restored
	}

	for _, ek := range p.APIKeys {
		existing, err := findAPIKeyByName(ctx, tx, ek.Name)
		if err != nil {
			return ImportResult{}, err
		}
		var id int64
		if existing != nil {
			id = existing.ID
		} else {
			// New key. Three recovery paths in priority order:
			//   1. encrypted_key decrypts with the target's SECRETS_KEY →
			//      full round-trip (raw recovered, hash + prefix recomputed,
			//      encrypted_key re-sealed under target's key so Reveal works).
			//   2. encrypted_key present but SECRETS_KEY differs → carry
			//      hash + prefix verbatim so /api/key/me keeps authenticating,
			//      and the encrypted ciphertext as-is (Reveal will fail under
			//      the new SECRETS_KEY, but auth via hash still works since
			//      SHA-256 is one-way and the hash isn't SECRETS_KEY-bound).
			//   3. Nothing carries over → regenerate fresh raw + hash + prefix
			//      and surface the new key in RegeneratedKeys so the admin can
			//      copy it (today's behaviour for legacy exports).
			var raw, hash, prefix, encrypted string
			recovered := false
			if ek.EncryptedKey != nil && *ek.EncryptedKey != "" && keys != nil && keys.SecretsKey != nil {
				if decrypted, decErr := DecryptAPIKey(*ek.EncryptedKey, keys.SecretsKey); decErr == nil && len(decrypted) >= 8 {
					raw = decrypted
					h := sha256.Sum256([]byte(raw))
					hash = hex.EncodeToString(h[:])
					prefix = raw[:8]
					if enc, encErr := EncryptAPIKey(raw, keys.SecretsKey); encErr == nil {
						encrypted = enc
					} else {
						slog.Error("failed to re-encrypt recovered api key under target SECRETS_KEY", "name", ek.Name, "error", encErr)
					}
					recovered = true
				} else {
					slog.Warn("import: encrypted_key did not decrypt under target SECRETS_KEY, falling back to hash carry-over",
						"name", ek.Name)
				}
			}
			if !recovered {
				if ek.KeyHash != nil && *ek.KeyHash != "" {
					hash = *ek.KeyHash
				}
				if ek.KeyPrefix != nil && *ek.KeyPrefix != "" {
					prefix = *ek.KeyPrefix
				}
				if ek.EncryptedKey != nil && *ek.EncryptedKey != "" {
					encrypted = *ek.EncryptedKey
				}
				if hash == "" || prefix == "" {
					raw, hash, prefix = GenerateAPIKey()
					encrypted = ""
					if keys != nil && keys.SecretsKey != nil {
						enc, encErr := EncryptAPIKey(raw, keys.SecretsKey)
						if encErr != nil {
							slog.Error("failed to encrypt regenerated api key", "name", ek.Name, "error", encErr)
						} else {
							encrypted = enc
						}
					}
					result.RegeneratedKeys = append(result.RegeneratedKeys, RegeneratedKey{Name: ek.Name, Key: raw, KeyPrefix: prefix})
				}
			}
			newID, err := createAPIKey(ctx, tx, ek.Name, hash, prefix, encrypted, 1)
			if err != nil {
				return ImportResult{}, fmt.Errorf("import api key %q: %w", ek.Name, err)
			}
			id = newID
		}
		if ek.Settings != nil {
			ek.Settings.APIKeyID = id
			// Backups from before the title logo carry no size: the default,
			// not the 40 % minimum that 0 would clamp to.
			if ek.Settings.TitleLogoSize == 0 {
				ek.Settings.TitleLogoSize = TitleLogoDefaultSize
			}
			// Backups from before landscape carry no landscape values: the
			// backup's backdrop values, not zeroes.
			if ek.Settings.LandscapeUnset() {
				ek.Settings.CopyBackdropToLandscape()
			}
			// #10.4: a pre-fix (Version < MinExportVersion) export was produced
			// before badge_size / badge_alpha / edge_inset columns existed in
			// api_key_settings; zero-filling the upsert with those fields at 0
			// would silently clobber the user's stored values (the
			// 2026-08-14 outage class). Merge onto the existing row instead:
			// only fields the import carries a non-zero/non-empty value for
			// are overlaid; everything else preserves the stored value.
			if p.Version < MinExportVersion {
				if existingSettings, gerr := getAPIKeySettings(ctx, tx, id); gerr == nil && existingSettings != nil {
					slog.Warn("ApplyImportPayloadCtx: pre-fix export version detected, merging per-key settings onto existing row to avoid zero-fill",
						"api_key_id", id, "name", ek.Name, "export_version", p.Version, "min_version", MinExportVersion)
					ek.Settings = overlayAPIKeySettingsNonZero(existingSettings, ek.Settings)
				}
			}
			if ek.Settings.ArtworkOrder != "" && ValidateArtworkOrder(ek.Settings.ArtworkOrder) == nil {
				ek.Settings.ArtworkOrder = WithoutUnavailableArtwork(ek.Settings.ArtworkOrder, fanartOK, tvdbOK)
			}
			if err := upsertAPIKeySettings(ctx, tx, ek.Settings); err != nil {
				return ImportResult{}, fmt.Errorf("import settings for api key %q: %w", ek.Name, err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return ImportResult{}, err
	}
	result.Committed = true

	if len(p.ServiceKeys) > 0 && keys != nil {
		update := &ServiceKeysUpdate{}
		if v, ok := p.ServiceKeys["tmdb"]; ok {
			update.TMDB = &v
		}
		if v, ok := p.ServiceKeys["mdblist"]; ok {
			update.MDBList = &v
		}
		if v, ok := p.ServiceKeys["omdb"]; ok {
			update.OMDB = &v
		}
		if v, ok := p.ServiceKeys["fanart"]; ok {
			update.Fanart = &v
		}
		if v, ok := p.ServiceKeys["trakt"]; ok {
			update.Trakt = &v
		}
		if v, ok := p.ServiceKeys["tvdb"]; ok {
			update.TVDB = &v
		}
		if err := keys.UpdateKeys(update); err != nil {
			// Settings and API keys are committed; report the service-key
			// failure together with what was applied.
			return result, fmt.Errorf("settings imported, but service keys failed: %w", err)
		}
		// Reload from DB so the in-memory cache mirrors everything that's
		// persisted, not just the keys in this payload. Without this,
		// newly-imported keys were visible in the admin UI (which reads
		// the DB directly) but the rating-fetch hot path kept serving
		// the stale empty set from the cache until container restart.
		keys.Reload()
		result.RestoredKeys = len(p.ServiceKeys)
	}

	return result, nil
}

// overlayAPIKeySettingsNonZero overlays `over` onto `base`, treating zero /
// empty / false in `over` as "preserve the base value" rather than "set to
// zero". Used by ApplyImportPayloadCtx for pre-fix (#10.4) imports where the
// export doesn't carry every schema column (notably badge_size, badge_alpha,
// edge_inset — the 2026-08-14 outage class) so the user doesn't lose stored
// values on a round-trip. Strings use `""` as the absent sentinel; enums that
// intentionally have an empty-string meaning (none in this struct) would
// collide, so the helper is opt-in only on the old-version import path.
func overlayAPIKeySettingsNonZero(base, over *APIKeySettings) *APIKeySettings {
	if base == nil {
		return over
	}
	if over == nil {
		return base
	}
	// Every field (reflection, so new per-key fields are covered without an
	// edit here): a non-zero value in `over` wins, zero keeps `base`.
	merged := *base
	mv, ov := reflect.ValueOf(&merged).Elem(), reflect.ValueOf(over).Elem()
	for i := 0; i < mv.NumField(); i++ {
		if apiKeySettingsColumns[i] == "api_key_id" { // the row identity stays base's
			continue
		}
		if !ov.Field(i).IsZero() {
			mv.Field(i).Set(ov.Field(i))
		}
	}
	return &merged
}

// ApplyImportPayload restores a settings export. Global settings are upserted
// (service_key_* rows are ignored — they're handled below), service keys are
// re-encrypted and stored for non-env-locked services, and each exported API
// key is matched by name (updating its settings) or recreated with a fresh key
// value. Returns a summary including any regenerated key values.
func ApplyImportPayload(db *sql.DB, keys *ServiceKeyManager, p *ExportPayload) (ImportResult, error) {
	return ApplyImportPayloadCtx(context.Background(), db, keys, p)
}
