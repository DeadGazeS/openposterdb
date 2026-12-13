package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"openposterdb/internal/httpx"
	"openposterdb/internal/services"
)

func HandleListKeys(db *sql.DB, secretsKey []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			httpx.WriteError(w, 405, "Method not allowed")
			return
		}

		keys, err := services.ListAPIKeysCtx(r.Context(), db)
		if err != nil {
			slog.Error("list keys failed", "error", err)
			httpx.WriteError(w, 500, "Failed to list keys")
			return
		}

		type keyResp struct {
			ID        int64  `json:"id"`
			Name      string `json:"name"`
			KeyPrefix string `json:"key_prefix"`
			// Revealable: the raw key can be fetched with
			// POST /api/keys/{id}/reveal (rows that pre-date the
			// encrypted_key column can't). The list never carries plaintext.
			Revealable bool    `json:"revealable"`
			CreatedAt  string  `json:"created_at"`
			LastUsedAt *string `json:"last_used_at"`
		}

		result := make([]keyResp, len(keys))
		for i, k := range keys {
			row := keyResp{
				ID:         k.ID,
				Name:       k.Name,
				KeyPrefix:  k.KeyPrefix,
				CreatedAt:  k.CreatedAt,
				LastUsedAt: k.LastUsedAt,
			}
			row.Revealable = k.EncryptedKey != nil && *k.EncryptedKey != ""
			result[i] = row
		}

		httpx.WriteJSON(w, 200, result)
	}
}

func HandleCreateKey(db *sql.DB, secretsKey []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			httpx.WriteError(w, 405, "Method not allowed")
			return
		}

		var body struct {
			Name string `json:"name"`
		}
		if err := httpx.DecodeJSON(r, &body); err != nil {
			httpx.WriteError(w, 400, "invalid request body")
			return
		}
		if err := services.ValidateAPIKeyName(body.Name); err != nil {
			httpx.WriteError(w, 400, err.Error())
			return
		}

		raw, hash, prefix := services.GenerateAPIKey()
		encrypted, err := services.EncryptAPIKey(raw, secretsKey)
		if err != nil {
			slog.Error("create key: encrypting the key failed", "error", err)
			httpx.WriteError(w, 500, "Failed to encrypt key")
			return
		}

		// The key belongs to the admin creating it (it used to be hard-coded
		// to user 1). A session whose user was deleted can't create keys.
		user := GetAuthUser(r)
		if user == nil {
			httpx.WriteError(w, 401, "Unauthorized")
			return
		}
		createdBy, _, _, err := services.FindAdminUserByUsernameCtx(r.Context(), db, user.Username)
		if err != nil && err != sql.ErrNoRows {
			slog.Error("create key: looking up the admin user failed", "error", err)
			httpx.WriteError(w, 500, "Failed to create key")
			return
		}
		if err != nil || createdBy == 0 {
			httpx.WriteError(w, 401, "Unauthorized")
			return
		}
		id, err := services.CreateAPIKeyCtx(r.Context(), db, body.Name, hash, prefix, encrypted, createdBy)
		if err != nil {
			slog.Error("create key: insert failed", "error", err)
			httpx.WriteError(w, 500, "Failed to create key")
			return
		}

		httpx.WriteJSON(w, 201, map[string]any{
			"id":         id,
			"name":       body.Name,
			"key":        raw,
			"key_prefix": prefix,
		})
	}
}

func HandleDeleteKey(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			httpx.WriteError(w, 405, "Method not allowed")
			return
		}

		idStr := r.PathValue("id")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			httpx.WriteError(w, 400, "invalid id")
			return
		}

		if err := services.DeleteAPIKeyCtx(r.Context(), db, id); err != nil {
			slog.Error("delete key failed", "id", id, "error", err)
			httpx.WriteError(w, 500, "Failed to delete key")
			return
		}

		httpx.WriteJSON(w, 200, map[string]bool{"ok": true})
	}
}

// perKeySettingsResponse wraps the effective render settings with the
// fanart_available flag the shared settings form needs, matching the global
// settings GET response shape (admin.go HandleGetSettings).
type perKeySettingsResponse struct {
	services.RenderSettings
	FanartAvailable bool `json:"fanart_available"`
	TVDBAvailable   bool `json:"tvdb_available"`
	// TextCheck: the optional OCR service's status, shown next to "Prefer
	// textless posters" (as in the global settings). Admins only: an API key's
	// own settings leave it out.
	TextCheck *services.TextCheckStatus `json:"text_check,omitempty"`
}

