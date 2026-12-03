package image

import (
	"image"
	"image/color"
	"math"

	"openposterdb/internal/services"

	"golang.org/x/image/draw"
)

// Title logo on a textless poster. The logo goes where the badges are not:
//
//	auto: no badges → bottom; bottom badges only → top; anything else → bottom
//	      (above the bottom badge row, between left and right columns)
//
// A logo on the same side as badges moves inward so they don't overlap, shrinks
// to the space it has (never below titleLogoMinWidthPct of the poster width)
// and is left out when there is no room: a half-covered logo is worse than none.
const (
	titleLogoMinWidthPct = 40   // % of the poster width
	titleLogoMaxHeight   = 0.25 // of the poster height
	titleLogoMarginPct   = 0.04 // of the poster width
)

// placeTitleLogo draws logo onto canvas. badgeRects are the rectangles the
// badge blocks occupy (by side). It reports whether the logo was drawn.
func placeTitleLogo(canvas *image.RGBA, logo image.Image, badgeRects map[string]image.Rectangle, position string, sizePct int32, badgeScale float32) bool {
	cropped := cropTransparent(logo)
	lw, lh := cropped.Bounds().Dx(), cropped.Bounds().Dy()
	if lw < 2 || lh < 2 {
		return false
	}
	cw, ch := canvas.Bounds().Dx(), canvas.Bounds().Dy()
	margin := int(math.Round(float64(cw) * titleLogoMarginPct))
	gap := int(math.Round(float64(cw) * 0.02))

	top, hasTop := badgeRects["top"]
	bottom, hasBottom := badgeRects["bottom"]
	left, hasLeft := badgeRects["left"]
	right, hasRight := badgeRects["right"]

	pos := services.ParseTitleLogoPosition(position)
	if pos == services.TitleLogoAuto {
		pos = services.TitleLogoBottom
		if hasBottom && !hasTop && !hasLeft && !hasRight {
			pos = services.TitleLogoTop
		}
	}

	// Vertical room between the top and bottom badge rows.
	yLo, yHi := margin, ch-margin
	if hasTop {
		yLo = top.Max.Y + gap
	}
	if hasBottom {
		yHi = bottom.Min.Y - gap
	}
	if yHi-yLo < 2 {
		return false
	}

	wantW := float64(services.ClampTitleLogoSize(sizePct)) / 100 * float64(cw)
	maxH := math.Min(titleLogoMaxHeight*float64(ch), float64(yHi-yLo))
	scale := math.Min(wantW/float64(lw), maxH/float64(lh))

	// Place, then narrow against the side columns the logo's band touches;
	// the band shrinks with the logo, so two rounds settle it.
	var x0, y0, w, h int
	xMin, xMax := margin, cw-margin
	for range 2 {
		w = int(math.Round(float64(lw) * scale))
		h = int(math.Round(float64(lh) * scale))
		if w < 1 || h < 1 {
			return false
		}
		switch pos {
		case services.TitleLogoTop:
			y0 = yLo
		case services.TitleLogoCenter:
			y0 = min(max((ch-h)/2, yLo), yHi-h)
		default:
			y0 = yHi - h
		}
		band := image.Rect(0, y0, cw, y0+h)
		xMin, xMax = margin, cw-margin
		if hasLeft && left.Overlaps(band) {
			xMin = max(xMin, left.Max.X+gap)
		}
		if hasRight && right.Overlaps(band) {
			xMax = min(xMax, right.Min.X-gap)
		}
		availW := xMax - xMin
		if availW < 1 {
			return false
		}
		if float64(w) <= float64(availW) {
			break
		}
		scale = float64(availW) / float64(lw)
	}
	if w > xMax-xMin {
		return false
	}
	if float64(w) < float64(cw)*titleLogoMinWidthPct/100 {
		return false // no room: leave the poster without a title
	}
	x0 = xMin + (xMax-xMin-w)/2

	scaled := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(scaled, scaled.Bounds(), cropped, cropped.Bounds(), draw.Over, nil)
	// A soft drop shadow keeps a logo readable where its edge barely differs
	// from a bright poster (a white logo on white). Its strength follows that
	// contrast: next to nothing for a logo with its own outline, strong for
	// white on white. A dark poster gets none. It stays clear of the badges.
	radius := max(2, min(gap/3, int(math.Round(float64(h)*titleLogoShadowRadius))))
	if need, bright := shadowNeed(canvas, scaled, x0, y0, radius); bright {
		shadow, pad := logoShadow(scaled, radius, need)
		overlay(canvas, shadow, x0-pad, y0-pad+logoShadowOffset(radius))
	}
	overlay(canvas, scaled, x0, y0)
	return true
}

