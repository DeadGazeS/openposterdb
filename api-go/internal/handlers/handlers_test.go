package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	apperr "openposterdb/internal/errors"
	"openposterdb/internal/services"
)

func TestHashRefreshTokenDeterministic(t *testing.T) {
	a := HashRefreshToken("token123")
	b := HashRefreshToken("token123")
	if a != b {
		t.Error("same input should produce same hash")
	}
}

func TestHashRefreshTokenDifferent(t *testing.T) {
	a := HashRefreshToken("token_a")
	b := HashRefreshToken("token_b")
	if a == b {
		t.Error("different inputs should produce different hashes")
	}
}

func TestHashAPIKeyDeterministic(t *testing.T) {
	a := services.HashAPIKey("testkey123")
	b := services.HashAPIKey("testkey123")
	if a != b {
		t.Error("same input should produce same hash")
	}
}

func TestGenerateAPIKey(t *testing.T) {
	raw, hash, prefix := services.GenerateAPIKey()
	if len(raw) != 64 {
		t.Errorf("raw key should be 64 chars, got %d", len(raw))
	}
	if len(prefix) != 8 {
		t.Errorf("prefix should be 8 chars, got %d", len(prefix))
	}
	if hash == "" {
		t.Error("hash should not be empty")
	}
	if services.HashAPIKey(raw) != hash {
		t.Error("hash should match")
	}
	if raw[:8] != prefix {
		t.Error("prefix should match first 8 chars")
	}
}

func TestHashPassword(t *testing.T) {
	h1, err := services.HashPassword("testpassword")
	if err != nil {
		t.Fatal(err)
	}
	h2, _ := services.HashPassword("testpassword")
	// Passwords should hash differently due to random salt
	if h1 == h2 {
		t.Error("same password should produce different hashes due to salt")
	}
}

func TestVerifyPassword(t *testing.T) {
	hash, _ := services.HashPassword("correctpass")
	ok, _ := services.VerifyPassword("correctpass", hash)
	if !ok {
		t.Error("correct password should verify")
	}
	ok, _ = services.VerifyPassword("wrongpass", hash)
	if ok {
		t.Error("wrong password should not verify")
	}
}

func TestRefreshCookieSecure(t *testing.T) {
	c := RefreshCookie("abc123", 604800, true)
	if c.Value != "abc123" {
		t.Error("wrong cookie value")
	}
	if c.Path != "/api/auth/refresh" {
		t.Error("wrong path")
	}
	if c.MaxAge != 604800 {
		t.Error("wrong maxAge")
	}
	if !c.Secure {
		t.Error("should be secure")
	}
	if !c.HttpOnly {
		t.Error("should be HttpOnly")
	}
}

func TestRefreshCookieInsecure(t *testing.T) {
	c := RefreshCookie("abc123", 604800, false)
	if c.Secure {
		t.Error("should not be secure")
	}
}

func TestImageQueryHasOverrides(t *testing.T) {
	q := &ImageQuery{}
	if q.HasOverrides() {
		t.Error("empty query should not have overrides")
	}

	q.RatingsLimit = new(int32)
	*q.RatingsLimit = 5
	if !q.HasOverrides() {
		t.Error("query with ratings_limit should have overrides")
	}
}

func TestApplyQueryOverridesNoOverridesReturnsSame(t *testing.T) {
	s := services.DefaultRenderSettings()
	result := applyQueryOverrides(&s, &ImageQuery{}, "poster")
	if result.RatingsLimit != s.RatingsLimit {
		t.Error("no overrides should preserve settings")
	}
}