func HandleGetKeySettings(db *sql.DB, fanartAvailable, tvdbAvailable bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			httpx.WriteError(w, 405, "Method not allowed")
			return
		}

		id, ok := existingKeyID(w, r, db)
		if !ok {
			return
		}

		settings := services.GetEffectiveRenderSettingsCtx(r.Context(), db, id, nil)
		status := services.ActiveTextChecker().Status(r.Context())
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(perKeySettingsResponse{settings, fanartAvailable, tvdbAvailable, &status})
	}
}

// existingKeyID reads the {id} path value and checks the key exists:
// 400 for a malformed id, 404 for an unknown key (the settings routes used to
// answer an unknown key with the global defaults, or create a row for it).
func existingKeyID(w http.ResponseWriter, r *http.Request, db *sql.DB) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, 400, "invalid id")
		return 0, false
	}
	exists, err := services.APIKeyExistsCachedCtx(r.Context(), db, id)
	if err != nil {
		slog.Error("api key lookup failed", "id", id, "error", err)
		httpx.WriteError(w, 500, "Internal server error")
		return 0, false
	}
	if !exists {
		httpx.WriteError(w, 404, "API key not found")
		return 0, false
	}
	return id, true
}

// validateKeySettingsEnums rejects unknown values in the enum fields the
// request sends (the stored row may predate a value's removal, so only sent
// fields are checked). validateAndNormalizeKeySettings would otherwise turn
// them into the default without telling the client.
func validateKeySettingsEnums(body *keySettingsUpdate) error {
	v := reflect.ValueOf(&body.Body).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		tag := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]
		if !body.present[tag] || t.Field(i).Type.Kind() != reflect.String {
			continue
		}
		if err := services.ValidateSettingEnum(tag, v.Field(i).String()); err != nil {
			return err
		}
	}
	// An order sent empty is refused, as on the global save ("none" switches
	// every source off); one left out keeps the stored order.
	if body.present["artwork_order"] && strings.TrimSpace(body.Body.ArtworkOrder) == "" {
		return services.ValidateArtworkOrder("")
	}
	return nil
}

// validateKeySettingsLayouts validates the five per-key layout fields. Each
// field is a JSON string (the DB stores layouts as text). ValidateLayout runs
// on the parsed ImageLayout, but UnmarshalLayout silently falls back to an
// empty layout on malformed JSON, so the raw string is checked with json.Valid
// first to reject garbage that would otherwise sail through validation and
// corrupt rendering.
func validateKeySettingsLayouts(s *services.APIKeySettings) error {
	fields := []struct {
		name string
		raw  string
	}{
		{"poster_layout", s.PosterLayout},
		{"logo_layout", s.LogoLayout},
		{"backdrop_layout", s.BackdropLayout},
		{"landscape_layout", s.LandscapeLayout},
		{"episode_layout", s.EpisodeLayout},
	}
	for _, f := range fields {
		if f.raw == "" {
			continue
		}
		if !json.Valid([]byte(f.raw)) {
			return fmt.Errorf("invalid %s: not valid JSON", f.name)
		}
		l := services.UnmarshalLayout(f.raw, nil)
		if err := services.ValidateLayout(&l); err != nil {
			return fmt.Errorf("invalid %s: %w", f.name, err)
		}
	}
	return nil
}

// keySettingsUpdate is a decoded per-key settings PUT body. Body holds the
// payload as APIKeySettings (layouts / colours normalised by its
// UnmarshalJSON); present records which top-level JSON keys the client
// actually sent, so mergeKeySettingsUpdate can keep the stored value for
// every omitted field — without a hand-maintained pointer field per setting.
type keySettingsUpdate struct {
	present map[string]bool
	Body    services.APIKeySettings
}

func (u *keySettingsUpdate) UnmarshalJSON(data []byte) error {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return err
	}
	u.present = make(map[string]bool, len(keys))
	for k := range keys {
		u.present[k] = true
	}
	// "colors" is the American spelling older clients send.
	if u.present["colors"] {
		u.present["colours"] = true
	}
	u.Body = services.APIKeySettings{}
	return json.Unmarshal(data, &u.Body)
}

