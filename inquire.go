package main

// InQuire bridge, both directions (docs/INQUIRE.md).
//
//   akvarelo inquire <comic.lua|scene.json> [out.dj] [--slides]
//       comic/scene -> InQuire .dj (Djot + TOML front matter).
//       Default kind=document (page = ## section, panel = ###);
//       --slides makes every panel a slide (##), notes = dialogue.
//       From there InQuire converts to pptx/odp/pdf/docx/epub/...
//
//   akvarelo from-inquire <file.dj> [out.lua] [--scene] [--style=NAME]
//       InQuire slides/document -> akvarelo comic DSL (.lua), or
//       with --scene a scene JSON (title card + subtitles) as the
//       base for a video. ## heading = page/slide, bullet/paragraph
//       = panel caption, **Speaker:** "text" = balloon,
//       ::: notes = speaker notes (scene subtitles / caption).
//
// The mapping is lossless for the words, and the pictures travel
// too: every panel's art (named or function) is rendered to an SVG
// in a <base>-assets/ folder next to the .dj and referenced as a
// Djot image, so InQuire embeds it in pptx/pdf/... (--no-images
// keeps the old text-only [art: name] markers). Re-import reads the
// image alt back as the art name where there is one.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ---- shared intermediate ----

type bridgePanel struct {
	Title   string
	Art     string
	Image   string // rendered panel art, path relative to the .dj
	Caption string
	SFX     string
	Speaker string
	Text    string // balloon text
	Notes   string
}

type bridgeDoc struct {
	Title string
	Style string
	Pages [][]bridgePanel // page = list of panels; slides: 1 panel/page-ish
}

// ---- akvarelo -> .dj ----

// comicToBridge maps a DSL comic to the bridge model. When
// assetsDir is non-empty, each panel's art is rendered to an SVG
// there (relPrefix is how the .dj references that folder); the
// panelSVG composes each panel full-frame (see there).
func comicToBridge(d *dslComic, assetsDir, relPrefix string) (bridgeDoc, error) {
	doc := bridgeDoc{Title: d.Title, Style: d.Style}
	n := 0
	for _, page := range d.Pages {
		var panels []bridgePanel
		for _, p := range page {
			bp := bridgePanel{Title: p.Title, Caption: p.Caption, SFX: p.SFX}
			switch art := p.Art.(type) {
			case string:
				bp.Art = art
			case nil:
			default:
				bp.Art = "function"
			}
			if p.Balloon != nil {
				bp.Speaker, bp.Text = p.Balloon.Speaker, p.Balloon.Text
			}
			if p.Art != nil && assetsDir != "" {
				n++
				svg, err := d.renderDSLArt(p.Art, int64(1000+n))
				if err != nil {
					return doc, err
				}
				name := fmt.Sprintf("panel-%02d.svg", n)
				if err := os.MkdirAll(assetsDir, 0755); err != nil {
					return doc, err
				}
				if err := os.WriteFile(filepath.Join(assetsDir, name), []byte(panelSVG(svg, bp)), 0644); err != nil {
					return doc, err
				}
				bp.Image = relPrefix + "/" + name
			}
			panels = append(panels, bp)
		}
		doc.Pages = append(doc.Pages, panels)
	}
	return doc, nil
}

