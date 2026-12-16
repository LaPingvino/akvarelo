package main

import (
	"strings"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

func sampleDoc() bridgeDoc {
	return bridgeDoc{Title: "Demo", Style: "smoothy", Pages: [][]bridgePanel{
		{
			{Art: "moon", Title: "DEMO"},
			{Art: "mouse", Speaker: "Pipo", Text: "Ho, kia bela nokto!", SFX: "TUUU!"},
			{Art: "riverbank", Caption: "Sed sur la bordo — zombioj!"},
		},
		{{Caption: "Fine."}},
	}}
}

func TestDJRoundtripWords(t *testing.T) {
	for _, slides := range []bool{false, true} {
		dj := bridgeToDJ(sampleDoc(), slides)
		back := parseDJ(dj)
		if back.Title != "Demo" || back.Style != "smoothy" {
			t.Fatalf("slides=%v title/style: %+v", slides, back)
		}
		flat := ""
		for _, page := range back.Pages {
			for _, p := range page {
				flat += p.Title + "|" + p.Art + "|" + p.Caption + "|" + p.Speaker + "|" + p.Text + "|" + p.SFX + "\n"
			}
		}
		for _, want := range []string{"moon", "Pipo", "Ho, kia bela nokto!", "TUUU!", "zombioj", "Fine."} {
			if !strings.Contains(flat, want) {
				t.Errorf("slides=%v lost %q in:\n%s\ndj:\n%s", slides, want, flat, dj)
			}
		}
	}
}

func TestParseSlidesDeck(t *testing.T) {
	src := "+++\n[meta]\ntitle = \"Talk\"\nkind = \"slides\"\n+++\n# Talk {master=Title}\n\nSubtitle\n\n## First slide\n\n- a point\n- another\n\n::: notes\nWhat to say.\n:::\n\n## Second\n\n**LUMA:** \"Saluton!\"\n"
	doc := parseDJ(src)
	if doc.Title != "Talk" || len(doc.Pages) != 3 { // title slide + 2
		t.Fatalf("doc: %+v", doc)
	}
	lua := bridgeToLua(doc)
	for _, want := range []string{"a point", "another", "What to say.", "LUMA", "Saluton!"} {
		if !strings.Contains(lua, want) {
			t.Errorf("lua lost %q:\n%s", want, lua)
		}
	}
	scene := bridgeToScene(doc)
	if len(scene.Subtitles) == 0 || scene.DurationSeconds <= 0 {
		t.Fatalf("scene: %+v", scene)
	}
	found := false
	for _, s := range scene.Subtitles {
		if strings.Contains(s.Text, "Saluton") && s.Speaker == "LUMA" {
			found = true
		}
	}
	if !found {
		t.Errorf("scene subtitles: %+v", scene.Subtitles)
	}
}

func TestDJImageRoundtrip(t *testing.T) {
	doc := sampleDoc()
	doc.Pages[0][0].Image = "demo-assets/panel-01.svg"
	doc.Pages[0][1].Image = "demo-assets/panel-02.svg"
	dj := bridgeToDJ(doc, true)
	for _, want := range []string{"![moon](demo-assets/panel-01.svg)", "![mouse](demo-assets/panel-02.svg)"} {
		if !strings.Contains(dj, want) {
			t.Errorf("dj missing %q:\n%s", want, dj)
		}
	}
	if strings.Contains(dj, "[art: moon]") {
		t.Errorf("image panel still has text marker:\n%s", dj)
	}
	back := parseDJ(dj)
	found := 0
	for _, page := range back.Pages {
		for _, p := range page {
			if p.Image != "" {
				found++
				if p.Art == "" {
					t.Errorf("image panel lost art name: %+v", p)
				}
			}
		}
	}
	if found != 2 {
		t.Errorf("want 2 image panels back, got %d: %+v", found, back.Pages)
	}
}

func TestPanelSVGFullFrame(t *testing.T) {
	svg := panelSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1920 1080"><g><circle cx="960" cy="500" r="100"/></g></svg>`,
		bridgePanel{Speaker: "Pipo", Text: "Ho, kia bela nokto!", SFX: "TUUU!"})
	for _, want := range []string{`width="960" height="540"`, "linearGradient", "Pipo: Ho, kia bela nokto!", "TUUU!", `width="2520"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("panelSVG missing %q", want)
		}
	}
}

// luaQuote output must read back byte-identical in gopher-lua,
// including runes strconv.Quote would escape Go-style (NBSP,
// zero-width space, control bytes).
func TestLuaQuoteRoundtrip(t *testing.T) {
	for _, s := range []string{
		"«\u00a0Saluton\u00a0»", "zero\u200bwidth", "a\x01b\x7f",
		"tab\tnl\ncr\r", `quote " back \\ slash`, "ĉu ŝi?", "",
	} {
		L := lua.NewState()
		if err := L.DoString("x = " + luaQuote(s)); err != nil {
			L.Close()
			t.Fatalf("%q: %v", s, err)
		}
		got := L.GetGlobal("x").String()
		L.Close()
		if got != s {
			t.Errorf("luaQuote(%q) read back as %q", s, got)
		}
	}
}