// apiKeySettingsFromEffective maps the effective render settings (for a key
// with no stored row these are the globals-derived defaults) onto a per-key
// settings row. The JSON tags align between the two structs, and
// APIKeySettings' UnmarshalJSON normalises the layout objects to their stored
// JSON-string form.
func apiKeySettingsFromEffective(ctx context.Context, db *sql.DB, apiKeyID int64) (*services.APIKeySettings, error) {
	eff := services.GetEffectiveRenderSettingsCtx(ctx, db, apiKeyID, nil)
	data, err := json.Marshal(&eff)
	if err != nil {
		// Marshal+Unmarshal converts RenderSettings → APIKeySettings so the merge
		// step has zero-valued defaults for fields the client omitted. If either
		// step fails (e.g. an unmarshallable shape slipped into the effective
		// settings, or a regression in the custom UnmarshalJSON) we'd rather
		// persist only the client's payload than 500 the whole PUT and leave the
		// user locked out of saving. Log and return a zero-valued row so
		// mergeKeySettingsUpdate starts from empty defaults; the frontend's
		// Body still carries every field it sent and lands in merged.
		slog.Warn("apiKeySettingsFromEffective: marshal failed, falling back to empty defaults", "api_key_id", apiKeyID, "err", err)
		return &services.APIKeySettings{}, nil
	}
	var s services.APIKeySettings
	if err := json.Unmarshal(data, &s); err != nil {
		slog.Warn("apiKeySettingsFromEffective: convert failed, falling back to empty defaults", "api_key_id", apiKeyID, "err", err)
		return &services.APIKeySettings{}, nil
	}
	return &s, nil
}

// loadKeySettingsBase returns the stored settings row for a key, or the
// effective (globals-derived) defaults when no row exists yet, so omitted
// optional fields on a first save get meaningful values instead of zeroes.
func loadKeySettingsBase(ctx context.Context, db *sql.DB, apiKeyID int64) (*services.APIKeySettings, error) {
	base, err := services.GetAPIKeySettingsCtx(ctx, db, apiKeyID)
	if err != nil {
		// The DB row read failed (transient connection issue, schema drift, or a
		// row with corrupt stored values that failed to scan). Rather than 500
		// the PUT and lock the user out of saving, log and fall through to
		// apiKeySettingsFromEffective, which will also fall back to empty defaults
		// if its own conversion trips. The merge then layers the client's full
		// payload over whatever base comes back, so the user's intended values
		// still land in the row.
		slog.Warn("loadKeySettingsBase: row read failed, treating as no row", "api_key_id", apiKeyID, "err", err)
		return apiKeySettingsFromEffective(ctx, db, apiKeyID)
	}
	if base == nil {
		return apiKeySettingsFromEffective(ctx, db, apiKeyID)
	}
	return base, nil
}

// mergeKeySettingsUpdate overlays the client payload onto the stored (or
// effective-default) settings: every field the payload omits keeps the
// stored value, and every field it sends — including an explicit 0, false,
// or "" — is taken as-is. Driven by APIKeySettings' json tags, so a new
// per-key field gets preserve-on-omit automatically. Colors additionally
// keep the stored value when sent as null / "" (legacy clients).
func mergeKeySettingsUpdate(base *services.APIKeySettings, body *keySettingsUpdate) services.APIKeySettings {
	merged := body.Body
	mv := reflect.ValueOf(&merged).Elem()
	bv := reflect.ValueOf(base).Elem()
	for i := 0; i < mv.NumField(); i++ {
		tag := strings.Split(mv.Type().Field(i).Tag.Get("json"), ",")[0]
		if tag == "api_key_id" || body.present[tag] {
			continue
		}
		mv.Field(i).Set(bv.Field(i))
	}
	if merged.Colors == "" {
		merged.Colors = base.Colors
	}
	// A key without a stored row starts from a zero base; an omitted size takes
	// the default (an explicit out-of-range value is still rejected).
	if merged.TitleLogoSize == 0 && !body.present["title_logo_size"] {
		merged.TitleLogoSize = services.TitleLogoDefaultSize
	}
	// A client that still sends the old source fields (image_source, use_kitsu,
	// use_mal, anime_artwork) without the new list gets the list they stand for.
	// Only a changed value counts: a partial PUT that carries the stored
	// image_source along leaves the list alone.
	if !body.present["artwork_order"] {
		switch {
		case merged.UseKitsu != base.UseKitsu || merged.UseMAL != base.UseMAL || merged.AnimeArtwork != base.AnimeArtwork:
			merged.ArtworkOrder = services.LegacyArtworkOrder(merged.ImageSource, merged.UseKitsu, merged.UseMAL, merged.AnimeArtwork)
		case merged.ImageSource != base.ImageSource:
			render := services.RenderSettings{ArtworkOrder: base.EffectiveArtworkOrder()}
			merged.ArtworkOrder = services.ArtworkOrderWithImageSource(&render, merged.ImageSource)
		}
	}
	return merged
}

