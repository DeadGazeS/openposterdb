package image

import "testing"

// An SVG logo is rasterized once: every later render of a poster with the same
// logo reuses the raster instead of drawing it again at 2000 px.
func TestDecodeImage_SVGRasterIsReused(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="50"><rect width="200" height="50" fill="#fff"/></svg>`)
	a, err := decodeImage(svg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := decodeImage(svg)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Error("the same SVG was rasterized twice")
	}
	if a.Bounds().Dx() != svgLogoMaxSide {
		t.Errorf("raster width %d, want %d", a.Bounds().Dx(), svgLogoMaxSide)
	}
}
