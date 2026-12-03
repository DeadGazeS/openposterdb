package services

import (
	"context"
	"fmt"
	"strings"
)

type tmdbTranslations struct {
	Translations []struct {
		Iso639_1  string `json:"iso_639_1"`
		Iso3166_1 string `json:"iso_3166_1"`
		Data      struct {
			Title string `json:"title"` // movies
			Name  string `json:"name"`  // series
		} `json:"data"`
	} `json:"translations"`
}

// TitleInLanguageCtx returns the title TMDB has in lang (region match first,
// then the language alone); "" when it has none. A title without that
// translation is not an error. Answers are cached with the image lists.
func (c *TmdbClient) TitleInLanguageCtx(ctx context.Context, mediaType string, tmdbID uint64, lang string) (string, error) {
	base := LangBase(lang)
	if base == "" || tmdbID == 0 {
		return "", nil
	}
	path := fmt.Sprintf("/%s/%d/translations", mediaType, tmdbID)
	var tr *tmdbTranslations
	if c.images != nil {
		if v, ok := upstreamGet(c.images, path); ok {
			tr = v.(*tmdbTranslations)
		}
	}
	if tr == nil {
		gen := upstreamGenNow()
		tr = &tmdbTranslations{}
		if err := c.GetCtx(ctx, path, nil, tr); err != nil {
			return "", err
		}
		if c.images != nil {
			upstreamSet(c.images, path, gen, tr)
		}
	}
	region := LangRegion(lang)
	var byLang string
	for _, t := range tr.Translations {
		title := strings.TrimSpace(t.Data.Title)
		if title == "" {
			title = strings.TrimSpace(t.Data.Name)
		}
		if title == "" || t.Iso639_1 != base {
			continue
		}
		if region != "" && strings.EqualFold(t.Iso3166_1, region) {
			return title, nil
		}
		if byLang == "" {
			byLang = title
		}
	}
	return byLang, nil
}
