package services

import (
	"strconv"
	"strings"
)

// Language rounds: the artwork walk asks every source for one language at a
// time (see image.fetchBaseArtworkEx). The selectors below return an image
// tagged with exactly that language, or nothing; untagged and "any" images are
// left to the walk's last round.

// SelectTmdbImageInLang returns the best TMDB image tagged lang: a
// language+region match first (pt-BR), then the language alone. nil without
// one. Ranking within a tier is bestImage's (aspect ratio, then votes).
func SelectTmdbImageInLang(images []TmdbImage, lang string, hasTargetRatio bool) *TmdbImage {
	base := LangBase(lang)
	if base == "" {
		return nil
	}
	if region := LangRegion(lang); region != "" {
		if img := bestImage(images, func(i *TmdbImage) bool {
			return imageLang(i) == base && i.Iso3166_1 != nil && strings.EqualFold(*i.Iso3166_1, region)
		}, hasTargetRatio); img != nil {
			return img
		}
	}
	return bestImage(images, func(i *TmdbImage) bool { return imageLang(i) == base }, hasTargetRatio)
}

// TmdbMainImageInLang returns the title's main image (TMDB's poster_path)
// when the list tags it lang: within a language round it is preferred over
// the top-voted image, as the main poster was before the rounds. nil when the
// main image is unknown, untagged, or in another language (or region, when
// lang names one).
func TmdbMainImageInLang(images []TmdbImage, mainPath *string, lang string) *TmdbImage {
	base := LangBase(lang)
	if mainPath == nil || *mainPath == "" || base == "" {
		return nil
	}
	region := LangRegion(lang)
	for i := range images {
		img := &images[i]
		if img.FilePath != *mainPath || imageLang(img) != base {
			continue
		}
		if region != "" && (img.Iso3166_1 == nil || !strings.EqualFold(*img.Iso3166_1, region)) {
			return nil
		}
		return img
	}
	return nil
}

// SelectFanartImageInLang returns the most liked Fanart.tv image tagged lang
// (the exact tag, then its base language); nil without one.
func SelectFanartImageInLang(posters []FanartPoster, lang string) *FanartPoster {
	for _, l := range []string{lang, LangBase(lang)} {
		if l == "" {
			continue
		}
		var best *FanartPoster
		var bestLikes int64
		for i := range posters {
			if posters[i].Lang != l {
				continue
			}
			likes := parseLikes(posters[i].Likes)
			if best == nil || likes > bestLikes {
				best, bestLikes = &posters[i], likes
			}
		}
		if best != nil {
			return best
		}
	}
	return nil
}

// SelectTVDBArtworkInLang returns the highest scored TheTVDB poster, logo, or
// background ("backdrop", a landscape's language round) tagged lang
// (Portuguese counts for both of its tags); "" without one. Untagged art is
// left to the walk's last round.
func SelectTVDBArtworkInLang(r *TVDBRecord, kind, lang string) string {
	if r == nil {
		return ""
	}
	var artType int
	switch kind {
	case "poster":
		artType = tvdbArtSeriesPoster
		if r.IsMovie {
			artType = tvdbArtMoviePoster
		}
	case "logo":
		artType = tvdbArtSeriesLogo
		if r.IsMovie {
			artType = tvdbArtMovieLogo
		}
	case "backdrop":
		artType = tvdbArtSeriesBackground
		if r.IsMovie {
			artType = tvdbArtMovieBackground
		}
	default:
		return ""
	}
	code := TVDBLanguage(lang)
	codes := []string{code}
	switch code {
	case "por":
		codes = append(codes, "pt")
	case "pt":
		codes = append(codes, "por")
	}
	var pick *TVDBArtwork
	for i := range r.Artworks {
		a := &r.Artworks[i]
		// Movies file backgrounds under the series type (3) too, as in
		// SelectTVDBArtworkOpts.
		typeOK := a.Type == artType || (kind == "backdrop" && r.IsMovie && a.Type == tvdbArtSeriesBackground)
		if !typeOK || !strings.HasPrefix(a.Image, "https://") || a.Language == nil {
			continue
		}
		match := false
		for _, c := range codes {
			match = match || *a.Language == c
		}
		if match && (pick == nil || a.Score > pick.Score) {
			pick = a
		}
	}
	if pick == nil {
		return ""
	}
	return pick.Image
}

func parseLikes(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}
