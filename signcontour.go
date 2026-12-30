package main

import (
	"fmt"
	"math"
	"strings"
	"sync"
)

// Wireframe-contour + filled-U hybrid hand renderer (Joop,
// 2026-12-30: "we could probably try e.g. a wireframe hand that
// gets contoured instead?" then "I think we might need a bit of
// both...").
//
// The hand is defined once as a skeleton (digitWire joint points
// + width, signhand.go) plus a palm polygon. Three skins contour
// from that one skeleton:
//
//   - filled-U (signhand.go): palm fill + five solid filled-U
//     digit paths. Minimal pairs survive; webbing is leg ticks.
//   - contour (prototype): SDF union of palm + every digit
//     capsule, marching-squares silhouette. Webbing/open/V/W/L
//     read cleanest, but A-thumb and T/M/N wedges vanish into
//     the union and folded valleys pinch into dot holes.
//   - hybrid (the frame renderer, handSpecSVGStyled): contour
//     silhouette base carrying palm + extended/folded finger
//     mass (concave webbing valleys, no leg ticks), with
//     filled-U occlusion digits drawn over it wherever a
//     minimal pair or an on-palm digit lives -- thumb
//     side/across/tucked/between/under/touching/bent, and
//     bent/curved/touching/crossed fingers (C/O/claw arcs).
//     Folded fingers merge into the base with a smooth-min so
//     their valleys cannot pinch into enclosed dot holes, and
//     any remaining enclosed hole smaller than a fingertip gap
//     is filled rather than traced.
//
// Cost: the prototype traced a fixed 72x110 box at step 0.75
// with an allocating capsule SDF (~20ms/hand). The hybrid
// traces only the base wires bounding box at step 1.25 with a
// prepared, allocation-free SDF, simplifies the loop, and
// caches the base path by handshape signature -- the path is
// style/scale/mirror independent (fill, stroke and transform
// live outside it), and a pose's handshape spec is discrete
// (it switches between segments, it does not interpolate), so
// animation frames hit the cache and only a genuinely new
// spec pays the trace. Measured in signhybrid_test.go
// benchmarks; the cache is the frame-budget guarantee, the
// trace cost is the first-sight cost.

// palmPolygon is the palm/wrist silhouette the capsules union
// with: knuckle ridge top, wrist stub bottom (same outline the
// filled-U renderer strokes).
var palmPolygon = [][2]float64{
	{-20.5, -5}, {-22, 10}, {-17.5, 22}, {-14.5, 28}, {-12.5, 33},
	{-11, 36}, {-7, 39.5}, {0, 40}, {7, 39.5}, {11, 36},
	{12.5, 33}, {14.5, 28},
	{17.5, 22}, {22, 10}, {20.5, -5}, {18, -9}, {14.25, -10},
	{9.5, -7.5}, {4.75, -11}, {0, -8}, {-4.75, -11}, {-9.5, -7.5},
	{-14.25, -10}, {-18, -9},
}

// hybridOcclusion reports whether a digit draws over the contour
// base as a filled U instead of joining the silhouette union.
// The rule is the minimal-pair rule: a digit joins the union
// only when the silhouette alone says everything it carries
// (extended finger, folded knuckle mass, thumb out/up). Every
// digit whose identity is its placement ON the palm or against
// a neighbour -- thumb side/across/tucked/between/under/
// touching/bent, bent/curved/touching/crossed finger -- is
// occlusion, because the union would swallow exactly the
// contrast it exists for (A vs S vs T, M vs N, C vs O vs claw).
func hybridOcclusion(w digitWire) bool {
	if w.name == "thumb" {
		// Every thumb state is occlusion, out/up included: the
		// union swallows most of an out thumb into the palm
		// silhouette (Y/L/G read as a side nub, round-1 sheet),
		// and thumb placement is the contrast carrier in more
		// minimal pairs than any finger. The filled U over the
		// base still extends past the palm where the thumb does.
		return true
	}
	switch w.state {
	case "extended", "folded":
		return false
	}
	return true
}

