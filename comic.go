package main

// Comic output: render an episode (or a single scene) as paged comic
// panels, next to `video` and `episode`.
//
// A panel is one drawn frame of a scene — the same composeFrame the
// video renderer uses, same characters, sets, wobble and boil seed —
// with the dialogue that belongs to that moment set in a speech
// balloon in a strip above the picture. One panel per subtitle line, so a scene
// reads as a sequence of beats; a scene with no subtitles (a title
// card, a silent beat) is one panel with a caption. All text comes
// from the scene JSONs, so a comic can never slip a word the script
// did not say (no "and así" in a caption: there is no image model
// anywhere in this path).
//
// Layout: A4-ish portrait pages, 2 columns x 3 rows. Each panel is a
// balloon strip above a 16:9 picture: the balloon never covers the
// art, so the speaker's head stays visible and the tail has somewhere
// to go. A long line splits across panels, three lines at most; a
// speaker on the left gets a balloon on the right and vice versa, so
// the tail crosses the picture. Narration and voice-only lines become
// yellow caption boxes instead. Outputs, next to the episode's files:
//   output/<name>-comic.pdf   (the comic, one PDF page per comic page)
//   output/<name>-comic.html  (the same pages as images, for the browser)
//   output/<name>-comic/      (the page PNGs themselves)

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	comicPageW   = 1240
	comicPageH   = 1700
	comicMargin  = 48
	comicGutter  = 28
	comicCols    = 2
	comicRows    = 3
	comicPerPage = comicCols * comicRows
	comicPanelW  = (comicPageW - 2*comicMargin - (comicCols-1)*comicGutter) / comicCols
	comicPanelH  = comicPanelW * 9 / 16
	// The balloon strip above the picture: the balloon lives here,
	// never over the art, so a speaker's head stays visible and the
	// tail has somewhere to go. Fixed height, so the grid stays even.
	comicStripH  = 150
	comicPanelH2 = comicStripH + comicPanelH
	comicHeaderH = 72
	comicFooterH = 44
	// Balloon type: 24pt Patrick Hand (see estTextWidth for metrics).
	comicFontSize = 24.0
	comicLineH    = 29.0
	comicMaxLines = 3
)

var comicPaper = "#f5efe0" // the same cream the film prints on

// comicStyle is how the balloons look. The body and the tail are one
// shape (see comicBalloon), so the style is one set of numbers for
// that shape: fill, stroke and its width, corner radius, tail width,
// and the type size. A style lives as a Lua package in
// lua/styles/<name>.lua (see comic_style.go); the CLI --flags
// override single fields of the loaded package.
type comicStyle struct {
	Fill        string  // speech balloon fill
	CaptionFill string  // caption-box fill
	CaptionText string  // caption-box lettering
	Text        string  // balloon lettering
	Stroke      string  // outline colour
	StrokeWidth float64 // outline width
	Radius      float64 // corner radius of the balloon body
	TailHalf    float64 // half the tail's width where it joins the body
	FontSize    float64 // balloon type size (pt)
	Accent      string  // SFX / title colour
}

// comicPanel is one beat: a moment in a scene and the line said there.
// text/name are the exact words the balloon prints: a long line is
// split across panels, so one panel never carries more than
// comicMaxLines of text.
type comicPanel struct {
	scene    Scene
	sceneIdx int
	t        float64 // moment in the scene, seconds
	sub      *Sub    // the line in this panel (nil: caption-only panel)
	text     string  // balloon text (this panel's chunk of the line)
	name     string  // speaker name printed with it ("" when none)
	caption  bool    // narration/caption box instead of a balloon
	tailSet  bool    // the tail aims at tailX/tailY, not at a head
	tailX    float64 // tail tip, fraction of the picture's width
	tailY    float64 // tail tip, fraction of the picture's height
	sfx      string  // SFX lettering over the picture ("" when none)
	title    string  // title lettering over the picture ("" when none)
}

// comicLineHFor is the balloon line height for a style: the classic
// 29px at 24pt, scaled up (never down) with the type, so a big
// font_size cannot make lines overlap or spill out of the body.
func comicLineHFor(st comicStyle) float64 {
	if lh := st.FontSize * comicLineH / comicFontSize; lh > comicLineH {
		return lh
	}
	return comicLineH
}

