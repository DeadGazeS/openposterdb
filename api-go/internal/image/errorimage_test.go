package image

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	apperr "openposterdb/internal/errors"
	"openposterdb/internal/services"
)

func TestErrorImage_Sizes(t *testing.T) {
	loadTestFont(t)
	cases := []struct {
		kind string
		w, h int
	}{
		{"poster", 580, 870},
		{"backdrop", 1920, 1080},
		{"episode", 780, 438},
	}
	for _, c := range cases {
		b, ct := ErrorImage(c.kind, "No poster from Kitsu, MAL (your artwork sources)", services.ImageSizeMedium)
		if ct != "image/jpeg" {
			t.Fatalf("%s: content type %q", c.kind, ct)
		}
		img, err := jpeg.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %v", c.kind, err)
		}
		if got := img.Bounds(); got.Dx() != c.w || got.Dy() != c.h {
			t.Errorf("%s: %dx%d, want %dx%d", c.kind, got.Dx(), got.Dy(), c.w, c.h)
		}
	}
}

// The text shows: a poster is black with some light pixels.
func TestErrorImage_PosterHasText(t *testing.T) {
	loadTestFont(t)
	b, _ := ErrorImage("poster", "Title not found", services.ImageSizeMedium)
	img, _ := jpeg.Decode(bytes.NewReader(b))
	light := 0
	for y := 0; y < img.Bounds().Dy(); y += 2 {
		for x := 0; x < img.Bounds().Dx(); x += 2 {
			if r, _, _, _ := img.At(x, y).RGBA(); r>>8 > 150 {
				light++
			}
		}
	}
	if light < 100 {
		t.Errorf("only %d light pixels, text missing", light)
	}
}

// A logo is a PNG: transparent everywhere but the text.
func TestErrorImage_LogoTransparent(t *testing.T) {
	loadTestFont(t)
	b, ct := ErrorImage("logo", "Title not found", services.ImageSizeMedium)
	if ct != "image/png" {
		t.Fatalf("content type %q", ct)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 780 {
		t.Errorf("width %d", img.Bounds().Dx())
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Errorf("corner alpha %d, want 0", a)
	}
	opaque := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
				opaque++
			}
		}
	}
	if opaque == 0 {
		t.Error("no text drawn")
	}
}

// Without a loaded font the answer is still an image (black, no text).
func TestErrorImage_NoFont(t *testing.T) {
	saved := loadedFont
	loadedFont = nil
	defer func() { loadedFont = saved }()
	for _, k := range []string{"poster", "backdrop", "episode", "logo"} {
		b, _ := ErrorImage(k, "x", services.ImageSizeMedium)
		if _, _, err := image.Decode(bytes.NewReader(b)); err != nil {
			t.Errorf("%s: %v", k, err)
		}
	}
}

// A long message and a word wider than the image still fit.
func TestErrorImage_LongMessage(t *testing.T) {
	loadTestFont(t)
	msg := strings.Repeat("unbreakable", 20) + " " + strings.Repeat("word ", 80)
	for _, k := range []string{"poster", "logo"} {
		b, _ := ErrorImage(k, msg, services.ImageSizeMedium)
		if len(b) == 0 {
			t.Errorf("%s: empty", k)
		}
	}
}

func TestErrorImageMessage(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{apperr.NewIDNotFound("no poster artwork available for this title"), "No poster artwork available for this title"},
		{apperr.NewBusy("server busy rendering images, retry shortly", 5), "Server busy rendering images, retry shortly"},
		{apperr.NewOther("TMDB API key not configured — image generation unavailable"), "TMDB API key not configured"},
		{apperr.NewAPIError(context.DeadlineExceeded), "A provider did not answer in time, try again later"},
		{apperr.NewUpstreamStatus("x", 503), "A provider could not be reached, try again later"},
		{apperr.NewOther("sql: secret detail"), "Internal error"},
		{errors.New("boom"), "Internal error"},
		{fmt.Errorf("wrap: %w", apperr.NewIDNotFound("x not found")), "X not found"},
		// A message that starts with an id keeps it as written.
		{apperr.NewIDNotFound("tt0000000 (not found on TMDB)"), "tt0000000 (not found on TMDB)"},
		{apperr.NewIDNotFound("kitsu/1 not found"), "kitsu/1 not found"},
	}
	for _, c := range cases {
		if got := ErrorImageMessage(c.err); got != c.want {
			t.Errorf("%v: got %q, want %q", c.err, got, c.want)
		}
	}
}

// The same failure reuses the encoded image; the kept set stays bounded.
func TestErrorImage_Reused(t *testing.T) {
	a, _ := ErrorImage("poster", "Reuse me", services.ImageSizeMedium)
	b, _ := ErrorImage("poster", "Reuse me", services.ImageSizeMedium)
	if len(a) == 0 || &a[0] != &b[0] {
		t.Fatal("the same error image was encoded twice")
	}
	for i := 0; i < errorImageKeep*2; i++ {
		ErrorImage("logo", "msg "+string(rune('a'+i%26))+string(rune('a'+i/26)), services.ImageSizeSmall)
	}
	errorImages.mu.Lock()
	n := len(errorImages.m)
	errorImages.mu.Unlock()
	if n > errorImageKeep {
		t.Fatalf("%d error images kept, want at most %d", n, errorImageKeep)
	}
}