// Drop shadow of the title logo: opacity between these, by shadowNeed.
const (
	titleLogoShadowMin = 0.1
	titleLogoShadowMax = 0.75
	// Shadow radius as a share of the logo height (also capped by the badge gap).
	titleLogoShadowRadius = 0.035
	// Below this luminance (0-1) of the poster around the logo it is dark:
	// no shadow at all (it would be invisible there anyway).
	titleLogoShadowDark = 0.4
)

func logoShadowOffset(radius int) int { return max(1, radius/2) }

const (
	// An edge point counts as blending in below this brightness difference
	// (0-1) between the logo and the poster right next to it.
	titleLogoLocalLow = 0.18
	// Share of the logo's edge that blends in from which the full shadow is
	// drawn (a smaller share gives a proportionally weaker one).
	titleLogoLocalFull = 0.35
	// The logo side is averaged over this many times ring, so its fill counts
	// and not only its rim (a dark outline around a bright fill stands out).
	titleLogoLocalLogoWin = 4
)

// shadowNeed (0-1) judges contrast along the logo's edge, point by point:
// the logo's brightness near each edge point against the poster's brightness
// right outside it (both averaged over a window of ring px). The share of
// edge points below titleLogoLocalLow sets the need, so a logo that vanishes
// on part of the poster gets its shadow even when the average looks fine.
// bright reports whether the poster around the logo is bright enough for a
// shadow at all.
func shadowNeed(canvas, logo *image.RGBA, x0, y0, ring int) (need float64, bright bool) {
	lb := logo.Bounds()
	w, h := lb.Dx(), lb.Dy()
	pad := ring + 1
	pw, ph := w+2*pad, h+2*pad
	lum := func(c color.RGBA) float64 {
		return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
	}
	cb := canvas.Bounds()
	opaque := make([]float64, pw*ph)  // 1 on the logo
	logoLum := make([]float64, pw*ph) // logo brightness, on the logo
	bgIn := make([]float64, pw*ph)    // 1 on the poster around it
	bgLum := make([]float64, pw*ph)   // poster brightness, around it
	clear := make([]float64, pw*ph)
	for y := 0; y < ph; y++ {
		for x := 0; x < pw; x++ {
			i := y*pw + x
			lx, ly := x-pad, y-pad
			if lx >= 0 && ly >= 0 && lx < w && ly < h {
				if c := logo.RGBAAt(lb.Min.X+lx, lb.Min.Y+ly); c.A > 128 {
					opaque[i], logoLum[i] = 1, lum(c)
					continue
				}
			}
			clear[i] = 255
			if p := image.Pt(x0+lx, y0+ly); p.In(cb) {
				bgIn[i], bgLum[i] = 1, lum(canvas.RGBAAt(p.X, p.Y))
			}
		}
	}
	edge := spread(clear, pw, ph, 1, true)
	// Window means: sum(value*mask)/sum(mask) as two box means.
	mean := func(v, m []float64) ([]float64, []float64) {
		return spread(v, pw, ph, ring, false), spread(m, pw, ph, ring, false)
	}
	lSum, lCnt := spread(logoLum, pw, ph, ring*titleLogoLocalLogoWin, false), spread(opaque, pw, ph, ring*titleLogoLocalLogoWin, false)
	bSum, bCnt := mean(bgLum, bgIn)
	var edges, low int
	var bgTotal, bgN float64
	for i := range opaque {
		if bgIn[i] > 0 {
			bgTotal += bgLum[i]
			bgN++
		}
		if opaque[i] == 0 || edge[i] == 0 || lCnt[i] == 0 || bCnt[i] == 0 {
			continue
		}
		edges++
		if math.Abs(lSum[i]/lCnt[i]-bSum[i]/bCnt[i]) < titleLogoLocalLow {
			low++
		}
	}
	if edges == 0 || bgN == 0 {
		return 0, false
	}
	share := float64(low) / float64(edges)
	return math.Min(1, share/titleLogoLocalFull), bgTotal/bgN >= titleLogoShadowDark
}