// preparedWire is a digitWire with segment lengths and bounds
// precomputed once per trace, so the per-grid-point SDF
// allocates nothing (the prototype rebuilt a lens slice per
// point per digit: most of its 20ms).
type preparedWire struct {
	w      digitWire
	lens   []float64
	total  float64
	minX   float64
	minY   float64
	maxX   float64
	maxY   float64
	radius float64 // max capsule radius, for bounds rejection
}

func prepareWire(w digitWire) preparedWire {
	p := preparedWire{w: w, minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
	if w.folded {
		p.radius = w.foldR * 0.82
	} else {
		p.radius = w.width / 2
	}
	for _, pt := range w.pts {
		p.minX = math.Min(p.minX, pt[0])
		p.maxX = math.Max(p.maxX, pt[0])
		p.minY = math.Min(p.minY, pt[1])
		p.maxY = math.Max(p.maxY, pt[1])
	}
	for i := 0; i+1 < len(w.pts); i++ {
		l := math.Hypot(w.pts[i+1][0]-w.pts[i][0], w.pts[i+1][1]-w.pts[i][1])
		p.lens = append(p.lens, l)
		p.total += l
	}
	return p
}

// capsuleSDF: distance to the wire centreline minus radius
// (width/2, tapering to fingerTipTaper at the tip; folded dome
// radius foldR).
func (p preparedWire) capsuleSDF(x, y float64) float64 {
	pts := p.w.pts
	if len(pts) < 2 {
		return math.Inf(1)
	}
	radius := func(frac float64) float64 {
		if p.w.folded {
			return p.w.foldR * 0.82
		}
		return p.w.width / 2 * (1 - (1-fingerTipTaper)*frac)
	}
	best := math.Inf(1)
	done := 0.0
	for i, segLen := range p.lens {
		ax, ay := pts[i][0], pts[i][1]
		bx, by := pts[i+1][0], pts[i+1][1]
		dx, dy := bx-ax, by-ay
		t := 0.0
		if segLen > 0 {
			t = ((x-ax)*dx + (y-ay)*dy) / (segLen * segLen)
			t = math.Max(0, math.Min(1, t))
		}
		px, py := ax+dx*t, ay+dy*t
		frac := 0.0
		if p.total > 0 {
			frac = (done + segLen*t) / p.total
		}
		if d := math.Hypot(x-px, y-py) - radius(frac); d < best {
			best = d
		}
		done += segLen
	}
	return best
}

// boundsDist is a lower bound on capsuleSDF from the wire's
// bounding box: if it cannot beat the current best, the exact
// segment loop is skipped.
func (p preparedWire) boundsDist(x, y float64) float64 {
	dx := math.Max(p.minX-x, x-p.maxX)
	dy := math.Max(p.minY-y, y-p.maxY)
	if dx <= 0 && dy <= 0 {
		return -p.radius
	}
	return math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) - p.radius
}

// polygonSDF: signed distance to a closed polygon.
func polygonSDF(poly [][2]float64, x, y float64) float64 {
	best := math.Inf(1)
	inside := false
	n := len(poly)
	for i := 0; i < n; i++ {
		ax, ay := poly[i][0], poly[i][1]
		bx, by := poly[(i+1)%n][0], poly[(i+1)%n][1]
		dx, dy := bx-ax, by-ay
		t := 0.0
		if l2 := dx*dx + dy*dy; l2 > 0 {
			t = math.Max(0, math.Min(1, ((x-ax)*dx+(y-ay)*dy)/l2))
		}
		if d := math.Hypot(x-(ax+dx*t), y-(ay+dy*t)); d < best {
			best = d
		}
		if (ay > y) != (by > y) && x < (bx-ax)*(y-ay)/(by-ay)+ax {
			inside = !inside
		}
	}
	if inside {
		return -best
	}
	return best
}

