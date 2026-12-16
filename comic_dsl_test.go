package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testDemoComic = "examples/muso-kaj-zombioj.lua"

func TestComicDSLLoadsDemo(t *testing.T) {
	dsl, err := loadComicDSL(testDemoComic, "lua")
	if err != nil {
		t.Fatal(err)
	}
	defer dsl.L.Close()
	if dsl.Title != "Muso kaj Zombioj" {
		t.Errorf("title = %q", dsl.Title)
	}
	if dsl.Style != "wiggly" {
		t.Errorf("style = %q (the demo wears the wiggly look)", dsl.Style)
	}
	if len(dsl.Pages) != 2 {
		t.Fatalf("pages = %d (want 2)", len(dsl.Pages))
	}
	var panels int
	for _, page := range dsl.Pages {
		panels += len(page)
	}
	if panels != 8 {
		t.Errorf("panels = %d (want 8)", panels)
	}
	// The boat panel: Pipo speaks, from a custom art function, with
	// a tail aimed at the mouse on deck (right of centre).
	p := dsl.Pages[0][1]
	if p.Balloon == nil || p.Balloon.Speaker != "Pipo" {
		t.Fatalf("panel 2 balloon = %+v", p.Balloon)
	}
	if _, isName := p.Art.(string); isName || p.Art == nil {
		t.Errorf("panel 2 art = %v (want the custom boat function)", p.Art)
	}
	if !p.Balloon.TailSet || p.Balloon.TailX < 0.3 || p.Balloon.TailX > 0.75 {
		t.Errorf("panel 2 tail = %+v", p.Balloon)
	}
	if p.SFX != "TUUU-TUUU!" {
		t.Errorf("panel 2 sfx = %q", p.SFX)
	}
	// The title card has no balloon and no caption: a silent beat.
	if dsl.Pages[0][0].Balloon != nil || dsl.Pages[0][0].Title == "" {
		t.Errorf("panel 1 = %+v", dsl.Pages[0][0])
	}
}

func TestComicDSLArtRenders(t *testing.T) {
	dsl, err := loadComicDSL(testDemoComic, "lua")
	if err != nil {
		t.Fatal(err)
	}
	defer dsl.L.Close()
	for _, name := range []string{"boat", "mouse", "zombie", "moon", "riverbank"} {
		svg, err := dsl.renderDSLArt(name, 1000)
		if err != nil {
			t.Errorf("art %s: %v", name, err)
			continue
		}
		if !strings.HasPrefix(svg, "<svg") || !strings.Contains(svg, "</svg>") {
			t.Errorf("art %s: not an svg (%d bytes)", name, len(svg))
		}
	}
	// A custom art function (the dance panel) renders too.
	svg, err := dsl.renderDSLArt(dsl.Pages[0][5].Art, 1005)
	if err != nil {
		t.Fatal(err)
	}
	if len(svg) < 100 {
		t.Errorf("dance art too short: %d bytes", len(svg))
	}
	if _, err := dsl.renderDSLArt("nope", 1000); err == nil {
		t.Error("unknown art loaded")
	}
}

// image() embeds a PNG next to the comic as a data URI, not a link.
func TestComicDSLImageEmbeds(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{200, 30, 30, 255})
	f, err := os.Create(filepath.Join(dir, "assets", "dot.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()
	src := filepath.Join(dir, "pic.lua")
	if err := os.WriteFile(src, []byte(
		"local c = require(\"comic\")\n"+
			"local function pic() image(\"assets/dot.png\", 0, 0, 100, 100) end\n"+
			"return c.comic{ title = \"x\", pages = { c.page{ c.panel{ art = pic } } } }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	dsl, err := loadComicDSL(src, "lua")
	if err != nil {
		t.Fatal(err)
	}
	defer dsl.L.Close()
	svg, err := dsl.renderDSLArt(dsl.Pages[0][0].Art, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(svg, "<image") || !strings.Contains(svg, "data:image/png;base64,") {
		t.Error("image() art has no embedded image")
	}
}

func TestComicDSLImageMissing(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "missing.lua")
	if err := os.WriteFile(src, []byte(
		"local c = require(\"comic\")\n"+
			"local function pic() image(\"assets/nope.png\", 0, 0, 100, 100) end\n"+
			"return c.comic{ title = \"x\", pages = { c.page{ c.panel{ art = pic } } } }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	dsl, err := loadComicDSL(src, "lua")
	if err != nil {
		t.Fatal(err)
	}
	defer dsl.L.Close()
	if _, err := dsl.renderDSLArt(dsl.Pages[0][0].Art, 1000); err == nil {
		t.Error("a missing image rendered (want a clear error)")
	}
}

func TestComicDSLRejectsBadFiles(t *testing.T) {
	dir := t.TempDir()
	// A plain table, not built with the constructors.
	bad := filepath.Join(dir, "bad.lua")
	if err := os.WriteFile(bad, []byte("return { title = \"x\", pages = {} }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadComicDSL(bad, "lua"); err == nil {
		t.Error("a kind-less comic loaded")
	}
	// An empty panel.
	empty := filepath.Join(dir, "empty.lua")
	if err := os.WriteFile(empty, []byte(
		"local c = require(\"comic\")\nreturn c.comic{ title = \"x\", pages = { c.page{ c.panel{} } } }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadComicDSL(empty, "lua"); err == nil {
		t.Error("an empty panel loaded")
	}
	// A balloon with no text.
	notext := filepath.Join(dir, "notext.lua")
	if err := os.WriteFile(notext, []byte(
		"local c = require(\"comic\")\nreturn c.comic{ title = \"x\", pages = { c.page{ c.panel{ balloon = c.balloon(\"Pipo\", \"\") } } } }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadComicDSL(notext, "lua"); err == nil {
		t.Error("a text-less balloon loaded")
	}
}