// comicMaxLinesFor is how many text lines one panel may carry: three,
// fewer when a big type would make the balloon body taller than the
// strip above the picture (the body must never cover the art).
func comicMaxLinesFor(st comicStyle) int {
	n := int((comicStripH - 5 - 24) / comicLineHFor(st))
	if n > comicMaxLines {
		n = comicMaxLines
	}
	if n < 1 {
		n = 1
	}
	return n
}

// estTextWidth estimates lettering width by character class, in em
// fractions of the font size. The old flat ~11px/char at 24pt was
// calibrated for Patrick Hand, but where that font is missing the
// SVG falls back to DejaVu Sans (subFont), which is much wider —
// balloon lines, SFX and titles ran off their boxes. These classes
// approximate the fallback (the worst case); with Patrick Hand
// present the lettering simply sits a little looser. The checker
// (check.go) allows a small tolerance on top.
func estTextWidth(text string, fontSize float64) float64 {
	w := 0.0
	for _, r := range text {
		switch {
		case r == ' ':
			w += 0.32
		case strings.ContainsRune("iljtf.,:;!|'’‘()[]", r):
			w += 0.34
		case strings.ContainsRune("mwMW", r):
			w += 0.94
		case r >= 'A' && r <= 'Z':
			w += 0.70
		case r >= '0' && r <= '9':
			w += 0.64
		case r == '—' || r == '–':
			w += 0.60
		default:
			w += 0.56
		}
	}
	return w * fontSize
}

// estBoldWidth is estTextWidth for bold lettering (speaker names,
// SFX, titles): a few percent wider.
func estBoldWidth(text string, fontSize float64) float64 {
	return estTextWidth(text, fontSize) * 1.06
}

// balloonTextW is the usable text width inside a balloon body:
// body width minus 18px padding each side.
const balloonTextW = float64(comicPanelW) - 90 - 36

// wrapBalloonText wraps s to the balloon's text width at the
// style's font size (width-based, not character-count: 39 narrow
// characters fit, 39 wide ones do not).
func wrapBalloonText(s string, st comicStyle) []string {
	var lines []string
	cur := ""
	flush := func() {
		if cur != "" {
			lines = append(lines, cur)
			cur = ""
		}
	}
	for _, w := range strings.Fields(s) {
		// Hard-split a word wider than the box.
		for estTextWidth(w, st.FontSize) > balloonTextW {
			r := []rune(w)
			n := 1
			for n < len(r) && estTextWidth(string(r[:n+1]), st.FontSize) <= balloonTextW {
				n++
			}
			flush()
			lines = append(lines, string(r[:n]))
			w = string(r[n:])
		}
		if cur == "" {
			cur = w
		} else if estTextWidth(cur+" "+w, st.FontSize) <= balloonTextW {
			cur += " " + w
		} else {
			flush()
			cur = w
		}
	}
	flush()
	return lines
}

// fitFontSize shrinks a bold display size until the estimated width
// fits maxW, never below minSize: long SFX/title lettering gets
// smaller instead of running off the panel.
func fitFontSize(text string, size, maxW, minSize float64) float64 {
	for size > minSize && estBoldWidth(text, size) > maxW {
		size -= 2
	}
	if size < minSize {
		size = minSize
	}
	return size
}

// comicPanels turns loaded scenes into panels: one per subtitle line
// (a long line split across panels, three lines at most), one per
// subtitle-less scene.
func comicPanels(scenes []Scene, charDir string, st comicStyle) []comicPanel {
	var panels []comicPanel
	for i, sc := range scenes {
		if len(sc.Subtitles) == 0 {
			// A title card already lettering itself in the frame
			// needs no balloon repeating it.
			cap := sc.Description
			if sc.TitleCard != "" {
				cap = ""
			}
			if cap == "" && sc.TitleCard == "" {
				cap = sc.Title
			}
			// A caption wraps and splits like a balloon: an
			// unwrapped caption used to run straight out of its
			// box and off the panel.
			lines := wrapBalloonText(cap, st)
			if len(lines) == 0 {
				lines = []string{""}
			}
			for len(lines) > 0 {
				chunk := lines
				if len(chunk) > comicMaxLinesFor(st) {
					chunk = chunk[:comicMaxLinesFor(st)]
				}
				panels = append(panels, comicPanel{scene: sc, sceneIdx: i,
					t: sc.DurationSeconds / 2, text: strings.Join(chunk, "\n"),
					caption: cap != ""})
				lines = lines[len(chunk):]
			}
			continue
		}
		for j := range sc.Subtitles {
			sub := sc.Subtitles[j]
			if strings.TrimSpace(sub.Text) == "" {
				continue
			}
			s := sub
			name := comicSpeakerName(&s, sc, charDir)
			// Voice-only lines have no body for a tail: captions.
			caption := s.Speaker == ""
			if !caption {
				if _, _, ok := comicSpeakerHead(comicPanel{scene: sc, sub: &s}, charDir); !ok {
					caption = true
				}
			}
			lines := wrapBalloonText(s.Text, st)
			for len(lines) > 0 {
				chunk := lines
				if len(chunk) > comicMaxLinesFor(st) {
					chunk = chunk[:comicMaxLinesFor(st)]
				}
				panels = append(panels, comicPanel{scene: sc, sceneIdx: i,
					t: s.Time + s.Duration/2, sub: &s,
					text: strings.Join(chunk, "\n"),
					name: name, caption: caption})
				lines = lines[len(chunk):]
			}
		}
	}
	return panels
}

