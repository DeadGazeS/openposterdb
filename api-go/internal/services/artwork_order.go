package services

import (
	"fmt"
	"strings"
)

// Artwork sources, as the letters stored in the artwork_order setting.
const (
	ArtworkKitsu  = "k"
	ArtworkMAL    = "m"
	ArtworkTMDB   = "t"
	ArtworkFanart = "f"
	ArtworkTVDB   = "v"
)

// DefaultArtworkOrder is the order a fresh install uses: TMDB first, then
// Fanart.tv, then TheTVDB. Kitsu and MAL are off.
const DefaultArtworkOrder = "t,f,v"

// ArtworkOrderNone is the stored value with every source switched off: image
// requests get an error image saying so. ("" means the default order.)
const ArtworkOrderNone = "none"

func isArtworkOrderNone(s string) bool {
	return strings.EqualFold(strings.TrimSpace(s), ArtworkOrderNone)
}

var artworkSourceLetters = map[string]bool{
	ArtworkKitsu: true, ArtworkMAL: true, ArtworkTMDB: true, ArtworkFanart: true, ArtworkTVDB: true,
}

// ParseArtworkOrder returns the enabled sources of an artwork_order value in
// order. Separators are commas or spaces; unknown letters and repeats are
// dropped. A source that is not listed is switched off.
func ParseArtworkOrder(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, tok := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if !artworkSourceLetters[tok] || seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out
}

// NormalizeArtworkOrder rewrites an artwork_order value in its stored form
// ("t,f,v", or "none"); "" when it names no source.
func NormalizeArtworkOrder(s string) string {
	if isArtworkOrderNone(s) {
		return ArtworkOrderNone
	}
	return strings.Join(ParseArtworkOrder(s), ",")
}

// WithoutUnavailableArtwork drops Fanart.tv and TheTVDB from an order when the
// server has no key for them, as a save does: they stay off after a key is
// added. Nothing left is ArtworkOrderNone.
func WithoutUnavailableArtwork(order string, fanartAvailable, tvdbAvailable bool) string {
	if isArtworkOrderNone(order) {
		return ArtworkOrderNone
	}
	var kept []string
	for _, o := range ParseArtworkOrder(order) {
		if (o == ArtworkFanart && !fanartAvailable) || (o == ArtworkTVDB && !tvdbAvailable) {
			continue
		}
		kept = append(kept, o)
	}
	if len(kept) == 0 {
		return ArtworkOrderNone
	}
	return strings.Join(kept, ",")
}

// ValidateArtworkOrder rejects unknown sources and a list naming no source
// (stored empty, it would mean the default order; every source off is
// ArtworkOrderNone, which is valid on its own). Any combination is
// allowed, Kitsu/MAL only included: a title the listed sources have nothing
// for gets an error image saying so.
func ValidateArtworkOrder(s string) error {
	if isArtworkOrderNone(s) {
		return nil // every source off: allowed, requests get an error image
	}
	for _, tok := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if !artworkSourceLetters[tok] {
			return fmt.Errorf("invalid artwork_order %q: sources are k (Kitsu), m (MAL), t (TMDB), f (Fanart.tv), v (TheTVDB)", tok)
		}
	}
	if len(ParseArtworkOrder(s)) == 0 {
		return fmt.Errorf("invalid artwork_order: at least one source must be on")
	}
	return nil
}

// LegacyArtworkOrder maps the old settings (image_source t/f, use_kitsu,
// use_mal, anime_artwork id/kitsu/mal) onto an artwork order. image_source=t
// is TMDB then Fanart.tv then TheTVDB, image_source=f puts Fanart.tv first.
// Kitsu and MAL go in front only when anime_artwork asked for them (kitsu or
// mal, and only the ones whose checkbox is on); the old default "id" (match the
// ID) never used them for IMDb/TMDB/TVDB ids, whatever the checkboxes say
// (per-key rows carry use_kitsu=1, use_mal=1 as column defaults).
func LegacyArtworkOrder(imageSource string, useKitsu, useMAL bool, animeArtwork string) string {
	order := []string{ArtworkTMDB, ArtworkFanart, ArtworkTVDB}
	if ParseImageSource(imageSource).IsFanart() {
		order = []string{ArtworkFanart, ArtworkTMDB, ArtworkTVDB}
	}
	var anime []string
	switch ParseAnimeArtwork(animeArtwork) {
	case AnimeArtworkKitsu:
		if useKitsu {
			anime = append(anime, ArtworkKitsu)
		}
		if useMAL {
			anime = append(anime, ArtworkMAL)
		}
	case AnimeArtworkMAL:
		if useMAL {
			anime = append(anime, ArtworkMAL)
		}
		if useKitsu {
			anime = append(anime, ArtworkKitsu)
		}
	}
	return strings.Join(append(anime, order...), ",")
}

