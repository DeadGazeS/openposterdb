package image

import (
	"image"
	"testing"

	"openposterdb/internal/services"
)

// Even keeps the rating order: each side takes the next run of badges.
func TestDistributeLayout_EvenKeepsOrder(t *testing.T) {
	badges := make([]*image.RGBA, 4)
	for i := range badges {
		badges[i] = image.NewRGBA(image.Rect(0, 0, i+1, 1)) // width = position
	}
	l := &services.ImageLayout{
		Top:        services.SideSlot{PerRow: 3, Rows: 1, Start: "c"},
		Bottom:     services.SideSlot{PerRow: 3, Rows: 1, Start: "c"},
		Order:      []string{"bottom", "top", "left", "right"},
		Distribute: services.DistributeEven,
	}
	got := distributeLayout(badges, l)
	widths := func(side string) []int {
		var out []int
		for _, b := range got[side] {
			out = append(out, b.Bounds().Dx())
		}
		return out
	}
	if b, tp := widths("bottom"), widths("top"); len(b) != 2 || len(tp) != 2 || b[0] != 1 || b[1] != 2 || tp[0] != 3 || tp[1] != 4 {
		t.Fatalf("bottom %v top %v, want [1 2] [3 4]", b, tp)
	}
	l.Distribute = ""
	got = distributeLayout(badges, l)
	if len(got["bottom"]) != 3 || len(got["top"]) != 1 {
		t.Fatalf("in order: bottom %d top %d, want 3 and 1", len(got["bottom"]), len(got["top"]))
	}
}
