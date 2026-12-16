package main

// The comic-elements DSL (lua/comic.lua): a comic written by hand,
// not rendered from scenes. A .lua file returns a comic table; this
// file loads it, draws each panel's art with the drawing primitives,
// and lays the pages out with the same comicPageSVG / PDF / HTML as
// the scene comics — so a DSL comic and a scene comic are the same
// thing on the page, only the source differs.
//
//   ./akvarelo comic <file.lua> [--style=NAME]
//   (the comic command: a .lua file is a DSL comic, a .json file is
//   a scene, a bare name is an episode)

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// dslComicW/H is the canvas every DSL panel is drawn on: a video
// frame, so the art functions draw at the scale they already know.
const (
	dslComicW = 1920
	dslComicH = 1080
)

type dslComic struct {
	Path  string
	Title string
	Style string // a style package name; "" means classic
	Pages [][]dslPanel
	L     *lua.LState // owns the art functions; renderComicDSL closes it
	art   *lua.LTable // comic.art — the built-in art functions
}

type dslPanel struct {
	Art     any // a built-in art name (string) or a Lua function
	Balloon *dslBalloon
	Caption string
	SFX     string
	Title   string
}

type dslBalloon struct {
	Speaker string
	Text    string
	TailSet bool
	TailX   float64 // fraction of the picture's width
	TailY   float64 // fraction of the picture's height
}

// loadComicDSL loads a DSL comic file. The file is run in a Lua state
// with lua/ on the package path (so require "comic" finds
// lua/comic.lua); the returned table must be built with the
// constructors, which stamp each table with its kind — a hand-written
// table without a kind is an error, so a typo fails loudly here
// instead of rendering an empty comic.
func loadComicDSL(path, luaDir string) (*dslComic, error) {
	L := lua.NewState()
	if luaDir != "" {
		if err := L.DoString(fmt.Sprintf("package.path = %q .. \";\" .. package.path",
			filepath.Join(luaDir, "?.lua"))); err != nil {
			L.Close()
			return nil, err
		}
	}
	if err := L.DoFile(path); err != nil {
		L.Close()
		return nil, fmt.Errorf("comic %s: %w", path, err)
	}
	if L.GetTop() < 1 {
		L.Close()
		return nil, fmt.Errorf("comic %s: returns nothing (want a comic table)", path)
	}
	tbl, ok := L.Get(1).(*lua.LTable)
	if !ok {
		L.Close()
		return nil, fmt.Errorf("comic %s: returns %s (want a comic table)", path, L.Get(1).Type())
	}
	// The module, for the built-in art functions.
	if err := L.DoString(`return require("comic")`); err != nil {
		L.Close()
		return nil, fmt.Errorf("comic %s: require \"comic\": %w", path, err)
	}
	mod, ok := L.Get(-1).(*lua.LTable)
	if !ok {
		L.Close()
		return nil, fmt.Errorf("comic %s: lua/comic.lua returns %s", path, L.Get(-1).Type())
	}
	art, ok := mod.RawGetString("art").(*lua.LTable)
	if !ok {
		L.Close()
		return nil, fmt.Errorf("comic %s: lua/comic.lua has no art table", path)
	}
	dsl := &dslComic{Path: path, L: L, art: art}
	if err := dsl.parse(tbl); err != nil {
		L.Close()
		return nil, err
	}
	if dsl.Title == "" {
		dsl.Title = strings.TrimSuffix(filepath.Base(path), ".lua")
	}
	return dsl, nil
}

// dslCheckKeys rejects unknown fields: a typo'd key (baloon=, captin=)
// used to be silently ignored, rendering a panel without the thing
// the author asked for — the classic wonky result with no error.
func dslCheckKeys(tbl *lua.LTable, where string, allowed ...string) error {
	ok := map[string]bool{"kind": true}
	for _, k := range allowed {
		ok[k] = true
	}
	var bad []string
	tbl.ForEach(func(k, _ lua.LValue) {
		if ks, isStr := k.(lua.LString); isStr && !ok[string(ks)] {
			bad = append(bad, string(ks))
		}
	})
	if len(bad) > 0 {
		sort.Strings(bad)
		return fmt.Errorf("%s: unknown field(s) %s (want: %s)", where,
			strings.Join(bad, ", "), strings.Join(allowed, ", "))
	}
	return nil
}