// ArtworkOrderWithImageSource applies an old image_source value (t / f) to
// the settings' order. Every position and the on/off set stay; only Fanart.tv
// moves relative to TMDB and TheTVDB: "f" puts it in front of them, "t" right
// behind the first of them. A value that already matches changes nothing, and
// a switched-off Fanart.tv stays off.
func ArtworkOrderWithImageSource(s *RenderSettings, imageSource string) string {
	order := s.ArtworkSources()
	wantFanart := ParseImageSource(imageSource).IsFanart()
	if s.FanartPrimary() == wantFanart || !s.ArtworkEnabled(ArtworkFanart) {
		return strings.Join(order, ",")
	}
	rest := make([]string, 0, len(order))
	for _, o := range order {
		if o != ArtworkFanart {
			rest = append(rest, o)
		}
	}
	at := -1
	for i, o := range rest {
		if o == ArtworkTMDB || o == ArtworkTVDB {
			at = i
			break
		}
	}
	if at < 0 {
		return strings.Join(order, ",")
	}
	if !wantFanart {
		at++
	}
	out := append(rest[:at:at], append([]string{ArtworkFanart}, rest[at:]...)...)
	return strings.Join(out, ",")
}

// ArtworkSources returns the enabled artwork sources in order (the default
// order when the setting holds none).
func (s *RenderSettings) ArtworkSources() []string {
	if isArtworkOrderNone(s.ArtworkOrder) {
		return nil
	}
	if o := ParseArtworkOrder(s.ArtworkOrder); len(o) > 0 {
		return o
	}
	return ParseArtworkOrder(DefaultArtworkOrder)
}

// ArtworkOrderValue is the order in its stored form: the sources in order,
// or ArtworkOrderNone when every source is off.
func (s *RenderSettings) ArtworkOrderValue() string {
	if isArtworkOrderNone(s.ArtworkOrder) {
		return ArtworkOrderNone
	}
	return strings.Join(s.ArtworkSources(), ",")
}

// ArtworkEnabled reports whether a source is switched on.
func (s *RenderSettings) ArtworkEnabled(source string) bool {
	for _, o := range s.ArtworkSources() {
		if o == source {
			return true
		}
	}
	return false
}

// FanartPrimary reports whether Fanart.tv comes before TMDB and TheTVDB; the
// cache key's variant follows it.
func (s *RenderSettings) FanartPrimary() bool {
	for _, o := range s.ArtworkSources() {
		switch o {
		case ArtworkFanart:
			return true
		case ArtworkTMDB, ArtworkTVDB:
			return false
		}
	}
	return false
}

// ArtworkOrderCacheSuffix folds the artwork order into the cache key. The two
// orders the old image_source setting could express (t,f,v and f,t,v) add
// nothing — the key's variant already tells them apart — so existing keys stay
// valid; any other order gets a token.
//
// Only sources that can serve the kind count, so reordering the others leaves
// those keys alone: Kitsu/MAL have no logos; episodes come from TMDB, TheTVDB
// and Kitsu only (no Fanart.tv or MAL; TheTVDB only with a key), and the
// default order adds nothing for them either. Every source off ("none") is a
// token for every kind.
func ArtworkOrderCacheSuffix(s *RenderSettings, kind string) string {
	if isArtworkOrderNone(s.ArtworkOrder) {
		return ".aonone"
	}
	order := s.ArtworkSources()
	if kind == "episode" {
		var ep []string
		for _, o := range order {
			if o == ArtworkTMDB || o == ArtworkKitsu || o == ArtworkTVDB && !s.TVDBUnavailable {
				ep = append(ep, o)
			}
		}
		def := ArtworkTMDB + "," + ArtworkTVDB
		if s.TVDBUnavailable {
			def = ArtworkTMDB
		}
		if strings.Join(ep, ",") == def {
			return ""
		}
		return ".ao" + strings.Join(ep, "")
	}
	if kind == "logo" {
		general := order[:0:0]
		for _, o := range order {
			if o != ArtworkKitsu && o != ArtworkMAL {
				general = append(general, o)
			}
		}
		order = general
	}
	joined := strings.Join(order, ",")
	if joined == DefaultArtworkOrder || joined == "f,t,v" {
		return ""
	}
	return ".ao" + strings.Join(order, "")
}

