package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
)

type APIKeySettings struct {
	APIKeyID               int64  `json:"api_key_id"`
	ImageSource            string `json:"image_source"`
	Lang                   string `json:"lang"`
	Textless               bool   `json:"textless"`
	RatingsLimit           int32  `json:"ratings_limit"`
	RatingsOrder           string `json:"ratings_order"`
	RatingsExclude         string `json:"ratings_exclude"`
	PosterLayout           string `json:"poster_layout"`
	LogoRatingsLimit       int32  `json:"logo_ratings_limit"`
	BackdropRatingsLimit   int32  `json:"backdrop_ratings_limit"`
	PosterBadgeStyle       string `json:"poster_badge_style"`
	LogoBadgeStyle         string `json:"logo_badge_style"`
	BackdropBadgeStyle     string `json:"backdrop_badge_style"`
	PosterLabelStyle       string `json:"poster_label_style"`
	LogoLabelStyle         string `json:"logo_label_style"`
	BackdropLabelStyle     string `json:"backdrop_label_style"`
	PosterBadgeDirection   string `json:"poster_badge_direction"`
	PosterFit              string `json:"poster_fit"`
	PosterTextSize         int32  `json:"poster_text_size"`
	LogoTextSize           int32  `json:"logo_text_size"`
	BackdropTextSize       int32  `json:"backdrop_text_size"`
	PosterBadgeSize        int32  `json:"poster_badge_size"`
	LogoBadgeSize          int32  `json:"logo_badge_size"`
	BackdropBadgeSize      int32  `json:"backdrop_badge_size"`
	PosterBadgeWidth       int32  `json:"poster_badge_width"`
	PosterBadgeHeight      int32  `json:"poster_badge_height"`
	LogoBadgeWidth         int32  `json:"logo_badge_width"`
	LogoBadgeHeight        int32  `json:"logo_badge_height"`
	BackdropBadgeWidth     int32  `json:"backdrop_badge_width"`
	BackdropBadgeHeight    int32  `json:"backdrop_badge_height"`
	EpisodeBadgeWidth      int32  `json:"episode_badge_width"`
	EpisodeBadgeHeight     int32  `json:"episode_badge_height"`
	PosterLogoSize         int32  `json:"poster_logo_size"`
	LogoLogoSize           int32  `json:"logo_logo_size"`
	BackdropLogoSize       int32  `json:"backdrop_logo_size"`
	LogoLayout             string `json:"logo_layout"`
	BackdropLayout         string `json:"backdrop_layout"`
	BackdropBadgeDirection string `json:"backdrop_badge_direction"`
	EpisodeRatingsLimit    int32  `json:"episode_ratings_limit"`
	EpisodeBadgeStyle      string `json:"episode_badge_style"`
	EpisodeLabelStyle      string `json:"episode_label_style"`
	EpisodeTextSize        int32  `json:"episode_text_size"`
	EpisodeBadgeSize       int32  `json:"episode_badge_size"`
	EpisodeLogoSize        int32  `json:"episode_logo_size"`
	EpisodeLayout          string `json:"episode_layout"`
	EpisodeBadgeDirection  string `json:"episode_badge_direction"`
	EpisodeBlur            bool   `json:"episode_blur"`
	PosterBadgeShape       string `json:"poster_badge_shape"`
	LogoBadgeShape         string `json:"logo_badge_shape"`
	BackdropBadgeShape     string `json:"backdrop_badge_shape"`
	EpisodeBadgeShape      string `json:"episode_badge_shape"`
	PosterBadgeAlpha       int32  `json:"poster_badge_alpha"`
	LogoBadgeAlpha         int32  `json:"logo_badge_alpha"`
	BackdropBadgeAlpha     int32  `json:"backdrop_badge_alpha"`
	EpisodeBadgeAlpha      int32  `json:"episode_badge_alpha"`
	BackdropEdgeInsetX     int32  `json:"backdrop_edge_inset_x"`
	BackdropEdgeInsetY     int32  `json:"backdrop_edge_inset_y"`
	UseKitsu               bool   `json:"use_kitsu"`
	UseMAL                 bool   `json:"use_mal"`
	AnimeArtwork           string `json:"anime_artwork"`
	Colors                 string `json:"colours" db:"colors"` // column keeps its original name
	// ArtworkOrder is the artwork source list; "" (rows saved before it
	// existed) derives it from ImageSource / UseKitsu / UseMAL / AnimeArtwork.
	ArtworkOrder      string `json:"artwork_order"`
	OriginalLangFirst bool   `json:"original_lang_first"`
	KitsuMALRound     string `json:"kitsu_mal_round"`
	TitleLogo         bool   `json:"title_logo"`
	TitleLogoPosition string `json:"title_logo_position"`
	TitleLogoSize     int32  `json:"title_logo_size"`
	// TitleLogoKitsuMAL: see RenderSettings.
	TitleLogoKitsuMAL bool `json:"title_logo_kitsu_mal"`
	// Episode numbering: see RenderSettings.
	EpisodeNumbering  string `json:"episode_numbering"`
	SeasonsRenumbered bool   `json:"episode_seasons_renumbered"`
	// Landscape settings: see RenderSettings. Columns added by
	// MigrateLandscapeSettingsCtx.
	LandscapeRatingsLimit   int32  `json:"landscape_ratings_limit"`
	LandscapeBadgeStyle     string `json:"landscape_badge_style"`
	LandscapeLabelStyle     string `json:"landscape_label_style"`
	LandscapeTextSize       int32  `json:"landscape_text_size"`
	LandscapeBadgeSize      int32  `json:"landscape_badge_size"`
	LandscapeBadgeWidth     int32  `json:"landscape_badge_width"`
	LandscapeBadgeHeight    int32  `json:"landscape_badge_height"`
	LandscapeLogoSize       int32  `json:"landscape_logo_size"`
	LandscapeLayout         string `json:"landscape_layout"`
	LandscapeBadgeDirection string `json:"landscape_badge_direction"`
	LandscapeEdgeInsetX     int32  `json:"landscape_edge_inset_x"`
	LandscapeEdgeInsetY     int32  `json:"landscape_edge_inset_y"`
	LandscapeBadgeShape     string `json:"landscape_badge_shape"`
	LandscapeBadgeAlpha     int32  `json:"landscape_badge_alpha"`
}

