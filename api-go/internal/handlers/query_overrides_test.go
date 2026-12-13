package handlers

import (
	"testing"

	"openposterdb/internal/services"
)

// Unknown style values in the query must not reach the cache key: each
// distinct garbage value used to be a new render, disk file, and image_meta
// row (cache flood through the public free key).
func TestApplyQueryOverrides_GarbageStylesShareCacheKey(t *testing.T) {
	base := services.RenderSettings{}
	key := func(v string) map[string]string {
		out := map[string]string{}
		for _, kind := range []string{"poster", "logo", "backdrop", "landscape", "episode"} {
			q := &ImageQuery{LabelStyle: &v, BadgeShape: &v, BadgeDirection: &v, Fit: &v, ImageSource: &v, Layout: &v}
			s := applyQueryOverrides(&base, q, kind)
			out[kind] = services.SettingsCacheSuffix(s, kind, nil) + "|" + string(s.ImageSource)
		}
		return out
	}
	a, b := key("zzz-random-1"), key("zzz-random-2")
	for kind := range a {
		if a[kind] != b[kind] {
			t.Errorf("%s: garbage overrides gave different cache keys %q vs %q", kind, a[kind], b[kind])
		}
	}
}

// An invalid layout override keeps the stored layout.
func TestApplyQueryOverrides_InvalidLayoutIgnored(t *testing.T) {
	base := services.RenderSettings{PosterLayout: services.DefaultLayout("poster")}
	bad := `{"top":{"per_row":999,"rows":999,"start":"zz"}}`
	s := applyQueryOverrides(&base, &ImageQuery{Layout: &bad}, "poster")
	if got, want := services.SettingsCacheSuffix(s, "poster", nil), services.SettingsCacheSuffix(&base, "poster", nil); got != want {
		t.Errorf("invalid layout changed the cache key: %q vs %q", got, want)
	}
}

// Valid values still apply.
func TestApplyQueryOverrides_ValidStylesApply(t *testing.T) {
	base := services.RenderSettings{}
	ls, sh, dir, fit, src := "t", "p", "v", "cover", "f"
	s := applyQueryOverrides(&base, &ImageQuery{LabelStyle: &ls, BadgeShape: &sh, BadgeDirection: &dir, Fit: &fit, ImageSource: &src}, "poster")
	if s.PosterLabelStyle != services.LabelStyleText || s.PosterBadgeShape != services.BadgeShapePill ||
		s.PosterBadgeDirection != services.BadgeDirectionVertical || s.PosterFit != services.PosterFitCover ||
		s.ImageSource != services.ImageSourceFanart {
		t.Errorf("valid overrides not applied: %+v", s)
	}
}

// Unprefixed overrides hit the landscape settings on the landscape route,
// edge insets included, and leave backdrop alone.
func TestQueryOverrides_Landscape(t *testing.T) {
	base := services.DefaultRenderSettings()
	style, y, alpha := "h", int32(10), int32(30)
	s := applyQueryOverrides(&base, &ImageQuery{BadgeStyle: &style, EdgeInsetY: &y, BadgeAlpha: &alpha}, "landscape")
	if s.LandscapeBadgeStyle != services.BadgeStyleLogoLeftValueRight || s.LandscapeEdgeInsetY != 10 || s.LandscapeBadgeAlpha != 30 {
		t.Fatalf("landscape overrides not applied: style %q inset %d alpha %d", s.LandscapeBadgeStyle, s.LandscapeEdgeInsetY, s.LandscapeBadgeAlpha)
	}
	if s.BackdropBadgeStyle != base.BackdropBadgeStyle || s.BackdropEdgeInsetY != base.BackdropEdgeInsetY || s.BackdropBadgeAlpha != base.BackdropBadgeAlpha {
		t.Fatal("backdrop touched by a landscape override")
	}
	// Edge insets still apply to backdrop on the backdrop route.
	if b := applyQueryOverrides(&base, &ImageQuery{EdgeInsetY: &y}, "backdrop"); b.BackdropEdgeInsetY != 10 || b.LandscapeEdgeInsetY != base.LandscapeEdgeInsetY {
		t.Fatalf("backdrop edge inset: backdrop %d landscape %d", b.BackdropEdgeInsetY, b.LandscapeEdgeInsetY)
	}
}

// Legacy v1.3 placement (position / split) has no landscape mapping: it leaves the
// stored landscape layout alone.
func TestQueryOverrides_LandscapeIgnoresLegacyPosition(t *testing.T) {
	base := services.DefaultRenderSettings()
	base.LandscapeLayout = services.UnmarshalLayout(`{"left":{"per_row":2,"rows":1,"start":"t"},"order":["left"]}`, nil)
	pos := "bl"
	s := applyQueryOverrides(&base, &ImageQuery{Position: &pos}, "landscape")
	if s.LandscapeLayout.Left != base.LandscapeLayout.Left || s.LandscapeLayout.Bottom != base.LandscapeLayout.Bottom {
		t.Errorf("legacy position changed the landscape layout: %+v", s.LandscapeLayout)
	}
}
