package image

import (
	"image"
	"math"

	"openposterdb/internal/services"

	"golang.org/x/image/draw"
)

// layoutBlock is a rendered grid of badges for one side.
type layoutBlock struct {
	img *image.RGBA
	w   int
	h   int
}

// renderSideBlock lays badge images into a Rows × PerRow grid (all horizontal
// rows) and returns the block image. Rows are read top-to-bottom, badges
// left-to-right within a row.
func renderSideBlock(badges []*image.RGBA, perRow, rows int, spacing, rowSpacing uint32) *image.RGBA {
	var grid [][]*image.RGBA
	idx := 0
	for range rows {
		var row []*image.RGBA
		for range perRow {
			if idx >= len(badges) {
				break
			}
			row = append(row, badges[idx])
			idx++
		}
		if len(row) > 0 {
			grid = append(grid, row)
		}
		if idx >= len(badges) {
			break
		}
	}

	var badgeH uint32
	for _, bi := range badges {
		if h := uint32(bi.Bounds().Dy()); h > badgeH {
			badgeH = h
		}
	}

	var maxRowW uint32
	for _, row := range grid {
		var rw uint32
		for _, bi := range row {
			rw += uint32(bi.Bounds().Dx())
		}
		rw += spacing * (uint32(len(row)) - 1)
		if rw > maxRowW {
			maxRowW = rw
		}
	}
	totalH := badgeH*uint32(len(grid)) + rowSpacing*(uint32(len(grid))-1)

	img := image.NewRGBA(image.Rect(0, 0, int(maxRowW), int(totalH)))
	y := 0
	for _, row := range grid {
		var rw uint32
		for _, bi := range row {
			rw += uint32(bi.Bounds().Dx())
		}
		rw += spacing * (uint32(len(row)) - 1)
		x := (int(maxRowW) - int(rw)) / 2
		for _, bi := range row {
			bh := uint32(bi.Bounds().Dy())
			by := y + (int(badgeH)-int(bh))/2
			overlay(img, bi, x, by)
			x += bi.Bounds().Dx() + int(spacing)
		}
		y += int(badgeH) + int(rowSpacing)
	}
	return img
}

// distributeLayout assigns badge images to sides in the layout's fill order:
// each side takes the next run of the preference-ordered list, as many as
// ImageLayout.SideCounts gives it (filling up in order, or evenly).
func distributeLayout(badgeImages []*image.RGBA, layout *services.ImageLayout) map[string][]*image.RGBA {
	bySide := make(map[string][]*image.RGBA)
	counts := layout.SideCounts(len(badgeImages))
	remaining := badgeImages
	for _, side := range layout.OrderOrDefault() {
		n := counts[side]
		if n <= 0 || len(remaining) == 0 || bySide[side] != nil {
			continue
		}
		n = min(n, len(remaining))
		bySide[side] = remaining[:n]
		remaining = remaining[n:]
	}
	return bySide
}

// overlaySideBlock places a badge block on one side of a fixed canvas, hugging
// that edge and anchored per the start position. Blocks larger than the canvas
// are scaled down (preserving aspect ratio) so badges are never clipped at the
// image edge.
func overlaySideBlock(canvas *image.RGBA, block *image.RGBA, side, start string, badgeScale float32, sideMarginBase uint32, extraX, extraY uint32) image.Rectangle {
	cw := canvas.Bounds().Dx()
	ch := canvas.Bounds().Dy()
	bw := block.Bounds().Dx()
	bh := block.Bounds().Dy()
	sm := uint32(math.Round(float64(sideMarginBase) * float64(badgeScale)))
	availW := cw - 2*int(sm) - 2*int(extraX)
	availH := ch - 2*int(sm) - 2*int(extraY)
	if availW < 1 {
		availW = 1
	}
	if availH < 1 {
		availH = 1
	}

	scale := 1.0
	if bw > availW && bh > availH {
		scale = math.Min(float64(availW)/float64(bw), float64(availH)/float64(bh))
	} else if bw > availW {
		scale = float64(availW) / float64(bw)
	} else if bh > availH {
		scale = float64(availH) / float64(bh)
	}
	if scale < 1.0 {
		sw := int(math.Round(float64(bw) * scale))
		sh := int(math.Round(float64(bh) * scale))
		if sw < 1 {
			sw = 1
		}
		if sh < 1 {
			sh = 1
		}
		scaled := image.NewRGBA(image.Rect(0, 0, sw, sh))
		draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), block, block.Bounds(), draw.Src, nil)
		block = scaled
		bw, bh = sw, sh
	}

	var x, y int
	switch side {
	case "top":
		y = int(sm) + int(extraY)
		x = anchorX(start, cw, bw, int(sm)+int(extraX))
	case "bottom":
		y = ch - bh - int(sm) - int(extraY)
		x = anchorX(start, cw, bw, int(sm)+int(extraX))
	case "left":
		x = int(sm) + int(extraX)
		y = anchorY(start, ch, bh, int(sm)+int(extraY))
	case "right":
		x = cw - bw - int(sm) - int(extraX)
		y = anchorY(start, ch, bh, int(sm)+int(extraY))
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	overlay(canvas, block, x, y)
	return image.Rect(x, y, x+bw, y+bh)
}

func anchorX(start string, cw, bw, margin int) int {
	switch start {
	case "l":
		return margin
	case "r":
		return cw - bw - margin
	default:
		return (cw - bw) / 2
	}
}

func anchorY(start string, ch, bh, margin int) int {
	switch start {
	case "t":
		return margin
	case "b":
		return ch - bh - margin
	default:
		return (ch - bh) / 2
	}
}
