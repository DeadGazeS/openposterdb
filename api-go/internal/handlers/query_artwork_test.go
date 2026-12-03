package handlers

import (
	"net/http/httptest"
	"testing"

	"openposterdb/internal/services"
)

func TestApplyQueryOverrides_ArtworkParams(t *testing.T) {
	str := func(s string) *string { return &s }
	yes, size := true, int32(200)
	base := services.DefaultRenderSettings()

	q := &ImageQuery{ArtworkOrder: str("v,t"), OriginalLangFirst: &yes, TitleLogo: &yes, TitleLogoPosition: str("top"), TitleLogoSize: &size}
	s := applyQueryOverrides(&base, q, "poster")
	if s.ArtworkOrder != "v,t" || !s.OriginalLangFirst || !s.TitleLogo || s.TitleLogoPosition != "top" || s.TitleLogoSize != services.TitleLogoMaxSize {
		t.Errorf("poster: got order=%q olf=%v logo=%v pos=%q size=%d", s.ArtworkOrder, s.OriginalLangFirst, s.TitleLogo, s.TitleLogoPosition, s.TitleLogoSize)
	}
	// The title logo is a poster option only.
	if s := applyQueryOverrides(&base, q, "backdrop"); s.TitleLogo {
		t.Error("backdrop must ignore title_logo")
	}
	// An invalid list keeps the stored one (only parsed values reach the cache key).
	bad := &ImageQuery{ArtworkOrder: str("x,y")}
	if s := applyQueryOverrides(&base, bad, "poster"); s.ArtworkOrder != base.ArtworkOrder {
		t.Errorf("invalid artwork_order changed the order to %q", s.ArtworkOrder)
	}
	// The old ?image_source=f puts Fanart.tv first, keeping Kitsu/MAL where they were.
	withKitsu := services.DefaultRenderSettings()
	withKitsu.ArtworkOrder = "k,t,f,v"
	if s := applyQueryOverrides(&withKitsu, &ImageQuery{ImageSource: str("f")}, "poster"); s.ArtworkOrder != "k,f,t,v" {
		t.Errorf("image_source=f: got %q, want k,f,t,v", s.ArtworkOrder)
	}
}

func TestParseImageQuery_ArtworkParams(t *testing.T) {
	r := httptest.NewRequest("GET", "/x?artwork_order=f,t&original_lang_first=true&title_logo=1&title_logo_position=center&title_logo_size=55", nil)
	q := parseImageQuery(r)
	if q.ArtworkOrder == nil || *q.ArtworkOrder != "f,t" || q.OriginalLangFirst == nil || !*q.OriginalLangFirst ||
		q.TitleLogo == nil || !*q.TitleLogo || q.TitleLogoPosition == nil || *q.TitleLogoPosition != "center" ||
		q.TitleLogoSize == nil || *q.TitleLogoSize != 55 {
		t.Errorf("parsed %+v", q)
	}
	if !q.HasOverrides() {
		t.Error("artwork parameters must count as overrides")
	}
}

// A query order is held to the sources the server has a key for: an order that
// renders like the stored one keeps the stored one (and its cache key); one
// naming only keyless sources is "none".
func TestQueryArtworkOrder_WithoutUnavailable(t *testing.T) {
	for _, c := range []struct {
		stored, query string
		fanart, tvdb  bool
		want          string
	}{
		{"t,f,v", "t,f,v", false, true, "t,f,v"}, // same render as stored: stored key
		{"t,f,v", "t,v", false, true, "t,f,v"},   // same render as stored
		{"t,f,v", "f", false, true, "none"},      // only a keyless source
		{"t,f,v", "v,f,t", false, true, "v,t"},   // a real change, keyless dropped
		{"t,f,v", "f,t", true, true, "f,t"},      // keys present: untouched
		{"t,f,v", "t,f,v", true, true, "t,f,v"},
	} {
		if got := queryArtworkOrder(c.stored, c.query, c.fanart, c.tvdb); got != c.want {
			t.Errorf("stored %q query %q fanart=%v tvdb=%v: got %q, want %q", c.stored, c.query, c.fanart, c.tvdb, got, c.want)
		}
	}
}