func TestApplyQueryOverridesPosterMapping(t *testing.T) {
	s := services.DefaultRenderSettings()
	q := &ImageQuery{}
	limit := int32(3)
	style := "h"
	label := "i"
	layout := `{"top":{"per_row":0,"rows":0,"start":"c"},"right":{"per_row":0,"rows":0,"start":"c"},"bottom":{"per_row":2,"rows":2,"start":"l"},"left":{"per_row":0,"rows":0,"start":"c"},"order":["bottom"]}`
	q.RatingsLimit = &limit
	q.BadgeStyle = &style
	q.LabelStyle = &label
	q.Layout = &layout

	result := applyQueryOverrides(&s, q, "poster")
	if result.RatingsLimit != 3 {
		t.Error("ratings_limit should be 3")
	}
	if result.PosterBadgeStyle != services.BadgeStyleLogoLeftValueRight {
		t.Error("should be LogoLeftValueRight")
	}
	if result.PosterLabelStyle != services.LabelStyleIcon {
		t.Error("should be Icon")
	}
	if result.PosterLayout.Bottom.PerRow != 2 || result.PosterLayout.Bottom.Rows != 2 || result.PosterLayout.Bottom.Start != "l" {
		t.Error("layout override not applied")
	}
}

func TestApplyQueryOverridesLogoIgnoresPosterOnly(t *testing.T) {
	s := services.DefaultRenderSettings()
	q := &ImageQuery{}
	layout := `{"top":{"per_row":0,"rows":0,"start":"c"},"right":{"per_row":1,"rows":1,"start":"t"},"bottom":{"per_row":0,"rows":0,"start":"c"},"left":{"per_row":0,"rows":0,"start":"c"},"order":["right"]}`
	q.Layout = &layout

	result := applyQueryOverrides(&s, q, "logo")
	if result.LogoLayout.Right.PerRow != 1 || result.LogoLayout.Right.Start != "t" {
		t.Error("layout should apply for logo")
	}
	if result.PosterLayout.Bottom.PerRow != s.PosterLayout.Bottom.PerRow {
		t.Error("poster layout should be untouched for logo")
	}
}

func TestParseImageQueryBadgeWidthHeight(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/preview/poster?badge_width=200&badge_height=50", nil)
	q := parseImageQuery(req)
	if q.BadgeWidth == nil || *q.BadgeWidth != 200 {
		t.Errorf("badge_width not parsed: got %v", q.BadgeWidth)
	}
	if q.BadgeHeight == nil || *q.BadgeHeight != 50 {
		t.Errorf("badge_height not parsed: got %v", q.BadgeHeight)
	}
	if !q.HasOverrides() {
		t.Error("badge_width/badge_height should count as overrides")
	}
}

func TestParseImageQueryBadgeWidthHeightAbsent(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/preview/poster", nil)
	q := parseImageQuery(req)
	if q.BadgeWidth != nil || q.BadgeHeight != nil {
		t.Error("badge_width/badge_height should be nil when absent")
	}
}

func TestApplyQueryOverridesBadgeWidthHeight(t *testing.T) {
	s := services.DefaultRenderSettings()
	q := &ImageQuery{}
	w := int32(150)
	h := int32(80)
	q.BadgeWidth = &w
	q.BadgeHeight = &h

	result := applyQueryOverrides(&s, q, "poster")
	if result.PosterBadgeWidth != 150 || result.PosterBadgeHeight != 80 {
		t.Errorf("poster badge width/height: got %d/%d want 150/80", result.PosterBadgeWidth, result.PosterBadgeHeight)
	}

	other := applyQueryOverrides(&s, q, "logo")
	if other.LogoBadgeWidth != 150 || other.LogoBadgeHeight != 80 {
		t.Errorf("logo badge width/height: got %d/%d want 150/80", other.LogoBadgeWidth, other.LogoBadgeHeight)
	}
	if other.PosterBadgeWidth != s.PosterBadgeWidth {
		t.Error("poster settings should be untouched for logo kind")
	}
}

func TestSettingsResponseMap(t *testing.T) {
	s := services.DefaultRenderSettings()
	resp := services.SettingsResponseMap(&s)
	if resp["image_source"] != "t" {
		t.Errorf("wrong image_source: %v", resp["image_source"])
	}
	if resp["lang"] != "en" {
		t.Errorf("wrong lang: %v", resp["lang"])
	}
	if resp["ratings_limit"] != int32(3) {
		t.Errorf("wrong ratings_limit: %v", resp["ratings_limit"])
	}
}

