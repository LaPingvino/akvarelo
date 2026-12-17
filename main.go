package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Scene description format
type Scene struct {
	ID              string            `json:"id"`
	Title           string            `json:"title"`
	Description     string            `json:"description"`
	Width           int               `json:"width"`
	Height          int               `json:"height"`
	FPS             int               `json:"fps"`
	DurationSeconds float64           `json:"duration_seconds"`
	Background      string            `json:"background"`
	Set             string            `json:"set,omitempty"` // lua/sets/<name>.lua full-canvas background
	SetParams       map[string]string `json:"set_params,omitempty"`
	Style           string            `json:"style,omitempty"`      // sketch (default), reklamo, dream, clean
	FadeIn          float64           `json:"fade_in,omitempty"`    // seconds
	FadeOut         float64           `json:"fade_out,omitempty"`   // seconds
	TitleCard       string            `json:"title_card,omitempty"` // big centered text (proverb)
	TitleSub        string            `json:"title_sub,omitempty"`  // smaller line under it
	Pan             []float64         `json:"pan,omitempty"`        // [fromPx, toPx] horizontal camera drift (video only)
	Camera          []CameraKey       `json:"camera,omitempty"`     // keyframed pan+zoom (explain.go); supersedes Pan

	// Drawing style for native elements (explain.go). The film is drawn by
	// hand and wants the wobble; an explainer about addressing wants exact
	// geometry, because a crooked box in a diagram reads as imprecision
	// rather than as warmth.
	Wobble        *float64 `json:"wobble,omitempty"`    // native-element jitter; 0 = exact
	Font          string   `json:"font,omitempty"`      // display family
	MonoFont      string   `json:"mono_font,omitempty"` // family for notation
	Backdrop      string   `json:"backdrop,omitempty"`  // "", "dots", "grid"
	BackdropColor string   `json:"backdrop_color,omitempty"`
	Radius        float64  `json:"radius,omitempty"` // corner radius for exact rects
	// Ink is the default colour for native elements that name none. It has
	// to travel with the look: a default baked in for cream paper is
	// invisible on a dark ground, which is exactly what happened.
	Ink string `json:"ink,omitempty"`

	// Cinema / look extensions (looks.go, cinema.go, sfx.go). All omitempty
	// so existing scene JSONs stay byte-identical.
	Look          string    `json:"look,omitempty"`           // active look preset name
	Gradient      string    `json:"gradient,omitempty"`       // "#top #bot" or "radial #center #edge"
	Vignette      float64   `json:"vignette,omitempty"`       // 0..1 radial edge darkening
	Letterbox     float64   `json:"letterbox,omitempty"`      // aspect ratio (e.g. 2.39) for cinema bars
	RenderFPS     int       `json:"render_fps,omitempty"`     // per-scene render FPS (0 = default 12)
	Transition    string    `json:"transition,omitempty"`     // transition INTO this scene: "crossfade"
	TransitionDur float64   `json:"transition_dur,omitempty"` // transition duration in seconds
	DataPath      string    `json:"data_path,omitempty"`      // Accolade [[dataPath:]] folder for boards/images
	SFX           []SFXCue  `json:"sfx,omitempty"`            // timed sound effects
	Elements      []Element `json:"elements"`
	Subtitles     []Sub     `json:"subtitles"`
}

// SFXCue triggers a built-in synthesized sound effect or an external audio
// file at a specific timestamp in the scene.
type SFXCue struct {
	Time   float64 `json:"time"`
	Sound  string  `json:"sound"`             // built-in name (chime, whoosh, ...) or file path
	GainDB float64 `json:"gain_db,omitempty"` // dB adjustment (0 = default -6 dB)
}

type Element struct {
	ID        string            `json:"id"`
	Asset     string            `json:"asset"`            // static SVG file
	Character string            `json:"character"`        // character ID (from characters/*.json)
	Pose      string            `json:"pose"`             // pose for the character
	Script    string            `json:"script,omitempty"` // prop script in lua/props/
	Canvas    []int             `json:"canvas,omitempty"` // prop canvas [w,h] (default 400x400)
	Params    map[string]string `json:"params,omitempty"` // prop parameters
	Flip      bool              `json:"flip,omitempty"`   // mirror horizontally (face the other way)
	Scale     float64           `json:"scale"`
	Keyframes []Keyframe        `json:"keyframes"`

	// Native diagram elements (explain.go). These are drawn by Go in scene
	// coordinates instead of going through the Lua pipeline, because a
	// diagram needs exact geometry where a character needs a canvas.
	Shape       string    `json:"shape,omitempty"` // rect|line|arrow|bracket|grid|circle|ellipse|ring|pill|curve|curvearrow|bar|panel
	Image       string    `json:"image,omitempty"` // raster image path (PNG/JPG/WebP) embedded in SVG
	Fit         string    `json:"fit,omitempty"`   // image fit: cover (default) | contain
	Geom        []float64 `json:"geom,omitempty"`  // shape/image geometry, or [x,y] for text
	Text        string    `json:"text,omitempty"`
	Subtext     string    `json:"subtext,omitempty"` // optional header/title (e.g. panel title bar)
	Size        float64   `json:"size,omitempty"`
	Color       string    `json:"color,omitempty"`
	Fill        string    `json:"fill,omitempty"`
	Bg          string    `json:"bg,omitempty"`  // background plate color behind label text
	Pad         float64   `json:"pad,omitempty"` // padding around label background plate
	StrokeWidth float64   `json:"stroke_width,omitempty"`
	Anchor      string    `json:"anchor,omitempty"` // start|middle|end
	Mono        bool      `json:"mono,omitempty"`
	Weight      string    `json:"weight,omitempty"`     // CSS font-weight
	Tracking    float64   `json:"tracking,omitempty"`   // letter-spacing, px
	Dashed      bool      `json:"dashed,omitempty"`     // dashed stroke
	Dash        string    `json:"dash,omitempty"`       // custom stroke-dasharray
	Fixed       bool      `json:"fixed,omitempty"`      // screen-pinned HUD layer (outside camera transform)
	Shadow      bool      `json:"shadow,omitempty"`     // soft drop shadow
	Glow        bool      `json:"glow,omitempty"`       // soft luminous bloom
	Typewriter  bool      `json:"typewriter,omitempty"` // reveal label character-by-character
	Radius      float64   `json:"radius,omitempty"`     // per-element corner radius override
	Opacity     float64   `json:"opacity,omitempty"`    // base opacity multiplier (0 = 1.0)
	Z           int       `json:"z,omitempty"`          // optional z-layer override for native elements
}

