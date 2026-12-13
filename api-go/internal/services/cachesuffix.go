package services

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"
)

// --- Cache key suffix construction ---

// RenderEpoch versions the render output. Bump it whenever a change alters
// the pixels of an existing render (blur, artwork selection, badge drawing):
// the key changes, so new requests miss, and the "render_epoch_<n>" upgrade
// deletes the renders of older epochs on the next boot. 0 adds no token.
const RenderEpoch = 2 // 2: backdrops and landscapes cropped to exactly 16:9

// RenderEpochCacheSuffix returns the ".re<n>" token of the current epoch.
func RenderEpochCacheSuffix() string {
	if RenderEpoch == 0 {
		return ""
	}
	return fmt.Sprintf(".re%d", RenderEpoch)
}

func BadgeStyleCacheSuffix(style string) string {
	return ".s" + style
}

func LabelStyleCacheSuffix(style string) string {
	return ".l" + style
}

func BadgeDirectionCacheSuffix(dir string) string {
	return ".d" + dir
}

// LayoutCacheSuffix returns a short stable token for an image layout. The
// default layout for the kind adds no token so existing cache keys stay stable.
func LayoutCacheSuffix(layout *ImageLayout, kind string) string {
	def := DefaultLayout(kind)
	if layout != nil && layoutEqual(layout, &def) {
		return ""
	}
	return ".ly" + layoutToken(layout)
}

func layoutEqual(a, b *ImageLayout) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Top != b.Top || a.Right != b.Right || a.Bottom != b.Bottom || a.Left != b.Left {
		return false
	}
	return sameStrings(a.Order, b.Order) && a.IsEven() == b.IsEven()
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func layoutToken(l *ImageLayout) string {
	if l == nil {
		return ""
	}
	h := sha256.New()
	for _, side := range SideNames {
		slot := l.SideSlot(side)
		if slot == nil {
			continue
		}
		fmt.Fprintf(h, "%s:%d:%d:%s;", side, slot.PerRow, slot.Rows, slot.Start)
	}
	fmt.Fprintf(h, "o:%s", l.FillOrder())
	// Sides the stored order leaves out used to stay empty; they fill now, so
	// such a layout gets a new token. Only when they hold badges: others
	// render as before and keep theirs.
	if u := l.unlistedFilledSides(); len(u) > 0 {
		fmt.Fprintf(h, ";u:%s", strings.Join(u, ","))
	}
	if l.IsEven() {
		// Only when set: other tokens stay. "2": the spread changed (a full
		// side's share goes round the others again), so renders of the first
		// even distribution aren't served for the new one.
		fmt.Fprint(h, ";d:even2")
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:8]
}

func BadgeShapeCacheSuffix(shape string) string {
	return ".sh" + shape
}

func BadgeAlphaCacheSuffix(alpha int32) string {
	return fmt.Sprintf(".ba%d", alpha)
}

func EdgeInsetCacheSuffix(insetX, insetY int32) string {
	insetX = ClampEdgeInset(insetX)
	insetY = ClampEdgeInset(insetY)
	var out string
	if insetX > 0 {
		out += fmt.Sprintf(".eh%d", insetX)
	}
	if insetY > 0 {
		out += fmt.Sprintf(".ev%d", insetY)
	}
	return out
}

func ImageSizeCacheSuffix(size *string) string {
	if size == nil {
		return ".zm"
	}
	s := ParseImageSize(*size)
	return s.CacheSuffix()
}

func SettingsCacheSuffix(settings *RenderSettings, kind string, imageSizeStr *string) string {
	var ratingsSuffix string
	switch kind {
	case "poster":
		ratingsSuffix = RatingsCacheSuffix(settings.RatingsOrder, settings.RatingsExclude, settings.RatingsLimit)
	case "logo":
		ratingsSuffix = RatingsCacheSuffix(settings.RatingsOrder, settings.RatingsExclude, settings.LogoRatingsLimit)
	case "backdrop":
		ratingsSuffix = RatingsCacheSuffix(settings.RatingsOrder, settings.RatingsExclude, settings.BackdropRatingsLimit)
	case "landscape":
		ratingsSuffix = RatingsCacheSuffix(settings.RatingsOrder, settings.RatingsExclude, settings.LandscapeRatingsLimit)
	case "episode":
		ratingsSuffix = RatingsCacheSuffix(settings.RatingsOrder, settings.RatingsExclude, settings.EpisodeRatingsLimit)
	}
	return SettingsCacheSuffixWithRatings(settings, kind, imageSizeStr, ratingsSuffix)
}