// EffectiveArtworkOrder is the stored artwork order, or the one the legacy
// fields stand for when the row predates it.
func (s *APIKeySettings) EffectiveArtworkOrder() string {
	if o := NormalizeArtworkOrder(s.ArtworkOrder); o != "" {
		return o
	}
	return LegacyArtworkOrder(s.ImageSource, s.UseKitsu, s.UseMAL, s.AnimeArtwork)
}

// apiKeySettingsAlias strips the custom UnmarshalJSON from APIKeySettings so
// the plain string layout fields can be decoded without recursion.
type apiKeySettingsAlias APIKeySettings

// layoutJSONField normalises one layout JSON field (poster_layout etc.) from
// either form the client may send: a legacy JSON string holding the layout's
// JSON text, or the layout itself as a JSON object. The object form is
// validated by decoding it as ImageLayout and stored as its compact JSON
// string, because the api_key_settings.poster_layout/logo_layout/backdrop_layout/
// landscape_layout/episode_layout DB columns are TEXT and are scanned/bound as strings. Empty
// and "null" values map to "" (the caller's upsert writes what is present and
// reads back full rows).
func layoutJSONField(raw json.RawMessage) (string, error) {
	raw = []byte(strings.TrimSpace(string(raw)))
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", err
		}
		return s, nil
	}
	var l ImageLayout
	if err := json.Unmarshal(raw, &l); err != nil {
		return "", err
	}
	return string(raw), nil
}

// colorsJSONField normalises the colours field from either form the client may
// send: a JSON object mapping colour keys to SourceColorSet values, or a legacy
// JSON string holding that object's text. The object form is validated by
// decoding it and stored as its compact JSON string, because the
// api_key_settings.colors DB column is TEXT and is scanned/bound as a string.
// Empty and "null" values map to "" (meaning "no per-key colour overrides").
func colorsJSONField(raw json.RawMessage) (string, error) {
	raw = []byte(strings.TrimSpace(string(raw)))
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", err
		}
		return s, nil
	}
	var m map[string]SourceColorSet
	if err := json.Unmarshal(raw, &m); err != nil {
		return "", err
	}
	out, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// UnmarshalJSON accepts the five layout fields in either form: a legacy JSON
