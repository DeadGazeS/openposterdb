package image

import (
	stdimage "image"
	"image/color"
	"strconv"
	"testing"
)

func solid(w, h int, c color.RGBA) *stdimage.RGBA {
	img := stdimage.NewRGBA(stdimage.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// drawnRows returns the first and last canvas row holding the logo colour.
func drawnRows(canvas *stdimage.RGBA, c color.RGBA) (first, last int) {
	first, last = -1, -1
	for y := 0; y < canvas.Bounds().Dy(); y++ {
		for x := 0; x < canvas.Bounds().Dx(); x++ {
			if canvas.RGBAAt(x, y) == c {
				if first < 0 {
					first = y
				}
				last = y
				break
			}
		}
	}
	return
}

var logoRed = color.RGBA{255, 0, 0, 255}

func TestPlaceTitleLogo_AutoPosition(t *testing.T) {
	logo := solid(300, 100, logoRed)
	cases := []struct {
		name  string
		rects map[string]stdimage.Rectangle
		top   bool // logo expected in the upper half
	}{
		{"no badges: bottom", nil, false},
		{"bottom badges only: top", map[string]stdimage.Rectangle{"bottom": stdimage.Rect(40, 800, 540, 850)}, true},
		{"top badges only: bottom", map[string]stdimage.Rectangle{"top": stdimage.Rect(40, 20, 540, 70)}, false},
	}
	for _, c := range cases {
		canvas := solid(580, 870, color.RGBA{0, 0, 0, 255})
		if !placeTitleLogo(canvas, logo, c.rects, "auto", 70, 1) {
			t.Fatalf("%s: logo not placed", c.name)
		}
		first, last := drawnRows(canvas, logoRed)
		if c.top && first > 435 || !c.top && last < 435 {
			t.Errorf("%s: logo rows %d-%d", c.name, first, last)
		}
		for side, r := range c.rects {
			if first <= r.Max.Y && last >= r.Min.Y {
				t.Errorf("%s: logo (rows %d-%d) overlaps the %s badges %v", c.name, first, last, side, r)
			}
		}
	}
}

func TestPlaceTitleLogo_AvoidsBadgesAndSkipsWithoutRoom(t *testing.T) {
	logo := solid(300, 100, logoRed)

	// Left and right columns narrow the logo, which stays centred between them.
	canvas := solid(580, 870, color.RGBA{0, 0, 0, 255})
	rects := map[string]stdimage.Rectangle{
		"left":  stdimage.Rect(15, 300, 115, 600),
		"right": stdimage.Rect(465, 300, 565, 600),
	}
	if !placeTitleLogo(canvas, logo, rects, "center", 90, 1) {
		t.Fatal("centre logo between the columns not placed")
	}
	for y := 0; y < 870; y++ {
		for x := 0; x < 580; x++ {
			if canvas.RGBAAt(x, y) == logoRed && (x < 115 || x >= 465) && y >= 300 && y < 600 {
				t.Fatalf("logo pixel at %d,%d inside a badge column", x, y)
			}
		}
	}

	// Columns so wide that less than 40 % of the width remains: no logo.
	canvas = solid(580, 870, color.RGBA{0, 0, 0, 255})
	wide := map[string]stdimage.Rectangle{
		"left":  stdimage.Rect(15, 0, 215, 870),
		"right": stdimage.Rect(365, 0, 565, 870),
	}
	if placeTitleLogo(canvas, logo, wide, "bottom", 70, 1) {
		t.Error("logo placed although less than 40 % of the width is free")
	}
	if first, _ := drawnRows(canvas, logoRed); first != -1 {
		t.Error("a skipped logo must leave the poster untouched")
	}
}

func TestPlaceTitleLogo_ShrinksToMaxHeight(t *testing.T) {
	canvas := solid(580, 870, color.RGBA{0, 0, 0, 255})
	tall := solid(100, 100, logoRed) // 70 % of the width would be 406 px high
	if !placeTitleLogo(canvas, tall, nil, "bottom", 70, 1) {
		// 25 % of 870 = 217 px high -> 217 px wide = 37 % of the width: too small.
		return
	}
	first, last := drawnRows(canvas, logoRed)
	if last-first+1 > 218 {
		t.Errorf("logo %d px high, want at most 25 %% of the poster", last-first+1)
	}
}

// A white logo on a bright poster gets a soft dark shadow around it, so it
// stays readable; the logo itself stays white and the shadow keeps clear of
// the badges.
func TestPlaceTitleLogo_ShadowKeepsWhiteLogoVisible(t *testing.T) {
	white := color.RGBA{255, 255, 255, 255}
	canvas := solid(580, 870, white)
	badges := map[string]stdimage.Rectangle{"bottom": stdimage.Rect(40, 800, 540, 850)}
	if !placeTitleLogo(canvas, solid(300, 100, white), badges, "bottom", 70, 1) {
		t.Fatal("logo not placed")
	}
	// A darkened halo appears around the logo.
	dark, lo := 0, 255
	for y := 0; y < 800; y++ {
		for x := 0; x < 580; x++ {
			c := canvas.RGBAAt(x, y)
			if c.R < 235 {
				dark++
			}
			if int(c.R) < lo {
				lo = int(c.R)
			}
		}
	}
	if dark == 0 {
		t.Fatal("no shadow: a white logo on a white poster is invisible")
	}
	if lo > 200 {
		t.Errorf("shadow too faint: darkest pixel %d, want <= 200", lo)
	}
	// The logo itself stays white: the shadow is drawn behind it.
	if c := canvas.RGBAAt(290, 700); c != white {
		t.Errorf("logo centre %v, want white", c)
	}
	// The badges' area is untouched.
	for y := badges["bottom"].Min.Y; y < badges["bottom"].Max.Y; y++ {
		for x := badges["bottom"].Min.X; x < badges["bottom"].Max.X; x++ {
			if canvas.RGBAAt(x, y) != white {
				t.Fatalf("shadow reaches the badges at %d,%d", x, y)
			}
		}
	}
}

// On a dark poster the shadow changes nothing visible: black under black.
func TestPlaceTitleLogo_ShadowOnDarkPosterKeepsLogoColour(t *testing.T) {
	canvas := solid(580, 870, color.RGBA{0, 0, 0, 255})
	if !placeTitleLogo(canvas, solid(300, 100, logoRed), nil, "bottom", 70, 1) {
		t.Fatal("logo not placed")
	}
	first, last := drawnRows(canvas, logoRed)
	if first < 0 || last-first < 50 {
		t.Errorf("logo colour rows %d-%d: the shadow must not tint the logo", first, last)
	}
}

// A logo that already stands out (black on white) gets only a faint shadow:
// no grey haze around a logo that doesn't need one.
func TestPlaceTitleLogo_ShadowFaintWhenLogoStandsOut(t *testing.T) {
	white, black := color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 0, 255}
	canvas := solid(580, 870, white)
	if !placeTitleLogo(canvas, solid(300, 100, black), nil, "bottom", 70, 1) {
		t.Fatal("logo not placed")
	}
	// A few pixels above and below the logo (past its blended edge row).
	first, last := drawnRows(canvas, black)
	for _, y := range []int{first - 4, last + 4} {
		if c := canvas.RGBAAt(290, y); c.R < 215 {
			t.Errorf("row %d next to a black logo is %d: the shadow should be faint", y, c.R)
		}
	}
}

// The shadow falls downward: it reaches further below the logo than above.
func TestPlaceTitleLogo_ShadowFallsDown(t *testing.T) {
	// A pale logo on white needs the shadow; red-ish so its rows are found.
	pale := color.RGBA{255, 235, 235, 255}
	canvas := solid(580, 870, color.RGBA{255, 255, 255, 255})
	if !placeTitleLogo(canvas, solid(300, 100, pale), nil, "center", 70, 1) {
		t.Fatal("logo not placed")
	}
	first, last := drawnRows(canvas, pale)
	shaded := func(y int) bool { c := canvas.RGBAAt(290, y); return c != pale && c.R < 250 }
	above, below := 0, 0
	for y := first - 1; y >= 0 && shaded(y); y-- {
		above++
	}
	for y := last + 1; y < 870 && shaded(y); y++ {
		below++
	}
	if below <= above {
		t.Errorf("shadow reaches %d px above and %d px below the logo: it should fall downward", above, below)
	}
}

// On a dark poster no shadow is drawn at all, even for a logo that blends in
// (dark grey on dark grey): the poster around the logo stays untouched.
func TestPlaceTitleLogo_NoShadowOnDarkPoster(t *testing.T) {
	bg := color.RGBA{40, 40, 40, 255}
	canvas := solid(580, 870, bg)
	logo := color.RGBA{60, 60, 60, 255}
	if !placeTitleLogo(canvas, solid(300, 100, logo), nil, "bottom", 70, 1) {
		t.Fatal("logo not placed")
	}
	for y := 0; y < 870; y++ {
		for x := 0; x < 580; x++ {
			if c := canvas.RGBAAt(x, y); c.R < bg.R {
				t.Fatalf("pixel %d,%d darkened to %d: no shadow on a dark poster", x, y, c.R)
			}
		}
	}
}

// A logo with a dark outline around a bright fill stands out on a dark-ish
// poster: the check weighs the fill, not only the rim.
func TestShadowNeed_OutlinedLogoStandsOut(t *testing.T) {
	logo := solid(200, 60, color.RGBA{40, 40, 40, 255}) // dark outline...
	for y := 3; y < 57; y++ {
		for x := 3; x < 197; x++ {
			logo.SetRGBA(x, y, color.RGBA{250, 250, 250, 255}) // ...around a white fill
		}
	}
	canvas := solid(400, 300, color.RGBA{60, 60, 60, 255})
	if n, _ := shadowNeed(canvas, logo, 100, 120, 4); n > 0.1 {
		t.Errorf("outlined white logo: need %.2f, want ~0", n)
	}
}

// The need follows how much of the logo's edge blends in: nothing on black,
// part of it where the poster is white on one side only, all of it on white.
func TestShadowNeed_SharesOfEdgeThatBlendIn(t *testing.T) {
	white, black := color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 0, 255}
	logo := solid(200, 60, color.RGBA{245, 245, 245, 255})
	need := func(whiteCols int) float64 {
		canvas := solid(400, 300, black)
		for y := 0; y < 300; y++ {
			for x := 0; x < whiteCols; x++ {
				canvas.SetRGBA(x, y, white)
			}
		}
		n, _ := shadowNeed(canvas, logo, 100, 120, 4)
		return n
	}
	if n := need(0); n != 0 {
		t.Errorf("white logo on black: need %.2f, want 0", n)
	}
	if n := need(400); n < 0.99 {
		t.Errorf("white logo on white: need %.2f, want 1", n)
	}
	// White only behind the left fifth of the logo: part of the edge blends in.
	if n := need(140); n <= 0.2 || n >= 0.95 {
		t.Errorf("white behind a fifth of the logo: need %.2f, want a partial shadow", n)
	}
}