// panelSVG composes a rendered art SVG into a full panel image:
// a filled sky/ground scene behind it, the art zoomed to fill the
// frame, and the panel's balloon/caption/title/SFX lettered in —
// so a slide thumbnail reads as a comic panel, not sparse line art
// floating on cream. Explicit 960x540 size: InQuire sizes slide
// images by pixel dimensions, and that plus dialogue fits a slide.
func panelSVG(svg string, bp bridgePanel) string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1920 1080" width="960" height="540">`)
	b.WriteString(`<defs><linearGradient id="sky" x1="0" y1="0" x2="0" y2="1">` +
		`<stop offset="0" stop-color="#ffd98a"/><stop offset="0.55" stop-color="#ffb37a"/>` +
		`<stop offset="1" stop-color="#ff8f6b"/></linearGradient></defs>`)
	b.WriteString(`<rect width="1920" height="1080" fill="url(#sky)"/>`)
	// Sun disc, clouds, hills, ground, river glints: the scene the
	// line art stands in, so no panel is mostly empty paper.
	b.WriteString(`<circle cx="1620" cy="210" r="150" fill="#fff3c4" opacity="0.9"/>`)
	b.WriteString(`<g fill="#ffffff" opacity="0.75"><ellipse cx="360" cy="170" rx="230" ry="58"/>` +
		`<ellipse cx="520" cy="140" rx="170" ry="48"/><ellipse cx="1180" cy="120" rx="200" ry="50"/></g>`)
	b.WriteString(`<ellipse cx="260" cy="1120" rx="820" ry="330" fill="#2e7d6b"/>` +
		`<ellipse cx="1720" cy="1140" rx="860" ry="360" fill="#256b5c"/>` +
		`<rect y="930" width="1920" height="150" fill="#1f5c4f"/>`)
	b.WriteString(`<g stroke="#ffe9a8" stroke-width="7" stroke-linecap="round" opacity="0.8">` +
		`<path d="M180 990h260M760 1020h340M1420 985h300M420 1045h220"/></g>`)
	// The art itself, zoomed past the edges (crop, not letterbox).
	fmt.Fprintf(&b, `<svg x="-300" y="-240" width="2520" height="1418" viewBox="0 0 1920 1080">%s</svg>`, svgInner(svg))
	// Lettering in the picture.
	if bp.Title != "" {
		lines := wrapRunes(bp.Title, 22)
		y := 470 - (len(lines)-1)*62
		for _, ln := range lines {
			fmt.Fprintf(&b, `<text x="960" y="%d" text-anchor="middle" font-size="118" font-weight="bold" %s fill="#173f35" stroke="#fff7e0" stroke-width="10" paint-order="stroke">%s</text>`,
				y, subFont, xmlEscape(ln))
			y += 124
		}
	}
	if bp.Text != "" {
		text := bp.Text
		if bp.Speaker != "" {
			text = bp.Speaker + ": " + text
		}
		lines := wrapRunes(text, 32)
		bh := len(lines)*62 + 48
		fmt.Fprintf(&b, `<path d="M760 %d L900 %d L860 %d Z" fill="#ffffff" stroke="#222" stroke-width="6" stroke-linejoin="round"/>`, 56+bh-6, 56+bh-6, 56+bh+130)
		fmt.Fprintf(&b, `<rect x="90" y="56" width="1040" height="%d" rx="46" fill="#ffffff" stroke="#222" stroke-width="6"/>`, bh)
		y := 56 + 72
		for _, ln := range lines {
			fmt.Fprintf(&b, `<text x="140" y="%d" font-size="54" %s fill="#222">%s</text>`, y, subFont, xmlEscape(ln))
			y += 62
		}
	}
	if bp.Caption != "" {
		lines := wrapRunes(bp.Caption, 44)
		bh := len(lines)*58 + 40
		fmt.Fprintf(&b, `<rect x="90" y="%d" width="1740" height="%d" rx="24" fill="#ffe066" stroke="#222" stroke-width="6"/>`, 1080-56-bh, bh)
		y := 1080 - 56 - bh + 66
		for _, ln := range lines {
			fmt.Fprintf(&b, `<text x="140" y="%d" font-size="52" font-style="italic" %s fill="#222">%s</text>`, y, subFont, xmlEscape(ln))
			y += 58
		}
	}
	if bp.SFX != "" {
		fmt.Fprintf(&b, `<text x="1830" y="150" text-anchor="end" font-size="82" font-weight="bold" %s fill="#d63a2f" stroke="#fff7e0" stroke-width="8" paint-order="stroke" transform="rotate(-5 1830 150)">%s</text>`,
			subFont, xmlEscape(bp.SFX))
	}
	b.WriteString(`<rect x="10" y="10" width="1900" height="1060" rx="18" fill="none" stroke="#222" stroke-width="14"/>`)
	b.WriteString(`</svg>`)
	return b.String()
}

