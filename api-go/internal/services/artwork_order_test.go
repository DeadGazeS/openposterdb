package services

import (
	"encoding/json"
	"testing"
)

func TestParseArtworkOrder(t *testing.T) {
	cases := map[string]string{
		"t,f,v":     "t,f,v",
		" T , f ;v": "t,f,v",
		"t,t,f":     "t,f",
		"x,t,kitsu": "t",
		"":          "",
		"k,m,t,f,v": "k,m,t,f,v",
		"v,f,t":     "v,f,t",
	}
	for in, want := range cases {
		if got := NormalizeArtworkOrder(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestValidateArtworkOrder(t *testing.T) {
	// Any combination is allowed, Kitsu/MAL only too: titles the listed
	// sources have nothing for get an error image.
	for _, ok := range []string{"t", "t,f,v", "m,k,t", "k", "m,k", "k;m", "f", "v"} {
		if err := ValidateArtworkOrder(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", " ", ",", "x", "t,x"} {
		if err := ValidateArtworkOrder(bad); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}
}

func TestLegacyArtworkOrder(t *testing.T) {
	cases := []struct {
		src         string
		kitsu, mal  bool
		anime, want string
	}{
		{"t", false, false, "id", "t,f,v"},
		{"f", false, false, "id", "f,t,v"},
		// Per-key rows carry use_kitsu=1, use_mal=1 as column defaults: with the
		// old default "id" they must not turn Kitsu/MAL on.
		{"t", true, true, "id", "t,f,v"},
		{"f", true, true, "id", "f,t,v"},
		{"t", true, true, "", "t,f,v"},
		{"t", true, true, "kitsu", "k,m,t,f,v"},
		{"t", true, true, "mal", "m,k,t,f,v"},
		{"t", true, false, "mal", "k,t,f,v"},
		{"f", false, true, "kitsu", "m,f,t,v"},
		{"t", false, false, "kitsu", "t,f,v"},
	}
	for _, c := range cases {
		if got := LegacyArtworkOrder(c.src, c.kitsu, c.mal, c.anime); got != c.want {
			t.Errorf("%+v: got %q, want %q", c, got, c.want)
		}
	}
}

func TestArtworkOrderWithImageSource(t *testing.T) {
	cases := []struct{ order, src, want string }{
		{"t,f,v", "t", "t,f,v"},         // already matches
		{"t,f,v", "f", "f,t,v"},         // Fanart.tv in front
		{"f,t,v", "t", "t,f,v"},         // Fanart.tv behind TMDB
		{"k,t,f,v", "f", "k,f,t,v"},     // Kitsu keeps its place
		{"k,m,t,f,v", "t", "k,m,t,f,v"}, // k/m after nothing: unchanged
		{"m,k,t,f,v", "f", "m,k,f,t,v"}, // k/m stay in front
		{"v,t,f", "f", "f,v,t"},         // TheTVDB first: f goes in front of it
		{"t,v", "f", "t,v"},             // Fanart.tv off stays off
		{"k,f", "t", "k,f"},             // no TMDB/TheTVDB to anchor on
		{"k,m,t", "f", "k,m,t"},         // off stays off
		{"v,k,t,f", "t", "v,k,t,f"},     // already not Fanart-first: unchanged
		{"f,k,v,t", "t", "k,v,f,t"},     // f moves right behind the first of t/v
	}
	for _, c := range cases {
		s := RenderSettings{ArtworkOrder: c.order}
		if got := ArtworkOrderWithImageSource(&s, c.src); got != c.want {
			t.Errorf("%s + image_source=%s: got %q, want %q", c.order, c.src, got, c.want)
		}
	}
}

func TestArtworkSourcesFallbackAndFanartPrimary(t *testing.T) {
	s := RenderSettings{}
	if got := s.ArtworkSources(); len(got) != 3 || got[0] != "t" {
		t.Errorf("empty order should fall back to the default, got %v", got)
	}
	for order, want := range map[string]bool{"t,f,v": false, "f,t,v": true, "k,f,t": true, "v,f": false, "f": true} {
		s.ArtworkOrder = order
		if s.FanartPrimary() != want {
			t.Errorf("%q: FanartPrimary = %v, want %v", order, !want, want)
		}
	}
}

func TestSelectFanartImageOpts_OriginalLanguageAndTextlessOnly(t *testing.T) {
	posters := []FanartPoster{
		{ID: "en", Lang: "en", Likes: "1"},
		{ID: "ja", Lang: "ja", Likes: "1"},
	}
	if p, _, _ := SelectFanartImageOpts(posters, "de", "ja", false, false, false); p.ID != "en" {
		t.Errorf("default: got %s, want en", p.ID)
	}
	if p, _, _ := SelectFanartImageOpts(posters, "de", "ja", false, true, false); p.ID != "ja" {
		t.Errorf("original first: got %s, want ja", p.ID)
	}
	if _, _, ok := SelectFanartImageOpts(posters, "de", "ja", true, false, true); ok {
		t.Error("textless only without a 00 image must find nothing")
	}
}

func TestSelectTVDBArtworkOpts(t *testing.T) {
	ja := "jpn"
	r := &TVDBRecord{IsMovie: true, Artworks: []TVDBArtwork{
		{Type: tvdbArtMoviePoster, Image: "https://artworks.thetvdb.com/en.jpg", Language: strPtr("eng"), Score: 1},
		{Type: tvdbArtMoviePoster, Image: "https://artworks.thetvdb.com/ja.jpg", Language: &ja, Score: 1},
	}}
	if got := SelectTVDBArtworkOpts(r, "poster", "de", "ja", false, false, false); got != "https://artworks.thetvdb.com/en.jpg" {
		t.Errorf("default: %q", got)
	}
	if got := SelectTVDBArtworkOpts(r, "poster", "de", "ja", false, true, false); got != "https://artworks.thetvdb.com/ja.jpg" {
		t.Errorf("original first: %q", got)
	}
	if got := SelectTVDBArtworkOpts(r, "poster", "de", "ja", true, false, true); got != "" {
		t.Errorf("textless only without untagged art: %q", got)
	}
}

func TestApplyUpdatePayload_LegacySourceFields(t *testing.T) {
	apply := func(order string, payload string) string {
		s := DefaultRenderSettings()
		s.ArtworkOrder = order
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(payload), &raw); err != nil {
			t.Fatal(err)
		}
		if err := ApplyUpdatePayload(&s, raw); err != nil {
			t.Fatal(err)
		}
		return s.ArtworkOrder
	}
	// A partial PUT that carries the stored image_source along (the free-key
	// toggle does) must not reset a list the user arranged.
	if got := apply("v,k,t", `{"image_source":"t","free_api_key_enabled":true}`); got != "v,k,t" {
		t.Errorf("same image_source reset the order to %q", got)
	}
	// A changed image_source from an old client reorders, keeping Kitsu on.
	if got := apply("k,t,f,v", `{"image_source":"f"}`); got != "k,f,t,v" {
		t.Errorf("image_source=f: got %q, want k,f,t,v", got)
	}
	// The new list always wins.
	if got := apply("t,f,v", `{"image_source":"f","artwork_order":"v,t"}`); got != "v,t" {
		t.Errorf("artwork_order in the payload: got %q", got)
	}
}

func TestArtworkOrderCacheSuffix_OnlySourcesTheKindCanUse(t *testing.T) {
	s := RenderSettings{ArtworkOrder: "k,m,t,f,v"}
	if got := ArtworkOrderCacheSuffix(&s, "poster"); got != ".aokmtfv" {
		t.Errorf("poster: %q", got)
	}
	// Kitsu/MAL serve no logos: same key as t,f,v.
	if got := ArtworkOrderCacheSuffix(&s, "logo"); got != "" {
		t.Errorf("logo: %q", got)
	}
	// Episodes come from TMDB, TheTVDB, and Kitsu; Fanart.tv and MAL don't count.
	if got := ArtworkOrderCacheSuffix(&s, "episode"); got != ".aoktv" {
		t.Errorf("episode: %q", got)
	}
	s.ArtworkOrder = "k,v,t"
	if got := ArtworkOrderCacheSuffix(&s, "logo"); got != ".aovt" {
		t.Errorf("logo with another general order: %q", got)
	}
}

// An episode's image depends on the order of TMDB, TheTVDB, and Kitsu, so
// orders that differ there must not share a cache entry. Orders that only
// move Fanart.tv or MAL keep the default key (existing entries stay valid).
func TestArtworkOrderCacheSuffix_EpisodeOrder(t *testing.T) {
	for order, want := range map[string]string{
		"t,f,v":   "",
		"f,t,v":   "",
		"t,v,f,m": "",
		"v,t":     ".aovt",
		"v,f,t":   ".aovt",
		"t":       ".aot",
		"v":       ".aov",
		"k,t,v":   ".aoktv",
		"m":       ".ao",
	} {
		s := RenderSettings{ArtworkOrder: order}
		if got := ArtworkOrderCacheSuffix(&s, "episode"); got != want {
			t.Errorf("%s: got %q, want %q", order, got, want)
		}
	}
}

// "none" (every source switched off) is a value of its own: valid alone,
// kept as it is, never the default order, and its own cache key.
func TestArtworkOrderNone(t *testing.T) {
	if err := ValidateArtworkOrder("none"); err != nil {
		t.Errorf("none: %v", err)
	}
	for _, bad := range []string{"none,t", "t,none"} {
		if err := ValidateArtworkOrder(bad); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}
	if got := NormalizeArtworkOrder(" None "); got != ArtworkOrderNone {
		t.Errorf("normalise: %q", got)
	}
	s := RenderSettings{ArtworkOrder: "none"}
	if got := s.ArtworkSources(); len(got) != 0 {
		t.Errorf("sources: %v, want none", got)
	}
	if s.ArtworkEnabled(ArtworkTMDB) {
		t.Error("TMDB must be off")
	}
	for _, kind := range []string{"poster", "logo", "backdrop", "episode"} {
		if got := ArtworkOrderCacheSuffix(&s, kind); got != ".aonone" {
			t.Errorf("%s cache suffix %q", kind, got)
		}
	}
	if got := (&APIKeySettings{ArtworkOrder: "none"}).EffectiveArtworkOrder(); got != "none" {
		t.Errorf("per-key effective order %q", got)
	}
}

// Saving drops sources the server has no key for; nothing left is "none".
func TestWithoutUnavailableArtwork(t *testing.T) {
	for _, tc := range []struct {
		order        string
		fanart, tvdb bool
		want         string
	}{
		{"t,f,v", true, true, "t,f,v"},
		{"t,f,v", false, true, "t,v"},
		{"f,v,k", false, false, "k"},
		{"f,v", false, false, "none"},
		{"none", true, true, "none"},
	} {
		if got := WithoutUnavailableArtwork(tc.order, tc.fanart, tc.tvdb); got != tc.want {
			t.Errorf("%q fanart=%v tvdb=%v: got %q, want %q", tc.order, tc.fanart, tc.tvdb, got, tc.want)
		}
	}
}

// Without a TheTVDB key an episode's walk skips TheTVDB, so orders that
// differ only there render alike and share the default key: a server
// without a key (whose saved order drops TheTVDB) keeps its cached episodes.
func TestArtworkOrderCacheSuffix_EpisodeWithoutTVDBKey(t *testing.T) {
	for order, want := range map[string]string{
		"t,f,v": "",
		"t,f":   "",
		"t":     "",
		"v,t":   "",
		"k,t":   ".aokt",
		"k,t,v": ".aokt",
		"v":     ".ao",
	} {
		s := RenderSettings{ArtworkOrder: order, TVDBUnavailable: true}
		if got := ArtworkOrderCacheSuffix(&s, "episode"); got != want {
			t.Errorf("%s: got %q, want %q", order, got, want)
		}
	}
	// Other kinds are unchanged.
	s := RenderSettings{ArtworkOrder: "t,f", TVDBUnavailable: true}
	if got := ArtworkOrderCacheSuffix(&s, "poster"); got != ".aotf" {
		t.Errorf("poster: got %q", got)
	}
}
