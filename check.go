package main

// The wonkiness checker: invariant checks over a rendered comic, so
// "a lot of wonkey results" becomes a list of named violations with
// panel/element identification instead of a surprise on the page.
//
// What it catches (each was a real failure class):
//   - near-empty panel art (an art function that drew almost nothing,
//     or everything in paper colour / off-canvas)
//   - balloon/caption text that does not fit its box, a balloon body
//     taller than the strip (covering the art), a tail pointing
//     outside the picture, SFX/title lettering wider than the panel
//   - panels/balloons overlapping each other or running off the page
//   - text/background contrast too low to read, per style
//   - invalid XML, NaN/Inf coordinates, negative sizes in the SVG
//   - a style package with unparseable colours or absurd numbers
//     (unknown fields and explicit zeros are rejected earlier, in
//     comic_style.go / comic_dsl.go, at load time)
//
// Approximations, deliberately: text width uses the renderer's own
// metric (estTextWidth) plus a tolerance; ink coverage is estimated
// from shape bounding boxes in the panel's SVG (filled shapes count
// 65% of their clipped bbox, stroke-only shapes count their bbox
// half-perimeter × stroke width, images count in full; paper-coloured
// fills count only their stroke). That is crude as art criticism and
// plenty to tell "drawn" from "nearly empty". See docs/TESTING.md.
//
// Entry points: checkComicFile (what `akvarelo check` will call via
// runCheckCLI), checkDSLComic (tests, contact sheet), checkStyle,
// checkPageSVG / panelInkCoverage (single-SVG checks).