func sceneToBridge(s *Scene) bridgeDoc {
	doc := bridgeDoc{Title: s.Title, Style: s.Style}
	var panels []bridgePanel
	if s.TitleCard != "" {
		panels = append(panels, bridgePanel{Title: s.TitleCard, Caption: s.TitleSub})
	}
	for _, sub := range s.Subtitles {
		panels = append(panels, bridgePanel{Speaker: sub.Speaker, Text: sub.Text})
	}
	if len(panels) == 0 && s.Description != "" {
		panels = append(panels, bridgePanel{Caption: s.Description})
	}
	doc.Pages = [][]bridgePanel{panels}
	return doc
}

func bridgeToDJ(doc bridgeDoc, slides bool) string {
	var b strings.Builder
	kind := "document"
	if slides {
		kind = "slides"
	}
	fmt.Fprintf(&b, "+++\n[meta]\ntitle = %s\nkind = %q\n+++\n", strconv.Quote(doc.Title), kind)
	if slides {
		fmt.Fprintf(&b, "# %s {master=Title}\n\n", doc.Title)
		if doc.Style != "" {
			fmt.Fprintf(&b, "akvarelo style: %s\n\n", doc.Style)
		}
	} else {
		fmt.Fprintf(&b, "# %s\n\n", doc.Title)
		if doc.Style != "" {
			fmt.Fprintf(&b, "akvarelo style: %s\n\n", doc.Style)
		}
	}
	for i, page := range doc.Pages {
		if !slides {
			fmt.Fprintf(&b, "## Page %d\n\n", i+1)
		}
		for j, p := range page {
			head := p.Title
			if head == "" {
				head = fmt.Sprintf("Panel %d", j+1)
			}
			if slides {
				fmt.Fprintf(&b, "## %s\n\n", head)
			} else {
				fmt.Fprintf(&b, "### %s\n\n", head)
			}
			if p.Image != "" {
				alt := p.Art
				if alt == "" || alt == "function" {
					alt = "panel"
				}
				fmt.Fprintf(&b, "![%s](%s)\n\n", alt, p.Image)
			} else if p.Art != "" {
				fmt.Fprintf(&b, "[art: %s]\n\n", p.Art)
			}
			// Slides with a composed panel image: the words are
			// lettered in the picture, so repeating them as body
			// text only overflows the slide. They ride in the
			// speaker notes instead (parseDJ reads them back).
			inImage := slides && p.Image != ""
			if p.Caption != "" && !inImage {
				fmt.Fprintf(&b, "%s\n\n", p.Caption)
			}
			if p.Text != "" && !inImage {
				if p.Speaker != "" {
					fmt.Fprintf(&b, "*%s:* %q\n\n", p.Speaker, p.Text)
				} else {
					fmt.Fprintf(&b, "%q\n\n", p.Text)
				}
			}
			if p.SFX != "" && !inImage {
				fmt.Fprintf(&b, "[sfx: %s]\n\n", p.SFX)
			}
			if slides && (p.Text != "" || p.Caption != "" || p.SFX != "" || p.Notes != "") {
				var notes []string
				if p.Caption != "" {
					notes = append(notes, p.Caption)
				}
				if p.Text != "" {
					if p.Speaker != "" {
						notes = append(notes, fmt.Sprintf("*%s:* %q", p.Speaker, p.Text))
					} else {
						notes = append(notes, fmt.Sprintf("%q", p.Text))
					}
				}
				if p.SFX != "" {
					notes = append(notes, "[sfx: "+p.SFX+"]")
				}
				if p.Notes != "" {
					notes = append(notes, p.Notes)
				}
				fmt.Fprintf(&b, "::: notes\n%s\n:::\n\n", strings.Join(notes, "\n"))
			}
		}
	}
	return b.String()
}