// smoothMin is the polynomial smooth-minimum: union with a
// fillet of radius k where two shapes meet. Folded knuckles
// merge into the palm and each other through it, so the valley
// between two domes and the palm ridge fills instead of
// pinching shut around an enclosed dot hole.
func smoothMin(a, b, k float64) float64 {
	h := math.Max(0, math.Min(1, 0.5+0.5*(b-a)/k))
	return b*(1-h) + a*h - k*h*(1-h)
}

const foldedMergeK = 1.8

// handSDFPrepared is the signed distance to the silhouette:
// negative inside. Hard union for extended/thumb mass (the
// webbing valleys stay concave and the inter-finger gap stays
// open), smooth-min for folded knuckles (merge, no dot holes).
func handSDFPrepared(prep []preparedWire, x, y float64) float64 {
	d := polygonSDF(palmPolygon, x, y)
	for _, p := range prep {
		if p.boundsDist(x, y) >= d && !p.w.folded {
			continue
		}
		cd := p.capsuleSDF(x, y)
		if p.w.folded {
			d = smoothMin(d, cd, foldedMergeK)
		} else if cd < d {
			d = cd
		}
	}
	return d
}

// handSDF is the prototype's SDF over raw wires (all digits in
// the union), kept for the contour sheet and its test.
func handSDF(wires []digitWire, x, y float64) float64 {
	prep := make([]preparedWire, len(wires))
	for i, w := range wires {
		prep[i] = prepareWire(w)
	}
	return handSDFPrepared(prep, x, y)
}

type contourPt [2]float64

