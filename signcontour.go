package main

import (
	"fmt"
	"math"
	"strings"
)

// Wireframe-contour hand renderer (prototype, Joop 2026-12-30:
// "we could probably try e.g. a wireframe hand that gets
// contoured instead?"). The hand is defined once as a skeleton
// (digitWire joint points + width, signhand.go) plus a palm
// polygon; this renderer unions capsules around every skeleton
// segment with the palm in a signed-distance field and traces
// the silhouette with marching squares. One filled contour path
// replaces palm + five digit paths: webbing valleys are concave
// silhouette, no leg ticks, no internal lines at all.
//
// Digits lying ON the palm (thumb across/tucked/touching,
// crossed finger) are occlusion: a pure silhouette union would
// swallow them, so they draw over the contour as solid filled
// U paths -- the contour carries the silhouette, occlusion
// carries what lies in front of it. Padding shade shapes draw
// over the contour, under occlusion digits.

// palmPolygon is the palm/wrist silhouette the capsules union
// with: knuckle ridge top, wrist stub bottom (same outline the
// filled-U renderer strokes).
var palmPolygon = [][2]float64{
	{-20.5, -5}, {-22, 10}, {-17.5, 22}, {-14.5, 28}, {-12, 32},
	{-10.5, 39}, {0, 42.5}, {10.5, 39}, {12, 32}, {14.5, 28},
	{17.5, 22}, {22, 10}, {20.5, -5}, {18, -9}, {14.25, -10},
	{9.5, -7.5}, {4.75, -11}, {0, -8}, {-4.75, -11}, {-9.5, -7.5},
	{-14.25, -10}, {-18, -9},
}

// handSDF is the signed distance to the hand silhouette:
// negative inside. Union = min over palm and digit capsules.
func handSDF(wires []digitWire, x, y float64) float64 {
	d := polygonSDF(palmPolygon, x, y)
	for _, w := range wires {
		if cd := capsuleSDF(w, x, y); cd < d {
			d = cd
		}
	}
	return d
}

