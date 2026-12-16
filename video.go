package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Video rendering: compose SVG frames directly from the same render
// trees the Lottie export uses, rasterize with rsvg-convert, assemble
// with ffmpeg. The wobble is re-seeded on a cycle (the "boil" effect)
// so the drawing shimmers like hand-drawn animation.

const (
	renderFPS    = 12 // drawn frames per second ("on twos" at 24fps)
	boilVariants = 3  // distinct wobble seeds cycled for the boil
	boilEvery    = 2  // rendered frames between wobble changes
)

// Title/subtitle lettering: Patrick Hand (repo-local, assets/fonts/,
// full Esperanto coverage) — found via XDG_DATA_HOME in rasterize().
const subFont = `font-family="Patrick Hand, DejaVu Sans, sans-serif"`
const titleFont = `font-family="Patrick Hand, DejaVu Serif, serif"`

type frameAssets struct {
	setVariants  []string            // set inner SVG per boil variant
	elemVariants map[string][]string // element ID → inner SVG per variant
	// Walk cycle: for horizontally-moving characters, two leg phases
	// (each with boil variants). Picked by velocity in composeFrame.
	walkVariants map[string][2][]string
}

// elementMovesX reports whether an element's keyframes travel
// horizontally enough to warrant a walk cycle.
func elementMovesX(elem Element) bool {
	kfs := elem.Keyframes
	for i := 1; i < len(kfs); i++ {
		if math.Abs(kfs[i].X-kfs[i-1].X) > 60 {
			return true
		}
	}
	return false
}

func prerenderScene(scene Scene, charDir, luaDir string) (*frameAssets, error) {
	style := scene.Style
	if style == "" {
		style = "sketch"
	}
	fa := &frameAssets{elemVariants: map[string][]string{}, walkVariants: map[string][2][]string{}}

	if scene.Set != "" {
		for v := 0; v < boilVariants; v++ {
			svg, err := renderSet(luaDir, scene.Set, scene.Width, scene.Height, style, int64(v), scene.SetParams)
			if err != nil {
				return nil, fmt.Errorf("set %s: %w", scene.Set, err)
			}
			fa.setVariants = append(fa.setVariants, svgInner(svg))
		}
	}

	for _, elem := range scene.Elements {
		// Native diagram elements are drawn per frame in scene coordinates
		// (explain.go); there is nothing to pre-render and no Lua to run.
		if elem.IsNative() {
			continue
		}
		for v := 0; v < boilVariants; v++ {
			svg, err := renderElementSVG(elem, charDir, luaDir, style, int64(v))
			if err != nil {
				return nil, fmt.Errorf("element %s: %w", elem.ID, err)
			}
			fa.elemVariants[elem.ID] = append(fa.elemVariants[elem.ID], stripText(svgInner(svg)))
		}

		// Walk cycle for moving characters: humans get two leg phases,
		// a dog (character script "dog") gets its running pose (single
		// phase, both slots).
		if elem.Character != "" && elementMovesX(elem) &&
			!strings.Contains(elem.Pose, "sit") && !strings.Contains(elem.Pose, "lying") {
			phasePoses := [2]string{elem.Pose + "-walk1", elem.Pose + "-walk2"}
			if ch, err := loadCharacter(filepath.Join(charDir, elem.Character+".json")); err == nil && ch.Script == "dog" {
				phasePoses = [2]string{"running", "running"}
			}
			var wv [2][]string
			ok := true
			for p := 0; p < 2; p++ {
				for v := 0; v < boilVariants; v++ {
					we := elem
					we.Pose = phasePoses[p]
					svg, err := renderElementSVG(we, charDir, luaDir, style, int64(v))
					if err != nil {
						ok = false
						break
					}
					wv[p] = append(wv[p], stripText(svgInner(svg)))
				}
			}
			if ok {
				fa.walkVariants[elem.ID] = wv
			}
		}
	}
	return fa, nil
}

// elemState is an element's animated state at one moment.
type elemState struct {
	X, Y    float64
	Opacity float64
	Scale   float64 // multiplies Element.Scale
	Rotate  float64 // degrees
	Reveal  float64 // 0..1 wipe-in; 1 = fully drawn
	Visible bool
}

// elementAtFull interpolates every animated channel at time t.
//
// Easing is per-keyframe and named on the keyframe the segment starts from,
// defaulting to the smoothstep this always used. Scale and reveal are
// pointers on the keyframe, so a keyframe that does not mention them inherits
// rather than snapping them to zero -- otherwise adding a position keyframe
// to an existing scene would silently shrink the element away.
func elementAtFull(elem Element, t float64) elemState {
	kfs := elem.Keyframes
	if len(kfs) == 0 {
		return elemState{}
	}
	if t < kfs[0].Time {
		return elemState{} // not entered yet
	}
	val := func(p *float64, def float64) float64 {
		if p == nil {
			return def
		}
		return *p
	}
	state := func(k Keyframe) elemState {
		return elemState{
			X: k.X, Y: k.Y, Opacity: k.Opacity,
			Scale: val(k.Scale, 1), Rotate: k.Rotate, Reveal: val(k.Reveal, 1),
			Visible: k.Opacity > 0,
		}
	}

	last := kfs[len(kfs)-1]
	if t >= last.Time {
		return state(last)
	}
	for i := 0; i < len(kfs)-1; i++ {
		a, b := kfs[i], kfs[i+1]
		if t < a.Time || t >= b.Time {
			continue
		}
		f := 0.0
		if span := b.Time - a.Time; span > 0 {
			f = (t - a.Time) / span
		}
		f = easeAt(a.Ease, f)
		sa, sb := state(a), state(b)
		mix := func(p, q float64) float64 { return p + (q-p)*f }
		out := elemState{
			X:       mix(sa.X, sb.X),
			Y:       mix(sa.Y, sb.Y),
			Opacity: mix(sa.Opacity, sb.Opacity),
			Scale:   mix(sa.Scale, sb.Scale),
			Rotate:  mix(sa.Rotate, sb.Rotate),
			Reveal:  mix(sa.Reveal, sb.Reveal),
		}
		out.Visible = out.Opacity > 0.01
		return out
	}
	return state(last)
}