// traceHandContour traces the iso-0 silhouette of the prepared
// wires' SDF with marching squares over their bounding box
// (palm included), chains segments into loops, fills enclosed
// holes smaller than minHoleArea (dot holes: a real enclosed
// hole -- the D/F/O ring -- is far larger), smooths with one
// Chaikin pass and simplifies. Step 1.0 hand-local units: the
// ~2.5-unit gap between selected fingers survives, and the
// Chaikin pass rounds the coarser steps.
func traceHandContour(prep []preparedWire, step, minHoleArea float64) string {
	x0, y0 := -24.0, -14.0 // palm bounds + margin
	x1, y1 := 24.0, 45.0
	for _, p := range prep {
		x0 = math.Min(x0, p.minX-p.radius-2)
		x1 = math.Max(x1, p.maxX+p.radius+2)
		y0 = math.Min(y0, p.minY-p.radius-2)
		y1 = math.Max(y1, p.maxY+p.radius+2)
	}
	nx := int((x1-x0)/step) + 1
	ny := int((y1-y0)/step) + 1
	field := make([]float64, nx*ny)
	for j := 0; j < ny; j++ {
		for i := 0; i < nx; i++ {
			field[j*nx+i] = handSDFPrepared(prep, x0+float64(i)*step, y0+float64(j)*step)
		}
	}
	interp := func(ax, ay, av, bx, by, bv float64) contourPt {
		t := av / (av - bv)
		return contourPt{ax + (bx-ax)*t, ay + (by-ay)*t}
	}
	var segs [][2]contourPt
	for j := 0; j+1 < ny; j++ {
		for i := 0; i+1 < nx; i++ {
			va := field[j*nx+i]
			vb := field[j*nx+i+1]
			vc := field[(j+1)*nx+i+1]
			vd := field[(j+1)*nx+i]
			idx := 0
			if va < 0 {
				idx |= 8
			}
			if vb < 0 {
				idx |= 4
			}
			if vc < 0 {
				idx |= 2
			}
			if vd < 0 {
				idx |= 1
			}
			if idx == 0 || idx == 15 {
				continue
			}
			gx, gy := x0+float64(i)*step, y0+float64(j)*step
			top := func() contourPt { return interp(gx, gy, va, gx+step, gy, vb) }
			right := func() contourPt { return interp(gx+step, gy, vb, gx+step, gy+step, vc) }
			bottom := func() contourPt { return interp(gx, gy+step, vd, gx+step, gy+step, vc) }
			left := func() contourPt { return interp(gx, gy, va, gx, gy+step, vd) }
			switch idx {
			case 1, 14:
				segs = append(segs, [2]contourPt{left(), bottom()})
			case 2, 13:
				segs = append(segs, [2]contourPt{bottom(), right()})
			case 3, 12:
				segs = append(segs, [2]contourPt{left(), right()})
			case 4, 11:
				segs = append(segs, [2]contourPt{top(), right()})
			case 5:
				segs = append(segs, [2]contourPt{left(), top()}, [2]contourPt{bottom(), right()})
			case 6, 9:
				segs = append(segs, [2]contourPt{top(), bottom()})
			case 7, 8:
				segs = append(segs, [2]contourPt{left(), top()})
			case 10:
				segs = append(segs, [2]contourPt{left(), bottom()}, [2]contourPt{top(), right()})
			}
		}
	}
	key := func(p contourPt) string { return fmt.Sprintf("%.3f,%.3f", p[0], p[1]) }
	byStart := map[string][]int{}
	for i, s := range segs {
		byStart[key(s[0])] = append(byStart[key(s[0])], i)
		byStart[key(s[1])] = append(byStart[key(s[1])], i)
	}
	used := make([]bool, len(segs))
	var loops [][]contourPt
	for i := range segs {
		if used[i] {
			continue
		}
		used[i] = true
		loop := []contourPt{segs[i][0], segs[i][1]}
		for {
			tail := loop[len(loop)-1]
			if len(loop) > 2 && key(tail) == key(loop[0]) {
				loop = loop[:len(loop)-1]
				break
			}
			next := -1
			for _, cand := range byStart[key(tail)] {
				if !used[cand] {
					next = cand
					break
				}
			}
			if next < 0 {
				break
			}
			used[next] = true
			s := segs[next]
			if key(s[0]) == key(tail) {
				loop = append(loop, s[1])
			} else {
				loop = append(loop, s[0])
			}
		}
		if len(loop) >= 3 {
			loops = append(loops, loop)
		}
	}
	// Largest loop is the silhouette; smaller loops are enclosed
	// holes. Fill the dot-sized ones, keep real rings.
	largest := 0
	for i, loop := range loops {
		if math.Abs(loopArea(loop)) > math.Abs(loopArea(loops[largest])) {
			largest = i
		}
	}
	var b strings.Builder
	for i, loop := range loops {
		if i != largest && math.Abs(loopArea(loop)) < minHoleArea {
			continue
		}
		loop = simplifyLoop(chaikin(loop), 0.25)
		for j, p := range loop {
			if j == 0 {
				fmt.Fprintf(&b, "M%.1f %.1f", p[0], p[1])
			} else {
				fmt.Fprintf(&b, " L%.1f %.1f", p[0], p[1])
			}
		}
		b.WriteString(" Z")
	}
	return b.String()
}

func loopArea(loop []contourPt) float64 {
	a := 0.0
	for i := range loop {
		p, q := loop[i], loop[(i+1)%len(loop)]
		a += p[0]*q[1] - q[0]*p[1]
	}
	return a / 2
}

// chaikin corner-cuts a closed loop once (0.25/0.75), rounding
// marching-squares steps without closing finger gaps.
func chaikin(loop []contourPt) []contourPt {
	out := make([]contourPt, 0, len(loop)*2)
	for i := range loop {
		a := loop[i]
		b := loop[(i+1)%len(loop)]
		out = append(out,
			contourPt{a[0]*0.75 + b[0]*0.25, a[1]*0.75 + b[1]*0.25},
			contourPt{a[0]*0.25 + b[0]*0.75, a[1]*0.25 + b[1]*0.75})
	}
	return out
}