func (d *dslComic) parse(tbl *lua.LTable) error {
	if err := dslCheckKind(tbl, "comic", d.Path); err != nil {
		return err
	}
	if err := dslCheckKeys(tbl, d.Path, "title", "style", "pages"); err != nil {
		return err
	}
	title, err := dslString(tbl, "title", d.Path)
	if err != nil {
		return err
	}
	d.Title = title
	style, err := dslString(tbl, "style", d.Path)
	if err != nil {
		return err
	}
	d.Style = style
	pages, ok := tbl.RawGetString("pages").(*lua.LTable)
	if !ok {
		return fmt.Errorf("comic %s: pages is %s (want a list of pages)", d.Path, tbl.RawGetString("pages").Type())
	}
	for i := 1; i <= pages.Len(); i++ {
		page, ok := pages.RawGetInt(i).(*lua.LTable)
		if !ok {
			return fmt.Errorf("comic %s: page %d is %s (want a page table)", d.Path, i, pages.RawGetInt(i).Type())
		}
		if err := dslCheckKind(page, "page", fmt.Sprintf("%s, page %d", d.Path, i)); err != nil {
			return err
		}
		if err := dslCheckKeys(page, fmt.Sprintf("%s, page %d", d.Path, i), "panels"); err != nil {
			return err
		}
		panels, ok := page.RawGetString("panels").(*lua.LTable)
		if !ok {
			return fmt.Errorf("comic %s: page %d panels is %s (want a list of panels)", d.Path, i, page.RawGetString("panels").Type())
		}
		var out []dslPanel
		for j := 1; j <= panels.Len(); j++ {
			pt, ok := panels.RawGetInt(j).(*lua.LTable)
			if !ok {
				return fmt.Errorf("comic %s: page %d panel %d is %s (want a panel table)", d.Path, i, j, panels.RawGetInt(j).Type())
			}
			panel, err := d.parsePanel(pt, i, j)
			if err != nil {
				return err
			}
			out = append(out, panel)
		}
		d.Pages = append(d.Pages, out)
	}
	return nil
}

func (d *dslComic) parsePanel(tbl *lua.LTable, page, panel int) (dslPanel, error) {
	where := fmt.Sprintf("%s, page %d panel %d", d.Path, page, panel)
	if err := dslCheckKind(tbl, "panel", where); err != nil {
		return dslPanel{}, err
	}
	if err := dslCheckKeys(tbl, where, "art", "balloon", "caption", "sfx", "title"); err != nil {
		return dslPanel{}, err
	}
	var p dslPanel
	switch art := tbl.RawGetString("art").(type) {
	case *lua.LNilType:
		// A panel may be text only (a title card, a caption over
		// paper); the picture is then empty.
	case lua.LString:
		p.Art = string(art)
	case *lua.LFunction:
		p.Art = art
	default:
		return dslPanel{}, fmt.Errorf("%s: art is %s (want a built-in art name or a function)", where, art.Type())
	}
	caption, err := dslString(tbl, "caption", where)
	if err != nil {
		return dslPanel{}, err
	}
	p.Caption = caption
	sfx, err := dslString(tbl, "sfx", where)
	if err != nil {
		return dslPanel{}, err
	}
	p.SFX = sfx
	title, err := dslString(tbl, "title", where)
	if err != nil {
		return dslPanel{}, err
	}
	p.Title = title
	b := tbl.RawGetString("balloon")
	if b != lua.LNil {
		bt, ok := b.(*lua.LTable)
		if !ok {
			return dslPanel{}, fmt.Errorf("%s: balloon is %s (want c.balloon(...))", where, b.Type())
		}
		if err := dslCheckKind(bt, "balloon", where); err != nil {
			return dslPanel{}, err
		}
		if err := dslCheckKeys(bt, where+" balloon", "speaker", "text", "tail"); err != nil {
			return dslPanel{}, err
		}
		balloon := &dslBalloon{}
		if balloon.Speaker, err = dslString(bt, "speaker", where); err != nil {
			return dslPanel{}, err
		}
		if balloon.Text, err = dslString(bt, "text", where); err != nil {
			return dslPanel{}, err
		}
		if balloon.Text == "" {
			return dslPanel{}, fmt.Errorf("%s: a balloon needs text", where)
		}
		tail := bt.RawGetString("tail")
		if tail != lua.LNil {
			tt, ok := tail.(*lua.LTable)
			if !ok || tt.Len() < 2 {
				return dslPanel{}, fmt.Errorf("%s: balloon tail is %s (want {x, y}, fractions of the picture)", where, tail.Type())
			}
			x, ok1 := tt.RawGetInt(1).(lua.LNumber)
			y, ok2 := tt.RawGetInt(2).(lua.LNumber)
			if !ok1 || !ok2 {
				return dslPanel{}, fmt.Errorf("%s: balloon tail is not {x, y} numbers", where)
			}
			balloon.TailSet = true
			balloon.TailX, balloon.TailY = float64(x), float64(y)
			if balloon.TailX < 0 || balloon.TailX > 1 || balloon.TailY < 0 || balloon.TailY > 1 {
				return dslPanel{}, fmt.Errorf("%s: balloon tail {%g, %g} is outside the picture (want fractions 0..1)",
					where, balloon.TailX, balloon.TailY)
			}
		}
		p.Balloon = balloon
	}
	if p.Art == nil && p.Balloon == nil && p.Caption == "" && p.SFX == "" && p.Title == "" {
		return dslPanel{}, fmt.Errorf("%s: an empty panel (want art, a balloon, a caption, an SFX or a title)", where)
	}
	return p, nil
}