// TestGlobalSettingsBadgeWidthHeightRoundTrip guards the global settings
// save/load path for the per-kind badge width/height fields: a PUT must persist
// them and a subsequent GET must return the saved values (regression: the
// admin handler dropped the fields, so slider changes never survived reload).
func TestGlobalSettingsBadgeWidthHeightRoundTrip(t *testing.T) {
	db := newHandlersTestDB(t)

	payload := `{
		"poster_badge_width": 150,
		"poster_badge_height": 80,
		"logo_badge_width": 120,
		"logo_badge_height": 90,
		"backdrop_badge_width": 110,
		"backdrop_badge_height": 70,
		"episode_badge_width": 130,
		"episode_badge_height": 60
	}`
	req := httptest.NewRequest(http.MethodPut, "/", bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	HandleUpdateSettings(db, false, true, true)(rec, req)
	if rec.Code != 200 {
		t.Fatalf("PUT failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	HandleGetSettings(db, false, false, false, false)(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != 200 {
		t.Fatalf("GET failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}

	checks := map[string]float64{
		"poster_badge_width":    150,
		"poster_badge_height":   80,
		"logo_badge_width":      120,
		"logo_badge_height":     90,
		"backdrop_badge_width":  110,
		"backdrop_badge_height": 70,
		"episode_badge_width":   130,
		"episode_badge_height":  60,
	}
	for key, want := range checks {
		got, ok := resp[key].(float64)
		if !ok {
			t.Errorf("%s missing from GET response", key)
			continue
		}
		if got != want {
			t.Errorf("%s: got %v want %v", key, got, want)
		}
	}
}

// TestUserPrefsRoundTrip guards per-user UI preference persistence: a PUT with
// an authenticated admin user stores prefs (merging with existing), a GET
// returns them, and the value survives across requests (login sessions).
func TestUserPrefsRoundTrip(t *testing.T) {
	db := newHandlersTestDB(t)

	// Seed an admin user (the prefs row is keyed by username).
	if _, err := db.Exec("INSERT INTO admin_users (username, password_hash) VALUES ('admin', 'x')"); err != nil {
		t.Fatal(err)
	}

	withUser := func(method, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body != "" {
			req = httptest.NewRequest(method, "/", bytes.NewBufferString(body))
			req.Header.Set("Content-Type", "application/json")
		} else {
			req = httptest.NewRequest(method, "/", nil)
		}
		req = WithAuthUser(req, "admin")
		rec := httptest.NewRecorder()
		HandleUserPrefs(db)(rec, req)
		return rec
	}

	// Initial GET: empty prefs.
	rec := withUser(http.MethodGet, "")
	if rec.Code != 200 {
		t.Fatalf("initial GET failed: %d %s", rec.Code, rec.Body.String())
	}
	var prefs map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &prefs); err != nil {
		t.Fatal(err)
	}
	if _, ok := prefs["disclaimer_minimised"]; ok {
		t.Error("prefs should start empty")
	}

	// PUT stores the disclaimer state.
	rec = withUser(http.MethodPut, `{"disclaimer_minimised": "minimised"}`)
	if rec.Code != 200 {
		t.Fatalf("PUT failed: %d %s", rec.Code, rec.Body.String())
	}

	// GET returns it.
	rec = withUser(http.MethodGet, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &prefs); err != nil {
		t.Fatal(err)
	}
	if prefs["disclaimer_minimised"] != "minimised" {
		t.Errorf("disclaimer_minimised = %q, want minimised", prefs["disclaimer_minimised"])
	}

	// PUT merges: a second key doesn't clobber the first.
	rec = withUser(http.MethodPut, `{"other": "x"}`)
	if rec.Code != 200 {
		t.Fatalf("second PUT failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = withUser(http.MethodGet, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &prefs); err != nil {
		t.Fatal(err)
	}
	if prefs["disclaimer_minimised"] != "minimised" || prefs["other"] != "x" {
		t.Errorf("merge failed: %v", prefs)
	}
}

// TestLogoutRevokesRefreshTokens guards the logout-revocation contract:
// before the fix, LogoutHandler was a no-op that looked up the user and
// returned, so refresh tokens outlived logout. The fix calls
// DeleteRefreshTokensForUser, so every refresh row for the user disappears
// after LogoutHandler returns.
func TestLogoutRevokesRefreshTokens(t *testing.T) {
	db := newHandlersTestDB(t)

	// Seed an admin user.
	res, err := db.Exec("INSERT INTO admin_users (username, password_hash) VALUES ('admin', 'x')")
	if err != nil {
		t.Fatal(err)
	}
	userID, _ := res.LastInsertId()

	// Issue two refresh tokens for this user.
	if _, err := services.CreateRefreshToken(db, userID, HashRefreshToken("tok-a"), "2099-01-01 00:00:00"); err != nil {
		t.Fatal(err)
	}
	if _, err := services.CreateRefreshToken(db, userID, HashRefreshToken("tok-b"), "2099-01-01 00:00:00"); err != nil {
		t.Fatal(err)
	}

	// Pre-condition: both rows present.
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM refresh_tokens WHERE user_id = ?", userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("setup: want 2 tokens, got %d", count)
	}

	// Logout.
	if err := LogoutHandler(context.Background(), db, "admin"); err != nil {
		t.Fatalf("LogoutHandler: %v", err)
	}

	// Post-condition: every refresh row for this user is gone.
	if err := db.QueryRow("SELECT COUNT(*) FROM refresh_tokens WHERE user_id = ?", userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("after logout: want 0 tokens, got %d", count)
	}
}

// TestApplyQueryOverridesEveryKindGetsEveryPerKindField guards the drift class
// behind the 2026-08-04 badge-width bug: a per-kind setting that reaches some
// kinds but not others. Each per-kind query param is applied on its own and
// must land on the target kind's field for all four kinds — and must leave the
// other three kinds untouched.
func TestApplyQueryOverridesEveryKindGetsEveryPerKindField(t *testing.T) {
	kinds := []string{"poster", "logo", "backdrop", "episode"}

	// read returns the per-kind field value for (kind, field) so the test
	// names the fields independently of applyQueryOverrides' own mapping.
	read := func(s *services.RenderSettings, kind, field string) any {
		switch kind {
		case "poster":
			switch field {
			case "ratings_limit":
				return s.RatingsLimit
			case "badge_style":
				return s.PosterBadgeStyle
			case "label_style":
				return s.PosterLabelStyle
			case "text_size":
				return s.PosterTextSize
			case "badge_size":
				return s.PosterBadgeSize
			case "badge_width":
				return s.PosterBadgeWidth
			case "badge_height":
				return s.PosterBadgeHeight
			case "logo_size":
				return s.PosterLogoSize
			case "badge_shape":
				return s.PosterBadgeShape
			case "badge_alpha":
				return s.PosterBadgeAlpha
			}
		case "logo":
			switch field {
			case "ratings_limit":
				return s.LogoRatingsLimit
			case "badge_style":
				return s.LogoBadgeStyle
			case "label_style":
				return s.LogoLabelStyle
			case "text_size":
				return s.LogoTextSize
			case "badge_size":
				return s.LogoBadgeSize
			case "badge_width":
				return s.LogoBadgeWidth
			case "badge_height":
				return s.LogoBadgeHeight
			case "logo_size":
				return s.LogoLogoSize
			case "badge_shape":
				return s.LogoBadgeShape
			case "badge_alpha":
				return s.LogoBadgeAlpha
			}
		case "backdrop":
			switch field {
			case "ratings_limit":
				return s.BackdropRatingsLimit
			case "badge_style":
				return s.BackdropBadgeStyle
			case "label_style":
				return s.BackdropLabelStyle
			case "text_size":
				return s.BackdropTextSize
			case "badge_size":
				return s.BackdropBadgeSize
			case "badge_width":
				return s.BackdropBadgeWidth
			case "badge_height":
				return s.BackdropBadgeHeight
			case "logo_size":
				return s.BackdropLogoSize
			case "badge_shape":
				return s.BackdropBadgeShape
			case "badge_alpha":
				return s.BackdropBadgeAlpha
			}
		case "episode":
			switch field {
			case "ratings_limit":
				return s.EpisodeRatingsLimit
			case "badge_style":
				return s.EpisodeBadgeStyle
			case "label_style":
				return s.EpisodeLabelStyle
			case "text_size":
				return s.EpisodeTextSize
			case "badge_size":
				return s.EpisodeBadgeSize
			case "badge_width":
				return s.EpisodeBadgeWidth
			case "badge_height":
				return s.EpisodeBadgeHeight
			case "logo_size":
				return s.EpisodeLogoSize
			case "badge_shape":
				return s.EpisodeBadgeShape
			case "badge_alpha":
				return s.EpisodeBadgeAlpha
			}
		}
		t.Fatalf("no accessor for %s/%s", kind, field)
		return nil
	}

	i32 := func(v int32) *int32 { return &v }
	str := func(v string) *string { return &v }

	cases := []struct {
		field string
		query func() *ImageQuery
		want  any
	}{
		{"ratings_limit", func() *ImageQuery { return &ImageQuery{RatingsLimit: i32(4)} }, int32(4)},
		{"badge_style", func() *ImageQuery { return &ImageQuery{BadgeStyle: str("h")} }, services.BadgeStyleLogoLeftValueRight},
		{"label_style", func() *ImageQuery { return &ImageQuery{LabelStyle: str("i")} }, services.LabelStyleIcon},
		{"text_size", func() *ImageQuery { return &ImageQuery{TextSize: i32(130)} }, services.ScalePercent(130)},
		{"badge_size", func() *ImageQuery { return &ImageQuery{BadgeSize: i32(140)} }, services.ScalePercent(140)},
		{"badge_width", func() *ImageQuery { return &ImageQuery{BadgeWidth: i32(150)} }, services.ScalePercent(150)},
		{"badge_height", func() *ImageQuery { return &ImageQuery{BadgeHeight: i32(160)} }, services.ScalePercent(160)},
		{"logo_size", func() *ImageQuery { return &ImageQuery{LogoSize: i32(170)} }, services.ScalePercent(170)},
		{"badge_shape", func() *ImageQuery { return &ImageQuery{BadgeShape: str("p")} }, services.BadgeShapePill},
		{"badge_alpha", func() *ImageQuery { return &ImageQuery{BadgeAlpha: i32(80)} }, services.BadgeAlpha(80)},
	}

	for _, c := range cases {
		for _, kind := range kinds {
			base := services.DefaultRenderSettings()
			got := applyQueryOverrides(&base, c.query(), kind)

			if v := read(got, kind, c.field); v != c.want {
				t.Errorf("?%s on kind %q: got %v, want %v", c.field, kind, v, c.want)
			}

			// The other three kinds must be untouched.
			for _, other := range kinds {
				if other == kind {
					continue
				}
				if v, orig := read(got, other, c.field), read(&base, other, c.field); v != orig {
					t.Errorf("?%s on kind %q leaked into kind %q: got %v, want %v",
						c.field, kind, other, v, orig)
				}
			}
		}
	}
}

// TestApplyQueryOverridesBadgeDirectionPerKind pins badge_direction's
// deliberate asymmetry: it applies to poster/backdrop/episode but never to
// logo, whose badge layout is direction-agnostic.
func TestApplyQueryOverridesBadgeDirectionPerKind(t *testing.T) {
	dir := "v"
	for _, kind := range []string{"poster", "backdrop", "episode"} {
		base := services.DefaultRenderSettings()
		got := applyQueryOverrides(&base, &ImageQuery{BadgeDirection: &dir}, kind)
		var v services.BadgeDirection
		switch kind {
		case "poster":
			v = got.PosterBadgeDirection
		case "backdrop":
			v = got.BackdropBadgeDirection
		case "episode":
			v = got.EpisodeBadgeDirection
		}
		if v != services.BadgeDirectionVertical {
			t.Errorf("kind %q: badge_direction not applied, got %q", kind, v)
		}
	}

	base := services.DefaultRenderSettings()
	got := applyQueryOverrides(&base, &ImageQuery{BadgeDirection: &dir}, "logo")
	if got.PosterBadgeDirection != base.PosterBadgeDirection ||
		got.BackdropBadgeDirection != base.BackdropBadgeDirection ||
		got.EpisodeBadgeDirection != base.EpisodeBadgeDirection {
		t.Error("badge_direction on kind logo must not touch any direction field")
	}
}

// TestApplyQueryOverridesInvalidRatingsLimitRejectsAll pins the all-or-nothing
// contract: an out-of-range ?ratings_limit returns the original settings, so
// no other override in the same request is applied either.
func TestApplyQueryOverridesInvalidRatingsLimitRejectsAll(t *testing.T) {
	base := services.DefaultRenderSettings()
	w := int32(150)
	bad := int32(999)
	got := applyQueryOverrides(&base, &ImageQuery{RatingsLimit: &bad, BadgeWidth: &w}, "poster")
	if got != &base {
		t.Error("invalid ratings_limit should return the original settings pointer")
	}
	if got.PosterBadgeWidth != base.PosterBadgeWidth {
		t.Error("invalid ratings_limit must reject the whole override set")
	}
}

// TestApplyQueryOverridesUnknownKind pins that an unrecognised kind applies no
// per-kind override, while the kind-independent image_source still lands.
func TestApplyQueryOverridesUnknownKind(t *testing.T) {
	base := services.DefaultRenderSettings()
	w := int32(150)
	src := "f"
	got := applyQueryOverrides(&base, &ImageQuery{BadgeWidth: &w, ImageSource: &src}, "banner")
	if got.PosterBadgeWidth != base.PosterBadgeWidth || got.LogoBadgeWidth != base.LogoBadgeWidth ||
		got.BackdropBadgeWidth != base.BackdropBadgeWidth || got.EpisodeBadgeWidth != base.EpisodeBadgeWidth {
		t.Error("unknown kind must not apply per-kind overrides")
	}
	if got.ImageSource != services.ImageSourceFanart {
		t.Errorf("image_source is kind-independent, got %q", got.ImageSource)
	}
}

// TestRenderSettingFieldsSpecIsComplete is a regression guard for the
// 2026-08-04 badge-width bug. Now that updateSettingsRequest and
// RenderSettingsToMap both iterate the shared services.RenderSettingFields
// spec, the spec itself is the single source of truth — drift between the
// two sides is structurally impossible. This test asserts the spec is
// internally consistent: JSONNames are unique, GoNames exist on
// RenderSettings, and the spec covers every static key RenderSettingsToMap
// produces.
func TestRenderSettingFieldsSpecIsComplete(t *testing.T) {
	specByName := map[string]services.FieldSpec{}
	for _, spec := range services.RenderSettingFields {
		if _, dup := specByName[spec.JSONName]; dup {
			t.Errorf("spec has duplicate JSONName %q", spec.JSONName)
		}
		specByName[spec.JSONName] = spec
	}
	rsType := reflect.TypeOf(services.RenderSettings{})
	for _, spec := range services.RenderSettingFields {
		if _, ok := rsType.FieldByName(spec.GoName); !ok {
			t.Errorf("spec JSONName=%q references GoName=%q which does not exist on RenderSettings", spec.JSONName, spec.GoName)
		}
	}
	for key := range services.RenderSettingsToMap(&services.RenderSettings{}) {
		if strings.HasPrefix(key, "color_") {
			continue // dynamic from colorsToMap; covered by TestColorsRoundTrip
		}
		if _, ok := specByName[key]; !ok {
			t.Errorf("RenderSettingsToMap produces key %q but spec has no entry for it", key)
		}
	}
}

// TestHandleImage_HeadAllowed proves HEAD gets the same status as GET (not
// 405) so clients that probe poster URLs (AIOStreams' poster redirect API)
// don't fall back to unrated artwork. POST is still rejected.
func TestHandleImage_HeadAllowed(t *testing.T) {
	h := HandleImage(func() ImageDeps { return ImageDeps{} }, func() (bool, error) { return false, nil })
	for _, tc := range []struct {
		method string
		want   int
	}{
		// No mux, so no path values: GET and HEAD both get past the method
		// check and stop at the same 400; only POST is a 405.
		{"GET", http.StatusBadRequest},
		{"HEAD", http.StatusBadRequest},
		{"POST", http.StatusMethodNotAllowed},
	} {
		req := httptest.NewRequest(tc.method, "/key/imdb/poster-default/tt0000001.jpg", nil)
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: got %d want %d", tc.method, rec.Code, tc.want)
		}
	}
}

// notFoundAnimeStub answers Kitsu and AniList with "not found" and TMDB with
// empty results, so a kitsu:/mal: request that actually reaches the clients
// ends in a clean 404.
type notFoundAnimeStub struct{}

func (notFoundAnimeStub) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	rec.Header().Set("Content-Type", "application/json")
	switch req.URL.Host {
	case "kitsu.io":
		rec.WriteHeader(http.StatusNotFound)
		rec.WriteString(`{"errors":[{"status":"404"}]}`)
	case "graphql.anilist.co":
		rec.WriteString(`{"data":{"Media":null},"errors":[{"message":"Not Found.","status":404}]}`)
	default:
		rec.WriteString(`{}`)
	}
	return rec.Result(), nil
}

// TestHandleImage_KitsuMALClientsWired guards the public image route passing
// the Kitsu/AniList clients into ServeImage. Without them every
// /{apiKey}/kitsu/... and /{apiKey}/mal/... URL failed with a 500
// "Kitsu/AniList client not configured"; with them an unknown id is a 404.
func TestHandleImage_KitsuMALClientsWired(t *testing.T) {
	httpClient := &http.Client{Transport: notFoundAnimeStub{}}
	deps := ImageDeps{
		DB:      newHandlersTestDB(t),
		Config:  &ImageServeConfig{CacheDir: t.TempDir()},
		TMDB:    services.NewTmdbClient("test-key", httpClient),
		Kitsu:   services.NewKitsuClient(httpClient),
		AniList: services.NewAniListClient(httpClient),
	}
	h := HandleImage(func() ImageDeps { return deps }, func() (bool, error) { return true, nil })
	for _, path := range []string{
		"/" + freeAPIKey + "/kitsu/poster-default/999999.jpg",
		"/" + freeAPIKey + "/mal/poster-default/999999.jpg",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rest := strings.TrimPrefix(path, "/"+freeAPIKey+"/")
		req.SetPathValue("apiKey", freeAPIKey)
		req.SetPathValue("rest", rest)
		rec := httptest.NewRecorder()
		h(rec, req)
		reason := rec.Header().Get("X-Error-Reason")
		if rec.Code != http.StatusOK || reason == "" || strings.Contains(reason, "not configured") || reason == "Internal error" {
			t.Errorf("%s: got %d reason %q, want an error image from the Kitsu/AniList lookup", path, rec.Code, reason)
		}
	}
}

// TestWriteServeError_StatusAndASCIIHeaders guards the headers a client reads
// on an error image: X-Error-Status keeps the status the failure would have
// had (the free-key card's Auto moves on only after a not-found), and
// X-Error-Reason stays ASCII even when the message is not.
func TestWriteServeError_StatusAndASCIIHeaders(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status string
	}{
		{apperr.NewIDNotFound("no poster artwork for kitsu/1: Kitsu / MAL don’t carry it — use imdb"), "404"},
		{stderrors.New("boom"), "500"},
		{apperr.NewAPIError(context.DeadlineExceeded), "504"},
		{apperr.NewAPIError(&net.OpError{Op: "dial", Net: "tcp", Err: stderrors.New("connection refused")}), "502"},
		{apperr.NewUpstreamStatus("TMDB returned 503", 503), "502"},
		{apperr.NewNotConfigured("TMDB API key not configured — image generation unavailable"), "503"},
		{apperr.NewOther("db exploded"), "500"},
	} {
		rec := httptest.NewRecorder()
		writeServeError(rec, "poster", nil, tc.err)
		if got := rec.Header().Get("X-Error-Status"); got != tc.status {
			t.Errorf("%v: X-Error-Status %q, want %q", tc.err, got, tc.status)
		}
		reason := rec.Header().Get("X-Error-Reason")
		for _, r := range reason {
			if r > 0x7e || r < 0x20 {
				t.Errorf("%v: X-Error-Reason %q has non-ASCII %q", tc.err, reason, r)
			}
		}
		if reason == "" {
			t.Errorf("%v: empty X-Error-Reason", tc.err)
		}
	}
}