type Keyframe struct {
	Time    float64 `json:"time"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Opacity float64 `json:"opacity"`

	// Explainer channels (explain.go). Pointers where zero is a meaningful
	// value: scale 0 and reveal 0 both mean something, so they cannot be
	// told from "unset" any other way.
	Scale  *float64 `json:"scale,omitempty"`
	Rotate float64  `json:"rotate,omitempty"`
	Reveal *float64 `json:"reveal,omitempty"` // 0..1 wipe-in
	Ease   string   `json:"ease,omitempty"`   // linear|smooth|in|out
}

type Sub struct {
	Time     float64 `json:"time"`
	Duration float64 `json:"duration"`
	Text     string  `json:"text"`
	Speaker  string  `json:"speaker,omitempty"` // element ID of who is talking

	// Say is what the speech engine is given, when that has to differ from
	// what the viewer reads. A subtitle saying "a /64" should be spoken as
	// "a slash sixty-four", and a screen full of "2001:db8::/32" is read by
	// a synthesizer as "colonslash". Written in the screenplay as
	// {written|spoken}; empty means Text is spoken as it stands.
	Say string `json:"say,omitempty"`
}

// Spoken is the text to synthesize for this subtitle.
func (s Sub) Spoken() string {
	if s.Say != "" {
		return s.Say
	}
	return s.Text
}

// Lottie format types (minimal subset)
type Lottie struct {
	V      string        `json:"v"`
	Fr     int           `json:"fr"`
	IP     int           `json:"ip"`
	OP     int           `json:"op"`
	W      int           `json:"w"`
	H      int           `json:"h"`
	Nm     string        `json:"nm"`
	Fonts  *LottieFonts  `json:"fonts,omitempty"`
	Layers []LottieLayer `json:"layers"`
}

type LottieFonts struct {
	List []LottieFont `json:"list"`
}

type LottieFont struct {
	FName   string  `json:"fName"`
	FFamily string  `json:"fFamily"`
	FStyle  string  `json:"fStyle"`
	Ascent  float64 `json:"ascent"`
}

type LottieLayer struct {
	Ty int    `json:"ty"`
	Nm string `json:"nm"`
	// Shape layer fields
	Shapes []any `json:"shapes,omitempty"`
	// Solid layer fields
	SW int    `json:"sw,omitempty"`
	SH int    `json:"sh,omitempty"`
	SC string `json:"sc,omitempty"`
	// Text layer field
	T any `json:"t,omitempty"`
	// Transform
	Ks LottieTransform `json:"ks"`
	// Timing
	IP int `json:"ip"`
	OP int `json:"op"`
	St int `json:"st"`
}

type LottieTransform struct {
	O *LottieAnimatedValue `json:"o,omitempty"` // opacity
	P *LottieAnimatedMulti `json:"p,omitempty"` // position
	S *LottieAnimatedMulti `json:"s,omitempty"` // scale
	A *LottieAnimatedMulti `json:"a,omitempty"` // anchor
	R *LottieAnimatedValue `json:"r,omitempty"` // rotation
}

type LottieAnimatedValue struct {
	A int `json:"a"` // 0=static, 1=animated
	K any `json:"k"` // value or keyframes
}

type LottieAnimatedMulti struct {
	A int `json:"a"`
	K any `json:"k"`
}

type LottieKeyframe struct {
	T float64   `json:"t"`           // time in frames
	S []float64 `json:"s"`           // start value
	E []float64 `json:"e,omitempty"` // end value
	I *Bezier   `json:"i,omitempty"`
	O *Bezier   `json:"o,omitempty"`
}

type Bezier struct {
	X []float64 `json:"x"`
	Y []float64 `json:"y"`
}

// staticTransform builds a non-animated full-opacity transform at 0,0.
func staticTransform() LottieTransform {
	return LottieTransform{
		O: &LottieAnimatedValue{A: 0, K: 100},
		P: &LottieAnimatedMulti{A: 0, K: []float64{0, 0, 0}},
		S: &LottieAnimatedMulti{A: 0, K: []float64{100, 100, 100}},
		A: &LottieAnimatedMulti{A: 0, K: []float64{0, 0, 0}},
		R: &LottieAnimatedValue{A: 0, K: 0},
	}
}

// sceneToLottie converts a scene into Lottie layers. `offset` shifts all
// timing by that many frames so scenes can be concatenated into one
// episode file. Layer order (top to bottom): fade, title text, elements,
// set, background solid.
func sceneToLottie(scene Scene, charDir string, luaDir string, offset int) Lottie {
	totalFrames := int(scene.DurationSeconds * float64(scene.FPS))
	style := scene.Style
	if style == "" {
		style = "sketch"
	}

	lottie := Lottie{
		V:  "5.7.0",
		Fr: scene.FPS,
		IP: offset,
		OP: offset + totalFrames,
		W:  scene.Width,
		H:  scene.Height,
		Nm: scene.Title,
	}

	// Fade in/out — a background-colored solid on top of everything
	if scene.FadeIn > 0 || scene.FadeOut > 0 {
		var kfs []LottieKeyframe
		fadeColor := scene.Background
		if fadeColor == "" {
			fadeColor = "#111111"
		}
		if scene.FadeIn > 0 {
			kfs = append(kfs,
				LottieKeyframe{T: float64(offset), S: []float64{100}, E: []float64{0}},
				LottieKeyframe{T: float64(offset) + scene.FadeIn*float64(scene.FPS), S: []float64{0}})
		} else {
			kfs = append(kfs, LottieKeyframe{T: float64(offset), S: []float64{0}})
		}
		if scene.FadeOut > 0 {
			outStart := float64(offset+totalFrames) - scene.FadeOut*float64(scene.FPS)
			kfs = append(kfs,
				LottieKeyframe{T: outStart, S: []float64{0}, E: []float64{100}},
				LottieKeyframe{T: float64(offset + totalFrames), S: []float64{100}})
		}
		fade := LottieLayer{
			Ty: 1, Nm: "fade", SW: scene.Width, SH: scene.Height, SC: "#111111",
			IP: offset, OP: offset + totalFrames, St: 0,
			Ks: staticTransform(),
		}
		fade.Ks.O = &LottieAnimatedValue{A: 1, K: kfs}
		fade.Ks.P = &LottieAnimatedMulti{A: 0, K: []float64{float64(scene.Width) / 2, float64(scene.Height) / 2, 0}}
		lottie.Layers = append(lottie.Layers, fade)
	}

	// Title card text
	if scene.TitleCard != "" {
		lottie.Fonts = &LottieFonts{List: []LottieFont{
			{FName: "sans-serif", FFamily: "Patrick Hand, Comic Sans MS, cursive", FStyle: "Regular", Ascent: 75},
		}}
		lottie.Layers = append(lottie.Layers,
			titleTextLayer(scene.TitleCard, 72, float64(scene.Height)*0.46, scene, offset, totalFrames))
		if scene.TitleSub != "" {
			lottie.Layers = append(lottie.Layers,
				titleTextLayer(scene.TitleSub, 40, float64(scene.Height)*0.58, scene, offset, totalFrames))
		}
	}

	// Element layers
	for _, elem := range scene.Elements {
		layer := elementToLayer(elem, scene, style, charDir, luaDir, offset, totalFrames)
		lottie.Layers = append(lottie.Layers, layer)
	}

	// Set background (full-canvas drawing under the elements)
	if scene.Set != "" {
		svg, err := renderSet(luaDir, scene.Set, scene.Width, scene.Height, style, 0, scene.SetParams)
		if err != nil {
			fmt.Printf("  Warning: set %s failed: %v\n", scene.Set, err)
		} else {
			shapes := svgToLottieShapes(svg)
			anyShapes := make([]any, len(shapes))
			for i, s := range shapes {
				anyShapes[i] = s
			}
			lottie.Layers = append(lottie.Layers, LottieLayer{
				Ty: 4, Nm: "set:" + scene.Set,
				IP: offset, OP: offset + totalFrames, St: 0,
				Shapes: anyShapes,
				Ks:     staticTransform(),
			})
		}
	}

	// Background solid (bottom layer)
	bg := scene.Background
	if bg == "" {
		bg = "#e8dcc8"
	}
	bgLayer := LottieLayer{
		Ty: 1, Nm: "background",
		SW: scene.Width, SH: scene.Height, SC: bg,
		IP: offset, OP: offset + totalFrames, St: 0,
		Ks: staticTransform(),
	}
	bgLayer.Ks.P = &LottieAnimatedMulti{A: 0, K: []float64{float64(scene.Width) / 2, float64(scene.Height) / 2, 0}}
	lottie.Layers = append(lottie.Layers, bgLayer)

	return lottie
}

// titleTextLayer builds a Lottie text layer (rendered via browser fonts).
func titleTextLayer(text string, size float64, y float64, scene Scene, offset, totalFrames int) LottieLayer {
	layer := LottieLayer{
		Ty: 5, Nm: "title",
		IP: offset, OP: offset + totalFrames, St: 0,
		Ks: staticTransform(),
	}
	layer.Ks.P = &LottieAnimatedMulti{A: 0, K: []float64{float64(scene.Width) / 2, y, 0}}
	layer.T = map[string]any{
		"d": map[string]any{
			"k": []any{map[string]any{
				"t": 0,
				"s": map[string]any{
					"s":  size,
					"f":  "sans-serif",
					"t":  text,
					"j":  2, // centered
					"tr": 0,
					"lh": size * 1.25,
					"fc": []float64{0.13, 0.13, 0.13},
				},
			}},
		},
		"p": map[string]any{},
		"m": map[string]any{"g": 1, "a": map[string]any{"a": 0, "k": []float64{0, 0}}},
		"a": []any{},
	}
	return layer
}

func elementToLayer(elem Element, scene Scene, style string, charDir string, luaDir string, offset int, totalFrames int) LottieLayer {
	fps := scene.FPS
	layer := LottieLayer{
		Ty: 4, // shape layer
		Nm: elem.ID,
		IP: offset,
		OP: offset + totalFrames,
		St: 0,
	}

	// Elements appear when their first keyframe starts (entrances)
	if len(elem.Keyframes) > 0 && elem.Keyframes[0].Time > 0 && elem.Keyframes[0].Opacity > 0 {
		layer.IP = offset + int(elem.Keyframes[0].Time*float64(fps))
	}

	// Build position keyframes
	posKFs := make([]LottieKeyframe, len(elem.Keyframes))
	for i, kf := range elem.Keyframes {
		frame := float64(offset) + kf.Time*float64(fps)
		posKFs[i] = LottieKeyframe{
			T: frame,
			S: []float64{kf.X, kf.Y, 0},
		}
		if i < len(elem.Keyframes)-1 {
			next := elem.Keyframes[i+1]
			posKFs[i].E = []float64{next.X, next.Y, 0}
			posKFs[i].O = &Bezier{X: []float64{0.42, 0.42, 0.42}, Y: []float64{0, 0, 0}}
			posKFs[i].I = &Bezier{X: []float64{0.58, 0.58, 0.58}, Y: []float64{1, 1, 1}}
		}
	}

	// Check if opacity actually changes
	opacityChanges := false
	for i := 1; i < len(elem.Keyframes); i++ {
		if elem.Keyframes[i].Opacity != elem.Keyframes[0].Opacity {
			opacityChanges = true
			break
		}
	}

	var opacity *LottieAnimatedValue
	if opacityChanges {
		opKFs := make([]LottieKeyframe, len(elem.Keyframes))
		for i, kf := range elem.Keyframes {
			frame := float64(offset) + kf.Time*float64(fps)
			opKFs[i] = LottieKeyframe{
				T: frame,
				S: []float64{kf.Opacity * 100},
			}
			if i < len(elem.Keyframes)-1 {
				next := elem.Keyframes[i+1]
				opKFs[i].E = []float64{next.Opacity * 100}
			}
		}
		opacity = &LottieAnimatedValue{A: 1, K: opKFs}
	} else {
		op := 100.0
		if len(elem.Keyframes) > 0 {
			op = elem.Keyframes[0].Opacity * 100
		}
		opacity = &LottieAnimatedValue{A: 0, K: op}
	}

	scale := elem.Scale * 100
	xScale := scale
	if elem.Flip {
		xScale = -scale
	}

	// Anchor: center of the element's canvas
	cw, ch := elementCanvas(elem)

	layer.Ks = LottieTransform{
		P: &LottieAnimatedMulti{A: 1, K: posKFs},
		O: opacity,
		S: &LottieAnimatedMulti{A: 0, K: []float64{xScale, scale, 100}},
		A: &LottieAnimatedMulti{A: 0, K: []float64{float64(cw) / 2, float64(ch) / 2, 0}},
		R: &LottieAnimatedValue{A: 0, K: 0},
	}

	svg, err := renderElementSVG(elem, charDir, luaDir, style, 0)
	if err != nil {
		fmt.Printf("  Warning: element %s render failed: %v\n", elem.ID, err)
		layer.Shapes = placeholderShape(elem.ID)
		return layer
	}
	shapes := svgToLottieShapes(svg)
	anyShapes := make([]any, len(shapes))
	for i, s := range shapes {
		anyShapes[i] = s
	}
	layer.Shapes = anyShapes
	return layer
}

// elementCanvas returns the drawing canvas size for an element.
func elementCanvas(elem Element) (int, int) {
	if len(elem.Canvas) == 2 {
		return elem.Canvas[0], elem.Canvas[1]
	}
	if elem.Script != "" {
		return 400, 400
	}
	return 200, 400 // character default
}

// renderElementSVG renders a character or prop element to SVG.
// seedOffset varies the wobble for the boil effect in video rendering.
func renderElementSVG(elem Element, charDir, luaDir, style string, seedOffset int64) (string, error) {
	w, h := elementCanvas(elem)
	if elem.Script != "" {
		return renderProp(luaDir, elem.Script, w, h, style, seedOffset, elem.Params)
	}
	if elem.Character != "" && charDir != "" && luaDir != "" {
		ch, err := loadCharacter(filepath.Join(charDir, elem.Character+".json"))
		if err != nil {
			return "", fmt.Errorf("character not found: %s: %w", elem.Character, err)
		}
		pose := elem.Pose
		if pose == "" {
			pose = "standing"
		}
		scriptPath := filepath.Join(luaDir, ch.Script+".fennel")
		if _, err := os.Stat(scriptPath); err != nil {
			scriptPath = filepath.Join(luaDir, ch.Script+".lua")
		}
		return runLuaCharacterStyled(scriptPath, ch, pose, w, h, style, seedOffset, true)
	}
	return "", fmt.Errorf("element %s has no character or script", elem.ID)
}

func placeholderShape(name string) []any {
	return []any{
		map[string]any{
			"ty": "rc",
			"d":  1,
			"s":  map[string]any{"a": 0, "k": []float64{200, 400}},
			"p":  map[string]any{"a": 0, "k": []float64{0, 0}},
			"r":  map[string]any{"a": 0, "k": 0},
			"nm": name,
		},
		map[string]any{
			"ty": "fl",
			"c":  map[string]any{"a": 0, "k": []float64{0.42, 0.56, 0.71, 1}},
			"o":  map[string]any{"a": 0, "k": 100},
			"nm": "fill",
		},
	}
}

func subtitleToLayer(sub Sub, scene Scene, totalFrames int) LottieLayer {
	startFrame := int(math.Round(sub.Time * float64(scene.FPS)))
	endFrame := int(math.Round((sub.Time + sub.Duration) * float64(scene.FPS)))
	if endFrame > totalFrames {
		endFrame = totalFrames
	}

	return LottieLayer{
		Ty: 4, // shape layer (we'll overlay text via the HTML player)
		Nm: "sub_" + fmt.Sprintf("%.0f", sub.Time),
		IP: startFrame,
		OP: endFrame,
		St: 0,
		Ks: LottieTransform{
			O: &LottieAnimatedValue{A: 0, K: 100},
			P: &LottieAnimatedMulti{A: 0, K: []float64{float64(scene.Width) / 2, float64(scene.Height) - 100, 0}},
			S: &LottieAnimatedMulti{A: 0, K: []float64{100, 100, 100}},
			A: &LottieAnimatedMulti{A: 0, K: []float64{0, 0, 0}},
			R: &LottieAnimatedValue{A: 0, K: 0},
		},
	}
}

func generate(sceneFile, outputDir, charDir, luaDir string) error {
	data, err := os.ReadFile(sceneFile)
	if err != nil {
		return fmt.Errorf("reading scene: %w", err)
	}

	var scene Scene
	if err := json.Unmarshal(data, &scene); err != nil {
		return fmt.Errorf("parsing scene: %w", err)
	}

	lottie := sceneToLottie(scene, charDir, luaDir, 0)

	out, err := json.MarshalIndent(lottie, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling lottie: %w", err)
	}

	outFile := filepath.Join(outputDir, scene.ID+".json")
	if err := os.WriteFile(outFile, out, 0644); err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	fmt.Printf("Generated: %s (%d frames @ %d fps)\n", outFile, int(scene.DurationSeconds*float64(scene.FPS)), scene.FPS)
	return nil
}

const previewHTML = `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>Akvarelo - Antaŭvido</title>
<style>
  * { margin: 0; padding: 0; box-sizing: border-box; }
  body { background: #1a1a1a; color: #eee; font-family: sans-serif; }
  header { padding: 0.8rem 1rem; background: #222; border-bottom: 1px solid #444; display: flex; align-items: center; gap: 1.5rem; }
  header h1 { font-size: 1.1rem; }
  header a { color: #8af; font-size: 0.9rem; }
  header select { background: #333; color: #eee; border: 1px solid #555; padding: 0.2rem 0.5rem; border-radius: 3px; }
  .player { position: relative; max-width: 960px; margin: 2rem auto; }
  #lottie-container { background: #e8dcc8; aspect-ratio: 16/9; }
  .controls { padding: 0.5rem; background: #222; display: flex; gap: 1rem; align-items: center; }
  .controls button { padding: 0.3rem 1rem; cursor: pointer; }
  .subtitle-overlay {
    position: absolute; bottom: 60px; left: 0; right: 0;
    text-align: center; font-size: 1.5rem; color: white;
    text-shadow: 2px 2px 4px rgba(0,0,0,0.8);
    pointer-events: none;
  }
  .scene-list { max-width: 960px; margin: 1rem auto; }
  .scene-list a { color: #8af; display: block; padding: 0.3rem 0; }
</style>
</head>
<body>
<header>
  <h1>Akvarelo</h1>
  <select id="project-select" onchange="switchProject(this.value)"></select>
  <a id="link-chars">Karakteroj</a>
  <a id="link-draw">Desegni</a>
  <a id="link-changes">Ŝanĝoj</a>
</header>
<div class="player">
  <div id="lottie-container"></div>
  <div class="subtitle-overlay" id="subtitles"></div>
  <div class="controls">
    <button id="play-btn">Ludi</button>
    <button id="stop-btn">Halti</button>
    <span id="frame-info">0 / 0</span>
  </div>
</div>
<div class="scene-list" id="scene-list"></div>

<script src="https://cdnjs.cloudflare.com/ajax/libs/bodymovin/5.12.2/lottie.min.js"></script>
<script>
let anim = null;
let subtitles = [];

async function loadScene(name) {
  if (anim) anim.destroy();

  const res = await fetch(B+'/output/' + name + '.json');
  const data = await res.json();

  // Load subtitle data from scene
  const sceneRes = await fetch(B+'/scenes/' + name + '.json');
  const sceneData = await sceneRes.json();
  subtitles = sceneData.subtitles || [];

  anim = lottie.loadAnimation({
    container: document.getElementById('lottie-container'),
    renderer: 'svg',
    loop: true,
    autoplay: true,
    animationData: data
  });

  anim.addEventListener('enterFrame', (e) => {
    const frame = Math.floor(e.currentTime);
    const total = Math.floor(e.totalTime);
    document.getElementById('frame-info').textContent = frame + ' / ' + total;

    // Show subtitles
    const timeSec = frame / sceneData.fps;
    const sub = subtitles.find(s => timeSec >= s.time && timeSec < s.time + s.duration);
    document.getElementById('subtitles').textContent = sub ? sub.text : '';
  });
}

document.getElementById('play-btn').onclick = () => anim && anim.play();
document.getElementById('stop-btn').onclick = () => anim && anim.goToAndStop(0);

// Fix nav links with base path
document.getElementById('link-chars').href = B+'/characters';
document.getElementById('link-draw').href = B+'/draw';
document.getElementById('link-changes').href = B+'/changes';

// Project switcher
function switchProject(name) {
  fetch(B+'/api/switch-project?name=' + encodeURIComponent(name))
    .then(r => r.json())
    .then(() => location.reload());
}
fetch(B+'/api/projects').then(r => r.json()).then(projects => {
  fetch(B+'/api/current-project').then(r => r.json()).then(cur => {
    const sel = document.getElementById('project-select');
    (projects || []).forEach(p => {
      const opt = document.createElement('option');
      opt.value = p; opt.textContent = p;
      if (p === cur.name) opt.selected = true;
      sel.appendChild(opt);
    });
  });
});

// Load scene list
fetch(B+'/api/scenes').then(r => r.json()).then(scenes => {
  const list = document.getElementById('scene-list');
  scenes.forEach(s => {
    const a = document.createElement('a');
    a.href = '#';
    a.textContent = s;
    a.onclick = (e) => { e.preventDefault(); loadScene(s); };
    list.appendChild(a);
  });
  if (scenes.length > 0) loadScene(scenes[0]);
});
</script>
</body>
</html>`

var currentProject string
var currentProjectName string

func serve(dir string, port int) {
	baseDir, _ := os.Getwd()
	currentProject = dir
	currentProjectName = filepath.Base(dir)
	if currentProjectName == filepath.Base(baseDir) {
		currentProjectName = "(root)"
	}

	// Initialize passkey authentication
	if err := initAuth(baseDir, port); err != nil {
		log.Fatalf("auth init: %v", err)
	}

	// Find lua dir (always at base level)
	luaDir := filepath.Join(baseDir, "lua")

	// List available projects
	projectsDir := filepath.Join(baseDir, "projects")
	http.HandleFunc("/api/projects", func(w http.ResponseWriter, r *http.Request) {
		entries, _ := os.ReadDir(projectsDir)
		var names []string
		for _, e := range entries {
			if e.IsDir() {
				names = append(names, e.Name())
			}
		}
		// Add "root" for legacy mode
		names = append([]string{"(root)"}, names...)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(names)
	})

	// Switch project endpoint — redirects to the new project's server
	http.HandleFunc("/api/switch-project", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		if name == "" {
			http.Error(w, "name required", 400)
			return
		}
		newDir := dir
		if name == "(root)" {
			newDir = baseDir
		} else {
			// A bare directory name under projects/ only: "../x" or
			// "a/b" would point the file servers anywhere on disk.
			if name != filepath.Base(name) || name == "." || name == ".." {
				http.Error(w, "bad project name", 400)
				return
			}
			newDir = filepath.Join(projectsDir, name)
			if fi, err := os.Stat(newDir); err != nil || !fi.IsDir() {
				http.Error(w, "no such project", 404)
				return
			}
		}
		// Update the serving directory
		currentProject = newDir
		currentProjectName = name
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "project": name})
	})

	// Dynamic file serving — uses currentProject so it switches live
	http.HandleFunc("/output/", func(w http.ResponseWriter, r *http.Request) {
		http.StripPrefix("/output/", http.FileServer(http.Dir(filepath.Join(currentProject, "output")))).ServeHTTP(w, r)
	})
	http.HandleFunc("/scenes/", func(w http.ResponseWriter, r *http.Request) {
		http.StripPrefix("/scenes/", http.FileServer(http.Dir(filepath.Join(currentProject, "scenes")))).ServeHTTP(w, r)
	})
	http.HandleFunc("/assets/", func(w http.ResponseWriter, r *http.Request) {
		// Try project assets first, fall back to base assets
		projectAssets := filepath.Join(currentProject, "assets")
		baseAssets := filepath.Join(baseDir, "assets")
		path := strings.TrimPrefix(r.URL.Path, "/assets/")
		if _, err := os.Stat(filepath.Join(projectAssets, path)); err == nil {
			http.StripPrefix("/assets/", http.FileServer(http.Dir(projectAssets))).ServeHTTP(w, r)
		} else {
			http.StripPrefix("/assets/", http.FileServer(http.Dir(baseAssets))).ServeHTTP(w, r)
		}
	})
	http.HandleFunc("/screenplay/", func(w http.ResponseWriter, r *http.Request) {
		http.StripPrefix("/screenplay/", http.FileServer(http.Dir(filepath.Join(currentProject, "screenplay")))).ServeHTTP(w, r)
	})

	// Current project API
	http.HandleFunc("/api/current-project", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"name":"%s"}`, currentProjectName)
	})

	// Scene list API
	http.HandleFunc("/api/scenes", func(w http.ResponseWriter, r *http.Request) {
		entries, _ := os.ReadDir(filepath.Join(currentProject, "output"))
		var names []string
		for _, e := range entries {
			name := e.Name()
			if filepath.Ext(name) == ".json" {
				names = append(names, name[:len(name)-5])
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(names)
	})

	// Screenplay list API
	http.HandleFunc("/api/screenplays", func(w http.ResponseWriter, r *http.Request) {
		entries, _ := os.ReadDir(filepath.Join(currentProject, "screenplay"))
		var names []string
		for _, e := range entries {
			if filepath.Ext(e.Name()) == ".fountain" {
				names = append(names, e.Name())
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(names)
	})

	// Character gallery
	http.HandleFunc("/characters", func(w http.ResponseWriter, r *http.Request) {
		chars, err := loadAllCharacters(filepath.Join(currentProject, "characters"))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, galleryHTML(chars, luaDir))
	})

	// Changes/watch UI
	registerChangesHandler(dir)

	// Drawing tool — uses base dir (shared)
	registerDrawHandlers(baseDir)

	// Preview page — inject base path for fetch URLs
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		bp := os.Getenv("AKVARELO_BASE_PATH")
		fmt.Fprintf(w, `<script>var B=%q;</script>`, bp)
		fmt.Fprint(w, previewHTML)
	})

	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("Preview server: http://localhost%s\n", addr)
	log.Fatal(http.ListenAndServe(addr, authMiddleware(http.DefaultServeMux)))
}

// Resolve project directory: --project=name or default (root)
func resolveProject(baseDir string) (projectDir string, luaDir string) {
	luaDir = filepath.Join(baseDir, "lua") // shared across projects

	// Check for --project flag
	for i, arg := range os.Args {
		if strings.HasPrefix(arg, "--project=") {
			name := strings.TrimPrefix(arg, "--project=")
			// Remove this arg so it doesn't interfere with subcommands
			os.Args = append(os.Args[:i], os.Args[i+1:]...)
			projectDir = filepath.Join(baseDir, "projects", name)
			fmt.Printf("Project: %s\n", name)
			// Ensure output dir exists
			os.MkdirAll(filepath.Join(projectDir, "output"), 0755)
			return
		}
	}

	// Default: use root dir (legacy mode)
	return baseDir, luaDir
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage:")
		fmt.Println("  akvarelo [--project=NAME] generate <scene.json>")
		fmt.Println("  akvarelo [--project=NAME] fountain <file.fountain>")
		fmt.Println("  akvarelo [--project=NAME] episode <name>     # all scenes -> one Lottie + SRT")
		fmt.Println("  akvarelo [--project=NAME] video <name> [--fps=N] [--subtekstoj]  # all scenes -> MP4")
		fmt.Println("  akvarelo [--project=NAME] comic <name|scene.json|file.lua> [--per-page=N] [--style=NAME] [--balloon-fill=C] [--caption-fill=C] [--stroke=C] [--stroke-width=N] [--radius=N] [--tail-width=N] [--font-size=N]  # scenes -> paged comic PDF + HTML")
		fmt.Println("     --style=NAME picks a style package (lua/styles/<name>.lua, or <project>/styles/); classic, soft and wiggly (the wobbly film look) are built in; --flags override one field of the package")
		fmt.Println("     a .lua file is a comic-elements DSL script (lua/comic.lua): panels, balloons, captions, SFX, titles")
		fmt.Println("  akvarelo inquire <comic.lua|scene.json> [out.dj] [--slides]  # -> InQuire .dj (then pptx/pdf/docx via inquire)")
		fmt.Println("  akvarelo from-inquire <file.dj> [out.lua] [--scene] [--style=NAME]  # InQuire slides/doc -> comic DSL or scene JSON")
		fmt.Println("  akvarelo looks [--preview out.png]           # list or render built-in visual looks")
		fmt.Println("  akvarelo check <file.lua> [--style=NAME] [--contact-sheet out.html]  # invariant check: overflow, overlap, empty art, contrast (exit 1 on errors)")
		fmt.Println("  akvarelo sign <file.sgn> [out.mp4] [--lexicon=lexicon.json] [--sheet=out.svg] [--check]  # elevated gloss -> schematic signed video (placeholder lexicon unless supplied)")
		fmt.Println("  akvarelo trace <in.png|jpg|gif> [out.svg] [--threshold=N|auto] [--invert] [--turdsize=N] [--alphamax=F] [--tolerance=F] [--scale=F] [--fill=C] [--colors=N] [--lua]  # bitmap -> vector paths (potrace equivalent; trace --help)")
		fmt.Println("  akvarelo render <script|sets/X|props/X> [out.svg|out.png] [WxH] [style]")
		fmt.Println("  akvarelo [--project=NAME] frame <scene.json> <seconds> [out.png]")
		fmt.Println("  akvarelo [--project=NAME] voices <name> [--fit]")
		fmt.Println("     (episode/video synthesize speech and time to it automatically;")
		fmt.Println("      pass --no-voices to render silent on authored timings,")
		fmt.Println("      --engine=espeak|command to pick the speech backend)")
		fmt.Println("  akvarelo [--project=NAME] pose <characterID> <pose> [out.png]")
		fmt.Println("  akvarelo [--project=NAME] serve [port]")
		fmt.Println("  akvarelo [--project=NAME] all [port]")
		fmt.Println("  akvarelo [--project=NAME] watch")
		fmt.Println("")
		fmt.Println("Projects: test, production (in projects/ dir)")
		fmt.Println("Without --project, uses root directory (legacy).")
		os.Exit(1)
	}

	baseDir, _ := os.Getwd()
	projectDir, luaDir := resolveProject(baseDir)
	charDir := filepath.Join(projectDir, "characters")
	scenesDir := filepath.Join(projectDir, "scenes")

	// --out=NAME renders into an alternate output dir (e.g. eldono2)
	// so existing deliverables are never overwritten.
	outName := "output"
	for i, arg := range os.Args {
		if strings.HasPrefix(arg, "--out=") {
			outName = strings.TrimPrefix(arg, "--out=")
			os.Args = append(os.Args[:i], os.Args[i+1:]...)
			break
		}
	}
	// --engine=NAME overrides the speech backend in voices.json, so the same
	// episode can be run through espeak and a neural engine back to back.
	for i, arg := range os.Args {
		if strings.HasPrefix(arg, "--engine=") {
			engineOverride = strings.TrimPrefix(arg, "--engine=")
			os.Args = append(os.Args[:i], os.Args[i+1:]...)
			break
		}
	}

	outputDir := filepath.Join(projectDir, outName)
	os.MkdirAll(outputDir, 0755)

	switch os.Args[1] {
	case "sign":
		if err := runSign(os.Args[2:]); err != nil {
			log.Fatal(err)
		}

	case "signread":
		if err := runSignRead(os.Args[2:]); err != nil {
			log.Fatal(err)
		}

	case "watch":
		watchProject(projectDir, luaDir, 5*time.Second)

	case "generate":
		if len(os.Args) < 3 {
			log.Fatal("Usage: akvarelo generate <scene.json>")
		}
		if err := generate(os.Args[2], outputDir, charDir, luaDir); err != nil {
			log.Fatal(err)
		}

	case "fountain":
		if len(os.Args) < 3 {
			log.Fatal("Usage: akvarelo fountain <file.fountain>")
		}
		if err := processFountain(os.Args[2], scenesDir, charDir); err != nil {
			log.Fatal(err)
		}

	case "episode":
		name := "epizodo"
		skipVoices := false
		for _, arg := range os.Args[2:] {
			if isNoVoicesFlag(arg) {
				skipVoices = true
			} else {
				rejectUnknownFlag(arg)
				name = arg
			}
		}
		if err := assembleEpisode(name, scenesDir, outputDir, charDir, luaDir, skipVoices); err != nil {
			log.Fatal(err)
		}

	case "video":
		name := "epizodo"
		skipVoices := false
		for _, arg := range os.Args[2:] {
			switch {
			case arg == "--subtekstoj":
				burnSubs = true
			case strings.HasPrefix(arg, "--fps="):
				fmt.Sscanf(strings.TrimPrefix(arg, "--fps="), "%d", &fpsOverride)
			case isNoVoicesFlag(arg):
				skipVoices = true
			default:
				rejectUnknownFlag(arg)
				name = arg
			}
		}
		if err := renderVideo(name, scenesDir, outputDir, charDir, luaDir, skipVoices); err != nil {
			log.Fatal(err)
		}

	case "comic":
		name := "epizodo"
		perPage := comicPerPage
		styleName := "classic"
		styleExplicit := false
		// Overrides are collected first and applied after the style
		// package loads, so --style=soft --radius=20 means what it
		// says whatever order the flags come in.
		var overrides []func(*comicStyle)
		for _, arg := range os.Args[2:] {
			switch {
			case strings.HasPrefix(arg, "--per-page="):
				fmt.Sscanf(strings.TrimPrefix(arg, "--per-page="), "%d", &perPage)
			case strings.HasPrefix(arg, "--style="):
				styleName = strings.TrimPrefix(arg, "--style=")
				styleExplicit = true
			case strings.HasPrefix(arg, "--balloon-fill="):
				v := strings.TrimPrefix(arg, "--balloon-fill=")
				overrides = append(overrides, func(st *comicStyle) { st.Fill = v })
			case strings.HasPrefix(arg, "--caption-fill="):
				v := strings.TrimPrefix(arg, "--caption-fill=")
				overrides = append(overrides, func(st *comicStyle) { st.CaptionFill = v })
			case strings.HasPrefix(arg, "--stroke="):
				v := strings.TrimPrefix(arg, "--stroke=")
				overrides = append(overrides, func(st *comicStyle) { st.Stroke = v })
			case strings.HasPrefix(arg, "--stroke-width="):
				var v float64
				fmt.Sscanf(strings.TrimPrefix(arg, "--stroke-width="), "%g", &v)
				overrides = append(overrides, func(st *comicStyle) { st.StrokeWidth = v })
			case strings.HasPrefix(arg, "--radius="):
				var v float64
				fmt.Sscanf(strings.TrimPrefix(arg, "--radius="), "%g", &v)
				overrides = append(overrides, func(st *comicStyle) { st.Radius = v })
			case strings.HasPrefix(arg, "--tail-width="):
				// The flag is the tail's full width; the style
				// keeps half of it (see comicStyle.TailHalf).
				var v float64
				fmt.Sscanf(strings.TrimPrefix(arg, "--tail-width="), "%g", &v)
				overrides = append(overrides, func(st *comicStyle) { st.TailHalf = v / 2 })
			case strings.HasPrefix(arg, "--font-size="):
				var v float64
				fmt.Sscanf(strings.TrimPrefix(arg, "--font-size="), "%g", &v)
				overrides = append(overrides, func(st *comicStyle) { st.FontSize = v })
			default:
				rejectUnknownFlag(arg)
				name = arg
			}
		}
		if strings.HasSuffix(name, ".lua") {
			// A comic-elements DSL script (lua/comic.lua): load it
			// first, so its own style can be the package — unless
			// the command line named one explicitly, which wins.
			// A path under the project resolves against it, as the
			// scene names do; an absolute (or cwd-relative) path
			// is used as given.
			luaPath := name
			if _, err := os.Stat(luaPath); err != nil {
				luaPath = filepath.Join(projectDir, name)
			}
			dsl, err := loadComicDSL(luaPath, luaDir)
			if err != nil {
				log.Fatal(err)
			}
			if !styleExplicit && dsl.Style != "" {
				styleName = dsl.Style
			}
			st, err := comicStyleFor(styleName, comicStyleDirs(projectDir, luaDir)...)
			if err != nil {
				log.Fatal(err)
			}
			for _, apply := range overrides {
				apply(&st)
			}
			if err := renderComicDSL(dsl, outputDir, perPage, st); err != nil {
				log.Fatal(err)
			}
			return
		}
		st, err := comicStyleFor(styleName, comicStyleDirs(projectDir, luaDir)...)
		if err != nil {
			log.Fatal(err)
		}
		for _, apply := range overrides {
			apply(&st)
		}
		if err := renderComic(name, scenesDir, outputDir, charDir, luaDir, perPage, st); err != nil {
			log.Fatal(err)
		}

	case "inquire":
		if err := runInquireExport(os.Args[2:], luaDir); err != nil {
			log.Fatal(err)
		}

	case "from-inquire":
		if err := runFromInquire(os.Args[2:]); err != nil {
			log.Fatal(err)
		}

	case "check":
		os.Exit(runCheckCLI(os.Args[2:], projectDir, luaDir))

	case "trace":
		if err := runTrace(os.Args[2:]); err != nil {
			log.Fatal(err)
		}

	case "looks":
		preview := ""
		for i := 2; i < len(os.Args); i++ {
			if os.Args[i] == "--preview" && i+1 < len(os.Args) {
				preview = os.Args[i+1]
				i++
			} else if strings.HasPrefix(os.Args[i], "--preview=") {
				preview = strings.TrimPrefix(os.Args[i], "--preview=")
			}
		}
		if preview != "" {
			if err := renderLooksContactSheet(preview); err != nil {
				log.Fatal(err)
			}
		} else {
			printLooks()
		}

	case "remux":
		name := "epizodo"
		for _, arg := range os.Args[2:] {
			rejectUnknownFlag(arg)
			name = arg
		}
		if err := remuxEpisode(name, outputDir, filepath.Dir(scenesDir)); err != nil {
			log.Fatal(err)
		}

	case "voices":
		name := "epizodo"
		fit := false
		for _, arg := range os.Args[2:] {
			if arg == "--fit" {
				fit = true
			} else {
				rejectUnknownFlag(arg)
				name = arg
			}
		}
		if err := synthesizeEpisode(name, projectDir, scenesDir, outputDir, fit); err != nil {
			log.Fatal(err)
		}

	case "render":
		if err := renderCLI(os.Args[2:], luaDir); err != nil {
			log.Fatal(err)
		}

	case "pose":
		// akvarelo pose <characterID> <pose> [out.png] — fast model iteration
		if len(os.Args) < 4 {
			log.Fatal("Usage: akvarelo [--project=NAME] pose <characterID> <pose> [out.png]")
		}
		ch, err := loadCharacter(filepath.Join(charDir, os.Args[2]+".json"))
		if err != nil {
			log.Fatal(err)
		}
		scriptPath := filepath.Join(luaDir, ch.Script+".fennel")
		if _, err := os.Stat(scriptPath); err != nil {
			scriptPath = filepath.Join(luaDir, ch.Script+".lua")
		}
		svg, err := runLuaCharacterStyled(scriptPath, ch, os.Args[3], 200, 400, "sketch", 0, false)
		if err != nil {
			log.Fatal(err)
		}
		out := "pose.png"
		if len(os.Args) > 4 {
			out = os.Args[4]
		}
		svgPath := strings.TrimSuffix(out, ".png") + ".svg"
		os.WriteFile(svgPath, []byte(svg), 0644)
		if err := rasterize(svgPath, out, 400, 800); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("Pose: %s (%s/%s)\n", out, os.Args[2], os.Args[3])

	case "frame":
		// akvarelo frame <scene.json> <seconds> [out.png]
		if len(os.Args) < 4 {
			log.Fatal("Usage: akvarelo frame <scene.json> <seconds> [out.png]")
		}
		var t float64
		fmt.Sscanf(os.Args[3], "%g", &t)
		out := "frame.png"
		if len(os.Args) > 4 {
			out = os.Args[4]
		}
		if err := renderSingleFrame(os.Args[2], t, out, charDir, luaDir); err != nil {
			log.Fatal(err)
		}

	case "serve":
		port := 8080
		if len(os.Args) > 2 {
			fmt.Sscanf(os.Args[2], "%d", &port)
		}
		serve(projectDir, port)

	case "all":
		entries, err := os.ReadDir(scenesDir)
		if err != nil {
			log.Fatal(err)
		}
		for _, e := range entries {
			if filepath.Ext(e.Name()) == ".json" {
				if err := generate(filepath.Join(scenesDir, e.Name()), outputDir, charDir, luaDir); err != nil {
					log.Fatalf("Error generating %s: %v", e.Name(), err)
				}
			}
		}
		port := 8080
		if len(os.Args) > 2 {
			fmt.Sscanf(os.Args[2], "%d", &port)
		}
		serve(projectDir, port)

	default:
		log.Fatalf("Unknown command: %s", os.Args[1])
	}
}