// dslCheckKind wants a table stamped with kind by the constructors;
// a missing or wrong kind names the constructors, so the author
// knows what to reach for.
func dslCheckKind(tbl *lua.LTable, kind, where string) error {
	got, ok := tbl.RawGetString("kind").(lua.LString)
	if !ok || string(got) != kind {
		return fmt.Errorf("%s: not a %s table (build it with the lua/comic.lua constructors)", where, kind)
	}
	return nil
}

// dslString reads a string field; a missing field is "" and a field
// of the wrong kind is an error.
func dslString(tbl *lua.LTable, key, where string) (string, error) {
	v := tbl.RawGetString(key)
	if v == lua.LNil {
		return "", nil
	}
	s, ok := v.(lua.LString)
	if !ok {
		return "", fmt.Errorf("%s: %s is %s (want a string)", where, key, v.Type())
	}
	return string(s), nil
}

// renderDSLArt draws one panel's art in the DSL's Lua state: a
// built-in art name (comic.art.<name>) or a function the script
// wrote itself. The wobble seed is fixed per panel, so a comic
// renders the same way every time.
func (d *dslComic) renderDSLArt(art any, seed int64) (string, error) {
	var fn *lua.LFunction
	switch a := art.(type) {
	case string:
		v := d.art.RawGetString(a)
		f, ok := v.(*lua.LFunction)
		if !ok {
			return "", fmt.Errorf("unknown art %q (have: %s)", a, strings.Join(d.artNames(), ", "))
		}
		fn = f
	case *lua.LFunction:
		fn = a
	default:
		return "", fmt.Errorf("art is %T (want a built-in art name or a function)", art)
	}
	// baseDir is the comic file's directory, so image() paths in the
	// script resolve next to the comic (see luabridge.go).
	ctx := &drawCtx{width: dslComicW, height: dslComicH, bg: "#f5f0e8", wb: newWobbler(seed, 2.5), baseDir: filepath.Dir(d.Path)}
	registerDrawLib(d.L, ctx)
	ctx.sb.WriteString(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d">`, dslComicW, dslComicH))
	ctx.sb.WriteString(`<g stroke="#222" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round">`)
	if err := d.L.CallByParam(lua.P{Fn: fn, NRet: 0, Protect: true}); err != nil {
		return "", fmt.Errorf("art: %w", err)
	}
	ctx.sb.WriteString(`</g></svg>`)
	return ctx.sb.String(), nil
}

func (d *dslComic) artNames() []string {
	var names []string
	d.art.ForEach(func(k, _ lua.LValue) {
		if s, ok := k.(lua.LString); ok {
			names = append(names, string(s))
		}
	})
	sort.Strings(names)
	return names
}

// renderComicDSL renders a loaded DSL comic: panels in page order,
// long balloon text split across panels (3 lines each, as the scene
// comics do), then the same page SVG, PDF and HTML as renderComic.
// dslComicPanels expands a loaded DSL comic into comic panels and
// their picture frames, in reading order: one art render per DSL
// panel (a split balloon/caption reuses its picture), wobble seed
// fixed per DSL panel. Shared by the renderer, the checker and the
// tests, so all three see the same panels.
func dslComicPanels(dsl *dslComic, st comicStyle) ([]comicPanel, []string, error) {
	scene := Scene{Width: dslComicW, Height: dslComicH}
	var panels []comicPanel
	var frames []string
	seed := int64(1000)
	for _, page := range dsl.Pages {
		for _, dp := range page {
			frame := ""
			if dp.Art != nil {
				var err error
				frame, err = dsl.renderDSLArt(dp.Art, seed)
				if err != nil {
					return nil, nil, fmt.Errorf("%s: %w", dsl.Path, err)
				}
			}
			seed++
			for _, cp := range dslExpandPanel(dp, scene, st) {
				panels = append(panels, cp)
				frames = append(frames, frame)
			}
		}
	}
	if len(panels) == 0 {
		return nil, nil, fmt.Errorf("comic %s: no panels", dsl.Path)
	}
	return panels, frames, nil
}

// dslComicPageSVGs renders a loaded DSL comic to page SVGs (no files,
// no rasterising): the pure render the golden tests snapshot.
func dslComicPageSVGs(dsl *dslComic, perPage int, st comicStyle) ([]string, error) {
	if perPage <= 0 {
		perPage = comicPerPage
	}
	panels, frames, err := dslComicPanels(dsl, st)
	if err != nil {
		return nil, err
	}
	nPages := (len(panels) + perPage - 1) / perPage
	pages := make([]string, 0, nPages)
	for p := 0; p < nPages; p++ {
		lo, hi := p*perPage, (p+1)*perPage
		if hi > len(panels) {
			hi = len(panels)
		}
		pages = append(pages, comicPageSVG(panels[lo:hi], frames[lo:hi], "", p+1, nPages, dsl.Title, st))
	}
	return pages, nil
}

func renderComicDSL(dsl *dslComic, outputDir string, perPage int, st comicStyle) error {
	defer dsl.L.Close()
	base := strings.TrimSuffix(filepath.Base(dsl.Path), ".lua")
	if perPage <= 0 {
		perPage = comicPerPage
	}
	panels, frames, err := dslComicPanels(dsl, st)
	if err != nil {
		return err
	}
	pagesDir := filepath.Join(outputDir, base+"-comic")
	if err := os.MkdirAll(pagesDir, 0755); err != nil {
		return err
	}
	nPages := (len(panels) + perPage - 1) / perPage
	var pngPaths []string
	for p := 0; p < nPages; p++ {
		lo, hi := p*perPage, (p+1)*perPage
		if hi > len(panels) {
			hi = len(panels)
		}
		svg := comicPageSVG(panels[lo:hi], frames[lo:hi], "", p+1, nPages, dsl.Title, st)
		svgPath := filepath.Join(pagesDir, fmt.Sprintf("pagxo-%03d.svg", p+1))
		if err := os.WriteFile(svgPath, []byte(svg), 0644); err != nil {
			return err
		}
		pngPath := filepath.Join(pagesDir, fmt.Sprintf("pagxo-%03d.png", p+1))
		if err := rasterize(svgPath, pngPath, comicPageW, comicPageH); err != nil {
			return fmt.Errorf("page %d: %w", p+1, err)
		}
		pngPaths = append(pngPaths, pngPath)
		fmt.Printf("  + page %d/%d (%d panels)\n", p+1, nPages, hi-lo)
	}
	pdfPath := filepath.Join(outputDir, base+"-comic.pdf")
	if err := comicPDFFromPNGs(pngPaths, pdfPath); err != nil {
		return fmt.Errorf("pdf: %w", err)
	}
	fmt.Printf("Comic PDF: %s (%d pages)\n", pdfPath, nPages)
	htmlPath := filepath.Join(outputDir, base+"-comic.html")
	if err := comicWriteHTML(dsl.Title, pagesDir, pngPaths, htmlPath); err != nil {
		return err
	}
	fmt.Printf("Comic HTML: %s\n", htmlPath)
	return nil
}

// dslExpandPanel turns one DSL panel into comic panels: a balloon
// whose text wraps past 3 lines splits across panels (same picture),
// a caption is one panel, a silent panel is one panel.
func dslExpandPanel(dp dslPanel, scene Scene, st comicStyle) []comicPanel {
	cp := comicPanel{scene: scene, sfx: dp.SFX, title: dp.Title}
	text := ""
	if dp.Balloon != nil {
		text = dp.Balloon.Text
		cp.name = dp.Balloon.Speaker
		cp.tailSet = dp.Balloon.TailSet
		cp.tailX = dp.Balloon.TailX
		cp.tailY = dp.Balloon.TailY
	} else if dp.Caption != "" {
		// A caption wraps and splits exactly like a balloon; it
		// used to be set on one unwrapped line, straight out of
		// its box.
		text = dp.Caption
		cp.caption = true
	}
	if text == "" {
		return []comicPanel{cp}
	}
	lines := wrapBalloonText(text, st)
	var out []comicPanel
	for len(lines) > 0 {
		chunk := lines
		if len(chunk) > comicMaxLinesFor(st) {
			chunk = chunk[:comicMaxLinesFor(st)]
		}
		cp2 := cp
		cp2.text = strings.Join(chunk, "\n")
		out = append(out, cp2)
		lines = lines[len(chunk):]
	}
	return out
}
