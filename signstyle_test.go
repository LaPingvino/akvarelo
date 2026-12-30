package main

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Signer styles are presentation only: every style must render the
// same utterance with hands, face/non-manuals, loci, contact and
// caption intact, in a palette distinct from the others. Removing
// a style from the table, or letting one collapse into another's
// palette, fails here.
func TestSignerStylesEnumerateAndRender(t *testing.T) {
	want := []string{"default", "high-contrast", "big-hands", "silhouette",
		"line", "night", "robot"} // blueprint pruned: palette swap only
	got := signStyleNames()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("styles %v, want %v", got, want)
	}
	// Picker inventory (WASM signStyles) matches the table.
	b, err := signStylesJSON()
	if err != nil {
		t.Fatal(err)
	}
	var inv struct {
		Styles []struct {
			Name  string `json:"name"`
			Label string `json:"label"`
		} `json:"styles"`
	}
	if err := json.Unmarshal([]byte(b), &inv); err != nil {
		t.Fatal(err)
	}
	if len(inv.Styles) != len(want) {
		t.Fatalf("picker inventory %d styles, want %d", len(inv.Styles), len(want))
	}
	for i, st := range inv.Styles {
		if st.Name != want[i] || st.Label == "" {
			t.Fatalf("picker style %d = %+v, want %s with label", i, st, want[i])
		}
	}

	u, err := parseSign("# lang: asl\nIX(a) [? GIVE(a>1) ]")
	if err != nil {
		t.Fatal(err)
	}
	lex := demoSignLexicon()
	if err := validateSignLexicon(u, lex); err != nil {
		t.Fatal(err)
	}
	segs := signSegments(u, lex)
	at := segs[len(segs)-1].start + segs[len(segs)-1].dur/2

	palettes := map[string]string{}
	for _, st := range signStyles() {
		frame := signFrameSVGWithOptions(u, lex, at,
			signRenderOptions{Hints: true, Style: st.Name})
		for _, needle := range []string{
			`<svg `, `data-style="` + st.Name + `"`,
			`data-hand-shape=`, `data-brow=`, `data-avatar-head=`,
			`data-locus="a"`, `data-agreement="a&gt;1"`,
			`fill="` + st.BG + `"`, `fill="` + st.Skin + `"`,
			`GIVE(a&gt;1)`, "schematic prototype",
		} {
			if !strings.Contains(frame, needle) {
				t.Fatalf("style %s frame lacks %q", st.Name, needle)
			}
		}
		if n := strings.Count(frame, `data-hand-shape=`); n != 2 {
			t.Fatalf("style %s: %d hands, want 2", st.Name, n)
		}
		// Feature colour must contrast with the face it sits on:
		// brow/eyes in Feature, face in Face, never the same.
		if st.Feature == st.Face {
			t.Fatalf("style %s: feature colour equals face colour", st.Name)
		}
		// Hands contrast by fill, or (line figure) by outline.
		if (st.Skin == st.BG && st.Ink == st.BG) || (st.Skin == st.Torso && st.Ink == st.Torso) {
			t.Fatalf("style %s: hands do not contrast with bg/torso", st.Name)
		}
		key := st.BG + "|" + st.Skin + "|" + st.Torso + "|" + st.Face
		if other, dup := palettes[key]; dup {
			t.Fatalf("styles %s and %s share a palette", other, st.Name)
		}
		palettes[key] = st.Name
		// Deterministic per style.
		if again := signFrameSVGWithOptions(u, lex, at,
			signRenderOptions{Hints: true, Style: st.Name}); again != frame {
			t.Fatalf("style %s rendering is not deterministic", st.Name)
		}
	}
}