func SettingsCacheSuffixWithRatings(settings *RenderSettings, kind string, imageSizeStr *string, ratingsSuffix string) string {
	isSuffix := ImageSizeCacheSuffix(imageSizeStr)

	var result string
	switch kind {
	case "poster":
		bs := BadgeStyleCacheSuffix(string(settings.PosterBadgeStyle.ForShape(settings.PosterBadgeShape)))
		ls := LabelStyleCacheSuffix(string(settings.PosterLabelStyle))
		bd := BadgeDirectionCacheSuffix(string(settings.PosterBadgeDirection))
		ly := LayoutCacheSuffix(&settings.PosterLayout, "poster")
		ts := ScaleCacheSuffix("ts", settings.PosterTextSize)
		bsz := ScaleCacheSuffix("bz", settings.PosterBadgeSize)
		bw := ScaleCacheSuffix("bw", settings.PosterBadgeWidth)
		bh := ScaleCacheSuffix("bh", settings.PosterBadgeHeight)
		lgs := ScaleCacheSuffix("ls", settings.PosterLogoSize)
		shp := BadgeShapeCacheSuffix(string(settings.PosterBadgeShape))
		bgd := BadgeAlphaCacheSuffix(int32(settings.PosterBadgeAlpha))
		fit := settings.PosterFit.CacheSuffix()
		result = ratingsSuffix + bs + ls + bd + ly + ts + bsz + bw + bh + lgs + shp + bgd + fit + isSuffix

	case "logo":
		bs := BadgeStyleCacheSuffix(string(settings.LogoBadgeStyle.ForShape(settings.LogoBadgeShape)))
		ls := LabelStyleCacheSuffix(string(settings.LogoLabelStyle))
		ts := ScaleCacheSuffix("ts", settings.LogoTextSize)
		bsz := ScaleCacheSuffix("bz", settings.LogoBadgeSize)
		bw := ScaleCacheSuffix("bw", settings.LogoBadgeWidth)
		bh := ScaleCacheSuffix("bh", settings.LogoBadgeHeight)
		lgs := ScaleCacheSuffix("ls", settings.LogoLogoSize)
		shp := BadgeShapeCacheSuffix(string(settings.LogoBadgeShape))
		bgd := BadgeAlphaCacheSuffix(int32(settings.LogoBadgeAlpha))
		ly := LayoutCacheSuffix(&settings.LogoLayout, "logo")
		result = ratingsSuffix + bs + ls + ly + ts + bsz + bw + bh + lgs + shp + bgd + isSuffix

	case "backdrop":
		bs := BadgeStyleCacheSuffix(string(settings.BackdropBadgeStyle.ForShape(settings.BackdropBadgeShape)))
		ls := LabelStyleCacheSuffix(string(settings.BackdropLabelStyle))
		bd := BadgeDirectionCacheSuffix(string(settings.BackdropBadgeDirection))
		ly := LayoutCacheSuffix(&settings.BackdropLayout, "backdrop")
		ts := ScaleCacheSuffix("ts", settings.BackdropTextSize)
		bsz := ScaleCacheSuffix("bz", settings.BackdropBadgeSize)
		bw := ScaleCacheSuffix("bw", settings.BackdropBadgeWidth)
		bh := ScaleCacheSuffix("bh", settings.BackdropBadgeHeight)
		lgs := ScaleCacheSuffix("ls", settings.BackdropLogoSize)
		shp := BadgeShapeCacheSuffix(string(settings.BackdropBadgeShape))
		bgd := BadgeAlphaCacheSuffix(int32(settings.BackdropBadgeAlpha))
		ei := EdgeInsetCacheSuffix(settings.BackdropEdgeInsetX, settings.BackdropEdgeInsetY)
		// A title without a backdrop free of text gets one in the requested
		// language (SelectBackdrop), so the language is in the key. English
		// (the default) adds nothing: existing keys stay.
		lang := ""
		if settings.Lang != "" && settings.Lang != "en" {
			lang = ".lg" + settings.Lang
		}
		result = ratingsSuffix + bs + ls + bd + ly + ts + bsz + bw + bh + lgs + shp + bgd + ei + lang + isSuffix

	case "landscape":
		// The backdrop tokens with the landscape values, plus the language:
		// a landscape is chosen by the title's text language.
		bs := BadgeStyleCacheSuffix(string(settings.LandscapeBadgeStyle.ForShape(settings.LandscapeBadgeShape)))
		ls := LabelStyleCacheSuffix(string(settings.LandscapeLabelStyle))
		bd := BadgeDirectionCacheSuffix(string(settings.LandscapeBadgeDirection))
		ly := LayoutCacheSuffix(&settings.LandscapeLayout, "landscape")
		ts := ScaleCacheSuffix("ts", settings.LandscapeTextSize)
		bsz := ScaleCacheSuffix("bz", settings.LandscapeBadgeSize)
		bw := ScaleCacheSuffix("bw", settings.LandscapeBadgeWidth)
		bh := ScaleCacheSuffix("bh", settings.LandscapeBadgeHeight)
		lgs := ScaleCacheSuffix("ls", settings.LandscapeLogoSize)
		shp := BadgeShapeCacheSuffix(string(settings.LandscapeBadgeShape))
		bgd := BadgeAlphaCacheSuffix(int32(settings.LandscapeBadgeAlpha))
		ei := EdgeInsetCacheSuffix(settings.LandscapeEdgeInsetX, settings.LandscapeEdgeInsetY)
		lang := ".lg" + settings.Lang
		result = ratingsSuffix + bs + ls + bd + ly + ts + bsz + bw + bh + lgs + shp + bgd + ei + lang + isSuffix

	case "episode":
		bs := BadgeStyleCacheSuffix(string(settings.EpisodeBadgeStyle.ForShape(settings.EpisodeBadgeShape)))
		ls := LabelStyleCacheSuffix(string(settings.EpisodeLabelStyle))
		bd := BadgeDirectionCacheSuffix(string(settings.EpisodeBadgeDirection))
		ly := LayoutCacheSuffix(&settings.EpisodeLayout, "episode")
		ts := ScaleCacheSuffix("ts", settings.EpisodeTextSize)
		bsz := ScaleCacheSuffix("bz", settings.EpisodeBadgeSize)
		bw := ScaleCacheSuffix("bw", settings.EpisodeBadgeWidth)
		bh := ScaleCacheSuffix("bh", settings.EpisodeBadgeHeight)
		lgs := ScaleCacheSuffix("ls", settings.EpisodeLogoSize)
		shp := BadgeShapeCacheSuffix(string(settings.EpisodeBadgeShape))
		bgd := BadgeAlphaCacheSuffix(int32(settings.EpisodeBadgeAlpha))
		blur := ""
		if settings.EpisodeBlur {
			blur = ".blur"
		}
		result = ratingsSuffix + bs + ls + bd + ly + ts + bsz + bw + bh + lgs + shp + bgd + blur + isSuffix
	}
	result += RenderEpochCacheSuffix()

	// Recoloured sources affect the rendered image, so fold them into the cache
	// key. Defaults produce no token, keeping existing keys stable.
	if len(settings.Colors) > 0 {
		result += ".col" + ColorsCacheToken(settings.Colors)
	}
	// The artwork source list decides which image a title renders with. Same
	// rule: the default order (and the one image_source=f stood for) adds
	// nothing. Language order and the title logo only add a token when on.
	result += ArtworkOrderCacheSuffix(settings, kind)
	result += OriginalLangCacheSuffix(settings, kind)
	result += KitsuMALCacheSuffix(settings, kind)
	result += TitleLogoCacheSuffix(settings, kind)
	result += EpisodeNumberingCacheSuffix(settings, kind)
	return result
}

// ColorsCacheToken returns a short stable token for a set of colour overrides.
func ColorsCacheToken(colors map[string]SourceColorSet) string {
	if len(colors) == 0 {
		return ""
	}
	keys := make([]string, 0, len(colors))
	for k := range colors {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		c := colors[k]
		fmt.Fprintf(h, "%s:%s|%s|%s|%s\n", k, c.Accent, c.Value, c.Border, c.Text)
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:8]
}
