package main

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuiltInLooksComplete(t *testing.T) {
	looks := builtInLooks()
	if len(looks) < 10 {
		t.Fatalf("expected at least 10 built-in looks, got %d", len(looks))
	}
	requiredKeys := []string{"ink", "muted", "faint", "accent", "accent2", "good", "warn", "alert", "surface"}
	for _, lk := range looks {
		for _, k := range requiredKeys {
			if lk.Palette[k] == "" {
				t.Errorf("look %q missing semantic palette key %q", lk.Name, k)
			}
		}
		if got, ok := findLook(lk.Name); !ok || got.Name != lk.Name {
			t.Errorf("findLook(%q) failed", lk.Name)
		}
		for _, alias := range lk.Aliases {
			if got, ok := findLook(alias); !ok || got.Name != lk.Name {
				t.Errorf("findLook alias %q -> %q failed", alias, lk.Name)
			}
		}
	}
}

func TestDrawInReplacesInstantStubNoFlash(t *testing.T) {
	b := newSceneBuilder("INT. TEST", &charRegistry{byKey: map[string]string{}})
	b.now = 2.0
	b.directive(`shape: box rect 100 100 400 200 color=#fff`)
	b.directive(`draw: box for 1.0`)

	e := b.getElement("box")
	if e == nil {
		t.Fatal("box element missing")
	}
	if len(e.Keyframes) != 2 {
		t.Fatalf("expected 2 monotonic keyframes after drawIn, got %d: %+v", len(e.Keyframes), e.Keyframes)
	}
	if e.Keyframes[0].Time != 2.0 || e.Keyframes[1].Time != 3.0 {
		t.Fatalf("unexpected keyframe times: %+v", e.Keyframes)
	}
	if e.Keyframes[0].Reveal == nil || *e.Keyframes[0].Reveal != 0 {
		t.Fatalf("expected initial reveal=0, got %+v", e.Keyframes[0].Reveal)
	}
	if e.Keyframes[1].Reveal == nil || *e.Keyframes[1].Reveal != 1 {
		t.Fatalf("expected final reveal=1, got %+v", e.Keyframes[1].Reveal)
	}
	// Verify reveal at t=2.005 is near 0 (not flashed to 1).
	st := elementAtFull(*e, 2.005)
	if st.Reveal > 0.05 {
		t.Fatalf("expected smooth start without flash, got reveal=%.3f at t=2.005", st.Reveal)
	}
}

func TestAsyncParallelChoreography(t *testing.T) {
	b := newSceneBuilder("INT. PARALLEL", &charRegistry{byKey: map[string]string{}})
	b.now = 1.0
	b.directive(`shape: a rect 100 100 200 100`)
	b.directive(`shape: b circle 500 300 80`)
	b.directive(`draw: a for 1.2 async`)
	if b.now != 1.0 {
		t.Fatalf("async draw should not advance b.now, got %.2f", b.now)
	}
	b.directive(`draw: b for 1.2`)
	if math.Abs(b.now-2.2) > 0.001 {
		t.Fatalf("blocking draw should advance b.now to 2.2, got %.2f", b.now)
	}
	b.directive(`fade: a to 0.3 for 0.5 async`)
	if math.Abs(b.now-2.2) > 0.001 {
		t.Fatalf("async fade should not advance b.now, got %.2f", b.now)
	}
	b.directive(`rotate: b to 45 for 0.5`)
	if math.Abs(b.now-2.7) > 0.001 {
		t.Fatalf("rotate should advance b.now to 2.7, got %.2f", b.now)
	}
	if st := elementAtFull(*b.getElement("a"), 2.7); math.Abs(st.Opacity-0.3) > 0.02 {
		t.Fatalf("expected faded opacity 0.3, got %.3f", st.Opacity)
	}
	if st := elementAtFull(*b.getElement("b"), 2.7); math.Abs(st.Rotate-45) > 0.1 {
		t.Fatalf("expected rotation 45, got %.2f", st.Rotate)
	}
}