// The structural variants must actually differ structurally, not
// just in palette: line joints, robot visor/antenna, big hands
// measurably bigger, silhouette light features on a dark head.
func TestSignerStyleStructures(t *testing.T) {
	u, err := parseSign("# lang: asl\nHELLO")
	if err != nil {
		t.Fatal(err)
	}
	lex := demoSignLexicon()
	frame := func(style string) string {
		return signFrameSVGWithOptions(u, lex, 0.2,
			signRenderOptions{Hints: true, Style: style})
	}
	if f := frame("line"); !strings.Contains(f, `data-joint="elbow"`) ||
		!strings.Contains(f, `data-joint="wrist"`) {
		t.Fatal("line style lacks joint dots")
	}
	if f := frame("robot"); !strings.Contains(f, `data-visor="1"`) ||
		!strings.Contains(f, `data-antenna="1"`) ||
		!strings.Contains(f, `data-arm-panel="elbow"`) {
		t.Fatal("robot style lacks visor/antenna/arm panels")
	}
	if f := frame("default"); strings.Contains(f, "data-visor") ||
		strings.Contains(f, "data-joint") {
		t.Fatal("default style gained structural extras")
	}
	scale := func(svg string) float64 {
		m := regexp.MustCompile(`data-hand-shape="[^"]*"[^>]*scale\((-?[0-9.]+) ([0-9.]+)\)`).FindStringSubmatch(svg)
		if m == nil {
			t.Fatal("no hand scale in frame")
		}
		v, _ := strconv.ParseFloat(m[2], 64)
		return v
	}
	if big, def := scale(frame("big-hands")), scale(frame("default")); big < def*1.4 {
		t.Fatalf("big-hands hand scale %.2f, want >= 1.4x default %.2f", big, def)
	}
	sil, _ := resolveSignStyle("silhouette")
	if sil.Face != "#14181c" || sil.Feature != "#f7f3ea" {
		t.Fatalf("silhouette face/feature = %s/%s, want dark/light", sil.Face, sil.Feature)
	}
	// Unknown style: CLI gate errors naming the inventory; the
	// renderer itself falls back to default rather than failing.
	if err := validateSignStyleName("plaid"); err == nil ||
		!strings.Contains(err.Error(), "big-hands") {
		t.Fatalf("unknown style error = %v", err)
	}
	if f := frame("plaid"); !strings.Contains(f, `data-style="default"`) {
		t.Fatal("unknown style did not fall back to default in renderer")
	}
	if err := runSign([]string{"--style=plaid", "x.sgn"}); err == nil {
		t.Fatal("CLI accepted unknown --style")
	}
	if err := runSign([]string{"--styles"}); err != nil {
		t.Fatalf("--styles: %v", err)
	}
}

// Style is presentation only: it must not leak into the text
// outputs (VTT/timeline), exactly like hints.
func TestSignerStyleNotInTextOutputs(t *testing.T) {
	u, err := parseSign("# lang: asl\nHELLO IX(a) GIVE(a>1)")
	if err != nil {
		t.Fatal(err)
	}
	lex := demoSignLexicon()
	if vtt := signVTT(u, lex); strings.Contains(vtt, "robot") ||
		strings.Contains(vtt, "style") {
		t.Fatalf("style leaked into VTT:\n%s", vtt)
	}
	tl, err := signTimelineJSON(u, lex)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(tl), "robot") || strings.Contains(string(tl), `"style"`) {
		t.Fatalf("style leaked into timeline:\n%s", tl)
	}
}

// Between signs hands travel in an arc, not a straight slide
// through the torso: the blend midpoint sits above the chord.
func TestBlendPoseArcs(t *testing.T) {
	a := signPose{LeftHand: [2]float64{235, 455}, RightHand: [2]float64{405, 455}}
	b := signPose{LeftHand: [2]float64{235, 455}, RightHand: [2]float64{405, 455}}
	mid := blendPose(a, b, 0.5)
	if mid.RightHand[1] >= 455 || mid.LeftHand[1] >= 455 {
		t.Fatalf("blend midpoint y=%.1f/%.1f, want arc lift above 455",
			mid.LeftHand[1], mid.RightHand[1])
	}
	if end := blendPose(a, b, 1); end.RightHand[1] != 455 {
		t.Fatalf("blend end y=%.1f, want exact target 455", end.RightHand[1])
	}
}