// wrapRunes greedily wraps s to maxChars per line, counting runes
// (Esperanto letters are multibyte; len() would cut them short). A
// single word longer than maxChars is hard-split: it used to stay
// whole and overflow the balloon.
func wrapRunes(s string, maxChars int) []string {
	if maxChars < 1 {
		maxChars = 1
	}
	var words []string
	for _, w := range strings.Fields(s) {
		for utf8.RuneCountInString(w) > maxChars {
			r := []rune(w)
			words = append(words, string(r[:maxChars]))
			w = string(r[maxChars:])
		}
		if w != "" {
			words = append(words, w)
		}
	}
	var lines []string
	cur := ""
	for _, w := range words {
		if cur == "" {
			cur = w
		} else if utf8.RuneCountInString(cur)+1+utf8.RuneCountInString(w) <= maxChars {
			cur += " " + w
		} else {
			lines = append(lines, cur)
			cur = w
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// comicSpeakerName is the name printed in a balloon: the character's
// display name when the speaker is a staged element, else the cue.
func comicSpeakerName(sub *Sub, scene Scene, charDir string) string {
	if sub.Speaker == "" {
		return ""
	}
	for _, el := range scene.Elements {
		if el.ID == sub.Speaker && el.Character != "" {
			if ch, err := loadCharacter(filepath.Join(charDir, el.Character+".json")); err == nil && ch.Name != "" {
				return strings.ToUpper(ch.Name)
			}
		}
	}
	return strings.ToUpper(strings.ReplaceAll(sub.Speaker, "_", " "))
}

// comicSpeakerHead is the speaker's head in scene coordinates at time
// t (for the balloon's tail), ok=false when the speaker has no body.
// Measured from the frames, not guessed: a human head sits barely
// above the element anchor (the anchor is the canvas centre, and the
// head is near it), a sitting figure's a touch higher, and the
// head of a dog (character script "dog") is beside its anchor, not
// above it — the dog is drawn horizontally, so the tail aims at its
// body instead.
func comicSpeakerHead(panel comicPanel, charDir string) (x, y float64, ok bool) {
	if panel.sub == nil || panel.sub.Speaker == "" {
		return 0, 0, false
	}
	for _, el := range panel.scene.Elements {
		if el.ID != panel.sub.Speaker {
			continue
		}
		st := elementAtFull(el, panel.t)
		if !st.Visible {
			// Not on stage yet at this moment (an entrance, a
			// re-placement): point at where the element first stands.
			if len(el.Keyframes) == 0 {
				return 0, 0, false
			}
			kf := el.Keyframes[0]
			x, y = kf.X, kf.Y
		} else {
			x, y = st.X, st.Y
		}
		scale := el.Scale
		if scale == 0 {
			scale = 1
		}
		scale *= st.Scale
		// Canvas px from the anchor to the head's centre.
		above := 25.0
		if strings.Contains(el.Pose, "sit") || strings.Contains(el.Pose, "lying") {
			above = 40
		}
		hx, hy := x, y-above*scale
		if ch, err := loadCharacter(filepath.Join(charDir, el.Character+".json")); err == nil && ch.Script == "dog" {
			// A horizontal dog: aim at the middle of its body.
			hx, hy = x, y+15*scale
		}
		return hx, hy, true
	}
	return 0, 0, false
}

// comicBalloon draws one balloon (or caption box) in the strip above
// a panel, in page coordinates. px, py are the panel's top-left; the
// picture starts at py+comicStripH. The tail runs from the balloon's
// bottom edge down to the speaker's head in the picture.
//
// The body and the tail are ONE path: a rounded-rect body whose
// bottom edge detours out to the tail's tip and back, drawn with a
// single stroke. The old version drew the tail as a separate
// <polygon> under a separate <rect>, and the polygon's top edge
// stroked a line straight across the balloon's bottom edge — a seam
// where the two shapes met instead of one balloon linking up.
// comicBalloonBox is a balloon/caption body's geometry and lettering
// lines — the one place that decides them, shared by the renderer
// and the checker (check.go), so the invariants test the geometry
// that is actually drawn.
type comicBalloonBox struct {
	BX, BY, BW, BH float64
	Lines          []string
	Name           string // speaker name on its own line ("" when inline/none)
	NameLine       bool
	Caption        bool
	TipX, TipY     float64 // tail tip, page coords
	TailOK         bool
}

func comicBalloonGeometry(panel comicPanel, px, py float64, charDir string, st comicStyle) (comicBalloonBox, bool) {
	text := panel.text
	if strings.TrimSpace(text) == "" {
		return comicBalloonBox{}, false
	}
	name := panel.name
	caption := panel.caption

	// Balloon width: most of the panel. A speaker on the left gets a
	// balloon on the right, and vice versa, so the tail crosses the
	// picture instead of running straight down its edge.
	bw := float64(comicPanelW) - 90
	bx := px + 45
	if hx, _, ok := comicSpeakerHead(panel, charDir); ok && !caption {
		if hx < float64(panel.scene.Width)/2 {
			bx = px + float64(comicPanelW) - bw - 12
		}
	}
	lines := strings.Split(text, "\n")
	// The speaker's name rides on the first line, bold, when it fits;
	// otherwise it gets its own line above the text. A name longer
	// than a whole line is ellipsised rather than overflowing.
	nameLine := false
	if name != "" && !caption {
		for estBoldWidth(name, st.FontSize) > balloonTextW && len([]rune(name)) > 1 {
			name = string([]rune(name)[:len([]rune(name))-2]) + "…"
		}
		first := name + ": " + lines[0]
		if estBoldWidth(first, st.FontSize) <= balloonTextW {
			lines[0] = first
			name = ""
		} else {
			nameLine = true
		}
	}
	nLines := len(lines)
	if nameLine {
		nLines++
	}
	bh := float64(nLines)*comicLineHFor(st) + 24
	by := py + 5
	box := comicBalloonBox{BX: bx, BY: by, BW: bw, BH: bh, Lines: lines,
		Name: name, NameLine: nameLine, Caption: caption}
	// Tail tip: a panel that names its own tail (the comic DSL) aims
	// there; otherwise at the speaker's head.
	if panel.tailSet {
		box.TipX = px + panel.tailX*float64(comicPanelW)
		box.TipY = py + float64(comicStripH) + panel.tailY*float64(comicPanelH)
		box.TailOK = true
	} else if hx, hy, ok := comicSpeakerHead(panel, charDir); ok && panel.scene.Width > 0 && panel.scene.Height > 0 {
		box.TipX = px + hx/float64(panel.scene.Width)*float64(comicPanelW)
		box.TipY = py + float64(comicStripH) + hy/float64(panel.scene.Height)*float64(comicPanelH)
		box.TailOK = true
	}
	return box, true
}

func comicBalloon(panel comicPanel, px, py float64, charDir string, st comicStyle) string {
	box, ok := comicBalloonGeometry(panel, px, py, charDir, st)
	if !ok {
		return ""
	}
	bx, by, bw, bh := box.BX, box.BY, box.BW, box.BH
	lines, name, nameLine, caption := box.Lines, box.Name, box.NameLine, box.Caption

	fill := st.Fill
	if caption {
		fill = st.CaptionFill
	}
	r := st.Radius
	if r > bw/2 {
		r = bw / 2
	}
	if r > bh/2 {
		r = bh / 2
	}

	// Tail: its tip at the speaker's head, its base on the balloon's
	// bottom edge. The base is clamped inside the body, so the tail
	// never starts at (or past) a corner.
	tipX, tipY, tailOK := box.TipX, box.TipY, box.TailOK
	if tailOK && !caption {
		headX, headY := tipX, tipY
		tx := bx + bw/2
		if headX < bx+30 {
			tx = bx + 30
		} else if headX > bx+bw-30 {
			tx = bx + bw - 30
		}
		tipX, tipY = headX, headY
		// Base points, kept for the path below.
		tailBaseL, tailBaseR := tx-st.TailHalf, tx+st.TailHalf
		if tailBaseL < bx+r {
			tailBaseL = bx + r
		}
		if tailBaseR > bx+bw-r {
			tailBaseR = bx + bw - r
		}
		// One path, clockwise from the top-left corner: across the
		// top, down the right side, along the bottom edge to the
		// tail's right base, out to the tip, back to the left base,
		// along the bottom edge to the left, up the left side.
		var sb strings.Builder
		fmt.Fprintf(&sb, `<path d="M %.0f,%.0f H %.0f Q %.0f,%.0f %.0f,%.0f V %.0f Q %.0f,%.0f %.0f,%.0f H %.0f L %.0f,%.0f L %.0f,%.0f H %.0f Q %.0f,%.0f %.0f,%.0f V %.0f Q %.0f,%.0f %.0f,%.0f Z" fill="%s" stroke="%s" stroke-width="%.1f" stroke-linejoin="round"/>`,
			bx+r, by, bx+bw-r, bx+bw, by, bx+bw, by+r,
			by+bh-r, bx+bw, by+bh, bx+bw-r, by+bh, tailBaseR,
			tipX, tipY, tailBaseL, by+bh,
			bx+r, bx, by+bh, bx, by+bh-r,
			by+r, bx, by, bx+r, by,
			fill, st.Stroke, st.StrokeWidth)
		return sb.String() + comicBalloonText(panel, bx, by, lines, name, nameLine, caption, st)
	}

	// No tail (a caption box, or a speaker with no body): the same
	// rounded body as a path, so captions and balloons share one
	// shape language.
	var sb strings.Builder
	fmt.Fprintf(&sb, `<path d="M %.0f,%.0f H %.0f Q %.0f,%.0f %.0f,%.0f V %.0f Q %.0f,%.0f %.0f,%.0f H %.0f Q %.0f,%.0f %.0f,%.0f V %.0f Q %.0f,%.0f %.0f,%.0f Z" fill="%s" stroke="%s" stroke-width="%.1f" stroke-linejoin="round"/>`,
		bx+r, by, bx+bw-r, bx+bw, by, bx+bw, by+r,
		by+bh-r, bx+bw, by+bh, bx+bw-r, by+bh, bx+r,
		bx, by+bh, bx, by+bh-r,
		by+r, bx, by, bx+r, by,
		fill, st.Stroke, st.StrokeWidth)
	return sb.String() + comicBalloonText(panel, bx, by, lines, name, nameLine, caption, st)
}

// comicBalloonText is the lettering inside a balloon body: the
// speaker's name, then the text lines.
func comicBalloonText(panel comicPanel, bx, by float64, lines []string, name string, nameLine, caption bool, st comicStyle) string {
	var sb strings.Builder
	ink := st.Text
	if caption {
		ink = st.CaptionText
	}
	y := by + 26
	if nameLine {
		fmt.Fprintf(&sb, `<text x="%.0f" y="%.0f" font-size="%.0f" font-weight="bold" %s fill="%s">%s</text>`,
			bx+18, y, st.FontSize, subFont, ink, xmlEscape(name))
		y += comicLineHFor(st)
	}
	for _, ln := range lines {
		weight := ""
		if caption {
			weight = ` font-style="italic"`
		}
		fmt.Fprintf(&sb, `<text x="%.0f" y="%.0f" font-size="%.0f"%s %s fill="%s">%s</text>`,
			bx+18, y, st.FontSize, weight, subFont, ink, xmlEscape(ln))
		y += comicLineHFor(st)
	}
	return sb.String()
}

// comicPDFFromPNGs is the real PDF writer: catalog, pages, one
// content stream + one image XObject per page.
func comicPDFFromPNGs(pngPaths []string, outPath string) error {
	const dpi = 150.0
	type imgData struct {
		w, h int
		comp []byte
	}
	imgs := make([]imgData, len(pngPaths))
	for i, path := range pngPaths {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			return err
		}
		b := img.Bounds()
		imgs[i].w, imgs[i].h = b.Dx(), b.Dy()
		raw := make([]byte, 0, imgs[i].w*imgs[i].h*3)
		for y := 0; y < imgs[i].h; y++ {
			for x := 0; x < imgs[i].w; x++ {
				r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				raw = append(raw, byte(r>>8), byte(g>>8), byte(bl>>8))
			}
		}
		var comp bytes.Buffer
		zw := zlib.NewWriter(&comp)
		zw.Write(raw)
		zw.Close()
		imgs[i].comp = comp.Bytes()
	}

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := []int{0} // object numbers start at 1; offsets[0] unused
	addObj := func(body string) int {
		n := len(offsets)
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", n, body)
		return n
	}
	addStream := func(dict string, data []byte) int {
		n := len(offsets)
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nstream\n", n, dict)
		buf.Write(data)
		buf.WriteString("\nendstream\nendobj\n")
		return n
	}

	nPages := len(pngPaths)
	// Reserve object numbers: 1 catalog, 2 pages, then per page
	// (page, content, image). Compute them up front so the catalog
	// can name them.
	pageObj := func(i int) int { return 3 + i*3 }
	contentObj := func(i int) int { return 4 + i*3 }
	imageObj := func(i int) int { return 5 + i*3 }

	// Objects must be written in number order for the xref offsets to
	// line up, so emit them in order.
	kids := make([]string, nPages)
	for i := range kids {
		kids[i] = fmt.Sprintf("%d 0 R", pageObj(i))
	}
	addObj("<< /Type /Catalog /Pages 2 0 R >>")
	addObj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), nPages))
	wPt := float64(comicPageW) * 72 / dpi
	hPt := float64(comicPageH) * 72 / dpi
	for i := range pngPaths {
		addObj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.1f %.1f] /Resources << /XObject << /Im %d 0 R >> >> /Contents %d 0 R >>",
			wPt, hPt, imageObj(i), contentObj(i)))
		addStream(fmt.Sprintf("<< /Length %d >>", len(fmt.Sprintf("q %.1f 0 0 %.1f 0 0 cm /Im Do Q", wPt, hPt))),
			[]byte(fmt.Sprintf("q %.1f 0 0 %.1f 0 0 cm /Im Do Q", wPt, hPt)))
		addStream(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>",
			imgs[i].w, imgs[i].h, len(imgs[i].comp)), imgs[i].comp)
	}
	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(offsets))
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i < len(offsets); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xrefPos)
	// Keep the image decoder honest about what we produced.
	return os.WriteFile(outPath, buf.Bytes(), 0644)
}

