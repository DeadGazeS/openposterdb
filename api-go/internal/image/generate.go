package image

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"time"

	"openposterdb/internal/services"

	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
)

var blackUniform = image.NewUniform(color.Black)

const maxImagePixels = 8192 * 8192

// maxTallAspect bounds height/width of decoded artwork (see decodeImage).
const maxTallAspect = 3

// decodeImage decodes artwork after checking its declared dimensions, so a
// tiny file claiming e.g. 50000x50000 pixels (a decompression bomb) is
// rejected before the decoder allocates gigabytes for it.
//
// SVG (TMDB serves some logos, often its best version, as SVG) is rasterised
// to at most svgLogoMaxSide pixels on the long side.
func decodeImage(b []byte) (image.Image, error) {
	if isSVG(b) {
		return cachedSVGRaster(b)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, fmt.Errorf("image dimensions %dx%d exceed the %d pixel limit", cfg.Width, cfg.Height, maxImagePixels)
	}
	// Renders scale to a target width, so the canvas height grows with the
	// source's height/width ratio: a 1x60M strip passes the pixel cap but
	// asks for gigabytes once scaled. Real artwork is nowhere near 3:1 tall.
	if int64(cfg.Height) > maxTallAspect*int64(cfg.Width) {
		return nil, fmt.Errorf("image dimensions %dx%d are implausibly tall", cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	return img, err
}

// svgLogoMaxSide is the long side an SVG is rasterised to: well above the
// largest logo a render draws, so the later downscale stays sharp.
const svgLogoMaxSide = 2000

// svgRasters keeps rasterised SVG logos by content hash: a refresh burst
// renders the same logo on many posters, and drawing it at svgLogoMaxSide
// each time is the slow part. Callers only read the image.
var svgRasters = services.NewMemCache(64<<20, 64, 0, 30*time.Minute)

func cachedSVGRaster(b []byte) (image.Image, error) {
	sum := sha256.Sum256(b)
	key := hex.EncodeToString(sum[:])
	if v, ok := svgRasters.Get(key); ok {
		return v.(*image.RGBA), nil
	}
	img, err := rasterizeSVG(b, svgLogoMaxSide)
	if err != nil {
		return nil, err
	}
	svgRasters.Set(key, img, int64(len(img.Pix)))
	return img, nil
}

// isSVG reports whether b is an SVG document: "<svg" first, or within the
// first 4 KB after an XML declaration, comment, or doctype.
func isSVG(b []byte) bool {
	// A UTF-8 byte order mark and leading whitespace may come first.
	head := strings.TrimSpace(strings.TrimPrefix(string(b[:min(len(b), 4096)]), string(rune(0xFEFF))))
	if strings.HasPrefix(head, "<svg") {
		return true
	}
	if strings.HasPrefix(head, "<?xml") || strings.HasPrefix(head, "<!--") || strings.HasPrefix(head, "<!DOCTYPE svg") {
		return strings.Contains(head, "<svg")
	}
	return false
}

// rasterizeSVG draws an SVG into an RGBA image whose long side is maxSide.
func rasterizeSVG(b []byte, maxSide int) (*image.RGBA, error) {
	doc, err := canvas.ParseSVG(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("svg: %w", err)
	}
	w, h := doc.Size()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("svg has no size")
	}
	if h > maxTallAspect*w {
		return nil, fmt.Errorf("svg dimensions %.0fx%.0f are implausibly tall", w, h)
	}
	return rasterizer.Draw(doc, canvas.Resolution(float64(maxSide)/math.Max(w, h)), canvas.DefaultColorSpace), nil
}

// Sample artwork used by the admin preview endpoints. Built once at startup so
// previews render without external API calls.
var (
	SamplePosterPNG   []byte
	SampleLogoPNG     []byte
	SampleBackdropPNG []byte
)

func init() {
	SamplePosterPNG = buildSamplePoster()
	SampleLogoPNG = buildSampleLogo()
	SampleBackdropPNG = buildSampleBackdrop()
}

func buildSamplePoster() []byte {
	const w, h = 500, 750
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		t := float64(y) / float64(h)
		v := uint8(42.0 - t*16.0)
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{v, v, v, 255})
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func buildSampleLogo() []byte {
	const w, h = 400, 120
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	const m = 8
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x >= m && x < w-m && y >= m && y < h-m {
				img.Set(x, y, color.RGBA{220, 220, 220, 240})
			} else {
				img.Set(x, y, color.RGBA{0, 0, 0, 0})
			}
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func buildSampleBackdrop() []byte {
	const w, h = 1280, 720
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		t := float64(x) / float64(w)
		r := uint8(26.0 + t*16.0)
		b := uint8(42.0 - t*16.0)
		for y := 0; y < h; y++ {
			img.Set(x, y, color.RGBA{r, 26, b, 255})
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func posterTargetHeight(targetWidth uint32) uint32 {
	return uint32(math.Round(float64(targetWidth) * 1.5))
}

// RenderParams holds every option for the Render*Sync renderers. Fields that do not
// apply to a given kind are ignored (e.g. PosterFit for logos).
type RenderParams struct {
	Badges          []services.RatingBadge
	ValueFontFace   font.Face
	LabelFontFace   font.Face
	Quality         uint8
	Layout          services.ImageLayout
	BadgeStyle      services.BadgeStyle
	LabelStyle      services.LabelStyle
	Appearance      services.BadgeAppearance
	TargetWidth     uint32
	BadgeScale      float32
	BadgeMultiplier float32
	TextScale       float32
	LogoScale       float32
	PosterFit       services.PosterFit
	EdgeInsetX      int32
	EdgeInsetY      int32
	Blur            bool
	Colors          map[string]services.SourceColorSet

	// Title logo drawn on a textless poster (posters only): the logo image
	// bytes, its position (auto/top/center/bottom) and its width as a
	// percentage of the poster width.
	TitleLogo         []byte
	TitleLogoPosition string
	TitleLogoSize     int32
}

func RenderPosterSync(posterBytes []byte, params RenderParams) ([]byte, error) {
	if params.Appearance.Shape == services.BadgeShapePill {
		params.BadgeStyle = params.BadgeStyle.ForShape(params.Appearance.Shape)
	}
	params.Appearance.Style = params.BadgeStyle.ResolveDefault()

	base, err := decodeImage(posterBytes)
	if err != nil {
		return nil, err
	}

	canvas := fitPoster(base, params.TargetWidth, params.PosterFit)

	var badgeRects map[string]image.Rectangle
	if len(params.Badges) > 0 && !params.Layout.IsEmpty() {
		var badgeImages []*image.RGBA
		if params.Appearance.Style.IsVertical() {
			for _, b := range params.Badges {
				badgeImages = append(badgeImages, RenderVerticalBadge(&b, params.ValueFontFace, params.LabelFontFace, params.LabelStyle, params.Appearance, params.BadgeScale, params.TextScale, params.LogoScale, params.Colors))
			}
		} else {
			badgeImages = RenderBadgesUniform(params.Badges, params.ValueFontFace, params.LabelFontFace, params.LabelStyle, params.Appearance, params.BadgeScale, params.TextScale, params.LogoScale, params.Colors)
		}
		badgeRects = overlayLayoutOnCanvas(canvas, badgeImages, &params.Layout, params.BadgeScale, badgeSideMargin, 0, 0)
	}

	// Title logo on a textless poster, placed clear of the badges. Never
	// fatal: a logo that can't be decoded or has no room is left out.
	if len(params.TitleLogo) > 0 {
		if logoImg, err := decodeImage(params.TitleLogo); err == nil {
			placeTitleLogo(canvas, logoImg, badgeRects, params.TitleLogoPosition, params.TitleLogoSize, params.BadgeScale)
		}
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, canvas, &jpeg.Options{Quality: int(params.Quality)}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// overlayLayoutOnCanvas distributes badges across the layout sides and overlays
// each side's block onto the canvas.
// It returns the rectangle each drawn side block occupies, by side name.
func overlayLayoutOnCanvas(canvas *image.RGBA, badgeImages []*image.RGBA, layout *services.ImageLayout, badgeScale float32, sideMarginBase uint32, extraX, extraY uint32) map[string]image.Rectangle {
	sp := uint32(math.Round(float64(badgeSpacing) * float64(badgeScale)))
	rs := uint32(math.Round(float64(badgeRowSpacing) * float64(badgeScale)))
	bySide := distributeLayout(badgeImages, layout)
	rects := map[string]image.Rectangle{}
	for _, side := range layout.OrderOrDefault() {
		slot := layout.SideSlot(side)
		if slot == nil {
			continue
		}
		group := bySide[side]
		if len(group) == 0 {
			continue
		}
		block := renderSideBlock(group, int(slot.PerRow), int(slot.Rows), sp, rs)
		rects[side] = overlaySideBlock(canvas, block, side, slot.Start, badgeScale, sideMarginBase, extraX, extraY)
	}
	return rects
}

func fitPoster(base image.Image, targetWidth uint32, fit services.PosterFit) *image.RGBA {
	bounds := base.Bounds()
	srcW := uint32(bounds.Dx())
	srcH := uint32(bounds.Dy())

	switch fit {
	case services.PosterFitNative:
		if srcW == targetWidth {
			rgba := image.NewRGBA(bounds)
			draw.Draw(rgba, bounds, base, bounds.Min, draw.Src)
			return rgba
		}
		scale := float64(targetWidth) / float64(srcW)
		targetH := uint32(math.Round(float64(srcH) * scale))
		if targetH == 0 {
			targetH = 1
		}
		scaled := image.NewRGBA(image.Rect(0, 0, int(targetWidth), int(targetH)))
		draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), base, bounds, draw.Src, nil)
		return scaled

	case services.PosterFitCover:
		th := posterTargetHeight(targetWidth)
		return resizeToFill(base, int(targetWidth), int(th))

	case services.PosterFitPad:
		th := posterTargetHeight(targetWidth)
		scaled := image.NewRGBA(image.Rect(0, 0, int(targetWidth), int(th)))
		scaledImg := resizeExact(base, int(targetWidth), int(th))
		ox := (int(targetWidth) - int(scaledImg.Bounds().Dx())) / 2
		oy := (int(th) - int(scaledImg.Bounds().Dy())) / 2
		draw.Draw(scaled, scaled.Bounds(), blackUniform, image.Point{}, draw.Src)
		draw.Draw(scaled, image.Rect(ox, oy, ox+scaledImg.Bounds().Dx(), oy+scaledImg.Bounds().Dy()), scaledImg, image.Point{}, draw.Over)
		return scaled

	case services.PosterFitBlur:
		// Fit the whole poster inside the 2:3 frame and fill the leftover bars
		// with a genuinely blurred, zoomed copy of the poster: the fill is a
		// cover-crop of the artwork, blurred via the same dependency-free
		// downscale/upscale trick the episode spoiler blur uses, with the
		// sharp full poster drawn centred on top.
		// The fill is cover-cropped straight to 1/blurDivisor size (rather
		// than full size and then shrunk again inside blurImage), blurred,
		// and upscaled into the frame.
		th := posterTargetHeight(targetWidth)
		scaled := image.NewRGBA(image.Rect(0, 0, int(targetWidth), int(th)))
		const blurDivisor = 4
		if int(targetWidth) >= blurDivisor*2 && int(th) >= blurDivisor*2 {
			small := resizeToFill(base, int(targetWidth)/blurDivisor, int(th)/blurDivisor)
			gaussianBlurRGBA(small)
			draw.CatmullRom.Scale(scaled, scaled.Bounds(), small, small.Bounds(), draw.Src, nil)
		} else {
			draw.Draw(scaled, scaled.Bounds(), resizeToFill(base, int(targetWidth), int(th)), image.Point{}, draw.Src)
		}
		scaledImg := resizeExact(base, int(targetWidth), int(th))
		ox := (int(targetWidth) - int(scaledImg.Bounds().Dx())) / 2
		oy := (int(th) - int(scaledImg.Bounds().Dy())) / 2
		draw.Draw(scaled, image.Rect(ox, oy, ox+scaledImg.Bounds().Dx(), oy+scaledImg.Bounds().Dy()), scaledImg, image.Point{}, draw.Over)
		return scaled
	}

	rgba := image.NewRGBA(bounds)
	draw.Draw(rgba, bounds, base, bounds.Min, draw.Src)
	return rgba
}

// resizeToFill scales img to cover targetW x targetH and centre-crops it. Only
// the source rectangle that survives the crop is scaled (straight into the
// target), instead of scaling the whole image to an oversized intermediate
// and discarding the overflow.
func resizeToFill(img image.Image, targetW, targetH int) *image.RGBA {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()

	scale := math.Max(float64(targetW)/float64(srcW), float64(targetH)/float64(srcH))
	cropW := min(srcW, max(1, int(math.Round(float64(targetW)/scale))))
	cropH := min(srcH, max(1, int(math.Round(float64(targetH)/scale))))
	x0 := bounds.Min.X + (srcW-cropW)/2
	y0 := bounds.Min.Y + (srcH-cropH)/2

	result := image.NewRGBA(image.Rect(0, 0, targetW, targetH))
	draw.ApproxBiLinear.Scale(result, result.Bounds(), img, image.Rect(x0, y0, x0+cropW, y0+cropH), draw.Src, nil)
	return result
}

func resizeExact(img image.Image, targetW, targetH int) *image.RGBA {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()

	scale := math.Min(float64(targetW)/float64(srcW), float64(targetH)/float64(srcH))
	nw := int(math.Round(float64(srcW) * scale))
	nh := int(math.Round(float64(srcH) * scale))

	resized := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.ApproxBiLinear.Scale(resized, resized.Bounds(), img, bounds, draw.Src, nil)
	return resized
}

// --- Logo rendering ---

func RenderLogoSync(logoBytes []byte, params RenderParams) ([]byte, error) {
	if params.Appearance.Shape == services.BadgeShapePill {
		params.BadgeStyle = params.BadgeStyle.ForShape(params.Appearance.Shape)
	}
	params.Appearance.Style = params.BadgeStyle.ResolveDefault()

	base, err := decodeImage(logoBytes)
	if err != nil {
		return nil, err
	}

	bounds := base.Bounds()
	var logoImg *image.RGBA
	if uint32(bounds.Dx()) != params.TargetWidth {
		scale := float64(params.TargetWidth) / float64(bounds.Dx())
		targetH := uint32(math.Round(float64(bounds.Dy()) * scale))
		logoImg = image.NewRGBA(image.Rect(0, 0, int(params.TargetWidth), int(targetH)))
		draw.ApproxBiLinear.Scale(logoImg, logoImg.Bounds(), base, bounds, draw.Src, nil)
	} else {
		logoImg = image.NewRGBA(bounds)
		draw.Draw(logoImg, bounds, base, bounds.Min, draw.Src)
	}

	if len(params.Badges) == 0 || params.Layout.IsEmpty() {
		var buf bytes.Buffer
		if err := png.Encode(&buf, logoImg); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	var badgeImages []*image.RGBA
	if params.Appearance.Style.IsVertical() {
		for _, b := range params.Badges {
			badgeImages = append(badgeImages, RenderVerticalBadge(&b, params.ValueFontFace, params.LabelFontFace, params.LabelStyle, params.Appearance, params.BadgeScale, params.TextScale, params.LogoScale, params.Colors))
		}
	} else {
		badgeImages = RenderBadgesUniform(params.Badges, params.ValueFontFace, params.LabelFontFace, params.LabelStyle, params.Appearance, params.BadgeScale, params.TextScale, params.LogoScale, params.Colors)
	}

	logoBadgeSpacing := uint32(math.Round(float64(badgeSpacing) * float64(params.BadgeScale)))
	logoBadgeRowSpacing := uint32(math.Round(float64(badgeRowSpacing) * float64(params.BadgeScale)))
	gap := uint32(math.Round(15.0 * float64(params.BadgeScale)))

	bySide := distributeLayout(badgeImages, &params.Layout)
	blocks := make(map[string]*layoutBlock)
	for _, side := range params.Layout.OrderOrDefault() {
		slot := params.Layout.SideSlot(side)
		if slot == nil {
			continue
		}
		group := bySide[side]
		if len(group) == 0 {
			continue
		}
		b := renderSideBlock(group, int(slot.PerRow), int(slot.Rows), logoBadgeSpacing, logoBadgeRowSpacing)
		blocks[side] = &layoutBlock{img: b, w: b.Bounds().Dx(), h: b.Bounds().Dy()}
	}

	canvas := composeLogoLayout(logoImg, blocks, &params.Layout, int(gap))

	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// composeLogoLayout grows the canvas to fit the logo plus badge blocks on any
// of the four sides. Blocks sit strictly outside the logo, hugging their edge
// and anchored per the side's start position.
func composeLogoLayout(logoImg *image.RGBA, blocks map[string]*layoutBlock, layout *services.ImageLayout, gap int) *image.RGBA {
	lw := logoImg.Bounds().Dx()
	lh := logoImg.Bounds().Dy()

	leftW, rightW := 0, 0
	if b, ok := blocks["left"]; ok {
		leftW = b.w
	}
	if b, ok := blocks["right"]; ok {
		rightW = b.w
	}
	topW, bottomW := 0, 0
	if b, ok := blocks["top"]; ok {
		topW = b.w
	}
	if b, ok := blocks["bottom"]; ok {
		bottomW = b.w
	}
	topH, bottomH := 0, 0
	if b, ok := blocks["top"]; ok {
		topH = b.h
	}
	if b, ok := blocks["bottom"]; ok {
		bottomH = b.h
	}
	leftH, rightH := 0, 0
	if b, ok := blocks["left"]; ok {
		leftH = b.h
	}
	if b, ok := blocks["right"]; ok {
		rightH = b.h
	}

	// The canvas must be wide enough for the logo + side blocks, and tall enough
	// for any block that is wider/taller than the logo zone so nothing clips.
	// Each present side block keeps a gap between it and the logo, so the logo
	// zone stays symmetric (left + gap + logo + gap + right).
	contentW := lw + leftW + rightW
	if leftW > 0 {
		contentW += gap
	}
	if rightW > 0 {
		contentW += gap
	}
	cw := contentW
	if topW > cw {
		cw = topW
	}
	if bottomW > cw {
		cw = bottomW
	}

	contentH := lh + topH + bottomH
	if topH > 0 {
		contentH += gap
	}
	if bottomH > 0 {
		contentH += gap
	}
	ch := contentH
	if leftH > ch {
		ch = leftH
	}
	if rightH > ch {
		ch = rightH
	}

	canvas := image.NewRGBA(image.Rect(0, 0, cw, ch))

	// Top / bottom blocks are placed full-width of the logo zone, anchored
	// horizontally by their start position.
	if b, ok := blocks["top"]; ok {
		slot := layout.Top
		x := anchorX(slot.Start, cw, b.w, 0)
		overlay(canvas, b.img, x, 0)
	}
	if b, ok := blocks["bottom"]; ok {
		slot := layout.Bottom
		x := anchorX(slot.Start, cw, b.w, 0)
		overlay(canvas, b.img, x, ch-b.h)
	}

	// Left / right blocks are placed at the sides, anchored vertically.
	if b, ok := blocks["left"]; ok {
		slot := layout.Left
		y := anchorY(slot.Start, ch, b.h, 0)
		overlay(canvas, b.img, 0, y)
	}

	// The logo sits in the middle zone: below the top block, above the bottom
	// block, and between the left and right blocks. It is centred within that
	// zone, so with no block on a given axis it centres in the free canvas
	// space instead of hugging the edge, and when the zone exactly fits the
	// logo it sits flush against the neighbouring blocks.
	zoneX0, zoneX1 := 0, cw
	if leftW > 0 {
		zoneX0 = leftW + gap
	}
	if rightW > 0 {
		zoneX1 = cw - rightW - gap
	}
	logoX := zoneX0 + (zoneX1-zoneX0-lw)/2
	zoneY0, zoneY1 := 0, ch
	if topH > 0 {
		zoneY0 = topH + gap
	}
	if bottomH > 0 {
		zoneY1 = ch - bottomH - gap
	}
	logoY := zoneY0 + (zoneY1-zoneY0-lh)/2
	overlay(canvas, logoImg, logoX, logoY)

	if b, ok := blocks["right"]; ok {
		slot := layout.Right
		y := anchorY(slot.Start, ch, b.h, 0)
		overlay(canvas, b.img, cw-b.w, y)
	}

	return canvas
}

// --- Backdrop rendering ---

func RenderBackdropSync(backdropBytes []byte, params RenderParams) ([]byte, error) {
	if params.Appearance.Shape == services.BadgeShapePill {
		params.BadgeStyle = params.BadgeStyle.ForShape(params.Appearance.Shape)
	}
	params.Appearance.Style = params.BadgeStyle.ResolveDefault()

	base, err := decodeImage(backdropBytes)
	if err != nil {
		return nil, err
	}

	bounds := base.Bounds()
	var canvas *image.RGBA
	if uint32(bounds.Dx()) != params.TargetWidth {
		scale := float64(params.TargetWidth) / float64(bounds.Dx())
		targetH := uint32(math.Round(float64(bounds.Dy()) * scale))
		canvas = image.NewRGBA(image.Rect(0, 0, int(params.TargetWidth), int(targetH)))
		draw.ApproxBiLinear.Scale(canvas, canvas.Bounds(), base, bounds, draw.Src, nil)
	} else {
		canvas = image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
		draw.Draw(canvas, canvas.Bounds(), base, bounds.Min, draw.Src)
	}

	if len(params.Badges) == 0 {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, canvas, &jpeg.Options{Quality: int(params.Quality)}); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	var badgeImages []*image.RGBA
	if params.Appearance.Style.IsVertical() {
		for _, b := range params.Badges {
			badgeImages = append(badgeImages, RenderVerticalBadge(&b, params.ValueFontFace, params.LabelFontFace, params.LabelStyle, params.Appearance, params.BadgeScale, params.TextScale, params.LogoScale, params.Colors))
		}
	} else {
		badgeImages = RenderBadgesUniform(params.Badges, params.ValueFontFace, params.LabelFontFace, params.LabelStyle, params.Appearance, params.BadgeScale, params.TextScale, params.LogoScale, params.Colors)
	}

	ix := services.ClampEdgeInset(params.EdgeInsetX)
	iy := services.ClampEdgeInset(params.EdgeInsetY)
	extraX := uint32(math.Round(float64(canvas.Bounds().Dx()) * float64(ix) / 100.0))
	extraY := uint32(math.Round(float64(canvas.Bounds().Dy()) * float64(iy) / 100.0))

	if len(params.Badges) > 0 && !params.Layout.IsEmpty() {
		overlayLayoutOnCanvas(canvas, badgeImages, &params.Layout, params.BadgeScale, backdropSideMargin, extraX, extraY)
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, canvas, &jpeg.Options{Quality: int(params.Quality)}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// --- Episode rendering ---

func RenderEpisodeSync(imageBytes []byte, params RenderParams) ([]byte, error) {
	if params.Appearance.Shape == services.BadgeShapePill {
		params.BadgeStyle = params.BadgeStyle.ForShape(params.Appearance.Shape)
	}
	params.Appearance.Style = params.BadgeStyle.ResolveDefault()

	base, err := decodeImage(imageBytes)
	if err != nil {
		return nil, err
	}

	bounds := base.Bounds()
	var canvas *image.RGBA
	if uint32(bounds.Dx()) != params.TargetWidth {
		scale := float64(params.TargetWidth) / float64(bounds.Dx())
		targetH := uint32(math.Round(float64(bounds.Dy()) * scale))
		canvas = image.NewRGBA(image.Rect(0, 0, int(params.TargetWidth), int(targetH)))
		draw.ApproxBiLinear.Scale(canvas, canvas.Bounds(), base, bounds, draw.Src, nil)
	} else {
		canvas = image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
		draw.Draw(canvas, canvas.Bounds(), base, bounds.Min, draw.Src)
	}

	if params.Blur && canvas.Bounds().Dx() >= 8 && canvas.Bounds().Dy() >= 8 {
		canvas = blurImage(canvas, episodeBlurDivisor, episodeBlurPasses)
	}

	if len(params.Badges) == 0 {
		var output bytes.Buffer
		if err := jpeg.Encode(&output, canvas, &jpeg.Options{Quality: int(params.Quality)}); err != nil {
			return nil, err
		}
		return output.Bytes(), nil
	}

	var badgeImages []*image.RGBA
	if params.Appearance.Style.IsVertical() {
		for _, b := range params.Badges {
			badgeImages = append(badgeImages, RenderVerticalBadge(&b, params.ValueFontFace, params.LabelFontFace, params.LabelStyle, params.Appearance, params.BadgeScale, params.TextScale, params.LogoScale, params.Colors))
		}
	} else {
		badgeImages = RenderBadgesUniform(params.Badges, params.ValueFontFace, params.LabelFontFace, params.LabelStyle, params.Appearance, params.BadgeScale, params.TextScale, params.LogoScale, params.Colors)
	}

	if len(params.Badges) > 0 && !params.Layout.IsEmpty() {
		overlayLayoutOnCanvas(canvas, badgeImages, &params.Layout, params.BadgeScale, badgeSideMargin, 0, 0)
	}

	var output bytes.Buffer
	if err := jpeg.Encode(&output, canvas, &jpeg.Options{Quality: int(params.Quality)}); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}