// capsuleSDF: distance to the wire centreline minus radius
// (width/2, tapering to fingerTipTaper at the tip; folded dome
// radius foldR). Centreline is extended a little past the base
// into the palm so the union webbing is concave, not pinched.
func capsuleSDF(w digitWire, x, y float64) float64 {
	pts := w.pts
	if len(pts) < 2 {
		return math.Inf(1)
	}
	// Cumulative length for taper interpolation.
	total := 0.0
	lens := make([]float64, len(pts)-1)
	for i := range lens {
		lens[i] = math.Hypot(pts[i+1][0]-pts[i][0], pts[i+1][1]-pts[i][1])
		total += lens[i]
	}
	radius := func(frac float64) float64 {
		if w.folded {
			return w.foldR * 0.98
		}
		return w.width / 2 * (1 - (1-fingerTipTaper)*frac)
	}
	best := math.Inf(1)
	done := 0.0
	for i := range lens {
		ax, ay := pts[i][0], pts[i][1]
		bx, by := pts[i+1][0], pts[i+1][1]
		dx, dy := bx-ax, by-ay
		t := 0.0
		if lens[i] > 0 {
			t = ((x-ax)*dx + (y-ay)*dy) / (lens[i] * lens[i])
			t = math.Max(0, math.Min(1, t))
		}
		px, py := ax+dx*t, ay+dy*t
		frac := 0.0
		if total > 0 {
			frac = (done + lens[i]*t) / total
		}
		if d := math.Hypot(x-px, y-py) - radius(frac); d < best {
			best = d
		}
		done += lens[i]
	}
	return best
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

type contourPt [2]float64

// contourPath traces the iso-0 silhouette of the hand SDF with
// marching squares on a grid, chains segments into loops (outer
// silhouette + any enclosed hole, e.g. the O ring), smooths each
// loop with one Chaikin pass, and returns one path's d attribute.
// Grid step 0.75 hand-local units: the 2.5-unit gap between
// selected fingers survives with margin.
func contourPath(wires []digitWire) string {
	x0, x1 := -36.0, 36.0
	y0, y1 := -60.0, 50.0
	step := 0.75
	nx := int((x1-x0)/step) + 1
	ny := int((y1-y0)/step) + 1
	field := make([]float64, nx*ny)
	for j := 0; j < ny; j++ {
		for i := 0; i < nx; i++ {
			field[j*nx+i] = handSDF(wires, x0+float64(i)*step, y0+float64(j)*step)
		}
	}
	// Edge interpolation points, cached per grid edge so adjacent
	// cells share exact endpoints for chaining.
	interp := func(ax, ay, av, bx, by, bv float64) contourPt {
		t := av / (av - bv)
		return contourPt{ax + (bx-ax)*t, ay + (by-ay)*t}
	}
	var segs [][2]contourPt
	for j := 0; j+1 < ny; j++ {
		for i := 0; i+1 < nx; i++ {
			// Corners: a top-left, b top-right, c bottom-right, d bottom-left.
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
			// Standard marching-squares segment table (saddles 5/10
			// resolved as two separate segments).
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
	// Chain segments into loops by rounded endpoint key.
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
			loops = append(loops, chaikin(loop))
		}
	}
	var b strings.Builder
	for _, loop := range loops {
		for i, p := range loop {
			if i == 0 {
				fmt.Fprintf(&b, "M%.1f %.1f", p[0], p[1])
			} else {
				fmt.Fprintf(&b, " L%.1f %.1f", p[0], p[1])
			}
		}
		b.WriteString(" Z")
	}
	return b.String()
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

// handContourSVGStyled renders a hand as one contoured
// silhouette + padding shade + occlusion digits, in the same
// group/transform contract as handSpecSVGStyled.
func handContourSVGStyled(x, y, depth float64, spec signHandSpec, name string, mirror, orientation float64, st signStyle) string {
	_, _, pscale := projectSign(signPoint3{x, y, depth})
	wires := handWires(spec)
	var b strings.Builder
	fmt.Fprintf(&b, `<g data-hand-shape="%s" data-hand-spec="%s" data-hand-renderer="contour" data-orientation="%.0f" data-depth="%.2f" transform="translate(%.1f %.1f) rotate(%.1f) scale(%.2f %.2f)" stroke="%s" stroke-width="%.1f" stroke-linecap="round" fill="%s">`,
		xmlEscape(name), xmlEscape(spec.signature()), orientation, depth, x, y, orientation, mirror*1.22*pscale*st.HandScale, 1.22*pscale*st.HandScale, st.Ink, 2.1*st.OutlineScale, st.Skin)
	fmt.Fprintf(&b, `<path data-hand-contour="1" d="%s" fill="%s" fill-rule="evenodd" stroke="%s" stroke-width="%.1f" stroke-linejoin="round"/>`,
		contourPath(wires), st.Skin, st.Ink, 1.9*st.OutlineScale)
	fmt.Fprintf(&b,
		`<path data-palm-padding="thenar" d="M-18.5 4 Q-19.5 16 -12 24 Q-5 27 -2.5 18 Q-1 7 -7 0 Q-15 -3 -18.5 4 Z" fill="%s" opacity="0.30" stroke="none"/>`+
			`<path data-palm-padding="hypothenar" d="M13 0 Q19.5 4 18.5 14 Q17.5 22 12 24 Q8 19 9 9 Q10 2 13 0 Z" fill="%s" opacity="0.26" stroke="none"/>`,
		st.SkinShade, st.SkinShade)
	for _, w := range wires {
		if w.occlusion {
			writeDigit(&b, w.svg(st))
		}
	}
	b.WriteString(`</g>`)
	return b.String()
}

// handContourInventorySheetSVG is the contour renderer's
// legibility sheet: same cells as signHandInventorySheetSVG.
func handContourInventorySheetSVG(st signStyle) string {
	alpha := aslManualAlphabet()
	presets := signShapePresets()
	var cells []handSheetCell
	for _, l := range []string{"B", "A", "S", "T", "V", "W", "Y", "I", "L", "C", "O", "X", "G", "F"} {
		def := alpha[l]
		cells = append(cells, handSheetCell{
			Label: l + "-hand", Sub: def.shortSignature(), Spec: def.Spec,
			Name: "letter-" + l, Orientation: def.Orientation, Motion: def.Motion,
		})
	}
	for _, n := range []string{"claw", "open"} {
		cells = append(cells, handSheetCell{Label: n, Spec: presets[n], Name: n})
	}
	const cw, ch, cols = 160, 208, 4
	rows := (len(cells) + cols - 1) / cols
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d"><rect width="%d" height="%d" fill="%s"/><text x="16" y="30" font-family="sans-serif" font-size="19" font-weight="700" fill="%s">Handshape inventory contour (%s)</text>`,
		cols*cw, rows*ch+44, cols*cw, rows*ch+44, cols*cw, rows*ch+44, st.BG, st.Ink, st.Name)
	for i, c := range cells {
		cx := float64((i%cols)*cw) + cw/2
		cy := float64((i/cols)*ch) + 44 + 82
		cellScale := 0.95 * 1.28 / st.HandScale
		if cellScale > 0.95 {
			cellScale = 0.95
		}
		fmt.Fprintf(&b, `<g transform="translate(%.0f %.0f) scale(%.2f)">%s</g>`, cx, cy, cellScale,
			handContourSVGStyled(0, 0, 0, c.Spec, c.Name, 1, c.Orientation, st))
		sub := c.Sub
		if sub == "" {
			sub = c.Spec.shortSignature()
		}
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" text-anchor="middle" font-family="sans-serif" font-size="17" font-weight="700" fill="%s">%s</text><text x="%.0f" y="%.0f" text-anchor="middle" font-family="monospace" font-size="8.5" fill="%s">%s</text>`,
			cx, cy+76, st.Ink, xmlEscape(c.Label), cx, cy+90, st.SubInk, xmlEscape(sub))
	}
	b.WriteString(`</svg>`)
	return b.String()
}
