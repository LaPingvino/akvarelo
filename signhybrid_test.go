package main

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

// Hybrid hand renderer (Joop, 2026-12-30: "a bit of both"):
// contour base carries palm + extended/folded mass, filled-U
// occlusion digits carry every minimal-pair placement over it.
// These tests pin the contract the pure contour broke (A/S/T,
// M/N vanishing into the union, folded dot holes) and the cost
// contract the prototype broke (~20ms/hand uncached).

var handDigitsRe = regexp.MustCompile(`data-hand-base-digits="([^"]*)" data-hand-occlusion-digits="([^"]*)"`)

// handDigitAccounting returns base and occlusion digit names
// from a hybrid hand group: together they must name all five
// digits exactly once, or a digit silently vanished into (or
// out of) the union.
func handDigitAccounting(t *testing.T, svg string) (base, occ []string) {
	t.Helper()
	m := handDigitsRe.FindStringSubmatch(svg)
	if m == nil {
		t.Fatalf("hand lacks base/occlusion digit accounting: %s", svg[:200])
	}
	if m[1] != "" {
		base = strings.Split(m[1], ",")
	}
	if m[2] != "" {
		occ = strings.Split(m[2], ",")
	}
	seen := map[string]bool{}
	for _, d := range append(append([]string{}, base...), occ...) {
		if seen[d] {
			t.Fatalf("digit %s accounted twice (base %v occ %v)", d, base, occ)
		}
		seen[d] = true
	}
	for _, d := range []string{"index", "middle", "ring", "pinky", "thumb"} {
		if !seen[d] {
			t.Fatalf("digit %s missing (base %v occ %v)", d, base, occ)
		}
	}
	return base, occ
}

