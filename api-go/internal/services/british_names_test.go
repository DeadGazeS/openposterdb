package services

import (
	"encoding/json"
	"strings"
	"testing"
)

// The API answers with the British names (colours, centre) and still accepts
// the American ones (colors, center) that saved URLs and old backups carry.

func TestParseTitleLogoPosition_CentreAndLegacyCenter(t *testing.T) {
	for _, in := range []string{"centre", "center", "CENTRE", "Center"} {
		if got := ParseTitleLogoPosition(in); got != "centre" {
			t.Errorf("ParseTitleLogoPosition(%q) = %q, want centre", in, got)
		}
	}
}

func TestTitleLogoCacheSuffix_SameForCentreAndCenter(t *testing.T) {
	s := DefaultRenderSettings()
	s.Textless, s.TitleLogo, s.TitleLogoSize = true, true, 70
	s.TitleLogoPosition = "center"
	legacy := TitleLogoCacheSuffix(&s, "poster")
	s.TitleLogoPosition = "centre"
	if got := TitleLogoCacheSuffix(&s, "poster"); got != legacy || got != ".tlc70" {
		t.Errorf("suffix centre %q, center %q, want both .tlc70", got, legacy)
	}
}

func TestValidateSettingEnum_TitleLogoPositionBothSpellings(t *testing.T) {
	for _, v := range []string{"centre", "center"} {
		if err := ValidateSettingEnum("title_logo_position", v); err != nil {
			t.Errorf("%s rejected: %v", v, err)
		}
	}
}

func TestApplyUpdatePayload_ColoursAndLegacyColors(t *testing.T) {
	for _, key := range []string{"colours", "colors"} {
		s := DefaultRenderSettings()
		payload := map[string]json.RawMessage{key: json.RawMessage(`{"imdb":{"accent":"#112233"}}`)}
		if err := ApplyUpdatePayload(&s, payload); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		if s.Colors["imdb"].Accent != "#112233" {
			t.Errorf("%s: colours not applied: %+v", key, s.Colors)
		}
	}
	// Both sent: the British name wins.
	s := DefaultRenderSettings()
	payload := map[string]json.RawMessage{
		"colours": json.RawMessage(`{"imdb":{"accent":"#112233"}}`),
		"colors":  json.RawMessage(`{"imdb":{"accent":"#445566"}}`),
	}
	if err := ApplyUpdatePayload(&s, payload); err != nil {
		t.Fatal(err)
	}
	if s.Colors["imdb"].Accent != "#112233" {
		t.Errorf("colours should win over colors, got %+v", s.Colors)
	}
}

func TestSettingsResponses_UseColours(t *testing.T) {
	s := DefaultRenderSettings()
	m := SettingsResponseMap(&s)
	if _, ok := m["colours"]; !ok {
		t.Error("SettingsResponseMap has no colours")
	}
	if _, ok := m["colors"]; ok {
		t.Error("SettingsResponseMap still has colors")
	}
	data, err := json.Marshal(&s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"colours"`) || strings.Contains(string(data), `"colors"`) {
		t.Errorf("RenderSettings JSON should carry colours only: %s", data)
	}
}

func TestAPIKeySettings_ColoursAndLegacyColors(t *testing.T) {
	for _, key := range []string{"colours", "colors"} {
		var s APIKeySettings
		if err := json.Unmarshal([]byte(`{"`+key+`":{"imdb":{"accent":"#112233"}}}`), &s); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		if !strings.Contains(s.Colors, "#112233") {
			t.Errorf("%s: Colors = %q", key, s.Colors)
		}
	}
	data, err := json.Marshal(&APIKeySettings{Colors: `{"imdb":{"accent":"#112233"}}`})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"colours"`) || strings.Contains(string(data), `"colors"`) {
		t.Errorf("APIKeySettings JSON (backups) should carry colours only: %s", data)
	}
}