// renderComic renders an episode (or a single scene file) as a comic:
// paged panels to PNG, then a PDF and an HTML viewer next to them.
func renderComic(name, scenesDir, outputDir, charDir, luaDir string, perPage int, st comicStyle) error {
	var files []sceneFile
	var err error
	if strings.HasSuffix(name, ".json") {
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		var sc Scene
		if err := json.Unmarshal(data, &sc); err != nil {
			return fmt.Errorf("parsing %s: %w", name, err)
		}
		files = []sceneFile{{Scene: sc, Path: name}}
	} else {
		files, err = loadSceneFilesWithPaths(scenesDir, name)
		if err != nil {
			return err
		}
	}
	if len(files) == 0 {
		return fmt.Errorf("no scenes for %s", name)
	}
	if perPage <= 0 {
		perPage = comicPerPage
	}
	scenes := make([]Scene, len(files))
	for i, f := range files {
		scenes[i] = f.Scene
	}
	panels := comicPanels(scenes, charDir, st)
	if len(panels) == 0 {
		return fmt.Errorf("no panels for %s", name)
	}

	title := name
	if len(scenes) > 0 && scenes[0].Title != "" {
		title = scenes[0].Title
	}
	base := strings.TrimSuffix(filepath.Base(name), ".json")
	pagesDir := filepath.Join(outputDir, base+"-comic")
	os.MkdirAll(pagesDir, 0755)

	var pngPaths []string
	nPages := (len(panels) + perPage - 1) / perPage
	for p := 0; p < nPages; p++ {
		pagePanels := panels[p*perPage : min((p+1)*perPage, len(panels))]
		// Compose the page with per-panel frames.
		svg := comicPageSVGPerPanel(pagePanels, scenes, charDir, luaDir, p+1, nPages, title, st)
		svgPath := filepath.Join(pagesDir, fmt.Sprintf("pagxo-%03d.svg", p+1))
		if err := os.WriteFile(svgPath, []byte(svg), 0644); err != nil {
			return err
		}
		pngPath := filepath.Join(pagesDir, fmt.Sprintf("pagxo-%03d.png", p+1))
		if err := rasterize(svgPath, pngPath, comicPageW, comicPageH); err != nil {
			return fmt.Errorf("page %d: %w", p+1, err)
		}
		pngPaths = append(pngPaths, pngPath)
		fmt.Printf("  + page %d/%d (%d panels)\n", p+1, nPages, len(pagePanels))
	}

	pdfPath := filepath.Join(outputDir, base+"-comic.pdf")
	if err := comicPDFFromPNGs(pngPaths, pdfPath); err != nil {
		return fmt.Errorf("pdf: %w", err)
	}
	fmt.Printf("Comic PDF: %s (%d pages)\n", pdfPath, nPages)

	htmlPath := filepath.Join(outputDir, base+"-comic.html")
	if err := comicWriteHTML(title, pagesDir, pngPaths, htmlPath); err != nil {
		return err
	}
	fmt.Printf("Comic HTML: %s\n", htmlPath)
	return nil
}