// string ({"top": ...} as text) or a JSON object. The explicit outer
// json.RawMessage fields shadow the embedded alias fields with the same json
// tags during decode, so each layout is captured raw and normalised via
// layoutJSONField while all other fields decode straight into the embedded
// alias (which points at the receiver).
func (s *APIKeySettings) UnmarshalJSON(data []byte) error {
	var raw struct {
		*apiKeySettingsAlias
		PosterLayout    json.RawMessage `json:"poster_layout"`
		LogoLayout      json.RawMessage `json:"logo_layout"`
		BackdropLayout  json.RawMessage `json:"backdrop_layout"`
		LandscapeLayout json.RawMessage `json:"landscape_layout"`
		EpisodeLayout   json.RawMessage `json:"episode_layout"`
		Colors          json.RawMessage `json:"colours"`
		LegacyColors    json.RawMessage `json:"colors"` // American spelling, from older clients and backups
	}
	raw.apiKeySettingsAlias = (*apiKeySettingsAlias)(s)
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if len(raw.Colors) == 0 {
		raw.Colors = raw.LegacyColors
	}
	fields := []struct {
		raw  json.RawMessage
		dst  *string
		norm func(json.RawMessage) (string, error)
	}{
		{raw.PosterLayout, &s.PosterLayout, layoutJSONField},
		{raw.LogoLayout, &s.LogoLayout, layoutJSONField},
		{raw.BackdropLayout, &s.BackdropLayout, layoutJSONField},
		{raw.LandscapeLayout, &s.LandscapeLayout, layoutJSONField},
		{raw.EpisodeLayout, &s.EpisodeLayout, layoutJSONField},
		{raw.Colors, &s.Colors, colorsJSONField},
	}
	for _, f := range fields {
		v, err := f.norm(f.raw)
		if err != nil {
			return err
		}
		*f.dst = v
	}
	return nil
}

// The api_key_settings column list is derived from APIKeySettings: one
// column per struct field, named by its json tag (they match by
// convention; a db tag overrides it, as for colours, whose column is still
// "colors"), in field order. Adding a per-key setting therefore means a
// struct field plus its ALTER TABLE migration — the SELECT / Scan / INSERT
// / ON CONFLICT lists below follow automatically, and
// TestFullBootstrap_AllTableColumnsPresent checks the migration exists.
var apiKeySettingsColumns = func() []string {
	t := reflect.TypeOf(APIKeySettings{})
	cols := make([]string, t.NumField())
	for i := range cols {
		if db := t.Field(i).Tag.Get("db"); db != "" {
			cols[i] = db
			continue
		}
		cols[i] = strings.Split(t.Field(i).Tag.Get("json"), ",")[0]
	}
	return cols
}()

// APIKeySettingsColumns returns the api_key_settings columns the code reads
// and writes (see apiKeySettingsColumns).
func APIKeySettingsColumns() []string { return slices.Clone(apiKeySettingsColumns) }

var (
	selectAPIKeySettingsSQL = "SELECT " + strings.Join(apiKeySettingsColumns, ", ") +
		" FROM api_key_settings WHERE api_key_id = ?"
	upsertAPIKeySettingsSQL = func() string {
		sets := make([]string, 0, len(apiKeySettingsColumns)-1)
		for _, c := range apiKeySettingsColumns {
			if c != "api_key_id" {
				sets = append(sets, c+" = excluded."+c)
			}
		}
		return "INSERT INTO api_key_settings (" + strings.Join(apiKeySettingsColumns, ", ") +
			") VALUES (" + strings.TrimSuffix(strings.Repeat("?, ", len(apiKeySettingsColumns)), ", ") +
			") ON CONFLICT(api_key_id) DO UPDATE SET " + strings.Join(sets, ", ")
	}()
)

// apiKeySettingsFieldPtrs / apiKeySettingsFieldValues return the struct's
// fields in apiKeySettingsColumns order, for Scan and Exec respectively.
func apiKeySettingsFieldPtrs(s *APIKeySettings) []any {
	v := reflect.ValueOf(s).Elem()
	out := make([]any, v.NumField())
	for i := range out {
		out[i] = v.Field(i).Addr().Interface()
	}
	return out
}