// validateAndNormalizeKeySettings validates the merged per-key settings like
// the global path does (lang, ratings order/exclude, limits, layouts) and
// normalises the enum fields via their parsers plus the global clamps so
// garbage input can't corrupt the stored row.
func validateAndNormalizeKeySettings(s *services.APIKeySettings) error {
	if err := services.ValidateLang(s.Lang); err != nil {
		return err
	}
	if err := services.ValidateRatingsOrder(s.RatingsOrder); err != nil {
		return err
	}
	if err := services.ValidateRatingsExclude(s.RatingsExclude); err != nil {
		return err
	}
	// A sent unknown value was already rejected (validateKeySettingsEnums);
	// a stored one that predates that normalises to "id" (match the ID) so
	// the column always holds one of the three known values.
	s.AnimeArtwork = string(services.ParseAnimeArtwork(s.AnimeArtwork))
	if strings.TrimSpace(s.ArtworkOrder) != "" {
		if err := services.ValidateArtworkOrder(s.ArtworkOrder); err != nil {
			return err
		}
	}
	s.ArtworkOrder = s.EffectiveArtworkOrder()
	s.TitleLogoPosition = services.ParseTitleLogoPosition(s.TitleLogoPosition)
	if s.TitleLogoSize < services.TitleLogoMinSize || s.TitleLogoSize > services.TitleLogoMaxSize {
		return fmt.Errorf("title_logo_size must be between %d and %d", services.TitleLogoMinSize, services.TitleLogoMaxSize)
	}
	for _, v := range []struct {
		name string
		val  int32
	}{
		{"ratings_limit", s.RatingsLimit},
		{"logo_ratings_limit", s.LogoRatingsLimit},
		{"backdrop_ratings_limit", s.BackdropRatingsLimit},
		{"landscape_ratings_limit", s.LandscapeRatingsLimit},
		{"episode_ratings_limit", s.EpisodeRatingsLimit},
	} {
		if err := services.ValidateRatingsLimit(v.val); err != nil {
			return fmt.Errorf("%s: %w", v.name, err)
		}
	}
	if err := validateKeySettingsLayouts(s); err != nil {
		return err
	}

	// Normalise enums (garbage falls back to a valid default) and clamp the
	// numeric ranges, mirroring the global settings path.
	s.PosterBadgeStyle = string(services.ParseBadgeStyle(s.PosterBadgeStyle))
	s.LogoBadgeStyle = string(services.ParseBadgeStyle(s.LogoBadgeStyle))
	s.BackdropBadgeStyle = string(services.ParseBadgeStyle(s.BackdropBadgeStyle))
	s.EpisodeBadgeStyle = string(services.ParseBadgeStyle(s.EpisodeBadgeStyle))
	s.PosterLabelStyle = string(services.ParseLabelStyle(s.PosterLabelStyle))
	s.LogoLabelStyle = string(services.ParseLabelStyle(s.LogoLabelStyle))
	s.BackdropLabelStyle = string(services.ParseLabelStyle(s.BackdropLabelStyle))
	s.EpisodeLabelStyle = string(services.ParseLabelStyle(s.EpisodeLabelStyle))
	s.PosterBadgeShape = string(services.ParseBadgeShape(s.PosterBadgeShape))
	s.LogoBadgeShape = string(services.ParseBadgeShape(s.LogoBadgeShape))
	s.BackdropBadgeShape = string(services.ParseBadgeShape(s.BackdropBadgeShape))
	s.EpisodeBadgeShape = string(services.ParseBadgeShape(s.EpisodeBadgeShape))
	// Per-axis badge width/height clamp (50-400), mirroring the global path.
	s.PosterBadgeWidth = int32(services.ClampScalePercent(s.PosterBadgeWidth))
	s.PosterBadgeHeight = int32(services.ClampScalePercent(s.PosterBadgeHeight))
	s.LogoBadgeWidth = int32(services.ClampScalePercent(s.LogoBadgeWidth))
	s.LogoBadgeHeight = int32(services.ClampScalePercent(s.LogoBadgeHeight))
	s.BackdropBadgeWidth = int32(services.ClampScalePercent(s.BackdropBadgeWidth))
	s.BackdropBadgeHeight = int32(services.ClampScalePercent(s.BackdropBadgeHeight))
	s.EpisodeBadgeWidth = int32(services.ClampScalePercent(s.EpisodeBadgeWidth))
	s.EpisodeBadgeHeight = int32(services.ClampScalePercent(s.EpisodeBadgeHeight))
	s.PosterBadgeDirection = string(services.ParseBadgeDirection(s.PosterBadgeDirection))
	s.BackdropBadgeDirection = string(services.ParseBadgeDirection(s.BackdropBadgeDirection))
	s.EpisodeBadgeDirection = string(services.ParseBadgeDirection(s.EpisodeBadgeDirection))
	s.PosterBadgeAlpha = int32(services.ClampBadgeAlpha(s.PosterBadgeAlpha))
	s.LogoBadgeAlpha = int32(services.ClampBadgeAlpha(s.LogoBadgeAlpha))
	s.BackdropBadgeAlpha = int32(services.ClampBadgeAlpha(s.BackdropBadgeAlpha))
	s.EpisodeBadgeAlpha = int32(services.ClampBadgeAlpha(s.EpisodeBadgeAlpha))
	s.PosterTextSize = int32(services.ClampScalePercent(s.PosterTextSize))
	s.LogoTextSize = int32(services.ClampScalePercent(s.LogoTextSize))
	s.BackdropTextSize = int32(services.ClampScalePercent(s.BackdropTextSize))
	s.EpisodeTextSize = int32(services.ClampScalePercent(s.EpisodeTextSize))
	s.PosterBadgeSize = int32(services.ClampScalePercent(s.PosterBadgeSize))
	s.LogoBadgeSize = int32(services.ClampScalePercent(s.LogoBadgeSize))
	s.BackdropBadgeSize = int32(services.ClampScalePercent(s.BackdropBadgeSize))
	s.EpisodeBadgeSize = int32(services.ClampScalePercent(s.EpisodeBadgeSize))
	s.PosterLogoSize = int32(services.ClampScalePercent(s.PosterLogoSize))
	s.LogoLogoSize = int32(services.ClampScalePercent(s.LogoLogoSize))
	s.BackdropLogoSize = int32(services.ClampScalePercent(s.BackdropLogoSize))
	s.EpisodeLogoSize = int32(services.ClampScalePercent(s.EpisodeLogoSize))
	s.BackdropEdgeInsetX = services.ClampEdgeInset(s.BackdropEdgeInsetX)
	s.BackdropEdgeInsetY = services.ClampEdgeInset(s.BackdropEdgeInsetY)
	// Landscape: the same normalisation and clamps as backdrop.
	s.LandscapeBadgeStyle = string(services.ParseBadgeStyle(s.LandscapeBadgeStyle))
	s.LandscapeLabelStyle = string(services.ParseLabelStyle(s.LandscapeLabelStyle))
	s.LandscapeBadgeShape = string(services.ParseBadgeShape(s.LandscapeBadgeShape))
	s.LandscapeBadgeWidth = int32(services.ClampScalePercent(s.LandscapeBadgeWidth))
	s.LandscapeBadgeHeight = int32(services.ClampScalePercent(s.LandscapeBadgeHeight))
	s.LandscapeBadgeDirection = string(services.ParseBadgeDirection(s.LandscapeBadgeDirection))
	s.LandscapeBadgeAlpha = int32(services.ClampBadgeAlpha(s.LandscapeBadgeAlpha))
	s.LandscapeTextSize = int32(services.ClampScalePercent(s.LandscapeTextSize))
	s.LandscapeBadgeSize = int32(services.ClampScalePercent(s.LandscapeBadgeSize))
	s.LandscapeLogoSize = int32(services.ClampScalePercent(s.LandscapeLogoSize))
	s.LandscapeEdgeInsetX = services.ClampEdgeInset(s.LandscapeEdgeInsetX)
	s.LandscapeEdgeInsetY = services.ClampEdgeInset(s.LandscapeEdgeInsetY)

	// Validate and normalise per-source colours, mirroring the global path
	// (admin.go): reject unknown sources / invalid hex, strip default-valued
	// entries so only real overrides are stored.
	if s.Colors != "" {
		var colors map[string]services.SourceColorSet
		if err := json.Unmarshal([]byte(s.Colors), &colors); err != nil {
			return fmt.Errorf("invalid colours: not valid JSON")
		}
		if err := services.ValidateSourceColors(colors); err != nil {
			return err
		}
		normalized := services.NormalizeSourceColors(colors)
		out, err := json.Marshal(normalized)
		if err != nil {
			return fmt.Errorf("invalid colours: %w", err)
		}
		s.Colors = string(out)
	}
	return nil
}