// comicWriteHTML is the HTML viewer for a comic: the page PNGs, in
// order, with the title. Shared by the scene comics and the DSL.
func comicWriteHTML(title, pagesDir string, pngPaths []string, htmlPath string) error {
	var html strings.Builder
	html.WriteString("<!DOCTYPE html>\n<html lang=\"eo\">\n<head>\n<meta charset=\"utf-8\">\n<title>")
	html.WriteString(xmlEscape(title))
	html.WriteString(" — Komikso</title>\n<style>body{background:#222;margin:0;font-family:sans-serif}main{max-width:900px;margin:0 auto;padding:1rem}img{width:100%;display:block;margin:0 auto 1rem;background:#f5efe0}h1{color:#f5efe0}</style>\n</head>\n<body>\n<main>\n<h1>")
	html.WriteString(xmlEscape(title))
	html.WriteString(" — Komikso</h1>\n")
	for _, pngPath := range pngPaths {
		fmt.Fprintf(&html, "<img src=\"%s/%s\" alt=\"paĝo\">\n", filepath.Base(pagesDir), filepath.Base(pngPath))
	}
	html.WriteString("</main>\n</body>\n</html>\n")
	return os.WriteFile(htmlPath, []byte(html.String()), 0644)
}

// comicPageSVGPerPanel renders one page: each panel composes its own
// frame at its own moment (characters move, poses change), then the
// balloon is drawn over it.
// comicPageSVG renders one page from panels and their frames (one
// SVG string per panel, the picture as the panel sees it): the title
// on page 1, the panels in a 2x3 grid, each a balloon strip above
// its picture inside one border, SFX/title lettering over the
// picture, and the page number at the foot.
// comicPanelBox is one panel's place on a page: border top-left and
// the picture's top edge. Shared by the renderer and the checker.
type comicPanelBox struct{ X, Y, ImgY float64 }