import (
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// checkIssue is one invariant violation. Severity is "error" (will
// look broken) or "warn" (likely wonky). Code is stable, for tests
// and for grepping; Where names the page/panel/element.
type checkIssue struct {
	Severity string
	Code     string
	Where    string
	Msg      string
}

func (i checkIssue) String() string {
	return fmt.Sprintf("%s [%s] %s: %s", i.Severity, i.Code, i.Where, i.Msg)
}

// checkOptions tunes the thresholds. The zero value is not usable;
// start from defaultCheckOptions.
type checkOptions struct {
	MinCoverage    float64 // panel ink coverage below this warns (fraction of picture)
	MinContrast    float64 // text-on-fill WCAG ratio below this warns
	ErrorContrast  float64 // ...and below this errors
	AccentContrast float64 // accent-on-paper ratio below this warns (large lettering)
	TextTolerance  float64 // fractional slack on estimated text width
	BoundsTol      float64 // px slack on page/panel bounds
}

func defaultCheckOptions() checkOptions {
	return checkOptions{
		MinCoverage:    0.004, // 0.4% ink: a few strokes on 1920×1080
		MinContrast:    4.5,   // WCAG AA, normal text
		ErrorContrast:  3.0,
		AccentContrast: 3.0, // WCAG AA, large text
		TextTolerance:  0.05,
		BoundsTol:      6,
	}
}

func errIssue(code, where, format string, args ...any) checkIssue {
	return checkIssue{"error", code, where, fmt.Sprintf(format, args...)}
}
func warnIssue(code, where, format string, args ...any) checkIssue {
	return checkIssue{"warn", code, where, fmt.Sprintf(format, args...)}
}

// checkComicFile loads a comic DSL file, resolves its style (explicit
// styleName wins, then the file's own style, then classic — the same
// rule as the comic command), renders it in memory and checks it.
// styleDirs are comicStyleDirs(projectDir, luaDir).
func checkComicFile(path, luaDir, styleName string, styleDirs []string, opts checkOptions) ([]checkIssue, error) {
	dsl, err := loadComicDSL(path, luaDir)
	if err != nil {
		return nil, err
	}
	defer dsl.L.Close()
	if styleName == "" {
		styleName = dsl.Style
	}
	if styleName == "" {
		styleName = "classic"
	}
	st, err := comicStyleFor(styleName, styleDirs...)
	if err != nil {
		return nil, err
	}
	return checkDSLComic(dsl, st, comicPerPage, opts)
}

// checkDSLComic renders a loaded DSL comic and checks every page and
// panel. It does not close the comic's Lua state.
func checkDSLComic(dsl *dslComic, st comicStyle, perPage int, opts checkOptions) ([]checkIssue, error) {
	if perPage <= 0 {
		perPage = comicPerPage
	}
	panels, frames, err := dslComicPanels(dsl, st)
	if err != nil {
		return nil, err
	}
	issues := checkStyle(st, opts)
	nPages := (len(panels) + perPage - 1) / perPage
	for p := 0; p < nPages; p++ {
		lo, hi := p*perPage, min((p+1)*perPage, len(panels))
		pagePanels, pageFrames := panels[lo:hi], frames[lo:hi]
		svg := comicPageSVG(pagePanels, pageFrames, "", p+1, nPages, dsl.Title, st)
		issues = append(issues, checkPageSVG(svg, fmt.Sprintf("page %d", p+1), opts)...)
		issues = append(issues, checkPanels(pagePanels, pageFrames, p+1, lo, st, opts)...)
	}
	return issues, nil
}

// checkPanels checks one page's panels: layout, balloon geometry,
// lettering fit, tail aim, art coverage, overlaps.
func checkPanels(panels []comicPanel, frames []string, pageNo, panelOffset int, st comicStyle, opts checkOptions) []checkIssue {
	var issues []checkIssue
	boxes := comicPanelBoxes(panels, pageNo)
	type rect struct{ x, y, w, h float64 }
	var balloons []rect
	var balloonWhere []string
	for i, panel := range panels {
		where := fmt.Sprintf("page %d panel %d", pageNo, panelOffset+i+1)
		box := boxes[i]
		if box.X < -opts.BoundsTol || box.Y < -opts.BoundsTol ||
			box.X+comicPanelW > comicPageW+opts.BoundsTol ||
			box.Y+comicPanelH2 > comicPageH+opts.BoundsTol {
			issues = append(issues, errIssue("panel-off-page", where,
				"panel border at (%.0f,%.0f) %dx%d runs off the %dx%d page (too many panels per page?)",
				box.X, box.Y, comicPanelW, comicPanelH2, comicPageW, comicPageH))
		}
		for j := 0; j < i; j++ {
			o := boxes[j]
			if overlapArea(box.X, box.Y, comicPanelW, comicPanelH2, o.X, o.Y, comicPanelW, comicPanelH2) > opts.BoundsTol {
				issues = append(issues, errIssue("panel-overlap", where,
					"overlaps panel %d", panelOffset+j+1))
			}
		}
		// Art coverage: a panel that asked for art must not be
		// (nearly) empty. A text-only panel has no frame.
		if i < len(frames) && frames[i] != "" {
			cov, shapes, covIssues := panelInkCoverage(frames[i], where+" art")
			issues = append(issues, covIssues...)
			if shapes == 0 || cov == 0 {
				issues = append(issues, errIssue("empty-art", where,
					"art drew nothing visible (coverage %.3f%%, %d shapes)", cov*100, shapes))
			} else if cov < opts.MinCoverage {
				issues = append(issues, warnIssue("near-empty-art", where,
					"art ink coverage %.3f%% is below %.3f%% — nearly empty panel?",
					cov*100, opts.MinCoverage*100))
			}
		}
		// Balloon / caption geometry, from the renderer's own
		// geometry function so check and draw cannot drift.
		if bb, ok := comicBalloonGeometry(panel, box.X, box.Y, "", st); ok {
			kind := "balloon"
			if bb.Caption {
				kind = "caption"
			}
			if bb.BY+bb.BH > box.Y+comicStripH+opts.BoundsTol {
				issues = append(issues, errIssue("balloon-covers-art", where,
					"%s body is %.0fpx tall, strip is %dpx: it covers the picture",
					kind, bb.BH, comicStripH))
			}
			if bb.BX < box.X-opts.BoundsTol || bb.BX+bb.BW > box.X+comicPanelW+opts.BoundsTol {
				issues = append(issues, errIssue("balloon-outside-panel", where,
					"%s body x %.0f..%.0f escapes panel x %.0f..%.0f",
					kind, bb.BX, bb.BX+bb.BW, box.X, box.X+comicPanelW))
			}
			textW := bb.BW - 36 // 18px padding each side (comicBalloonText)
			type lettering struct {
				text string
				bold bool
			}
			var lines []lettering
			if bb.NameLine {
				lines = append(lines, lettering{bb.Name, true})
			}
			for _, ln := range bb.Lines {
				lines = append(lines, lettering{ln, false})
			}
			for _, ln := range lines {
				w := estTextWidth(ln.text, st.FontSize)
				if ln.bold {
					w = estBoldWidth(ln.text, st.FontSize)
				}
				if w > textW*(1+opts.TextTolerance) {
					issues = append(issues, errIssue("text-overflow", where,
						"%s line %q est. %.0fpx wide, box holds %.0fpx", kind, ln.text, w, textW))
				}
			}
			if bb.TailOK && !bb.Caption {
				if bb.TipX < box.X-opts.BoundsTol || bb.TipX > box.X+comicPanelW+opts.BoundsTol ||
					bb.TipY < box.ImgY-opts.BoundsTol || bb.TipY > box.ImgY+comicPanelH+opts.BoundsTol {
					issues = append(issues, errIssue("tail-outside-picture", where,
						"tail tip (%.0f,%.0f) is outside the picture (x %.0f..%.0f, y %.0f..%.0f)",
						bb.TipX, bb.TipY, box.X, box.X+comicPanelW, box.ImgY, box.ImgY+comicPanelH))
				}
			}
			r := rect{bb.BX, bb.BY, bb.BW, bb.BH}
			for j, o := range balloons {
				if overlapArea(r.x, r.y, r.w, r.h, o.x, o.y, o.w, o.h) > opts.BoundsTol*opts.BoundsTol {
					issues = append(issues, errIssue("balloon-overlap", where,
						"%s overlaps the balloon/caption of %s", kind, balloonWhere[j]))
				}
			}
			balloons = append(balloons, r)
			balloonWhere = append(balloonWhere, where)
		}
		// SFX / title lettering over the picture (auto-shrunk by
		// comicOverlay; flag when even the floor size overflows).
		if panel.sfx != "" {
			size := fitFontSize(panel.sfx, 58, comicPanelW-36, 20)
			if w := estBoldWidth(panel.sfx, size); w > (comicPanelW-36)*(1+opts.TextTolerance) {
				issues = append(issues, errIssue("sfx-overflow", where,
					"SFX %q est. %.0fpx wide at floor size %.0f, panel holds %dpx",
					panel.sfx, w, size, comicPanelW-36))
			}
		}
		if panel.title != "" {
			size := fitFontSize(panel.title, 44, comicPanelW-36, 18)
			if w := estBoldWidth(panel.title, size); w > (comicPanelW-36)*(1+opts.TextTolerance) {
				issues = append(issues, errIssue("title-overflow", where,
					"panel title %q est. %.0fpx wide at floor size %.0f, panel holds %dpx",
					panel.title, w, size, comicPanelW-36))
			}
		}
	}
	return issues
}

func overlapArea(ax, ay, aw, ah, bx, by, bw, bh float64) float64 {
	w := math.Min(ax+aw, bx+bw) - math.Max(ax, bx)
	h := math.Min(ay+ah, by+bh) - math.Max(ay, by)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

// checkStyle validates a style's colours and numbers and the
// contrast of every text/background pair it sets.
func checkStyle(st comicStyle, opts checkOptions) []checkIssue {
	var issues []checkIssue
	colours := map[string]string{
		"fill": st.Fill, "caption_fill": st.CaptionFill,
		"caption_text": st.CaptionText, "text": st.Text,
		"stroke": st.Stroke, "accent": st.Accent,
	}
	names := make([]string, 0, len(colours))
	for n := range colours {
		names = append(names, n)
	}
	sort.Strings(names) // deterministic issue order
	for _, n := range names {
		if _, _, _, ok := parseHexColour(colours[n]); !ok {
			issues = append(issues, errIssue("style-colour", "style",
				"%s = %q is not a #rgb/#rrggbb colour", n, colours[n]))
		}
	}
	if st.FontSize < 10 || st.FontSize > 48 {
		issues = append(issues, warnIssue("style-font-size", "style",
			"font_size %g outside 10..48", st.FontSize))
	}
	if st.StrokeWidth < 0 || st.Radius < 0 || st.TailHalf < 0 {
		issues = append(issues, errIssue("style-negative", "style",
			"negative stroke_width/radius/tail_width in %+v", st))
	}
	pairs := []struct {
		what     string
		fg, bg   string
		min, err float64
	}{
		{"balloon text on balloon fill", st.Text, st.Fill, opts.MinContrast, opts.ErrorContrast},
		{"caption text on caption fill", st.CaptionText, st.CaptionFill, opts.MinContrast, opts.ErrorContrast},
		{"accent (SFX/title) on paper", st.Accent, comicPaper, opts.AccentContrast, 0},
		{"balloon stroke on balloon fill", st.Stroke, st.Fill, opts.AccentContrast, 0},
	}
	for _, p := range pairs {
		ratio, ok := contrastRatio(p.fg, p.bg)
		if !ok {
			continue // already reported as style-colour
		}
		if p.err > 0 && ratio < p.err {
			issues = append(issues, errIssue("contrast", "style",
				"%s: %s on %s is %.2f:1, below %.1f:1", p.what, p.fg, p.bg, ratio, p.err))
		} else if ratio < p.min {
			issues = append(issues, warnIssue("contrast", "style",
				"%s: %s on %s is %.2f:1, below %.1f:1", p.what, p.fg, p.bg, ratio, p.min))
		}
	}
	return issues
}

// parseHexColour parses #rgb or #rrggbb.
func parseHexColour(s string) (r, g, b float64, ok bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	if len(s) == 4 && s[0] == '#' {
		s = "#" + string([]byte{s[1], s[1], s[2], s[2], s[3], s[3]})
	}
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255, true
}

// contrastRatio is the WCAG 2.x contrast ratio between two colours.
func contrastRatio(fg, bg string) (float64, bool) {
	lum := func(s string) (float64, bool) {
		r, g, b, ok := parseHexColour(s)
		if !ok {
			return 0, false
		}
		lin := func(c float64) float64 {
			if c <= 0.03928 {
				return c / 12.92
			}
			return math.Pow((c+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b), true
	}
	lf, ok1 := lum(fg)
	lb, ok2 := lum(bg)
	if !ok1 || !ok2 {
		return 0, false
	}
	if lf < lb {
		lf, lb = lb, lf
	}
	return (lf + 0.05) / (lb + 0.05), true
}

// ---- SVG parsing (shared by page checks and coverage) ----

// svgShape is one drawable element with its bounding box already
// mapped into the root SVG's coordinate space. Bboxes are
// approximations: path control points count (overestimates curves),
// text uses estTextWidth.
type svgShape struct {
	Kind       string // rect, circle, path, text, image, ...
	X, Y, W, H float64
	Fill       string // inherited fill ("none" when unfilled)
	Stroke     string
	StrokeW    float64
	FontSize   float64
	Text       string
	Clipped    bool // inside a nested <svg>: clipped to its viewport
	ClipX      float64
	ClipY      float64
	ClipW      float64
	ClipH      float64
	anchorX    float64 // text: anchor point in root coords
	anchor     string  // text: text-anchor value
}

type affine struct{ a, b, c, d, e, f float64 }

func identAffine() affine { return affine{1, 0, 0, 1, 0, 0} }
func (m affine) apply(x, y float64) (float64, float64) {
	return m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f
}
func (m affine) then(n affine) affine { // apply m first, then n
	return affine{
		n.a*m.a + n.c*m.b, n.b*m.a + n.d*m.b,
		n.a*m.c + n.c*m.d, n.b*m.c + n.d*m.d,
		n.a*m.e + n.c*m.f + n.e, n.b*m.e + n.d*m.f + n.f,
	}
}

var (
	svgNumberRe    = regexp.MustCompile(`-?\d*\.?\d+(?:[eE][-+]?\d+)?`)
	svgTransformRe = regexp.MustCompile(`(translate|scale|rotate)\(([^)]*)\)`)
)

// parseSVG tokenises an SVG document into shapes. It also reports
// invalid XML, NaN/Inf attribute values and negative sizes as
// issues. rootW/rootH come from the root viewBox (0 when absent).
func parseSVG(svg, where string) (shapes []svgShape, rootW, rootH float64, issues []checkIssue) {
	dec := xml.NewDecoder(strings.NewReader(svg))
	type frame struct {
		name     string
		m        affine
		fill     string
		stroke   string
		strokeW  float64
		fontSize float64
		clip     *svgShape // nested-svg viewport, root coords
		shapeIdx int       // index of this element's shape, -1
	}
	stack := []frame{{name: "", m: identAffine(), fill: "#000000", stroke: "none", strokeW: 1, fontSize: 16, shapeIdx: -1}}
	attr := func(el xml.StartElement, name string) string {
		for _, a := range el.Attr {
			if a.Name.Local == name {
				return a.Value
			}
		}
		return ""
	}
	num := func(el xml.StartElement, name string, def float64) float64 {
		v := attr(el, name)
		if v == "" {
			return def
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return def
		}
		return f
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			if err.Error() != "EOF" {
				issues = append(issues, errIssue("invalid-xml", where, "%v", err))
			}
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			parent := stack[len(stack)-1]
			fr := parent
			fr.name = t.Name.Local
			fr.shapeIdx = -1
			for _, a := range t.Attr {
				// Skip data URIs: base64 legitimately contains the
				// substrings "NaN" and "Inf".
				if strings.HasPrefix(a.Value, "data:") {
					continue
				}
				if strings.Contains(a.Value, "NaN") || strings.Contains(a.Value, "Inf") {
					v := a.Value
					if len(v) > 60 {
						v = v[:60] + "…"
					}
					issues = append(issues, errIssue("nan-inf", where,
						"<%s %s=%q> contains NaN/Inf", t.Name.Local, a.Name.Local, v))
				}
			}
			if v := attr(t, "fill"); v != "" {
				fr.fill = v
			}
			if v := attr(t, "stroke"); v != "" {
				fr.stroke = v
			}
			if v := attr(t, "stroke-width"); v != "" {
				fr.strokeW = num(t, "stroke-width", fr.strokeW)
				if fr.strokeW < 0 {
					issues = append(issues, errIssue("negative-size", where,
						"<%s> stroke-width %g", t.Name.Local, fr.strokeW))
				}
			}
			if v := attr(t, "font-size"); v != "" {
				fr.fontSize = num(t, "font-size", fr.fontSize)
			}
			if v := attr(t, "transform"); v != "" {
				fr.m = parseTransform(v).then(fr.m)
			}
			switch t.Name.Local {
			case "svg":
				vb := svgNumberRe.FindAllString(attr(t, "viewBox"), -1)
				var vbX, vbY, vbW, vbH float64
				if len(vb) == 4 {
					vbX, _ = strconv.ParseFloat(vb[0], 64)
					vbY, _ = strconv.ParseFloat(vb[1], 64)
					vbW, _ = strconv.ParseFloat(vb[2], 64)
					vbH, _ = strconv.ParseFloat(vb[3], 64)
				}
				if len(stack) == 1 { // root
					rootW, rootH = vbW, vbH
				} else {
					x, y := num(t, "x", 0), num(t, "y", 0)
					w, h := num(t, "width", vbW), num(t, "height", vbH)
					if w == 0 && vbW > 0 { // width="100%" or absent: fill parent viewport
						if parent.clip != nil {
							w = parent.clip.ClipW
						}
					}
					if h == 0 && vbH > 0 && parent.clip != nil {
						h = parent.clip.ClipH
					}
					// viewport in root coords (parent transform, axis-aligned in practice)
					cx, cy := parent.m.apply(x, y)
					cx2, cy2 := parent.m.apply(x+w, y+h)
					clip := svgShape{ClipX: math.Min(cx, cx2), ClipY: math.Min(cy, cy2),
						ClipW: math.Abs(cx2 - cx), ClipH: math.Abs(cy2 - cy)}
					fr.clip = &clip
					if vbW > 0 && vbH > 0 && w > 0 && h > 0 {
						// preserveAspectRatio="xMidYMid meet" (the default)
						s := math.Min(w/vbW, h/vbH)
						ox := x + (w-vbW*s)/2 - vbX*s
						oy := y + (h-vbH*s)/2 - vbY*s
						fr.m = affine{s, 0, 0, s, ox, oy}.then(parent.m)
					} else {
						fr.m = affine{1, 0, 0, 1, x, y}.then(parent.m)
					}
				}
			case "rect", "circle", "ellipse", "line", "polyline", "polygon", "path", "image", "text":
				sh := svgShape{Kind: t.Name.Local, Fill: fr.fill, Stroke: fr.stroke,
					StrokeW: fr.strokeW, FontSize: fr.fontSize}
				if fr.clip != nil {
					sh.Clipped = true
					sh.ClipX, sh.ClipY, sh.ClipW, sh.ClipH = fr.clip.ClipX, fr.clip.ClipY, fr.clip.ClipW, fr.clip.ClipH
				}
				var pts [][2]float64
				add := func(x, y float64) { pts = append(pts, [2]float64{x, y}) }
				neg := func(name string, v float64) {
					if v < 0 {
						issues = append(issues, errIssue("negative-size", where,
							"<%s> %s=%g", t.Name.Local, name, v))
					}
				}
				switch t.Name.Local {
				case "rect", "image":
					x, y := num(t, "x", 0), num(t, "y", 0)
					w, h := num(t, "width", 0), num(t, "height", 0)
					neg("width", w)
					neg("height", h)
					add(x, y)
					add(x+w, y+h)
					if t.Name.Local == "image" {
						sh.Fill = "image"
					}
				case "circle":
					cx, cy, r := num(t, "cx", 0), num(t, "cy", 0), num(t, "r", 0)
					neg("r", r)
					add(cx-r, cy-r)
					add(cx+r, cy+r)
				case "ellipse":
					cx, cy := num(t, "cx", 0), num(t, "cy", 0)
					rx, ry := num(t, "rx", 0), num(t, "ry", 0)
					neg("rx", rx)
					neg("ry", ry)
					add(cx-rx, cy-ry)
					add(cx+rx, cy+ry)
				case "line":
					add(num(t, "x1", 0), num(t, "y1", 0))
					add(num(t, "x2", 0), num(t, "y2", 0))
				case "polyline", "polygon", "path":
					if t.Name.Local == "path" {
						for _, p := range parsePathPoints(attr(t, "d")) {
							add(p[0], p[1])
						}
					} else {
						nums := svgNumberRe.FindAllString(attr(t, "points"), -1)
						for i := 0; i+1 < len(nums); i += 2 {
							x, _ := strconv.ParseFloat(nums[i], 64)
							y, _ := strconv.ParseFloat(nums[i+1], 64)
							add(x, y)
						}
					}
				case "text":
					x, y := num(t, "x", 0), num(t, "y", 0)
					// width filled in when the text content arrives
					add(x, y-fr.fontSize)
					add(x, y)
					sh.anchor = attr(t, "text-anchor")
				}
				if len(pts) > 0 {
					minX, minY := math.Inf(1), math.Inf(1)
					maxX, maxY := math.Inf(-1), math.Inf(-1)
					for _, p := range pts {
						gx, gy := fr.m.apply(p[0], p[1])
						minX, minY = math.Min(minX, gx), math.Min(minY, gy)
						maxX, maxY = math.Max(maxX, gx), math.Max(maxY, gy)
					}
					sh.X, sh.Y, sh.W, sh.H = minX, minY, maxX-minX, maxY-minY
					sh.anchorX = sh.X
					fr.shapeIdx = len(shapes)
					shapes = append(shapes, sh)
				}
			}
			stack = append(stack, fr)
		case xml.CharData:
			top := &stack[len(stack)-1]
			if top.name == "text" && top.shapeIdx >= 0 {
				sh := &shapes[top.shapeIdx]
				sh.Text += string(t)
				w := estTextWidth(sh.Text, sh.FontSize)
				if sh.FontSize > 0 && sh.H > 0 { // transform x-scale, via height
					w *= sh.H / sh.FontSize
				}
				sh.W = w
				switch sh.anchor {
				case "middle":
					sh.X = sh.anchorX - w/2
				case "end":
					sh.X = sh.anchorX - w
				default:
					sh.X = sh.anchorX
				}
			}
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return shapes, rootW, rootH, issues
}

func parseTransform(v string) affine {
	m := identAffine()
	for _, mm := range svgTransformRe.FindAllStringSubmatch(v, -1) {
		nums := svgNumberRe.FindAllString(mm[2], -1)
		f := func(i int, def float64) float64 {
			if i < len(nums) {
				if x, err := strconv.ParseFloat(nums[i], 64); err == nil {
					return x
				}
			}
			return def
		}
		var t affine
		switch mm[1] {
		case "translate":
			t = affine{1, 0, 0, 1, f(0, 0), f(1, 0)}
		case "scale":
			t = affine{f(0, 1), 0, 0, f(1, f(0, 1)), 0, 0}
		case "rotate":
			a := f(0, 0) * math.Pi / 180
			cos, sin := math.Cos(a), math.Sin(a)
			t = affine{cos, sin, -sin, cos, 0, 0}
			if len(nums) >= 3 {
				cx, cy := f(1, 0), f(2, 0)
				t = affine{1, 0, 0, 1, -cx, -cy}.then(t).then(affine{1, 0, 0, 1, cx, cy})
			}
		}
		m = m.then(t)
	}
	return m
}

// parsePathPoints returns every point a path visits, control points
// included (so curve bboxes overestimate slightly — safe for bounds
// and coverage). It understands the command letters the renderers
// emit (M L H V Q C Z, absolute and relative, plus S T A): naive
// number-pairing misreads H/V, which take one coordinate.
func parsePathPoints(d string) [][2]float64 {
	var pts [][2]float64
	var cx, cy, sx, sy float64 // current point, subpath start
	cmd := byte(0)
	rest := d
	nextNum := func() (float64, bool) {
		loc := svgNumberRe.FindStringIndex(rest)
		if loc == nil {
			return 0, false
		}
		// A command letter before the number means the previous
		// command ran out of arguments.
		for _, r := range rest[:loc[0]] {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				return 0, false
			}
		}
		v, _ := strconv.ParseFloat(rest[loc[0]:loc[1]], 64)
		rest = rest[loc[1]:]
		return v, true
	}
	for len(rest) > 0 {
		rest = strings.TrimLeft(rest, " \t\n,")
		if rest == "" {
			break
		}
		if c := rest[0]; (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			cmd = c
			rest = rest[1:]
			if cmd == 'Z' || cmd == 'z' {
				cx, cy = sx, sy
				pts = append(pts, [2]float64{cx, cy})
				continue
			}
		}
		if cmd == 0 {
			break
		}
		rel := cmd >= 'a' && cmd <= 'z'
		upper := cmd
		if rel {
			upper = cmd - 'a' + 'A'
		}
		// Argument count per command group.
		argc := map[byte]int{'M': 2, 'L': 2, 'T': 2, 'H': 1, 'V': 1, 'Q': 4, 'S': 4, 'C': 6, 'A': 7}[upper]
		if argc == 0 {
			break
		}
		args := make([]float64, 0, argc)
		for len(args) < argc {
			v, ok := nextNum()
			if !ok {
				break
			}
			args = append(args, v)
		}
		if len(args) < argc {
			break
		}
		abs := func(x, y float64) (float64, float64) {
			if rel {
				return cx + x, cy + y
			}
			return x, y
		}
		switch upper {
		case 'H':
			if rel {
				cx += args[0]
			} else {
				cx = args[0]
			}
			pts = append(pts, [2]float64{cx, cy})
		case 'V':
			if rel {
				cy += args[0]
			} else {
				cy = args[0]
			}
			pts = append(pts, [2]float64{cx, cy})
		case 'A':
			x, y := abs(args[5], args[6])
			pts = append(pts, [2]float64{x - args[0], y - args[1]},
				[2]float64{x + args[0], y + args[1]})
			cx, cy = x, y
		default: // M L T Q S C: pairs of points, last is the new current
			for i := 0; i+1 < len(args); i += 2 {
				x, y := abs(args[i], args[i+1])
				pts = append(pts, [2]float64{x, y})
				if i+3 >= len(args) {
					cx, cy = x, y
				}
			}
			if upper == 'M' {
				sx, sy = cx, cy
				// Further pairs after M are implicit L.
				if rel {
					cmd = 'l'
				} else {
					cmd = 'L'
				}
			}
		}
	}
	return pts
}

// checkPageSVG checks one rendered page SVG: valid XML, no NaN/Inf or
// negative sizes (from parseSVG), and no element escaping the page.
// Elements inside a panel's nested <svg> are clipped to the picture
// first — art bleeding past its canvas is clipped by the renderer,
// not wonky; lettering escaping the page is.
func checkPageSVG(svg, where string, opts checkOptions) []checkIssue {
	shapes, rootW, rootH, issues := parseSVG(svg, where)
	if rootW == 0 {
		rootW, rootH = comicPageW, comicPageH
	}
	for _, sh := range shapes {
		x, y, w, h := sh.X, sh.Y, sh.W, sh.H
		if sh.Clipped {
			x2, y2 := math.Min(x+w, sh.ClipX+sh.ClipW), math.Min(y+h, sh.ClipY+sh.ClipH)
			x, y = math.Max(x, sh.ClipX), math.Max(y, sh.ClipY)
			w, h = x2-x, y2-y
			if w <= 0 || h <= 0 {
				continue // fully clipped away inside the picture
			}
		}
		if x < -opts.BoundsTol || y < -opts.BoundsTol ||
			x+w > rootW+opts.BoundsTol || y+h > rootH+opts.BoundsTol {
			label := "<" + sh.Kind + ">"
			if sh.Kind == "text" && sh.Text != "" {
				label = fmt.Sprintf("text %q", sh.Text)
			}
			issues = append(issues, errIssue("off-page", where,
				"%s at (%.0f,%.0f) %.0fx%.0f escapes the %.0fx%.0f page",
				label, x, y, w, h, rootW, rootH))
		}
	}
	return issues
}

// paperColours are fills that read as blank paper: counting them as
// ink would let an all-paper panel pass as drawn. (set_bg resets to
// #f5f0e8; the page paper is comicPaper.)
var paperColours = map[string]bool{
	"#f5efe0": true, "#f5f0e8": true, "#fffef0": true, "#ffffff": true, "#fff": true,
}

// panelInkCoverage estimates the fraction of a panel picture covered
// by ink, from shape bounding boxes (see the file header for the
// approximation). Returns coverage, visible shape count, and any
// SVG-level issues found in the frame.
func panelInkCoverage(frameSVG, where string) (float64, int, []checkIssue) {
	shapes, rootW, rootH, issues := parseSVG(frameSVG, where)
	if rootW <= 0 || rootH <= 0 {
		rootW, rootH = dslComicW, dslComicH
	}
	var ink float64
	visible := 0
	for _, sh := range shapes {
		// Clip to the canvas: off-canvas ink is not ink.
		x, y := math.Max(sh.X, 0), math.Max(sh.Y, 0)
		x2, y2 := math.Min(sh.X+sh.W, rootW), math.Min(sh.Y+sh.H, rootH)
		w, h := x2-x, y2-y
		if w <= 0 && h <= 0 {
			if sh.W > 0 || sh.H > 0 {
				issues = append(issues, warnIssue("shape-off-canvas", where,
					"<%s> at (%.0f,%.0f) %.0fx%.0f is entirely outside the %.0fx%.0f canvas",
					sh.Kind, sh.X, sh.Y, sh.W, sh.H, rootW, rootH))
			}
			continue
		}
		w, h = math.Max(w, 0), math.Max(h, 0)
		// A full-canvas background rect is paper, not ink.
		if sh.Kind == "rect" && w >= rootW*0.98 && h >= rootH*0.98 {
			continue
		}
		visible++
		filled := sh.Fill != "" && sh.Fill != "none" && !paperColours[strings.ToLower(sh.Fill)]
		switch {
		case sh.Kind == "image":
			ink += w * h
		case filled:
			ink += 0.65 * w * h
		default:
			// Stroke-only: half-perimeter ≈ path length for the
			// wobbly lines/ovals the primitives emit.
			sw := sh.StrokeW
			if sw <= 0 {
				sw = 3.5
			}
			ink += (w + h) * sw
		}
	}
	cov := ink / (rootW * rootH)
	if cov > 1 {
		cov = 1
	}
	return cov, visible, issues
}

// ---- CLI entry (wired in main.go by the coordinator) ----

// runCheckCLI implements `akvarelo check <file.lua> [--style=NAME]`:
// prints one line per issue plus a summary, returns the process exit
// code (0 clean/warnings only, 1 errors found, 2 could not check).
func runCheckCLI(args []string, projectDir, luaDir string) int {
	var file, styleName string
	for _, arg := range args {
		switch {
		case strings.HasPrefix(arg, "--style="):
			styleName = strings.TrimPrefix(arg, "--style=")
		case strings.HasPrefix(arg, "--"):
			fmt.Fprintf(os.Stderr, "check: unknown flag %s\n", arg)
			return 2
		default:
			file = arg
		}
	}
	if file == "" {
		fmt.Fprintln(os.Stderr, "Usage: akvarelo check <file.lua> [--style=NAME]")
		return 2
	}
	path := file
	if _, err := os.Stat(path); err != nil {
		path = filepath.Join(projectDir, file)
	}
	issues, err := checkComicFile(path, luaDir, styleName,
		comicStyleDirs(projectDir, luaDir), defaultCheckOptions())
	if err != nil {
		fmt.Fprintf(os.Stderr, "check: %v\n", err)
		return 2
	}
	errs, warns := 0, 0
	for _, is := range issues {
		fmt.Println(is)
		if is.Severity == "error" {
			errs++
		} else {
			warns++
		}
	}
	fmt.Printf("check %s: %d error(s), %d warning(s)\n", file, errs, warns)
	if errs > 0 {
		return 1
	}
	return 0
}

// ---- Contact sheet ----

// contactSheetHTML renders a fixture comic's first page in every
// available style into one HTML page for eyeballing: style name,
// issue count, and the page SVG inline. Reloads the fixture per
// style (each load owns a Lua state).
func contactSheetHTML(fixturePath, luaDir string, styleDirs []string) (string, error) {
	names := comicStyleNames(styleDirs...)
	var sb strings.Builder
	sb.WriteString("<!DOCTYPE html>\n<html><head><meta charset=\"utf-8\"><title>Akvarelo contact sheet</title>")
	sb.WriteString("<style>body{background:#222;color:#eee;font-family:sans-serif}main{display:grid;grid-template-columns:repeat(auto-fill,minmax(340px,1fr));gap:1rem;padding:1rem}figure{margin:0;background:#333;padding:.5rem}figure svg{width:100%;height:auto;display:block}figcaption{padding:.3rem 0}.bad{color:#f88}</style>")
	sb.WriteString("</head><body><main>\n")
	for _, name := range names {
		st, err := comicStyleFor(name, styleDirs...)
		if err != nil {
			return "", err
		}
		dsl, err := loadComicDSL(fixturePath, luaDir)
		if err != nil {
			return "", err
		}
		pages, err := dslComicPageSVGs(dsl, comicPerPage, st)
		if err != nil {
			dsl.L.Close()
			return "", err
		}
		issues, err := checkDSLComic(dsl, st, comicPerPage, defaultCheckOptions())
		dsl.L.Close()
		if err != nil {
			return "", err
		}
		errs := 0
		for _, is := range issues {
			if is.Severity == "error" {
				errs++
			}
		}
		cls := ""
		if errs > 0 {
			cls = ` class="bad"`
		}
		fmt.Fprintf(&sb, "<figure><figcaption%s>%s — %d issue(s), %d error(s)</figcaption>%s</figure>\n",
			cls, xmlEscape(name), len(issues), errs, pages[0])
	}
	sb.WriteString("</main></body></html>\n")
	return sb.String(), nil
}