// --- Title logo on textless posters ---

const (
	TitleLogoAuto   = "auto"
	TitleLogoTop    = "top"
	TitleLogoCentre = "centre"
	// titleLogoCenterLegacy is the American spelling, still accepted from
	// saved URLs and settings; it reads as TitleLogoCentre.
	titleLogoCenterLegacy = "center"
	TitleLogoBottom       = "bottom"

	TitleLogoMinSize     = 40
	TitleLogoMaxSize     = 90
	TitleLogoDefaultSize = 70
)

// ParseTitleLogoPosition maps "center" to "centre" and anything unknown to
// "auto". The cache token is the first letter, so both spellings share it.
func ParseTitleLogoPosition(s string) string {
	switch v := strings.ToLower(s); v {
	case TitleLogoTop, TitleLogoCentre, TitleLogoBottom:
		return v
	case titleLogoCenterLegacy:
		return TitleLogoCentre
	}
	return TitleLogoAuto
}

// ClampTitleLogoSize keeps the logo width between 40 and 90 % of the poster.
func ClampTitleLogoSize(v int32) int32 {
	if v < TitleLogoMinSize {
		return TitleLogoMinSize
	}
	if v > TitleLogoMaxSize {
		return TitleLogoMaxSize
	}
	return v
}

// TitleLogoActive reports whether a textless poster gets its title logo.
func (s *RenderSettings) TitleLogoActive(kind string) bool {
	return kind == "poster" && s.Textless && s.TitleLogo
}

// OriginalLangCacheSuffix and TitleLogoCacheSuffix add a token only when the
// option is on, so existing keys stay valid. The language order applies to
// the kinds with language rounds: posters, logos, and landscapes.
func OriginalLangCacheSuffix(s *RenderSettings, kind string) string {
	if s.OriginalLangFirst && (kind == "poster" || kind == "logo" || kind == "landscape") {
		return ".olf"
	}
	return ""
}

// Kitsu/MAL round options (RenderSettings.KitsuMALRound).
const (
	KitsuMALTop  = "top"
	KitsuMALAll  = "all"
	KitsuMALLast = "last"
)

// ParseKitsuMALRound maps anything unknown (and "") to the default, KitsuMALTop.
func ParseKitsuMALRound(s string) string {
	switch strings.ToLower(s) {
	case KitsuMALAll, KitsuMALLast:
		return strings.ToLower(s)
	}
	return KitsuMALTop
}

// KitsuMALCacheSuffix adds a token only for the non-default options, and only
// for kinds with language rounds, so existing keys stay valid.
func KitsuMALCacheSuffix(s *RenderSettings, kind string) string {
	if kind != "poster" && kind != "logo" {
		return ""
	}
	switch ParseKitsuMALRound(s.KitsuMALRound) {
	case KitsuMALAll:
		return ".kmra"
	case KitsuMALLast:
		return ".kmrl"
	}
	return ""
}

func TitleLogoCacheSuffix(s *RenderSettings, kind string) string {
	if !s.TitleLogoActive(kind) {
		return ""
	}
	suffix := fmt.Sprintf(".tl%s%d", ParseTitleLogoPosition(s.TitleLogoPosition)[:1], ClampTitleLogoSize(s.TitleLogoSize))
	if s.TitleLogoKitsuMAL {
		suffix += "k" // Kitsu/MAL posters may carry the logo too
	}
	return suffix
}
