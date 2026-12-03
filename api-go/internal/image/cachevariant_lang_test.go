package image

import (
	"testing"

	"openposterdb/internal/services"
)

// The textless pass can end up with a poster in the requested language (no
// textless Fanart.tv poster), and the title logo is chosen by language, so a
// Fanart.tv-first textless poster never shares its key across languages.
func TestCacheVariant_FanartTextlessKeepsLanguage(t *testing.T) {
	for _, logo := range []bool{true, false} {
		de := &services.RenderSettings{Lang: "de", Textless: true, TitleLogo: logo}
		fr := &services.RenderSettings{Lang: "fr", Textless: true, TitleLogo: logo}
		a, b := cacheVariant("poster", de, true), cacheVariant("poster", fr, true)
		if a == b {
			t.Fatalf("logo=%v: de and fr share the variant %q", logo, a)
		}
		if a != "_f_tl_de" || b != "_f_tl_fr" {
			t.Errorf("logo=%v: got %q and %q", logo, a, b)
		}
	}
}