// logoShadow returns a black drop shadow of logo's shape and the padding it
// carries on every side (draw it at x-pad, y-pad+logoShadowOffset). With a high
// need it is widened a little (thin strokes get a readable halo) and darker.
func logoShadow(logo *image.RGBA, radius int, need float64) (*image.RGBA, int) {
	lb := logo.Bounds()
	pad := 3 * radius
	w, h := lb.Dx()+2*pad, lb.Dy()+2*pad
	a := make([]float64, w*h)
	for y := 0; y < lb.Dy(); y++ {
		for x := 0; x < lb.Dx(); x++ {
			a[(y+pad)*w+x+pad] = float64(logo.RGBAAt(lb.Min.X+x, lb.Min.Y+y).A)
		}
	}
	if grow := int(math.Round(float64(radius) * 0.5 * need)); grow > 0 {
		a = spread(a, w, h, grow, true)
	}
	for range 3 {
		a = spread(a, w, h, max(1, radius/2), false)
	}
	opacity := titleLogoShadowMin + (titleLogoShadowMax-titleLogoShadowMin)*need
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, v := range a {
		out.Pix[i*4+3] = uint8(math.Min(255, v*opacity))
	}
	return out, pad
}

// spread runs a separable max (dilate) or mean (box blur) filter of radius r
// over an alpha plane, horizontally then vertically. Values outside the plane
// count as 0. The mean keeps a running window sum, so its cost doesn't grow
// with r (the shadow check uses windows of 50+ px on large posters).
func spread(src []float64, w, h, r int, dilate bool) []float64 {
	pass := func(in []float64, horizontal bool) []float64 {
		out := make([]float64, len(in))
		n, m := w, h // n: length along the pass, m: number of lines
		if !horizontal {
			n, m = h, w
		}
		at := func(line, i int) int {
			if horizontal {
				return line*w + i
			}
			return i*w + line
		}
		div := float64(2*r + 1)
		for line := 0; line < m; line++ {
			if dilate {
				for i := 0; i < n; i++ {
					var v float64 // planes hold values >= 0: a plain compare will do
					for k := max(0, i-r); k <= min(n-1, i+r); k++ {
						if x := in[at(line, k)]; x > v {
							v = x
						}
					}
					out[at(line, i)] = v
				}
				continue
			}
			// Window [i-r, i+r]: start with [0, r), then slide.
			var sum float64
			for k := 0; k < min(n, r); k++ {
				sum += in[at(line, k)]
			}
			for i := 0; i < n; i++ {
				if k := i + r; k < n {
					sum += in[at(line, k)]
				}
				if k := i - r - 1; k >= 0 {
					sum -= in[at(line, k)]
				}
				out[at(line, i)] = sum / div
			}
		}
		return out
	}
	return pass(pass(src, true), false)
}

// cropTransparent trims the fully transparent border most title logos carry,
// so the size setting means the visible logo.
func cropTransparent(img image.Image) *image.RGBA {
	// One conversion to RGBA, then the alpha bytes are scanned directly:
	// img.At per pixel is slow on a 2000 px logo.
	src, ok := img.(*image.RGBA)
	if !ok {
		b := img.Bounds()
		src = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	}
	b := src.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := src.Pix[src.PixOffset(b.Min.X, y):]
		for x := 0; x < b.Dx(); x++ {
			if row[x*4+3] > 8 {
				minX, maxX = min(minX, b.Min.X+x), max(maxX, b.Min.X+x)
				minY, maxY = min(minY, y), max(maxY, y)
			}
		}
	}
	if maxX < minX || maxY < minY {
		minX, minY, maxX, maxY = b.Min.X, b.Min.Y, b.Max.X-1, b.Max.Y-1
	}
	rect := image.Rect(minX, minY, maxX+1, maxY+1)
	out := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(out, out.Bounds(), src, rect.Min, draw.Src)
	return out
}
