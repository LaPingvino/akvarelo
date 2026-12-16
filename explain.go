package main

// Explainer additions: a camera, richer keyframes, and native diagram
// primitives.
//
// The novel needs characters standing on a set, and the scene format was
// built for exactly that: elements drift in x and y and fade. An explainer
// needs something else -- a camera that moves through a drawing, shapes with
// exact coordinates, and labels that appear as they are spoken about.
//
// The camera is the important one. Some ideas are a zoom: you show a thing,
// then show that it was one cell of a larger thing, then that that was one
// cell again, without ever cutting. A cut lets the viewer believe two
// pictures are unrelated; a continuous move makes it impossible. That is the
// whole reason this file exists.

import (
	"fmt"
	"math"
	"strings"
)

// ---------------------------------------------------------------- easing

// easeAt maps linear progress to eased progress.
//
// smooth is the default and matches what the scene format already did.
// linear matters more than it looks: a continuous zoom that eases at every
// keyframe visibly stutters, because each segment slows to a stop at a point
// the viewer is not supposed to notice.
func easeAt(name string, f float64) float64 {
	if f < 0 {
		f = 0
	} else if f > 1 {
		f = 1
	}
	switch name {
	case "linear":
		return f
	case "in": // accelerate away from rest
		return f * f
	case "out": // decelerate into rest
		return 1 - (1-f)*(1-f)
	case "cubic", "in-out", "inout":
		if f < 0.5 {
			return 4 * f * f * f
		}
		p := -2*f + 2
		return 1 - p*p*p/2
	case "out-cubic", "outcubic":
		p := 1 - f
		return 1 - p*p*p
	case "in-cubic", "incubic":
		return f * f * f
	case "back", "overshoot": // subtle tactile overshoot pop-in
		const c1 = 1.70158
		const c3 = c1 + 1
		p := f - 1
		return 1 + c3*p*p*p + c1*p*p
	case "elastic":
		if f == 0 || f == 1 {
			return f
		}
		return math.Pow(2, -10*f)*math.Sin((f*10-0.75)*(2*math.Pi/3)) + 1
	case "exp": // constant *relative* rate -- the honest easing for zoom
		return f // handled multiplicatively by the caller
	default: // "smooth"
		return f * f * (3 - 2*f)
	}
}

// ---------------------------------------------------------------- camera

