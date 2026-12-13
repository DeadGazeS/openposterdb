package services

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// Landscape defaults are the backdrop defaults, field for field.
func TestDefaultRenderSettings_LandscapeMirrorsBackdrop(t *testing.T) {
	d := DefaultRenderSettings()
	if d.LandscapeRatingsLimit != d.BackdropRatingsLimit || d.LandscapeBadgeStyle != d.BackdropBadgeStyle ||
		!reflect.DeepEqual(d.LandscapeLayout, d.BackdropLayout) || d.LandscapeBadgeAlpha != d.BackdropBadgeAlpha {
		t.Fatalf("landscape defaults differ from backdrop: %+v", d)
	}
	v := reflect.ValueOf(d)
	n := 0
	for i := 0; i < v.NumField(); i++ {
		name := v.Type().Field(i).Name
		rest, ok := strings.CutPrefix(name, "Landscape")
		if !ok {
			continue
		}
		n++
		if !reflect.DeepEqual(v.Field(i).Interface(), v.FieldByName("Backdrop"+rest).Interface()) {
			t.Errorf("default %s differs from Backdrop%s", name, rest)
		}
	}
	if n != 14 {
		t.Errorf("RenderSettings has %d Landscape* fields, want 14", n)
	}
	if !reflect.DeepEqual(DefaultLayout("landscape"), DefaultLayout("backdrop")) {
		t.Errorf("DefaultLayout(landscape) = %+v, want backdrop's", DefaultLayout("landscape"))
	}
}

// The field registry knows the landscape kind and treats its edge insets like
// the backdrop ones (clamped on decode).
func TestRenderSettingFields_Landscape(t *testing.T) {
	var keys []string
	for _, spec := range RenderSettingFields {
		if spec.Kind != "landscape" {
			continue
		}
		keys = append(keys, spec.JSONName)
		if !strings.HasPrefix(spec.JSONName, "landscape_") {
			t.Errorf("landscape spec %q has no landscape_ prefix", spec.JSONName)
		}
		if strings.HasPrefix(spec.GoName, "LandscapeEdgeInset") && spec.GoType != fieldTypeEdgeInset {
			t.Errorf("%s: GoType %q, want %q", spec.JSONName, spec.GoType, fieldTypeEdgeInset)
		}
	}
	if len(keys) != 14 {
		t.Fatalf("landscape specs: %v (%d), want 14", keys, len(keys))
	}
	s := DefaultRenderSettings()
	if err := ApplyUpdatePayload(&s, map[string]json.RawMessage{"landscape_edge_inset_x": json.RawMessage("999")}); err != nil {
		t.Fatal(err)
	}
	if s.LandscapeEdgeInsetX != ClampEdgeInset(999) {
		t.Errorf("landscape_edge_inset_x not clamped: %d", s.LandscapeEdgeInsetX)
	}
}

func TestLandscapeAppearance(t *testing.T) {
	s := DefaultRenderSettings()
	s.LandscapeBadgeShape, s.LandscapeBadgeAlpha, s.LandscapeBadgeWidth, s.LandscapeBadgeHeight = BadgeShapePill, 33, 150, 160
	want := BadgeAppearance{Shape: BadgeShapePill, Alpha: 33, Width: 150, Height: 160}
	if got := s.LandscapeAppearance(); got != want {
		t.Errorf("LandscapeAppearance = %+v, want %+v", got, want)
	}
}

// Globals without landscape_* keys get them from the backdrop keys; globals
// that already have one, or have no backdrop key, get nothing.
func TestLandscapeGlobalsFromBackdrop(t *testing.T) {
	got := LandscapeGlobalsFromBackdrop(map[string]string{"backdrop_text_size": "150", "backdrop_badge_style": "lr", "lang": "de"})
	if got["landscape_text_size"] != "150" || got["landscape_badge_style"] != "lr" {
		t.Errorf("copied globals: %v", got)
	}
	if len(got) != 14 {
		t.Errorf("got %d landscape keys, want 14: %v", len(got), got)
	}
	for k := range got {
		if !strings.HasPrefix(k, "landscape_") {
			t.Errorf("unexpected key %q", k)
		}
	}
	if got := LandscapeGlobalsFromBackdrop(map[string]string{"backdrop_text_size": "150", "landscape_text_size": "90"}); len(got) != 0 {
		t.Errorf("globals with a landscape key: got %v, want none", got)
	}
	if got := LandscapeGlobalsFromBackdrop(map[string]string{"lang": "de"}); len(got) != 0 {
		t.Errorf("globals without a backdrop key: got %v, want none", got)
	}
}

// Per-key rows: every Landscape* field takes the Backdrop* value.
func TestAPIKeySettings_CopyBackdropToLandscape(t *testing.T) {
	s := APIKeySettings{BackdropRatingsLimit: 2, BackdropBadgeStyle: "lr", BackdropLayout: `{"order":["top"]}`, BackdropEdgeInsetY: 9, BackdropBadgeAlpha: 40}
	if !s.LandscapeUnset() {
		t.Fatal("LandscapeUnset: want true for a row without landscape values")
	}
	s.CopyBackdropToLandscape()
	if s.LandscapeRatingsLimit != 2 || s.LandscapeBadgeStyle != "lr" || s.LandscapeLayout != `{"order":["top"]}` ||
		s.LandscapeEdgeInsetY != 9 || s.LandscapeBadgeAlpha != 40 {
		t.Errorf("not copied: %+v", s)
	}
	if s.LandscapeUnset() {
		t.Error("LandscapeUnset: want false after the copy")
	}
}
