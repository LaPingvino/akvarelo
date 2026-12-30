package main

import (
	"strings"
	"testing"
)

// Contour prototype (wireframe skeleton -> SDF union silhouette):
// sheet renders every inventory cell, silhouette is one solid
// filled path, occlusion digits over it stay solid filled U, and
// the gap between selected fingers is outside the silhouette.
// Not the playground renderer: A/S/T and M/N thumb distinctions
// vanish into a pure union and it costs ~250x a filled-U hand;
// kept as --contour-handsheet prototype for comparison.
func TestContourPrototypeSheet(t *testing.T) {
	for _, st := range signStyles() {
		sheet := handContourInventorySheetSVG(st)
		if got := strings.Count(sheet, `data-hand-contour="1"`); got != 16 {
			t.Fatalf("%s contour sheet has %d silhouettes, want 16", st.Name, got)
		}
		if !strings.Contains(sheet, `fill="`+st.Skin+`" fill-rule="evenodd"`) {
			t.Fatalf("%s contour silhouette not solid-filled in style skin", st.Name)
		}
		for _, seg := range strings.Split(sheet, "<path")[1:] {
			if strings.Contains(seg, "data-finger=") &&
				(!strings.Contains(seg, `fill="`+st.Skin+`"`) || strings.Contains(seg, `fill="none"`)) {
				t.Fatalf("%s occlusion digit not solid-filled: <path%s", st.Name, seg)
			}
		}
	}
	// SDF semantics: finger centre inside, inter-finger gap above
	// the webbing outside, palm centre inside.
	wires := handWires(signShapePresets()["open"])
	mid := wires[0].pts[1] // index centreline joint
	if d := handSDF(wires, mid[0], mid[1]); d >= 0 {
		t.Fatalf("index centre SDF %.2f, want inside (<0)", d)
	}
	if d := handSDF(wires, -9.5, -30); d <= 0 {
		t.Fatalf("index|middle gap SDF %.2f, want outside (>0): fingers merged", d)
	}
	if d := handSDF(wires, 0, 10); d >= 0 {
		t.Fatalf("palm centre SDF %.2f, want inside (<0)", d)
	}
}
