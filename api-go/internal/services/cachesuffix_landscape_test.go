package services

import (
	"slices"
	"testing"
)

func TestLandscapeCacheKey_DiffersFromBackdropAndByLanguage(t *testing.T) {
	s := DefaultRenderSettings()
	s.Lang = "en"
	b := SettingsCacheSuffixWithRatings(&s, "backdrop", nil, "")
	l := SettingsCacheSuffixWithRatings(&s, "landscape", nil, "")
	s.Lang = "de"
	lDe := SettingsCacheSuffixWithRatings(&s, "landscape", nil, "")
	bDe := SettingsCacheSuffixWithRatings(&s, "backdrop", nil, "")
	if b == l || l == lDe {
		t.Fatalf("keys collide: %q %q %q", b, l, lDe)
	}
	// A backdrop falls back to one in the request language when the title has
	// none without text (SelectBackdrop): another language gets its own key.
	// English keeps the key it had.
	if b == bDe {
		t.Fatalf("backdrop key the same for en and de: %q", b)
	}
	s.Lang = ""
	if bNone := SettingsCacheSuffixWithRatings(&s, "backdrop", nil, ""); bNone != b {
		t.Fatalf("English backdrop key changed: %q vs %q", b, bNone)
	}
	s.Lang = "de"
	s.OriginalLangFirst = true
	if olf := SettingsCacheSuffixWithRatings(&s, "landscape", nil, ""); olf == lDe {
		t.Fatalf("original_lang_first not in the landscape key: %q", olf)
	}
	if bOlf := SettingsCacheSuffixWithRatings(&s, "backdrop", nil, ""); bOlf != bDe {
		t.Fatalf("original_lang_first changed the backdrop key: %q vs %q", bOlf, bDe)
	}
}

// Each landscape setting is in the landscape key; the backdrop ones are not.
func TestLandscapeCacheKey_UsesLandscapeValues(t *testing.T) {
	base := DefaultRenderSettings()
	key := func(s RenderSettings) string { return SettingsCacheSuffix(&s, "landscape", nil) }
	ref := key(base)
	for name, mut := range map[string]func(*RenderSettings){
		"badge_style":     func(s *RenderSettings) { s.LandscapeBadgeStyle = BadgeStyleValueTB },
		"label_style":     func(s *RenderSettings) { s.LandscapeLabelStyle = LabelStyleText },
		"badge_direction": func(s *RenderSettings) { s.LandscapeBadgeDirection = BadgeDirectionVertical },
		"layout":          func(s *RenderSettings) { s.LandscapeLayout = DefaultLayout("poster") },
		"text_size":       func(s *RenderSettings) { s.LandscapeTextSize = 150 },
		"badge_size":      func(s *RenderSettings) { s.LandscapeBadgeSize = 150 },
		"badge_width":     func(s *RenderSettings) { s.LandscapeBadgeWidth = 150 },
		"badge_height":    func(s *RenderSettings) { s.LandscapeBadgeHeight = 150 },
		"logo_size":       func(s *RenderSettings) { s.LandscapeLogoSize = 150 },
		"badge_shape":     func(s *RenderSettings) { s.LandscapeBadgeShape = BadgeShapePill },
		"badge_alpha":     func(s *RenderSettings) { s.LandscapeBadgeAlpha = 10 },
		"edge_inset":      func(s *RenderSettings) { s.LandscapeEdgeInsetX = 33 },
		"ratings_limit":   func(s *RenderSettings) { s.LandscapeRatingsLimit = 1 },
	} {
		s := base
		mut(&s)
		if key(s) == ref {
			t.Errorf("landscape %s not in the key", name)
		}
	}
	s := base
	s.BackdropBadgeSize, s.BackdropEdgeInsetX, s.BackdropLayout = 150, 33, DefaultLayout("poster")
	if key(s) != ref {
		t.Error("backdrop settings changed the landscape key")
	}
}

func TestImageSize_LandscapeLikeBackdrop(t *testing.T) {
	if _, err := ValidateImageSize("small", "landscape"); err != nil {
		t.Fatalf("small for landscape: %v", err)
	}
	for _, sz := range []ImageSize{ImageSizeSmall, ImageSizeMedium, ImageSizeLarge, ImageSizeVeryLarge} {
		if sz.BadgeScale("landscape") != sz.BadgeScale("backdrop") {
			t.Errorf("%v: badge scale differs", sz)
		}
	}
}

func TestRenderedSubdirs_Landscape(t *testing.T) {
	if renderedSubdirs["landscapes"] != "a" {
		t.Error("cache cap: landscapes not a rendered subdir")
	}
	if !slices.Contains(renderSubdirs, "landscapes") {
		t.Error("upgrade sweep: landscapes missing")
	}
	dir := t.TempDir()
	if err := WriteCache(dir+"/landscapes/imdb/tt1_a_t.jpg", []byte("x")); err != nil {
		t.Fatal(err)
	}
	staged, err := StageCacheForClear(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(staged) != 1 {
		t.Fatalf("clear staging: landscapes not staged (%v)", staged)
	}
}