// benchLogo is a white, letter-like logo (vertical strokes with gaps) on a
// transparent background, so the shadow check has plenty of edge to judge.
func benchLogo(w, h int) *stdimage.RGBA {
	img := stdimage.NewRGBA(stdimage.Rect(0, 0, w, h))
	for y := h / 10; y < h-h/10; y++ {
		for x := 0; x < w; x++ {
			if (x/(w/40))%2 == 0 {
				img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
			}
		}
	}
	return img
}

// BenchmarkPlaceTitleLogo measures the title logo with its shadow (white logo
// on a white poster: full shadow) at each poster width.
func BenchmarkPlaceTitleLogo(b *testing.B) {
	logo := benchLogo(1500, 500)
	for _, w := range []int{580, 1280, 2000} {
		poster := solid(w, w*3/2, color.RGBA{240, 240, 240, 255})
		badges := map[string]stdimage.Rectangle{"bottom": stdimage.Rect(w/14, w*3/2-w/10, w-w/14, w*3/2-w/40)}
		b.Run(strconv.Itoa(w), func(b *testing.B) {
			for range b.N {
				canvas := stdimage.NewRGBA(poster.Bounds())
				copy(canvas.Pix, poster.Pix)
				if !placeTitleLogo(canvas, logo, badges, "auto", 70, float32(w)/580) {
					b.Fatal("logo not placed")
				}
			}
		})
	}
}