func TestFixedHUDStaysOutsideCamera(t *testing.T) {
	b := newSceneBuilder("INT. HUD", &charRegistry{byKey: map[string]string{}})
	b.directive(`look: cinema`)
	b.directive(`camera: 960 540 2.0 for 2.0`)
	b.directive(`shape: stagebox rect 400 300 400 200 color=accent`)
	b.directive(`label: hud "LIVE TELEMETRY" 100 80 size=28 color=cyan mono fixed bg=surface pad=12`)

	b.scene.DurationSeconds = 5
	for _, e := range b.elems {
		b.scene.Elements = append(b.scene.Elements, *e)
	}
	fa := &frameAssets{elemVariants: map[string][]string{}, walkVariants: map[string][2][]string{}}
	svg := composeFrame(b.scene, fa, 3.5, 0)

	camIdx := strings.Index(svg, `scale(2.00000)`)
	stageIdx := strings.Index(svg, `width="400.00" height="200.00"`)
	hudIdx := strings.Index(svg, `LIVE TELEMETRY`)
	if camIdx < 0 || stageIdx < 0 || hudIdx < 0 {
		t.Fatalf("missing expected SVG pieces (cam=%d stage=%d hud=%d)", camIdx, stageIdx, hudIdx)
	}
	// Camera group closes BEFORE the fixed HUD element.
	closeBetween := strings.Index(svg[stageIdx:hudIdx], `</g></g>`)
	if closeBetween < 0 {
		t.Fatalf("expected camera group to close before fixed HUD element")
	}
}

func TestNewShapesAndTypewriterRender(t *testing.T) {
	ds := drawStyle{Wobble: 0, Sans: "Noto Sans", Mono: "Source Code Pro", Radius: 8, Ink: "#EEF2F8"}
	shapes := []Element{
		{ID: "c", Shape: "circle", Geom: []float64{200, 200, 60}, Color: "#38BDF8"},
		{ID: "e", Shape: "ellipse", Geom: []float64{300, 200, 80, 40}, Color: "#38BDF8"},
		{ID: "r", Shape: "ring", Geom: []float64{400, 200, 50}, Color: "#10B981", StrokeWidth: 8},
		{ID: "p", Shape: "pill", Geom: []float64{100, 300, 180, 44}, Color: "#F59E0B", Fill: "#0E1626"},
		{ID: "cv", Shape: "curvearrow", Geom: []float64{100, 400, 250, 320, 420, 400}, Color: "#A78BFA", Dashed: true},
		{ID: "br", Shape: "bar", Geom: []float64{100, 460, 300, 20}, Color: "#10B981"},
		{ID: "pn", Shape: "panel", Geom: []float64{100, 500, 420, 180}, Color: "#38BDF8", Subtext: "accolade.tui"},
	}
	for _, s := range shapes {
		out := renderShapeSVGReveal(s, ds, 1, 0, 0.5)
		if out == "" {
			t.Errorf("shape %q rendered empty SVG", s.Shape)
		}
	}
	if !strings.Contains(renderShapeSVGReveal(shapes[4], ds, 1, 0, 1), `stroke-dasharray=`) {
		t.Errorf("expected dashed curve to emit stroke-dasharray")
	}

	tw := Element{ID: "tw", Text: "HELLO WORLD", Geom: []float64{100, 100}, Size: 32, Mono: true, Typewriter: true, Bg: "#0E1626"}
	half := renderTextSVGReveal(tw, ds, 1, 0.5)
	if !strings.Contains(half, "HELLO") || strings.Contains(half, "WORLD") || !strings.Contains(half, "▌") {
		t.Fatalf("unexpected typewriter half-reveal output: %s", half)
	}
	full := renderTextSVGReveal(tw, ds, 1, 1.0)
	if !strings.Contains(full, "HELLO WORLD") || strings.Contains(full, "▌") {
		t.Fatalf("unexpected typewriter full-reveal output: %s", full)
	}
}

func TestAccoladeBoardAndDataPath(t *testing.T) {
	script := `Title: TEST BOARD
[[look: cinema]]
[[dataPath: story.assets]]

INT. SHOT ONE
[[board: 01-open.png, duration: 5.00]]
[[label: cap "Opening shot" 960 980 size=34 fixed]]
[[board: 02-next.png, duration: 4.50]]
`
	dir := t.TempDir()
	fp := filepath.Join(dir, "board.fountain")
	if err := os.WriteFile(fp, []byte(script), 0644); err != nil {
		t.Fatal(err)
	}
	elems, err := parseFountain(fp)
	if err != nil {
		t.Fatal(err)
	}
	fscenes := splitIntoScenes(elems)
	if len(fscenes) != 1 {
		t.Fatalf("expected 1 scene, got %d", len(fscenes))
	}
	scenes := fountainSceneToScenes(fscenes[0], &charRegistry{byKey: map[string]string{}}, "cinema", "story.assets")
	sc := scenes[0]
	if sc.Look != "cinema" || sc.DataPath != "story.assets" {
		t.Fatalf("expected inherited look=cinema & dataPath=story.assets, got look=%q dataPath=%q", sc.Look, sc.DataPath)
	}
	if len(sc.Elements) != 3 {
		t.Fatalf("expected 3 elements (1 label + 2 boards), got %d", len(sc.Elements))
	}
	// Label must come before boards so boards render behind foreground overlays.
	if sc.Elements[0].ID != "cap" {
		t.Fatalf("expected foreground label first, got %q", sc.Elements[0].ID)
	}
	// First board should turn off when the second board starts.
	b1 := sc.Elements[1]
	if st := elementAtFull(b1, 8.0); st.Visible {
		t.Fatalf("expected board 1 to be hidden while board 2 is active")
	}
}