func runInquireExport(args []string, luaDir string) error {
	slides, noImages := false, false
	var pos []string
	for _, a := range args {
		switch a {
		case "--slides":
			slides = true
		case "--no-images":
			noImages = true
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) < 1 {
		return fmt.Errorf("usage: akvarelo inquire <comic.lua|scene.json> [out.dj] [--slides] [--no-images]")
	}
	out := ""
	if len(pos) > 1 {
		out = pos[1]
	} else {
		out = strings.TrimSuffix(pos[0], filepath.Ext(pos[0])) + ".dj"
	}
	var doc bridgeDoc
	switch {
	case strings.HasSuffix(pos[0], ".lua"):
		d, err := loadComicDSL(pos[0], luaDir)
		if err != nil {
			return err
		}
		defer d.L.Close()
		assetsDir, relPrefix := "", ""
		if !noImages {
			base := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
			relPrefix = base + "-assets"
			assetsDir = filepath.Join(filepath.Dir(out), relPrefix)
		}
		doc, err = comicToBridge(d, assetsDir, relPrefix)
		if err != nil {
			return err
		}
		if assetsDir != "" {
			fmt.Println("wrote", assetsDir+"/ (panel art)")
		}
	case strings.HasSuffix(pos[0], ".json"):
		data, err := os.ReadFile(pos[0])
		if err != nil {
			return err
		}
		var s Scene
		if err := json.Unmarshal(data, &s); err != nil {
			return fmt.Errorf("scene %s: %w", pos[0], err)
		}
		if s.Title == "" {
			s.Title = strings.TrimSuffix(filepath.Base(pos[0]), ".json")
		}
		doc = sceneToBridge(&s)
	default:
		return fmt.Errorf("inquire: want .lua comic or .json scene, got %s", pos[0])
	}
	if err := os.WriteFile(out, []byte(bridgeToDJ(doc, slides)), 0644); err != nil {
		return err
	}
	fmt.Println("wrote", out)
	return nil
}

// ---- .dj -> akvarelo ----

var (
	reHeading = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*(\{[^}]*\})?\s*$`)
	reSpeaker = regexp.MustCompile(`^\*{1,2}([^*]+):\*{1,2}\s*["“](.*)["”]\s*$`)
	reArt     = regexp.MustCompile(`^\[art:\s*(.+)\]$`)
	reImage   = regexp.MustCompile(`^!\[([^\]]*)\]\(([^)]+)\)$`)
	reSFX     = regexp.MustCompile(`^\[sfx:\s*(.+)\]$`)
	reBullet  = regexp.MustCompile(`^[-*]\s+(.*)$`)
	reTitle   = regexp.MustCompile(`(?m)^title\s*=\s*"([^"]*)"`)
)