// simplifyLoop drops points within tol of the line between
// their kept neighbours (Douglas-Peucker on the closed loop,
// anchored at the topmost point). The traced loop is dense;
// the drawn silhouette does not need every grid step, and SVG
// size was the contour's other cost.
func simplifyLoop(loop []contourPt, tol float64) []contourPt {
	if len(loop) < 8 {
		return loop
	}
	anchor := 0
	for i, p := range loop {
		if p[1] < loop[anchor][1] {
			anchor = i
		}
	}
	pts := append(append([]contourPt{}, loop[anchor:]...), loop[:anchor]...)
	pts = append(pts, pts[0])
	keep := make([]bool, len(pts))
	keep[0], keep[len(pts)-1] = true, true
	var rec func(lo, hi int)
	rec = func(lo, hi int) {
		if hi <= lo+1 {
			return
		}
		a, b := pts[lo], pts[hi]
		dx, dy := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dy)
		worst, worstD := -1, tol
		for i := lo + 1; i < hi; i++ {
			d := 0.0
			if l < 0.001 {
				d = math.Hypot(pts[i][0]-a[0], pts[i][1]-a[1])
			} else {
				d = math.Abs((pts[i][0]-a[0])*dy-(pts[i][1]-a[1])*dx) / l
			}
			if d > worstD {
				worst, worstD = i, d
			}
		}
		if worst >= 0 {
			keep[worst] = true
			rec(lo, worst)
			rec(worst, hi)
		}
	}
	rec(0, len(pts)-1)
	out := make([]contourPt, 0, len(pts))
	for i, p := range pts[:len(pts)-1] {
		if keep[i] {
			out = append(out, p)
		}
	}
	if len(out) < 3 {
		return loop
	}
	return out
}

// contourPath is the pure-contour prototype trace: every digit
// in the union, fine grid, no hole filling. Kept so the
// comparison sheet shows what the hybrid fixed.
func contourPath(wires []digitWire) string {
	prep := make([]preparedWire, len(wires))
	for i, w := range wires {
		prep[i] = prepareWire(w)
	}
	return traceHandContour(prep, 0.75, 0)
}

// hybridBaseCache caches traced base paths by handshape
// signature. The path carries no style/scale/mirror (those are
// fill/stroke/transform outside it), and specs are discrete,
// so one trace serves every frame, style and hand that ever
// shows that spec. Unbounded but tiny: one short path per
// distinct spec a session actually signs.
var hybridBaseCache = struct {
	sync.Mutex
	paths map[string]string
}{paths: map[string]string{}}

// hybridBasePath traces (or recalls) the contour base for a
// spec: palm + non-occlusion digit mass.
func hybridBasePath(spec signHandSpec) string {
	key := spec.signature()
	hybridBaseCache.Lock()
	if d, ok := hybridBaseCache.paths[key]; ok {
		hybridBaseCache.Unlock()
		return d
	}
	hybridBaseCache.Unlock()
	var prep []preparedWire
	for _, w := range handWires(spec) {
		if !hybridOcclusion(w) {
			prep = append(prep, prepareWire(w))
		}
	}
	d := traceHandContour(prep, 1.25, 14)
	hybridBaseCache.Lock()
	hybridBaseCache.paths[key] = d
	hybridBaseCache.Unlock()
	return d
}

// handPaddingSVG is the thenar/hypothenar/knuckle volume shade
// shared by all three skins: soft two-tone filled shapes, no
// crease lines.
func handPaddingSVG(st signStyle) string {
	return fmt.Sprintf(
		`<path data-palm-padding="thenar" d="M-18.5 4 Q-19.5 16 -12 24 Q-5 27 -2.5 18 Q-1 7 -7 0 Q-15 -3 -18.5 4 Z" fill="%s" opacity="0.30" stroke="none"/>`+
			`<path data-palm-padding="hypothenar" d="M13 0 Q19.5 4 18.5 14 Q17.5 22 12 24 Q8 19 9 9 Q10 2 13 0 Z" fill="%s" opacity="0.26" stroke="none"/>`+
			`<path data-palm-padding="knuckle" d="M-17 -6 Q0 -11 17 -6 Q17 0 0 -1 Q-17 0 -17 -6 Z" fill="%s" opacity="0.18" stroke="none"/>`,
		st.SkinShade, st.SkinShade, st.SkinShade)
}