func apiKeySettingsFieldValues(s *APIKeySettings) []any {
	v := reflect.ValueOf(s).Elem()
	out := make([]any, v.NumField())
	for i := range out {
		out[i] = v.Field(i).Interface()
	}
	return out
}

func GetAPIKeySettingsCtx(ctx context.Context, db *sql.DB, apiKeyID int64) (*APIKeySettings, error) {
	return getAPIKeySettings(ctx, db, apiKeyID)
}

func getAPIKeySettings(ctx context.Context, q dbtx, apiKeyID int64) (*APIKeySettings, error) {
	var s APIKeySettings
	err := q.QueryRowContext(ctx, selectAPIKeySettingsSQL, apiKeyID).Scan(apiKeySettingsFieldPtrs(&s)...)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &s, err
}

func GetAPIKeySettings(db *sql.DB, apiKeyID int64) (*APIKeySettings, error) {
	return GetAPIKeySettingsCtx(context.Background(), db, apiKeyID)
}

func UpsertAPIKeySettingsCtx(ctx context.Context, db *sql.DB, s *APIKeySettings) error {
	defer bumpSettingsGen(db) // invalidate the settings cache (settingscache.go)
	return upsertAPIKeySettings(ctx, db, s)
}

func upsertAPIKeySettings(ctx context.Context, q dbtx, s *APIKeySettings) error {
	_, err := q.ExecContext(ctx, upsertAPIKeySettingsSQL, apiKeySettingsFieldValues(s)...)
	return err
}

func UpsertAPIKeySettings(db *sql.DB, s *APIKeySettings) error {
	return UpsertAPIKeySettingsCtx(context.Background(), db, s)
}

func DeleteAPIKeySettingsCtx(ctx context.Context, db *sql.DB, apiKeyID int64) error {
	defer bumpSettingsGen(db) // invalidate the settings cache (settingscache.go)
	_, err := db.ExecContext(ctx, "DELETE FROM api_key_settings WHERE api_key_id = ?", apiKeyID)
	return err
}

func DeleteAPIKeySettings(db *sql.DB, apiKeyID int64) error {
	return DeleteAPIKeySettingsCtx(context.Background(), db, apiKeyID)
}

// --- Effective render settings ---

func GetEffectiveRenderSettingsCtx(ctx context.Context, db *sql.DB, apiKeyID int64, cachedGlobals *RenderSettings) RenderSettings {
	perKey, err := GetAPIKeySettingsCtx(ctx, db, apiKeyID)
	return effectiveFromPerKey(ctx, db, apiKeyID, perKey, err, cachedGlobals)
}

