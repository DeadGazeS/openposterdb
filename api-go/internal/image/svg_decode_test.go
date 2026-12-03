package image

import "testing"

// TMDB serves some logos as SVG (often its best-quality version): they are
// rasterized instead of failing with "unknown format" (a 500 for the logo).
func TestDecodeImage_SVGLogo(t *testing.T) {
	svg := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="400" height="100" viewBox="0 0 400 100">
  <rect x="0" y="0" width="400" height="100" fill="#ff0000"/>
</svg>`)
	img, err := decodeImage(svg)
	if err != nil {
		t.Fatalf("SVG logo: %v", err)
	}
	b := img.Bounds()
	if b.Dx() < 1000 || b.Dx() > svgLogoMaxSide || b.Dy()*4 < b.Dx()-8 || b.Dy()*4 > b.Dx()+8 {
		t.Errorf("rasterized to %dx%d, want a 4:1 image up to %d px wide", b.Dx(), b.Dy(), svgLogoMaxSide)
	}
	r, g, _, a := img.At(b.Dx()/2, b.Dy()/2).RGBA()
	if r>>8 < 240 || g>>8 > 15 || a>>8 < 250 {
		t.Errorf("centre pixel %v, want opaque red", img.At(b.Dx()/2, b.Dy()/2))
	}
}

// Leading whitespace and a viewBox without width/height still count as SVG.
func TestDecodeImage_SVGViewBoxOnly(t *testing.T) {
	svg := []byte("\n  <svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 200 100\"><circle cx=\"100\" cy=\"50\" r=\"40\" fill=\"#fff\"/></svg>")
	img, err := decodeImage(svg)
	if err != nil {
		t.Fatalf("viewBox-only SVG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 2*b.Dy() {
		t.Errorf("rasterized to %v, want 2:1", b)
	}
}

func TestDecodeImage_NotAnImageStillFails(t *testing.T) {
	if _, err := decodeImage([]byte("<html><body>error page</body></html>")); err == nil {
		t.Error("an HTML error page must not decode")
	}
}