func TestBuiltInSFXSynthesisAndCameraStretch(t *testing.T) {
	dir := t.TempDir()
	for _, name := range builtInSFXNames {
		p, err := ensureBuiltInSFX(name, dir)
		if err != nil {
			t.Fatalf("ensureBuiltInSFX(%q): %v", name, err)
		}
		info, err := os.Stat(p)
		if err != nil || info.Size() < 1000 {
			t.Fatalf("expected non-empty WAV for %q, got size=%d err=%v", name, info.Size(), err)
		}
	}
	// Verify voice filter lineKey backwards-compatibility: empty filter leaves key identical.
	eng := espeakEngine{}
	specPlain := VoiceSpec{Voice: "m3", Speed: 160, Pitch: 50}
	specFX := specPlain
	specFX.Filter = "radio"
	if lineKey(eng, specPlain, "Saluton") == lineKey(eng, specFX, "Saluton") {
		t.Fatalf("expected VoiceSpec.Filter to namespace lineKey")
	}
}

func TestBuildVoicePlanRescalesCameraAndSFX(t *testing.T) {
	// buildVoicePlan measures each line with ffprobe (audioDuration).
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not on PATH")
	}
	// Deterministic stub engine that returns 4.0s for every line.
	dir := t.TempDir()
	wavPath := filepath.Join(dir, "four.wav")
	L, R := make([]float64, 4*sfxSampleRate), make([]float64, 4*sfxSampleRate)
	if err := writeStereoWAV(wavPath, sfxSampleRate, L, R); err != nil {
		t.Fatal(err)
	}
	eng := stubVoiceEngine{wav: wavPath, rate: sfxSampleRate}
	scene := Scene{
		ID:              "s-001",
		Width:           1920,
		Height:          1080,
		DurationSeconds: 5.0,
		Camera:          []CameraKey{{Time: 0, X: 960, Y: 540, Zoom: 1}, {Time: 2.5, X: 500, Y: 400, Zoom: 2}},
		SFX:             []SFXCue{{Time: 2.5, Sound: "chime"}},
		Subtitles:       []Sub{{Time: 1.0, Duration: 1.0, Text: "Line one"}, {Time: 2.5, Duration: 1.0, Text: "Line two"}},
	}
	plan, err := buildVoicePlan(eng, VoiceConfig{}, []sceneFile{{Scene: scene}}, dir)
	if err != nil {
		t.Fatal(err)
	}
	out := plan.Scenes[0]
	// Total audio = 1.0 gap + 4.0 line1 + 0.5 gap + 4.0 line2 = 9.5s (scale factor = 9.5/5.0 = 1.9).
	if math.Abs(out.DurationSeconds-9.5) > 0.05 {
		t.Fatalf("expected stretched duration ~9.5s, got %.2fs", out.DurationSeconds)
	}
	wantT := 2.5 * (out.DurationSeconds / 5.0)
	if math.Abs(out.Camera[1].Time-wantT) > 0.05 {
		t.Fatalf("expected camera key rescaled to %.2fs, got %.2fs", wantT, out.Camera[1].Time)
	}
	if math.Abs(out.SFX[0].Time-wantT) > 0.05 {
		t.Fatalf("expected SFX cue rescaled to %.2fs, got %.2fs", wantT, out.SFX[0].Time)
	}
}

type stubVoiceEngine struct {
	wav  string
	rate int
}

func (s stubVoiceEngine) Name() string                 { return "stub" }
func (s stubVoiceEngine) Available() error             { return nil }
func (s stubVoiceEngine) SampleRate() int              { return s.rate }
func (s stubVoiceEngine) Fingerprint(VoiceSpec) string { return "stub" }
func (s stubVoiceEngine) Synth(_ VoiceSpec, _, out string) error {
	data, err := os.ReadFile(s.wav)
	if err != nil {
		return err
	}
	return os.WriteFile(out, data, 0644)
}
