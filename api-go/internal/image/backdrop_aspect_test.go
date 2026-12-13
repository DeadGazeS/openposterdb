package image

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func solidJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 120, G: 80, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Backdrops and landscapes come out at exactly 16:9 for every image size,
// whatever the source's shape (a 1280×721 source used to give 1920×1081).
func TestRenderBackdropSync_Exact16x9(t *testing.T) {
	cases := []struct {
		name         string
		srcW, srcH   int
		targetW      uint32
		wantW, wantH int
	}{
		{"one pixel taller", 1280, 721, 1920, 1920, 1080},
		{"4:3 source", 1000, 750, 1920, 1920, 1080},
		{"wider than 16:9", 2000, 800, 1280, 1280, 720},
		{"already target size", 1920, 1080, 1920, 1920, 1080},
		{"same width, taller", 1920, 1081, 1920, 1920, 1080},
		{"large", 1280, 721, 3840, 3840, 2160},
		{"no target width keeps the source width", 1600, 1000, 0, 1600, 900},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := RenderBackdropSync(solidJPEG(t, c.srcW, c.srcH), RenderParams{TargetWidth: c.targetW, Quality: 80})
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := jpeg.DecodeConfig(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Width != c.wantW || cfg.Height != c.wantH {
				t.Errorf("got %dx%d, want %dx%d", cfg.Width, cfg.Height, c.wantW, c.wantH)
			}
		})
	}
}
