package image

import (
	"testing"

	"openposterdb/internal/services"
)

// Which sources join the language rounds: Kitsu/MAL by the KitsuMALRound
// setting, every other source always.
func TestAnswersInLangRound(t *testing.T) {
	cases := []struct {
		name    string
		mode    string
		sources []string
		want    []bool
	}{
		{"top: Kitsu first joins", "", []string{"k", "t"}, []bool{true, true}},
		{"top: Kitsu below TMDB waits", services.KitsuMALTop, []string{"t", "k"}, []bool{true, false}},
		{"top: Kitsu and MAL at the top both join", services.KitsuMALTop, []string{"k", "m", "t"}, []bool{true, true, true}},
		{"top: MAL below Kitsu and TMDB waits", services.KitsuMALTop, []string{"k", "t", "m"}, []bool{true, true, false}},
		{"all: ranked anywhere", services.KitsuMALAll, []string{"t", "k"}, []bool{true, true}},
		{"last: even ranked first", services.KitsuMALLast, []string{"k", "t"}, []bool{false, true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := services.DefaultRenderSettings()
			s.KitsuMALRound = c.mode
			p := ServeParams{Settings: &s}
			for i := range c.sources {
				if got := p.answersInLangRound(c.sources, i); got != c.want[i] {
					t.Errorf("sources %v, index %d: got %v, want %v", c.sources, i, got, c.want[i])
				}
			}
		})
	}
}

// Unknown values fall back to the default; matching ignores case.
func TestKitsuMALRound_ParseDefaults(t *testing.T) {
	if services.ParseKitsuMALRound("bogus") != services.KitsuMALTop || services.ParseKitsuMALRound("ALL") != services.KitsuMALAll {
		t.Fatal("ParseKitsuMALRound: unknown -> top, case-insensitive")
	}
}
