package services

import (
	"crypto/sha256"
	"fmt"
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

// A side that fills up partway doesn't hand its share to the next side alone:
// what it can't take is shared out again.
func TestImageLayout_SideCountsEvenCappedSide(t *testing.T) {
	l := ImageLayout{
		Top:        SideSlot{PerRow: 1, Rows: 1, Start: "c"},
		Left:       SideSlot{PerRow: 1, Rows: 3, Start: "t"},
		Right:      SideSlot{PerRow: 1, Rows: 3, Start: "t"},
		Order:      []string{"top", "left", "right"},
		Distribute: DistributeEven,
	}
	if got, want := l.SideCounts(5), map[string]int{"top": 1, "left": 2, "right": 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Sides the order leaves out fill after the listed ones (default order), as
// Total counts them and the settings page shows them.
func TestImageLayout_OrderOrDefaultCompletes(t *testing.T) {
	l := ImageLayout{
		Top:    SideSlot{PerRow: 1, Rows: 1, Start: "c"},
		Bottom: SideSlot{PerRow: 3, Rows: 1, Start: "c"},
		Order:  []string{"top"},
	}
	if got, want := l.OrderOrDefault(), []string{"top", "bottom", "left", "right"}; !reflect.DeepEqual(got, want) {
		t.Errorf("OrderOrDefault = %v, want %v", got, want)
	}
	if got, want := l.SideCounts(4), map[string]int{"top": 1, "bottom": 3}; !reflect.DeepEqual(got, want) {
		t.Errorf("SideCounts = %v, want %v", got, want)
	}
	if len(l.Order) != 1 {
		t.Errorf("stored order changed: %v", l.Order)
	}
	// A partial order whose unlisted sides hold nothing keeps its old token.
	off := ImageLayout{Top: SideSlot{PerRow: 2, Rows: 1, Start: "c"}, Order: []string{"top"}}
	h := sha256.New()
	for _, side := range SideNames {
		s := off.SideSlot(side)
		fmt.Fprintf(h, "%s:%d:%d:%s;", side, s.PerRow, s.Rows, s.Start)
	}
	fmt.Fprint(h, "o:top")
	if got, want := layoutToken(&off), fmt.Sprintf("%x", h.Sum(nil))[:8]; got != want {
		t.Errorf("token of a partial order with empty unlisted sides changed: %s, want %s", got, want)
	}
	// One whose unlisted sides hold badges renders differently now: new token.
	h = sha256.New()
	for _, side := range SideNames {
		s := l.SideSlot(side)
		fmt.Fprintf(h, "%s:%d:%d:%s;", side, s.PerRow, s.Rows, s.Start)
	}
	fmt.Fprint(h, "o:top")
	if layoutToken(&l) == fmt.Sprintf("%x", h.Sum(nil))[:8] {
		t.Error("a partial order whose unlisted sides hold badges kept its old token")
	}
}

// The even distribution changed (a full side's share goes round the others
// again), so even layouts rendered before carry a token the new ones must not
// reuse: cached and /c/ copies would keep the old spread.
func TestLayoutToken_EvenChangedSinceFirstRelease(t *testing.T) {
	l := ImageLayout{
		Top:        SideSlot{PerRow: 1, Rows: 1, Start: "c"},
		Left:       SideSlot{PerRow: 1, Rows: 3, Start: "t"},
		Right:      SideSlot{PerRow: 1, Rows: 3, Start: "t"},
		Order:      []string{"top", "left", "right", "bottom"},
		Distribute: DistributeEven,
	}
	h := sha256.New()
	for _, side := range SideNames {
		s := l.SideSlot(side)
		fmt.Fprintf(h, "%s:%d:%d:%s;", side, s.PerRow, s.Rows, s.Start)
	}
	fmt.Fprintf(h, "o:%s", l.FillOrder())
	fmt.Fprint(h, ";d:even")
	if layoutToken(&l) == fmt.Sprintf("%x", h.Sum(nil))[:8] {
		t.Error("even layout kept the token of the first even distribution")
	}
}
