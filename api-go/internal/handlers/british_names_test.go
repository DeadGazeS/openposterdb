package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestParsePreviewColors_ColoursAndLegacyColors(t *testing.T) {
	const c = `{"imdb":{"accent":"#112233"}}`
	for _, key := range []string{"colours", "colors"} {
		r := httptest.NewRequest("GET", "/x?"+url.Values{key: {c}}.Encode(), nil)
		got := parsePreviewColors(r)
		if got["imdb"].Accent != "#112233" {
			t.Errorf("%s: got %+v", key, got)
		}
	}
}

func TestKeySettingsUpdate_LegacyColorsCountsAsColours(t *testing.T) {
	var u keySettingsUpdate
	if err := json.Unmarshal([]byte(`{"colors":{"imdb":{"accent":"#112233"}}}`), &u); err != nil {
		t.Fatal(err)
	}
	if !u.present["colours"] {
		t.Errorf("present = %v, want colours", u.present)
	}
}