// comicPanelBoxes lays out n panels on a page (2 columns; page 1
// carries the title header, so its grid starts lower). More than
// comicPerPage panels simply continue past the page foot — the
// checker flags that; pagination is the caller's job.
func comicPanelBoxes(panels []comicPanel, pageNo int) []comicPanelBox {
	y := float64(comicMargin)
	if pageNo == 1 {
		y += comicHeaderH
	}
	boxes := make([]comicPanelBox, len(panels))
	for i, panel := range panels {
		col := i % comicCols
		row := i / comicCols
		px := float64(comicMargin + col*(comicPanelW+comicGutter))
		py := y + float64(row*(comicPanelH2+comicGutter))
		// The picture sits below the balloon strip; the border
		// encloses both, so one panel reads as one panel. A panel
		// with no balloon (a title card) centres its picture in
		// the whole panel instead of leaving the strip empty.
		imgY := py + float64(comicStripH)
		if strings.TrimSpace(panel.text) == "" {
			imgY = py + (float64(comicPanelH2)-float64(comicPanelH))/2
		}
		boxes[i] = comicPanelBox{X: px, Y: py, ImgY: imgY}
	}
	return boxes
}

func comicPageSVG(panels []comicPanel, frames []string, charDir string, pageNo, totalPages int, title string, st comicStyle) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d">`, comicPageW, comicPageH)
	fmt.Fprintf(&sb, `<rect width="%d" height="%d" fill="%s"/>`, comicPageW, comicPageH, comicPaper)
	if pageNo == 1 {
		size := fitFontSize(title, 40, comicPageW-2*comicMargin, 18)
		fmt.Fprintf(&sb, `<text x="%d" y="%.0f" font-size="%.0f" font-weight="bold" %s fill="#222">%s</text>`,
			comicMargin, float64(comicMargin)+34, size, subFont, xmlEscape(title))
	}
	boxes := comicPanelBoxes(panels, pageNo)
	for i, panel := range panels {
		px, py, imgY := boxes[i].X, boxes[i].Y, boxes[i].ImgY
		frame := ""
		if i < len(frames) {
			frame = frames[i]
		}
		fmt.Fprintf(&sb, `<svg x="%.0f" y="%.0f" width="%d" height="%d" viewBox="0 0 %d %d">%s</svg>`,
			px, imgY, comicPanelW, comicPanelH,
			panel.scene.Width, panel.scene.Height, frame)
		fmt.Fprintf(&sb, `<rect x="%.0f" y="%.0f" width="%d" height="%d" rx="8" fill="none" stroke="#222" stroke-width="5"/>`,
			px, py, comicPanelW, comicPanelH2)
		sb.WriteString(comicBalloon(panel, px, py, charDir, st))
		sb.WriteString(comicOverlay(panel, px, imgY, st))
	}
	fmt.Fprintf(&sb, `<text x="%d" y="%.0f" font-size="24" %s fill="#50412e">%d / %d</text>`,
		comicPageW/2, float64(comicPageH-comicMargin)+8, subFont, pageNo, totalPages)
	sb.WriteString(`</svg>`)
	return sb.String()
}