// HandleUpdateKeySettings saves a key's settings (admin). A source the
// server has no key for is dropped from the artwork order.
func HandleUpdateKeySettings(db *sql.DB, fanartAvailable, tvdbAvailable bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			httpx.WriteError(w, 405, "Method not allowed")
			return
		}

		id, ok := existingKeyID(w, r, db)
		if !ok {
			return
		}

		var body keySettingsUpdate
		if err := httpx.DecodeJSON(r, &body); err != nil {
			httpx.WriteError(w, 400, "invalid JSON")
			return
		}
		if err := validateKeySettingsEnums(&body); err != nil {
			httpx.WriteError(w, 400, err.Error())
			return
		}
		base, err := loadKeySettingsBase(r.Context(), db, id)
		if err != nil {
			slog.Error("HandleUpdateKeySettings: loading settings failed", "api_key_id", id, "error", err)
			httpx.WriteError(w, 500, "Failed to load settings")
			return
		}
		merged := mergeKeySettingsUpdate(base, &body)
		merged.APIKeyID = id
		if err := validateAndNormalizeKeySettings(&merged); err != nil {
			httpx.WriteError(w, 400, err.Error())
			return
		}
		merged.ArtworkOrder = services.WithoutUnavailableArtwork(merged.ArtworkOrder, fanartAvailable, tvdbAvailable)
		if err := services.UpsertAPIKeySettingsCtx(r.Context(), db, &merged); err != nil {
			// The DB error stays in the log.
			slog.Error("HandleUpdateKeySettings: upsert failed", "api_key_id", id, "err", err)
			httpx.WriteError(w, 500, "Failed to update settings")
			return
		}

		httpx.WriteJSON(w, 200, map[string]bool{"ok": true})
	}
}

