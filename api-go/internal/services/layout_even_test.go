package services

import (
	"reflect"
	"testing"
)

func TestImageLayout_SideCounts(t *testing.T) {
	l := ImageLayout{
		Top:    SideSlot{PerRow: 3, Rows: 1, Start: "c"},
		Bottom: SideSlot{PerRow: 3, Rows: 1, Start: "c"},
		Right:  SideSlot{PerRow: 1, Rows: 1, Start: "t"},
		Order:  []string{"bottom", "top", "left", "right"},
	}
	cases := []struct {
		even bool
		n    int
		want map[string]int
	}{
		{false, 4, map[string]int{"bottom": 3, "top": 1}},
		{true, 4, map[string]int{"bottom": 2, "top": 1, "right": 1}},
		{true, 2, map[string]int{"bottom": 1, "top": 1}},
		{true, 5, map[string]int{"bottom": 2, "top": 2, "right": 1}},
		{true, 6, map[string]int{"bottom": 3, "top": 2, "right": 1}}, // right full: the rest shared by the others
		{true, 9, map[string]int{"bottom": 3, "top": 3, "right": 1}}, // more than fit
		{true, 0, map[string]int{}},
	}
	for _, c := range cases {
		l.Distribute = ""
		if c.even {
			l.Distribute = DistributeEven
		}
		if got := l.SideCounts(c.n); !reflect.DeepEqual(got, c.want) {
			t.Errorf("even=%v n=%d: got %v, want %v", c.even, c.n, got, c.want)
		}
	}
	// The fill order decides who gets the extra badge.
	l.Distribute, l.Order = DistributeEven, []string{"top", "bottom", "left", "right"}
	if got := l.SideCounts(2); !reflect.DeepEqual(got, map[string]int{"top": 1, "bottom": 1}) {
		t.Errorf("top first: %v", got)
	}
	if got := l.SideCounts(4); got["top"] != 2 || got["bottom"] != 1 {
		t.Errorf("top first, 4: %v", got)
	}
}

// Even changes the cache token; the default ("" or none) keeps old tokens.
func TestLayoutCacheSuffix_Even(t *testing.T) {
	def := DefaultLayout("poster")
	if LayoutCacheSuffix(&def, "poster") != "" {
		t.Fatal("default layout must add nothing")
	}
	even := def
	even.Distribute = DistributeEven
	if LayoutCacheSuffix(&even, "poster") == "" || layoutToken(&even) == layoutToken(&def) {
		t.Error("even needs its own cache token")
	}
	if err := ValidateLayout(&ImageLayout{Distribute: "zigzag"}); err == nil {
		t.Error("unknown distribute value accepted")
	}
}
