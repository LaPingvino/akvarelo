package main

// Screenplay directives for explainers.
//
// The film's directives place people on a set: a character stands at a third
// of the width, a prop sits beside them, someone walks in from the left. An
// explainer needs the other half of the vocabulary -- exact geometry, labels,
// and a camera that moves -- and it needs it in the same screenplay, because
// narration and picture have to be written together or the timing is a lie.
//
// Every name here has an Esperanto form and an English one. The film is in
// Esperanto and should stay authorable in it; these primitives are not
// Esperanto-specific and the toolkit is no longer only making this film.

import (
	"fmt"
	"strconv"
	"strings"
)

// explainDirective handles the explainer vocabulary. It returns false for
// names it does not know, so the caller can report the directive as unknown
// exactly as before.
//
//	[[camera: x y zoom for N]]        move the camera, N seconds
//	[[shape: id rect x y w h]]        rect|line|arrow|bracket|grid
//	[[label: id "text" x y]]          a label in scene coordinates
//	[[draw: id for N]]                wipe an element in, as if drawn
//	[[move: id to x y for N]]         slide an element
//	[[grow: id to S for N]]           scale an element
//
// Shared options, in any order: color=#hex fill=#hex width=N size=N
// mono anchor=start|middle|end ease=linear|smooth|in|out at=T
func (b *sceneBuilder) explainDirective(name, args string, words []string) bool {
	switch name {
	case "camera", "kamerao":
		b.cameraMove(words)
	case "shape", "formo":
		b.placeShape(words)
	case "label", "etikedo":
		b.placeLabel(args)
	case "image", "bildo":
		b.placeImage(args)
	case "board", "tabulo":
		b.placeBoard(args)
	case "datapath":
		b.scene.DataPath = strings.TrimSpace(args)
	case "draw", "desegnu":
		b.drawIn(words)
	case "move", "movu":
		b.moveElement(words)
	case "grow", "grandigu":
		b.growElement(words)
	case "fade", "vualu":
		b.fadeElement(words)
	case "hide", "kaŝu", "kasxu":
		b.hideElement(words)
	case "rotate", "turnu":
		b.rotateElement(words)
	case "look", "aspekto":
		b.applyLook(strings.ToLower(strings.TrimSpace(args)))
	case "palette", "paletro":
		for _, w := range words {
			if k, v, ok := strings.Cut(w, "="); ok {
				b.palette[strings.ToLower(k)] = v
			}
		}
	case "wobble", "tremo":
		var f float64
		fmt.Sscanf(args, "%g", &f)
		b.scene.Wobble = &f
	case "radius", "rondeco":
		fmt.Sscanf(args, "%g", &b.scene.Radius)
	case "font", "tiparo":
		sans, mono, _ := strings.Cut(args, "|")
		b.scene.Font = strings.TrimSpace(sans)
		b.scene.MonoFont = strings.TrimSpace(mono)
	case "backdrop", "fonaĵo", "fonajxo":
		if len(words) > 0 {
			b.scene.Backdrop = words[0]
		}
		if len(words) > 1 {
			b.scene.BackdropColor = b.colour(words[1])
		}
	case "gradient", "gradiento":
		var resolved []string
		for _, w := range words {
			resolved = append(resolved, b.colour(w))
		}
		b.scene.Gradient = strings.Join(resolved, " ")
	case "vignette", "vinjeto":
		var v float64
		if n, _ := fmt.Sscanf(args, "%g", &v); n == 1 {
			b.scene.Vignette = v
		}
	case "letterbox", "kinejo":
		lo := strings.ToLower(strings.TrimSpace(args))
		switch lo {
		case "", "on", "jes", "true":
			b.scene.Letterbox = 2.39
		case "off", "ne", "false", "0":
			b.scene.Letterbox = 0
		default:
			var r float64
			if n, _ := fmt.Sscanf(lo, "%g", &r); n == 1 {
				b.scene.Letterbox = r
			}
		}
	case "fps":
		var fps int
		if n, _ := fmt.Sscanf(args, "%d", &fps); n == 1 && fps > 0 {
			b.scene.RenderFPS = fps
		}
	case "transition", "transiro":
		if len(words) > 0 {
			b.scene.Transition = strings.ToLower(words[0])
		}
		dur := 0.6
		if len(words) > 1 {
			fmt.Sscanf(strings.TrimSuffix(words[1], "s"), "%g", &dur)
		}
		b.scene.TransitionDur = dur
	case "sfx", "sono":
		b.addSFX(words)
	case "wait", "atendu":
		var f float64
		fmt.Sscanf(args, "%g", &f)
		b.now += f
	default:
		return false
	}
	return true
}