func HandleResetKeySettings(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			httpx.WriteError(w, 405, "Method not allowed")
			return
		}

		id, ok := existingKeyID(w, r, db)
		if !ok {
			return
		}

		if err := services.DeleteAPIKeySettingsCtx(r.Context(), db, id); err != nil {
			slog.Error("HandleResetKeySettings: delete failed", "api_key_id", id, "error", err)
			httpx.WriteError(w, 500, "Failed to reset settings")
			return
		}

		httpx.WriteJSON(w, 200, map[string]bool{"ok": true})
	}
}

// HandleSelfKeyInfo returns the logged-in API key's name, prefix, and — when
// the row has an encrypted_key — the raw key itself, so the self-service
// "Connect a media server" panel can fill in real URLs. The caller already
// proved possession of this exact key at /api/auth/key-login.
func HandleSelfKeyInfo(db *sql.DB, secretsKey []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			httpx.WriteError(w, 405, "Method not allowed")
			return
		}

		apiUser := GetAPIKeyUser(r)
		if apiUser == nil {
			httpx.WriteError(w, 401, "Unauthorized")
			return
		}

		k, err := services.FindAPIKeyByIDCtx(r.Context(), db, apiUser.KeyID)
		if err != nil || k == nil {
			httpx.WriteError(w, 404, "Not found")
			return
		}

		resp := map[string]any{
			"name":       k.Name,
			"key_prefix": k.KeyPrefix,
		}
		if k.EncryptedKey != nil && *k.EncryptedKey != "" {
			raw, decErr := services.DecryptAPIKey(*k.EncryptedKey, secretsKey)
			if decErr != nil {
				slog.Error("failed to decrypt api key for self info response", "id", k.ID, "error", decErr)
			} else {
				resp["key"] = raw
			}
		}
		httpx.WriteJSON(w, 200, resp)
	}
}