// elementAt is the original position/opacity view, kept because the walk
// cycle and the rest of the film only ever asked for those.
func elementAt(elem Element, t float64) (x, y, opacity float64, visible bool) {
	st := elementAtFull(elem, t)
	return st.X, st.Y, st.Opacity, st.Visible
}

// activeSub returns the subtitle covering time t, if any.
func activeSub(scene Scene, t float64) *Sub {
	for i := range scene.Subtitles {
		s := &scene.Subtitles[i]
		if t >= s.Time && t < s.Time+s.Duration {
			return s
		}
	}
	return nil
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// wrapText greedily wraps to maxChars per line.
func wrapText(s string, maxChars int) []string {
	words := strings.Fields(s)
	var lines []string
	cur := ""
	for _, w := range words {
		if cur == "" {
			cur = w
		} else if len(cur)+1+len(w) <= maxChars {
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

// burnSubs controls whether subtitles are drawn into the frames.
// Default false: dialogue lives in the .srt so the video can be dubbed.
var burnSubs = false

// fpsOverride is set by --fps=N on `akvarelo video` to force a specific render FPS.
var fpsOverride = 0

// renderElementNode emits the SVG for one element (native shape/text/image or
// Lua character/prop) inside composeFrame.
func renderElementNode(sb *strings.Builder, elem Element, scene Scene, fa *frameAssets, ds drawStyle, camZoom, t float64, variant int, sub *Sub, projectDir string) {
	st := elementAtFull(elem, t)
	if !st.Visible {
		return
	}
	x, y, op := st.X, st.Y, st.Opacity
	if elem.Opacity > 0 && elem.Opacity < 1 {
		op *= elem.Opacity
	}
	if op <= 0.01 {
		return
	}

	if elem.IsNative() {
		var body string
		var bx, by, bw, bh float64
		useClip := true
		switch {
		case elem.Image != "":
			body = renderImageSVG(elem, scene, projectDir)
			bx, by, bw, bh = imageBounds(elem, scene)
		case elem.Shape != "":
			body = renderShapeSVGReveal(elem, ds, camZoom, int64(variant), st.Reveal)
			bx, by, bw, bh = shapeBounds(elem)
			if shapeUsesOwnReveal(elem.Shape) {
				useClip = false
			}
		default:
			body = renderTextSVGReveal(elem, ds, camZoom, st.Reveal)
			bx, by, bw, bh = textBounds(elem)
			if elem.Typewriter {
				useClip = false
			}
		}
		if body == "" {
			return
		}
		clipAttr := ""
		if useClip {
			clipID := fmt.Sprintf("rv%s%d", sanitiseID(elem.ID), variant)
			clipDef, ca := revealClip(clipID, st.Reveal, bx, by, bw, bh, elem.Anchor)
			if clipDef != "" {
				sb.WriteString(clipDef)
			}
			clipAttr = ca
		}
		opAttr := ""
		if op < 0.999 {
			opAttr = fmt.Sprintf(` opacity="%.3f"`, op)
		}
		filterAttr := ""
		if elem.Glow {
			filterAttr = ` filter="url(#akvareloGlow)"`
		} else if elem.Shadow {
			filterAttr = ` filter="url(#akvareloShadow)"`
		}
		scaleAttr := ""
		if st.Scale != 1 || st.Rotate != 0 {
			ax, ay := bx+bw/2, by+bh/2
			scaleAttr = fmt.Sprintf(` transform="translate(%.1f,%.1f) rotate(%.2f) scale(%.4f) translate(%.1f,%.1f)"`,
				ax, ay, st.Rotate, st.Scale, -ax, -ay)
		}
		fmt.Fprintf(sb, `<g transform="translate(%.2f,%.2f)"%s%s%s>`, x, y, opAttr, clipAttr, filterAttr)
		if scaleAttr != "" {
			fmt.Fprintf(sb, `<g%s>`, scaleAttr)
		}
		sb.WriteString(body)
		if scaleAttr != "" {
			sb.WriteString(`</g>`)
		}
		sb.WriteString(`</g>`)
		return
	}

	variants := fa.elemVariants[elem.ID]
	if len(variants) == 0 {
		return
	}
	// Walk cycle: if this element is moving horizontally right now,
	// swap in the alternating leg-phase renders (~4 steps/sec).
	if wv, hasWalk := fa.walkVariants[elem.ID]; hasWalk {
		xPrev, _, _, wasVisible := elementAt(elem, t-0.15)
		if wasVisible && math.Abs(x-xPrev)/0.15 > 40 {
			phase := int(t*4) % 2
			if len(wv[phase]) > 0 {
				variants = wv[phase]
			}
		}
	}
	cw, ch := elementCanvas(elem)
	s := elem.Scale
	if s == 0 {
		s = 1
	}
	s *= st.Scale
	sx := s
	if elem.Flip {
		sx = -s
	}
	// Speaking bob: the character whose line is on screen sways gently
	if sub != nil && sub.Speaker == elem.ID {
		y += math.Sin(t*2*math.Pi*2.0) * 5
	}
	opAttr := ""
	if op < 0.999 {
		opAttr = fmt.Sprintf(` opacity="%.3f"`, op)
	}
	filterAttr := ""
	if elem.Glow {
		filterAttr = ` filter="url(#akvareloGlow)"`
	} else if elem.Shadow {
		filterAttr = ` filter="url(#akvareloShadow)"`
	}
	rotAttr := ""
	if st.Rotate != 0 {
		rotAttr = fmt.Sprintf(` rotate(%.2f)`, st.Rotate)
	}
	fmt.Fprintf(sb, `<g transform="translate(%.1f,%.1f)%s scale(%.3f,%.3f) translate(%.1f,%.1f)"%s%s>`,
		x, y, rotAttr, sx, s, -float64(cw)/2, -float64(ch)/2, opAttr, filterAttr)
	sb.WriteString(variants[variant%len(variants)])
	sb.WriteString(`</g>`)
}

// composeFrame builds the full SVG for one video frame.
func composeFrame(scene Scene, fa *frameAssets, t float64, variant int) string {
	return composeFrameInProject(scene, fa, t, variant, "")
}

// composeFrameInProject builds the full SVG for one video frame, resolving
// relative [[image:]] and [[board:]] assets against projectDir.
func composeFrameInProject(scene Scene, fa *frameAssets, t float64, variant int, projectDir string) string {
	w, h := scene.Width, scene.Height
	bg := scene.Background
	if bg == "" {
		bg = "#e8dcc8"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d">`, w, h)
	sb.WriteString(renderSceneDefs(scene))
	sb.WriteString(renderSceneSurface(scene, "s"))

	// Drawing style for this scene's native elements.
	ds := styleOf(scene)

	// Camera pan/zoom: wraps stage elements while fixed HUD, title cards,
	// post-FX, subtitles, and fades stay pinned to screen space.
	camOpen, camZoom := cameraTransform(scene, t)
	if camOpen != "" {
		sb.WriteString(camOpen)
	}

	panning := len(scene.Pan) == 2 && camOpen == ""
	if panning {
		f := t / scene.DurationSeconds
		f = f * f * (3 - 2*f)
		tx := scene.Pan[0] + (scene.Pan[1]-scene.Pan[0])*f
		maxOff := math.Max(math.Abs(scene.Pan[0]), math.Abs(scene.Pan[1]))
		zoom := 1.0 + 2.2*maxOff/float64(w)
		fmt.Fprintf(&sb, `<g transform="translate(%.1f,%.1f) scale(%.4f) translate(%.1f,%.1f)">`,
			float64(w)/2+tx, float64(h), zoom, -float64(w)/2, -float64(h))
	}

	// Set background
	if len(fa.setVariants) > 0 {
		sb.WriteString(fa.setVariants[variant%len(fa.setVariants)])
	}

	sub := activeSub(scene, t)

	// Stage elements:
	// 1. Background image plates / Accolade [[board:]] frames (forward painter's order, Z<=0)
	// 2. Legacy Lua characters & props (reverse order so existing production scenes stay 100% unchanged)
	// 3. Native shapes, text & foreground images (forward painter's order, stable-sorted by Z)
	var bgImages, fgNative, hudFixed []Element
	for _, el := range scene.Elements {
		if el.Fixed {
			hudFixed = append(hudFixed, el)
			continue
		}
		if el.IsNative() {
			if el.Image != "" && el.Z <= 0 {
				bgImages = append(bgImages, el)
			} else {
				fgNative = append(fgNative, el)
			}
		}
	}
	sort.SliceStable(bgImages, func(i, j int) bool { return bgImages[i].Z < bgImages[j].Z })
	sort.SliceStable(fgNative, func(i, j int) bool { return fgNative[i].Z < fgNative[j].Z })
	sort.SliceStable(hudFixed, func(i, j int) bool { return hudFixed[i].Z < hudFixed[j].Z })

	for _, el := range bgImages {
		renderElementNode(&sb, el, scene, fa, ds, camZoom, t, variant, sub, projectDir)
	}
	for i := len(scene.Elements) - 1; i >= 0; i-- {
		el := scene.Elements[i]
		if el.Fixed || el.IsNative() {
			continue
		}
		renderElementNode(&sb, el, scene, fa, ds, camZoom, t, variant, sub, projectDir)
	}
	for _, el := range fgNative {
		renderElementNode(&sb, el, scene, fa, ds, camZoom, t, variant, sub, projectDir)
	}

	if panning {
		sb.WriteString(`</g>`)
	}
	if camOpen != "" {
		sb.WriteString(`</g>`)
	}

	// Screen-pinned HUD layer (fixed elements): immune to camera zoom/pan,
	// drawn in forward painter's order (container first, labels on top).
	for _, el := range hudFixed {
		renderElementNode(&sb, el, scene, fa, ds, 1, t, variant, sub, projectDir)
	}

	// Post-FX: radial vignette and optional cinema letterbox bars.
	sb.WriteString(renderScenePostFX(scene, "s"))

	// Title card: hand-lettered lines that tilt and settle with the boil
	if scene.TitleCard != "" {
		lines := wrapText(scene.TitleCard, 28)
		size := 92.0
		lh := size * 1.25
		startY := float64(h)*0.46 - lh*float64(len(lines)-1)/2
		for i, line := range lines {
			rot, dy := letterJitter(line, variant, i)
			y := startY + lh*float64(i) + dy
			fmt.Fprintf(&sb, `<text x="%d" y="%.0f" text-anchor="middle" font-size="%.0f" %s fill="#222" stroke="none" transform="rotate(%.2f %d %.0f)">%s</text>`,
				w/2, y, size, titleFont, rot, w/2, y, xmlEscape(line))
		}
		if scene.TitleSub != "" {
			rot, dy := letterJitter(scene.TitleSub, variant, 7)
			y := startY + lh*float64(len(lines)) + 26 + dy
			fmt.Fprintf(&sb, `<text x="%d" y="%.0f" text-anchor="middle" font-size="52" %s fill="#50412e" stroke="none" transform="rotate(%.2f %d %.0f)">%s</text>`,
				w/2, y, titleFont, rot, w/2, y, xmlEscape(scene.TitleSub))
		}
	}

	// Subtitle (only when explicitly burning them in; normally the .srt
	// carries dialogue so the video stays clean for dubbing)
	if burnSubs && sub != nil {
		lines := wrapText(sub.Text, 60)
		if len(lines) > 3 {
			lines = lines[:3]
		}
		size := 44.0
		lh := size * 1.25
		baseY := float64(h) - 36 - lh*float64(len(lines)-1)
		subFill := "#1a1a1a"
		if scene.Ink != "" && scene.Look != "" && scene.Look != "paper" && scene.Look != "editorial" && scene.Look != "risograph" && scene.Look != "storybook" {
			subFill = scene.Ink
		}
		for i, line := range lines {
			fmt.Fprintf(&sb, `<text x="%d" y="%.0f" text-anchor="middle" font-size="%.0f" %s fill="%s" stroke="%s" stroke-width="10" paint-order="stroke" stroke-linejoin="round">%s</text>`,
				w/2, baseY+lh*float64(i), size, ds.sansAttr(), subFill, bg, xmlEscape(line))
		}
	}

	// Fade in/out
	fade := 0.0
	if scene.FadeIn > 0 && t < scene.FadeIn {
		fade = 1 - t/scene.FadeIn
	}
	if scene.FadeOut > 0 && t > scene.DurationSeconds-scene.FadeOut {
		f := (t - (scene.DurationSeconds - scene.FadeOut)) / scene.FadeOut
		if f > fade {
			fade = f
		}
	}
	if fade > 0.01 {
		fmt.Fprintf(&sb, `<rect width="%d" height="%d" fill="#111111" opacity="%.3f"/>`, w, h, fade)
	}

	sb.WriteString(`</svg>`)
	return sb.String()
}

// composeCrossfade blends two full SVG frames (outgoing prevSVG at 1-alpha,
// incoming curSVG at alpha) into a single SVG for seamless scene dissolves.
func composeCrossfade(w, h int, prevSVG, curSVG string, alpha float64) string {
	a := alpha * alpha * (3 - 2*alpha) // smoothstep dissolve
	// Namespace inner IDs of the outgoing frame so gradients/clipPaths/patterns
	// never collide with the incoming frame's IDs.
	prevInner := svgInner(prevSVG)
	prevInner = strings.ReplaceAll(prevInner, `id="`, `id="xf_`)
	prevInner = strings.ReplaceAll(prevInner, `url(#`, `url(#xf_`)
	curInner := svgInner(curSVG)
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d">`, w, h)
	sb.WriteString(`<g>`)
	sb.WriteString(prevInner)
	sb.WriteString(`</g>`)
	fmt.Fprintf(&sb, `<g opacity="%.3f">`, a)
	sb.WriteString(curInner)
	sb.WriteString(`</g></svg>`)
	return sb.String()
}

// renderSingleFrame renders one frame of one scene to PNG (debugging
// and iteration: see exactly what the composition looks like at time t).
func renderSingleFrame(sceneFile string, t float64, outPNG, charDir, luaDir string) error {
	data, err := os.ReadFile(sceneFile)
	if err != nil {
		return err
	}
	var scene Scene
	if err := json.Unmarshal(data, &scene); err != nil {
		return err
	}
	fa, err := prerenderScene(scene, charDir, luaDir)
	if err != nil {
		return err
	}
	projectDir := filepath.Dir(filepath.Dir(sceneFile))
	svg := composeFrameInProject(scene, fa, t, 0, projectDir)
	svgPath := strings.TrimSuffix(outPNG, ".png") + ".svg"
	if err := os.WriteFile(svgPath, []byte(svg), 0644); err != nil {
		return err
	}
	if err := rasterize(svgPath, outPNG, scene.Width, scene.Height); err != nil {
		return err
	}
	fmt.Printf("Frame: %s (t=%.1fs of %s)\n", outPNG, t, scene.ID)
	return nil
}

// rasterize converts an SVG file to PNG via rsvg-convert. Repo-local
// fonts (assets/fonts/) are exposed through XDG_DATA_HOME; the font
// cache goes to a writable temp dir so fontconfig stays quiet.
func rasterize(svgPath, pngPath string, w, h int) error {
	cmd := exec.Command("rsvg-convert", "-w", fmt.Sprint(w), "-h", fmt.Sprint(h), "-o", pngPath, svgPath)
	baseDir, _ := os.Getwd()
	cacheDir := filepath.Join(os.TempDir(), "akvarelo-fontcache")
	os.MkdirAll(cacheDir, 0755)
	cmd.Env = append(os.Environ(),
		"XDG_DATA_HOME="+filepath.Join(baseDir, "assets"),
		"XDG_CACHE_HOME="+cacheDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("rsvg-convert: %v: %s", err, out)
	}
	return nil
}

// letterJitter gives a title line a small deterministic tilt/offset that
// changes with the boil variant — hand lettering that re-settles.
func letterJitter(line string, variant, i int) (rot, dy float64) {
	h := 0.0
	for _, c := range line {
		h += float64(c)
	}
	rot = math.Sin(h*0.7+float64(variant)*2.3+float64(i)*1.7) * 1.6
	dy = math.Cos(h*0.4+float64(variant)*1.9+float64(i)*2.9) * 4
	return
}

// renderVideo renders all scenes (sorted) into a single MP4.
func renderVideo(name, scenesDir, outputDir, charDir, luaDir string, skipVoices bool) error {
	files, err := loadSceneFilesWithPaths(scenesDir, name)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no scenes in %s", scenesDir)
	}
	projectDir := filepath.Dir(scenesDir)
	// Speech first: the track is synthesized and the scenes come back timed
	// to it, so the frames we are about to draw are laid out around dialogue
	// that actually exists rather than around an estimate of it.
	scenes, voiceTrack, err := voicedEpisode(name, projectDir, scenesDir, outputDir, files, skipVoices)
	if err != nil {
		return err
	}

	framesDir := filepath.Join(outputDir, ".frames-"+name)
	os.RemoveAll(framesDir)
	if err := os.MkdirAll(framesDir, 0755); err != nil {
		return err
	}
	defer os.RemoveAll(framesDir)

	w, h := scenes[0].Width, scenes[0].Height

	// Determine effective render FPS: CLI --fps wins, else highest per-scene
	// RenderFPS (defaulting to renderFPS=12 so existing paper/boil films stay
	// unchanged while cinema/tech/noir/synthwave scenes glide smoothly at 24fps).
	effFPS := renderFPS
	for _, sc := range scenes {
		if sc.RenderFPS > effFPS {
			effFPS = sc.RenderFPS
		}
	}
	if fpsOverride > 0 {
		effFPS = fpsOverride
	}
	boilStep := max(1, int(math.Round(float64(effFPS)/6.0)))
	outFPS := max(24, effFPS)

	type frameJob struct {
		idx int
		svg string
	}
	type dupLink struct {
		src, dst string
	}
	jobs := make(chan frameJob, 64)
	var wg sync.WaitGroup
	var rasterErr error
	var errOnce sync.Once
	workers := runtime.NumCPU()
	if workers < 4 {
		workers = 4
	}
	if workers > 16 {
		workers = 16
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				svgPath := filepath.Join(framesDir, fmt.Sprintf("f%06d.svg", j.idx))
				pngPath := filepath.Join(framesDir, fmt.Sprintf("f%06d.png", j.idx))
				if err := os.WriteFile(svgPath, []byte(j.svg), 0644); err != nil {
					errOnce.Do(func() { rasterErr = err })
					continue
				}
				if err := rasterize(svgPath, pngPath, w, h); err != nil {
					errOnce.Do(func() { rasterErr = err })
				}
				os.Remove(svgPath)
			}
		}()
	}

	// Content-hash deduplication: held narration beats and repeating boil frames
	// rasterize once and hardlink to every duplicate slot.
	seenHash := map[[32]byte]string{}
	var dups []dupLink
	uniqueFrames := 0

	// Pre-render assets per scene so crossfades can sample the outgoing scene.
	var prevScene *Scene
	var prevFA *frameAssets
	sceneOffsets := make([]float64, len(scenes))

	frameIdx := 0
	totalSec := 0.0
	for si, scene := range scenes {
		sceneOffsets[si] = totalSec
		fmt.Printf("  scene %s (%.1fs): prerendering", scene.ID, scene.DurationSeconds)
		fa, err := prerenderScene(scene, charDir, luaDir)
		if err != nil {
			close(jobs)
			wg.Wait()
			return err
		}
		// If the next scene crossfades in from this one, suppress our FadeOut
		// so the dissolve goes straight picture-to-picture instead of dipping black.
		nextCrossfades := si+1 < len(scenes) && isCrossfade(scenes[si+1].Transition)
		curScene := scene
		if nextCrossfades {
			curScene.FadeOut = 0
		}
		crossfadeDur := 0.0
		if prevScene != nil && isCrossfade(curScene.Transition) {
			crossfadeDur = curScene.TransitionDur
			if crossfadeDur <= 0 {
				crossfadeDur = 0.6
			}
			if maxD := math.Min(prevScene.DurationSeconds*0.5, curScene.DurationSeconds*0.5); crossfadeDur > maxD {
				crossfadeDur = maxD
			}
			curScene.FadeIn = 0
		}

		nFrames := int(math.Round(curScene.DurationSeconds * float64(effFPS)))
		if nFrames < 1 {
			nFrames = 1
		}
		fmt.Printf(", %d frames\n", nFrames)
		for f := 0; f < nFrames; f++ {
			t := float64(f) / float64(effFPS)
			variant := (frameIdx / boilStep) % boilVariants
			svg := composeFrameInProject(curScene, fa, t, variant, projectDir)
			if crossfadeDur > 0 && t < crossfadeDur && prevScene != nil && prevFA != nil {
				prevT := math.Max(0, prevScene.DurationSeconds-0.01)
				prevSVG := composeFrameInProject(*prevScene, prevFA, prevT, variant, projectDir)
				svg = composeCrossfade(w, h, prevSVG, svg, t/crossfadeDur)
			}
			pngPath := filepath.Join(framesDir, fmt.Sprintf("f%06d.png", frameIdx))
			sum := sha256.Sum256([]byte(svg))
			if firstPNG, ok := seenHash[sum]; ok {
				dups = append(dups, dupLink{src: firstPNG, dst: pngPath})
			} else {
				seenHash[sum] = pngPath
				uniqueFrames++
				jobs <- frameJob{idx: frameIdx, svg: svg}
			}
			frameIdx++
		}
		prevCopy := curScene
		prevScene = &prevCopy
		prevFA = fa
		totalSec += float64(nFrames) / float64(effFPS)
	}
	close(jobs)
	wg.Wait()
	if rasterErr != nil {
		return rasterErr
	}
	for _, d := range dups {
		if err := linkOrCopy(d.src, d.dst); err != nil {
			return fmt.Errorf("dedup frame link: %w", err)
		}
	}
	if len(dups) > 0 {
		fmt.Printf("  frames: %d total (%d unique rasterized, %d deduped — %.0f%% saved)\n",
			frameIdx, uniqueFrames, len(dups), 100*float64(len(dups))/float64(frameIdx))
	}

	// SRT alongside the video (dialogue is NOT burned in by default)
	var srt strings.Builder
	srtIndex := 1
	for si, scene := range scenes {
		srtOffset := sceneOffsets[si]
		for _, sub := range scene.Subtitles {
			start := srtOffset + sub.Time
			srt.WriteString(fmt.Sprintf("%d\n%s --> %s\n%s\n\n",
				srtIndex, srtTime(start), srtTime(start+sub.Duration), sub.Text))
			srtIndex++
		}
	}
	if err := os.WriteFile(filepath.Join(outputDir, name+".srt"), []byte(srt.String()), 0644); err != nil {
		return err
	}

	outFile := filepath.Join(outputDir, name+".mp4")

	// The picture is laid out around the speech, but rounding to whole
	// frames leaves the video a fraction shorter than the track, and
	// -shortest then clips the final syllable. Worse, a film that stops on
	// its own last word has no ending: the viewer needs a beat to let it
	// land. So the last frame is held past the end of the audio.
	videoDur := totalSec
	tailPad := outroTail
	if voiceTrack != "" {
		if audioDur, err := mediaDuration(voiceTrack); err == nil && audioDur > 0 {
			if over := audioDur - videoDur; over > 0 {
				tailPad += over
			}
		}
	}
	totalOut := videoDur + tailPad

	// Timed SFX track (built-in procedural foley + custom WAV/MP3/OGG cues).
	sfxTrack, err := buildSFXTrack(scenes, sceneOffsets, projectDir, outputDir, name, totalOut)
	if err != nil {
		return err
	}

	args := []string{"-y",
		"-framerate", fmt.Sprint(effFPS),
		"-i", filepath.Join(framesDir, "f%06d.png"),
	}
	nextInput := 1
	voiceIdx, sfxIdx, bedIdx := -1, -1, -1
	if voiceTrack != "" {
		args = append(args, "-i", voiceTrack)
		voiceIdx = nextInput
		nextInput++
	}
	if sfxTrack != "" {
		args = append(args, "-i", sfxTrack)
		sfxIdx = nextInput
		nextInput++
	}
	// Ambient bed, if the project casts one. Now works even for silent/SFX-only
	// visual cinema pieces (not gated on having spoken dialogue).
	bed, bedGain, bedDuck := episodeBed(projectDir)
	if bed != "" {
		args = append(args, "-stream_loop", "-1", "-i", bed)
		bedIdx = nextInput
		nextInput++
	}

	args = append(args,
		"-r", fmt.Sprint(outFPS),
		"-c:v", "libx264", "-preset", "medium", "-crf", "18",
		"-pix_fmt", "yuv420p")

	vfilter := fmt.Sprintf("[0:v]tpad=stop_mode=clone:stop_duration=%.2f[vout]", tailPad)
	haveAudio := voiceIdx >= 0 || sfxIdx >= 0 || bedIdx >= 0
	fadeAt := totalOut - outroTail*0.8

	if !haveAudio {
		args = append(args, "-filter_complex", vfilter, "-map", "[vout]")
	} else if voiceIdx >= 0 && sfxIdx < 0 && bedIdx < 0 {
		args = append(args, "-filter_complex", vfilter, "-map", "[vout]", "-map", fmt.Sprintf("%d:a", voiceIdx))
	} else {
		af := masterAudioFilter(voiceIdx, sfxIdx, bedIdx, bedGain, bedDuck, fadeAt)
		args = append(args, "-filter_complex", vfilter+";"+af, "-map", "[vout]", "-map", "[aout]")
	}
	if haveAudio {
		args = append(args, "-c:a", "aac", "-b:a", "192k")
	}
	args = append(args, "-t", fmt.Sprintf("%.3f", totalOut), outFile)

	ffmpeg := exec.Command("ffmpeg", args...)
	out, err := ffmpeg.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg: %v: %s", err, out[max(0, len(out)-800):])
	}
	var audioParts []string
	if voiceIdx >= 0 {
		audioParts = append(audioParts, "voices")
	}
	if sfxIdx >= 0 {
		audioParts = append(audioParts, "sfx")
	}
	if bedIdx >= 0 {
		audioParts = append(audioParts, "bed")
	}
	audioNote := "silent"
	if len(audioParts) > 0 {
		audioNote = "with " + strings.Join(audioParts, "+")
	}
	fmt.Printf("Video: %s (%.1fs, %d frames @ %dfps drawn, %dfps output, %s)\n",
		outFile, totalOut, frameIdx, effFPS, outFPS, audioNote)
	return nil
}

func isCrossfade(tr string) bool {
	lo := strings.ToLower(strings.TrimSpace(tr))
	return lo == "crossfade" || lo == "dissolve" || lo == "fade" || lo == "miksado"
}

func linkOrCopy(src, dst string) error {
	if err := os.Link(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// masterAudioFilter mixes any combination of voice track, timed SFX track,
// and ambient bed (with optional sidechain ducking under voices) into a
// normalized 48 kHz stereo [aout] bus.
func masterAudioFilter(voiceIdx, sfxIdx, bedIdx int, bedGain float64, bedDuck bool, fadeAt float64) string {
	var fc strings.Builder
	var bus []string
	pad := fmt.Sprintf("apad=pad_dur=%.2f,", outroTail+1)

	if voiceIdx >= 0 {
		if bedIdx >= 0 && bedDuck {
			fmt.Fprintf(&fc, "[%d:a]aformat=sample_rates=48000:channel_layouts=stereo,%sasetpts=N/SR/TB,asplit=2[voi][key];", voiceIdx, pad)
		} else {
			fmt.Fprintf(&fc, "[%d:a]aformat=sample_rates=48000:channel_layouts=stereo,%sasetpts=N/SR/TB[voi];", voiceIdx, pad)
		}
		bus = append(bus, "[voi]")
	}
	if bedIdx >= 0 {
		fmt.Fprintf(&fc, "[%d:a]volume=%.1fdB,aformat=sample_rates=48000:channel_layouts=stereo[bedraw];", bedIdx, bedGain)
		if voiceIdx >= 0 && bedDuck {
			fc.WriteString("[bedraw][key]sidechaincompress=threshold=0.02:ratio=6:attack=25:release=450[bed];")
		} else {
			fc.WriteString("[bedraw]anull[bed];")
		}
		bus = append(bus, "[bed]")
	}
	if sfxIdx >= 0 {
		fmt.Fprintf(&fc, "[%d:a]aformat=sample_rates=48000:channel_layouts=stereo[sfx];", sfxIdx)
		bus = append(bus, "[sfx]")
	}

	fade := ""
	if fadeAt > 0 {
		fade = fmt.Sprintf(",afade=t=out:st=%.2f:d=%.2f", fadeAt, outroTail*0.8)
	}
	if len(bus) == 1 {
		fmt.Fprintf(&fc, "%salimiter=limit=0.95%s[aout]", bus[0], fade)
	} else {
		fmt.Fprintf(&fc, "%samix=inputs=%d:duration=longest:normalize=0,alimiter=limit=0.95%s[aout]",
			strings.Join(bus, ""), len(bus), fade)
	}
	return fc.String()
}

// episodeBed reads the project's ambient bed casting, if any.
func episodeBed(projectDir string) (path string, gainDB float64, duck bool) {
	cfg, _, err := loadVoiceConfig(projectDir)
	if err != nil || cfg.Bed == "" {
		return "", 0, false
	}
	p := cfg.Bed
	if !filepath.IsAbs(p) {
		p = filepath.Join(projectDir, p)
	}
	if _, err := os.Stat(p); err != nil {
		fmt.Printf("  Note: bed %s not found, rendering without it\n", p)
		return "", 0, false
	}
	g := cfg.BedGainDB
	if g == 0 {
		g = -26
	}
	return p, g, cfg.BedDuck
}

// bedFilter mixes the bed under the narration.
//
// With ducking the bed is sidechained to the speech, so it steps back
// whenever anyone is talking and returns in the gaps. That is the difference
// between a bed you stop noticing and one you have to turn off: a constant
// pad at a level low enough never to intrude is also too low to do anything,
// while a ducked one can sit high enough to be felt.
func bedFilter(gainDB float64, duck bool, fadeAt float64) string {
	fade := ""
	if fadeAt > 0 {
		fade = fmt.Sprintf(",afade=t=out:st=%.2f:d=%.2f", fadeAt, outroTail*0.8)
	}
	// The voice is padded with silence past its own end. sidechaincompress
	// stops when its key input stops, so without this the ducked bed died
	// on the last word and the held tail played in silence -- the opposite
	// of the ending it was added to give. The silence also lets the bed
	// un-duck naturally over the tail.
	pad := fmt.Sprintf("apad=pad_dur=%.2f,", outroTail+1)
	if !duck {
		return fmt.Sprintf(
			"[2:a]volume=%.1fdB,aformat=sample_rates=48000:channel_layouts=stereo[bed];"+
				"[1:a]aformat=sample_rates=48000:channel_layouts=stereo,"+pad+"asetpts=N/SR/TB[voi];"+
				"[bed][voi]amix=inputs=2:duration=longest:normalize=0%s[aout]", gainDB, fade)
	}
	return fmt.Sprintf(
		"[1:a]aformat=sample_rates=48000:channel_layouts=stereo,"+pad+"asplit=2[voi][key];"+
			"[2:a]volume=%.1fdB,aformat=sample_rates=48000:channel_layouts=stereo[bed];"+
			"[bed][key]sidechaincompress=threshold=0.02:ratio=6:attack=25:release=450[duckedbed];"+
			"[duckedbed][voi]amix=inputs=2:duration=longest:normalize=0%s[aout]", gainDB, fade)
}

// remuxEpisode rebuilds an episode's audio without re-rendering a frame.
//
// The bed level is the one setting nobody can choose by reasoning: it has to
// be heard against the actual narration, and judged, and changed, several
// times. Doing that through `video` costs a full render — here, twenty
// minutes of frames to alter one number. This reuses the existing video
// stream and the voice track already on disk, so the loop is a few seconds.
func remuxEpisode(name, outputDir, projectDir string) error {
	video := filepath.Join(outputDir, name+".mp4")
	voice := filepath.Join(outputDir, name+".wav")
	for _, f := range []string{video, voice} {
		if _, err := os.Stat(f); err != nil {
			return fmt.Errorf("%s: %w (render it with `video` first)", filepath.Base(f), err)
		}
	}
	bed, gain, duck := episodeBed(projectDir)
	if bed == "" {
		return fmt.Errorf("no bed configured in voices.json; nothing to remux")
	}

	// A remux normally copies the picture untouched, which is what makes it
	// quick. The one case it cannot copy is a video that already ends on its
	// last syllable: the held tail has to be added, and that means encoding.
	vidDur, _ := mediaDuration(video)
	audDur, _ := mediaDuration(voice)
	pad := 0.0
	// A tolerance, so a video that already carries its tail is copied rather
	// than re-encoded. Without it every remux would find itself a few
	// hundredths short and encode the whole picture again, which defeats the
	// point of having a fast path for tuning the bed by ear.
	if want := audDur + outroTail; vidDur > 0 && want-vidDur > 0.25 {
		pad = want - vidDur
	}
	total := vidDur + pad

	tmp := filepath.Join(outputDir, "."+name+"-remux.mp4")
	args := []string{"-y",
		"-i", video,
		"-i", voice,
		"-stream_loop", "-1", "-i", bed,
	}
	if pad > 0 {
		args = append(args, "-filter_complex",
			fmt.Sprintf("[0:v]tpad=stop_mode=clone:stop_duration=%.2f[vout];", pad)+
				bedFilter(gain, duck, total-outroTail*0.8),
			"-map", "[vout]", "-c:v", "libx264", "-preset", "medium", "-crf", "18",
			"-pix_fmt", "yuv420p")
	} else {
		args = append(args, "-filter_complex", bedFilter(gain, duck, total-outroTail*0.8),
			"-map", "0:v", "-c:v", "copy")
	}
	args = append(args,
		"-map", "[aout]", "-c:a", "aac", "-b:a", "160k",
		"-t", fmt.Sprintf("%.3f", total), tmp,
	)
	out, err := exec.Command("ffmpeg", args...).CombinedOutput()
	if err != nil {
		os.Remove(tmp)
		return fmt.Errorf("ffmpeg: %v: %s", err, out[max(0, len(out)-800):])
	}
	if err := os.Rename(tmp, video); err != nil {
		return err
	}
	fmt.Printf("Remuxed: %s (bed %s at %.1f dB, ducking %v, tail +%.1fs)\n",
		video, filepath.Base(bed), gain, duck, pad)
	return nil
}

// outroTail is how long the last frame is held after the speech stops. A
// film that ends on its own final syllable feels cut off, whatever the
// content did.
const outroTail = 2.2

// mediaDuration asks ffprobe how long a file is.
func mediaDuration(path string) (float64, error) {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=nw=1:nk=1", path).Output()
	if err != nil {
		return 0, err
	}
	var d float64
	if _, err := fmt.Sscanf(strings.TrimSpace(string(out)), "%g", &d); err != nil {
		return 0, err
	}
	return d, nil
}