// comicOverlay is the lettering over a panel's picture: an SFX burst
// at the top left, a title centred — both in the style's accent, in
// the film's hand, slightly askew so they read as drawn, not set.
func comicOverlay(panel comicPanel, px, imgY float64, st comicStyle) string {
	var sb strings.Builder
	// Long lettering shrinks to fit the panel instead of running
	// off its edge (the checker warns when even the floor size is
	// too wide).
	if panel.sfx != "" {
		size := fitFontSize(panel.sfx, 58, comicPanelW-36, 20)
		fmt.Fprintf(&sb, `<text x="%.0f" y="%.0f" font-size="%.0f" font-weight="bold" %s fill="%s" stroke="%s" stroke-width="1.5" transform="rotate(-4 %.0f %.0f)">%s</text>`,
			px+18, imgY+64, size, subFont, st.Accent, st.Stroke, px+18, imgY+64, xmlEscape(panel.sfx))
	}
	if panel.title != "" {
		size := fitFontSize(panel.title, 44, comicPanelW-36, 18)
		fmt.Fprintf(&sb, `<text x="%.0f" y="%.0f" font-size="%.0f" font-weight="bold" text-anchor="middle" %s fill="%s">%s</text>`,
			px+float64(comicPanelW)/2, imgY+float64(comicPanelH)/2, size, subFont, st.Accent, xmlEscape(panel.title))
	}
	return sb.String()
}

// comicPageSVGPerPanel renders one page: each panel composes its own
// frame at its own moment (characters move, poses change), then the
// balloon is drawn over it.
func comicPageSVGPerPanel(panels []comicPanel, scenes []Scene, charDir, luaDir string, pageNo, totalPages int, title string, st comicStyle) string {
	// Pre-render each distinct scene once (boil variant 0).
	faByScene := map[int]*frameAssets{}
	for _, panel := range panels {
		if _, ok := faByScene[panel.sceneIdx]; !ok {
			fa, err := prerenderScene(scenes[panel.sceneIdx], charDir, luaDir)
			if err != nil {
				// A scene that cannot be drawn still gets a panel:
				// an empty frame with its caption.
				continue
			}
			faByScene[panel.sceneIdx] = fa
		}
	}
	frames := make([]string, len(panels))
	for i, panel := range panels {
		if fa, ok := faByScene[panel.sceneIdx]; ok {
			frames[i] = svgInner(composeFrame(panel.scene, fa, panel.t, 0))
		}
	}
	return comicPageSVG(panels, frames, charDir, pageNo, totalPages, title, st)
}