// handHybridSVGStyled is the frame renderer: contour base +
// padding + filled-U occlusion digits, in the same
// group/transform contract as the other skins. The group names
// which digits the base carries and which draw over it, so a
// frame can be audited for all five digits even though the
// base is one path.
func handHybridSVGStyled(x, y, depth float64, spec signHandSpec, name string, mirror, orientation float64, st signStyle) string {
	_, _, pscale := projectSign(signPoint3{x, y, depth})
	var baseNames, occNames []string
	var occ strings.Builder
	for _, w := range handWires(spec) {
		if hybridOcclusion(w) {
			occNames = append(occNames, w.name)
			writeDigit(&occ, w.svg(st))
		} else {
			baseNames = append(baseNames, w.name)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<g data-hand-shape="%s" data-hand-spec="%s" data-hand-renderer="hybrid" data-hand-base-digits="%s" data-hand-occlusion-digits="%s" data-orientation="%.0f" data-depth="%.2f" transform="translate(%.1f %.1f) rotate(%.1f) scale(%.2f %.2f)" stroke="%s" stroke-width="%.1f" stroke-linecap="round" fill="%s">`,
		xmlEscape(name), xmlEscape(spec.signature()), strings.Join(baseNames, ","), strings.Join(occNames, ","),
		orientation, depth, x, y, orientation, mirror*1.22*pscale*st.HandScale, 1.22*pscale*st.HandScale, st.Ink, 2.1*st.OutlineScale, st.Skin)
	fmt.Fprintf(&b, `<path data-hand-contour="1" d="%s" fill="%s" fill-rule="evenodd" stroke="%s" stroke-width="%.1f" stroke-linejoin="round"/>`,
		hybridBasePath(spec), st.Skin, st.Ink, 1.9*st.OutlineScale)
	b.WriteString(handPaddingSVG(st))
	b.WriteString(occ.String())
	b.WriteString(`</g>`)
	return b.String()
}

// handContourSVGStyled is the pure-contour prototype skin: one
// contoured silhouette of every digit + padding + the old
// occlusion set over it. Comparison only -- A/T/M/N vanish
// into the union, which is why the hybrid exists.
func handContourSVGStyled(x, y, depth float64, spec signHandSpec, name string, mirror, orientation float64, st signStyle) string {
	_, _, pscale := projectSign(signPoint3{x, y, depth})
	wires := handWires(spec)
	var b strings.Builder
	fmt.Fprintf(&b, `<g data-hand-shape="%s" data-hand-spec="%s" data-hand-renderer="contour" data-orientation="%.0f" data-depth="%.2f" transform="translate(%.1f %.1f) rotate(%.1f) scale(%.2f %.2f)" stroke="%s" stroke-width="%.1f" stroke-linecap="round" fill="%s">`,
		xmlEscape(name), xmlEscape(spec.signature()), orientation, depth, x, y, orientation, mirror*1.22*pscale*st.HandScale, 1.22*pscale*st.HandScale, st.Ink, 2.1*st.OutlineScale, st.Skin)
	fmt.Fprintf(&b, `<path data-hand-contour="1" d="%s" fill="%s" fill-rule="evenodd" stroke="%s" stroke-width="%.1f" stroke-linejoin="round"/>`,
		contourPath(wires), st.Skin, st.Ink, 1.9*st.OutlineScale)
	b.WriteString(handPaddingSVG(st))
	for _, w := range wires {
		if w.occlusion {
			writeDigit(&b, w.svg(st))
		}
	}
	b.WriteString(`</g>`)
	return b.String()
}

// handContourInventorySheetSVG is the contour skin's legibility
// sheet: same cells as the hybrid inventory.
func handContourInventorySheetSVG(st signStyle) string {
	return signHandInventorySheetRenderer(st, handContourSVGStyled, "contour")
}