func TestHybridMinimalPairsSurvive(t *testing.T) {
	alpha := aslManualAlphabet()
	st := styleOrDefault("")
	render := func(letter string) string {
		def := alpha[letter]
		return handSpecSVGStyled(100, 100, 0, def.Spec, "letter-"+letter, 1, def.Orientation, st)
	}
	// A/S/T: same fist, thumb side/across/between -- the thumb
	// must be an occlusion digit in all three (in the union it
	// vanished), and the three renders must differ.
	svgs := map[string]string{}
	for _, l := range []string{"A", "S", "T", "M", "N"} {
		svg := render(l)
		svgs[l] = svg
		_, occ := handDigitAccounting(t, svg)
		found := false
		for _, d := range occ {
			if d == "thumb" {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s: thumb not occlusion (occ %v) -- minimal pair in the union", l, occ)
		}
		if !strings.Contains(svg, `data-finger="thumb"`) {
			t.Fatalf("%s: no thumb digit path", l)
		}
	}
	for _, pair := range [][2]string{{"A", "S"}, {"A", "T"}, {"S", "T"}, {"M", "N"}} {
		if svgs[pair[0]] == svgs[pair[1]] {
			t.Fatalf("%s and %s render identically", pair[0], pair[1])
		}
	}
	// M/N wedge position: the thumb path itself must differ
	// (ring|pinky gap vs middle|ring gap), not just metadata.
	thumbPath := func(svg string) string {
		i := strings.Index(svg, `data-finger="thumb"`)
		return svg[i : strings.Index(svg[i:], "/>")+i]
	}
	if thumbPath(svgs["M"]) == thumbPath(svgs["N"]) {
		t.Fatal("M/N thumb wedges identical")
	}
	// Every preset and letter, every style: contour base solid,
	// occlusion digits solid filled U over it, all five digits
	// accounted, no internal line work.
	for _, st := range signStyles() {
		check := func(label string, spec signHandSpec, orientation float64) {
			svg := handSpecSVGStyled(100, 100, 0, spec, label, 1, orientation, st)
			if !strings.Contains(svg, `data-hand-renderer="hybrid"`) {
				t.Fatalf("%s/%s: not hybrid", st.Name, label)
			}
			contourAt := strings.Index(svg, `data-hand-contour="1"`)
			if contourAt < 0 || !strings.Contains(svg, `fill="`+st.Skin+`" fill-rule="evenodd"`) {
				t.Fatalf("%s/%s: contour base not solid style skin", st.Name, label)
			}
			_, occ := handDigitAccounting(t, svg)
			digits := 0
			for _, seg := range strings.Split(svg, "<path")[1:] {
				if !strings.Contains(seg, "data-finger=") {
					continue
				}
				digits++
				if !strings.Contains(seg, `fill="`+st.Skin+`"`) || strings.Contains(seg, `fill="none"`) {
					t.Fatalf("%s/%s: occlusion digit not solid: <path%s", st.Name, label, seg)
				}
				if strings.Contains(seg, ` Z"`) {
					t.Fatalf("%s/%s: occlusion digit closes into an O: <path%s", st.Name, label, seg)
				}
			}
			if digits != len(occ) {
				t.Fatalf("%s/%s: %d digit paths, %d occlusion digits", st.Name, label, digits, len(occ))
			}
			if len(occ) > 0 && strings.Index(svg, "data-finger=") < contourAt {
				t.Fatalf("%s/%s: occlusion under contour base", st.Name, label)
			}
			for _, banned := range []string{"data-knuckle", "data-palm-crease", "data-wrist-shade", "<ellipse"} {
				if strings.Contains(svg, banned) {
					t.Fatalf("%s/%s: internal line work %q", st.Name, label, banned)
				}
			}
		}
		for name, spec := range signShapePresets() {
			check(name, spec, 0)
		}
		for letter, def := range alpha {
			check("letter-"+letter, def.Spec, def.Orientation)
		}
	}
}

// Folded valleys must not pinch into enclosed dot holes: the
// fist base is ONE loop. (The pure contour traced extra small
// loops between the domes; narrower folded radius + smooth-min
// merge + small-hole fill jointly fix it -- reverting all
// three fails here, verified by mutation.)
func TestHybridNoDotHoles(t *testing.T) {
	for _, letter := range []string{"A", "S", "T", "M", "N", "E"} {
		spec := aslManualAlphabet()[letter].Spec
		d := hybridBasePath(spec)
		if got := strings.Count(d, " Z"); got != 1 {
			t.Fatalf("%s hybrid base has %d loops, want 1 (dot holes return): %s", letter, got, d)
		}
	}
	// Inter-finger gap stays outside the base silhouette, finger
	// centre and palm centre inside.
	var prep []preparedWire
	for _, w := range handWires(signShapePresets()["open"]) {
		if !hybridOcclusion(w) {
			prep = append(prep, prepareWire(w))
		}
	}
	if d := handSDFPrepared(prep, -9.5, -30); d <= 0 {
		t.Fatalf("index|middle gap SDF %.2f, want outside: fingers merged", d)
	}
	if d := handSDFPrepared(prep, 0, 10); d >= 0 {
		t.Fatalf("palm centre SDF %.2f, want inside", d)
	}
}

// Cost contract: a first-sight trace is milliseconds, a cached
// spec is a map hit. Animation frames reuse specs, so the
// cache is what the frame budget sees; the trace bound keeps
// first sight honest. Bounds are generous (CI noise) but far
// under the prototype's ~20ms/hand.
func TestHybridCacheAndCost(t *testing.T) {
	alpha := aslManualAlphabet()
	// Warm + verify cache identity: same spec, same path bytes,
	// and the cache does not grow on a repeat.
	spec := alpha["W"].Spec
	first := hybridBasePath(spec)
	hybridBaseCache.Lock()
	size := len(hybridBaseCache.paths)
	hybridBaseCache.Unlock()
	if again := hybridBasePath(spec); again != first {
		t.Fatal("cached base path changed between calls")
	}
	hybridBaseCache.Lock()
	if len(hybridBaseCache.paths) != size {
		t.Fatal("cache grew on repeat spec")
	}
	hybridBaseCache.Unlock()

	// Uncached trace cost across the alphabet + presets, cache
	// cleared so every spec pays first sight.
	hybridBaseCache.Lock()
	hybridBaseCache.paths = map[string]string{}
	hybridBaseCache.Unlock()
	var specs []signHandSpec
	for _, def := range alpha {
		specs = append(specs, def.Spec)
	}
	for _, spec := range signShapePresets() {
		specs = append(specs, spec)
	}
	start := time.Now()
	totalBytes := 0
	for _, spec := range specs {
		totalBytes += len(hybridBasePath(spec))
	}
	perHand := time.Since(start) / time.Duration(len(specs))
	t.Logf("hybrid first-sight trace: %v/hand over %d specs, mean base path %d bytes", perHand, len(specs), totalBytes/len(specs))
	if perHand > 8*time.Millisecond {
		t.Fatalf("hybrid trace %v/hand, want < 8ms (prototype was ~20ms)", perHand)
	}
	// Cached render cost: full hand SVG with cache warm.
	st := styleOrDefault("")
	start = time.Now()
	const frames = 200
	for i := 0; i < frames; i++ {
		_ = handSpecSVGStyled(100, 100, 0, spec, "W", 1, 0, st)
	}
	perFrame := time.Since(start) / frames
	t.Logf("hybrid cached render: %v/hand", perFrame)
	if perFrame > time.Millisecond {
		t.Fatalf("hybrid cached render %v/hand, want < 1ms", perFrame)
	}
	// SVG size: hybrid hand vs filled-U hand, same spec.
	hybrid := handSpecSVGStyled(100, 100, 0, spec, "W", 1, 0, st)
	filled := handFilledUSVGStyled(100, 100, 0, spec, "W", 1, 0, st)
	t.Logf("hand SVG bytes: hybrid %d, filled-u %d", len(hybrid), len(filled))
	if len(hybrid) > 3*len(filled) {
		t.Fatalf("hybrid hand %d bytes vs filled-u %d: contour bloat returns", len(hybrid), len(filled))
	}
}

func BenchmarkHybridHandCached(b *testing.B) {
	spec := aslManualAlphabet()["W"].Spec
	st := styleOrDefault("")
	_ = hybridBasePath(spec)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = handSpecSVGStyled(100, 100, 0, spec, "W", 1, 0, st)
	}
}

func BenchmarkHybridHandFirstSight(b *testing.B) {
	specs := []signHandSpec{}
	for _, def := range aslManualAlphabet() {
		specs = append(specs, def.Spec)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hybridBaseCache.Lock()
		hybridBaseCache.paths = map[string]string{}
		hybridBaseCache.Unlock()
		for _, spec := range specs {
			_ = hybridBasePath(spec)
		}
	}
}

func BenchmarkFilledUHand(b *testing.B) {
	spec := aslManualAlphabet()["W"].Spec
	st := styleOrDefault("")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = handFilledUSVGStyled(100, 100, 0, spec, "W", 1, 0, st)
	}
}

func BenchmarkContourHand(b *testing.B) {
	spec := aslManualAlphabet()["W"].Spec
	st := styleOrDefault("")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = handContourSVGStyled(100, 100, 0, spec, "W", 1, 0, st)
	}
}