// parseDJ is a small, forgiving Djot reader for the bridge subset:
// front matter, headings, bullets, paragraphs, ::: notes, and the
// [art:]/[sfx:]/**Speaker:** lines bridgeToDJ emits. It is not a
// Djot implementation; InQuire owns that.
func parseDJ(src string) bridgeDoc {
	doc := bridgeDoc{Title: "Untitled"}
	lines := strings.Split(src, "\n")
	i := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "+++" {
		for i = 1; i < len(lines) && strings.TrimSpace(lines[i]) != "+++"; i++ {
		}
		if m := reTitle.FindStringSubmatch(strings.Join(lines[:i], "\n")); m != nil {
			doc.Title = m[1]
		}
		i++ // past closing +++
	}
	var page []bridgePanel
	var cur *bridgePanel
	flushPanel := func() {
		if cur != nil && (cur.Title != "" || cur.Caption != "" || cur.Text != "" || cur.Art != "" || cur.Image != "" || cur.SFX != "" || cur.Notes != "") {
			page = append(page, *cur)
		}
		cur = nil
	}
	flushPage := func() {
		flushPanel()
		if len(page) > 0 {
			doc.Pages = append(doc.Pages, page)
			page = nil
		}
	}
	ensure := func() *bridgePanel {
		if cur == nil {
			cur = &bridgePanel{}
		}
		return cur
	}
	inNotes := false
	var para []string
	flushPara := func() {
		if len(para) == 0 {
			return
		}
		text := strings.TrimSpace(strings.Join(para, " "))
		para = nil
		if text == "" || strings.HasPrefix(text, "akvarelo style:") {
			if strings.HasPrefix(text, "akvarelo style:") {
				doc.Style = strings.TrimSpace(strings.TrimPrefix(text, "akvarelo style:"))
			}
			return
		}
		p := ensure()
		if p.Caption == "" {
			p.Caption = text
		} else {
			flushPanel()
			ensure().Caption = text
		}
	}
	for ; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if inNotes {
			if line == ":::" {
				inNotes = false
			} else if line != "" {
				p := ensure()
				switch {
				case reSpeaker.MatchString(line):
					m := reSpeaker.FindStringSubmatch(line)
					p.Speaker, p.Text = m[1], m[2]
				case reSFX.MatchString(line):
					p.SFX = reSFX.FindStringSubmatch(line)[1]
				case p.Caption == "" && p.Text == "":
					p.Caption = line
				default:
					if p.Notes != "" {
						p.Notes += " "
					}
					p.Notes += line
				}
			}
			continue
		}
		switch {
		case line == "::: notes":
			flushPara()
			inNotes = true
		case line == "":
			flushPara()
		case reHeading.MatchString(line):
			flushPara()
			m := reHeading.FindStringSubmatch(line)
			level, head := len(m[1]), m[2]
			switch {
			case level == 1:
				doc.Title = head
			case level == 2:
				flushPage()
				if !regexp.MustCompile(`^(Page|Panel) \d+$`).MatchString(head) {
					ensure().Title = head
				}
			default: // ### panel within a page
				flushPanel()
				if !regexp.MustCompile(`^Panel \d+$`).MatchString(head) {
					ensure().Title = head
				}
			}
		case reImage.MatchString(line):
			flushPara()
			m := reImage.FindStringSubmatch(line)
			p := ensure()
			p.Image = m[2]
			if m[1] != "" && m[1] != "panel" && p.Art == "" {
				p.Art = m[1]
			}
		case reArt.MatchString(line):
			flushPara()
			ensure().Art = reArt.FindStringSubmatch(line)[1]
		case reSFX.MatchString(line):
			flushPara()
			ensure().SFX = reSFX.FindStringSubmatch(line)[1]
		case reSpeaker.MatchString(line):
			flushPara()
			m := reSpeaker.FindStringSubmatch(line)
			p := ensure()
			if p.Text != "" {
				flushPanel()
				p = ensure()
			}
			p.Speaker, p.Text = m[1], m[2]
		case reBullet.MatchString(line):
			flushPara()
			text := reBullet.FindStringSubmatch(line)[1]
			// A bullet is a beat: caption on the current panel if it
			// is still empty, else a new panel.
			p := ensure()
			if p.Caption != "" || p.Text != "" {
				flushPanel()
				p = ensure()
			}
			p.Caption = text
		default:
			para = append(para, line)
		}
	}
	flushPara()
	flushPage()
	return doc
}