func HandleSelfSettings(db *sql.DB, fanartAvailable, tvdbAvailable bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			httpx.WriteError(w, 405, "Method not allowed")
			return
		}

		apiUser := GetAPIKeyUser(r)
		if apiUser == nil {
			httpx.WriteError(w, 401, "Unauthorized")
			return
		}

		settings := services.GetEffectiveRenderSettingsCtx(r.Context(), db, apiUser.KeyID, nil)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(perKeySettingsResponse{settings, fanartAvailable, tvdbAvailable, nil})
	}
}

func HandleUpdateSelfSettings(db *sql.DB, fanartAvailable, tvdbAvailable bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			httpx.WriteError(w, 405, "Method not allowed")
			return
		}

		apiUser := GetAPIKeyUser(r)
		if apiUser == nil {
			httpx.WriteError(w, 401, "Unauthorized")
			return
		}

		var body keySettingsUpdate
		if err := httpx.DecodeJSON(r, &body); err != nil {
			httpx.WriteError(w, 400, "invalid JSON")
			return
		}
		if err := validateKeySettingsEnums(&body); err != nil {
			httpx.WriteError(w, 400, err.Error())
			return
		}
		base, err := loadKeySettingsBase(r.Context(), db, apiUser.KeyID)
		if err != nil {
			slog.Error("HandleUpdateSelfSettings: loading settings failed", "api_key_id", apiUser.KeyID, "error", err)
			httpx.WriteError(w, 500, "Failed to load settings")
			return
		}
		merged := mergeKeySettingsUpdate(base, &body)
		merged.APIKeyID = apiUser.KeyID
		if err := validateAndNormalizeKeySettings(&merged); err != nil {
			httpx.WriteError(w, 400, err.Error())
			return
		}
		merged.ArtworkOrder = services.WithoutUnavailableArtwork(merged.ArtworkOrder, fanartAvailable, tvdbAvailable)
		if err := services.UpsertAPIKeySettingsCtx(r.Context(), db, &merged); err != nil {
			// The DB error stays in the log (this route is reachable with
			// just an API key).
			slog.Error("HandleUpdateSelfSettings: upsert failed", "api_key_id", apiUser.KeyID, "err", err)
			httpx.WriteError(w, 500, "Failed to update settings")
			return
		}

		httpx.WriteJSON(w, 200, map[string]bool{"ok": true})
	}
}

func HandleResetSelfSettings(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			httpx.WriteError(w, 405, "Method not allowed")
			return
		}

		apiUser := GetAPIKeyUser(r)
		if apiUser == nil {
			httpx.WriteError(w, 401, "Unauthorized")
			return
		}

		if err := services.DeleteAPIKeySettingsCtx(r.Context(), db, apiUser.KeyID); err != nil {
			slog.Error("HandleResetSelfSettings: delete failed", "api_key_id", apiUser.KeyID, "error", err)
			httpx.WriteError(w, 500, "Failed to reset settings")
			return
		}

		httpx.WriteJSON(w, 200, map[string]bool{"ok": true})
	}
}

// HandleRevealKey returns one API key's raw value (admin "reveal"/"copy"),
// decrypted from api_keys.encrypted_key. The key list never includes it.
func HandleRevealKey(db *sql.DB, secretsKey []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			httpx.WriteError(w, 405, "Method not allowed")
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			httpx.WriteError(w, 400, "invalid id")
			return
		}
		k, err := services.FindAPIKeyByIDCtx(r.Context(), db, id)
		if err != nil {
			slog.Error("reveal key: lookup failed", "id", id, "error", err)
			httpx.WriteError(w, 500, "Failed to load key")
			return
		}
		if k == nil || k.EncryptedKey == nil || *k.EncryptedKey == "" {
			httpx.WriteError(w, 404, "key not available")
			return
		}
		raw, err := services.DecryptAPIKey(*k.EncryptedKey, secretsKey)
		if err != nil {
			slog.Error("failed to decrypt api key for reveal", "id", id, "error", err)
			httpx.WriteError(w, 500, "Failed to decrypt key")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, 200, map[string]string{"key": raw})
	}
}