// CameraKey is where the camera is looking at one moment: the scene-space
// point held in the centre of frame, and how magnified it is.
type CameraKey struct {
	Time float64 `json:"time"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
	Ease string  `json:"ease,omitempty"`
}

// cameraAt interpolates the camera at time t.
//
// Zoom is interpolated geometrically, not linearly. A linear ramp from 1x to
// 64x spends almost all its time in the last few multiples and arrives as a
// lurch; interpolating the logarithm makes the apparent rate of zoom
// constant, which is what "flying in" is supposed to feel like.
func cameraAt(scene Scene, t float64) (cx, cy, zoom float64) {
	w, h := float64(scene.Width), float64(scene.Height)
	if len(scene.Camera) == 0 {
		return w / 2, h / 2, 1
	}
	keys := scene.Camera
	norm := func(k CameraKey) CameraKey {
		if k.Zoom == 0 {
			k.Zoom = 1
		}
		return k
	}
	first, last := norm(keys[0]), norm(keys[len(keys)-1])
	if t <= first.Time {
		return first.X, first.Y, first.Zoom
	}
	if t >= last.Time {
		return last.X, last.Y, last.Zoom
	}
	for i := 0; i < len(keys)-1; i++ {
		a, b := norm(keys[i]), norm(keys[i+1])
		if t < a.Time || t >= b.Time {
			continue
		}
		f := 0.0
		if span := b.Time - a.Time; span > 0 {
			f = (t - a.Time) / span
		}
		f = easeAt(a.Ease, f)
		return a.X + (b.X-a.X)*f,
			a.Y + (b.Y-a.Y)*f,
			math.Exp(math.Log(a.Zoom) + (math.Log(b.Zoom)-math.Log(a.Zoom))*f)
	}
	return last.X, last.Y, last.Zoom
}

// cameraTransform is the SVG group transform that puts the camera where
// cameraAt says it is.
func cameraTransform(scene Scene, t float64) (string, float64) {
	cx, cy, zoom := cameraAt(scene, t)
	if len(scene.Camera) == 0 {
		return "", 1
	}
	return fmt.Sprintf(`<g transform="translate(%.2f,%.2f) scale(%.5f) translate(%.2f,%.2f)">`,
		float64(scene.Width)/2, float64(scene.Height)/2, zoom, -cx, -cy), zoom
}

// ---------------------------------------------------------------- reveal

// revealClip wipes an element in over a bounding box. This stands in for
// Manim's Create(): strictly it is a wipe rather than a pen following the
// outline, but it works on any SVG -- text, a cached character render, a
// wobbled path -- without needing to know path lengths, and at speed the
// difference is not visible.
func revealClip(id string, r float64, x, y, w, h float64, dir string) (string, string) {
	if r >= 0.999 {
		return "", ""
	}
	if r < 0 {
		r = 0
	}
	cx, cy, cw, ch := x, y, w*r, h
	switch dir {
	case "up":
		ch = h * r
		cy = y + h - ch
		cw = w
	case "down":
		ch, cw = h*r, w
	case "left":
		cx = x + w - w*r
	}
	def := fmt.Sprintf(`<clipPath id="%s"><rect x="%.1f" y="%.1f" width="%.1f" height="%.1f"/></clipPath>`,
		id, cx, cy, cw, ch)
	return def, fmt.Sprintf(` clip-path="url(#%s)"`, id)
}

// ---------------------------------------------------------------- shapes

// renderShapeSVG draws a native diagram primitive in scene coordinates.
//
// These are drawn with the same wobbler the characters use, so a diagram
// looks like the rest of the film: something drawn by hand, not emitted by a
// vendor's slide template. That is not only taste -- a wobbly box is read as
// an argument someone is making, and a crisp one as a fact being asserted.
//
// strokeWidth is divided by the camera zoom, so lines keep their apparent
// thickness however far in the camera flies.
type drawStyle struct {
	Wobble float64
	Sans   string
	Mono   string
	Radius float64
	Ink    string
}

// styleOf reads the scene's drawing style, defaulting to the film's
// hand-drawn look so existing scenes are unaffected.
func styleOf(s Scene) drawStyle {
	ds := drawStyle{Wobble: 1.6, Sans: "", Mono: "", Radius: s.Radius, Ink: s.Ink}
	if ds.Ink == "" {
		ds.Ink = "#2b2b2b" // the film's ink, on the film's paper
	}
	if s.Wobble != nil {
		ds.Wobble = *s.Wobble
	}
	ds.Sans, ds.Mono = s.Font, s.MonoFont
	return ds
}

func (d drawStyle) sansAttr() string {
	if d.Sans == "" {
		return subFont
	}
	return fmt.Sprintf(`font-family="%s, DejaVu Sans, sans-serif"`, d.Sans)
}

func (d drawStyle) monoAttr() string {
	if d.Mono == "" {
		return `font-family="DejaVu Sans Mono, monospace"`
	}
	return fmt.Sprintf(`font-family="%s, DejaVu Sans Mono, monospace"`, d.Mono)
}

// pen draws either the film's wobbled paths or exact ones. Exact geometry is
// not merely "wobble turned off": a straight rectangle is better drawn as a
// <rect> with a corner radius than as a four-segment path, and the whole
// point of the technical style is that the shapes look intended.
type pen struct {
	wb     *wobbler
	exact  bool
	radius float64
}

func newPen(ds drawStyle, zoom float64, seed int64) pen {
	if ds.Wobble <= 0 {
		return pen{exact: true, radius: ds.Radius}
	}
	return pen{wb: newWobbler(seed, ds.Wobble/math.Max(zoom, 1))}
}

func (p pen) rect(x, y, w, h float64, attrs string) string {
	if p.exact {
		r := ""
		if p.radius > 0 {
			r = fmt.Sprintf(` rx="%.1f" ry="%.1f"`, p.radius, p.radius)
		}
		return fmt.Sprintf(`<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f"%s %s/>`,
			x, y, w, h, r, attrs)
	}
	return fmt.Sprintf(`<path d="%s" %s/>`, p.wb.rect(x, y, w, h), attrs)
}