// luaQuote renders s as a Lua 5.1 string literal. strconv.Quote is
// not usable here: it emits Go-only \xNN and \uNNNN escapes, which
// gopher-lua reads as the bare letters ("\u00a0" -> "u00a0"), so a
// non-breaking space or zero-width char in a .dj came back corrupted.
// Lua's decimal \ddd escape is byte-based; UTF-8 passes through raw.
func luaQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '\n':
			b.WriteString(`\n`)
		case c < 0x20 || c == 0x7f:
			fmt.Fprintf(&b, "\\%03d", c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func bridgeToLua(doc bridgeDoc) string {
	var b strings.Builder
	b.WriteString("-- generated by `akvarelo from-inquire`; redraw the art, keep the words.\n")
	b.WriteString("local c = require(\"comic\")\n\nreturn c.comic{\n")
	fmt.Fprintf(&b, "  title = %s,\n", luaQuote(doc.Title))
	if doc.Style != "" {
		fmt.Fprintf(&b, "  style = %s,\n", luaQuote(doc.Style))
	}
	b.WriteString("  pages = {\n")
	for _, page := range doc.Pages {
		b.WriteString("    c.page{\n")
		for _, p := range page {
			var fields []string
			if p.Art != "" && p.Art != "function" {
				fields = append(fields, "art = "+luaQuote(p.Art))
			}
			if p.Title != "" {
				fields = append(fields, "title = "+luaQuote(p.Title))
			}
			caption := p.Caption
			if caption == "" && p.Text == "" && p.Notes != "" {
				caption = p.Notes
			}
			if caption != "" {
				fields = append(fields, "caption = "+luaQuote(caption))
			}
			if p.Text != "" {
				fields = append(fields, fmt.Sprintf("balloon = c.balloon(%s, %s)",
					luaQuote(p.Speaker), luaQuote(p.Text)))
			}
			if p.SFX != "" {
				fields = append(fields, "sfx = "+luaQuote(p.SFX))
			}
			if len(fields) == 0 {
				fields = append(fields, "caption = \"\"")
			}
			fmt.Fprintf(&b, "      c.panel{ %s },\n", strings.Join(fields, ", "))
			if p.Notes != "" && caption != p.Notes && p.Notes != strings.TrimSpace(p.Speaker+": "+p.Text) {
				// Speaker notes get their own beat, never dropped.
				fmt.Fprintf(&b, "      c.panel{ caption = %s },\n", luaQuote(p.Notes))
			}
		}
		b.WriteString("    },\n")
	}
	b.WriteString("  },\n}\n")
	return b.String()
}

// bridgeToScene: one scene, title card + timed subtitles from
// dialogue/notes/captions — a base to stage characters over.
func bridgeToScene(doc bridgeDoc) Scene {
	s := Scene{
		ID: "from-inquire", Title: doc.Title, Width: 1920, Height: 1080,
		FPS: 12, Background: "#fff7e8", Style: doc.Style,
		Elements: []Element{}, Subtitles: []Sub{},
	}
	t := 0.0
	first := true
	for _, page := range doc.Pages {
		for _, p := range page {
			if first && p.Title != "" {
				s.TitleCard, s.TitleSub = p.Title, p.Caption
				first = false
				t += 3
				continue
			}
			first = false
			text, speaker := p.Text, p.Speaker
			if text == "" {
				text = p.Notes
			}
			if text == "" {
				text = p.Caption
			}
			if text == "" {
				continue
			}
			dur := 2.0 + float64(len([]rune(text)))/14.0
			s.Subtitles = append(s.Subtitles, Sub{Time: t, Duration: dur, Text: text, Speaker: speaker})
			t += dur
		}
	}
	s.DurationSeconds = t + 1
	return s
}

func runFromInquire(args []string) error {
	scene := false
	style := ""
	var pos []string
	for _, a := range args {
		switch {
		case a == "--scene":
			scene = true
		case strings.HasPrefix(a, "--style="):
			style = strings.TrimPrefix(a, "--style=")
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) < 1 {
		return fmt.Errorf("usage: akvarelo from-inquire <file.dj> [out.lua|out.json] [--scene] [--style=NAME]")
	}
	data, err := os.ReadFile(pos[0])
	if err != nil {
		return err
	}
	doc := parseDJ(string(data))
	if style != "" {
		doc.Style = style
	}
	if len(doc.Pages) == 0 {
		return fmt.Errorf("from-inquire: no slides/sections found in %s", pos[0])
	}
	ext := ".lua"
	if scene {
		ext = ".json"
	}
	out := ""
	if len(pos) > 1 {
		out = pos[1]
	} else {
		out = strings.TrimSuffix(pos[0], filepath.Ext(pos[0])) + ext
	}
	var content []byte
	if scene {
		content, err = json.MarshalIndent(bridgeToScene(doc), "", "  ")
		if err != nil {
			return err
		}
		content = append(content, '\n')
	} else {
		content = []byte(bridgeToLua(doc))
	}
	if err := os.WriteFile(out, content, 0644); err != nil {
		return err
	}
	fmt.Println("wrote", out)
	return nil
}