// A save drops the sources the server has no key for (they stay off after a
// key is added); with nothing left the order is "none", which round-trips.
func TestSettingsSave_DropsSourcesWithoutKey(t *testing.T) {
	db := newHandlersTestDB(t)
	put := func(order string) map[string]any {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, "/", bytes.NewBufferString(`{"artwork_order":"`+order+`"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		HandleUpdateSettings(db, false, false, true)(rec, req)
		if rec.Code != 200 {
			t.Fatalf("PUT %q: %d %s", order, rec.Code, rec.Body.String())
		}
		rec = httptest.NewRecorder()
		HandleGetSettings(db, false, false, false, true)(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		return resp
	}
	if got := put("t,f,v")["artwork_order"]; got != "t,v" {
		t.Errorf("global: got %v, want t,v (no Fanart.tv key)", got)
	}
	if got := put("f")["artwork_order"]; got != "none" {
		t.Errorf("global, only a source without key: got %v, want none", got)
	}
	if got := put("none")["artwork_order"]; got != "none" {
		t.Errorf("global none: got %v", got)
	}

	ensureKeyRow(t, db, 1)
	req := httptest.NewRequest(http.MethodPut, "/", bytes.NewBufferString(`{"artwork_order":"v,t,f"}`))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", "1")
	rec := httptest.NewRecorder()
	HandleUpdateKeySettings(db, false, true)(rec, req)
	if rec.Code != 200 {
		t.Fatalf("per-key PUT: %d %s", rec.Code, rec.Body.String())
	}
	if s, _ := services.GetAPIKeySettings(db, 1); s == nil || s.ArtworkOrder != "v,t" {
		t.Errorf("per-key: got %+v, want v,t", s)
	}

	self := WithAPIKeyUser(httptest.NewRequest(http.MethodPut, "/", bytes.NewBufferString(`{"artwork_order":"none"}`)), 1)
	self.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	HandleUpdateSelfSettings(db, true, true)(rec, self)
	if rec.Code != 200 {
		t.Fatalf("self PUT: %d %s", rec.Code, rec.Body.String())
	}
	if s, _ := services.GetAPIKeySettings(db, 1); s == nil || s.ArtworkOrder != "none" {
		t.Errorf("self: got %+v, want none", s)
	}

	// An explicit empty order is a 400 on every save, as on the global one
	// ("none" is how every source goes off); leaving the field out keeps it.
	keyReq := httptest.NewRequest(http.MethodPut, "/", bytes.NewBufferString(`{"artwork_order":" "}`))
	keyReq.Header.Set("Content-Type", "application/json")
	keyReq.SetPathValue("id", "1")
	rec = httptest.NewRecorder()
	HandleUpdateKeySettings(db, true, true)(rec, keyReq)
	if rec.Code != 400 {
		t.Errorf("per-key empty order: %d, want 400", rec.Code)
	}
	self = WithAPIKeyUser(httptest.NewRequest(http.MethodPut, "/", bytes.NewBufferString(`{"artwork_order":""}`)), 1)
	self.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	HandleUpdateSelfSettings(db, true, true)(rec, self)
	if rec.Code != 400 {
		t.Errorf("self empty order: %d, want 400", rec.Code)
	}
	req = httptest.NewRequest(http.MethodPut, "/", bytes.NewBufferString(`{"artwork_order":""}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	HandleUpdateSettings(db, false, false, true)(rec, req)
	if rec.Code != 400 {
		t.Errorf("global empty order: %d, want 400", rec.Code)
	}
	if s, _ := services.GetAPIKeySettings(db, 1); s == nil || s.ArtworkOrder != "none" {
		t.Errorf("after the refused saves: got %+v, want none kept", s)
	}
}