// opts pulls key=value and bare flags out of a directive's words, returning
// the words that were not options.
type opts struct {
	kv    map[string]string
	flags map[string]bool
}

func parseOpts(words []string) ([]string, opts) {
	o := opts{kv: map[string]string{}, flags: map[string]bool{}}
	var rest []string
	for _, w := range words {
		if k, v, ok := strings.Cut(w, "="); ok {
			o.kv[strings.ToLower(k)] = v
			continue
		}
		switch strings.ToLower(w) {
		case "mono", "dashed", "fixed", "shadow", "glow", "typewriter", "async", "kune", "kenburns":
			o.flags[strings.ToLower(w)] = true
		default:
			rest = append(rest, w)
		}
	}
	return rest, o
}

func (o opts) num(key string, def float64) float64 {
	if v, ok := o.kv[key]; ok {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

func (o opts) str(key, def string) string {
	if v, ok := o.kv[key]; ok {
		return v
	}
	return def
}

// duration reads a trailing "for N" / "dum N" out of the words.
func splitDuration(words []string) ([]string, float64) {
	for i := 0; i < len(words)-1; i++ {
		switch strings.ToLower(words[i]) {
		case "for", "dum":
			d, err := strconv.ParseFloat(words[i+1], 64)
			if err != nil {
				continue
			}
			return append(append([]string{}, words[:i]...), words[i+2:]...), d
		}
	}
	return words, 0
}

// dropWord removes a positional keyword like "to"/"al" wherever it appears.
func dropWord(words []string, drop ...string) []string {
	var out []string
	for _, w := range words {
		skip := false
		for _, d := range drop {
			if strings.EqualFold(w, d) {
				skip = true
			}
		}
		if !skip {
			out = append(out, w)
		}
	}
	return out
}

func nums(words []string) []float64 {
	var out []float64
	for _, w := range words {
		if f, err := strconv.ParseFloat(w, 64); err == nil {
			out = append(out, f)
		}
	}
	return out
}

// cameraMove appends a camera keyframe: where to look, and how magnified,
// arriving N seconds from now.
//
// The first move on a scene also plants a keyframe at the scene's start, or
// the camera would already be at its destination when the shot opens.
func (b *sceneBuilder) cameraMove(words []string) {
	words, o := parseOpts(words)
	words, dur := splitDuration(words)
	n := nums(dropWord(words, "to", "al"))
	if len(n) < 2 {
		fmt.Printf("  Note: camera needs at least x and y\n")
		return
	}
	zoom := 1.0
	if len(n) >= 3 {
		zoom = n[2]
	}
	ease := o.str("ease", "smooth")

	if len(b.scene.Camera) == 0 {
		start := CameraKey{Time: 0, X: float64(b.scene.Width) / 2, Y: float64(b.scene.Height) / 2, Zoom: 1, Ease: ease}
		if b.now > 0 {
			// Hold the opening framing until the move begins.
			b.scene.Camera = append(b.scene.Camera, start, CameraKey{
				Time: b.now, X: start.X, Y: start.Y, Zoom: 1, Ease: ease})
		} else {
			b.scene.Camera = append(b.scene.Camera, start)
		}
	} else {
		last := b.scene.Camera[len(b.scene.Camera)-1]
		if last.Time < b.now {
			hold := last
			hold.Time = b.now
			hold.Ease = ease
			b.scene.Camera = append(b.scene.Camera, hold)
		}
	}
	b.scene.Camera = append(b.scene.Camera, CameraKey{
		Time: b.now + dur, X: n[0], Y: n[1], Zoom: zoom, Ease: ease})
	if !o.flags["async"] && !o.flags["kune"] {
		b.now += dur
	}
}

// colour resolves a palette name to a hex value, passing anything else
// through unchanged so a literal colour still works.
func (b *sceneBuilder) colour(v string) string {
	if v == "" {
		return ""
	}
	if hex, ok := b.palette[strings.ToLower(v)]; ok {
		return hex
	}
	return v
}

// styleElement applies the shared drawing options.
func (b *sceneBuilder) styleElement(e *Element, o opts) {
	e.Color = b.colour(o.str("color", ""))
	e.Fill = b.colour(o.str("fill", ""))
	e.Bg = b.colour(o.str("bg", ""))
	e.Pad = o.num("pad", 0)
	e.StrokeWidth = o.num("width", 0)
	e.Size = o.num("size", 0)
	e.Anchor = o.str("anchor", "")
	e.Mono = o.flags["mono"]
	e.Dashed = o.flags["dashed"]
	e.Dash = o.str("dash", "")
	e.Fixed = o.flags["fixed"]
	e.Shadow = o.flags["shadow"]
	e.Glow = o.flags["glow"]
	e.Typewriter = o.flags["typewriter"]
	e.Weight = o.str("weight", "")
	e.Tracking = o.num("tracking", 0)
	e.Radius = o.num("radius", 0)
	e.Opacity = o.num("opacity", 0)
	e.Z = int(o.num("z", 0))
	e.Fit = o.str("fit", "")
	if title := o.str("title", ""); title != "" {
		e.Subtext = strings.ReplaceAll(title, "_", " ")
	}
}

// newNative registers a native element, invisible until something draws it.
func (b *sceneBuilder) newNative(id string) *Element {
	e := b.getElement(id)
	if e == nil {
		e = b.addElement(id, "")
		e.Scale = 1
	}
	e.Keyframes = nil
	return e
}

// placeShape: id KIND n n n n [n n] [options]
func (b *sceneBuilder) placeShape(words []string) {
	if len(words) < 2 {
		return
	}
	id := strings.ToLower(words[0])
	kind := strings.ToLower(words[1])
	rest, o := parseOpts(words[2:])
	geom := nums(dropWord(rest, "at", "ĉe", "che"))

	e := b.newNative(id)
	e.Shape = kind
	e.Geom = geom
	b.styleElement(e, o)

	// A shape appears fully drawn unless a later [[draw:]] asks otherwise;
	// authoring is easier when placing a thing shows it.
	zero := 0.0
	e.Keyframes = []Keyframe{
		{Time: b.now, X: 0, Y: 0, Opacity: 0, Reveal: &zero},
		{Time: b.now + 0.01, X: 0, Y: 0, Opacity: 1},
	}
}

// placeLabel: id "text with spaces" x y [options]
func (b *sceneBuilder) placeLabel(args string) {
	id, rest, _ := strings.Cut(strings.TrimSpace(args), " ")
	id = strings.ToLower(strings.TrimSpace(id))
	rest = strings.TrimSpace(rest)

	text := ""
	if strings.HasPrefix(rest, `"`) {
		if end := strings.Index(rest[1:], `"`); end >= 0 {
			text = rest[1 : 1+end]
			rest = strings.TrimSpace(rest[end+2:])
		}
	}
	text = strings.ReplaceAll(text, `\n`, "\n")
	words, o := parseOpts(strings.Fields(rest))
	geom := nums(dropWord(words, "at", "ĉe", "che"))

	e := b.newNative(id)
	e.Text = text
	e.Geom = geom
	b.styleElement(e, o)
	zero := 0.0
	e.Keyframes = []Keyframe{
		{Time: b.now, X: 0, Y: 0, Opacity: 0, Reveal: &zero},
		{Time: b.now + 0.01, X: 0, Y: 0, Opacity: 1},
	}
}

// lastKF is the element's final keyframe, or a sensible zero.
func lastKF(e *Element) Keyframe {
	if len(e.Keyframes) == 0 {
		return Keyframe{Time: 0, Opacity: 1}
	}
	return e.Keyframes[len(e.Keyframes)-1]
}

// drawIn wipes an element in over N seconds, the explainer's equivalent of a
// hand drawing it on the board while it is being talked about.
func (b *sceneBuilder) drawIn(words []string) {
	if len(words) == 0 {
		return
	}
	words, o := parseOpts(words)
	words, dur := splitDuration(words)
	if dur == 0 {
		dur = 0.8
	}
	e := b.getElement(strings.ToLower(words[0]))
	if e == nil {
		fmt.Printf("  Note: draw: no element %q\n", words[0])
		return
	}
	zero, one := 0.0, 1.0
	prev := lastKF(e)
	// If this element was just placed at the current timestamp with the
	// instant-appear stub [b.now -> b.now+0.01], replace that stub so
	// keyframes stay monotonic and there is no 1-frame flash before drawing.
	if len(e.Keyframes) == 2 &&
		e.Keyframes[0].Opacity == 0 &&
		e.Keyframes[1].Time-e.Keyframes[0].Time <= 0.02 &&
		e.Keyframes[0].Time >= b.now-0.001 && e.Keyframes[0].Time <= b.now+0.001 {
		e.Keyframes = []Keyframe{
			{Time: b.now, X: prev.X, Y: prev.Y, Opacity: 1, Scale: prev.Scale, Rotate: prev.Rotate, Reveal: &zero, Ease: o.str("ease", "out")},
			{Time: b.now + dur, X: prev.X, Y: prev.Y, Opacity: 1, Scale: prev.Scale, Rotate: prev.Rotate, Reveal: &one},
		}
	} else {
		e.Keyframes = append(e.Keyframes,
			Keyframe{Time: b.now, X: prev.X, Y: prev.Y, Opacity: 1, Scale: prev.Scale, Rotate: prev.Rotate, Reveal: &zero, Ease: o.str("ease", "out")},
			Keyframe{Time: b.now + dur, X: prev.X, Y: prev.Y, Opacity: 1, Scale: prev.Scale, Rotate: prev.Rotate, Reveal: &one})
	}
	if !o.flags["async"] && !o.flags["kune"] {
		b.now += dur
	}
}

// moveElement slides a native element by an offset over N seconds.
func (b *sceneBuilder) moveElement(words []string) {
	if len(words) == 0 {
		return
	}
	words, o := parseOpts(words)
	words, dur := splitDuration(words)
	e := b.getElement(strings.ToLower(words[0]))
	if e == nil {
		return
	}
	n := nums(dropWord(words[1:], "to", "al", "by", "je"))
	if len(n) < 2 {
		return
	}
	prev := lastKF(e)
	ease := o.str("ease", "smooth")
	if prev.Time < b.now {
		hold := prev
		hold.Time = b.now
		hold.Ease = ease
		e.Keyframes = append(e.Keyframes, hold)
	} else if len(e.Keyframes) > 0 {
		e.Keyframes[len(e.Keyframes)-1].Ease = ease
	}
	e.Keyframes = append(e.Keyframes, Keyframe{
		Time: b.now + dur, X: n[0], Y: n[1], Opacity: prev.Opacity,
		Scale: prev.Scale, Rotate: prev.Rotate, Ease: ease})
	if !o.flags["async"] && !o.flags["kune"] {
		b.now += dur
	}
}

// growElement scales an element about its own centre.
func (b *sceneBuilder) growElement(words []string) {
	if len(words) == 0 {
		return
	}
	words, o := parseOpts(words)
	words, dur := splitDuration(words)
	e := b.getElement(strings.ToLower(words[0]))
	if e == nil {
		return
	}
	n := nums(dropWord(words[1:], "to", "al"))
	if len(n) < 1 {
		return
	}
	prev := lastKF(e)
	ease := o.str("ease", "smooth")
	if prev.Time < b.now {
		hold := prev
		hold.Time = b.now
		hold.Ease = ease
		e.Keyframes = append(e.Keyframes, hold)
	} else if len(e.Keyframes) > 0 {
		e.Keyframes[len(e.Keyframes)-1].Ease = ease
	}
	s := n[0]
	e.Keyframes = append(e.Keyframes, Keyframe{
		Time: b.now + dur, X: prev.X, Y: prev.Y, Opacity: prev.Opacity,
		Scale: &s, Rotate: prev.Rotate, Ease: ease})
	if !o.flags["async"] && !o.flags["kune"] {
		b.now += dur
	}
}

// fadeElement animates an element's opacity to a target value over N seconds.
func (b *sceneBuilder) fadeElement(words []string) {
	if len(words) == 0 {
		return
	}
	words, o := parseOpts(words)
	words, dur := splitDuration(words)
	if dur == 0 {
		dur = 0.5
	}
	e := b.getElement(strings.ToLower(words[0]))
	if e == nil {
		return
	}
	n := nums(dropWord(words[1:], "to", "al"))
	if len(n) < 1 {
		return
	}
	prev := lastKF(e)
	ease := o.str("ease", "smooth")
	if prev.Time < b.now {
		hold := prev
		hold.Time = b.now
		hold.Ease = ease
		e.Keyframes = append(e.Keyframes, hold)
	} else if len(e.Keyframes) > 0 {
		e.Keyframes[len(e.Keyframes)-1].Ease = ease
	}
	e.Keyframes = append(e.Keyframes, Keyframe{
		Time: b.now + dur, X: prev.X, Y: prev.Y, Opacity: n[0],
		Scale: prev.Scale, Rotate: prev.Rotate, Ease: ease})
	if !o.flags["async"] && !o.flags["kune"] {
		b.now += dur
	}
}

// hideElement fades an element cleanly out to opacity 0.
func (b *sceneBuilder) hideElement(words []string) {
	if len(words) == 0 {
		return
	}
	words, o := parseOpts(words)
	words, dur := splitDuration(words)
	if dur == 0 {
		dur = 0.4
	}
	e := b.getElement(strings.ToLower(words[0]))
	if e == nil {
		return
	}
	prev := lastKF(e)
	ease := o.str("ease", "out")
	if prev.Time < b.now {
		hold := prev
		hold.Time = b.now
		hold.Ease = ease
		e.Keyframes = append(e.Keyframes, hold)
	} else if len(e.Keyframes) > 0 {
		e.Keyframes[len(e.Keyframes)-1].Ease = ease
	}
	e.Keyframes = append(e.Keyframes, Keyframe{
		Time: b.now + dur, X: prev.X, Y: prev.Y, Opacity: 0,
		Scale: prev.Scale, Rotate: prev.Rotate, Ease: ease})
	if !o.flags["async"] && !o.flags["kune"] {
		b.now += dur
	}
}

// rotateElement animates an element's rotation (in degrees) about its centre.
func (b *sceneBuilder) rotateElement(words []string) {
	if len(words) == 0 {
		return
	}
	words, o := parseOpts(words)
	words, dur := splitDuration(words)
	if dur == 0 {
		dur = 0.6
	}
	e := b.getElement(strings.ToLower(words[0]))
	if e == nil {
		return
	}
	n := nums(dropWord(words[1:], "to", "al"))
	if len(n) < 1 {
		return
	}
	prev := lastKF(e)
	ease := o.str("ease", "smooth")
	if prev.Time < b.now {
		hold := prev
		hold.Time = b.now
		hold.Ease = ease
		e.Keyframes = append(e.Keyframes, hold)
	} else if len(e.Keyframes) > 0 {
		e.Keyframes[len(e.Keyframes)-1].Ease = ease
	}
	e.Keyframes = append(e.Keyframes, Keyframe{
		Time: b.now + dur, X: prev.X, Y: prev.Y, Opacity: prev.Opacity,
		Scale: prev.Scale, Rotate: n[0], Ease: ease})
	if !o.flags["async"] && !o.flags["kune"] {
		b.now += dur
	}
}

// placeImage: id "path/to/img.png" [x y w h] [fit=cover|contain] [radius=N] [opacity=F] [kenburns] [fixed]
func (b *sceneBuilder) placeImage(args string) {
	id, rest, _ := strings.Cut(strings.TrimSpace(args), " ")
	id = strings.ToLower(strings.TrimSpace(id))
	rest = strings.TrimSpace(rest)
	if id == "" || rest == "" {
		return
	}
	path := ""
	if strings.HasPrefix(rest, `"`) {
		if end := strings.Index(rest[1:], `"`); end >= 0 {
			path = rest[1 : 1+end]
			rest = strings.TrimSpace(rest[end+2:])
		}
	} else {
		path, rest, _ = strings.Cut(rest, " ")
		rest = strings.TrimSpace(rest)
	}
	words, o := parseOpts(strings.Fields(rest))
	geom := nums(dropWord(words, "at", "ĉe", "che"))

	e := b.newNative(id)
	e.Image = path
	if len(geom) >= 4 {
		e.Geom = geom[:4]
	} else if len(geom) == 2 {
		e.Geom = []float64{geom[0], geom[1], float64(b.scene.Width), float64(b.scene.Height)}
	} else {
		e.Geom = []float64{0, 0, float64(b.scene.Width), float64(b.scene.Height)}
	}
	b.styleElement(e, o)
	op := 1.0
	if e.Opacity > 0 {
		op = e.Opacity
	}
	if o.flags["kenburns"] {
		z0, z1 := 1.0, o.num("zoom", 1.08)
		dur := o.num("dur", 8.0)
		e.Keyframes = []Keyframe{
			{Time: b.now, X: 0, Y: 0, Opacity: op, Scale: &z0, Ease: "linear"},
			{Time: b.now + dur, X: 0, Y: 0, Opacity: op, Scale: &z1, Ease: "linear"},
		}
	} else {
		zero := 0.0
		e.Keyframes = []Keyframe{
			{Time: b.now, X: 0, Y: 0, Opacity: 0, Reveal: &zero},
			{Time: b.now + 0.01, X: 0, Y: 0, Opacity: op},
		}
	}
}

// placeBoard supports Accolade's Storyboard Fountain notation natively:
//
//	[[board: 01-terminal_grind.png, duration: 6.50]]
//	[[board: assets/shot.png | 4.0s]]
//
// Each board renders full-frame behind overlays with a gentle Ken Burns
// drift and advances the timeline by its duration.
func (b *sceneBuilder) placeBoard(args string) {
	// Accept either comma-separated ("file.png, duration: 6.50") or pipe ("file.png | 6.5s").
	var file string
	dur := 4.0
	if strings.Contains(args, "|") {
		lhs, rhs, _ := strings.Cut(args, "|")
		file = strings.TrimSpace(lhs)
		rhs = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rhs), "s"))
		fmt.Sscanf(rhs, "%g", &dur)
	} else {
		parts := strings.Split(args, ",")
		file = strings.TrimSpace(parts[0])
		for _, p := range parts[1:] {
			k, v, ok := strings.Cut(strings.TrimSpace(p), ":")
			if ok && strings.EqualFold(strings.TrimSpace(k), "duration") {
				fmt.Sscanf(strings.TrimSpace(v), "%g", &dur)
			}
		}
	}
	if file == "" {
		return
	}
	if dur <= 0 {
		dur = 4.0
	}
	id := fmt.Sprintf("board-%d", len(b.elems)+1)
	e := &Element{
		ID:    id,
		Image: file,
		Fit:   "cover",
		Geom:  []float64{0, 0, float64(b.scene.Width), float64(b.scene.Height)},
		Scale: 1,
	}
	z0, z1 := 1.0, 1.05
	start := b.now
	// If another board is already active in this scene, cleanly end it right
	// as this new board cuts in so multi-board scenes play in sequence.
	for _, prev := range b.elems {
		if strings.HasPrefix(prev.ID, "board-") && len(prev.Keyframes) > 0 {
			lk := prev.Keyframes[len(prev.Keyframes)-1]
			if lk.Opacity > 0 && lk.Time <= start+0.01 {
				prev.Keyframes = append(prev.Keyframes, Keyframe{
					Time: start + 0.001, X: lk.X, Y: lk.Y, Opacity: 0, Scale: lk.Scale,
				})
			}
		}
	}
	e.Keyframes = []Keyframe{
		{Time: start, X: 0, Y: 0, Opacity: 1, Scale: &z0, Ease: "linear"},
		{Time: start + dur, X: 0, Y: 0, Opacity: 1, Scale: &z1, Ease: "linear"},
	}
	b.byID[id] = e
	b.elems = append(b.elems, e)
	b.now += dur
}

// addSFX schedules a built-in procedural sound effect or audio file at b.now.
// Syntax: [[sfx: chime]] or [[sfx: assets/door.wav vol=-6]]
func (b *sceneBuilder) addSFX(words []string) {
	if len(words) == 0 {
		return
	}
	rest, o := parseOpts(words)
	if len(rest) == 0 {
		return
	}
	gain := o.num("vol", 0)
	if gain == 0 {
		gain = o.num("gain", 0)
	}
	b.scene.SFX = append(b.scene.SFX, SFXCue{
		Time:   b.now,
		Sound:  rest[0],
		GainDB: gain,
	})
}

// applyLook sets a whole visual identity at once from looks.go.
func (b *sceneBuilder) applyLook(name string) {
	if lk, ok := findLook(name); ok {
		b.applyLookSpec(lk)
		return
	}
	fmt.Printf("  Note: unknown look %q (run `akvarelo looks` to list available looks)\n", name)
}