// effectiveFromPerKey merges an already-read per-key row (or its read error)
// with the globals. Split out so the cached lookup can see the read error and
// avoid caching a globals fallback caused by a transient failure.
func effectiveFromPerKey(ctx context.Context, db *sql.DB, apiKeyID int64, perKey *APIKeySettings, err error, cachedGlobals *RenderSettings) RenderSettings {
	defaults := DefaultRenderSettings()
	if err != nil {
		// The per-key SELECT failed (transient connection issue, schema drift,
		// or a corrupt row). The previous version silently fell back to globals
		// with no log — exactly the masking that hid the 2026-08-14 7-column
		// bug for multiple revisions (#10.3). Log and continue so the caller
		// still gets a usable RenderSettings instead of a 500.
		slog.Warn("GetEffectiveRenderSettingsCtx: per-key row read failed, falling back to globals", "api_key_id", apiKeyID, "err", err)
	}
	if err == nil && perKey != nil {
		// Effective colours: the global effective colours (the stored globals,
		// or the caller's cached globals) overlaid with the key's own overrides,
		// so a key without colour overrides renders with the global colours.
		base := defaults
		if cachedGlobals != nil {
			base = *cachedGlobals
		} else if globals, gerr := GetGlobalSettingsCtx(ctx, db); gerr == nil {
			base = ParseGlobalRenderSettings(globals)
		}
		colors := EffectiveSourceColors(&base)
		if perKey.Colors != "" {
			var overrides map[string]SourceColorSet
			if uerr := json.Unmarshal([]byte(perKey.Colors), &overrides); uerr == nil {
				maps.Copy(colors, overrides)
			}
		}
		return RenderSettings{
			ImageSource:            ParseImageSource(perKey.ImageSource),
			Lang:                   strOrDefault(perKey.Lang, "en"),
			Textless:               perKey.Textless,
			RatingsLimit:           perKey.RatingsLimit,
			RatingsOrder:           perKey.RatingsOrder,
			RatingsExclude:         perKey.RatingsExclude,
			IsDefault:              false,
			PosterLayout:           UnmarshalLayout(perKey.PosterLayout, &defaults.PosterLayout),
			LogoRatingsLimit:       perKey.LogoRatingsLimit,
			BackdropRatingsLimit:   perKey.BackdropRatingsLimit,
			PosterBadgeStyle:       ParseBadgeStyleOr(perKey.PosterBadgeStyle, defaults.PosterBadgeStyle),
			LogoBadgeStyle:         ParseBadgeStyleOr(perKey.LogoBadgeStyle, defaults.LogoBadgeStyle),
			BackdropBadgeStyle:     ParseBadgeStyleOr(perKey.BackdropBadgeStyle, defaults.BackdropBadgeStyle),
			PosterLabelStyle:       ParseLabelStyle(perKey.PosterLabelStyle),
			LogoLabelStyle:         ParseLabelStyle(perKey.LogoLabelStyle),
			BackdropLabelStyle:     ParseLabelStyle(perKey.BackdropLabelStyle),
			PosterBadgeDirection:   ParseBadgeDirectionOr(perKey.PosterBadgeDirection, defaults.PosterBadgeDirection),
			PosterFit:              ParsePosterFit(perKey.PosterFit),
			PosterTextSize:         ClampScalePercent(perKey.PosterTextSize),
			LogoTextSize:           ClampScalePercent(perKey.LogoTextSize),
			BackdropTextSize:       ClampScalePercent(perKey.BackdropTextSize),
			PosterBadgeSize:        ClampScalePercent(perKey.PosterBadgeSize),
			LogoBadgeSize:          ClampScalePercent(perKey.LogoBadgeSize),
			BackdropBadgeSize:      ClampScalePercent(perKey.BackdropBadgeSize),
			PosterBadgeWidth:       ClampScalePercent(perKey.PosterBadgeWidth),
			PosterBadgeHeight:      ClampScalePercent(perKey.PosterBadgeHeight),
			LogoBadgeWidth:         ClampScalePercent(perKey.LogoBadgeWidth),
			LogoBadgeHeight:        ClampScalePercent(perKey.LogoBadgeHeight),
			BackdropBadgeWidth:     ClampScalePercent(perKey.BackdropBadgeWidth),
			BackdropBadgeHeight:    ClampScalePercent(perKey.BackdropBadgeHeight),
			EpisodeBadgeWidth:      ClampScalePercent(perKey.EpisodeBadgeWidth),
			EpisodeBadgeHeight:     ClampScalePercent(perKey.EpisodeBadgeHeight),
			PosterLogoSize:         ClampScalePercent(perKey.PosterLogoSize),
			LogoLogoSize:           ClampScalePercent(perKey.LogoLogoSize),
			BackdropLogoSize:       ClampScalePercent(perKey.BackdropLogoSize),
			LogoLayout:             UnmarshalLayout(perKey.LogoLayout, &defaults.LogoLayout),
			BackdropLayout:         UnmarshalLayout(perKey.BackdropLayout, &defaults.BackdropLayout),
			BackdropBadgeDirection: ParseBadgeDirectionOr(perKey.BackdropBadgeDirection, defaults.BackdropBadgeDirection),
			BackdropEdgeInsetX:     ClampEdgeInset(perKey.BackdropEdgeInsetX),
			BackdropEdgeInsetY:     ClampEdgeInset(perKey.BackdropEdgeInsetY),
			UseKitsu:               perKey.UseKitsu,
			UseMAL:                 perKey.UseMAL,
			AnimeArtwork:           ParseAnimeArtwork(perKey.AnimeArtwork),
			ArtworkOrder:           perKey.EffectiveArtworkOrder(),
			OriginalLangFirst:      perKey.OriginalLangFirst,
			KitsuMALRound:          ParseKitsuMALRound(perKey.KitsuMALRound),
			TitleLogo:              perKey.TitleLogo,
			TitleLogoPosition:      ParseTitleLogoPosition(perKey.TitleLogoPosition),
			TitleLogoSize:          ClampTitleLogoSize(perKey.TitleLogoSize),
			TitleLogoKitsuMAL:      perKey.TitleLogoKitsuMAL,
			EpisodeNumbering:       ParseEpisodeNumbering(perKey.EpisodeNumbering),
			SeasonsRenumbered:      perKey.SeasonsRenumbered,
			EpisodeRatingsLimit:    perKey.EpisodeRatingsLimit,
			EpisodeBadgeStyle:      ParseBadgeStyleOr(perKey.EpisodeBadgeStyle, defaults.EpisodeBadgeStyle),
			EpisodeLabelStyle:      ParseLabelStyle(perKey.EpisodeLabelStyle),
			EpisodeTextSize:        ClampScalePercent(perKey.EpisodeTextSize),
			EpisodeBadgeSize:       ClampScalePercent(perKey.EpisodeBadgeSize),
			EpisodeLogoSize:        ClampScalePercent(perKey.EpisodeLogoSize),
			EpisodeLayout:          UnmarshalLayout(perKey.EpisodeLayout, &defaults.EpisodeLayout),
			EpisodeBadgeDirection:  ParseBadgeDirectionOr(perKey.EpisodeBadgeDirection, defaults.EpisodeBadgeDirection),
			EpisodeBlur:            perKey.EpisodeBlur,
			PosterBadgeShape:       ParseBadgeShape(perKey.PosterBadgeShape),
			LogoBadgeShape:         ParseBadgeShape(perKey.LogoBadgeShape),
			BackdropBadgeShape:     ParseBadgeShape(perKey.BackdropBadgeShape),
			EpisodeBadgeShape:      ParseBadgeShape(perKey.EpisodeBadgeShape),
			PosterBadgeAlpha:       ClampBadgeAlpha(perKey.PosterBadgeAlpha),
			LogoBadgeAlpha:         ClampBadgeAlpha(perKey.LogoBadgeAlpha),
			BackdropBadgeAlpha:     ClampBadgeAlpha(perKey.BackdropBadgeAlpha),
			EpisodeBadgeAlpha:      ClampBadgeAlpha(perKey.EpisodeBadgeAlpha),
			Colors:                 colors,

			// Landscape: as backdrop.
			LandscapeRatingsLimit:   perKey.LandscapeRatingsLimit,
			LandscapeBadgeStyle:     ParseBadgeStyleOr(perKey.LandscapeBadgeStyle, defaults.LandscapeBadgeStyle),
			LandscapeLabelStyle:     ParseLabelStyle(perKey.LandscapeLabelStyle),
			LandscapeTextSize:       ClampScalePercent(perKey.LandscapeTextSize),
			LandscapeBadgeSize:      ClampScalePercent(perKey.LandscapeBadgeSize),
			LandscapeBadgeWidth:     ClampScalePercent(perKey.LandscapeBadgeWidth),
			LandscapeBadgeHeight:    ClampScalePercent(perKey.LandscapeBadgeHeight),
			LandscapeLogoSize:       ClampScalePercent(perKey.LandscapeLogoSize),
			LandscapeLayout:         UnmarshalLayout(perKey.LandscapeLayout, &defaults.LandscapeLayout),
			LandscapeBadgeDirection: ParseBadgeDirectionOr(perKey.LandscapeBadgeDirection, defaults.LandscapeBadgeDirection),
			LandscapeEdgeInsetX:     ClampEdgeInset(perKey.LandscapeEdgeInsetX),
			LandscapeEdgeInsetY:     ClampEdgeInset(perKey.LandscapeEdgeInsetY),
			LandscapeBadgeShape:     ParseBadgeShape(perKey.LandscapeBadgeShape),
			LandscapeBadgeAlpha:     ClampBadgeAlpha(perKey.LandscapeBadgeAlpha),
		}
	}

	if cachedGlobals != nil {
		return *cachedGlobals
	}

	globals, gerr := GetGlobalSettingsCtx(ctx, db)
	if gerr != nil {
		return DefaultRenderSettings()
	}
	return ParseGlobalRenderSettings(globals)
}

func GetEffectiveRenderSettings(db *sql.DB, apiKeyID int64, cachedGlobals *RenderSettings) RenderSettings {
	return GetEffectiveRenderSettingsCtx(context.Background(), db, apiKeyID, cachedGlobals)
}

// --- Available ratings ---