func (p pen) line(x1, y1, x2, y2 float64, attrs string) string {
	if p.exact {
		return fmt.Sprintf(`<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" %s/>`,
			x1, y1, x2, y2, attrs)
	}
	return fmt.Sprintf(`<path d="%s" %s/>`, p.wb.line(x1, y1, x2, y2), attrs)
}

func renderShapeSVG(elem Element, ds drawStyle, zoom float64, seed int64) string {
	return renderShapeSVGReveal(elem, ds, zoom, seed, 1)
}

func renderShapeSVGReveal(elem Element, ds drawStyle, zoom float64, seed int64, reveal float64) string {
	g := elem.Geom
	num := func(i int) float64 {
		if i < len(g) {
			return g[i]
		}
		return 0
	}
	stroke := elem.Color
	if stroke == "" {
		stroke = ds.Ink
	}
	sw := elem.StrokeWidth
	if sw == 0 {
		sw = 3
	}
	sw /= zoom
	localDS := ds
	if elem.Radius > 0 {
		localDS.Radius = elem.Radius
	}
	pn := newPen(localDS, zoom, seed)
	cap := "round"
	if pn.exact {
		cap = "butt"
	}

	fillAttr := `fill="none"`
	if elem.Fill != "" {
		fillAttr = fmt.Sprintf(`fill="%s"`, elem.Fill)
	}
	dashAttr := ""
	if elem.Dash != "" {
		dashAttr = fmt.Sprintf(` stroke-dasharray="%s"`, elem.Dash)
	} else if elem.Dashed {
		d := math.Max(10/math.Max(zoom, 1), 2)
		dashAttr = fmt.Sprintf(` stroke-dasharray="%.1f,%.1f"`, d, d*0.65)
	}
	ink := fmt.Sprintf(`%s stroke="%s" stroke-width="%.2f" stroke-linecap="%s" stroke-linejoin="round"%s`,
		fillAttr, stroke, sw, cap, dashAttr)

	switch elem.Shape {
	case "rect":
		return pn.rect(num(0), num(1), num(2), num(3), ink)

	case "pill", "badge":
		x, y, w, h := num(0), num(1), num(2), num(3)
		r := h / 2
		if pn.exact {
			return fmt.Sprintf(`<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.1f" ry="%.1f" %s/>`,
				x, y, w, h, r, r, ink)
		}
		return fmt.Sprintf(`<path d="%s" %s/>`, pn.wb.rect(x, y, w, h), ink)

	case "circle":
		cx, cy, r := num(0), num(1), num(2)
		if pn.exact {
			return fmt.Sprintf(`<circle cx="%.2f" cy="%.2f" r="%.2f" %s/>`, cx, cy, r, ink)
		}
		return fmt.Sprintf(`<path d="%s" %s/>`, pn.wb.oval(cx, cy, r, r), ink)

	case "ellipse":
		cx, cy, rx, ry := num(0), num(1), num(2), num(3)
		if pn.exact {
			return fmt.Sprintf(`<ellipse cx="%.2f" cy="%.2f" rx="%.2f" ry="%.2f" %s/>`, cx, cy, rx, ry, ink)
		}
		return fmt.Sprintf(`<path d="%s" %s/>`, pn.wb.oval(cx, cy, rx, ry), ink)

	case "ring":
		// Circular progress arc/donut. Reveal sweeps the arc smoothly from 0..360°.
		cx, cy, r := num(0), num(1), num(2)
		frac := math.Min(math.Max(reveal, 0), 1)
		circ := 2 * math.Pi * r
		track := fmt.Sprintf(`<circle cx="%.2f" cy="%.2f" r="%.2f" fill="none" stroke="%s" stroke-opacity="0.18" stroke-width="%.2f"/>`,
			cx, cy, r, stroke, sw)
		if frac <= 0.001 {
			return track
		}
		dash := circ * frac
		arc := fmt.Sprintf(`<circle cx="%.2f" cy="%.2f" r="%.2f" fill="none" stroke="%s" stroke-width="%.2f" stroke-linecap="round" stroke-dasharray="%.2f %.2f" transform="rotate(-90 %.2f %.2f)"/>`,
			cx, cy, r, stroke, sw, dash, circ, cx, cy)
		return track + arc

	case "bar":
		// Gauge / progress bar: track rect + animated inner fill driven by reveal.
		x, y, w, h := num(0), num(1), num(2), num(3)
		frac := math.Min(math.Max(reveal, 0), 1)
		r := math.Min(h/2, math.Max(localDS.Radius, 4))
		fillCol := elem.Fill
		if fillCol == "" {
			fillCol = stroke
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.1f" ry="%.1f" fill="%s" fill-opacity="0.16" stroke="%s" stroke-opacity="0.35" stroke-width="%.2f"/>`,
			x, y, w, h, r, r, stroke, stroke, math.Max(sw*0.5, 1))
		if fw := w * frac; fw > 1 {
			fmt.Fprintf(&sb, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.1f" ry="%.1f" fill="%s"/>`,
				x, y, fw, h, r, r, fillCol)
		}
		return sb.String()

	case "panel":
		// Window / terminal chrome card with header strip and three subtle dots.
		x, y, w, h := num(0), num(1), num(2), num(3)
		r := localDS.Radius
		if r == 0 {
			r = 10
		}
		hdrH := math.Min(42, h*0.24)
		fillCol := elem.Fill
		if fillCol == "" {
			fillCol = "#121927"
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.1f" ry="%.1f" fill="%s" stroke="%s" stroke-width="%.2f"%s/>`,
			x, y, w, h, r, r, fillCol, stroke, sw, dashAttr)
		fmt.Fprintf(&sb, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="%s" stroke-opacity="0.32" stroke-width="%.2f"/>`,
			x, y+hdrH, x+w, y+hdrH, stroke, math.Max(sw*0.6, 1))
		dotColors := []string{"#F43F5E", "#F59E0B", "#10B981"}
		for di, dc := range dotColors {
			fmt.Fprintf(&sb, `<circle cx="%.1f" cy="%.1f" r="5" fill="%s" opacity="0.85"/>`,
				x+20+float64(di)*18, y+hdrH/2, dc)
		}
		if elem.Subtext != "" {
			fmt.Fprintf(&sb, `<text x="%.1f" y="%.1f" %s font-size="16" fill="%s" opacity="0.8" text-anchor="middle">%s</text>`,
				x+w/2, y+hdrH/2+5.5, ds.monoAttr(), ds.Ink, xmlEscape(elem.Subtext))
		}
		return sb.String()

	case "line":
		return pn.line(num(0), num(1), num(2), num(3), ink)

	case "curve", "curvearrow":
		// Quadratic Bezier connector: x1 y1 cx cy x2 y2.
		x1, y1, cx, cy, x2, y2 := num(0), num(1), num(2), num(3), num(4), num(5)
		d := fmt.Sprintf("M %.2f %.2f Q %.2f %.2f %.2f %.2f", x1, y1, cx, cy, x2, y2)
		var sb strings.Builder
		fmt.Fprintf(&sb, `<path d="%s" %s/>`, d, ink)
		if elem.Shape == "curvearrow" {
			ang := math.Atan2(y2-cy, x2-cx)
			head := 14 / math.Max(zoom, 1)
			for _, s := range []float64{2.6, -2.6} {
				hx := x2 - head*math.Cos(ang+s/4)
				hy := y2 - head*math.Sin(ang+s/4)
				sb.WriteString(pn.line(x2, y2, hx, hy, ink))
			}
		}
		return sb.String()

	case "arrow":
		x1, y1, x2, y2 := num(0), num(1), num(2), num(3)
		ang := math.Atan2(y2-y1, x2-x1)
		head := 14 / math.Max(zoom, 1)
		var sb strings.Builder
		sb.WriteString(pn.line(x1, y1, x2, y2, ink))
		for _, s := range []float64{2.6, -2.6} {
			hx := x2 - head*math.Cos(ang+s/4)
			hy := y2 - head*math.Sin(ang+s/4)
			sb.WriteString(pn.line(x2, y2, hx, hy, ink))
		}
		return sb.String()

	case "bracket":
		// A span marker under (or over) a range: the natural way to say
		// "these bits are the prefix and those are yours".
		x, y, w, depth := num(0), num(1), num(2), num(3)
		if depth == 0 {
			depth = 14
		}
		var sb strings.Builder
		sb.WriteString(pn.line(x, y, x+w, y, ink))
		sb.WriteString(pn.line(x, y, x, y-depth, ink))
		sb.WriteString(pn.line(x+w, y, x+w, y-depth, ink))
		return sb.String()

	case "grid":
		// cols, rows of cells filling a box: how you show that a /56 is 256
		// networks without anyone having to take your word for it.
		x, y, w, h := num(0), num(1), num(2), num(3)
		cols, rows := int(num(4)), int(num(5))
		if cols < 1 {
			cols = 1
		}
		if rows < 1 {
			rows = 1
		}
		cw, ch := w/float64(cols), h/float64(rows)
		var sb strings.Builder
		for r := 0; r < rows; r++ {
			for c := 0; c < cols; c++ {
				sb.WriteString(pn.rect(x+float64(c)*cw, y+float64(r)*ch, cw, ch, ink))
			}
		}
		return sb.String()
	}
	return ""
}

// shapeUsesOwnReveal reports shapes whose reveal channel drives internal
// geometry (arc sweep, progress bar fill) instead of an outer clip wipe.
func shapeUsesOwnReveal(shape string) bool {
	return shape == "ring" || shape == "bar"
}

// shapeBounds is the box a shape occupies, for reveal wipes.
func shapeBounds(elem Element) (x, y, w, h float64) {
	g := elem.Geom
	num := func(i int) float64 {
		if i < len(g) {
			return g[i]
		}
		return 0
	}
	switch elem.Shape {
	case "rect", "grid", "pill", "badge", "bar", "panel":
		return num(0), num(1), num(2), num(3)
	case "circle", "ring":
		cx, cy, r := num(0), num(1), num(2)
		pad := math.Max(elem.StrokeWidth, 6)
		return cx - r - pad, cy - r - pad, (r + pad) * 2, (r + pad) * 2
	case "ellipse":
		cx, cy, rx, ry := num(0), num(1), num(2), num(3)
		return cx - rx - 6, cy - ry - 6, (rx + 6) * 2, (ry + 6) * 2
	case "curve", "curvearrow":
		x1, y1, cx, cy, x2, y2 := num(0), num(1), num(2), num(3), num(4), num(5)
		minX := math.Min(x1, math.Min(cx, x2)) - 14
		minY := math.Min(y1, math.Min(cy, y2)) - 14
		maxX := math.Max(x1, math.Max(cx, x2)) + 14
		maxY := math.Max(y1, math.Max(cy, y2)) + 14
		return minX, minY, maxX - minX, maxY - minY
	case "bracket":
		d := num(3)
		if d == 0 {
			d = 14
		}
		return num(0), num(1) - d, num(2), d
	default: // line, arrow
		x1, y1, x2, y2 := num(0), num(1), num(2), num(3)
		return math.Min(x1, x2) - 10, math.Min(y1, y2) - 10,
			math.Abs(x2-x1) + 20, math.Abs(y2-y1) + 20
	}
}

// ---------------------------------------------------------------- labels

// renderTextSVG draws a label in scene coordinates.
func renderTextSVG(elem Element, ds drawStyle, zoom float64) string {
	return renderTextSVGReveal(elem, ds, zoom, 1)
}

// renderTextSVGReveal draws a label with optional background plate (Bg/Pad)
// and character-by-character typewriter reveal when elem.Typewriter is true.
func renderTextSVGReveal(elem Element, ds drawStyle, zoom float64, reveal float64) string {
	size := elem.Size
	if size == 0 {
		size = 40
	}
	color := elem.Color
	if color == "" {
		color = ds.Ink
	}
	anchor := elem.Anchor
	if anchor == "" {
		anchor = "middle"
	}
	font := ds.sansAttr()
	if elem.Mono {
		font = ds.monoAttr()
	}
	weight := ""
	if elem.Weight != "" {
		weight = fmt.Sprintf(` font-weight="%s"`, elem.Weight)
	}
	spacing := ""
	if elem.Tracking != 0 {
		spacing = fmt.Sprintf(` letter-spacing="%.2f"`, elem.Tracking)
	}
	x, y := 0.0, 0.0
	if len(elem.Geom) >= 2 {
		x, y = elem.Geom[0], elem.Geom[1]
	}

	txt := elem.Text
	showCursor := false
	if elem.Typewriter && reveal < 0.999 {
		runes := []rune(txt)
		n := int(math.Floor(float64(len(runes))*math.Max(reveal, 0) + 0.5))
		if n > len(runes) {
			n = len(runes)
		}
		txt = string(runes[:n])
		if n > 0 && n < len(runes) {
			showCursor = true
		}
	}

	var sb strings.Builder
	if elem.Bg != "" {
		bx, by, bw, bh := textBounds(elem)
		pad := elem.Pad
		if pad == 0 {
			pad = 16
		}
		r := elem.Radius
		if r == 0 {
			r = math.Max(ds.Radius, 6)
		}
		border := ""
		if elem.StrokeWidth > 0 {
			border = fmt.Sprintf(` stroke="%s" stroke-opacity="0.45" stroke-width="%.1f"`, color, elem.StrokeWidth)
		}
		fmt.Fprintf(&sb, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f" ry="%.1f" fill="%s" fill-opacity="0.90"%s/>`,
			bx-pad, by+size*0.12-pad*0.55, bw+pad*2, bh+pad*0.95, r, r, elem.Bg, border)
	}

	lines := strings.Split(txt, "\n")
	for i, line := range lines {
		display := line
		if showCursor && i == len(lines)-1 {
			display += "▌"
		}
		fmt.Fprintf(&sb,
			`<text x="%.1f" y="%.1f" %s%s%s font-size="%.1f" fill="%s" text-anchor="%s" xml:space="preserve">%s</text>`,
			x, y+float64(i)*size*1.25, font, weight, spacing, size, color, anchor, xmlEscape(display))
	}
	_ = zoom
	return sb.String()
}

func textBounds(elem Element) (x, y, w, h float64) {
	size := elem.Size
	if size == 0 {
		size = 40
	}
	lines := strings.Split(elem.Text, "\n")
	longest := 0
	for _, l := range lines {
		if len(l) > longest {
			longest = len(l)
		}
	}
	w = float64(longest) * size * 0.62
	h = float64(len(lines)) * size * 1.25
	x, y = 0, 0
	if len(elem.Geom) >= 2 {
		x, y = elem.Geom[0], elem.Geom[1]
	}
	switch elem.Anchor {
	case "", "middle":
		x -= w / 2
	case "end":
		x -= w
	}
	return x, y - size, w, h
}

// IsNative reports whether this element is drawn directly by Go rather than
// rendered through the Lua character/prop pipeline.
func (e Element) IsNative() bool { return e.Shape != "" || e.Text != "" || e.Image != "" }

// sanitiseID makes an element ID safe to use inside an SVG id attribute.
func sanitiseID(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// renderBackdrop draws a faint dot or line grid behind everything via the
// fast SVG <pattern> renderer in cinema.go.
func renderBackdrop(scene Scene, color string) string {
	return renderBackdropPattern(scene, color, "bd")
}
