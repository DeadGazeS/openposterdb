package services

import "testing"

func TestTitleLogoOnlyOnTextlessPosters(t *testing.T) {
	s := DefaultRenderSettings()
	s.TitleLogo = true
	if s.TitleLogoActive("poster") {
		t.Error("title logo without textless must stay off")
	}
	s.Textless = true
	if !s.TitleLogoActive("poster") {
		t.Error("textless poster with the option on must get the logo")
	}
	for _, kind := range []string{"logo", "backdrop", "episode"} {
		if s.TitleLogoActive(kind) || TitleLogoCacheSuffix(&s, kind) != "" {
			t.Errorf("%s must never get a title logo", kind)
		}
	}
	if TitleLogoCacheSuffix(&s, "poster") == "" {
		t.Error("an active title logo must be part of the cache key")
	}
	s.TitleLogo = false
	if TitleLogoCacheSuffix(&s, "poster") != "" {
		t.Error("an inactive title logo must not change the cache key")
	}
}
