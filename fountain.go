package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Minimal Fountain parser — handles scene headings, speakers, dialogue, action, parentheticals
// Esperanto scene headings: EN., EKST, EN/EKST etc.

var sceneHeadingPrefixes = []string{
	"EN.", "ENE", "EKST", "EK", "EN/EKST", "EKST/EN",
	"INT", "EXT", "EST", "INT.", "EXT.", "INT./EXT", "INT/EXT",
}

type FountainElement struct {
	Type    string // "scene", "speaker", "dialogue", "paren", "action", "empty"
	Content string
}

func parseFountain(path string) ([]FountainElement, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var elements []FountainElement
	scanner := bufio.NewScanner(f)
	var prevEmpty bool

	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r\n")
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			prevEmpty = true
			elements = append(elements, FountainElement{Type: "empty"})
			continue
		}

		// Staging note: [[directive: args]] on its own line
		if strings.HasPrefix(trimmed, "[[") && strings.HasSuffix(trimmed, "]]") {
			elements = append(elements, FountainElement{Type: "note", Content: strings.TrimSpace(trimmed[2 : len(trimmed)-2])})
			prevEmpty = false
			continue
		}

		// Scene heading: starts with known prefix or forced with "."
		if strings.HasPrefix(trimmed, ".") && len(trimmed) > 1 && trimmed[1] != '.' {
			elements = append(elements, FountainElement{Type: "scene", Content: trimmed[1:]})
			prevEmpty = false
			continue
		}

		upper := strings.ToUpper(trimmed)
		isSceneHeading := false
		for _, prefix := range sceneHeadingPrefixes {
			if strings.HasPrefix(upper, prefix) {
				rest := strings.TrimPrefix(upper, prefix)
				if rest == "" || rest[0] == ' ' || rest[0] == '.' {
					isSceneHeading = true
					break
				}
			}
		}
		if isSceneHeading {
			elements = append(elements, FountainElement{Type: "scene", Content: trimmed})
			prevEmpty = false
			continue
		}

		// Parenthetical
		if strings.HasPrefix(trimmed, "(") && strings.HasSuffix(trimmed, ")") {
			elements = append(elements, FountainElement{Type: "paren", Content: trimmed})
			prevEmpty = false
			continue
		}

		// Speaker: ALL CAPS on its own line, preceded by empty line
		if prevEmpty && isAllCaps(trimmed) && len(trimmed) > 1 {
			elements = append(elements, FountainElement{Type: "speaker", Content: trimmed})
			prevEmpty = false
			continue
		}

		// Check if previous element was speaker or dialogue — then this is dialogue
		if len(elements) > 0 {
			prev := elements[len(elements)-1]
			if prev.Type == "speaker" || prev.Type == "dialogue" || prev.Type == "paren" {
				elements = append(elements, FountainElement{Type: "dialogue", Content: trimmed})
				prevEmpty = false
				continue
			}
		}

		// Otherwise it's action
		elements = append(elements, FountainElement{Type: "action", Content: trimmed})
		prevEmpty = false
	}

	return elements, scanner.Err()
}

var capsRe = regexp.MustCompile(`^[A-ZĈĜĤĴŜŬ\s,.!?\-']+$`)

func isAllCaps(s string) bool {
	return capsRe.MatchString(s) && strings.ToUpper(s) == s
}

// Split fountain elements into scenes
type FountainScene struct {
	Heading  string
	Elements []FountainElement
}

func splitIntoScenes(elements []FountainElement) []FountainScene {
	var scenes []FountainScene
	var current *FountainScene

	for _, el := range elements {
		if el.Type == "scene" {
			if current != nil {
				scenes = append(scenes, *current)
			}
			current = &FountainScene{Heading: el.Content}
			continue
		}
		if current != nil {
			current.Elements = append(current.Elements, el)
		}
	}
	if current != nil {
		scenes = append(scenes, *current)
	}
	return scenes
}

// ---- Character registry: match speaker names against the project's
// character files (id or name, case-insensitive) --------------------

type charRegistry struct {
	byKey map[string]string // uppercased id/name → character ID
}

func loadCharRegistry(charDir string) *charRegistry {
	reg := &charRegistry{byKey: map[string]string{}}
	chars, err := loadAllCharacters(charDir)
	if err != nil {
		return reg
	}
	// Names first (first-come wins), then ids — an id key must always
	// beat a display-name key, so "ana_old" (name: Ana) can
	// never hijack the speaker ANA from the character "ana".
	for _, ch := range chars {
		key := strings.ToUpper(ch.Name)
		if _, taken := reg.byKey[key]; !taken {
			reg.byKey[key] = ch.ID
		}
	}
	for _, ch := range chars {
		reg.byKey[strings.ToUpper(ch.ID)] = ch.ID
	}
	return reg
}

func (r *charRegistry) match(speaker string) string {
	key := strings.ToUpper(strings.TrimSpace(speaker))
	// strip parentheticals like "ANA (V.O.)"
	if i := strings.Index(key, "("); i > 0 {
		key = strings.TrimSpace(key[:i])
	}
	if id, ok := r.byKey[key]; ok {
		return id
	}
	// Narration falls back to the narrator character if present
	if strings.Contains(key, "RAKONT") {
		if id, ok := r.byKey["NARRATOR"]; ok {
			return id
		}
	}
	return ""
}

// ---- Staging directives (Esperanto) --------------------------------
//
//   [[scenejo: chambro]]                      set background
//   [[stilo: dream]]                          visual style
//   [[fono: #223344]]                         background color
//   [[rolulo: ANA ĉe 0.35 sidas]]             place a character
//   [[eniras: BOB de maldekstre al 0.55 dum 4]]  entrance, now
//   [[foriras: BOB al dekstre dum 3]]         exit, now
//   [[paŭzo: 2]]                              hold a beat (seconds)
//   [[titolkarto: PROVERBO | subtitolo]]      standalone title card
//
// Positions: maldekstre, mezmaldekstre, centre, mezdekstre, dekstre,
// or a fraction of the width like 0.35.
// Poses: sidas, staras, fumas, gestas, kuŝas, kuras. Extra words:
// spegulita (flip), skalo=1.5, alto=0.88 (floor line as height fraction).

var namedPositions = map[string]float64{
	"maldekstre":    0.18,
	"mezmaldekstre": 0.35,
	"centre":        0.5,
	"mezdekstre":    0.65,
	"dekstre":       0.82,
}

var poseWords = map[string]string{
	"sidas":  "sitting",
	"staras": "standing",
	"fumas":  "smoking",
	"gestas": "gesturing",
	"kuŝas":  "lying",
	"kusxas": "lying",
	"kuras":  "running",
}

func parsePosition(word string, width float64) (float64, bool) {
	if p, ok := namedPositions[strings.ToLower(word)]; ok {
		return p * width, true
	}
	var f float64
	if n, err := fmt.Sscanf(word, "%g", &f); n == 1 && err == nil && f >= 0 && f <= 1 {
		return f * width, true
	}
	return 0, false
}

// sceneBuilder accumulates a scene as fountain elements stream through.
// elems is the render list (in creation order); byID binds a speaker
// name to its CURRENT element (pose swaps rebind to a fresh element).
type sceneBuilder struct {
	scene  Scene
	reg    *charRegistry
	now    float64
	elems  []*Element
	byID   map[string]*Element
	warned map[string]bool
	// palette maps names to colours, so a screenplay says color=prefix
	// rather than repeating a hex code forty times.
	palette map[string]string
}

func newSceneBuilder(heading string, reg *charRegistry) *sceneBuilder {
	return &sceneBuilder{
		scene: Scene{
			Title:      heading,
			Width:      1920,
			Height:     1080,
			FPS:        24,
			Background: "#e8dcc8",
			FadeIn:     0.4,
			FadeOut:    0.4,
		},
		reg:     reg,
		now:     1.0,
		byID:    map[string]*Element{},
		warned:  map[string]bool{},
		palette: map[string]string{},
	}
}

// floorY computes the Y for a character's canvas center so its feet
// (canvas GROUND, 365 of 400) rest on the floor line.
func (b *sceneBuilder) floorY(scale, floorFrac float64) float64 {
	floor := float64(b.scene.Height) * floorFrac
	return floor - (365-200)*scale
}

func (b *sceneBuilder) getElement(id string) *Element {
	return b.byID[id]
}

func (b *sceneBuilder) addElement(id, charID string) *Element {
	e := &Element{ID: id, Character: charID, Pose: "standing", Scale: 1.5}
	b.byID[id] = e
	b.elems = append(b.elems, e)
	return e
}

// ensureSpeaker auto-places a speaking character that has no [[rolulo]].
func (b *sceneBuilder) ensureSpeaker(speaker string) *Element {
	id := strings.ToLower(strings.TrimSpace(speaker))
	if i := strings.Index(id, "("); i > 0 {
		id = strings.TrimSpace(id[:i])
	}
	// "FRANK POTTER" and "FRANK_POTTER" are the same element
	id = strings.ReplaceAll(id, " ", "_")
	// A narrator is deliberately nobody: the line is spoken, but there is no
	// one on the stage saying it. Returning nil leaves the subtitle
	// unattributed, which is exactly what routes it to the narrator voice.
	if isNarrator(id) {
		return nil
	}
	if e := b.getElement(id); e != nil {
		return e
	}
	charID := b.reg.match(speaker)
	if charID == "" {
		if !b.warned[speaker] {
			fmt.Printf("  Note: no character matches speaker %q (voice only)\n", speaker)
			b.warned[speaker] = true
		}
		return nil
	}
	e := b.addElement(id, charID)
	// Alternate left/right, facing inward
	n := len(b.elems) - 1
	x := 0.33 * float64(b.scene.Width)
	if n%2 == 1 {
		x = 0.67 * float64(b.scene.Width)
		e.Flip = true
	}
	e.Keyframes = []Keyframe{{Time: 0, X: x, Y: b.floorY(e.Scale, 0.88), Opacity: 1}}
	return e
}

func (b *sceneBuilder) directive(content string) *Scene {
	name, args, _ := strings.Cut(content, ":")
	name = strings.ToLower(strings.TrimSpace(name))
	args = strings.TrimSpace(args)
	words := strings.Fields(args)

	switch name {
	case "scenejo":
		parts := strings.SplitN(args, ",", 2)
		b.scene.Set = strings.TrimSpace(parts[0])
		if len(parts) > 1 {
			if b.scene.SetParams == nil {
				b.scene.SetParams = map[string]string{}
			}
			for _, kv := range strings.Split(parts[1], ",") {
				if k, v, ok := strings.Cut(kv, "="); ok {
					b.scene.SetParams[strings.TrimSpace(k)] = strings.TrimSpace(v)
				}
			}
		}
	case "stilo":
		b.scene.Style = args
	case "tremolo":
		// [[tremolo: 4.5]] — emotion dial: override the scene's wobble
		// amount on top of its style (fear/cold/drink; <1 = eerie calm)
		base := b.scene.Style
		if base == "" {
			base = "sketch"
		}
		if i := strings.Index(base, "@"); i >= 0 {
			base = base[:i]
		}
		b.scene.Style = base + "@" + args
	case "panoramo":
		// [[panoramo: -120 120]] — slow horizontal camera drift (px)
		var from, to float64
		if n, _ := fmt.Sscanf(args, "%g %g", &from, &to); n == 2 {
			b.scene.Pan = []float64{from, to}
		}
	case "fono":
		b.scene.Background = args
	case "paŭzo", "pauzo", "pauxzo":
		var f float64
		fmt.Sscanf(args, "%g", &f)
		b.now += f
	case "rolulo":
		if len(words) < 1 {
			return nil
		}
		b.placeCharacter(words)
	case "aĵo", "ajho", "ajxo":
		if len(words) < 1 {
			return nil
		}
		b.placeProp(words)
	case "eniras":
		b.entrance(words)
	case "foriras":
		b.exit(words)
	case "malaperas":
		// vanish in place (props and characters): quick fade-out
		if len(words) >= 1 {
			id := strings.ToLower(words[0])
			e := b.getElement(id)
			if e == nil {
				e = b.getElement("prop-" + id)
			}
			if e != nil && len(e.Keyframes) > 0 {
				last := e.Keyframes[len(e.Keyframes)-1]
				e.Keyframes = append(e.Keyframes,
					Keyframe{Time: b.now, X: last.X, Y: last.Y, Opacity: last.Opacity},
					Keyframe{Time: b.now + 0.3, X: last.X, Y: last.Y, Opacity: 0})
			}
		}
	case "titolkarto":
		text, sub, _ := strings.Cut(args, "|")
		return &Scene{
			Width: 1920, Height: 1080, FPS: 24,
			DurationSeconds: 4.5,
			Background:      "#e8dcc8",
			Set:             "titolkarto",
			TitleCard:       strings.TrimSpace(text),
			TitleSub:        strings.TrimSpace(sub),
			Title:           strings.TrimSpace(text),
			FadeIn:          0.6,
			FadeOut:         0.6,
		}
	default:
		// Explainer vocabulary (explainscript.go): camera, shapes, labels.
		if !b.explainDirective(name, args, words) {
			fmt.Printf("  Note: unknown directive %q\n", name)
		}
	}
	return nil
}

// placeCharacter: NOMO [ĉe POS] [poses...] [skalo=N] [alto=F] [spegulita]
func (b *sceneBuilder) placeCharacter(words []string) {
	speaker := words[0]
	id := strings.ToLower(speaker)
	charID := b.reg.match(speaker)
	if charID == "" {
		fmt.Printf("  Warning: rolulo %q: no matching character\n", speaker)
		return
	}
	e := b.getElement(id)
	if e == nil {
		e = b.addElement(id, charID)
	}
	scale := e.Scale
	if scale == 0 {
		scale = 1.5
	}
	floorFrac := 0.88
	x := 0.5 * float64(b.scene.Width)
	posGiven := false
	var poses []string
	flip := e.Flip

	for i := 1; i < len(words); i++ {
		w := strings.ToLower(words[i])
		switch {
		case w == "ĉe" || w == "cxe" || w == "che":
			if i+1 < len(words) {
				if px, ok := parsePosition(words[i+1], float64(b.scene.Width)); ok {
					x = px
					posGiven = true
					i++
				}
			}
		case w == "spegulita":
			flip = true
		case strings.HasPrefix(w, "skalo="):
			fmt.Sscanf(strings.TrimPrefix(w, "skalo="), "%g", &scale)
		case strings.HasPrefix(w, "alto="):
			fmt.Sscanf(strings.TrimPrefix(w, "alto="), "%g", &floorFrac)
		default:
			if p, ok := poseWords[w]; ok {
				poses = append(poses, p)
			} else if px, ok := parsePosition(w, float64(b.scene.Width)); ok {
				x = px
				posGiven = true
			}
		}
	}
	newPose := e.Pose
	if len(poses) > 0 {
		newPose = strings.Join(poses, "-")
	}

	// Pose change mid-scene: hard-cut swap to a fresh element (the boil
	// makes the pop read as intentional hand-drawn animation)
	if len(e.Keyframes) > 0 && newPose != e.Pose {
		last := e.Keyframes[len(e.Keyframes)-1]
		e.Keyframes = append(e.Keyframes,
			Keyframe{Time: b.now, X: last.X, Y: last.Y, Opacity: last.Opacity},
			Keyframe{Time: b.now + 0.05, X: last.X, Y: last.Y, Opacity: 0})
		if !posGiven {
			x = last.X
		}
		e2 := &Element{ID: fmt.Sprintf("%s%d", id, len(b.elems)+1), Character: charID, Pose: newPose, Scale: scale, Flip: flip}
		e2.Keyframes = []Keyframe{{Time: b.now + 0.05, X: x, Y: b.floorY(scale, floorFrac), Opacity: 1}}
		b.byID[id] = e2 // future speaker references hit the new pose
		b.elems = append(b.elems, e2)
		return
	}

	e.Pose = newPose
	e.Scale = scale
	e.Flip = flip
	t := 0.0
	if len(e.Keyframes) > 0 {
		// Repositioning mid-scene: hold at the old spot, then glide over
		last := e.Keyframes[len(e.Keyframes)-1]
		holdT := b.now - 1.2
		if holdT < last.Time {
			holdT = last.Time
		}
		e.Keyframes = append(e.Keyframes, Keyframe{Time: holdT, X: last.X, Y: last.Y, Opacity: last.Opacity})
		t = b.now
	}
	e.Keyframes = append(e.Keyframes, Keyframe{Time: t, X: x, Y: b.floorY(scale, floorFrac), Opacity: 1})
}

// placeProp: NOMO [ĉe X Y] [skalo=N] [key=value ...]
// Places a lua/props/ script as a static overlay element.
func (b *sceneBuilder) placeProp(words []string) {
	name := strings.ToLower(words[0])
	id := "prop-" + name
	e := b.getElement(id)
	if e == nil {
		e = &Element{ID: id, Script: name, Scale: 1.0, Canvas: []int{400, 400}}
		b.byID[id] = e
		b.elems = append(b.elems, e)
	}
	x := 0.5 * float64(b.scene.Width)
	y := 0.5 * float64(b.scene.Height)
	fromNow := false
	var coords []float64
	for i := 1; i < len(words); i++ {
		w := strings.ToLower(words[i])
		switch {
		case w == "ĉe" || w == "cxe" || w == "che":
			// coordinates follow
		case w == "ekde=nun":
			fromNow = true // timed entry: appear at this timeline moment
		case strings.HasPrefix(w, "skalo="):
			fmt.Sscanf(strings.TrimPrefix(w, "skalo="), "%g", &e.Scale)
		case strings.Contains(w, "="):
			if k, v, ok := strings.Cut(w, "="); ok {
				if e.Params == nil {
					e.Params = map[string]string{}
				}
				e.Params[k] = v
			}
		default:
			var f float64
			if n, err := fmt.Sscanf(w, "%g", &f); n == 1 && err == nil {
				coords = append(coords, f)
			}
		}
	}
	if len(coords) > 0 {
		x = coords[0] * float64(b.scene.Width)
	}
	if len(coords) > 1 {
		y = coords[1] * float64(b.scene.Height)
	}
	t := 0.0
	if len(e.Keyframes) > 0 || fromNow {
		t = b.now
	}
	e.Keyframes = append(e.Keyframes, Keyframe{Time: t, X: x, Y: y, Opacity: 1})
}

// entrance: NOMO de maldekstre al POS [dum N]
func (b *sceneBuilder) entrance(words []string) {
	if len(words) < 1 {
		return
	}
	speaker := words[0]
	id := strings.ToLower(speaker)
	charID := b.reg.match(speaker)
	if charID == "" {
		fmt.Printf("  Warning: eniras %q: no matching character\n", speaker)
		return
	}
	e := b.getElement(id)
	if e == nil {
		e = b.addElement(id, charID)
		e.Scale = 1.2
	}
	fromX := -150.0
	toX := 0.5 * float64(b.scene.Width)
	dur := 3.0
	for i := 1; i < len(words); i++ {
		w := strings.ToLower(words[i])
		switch w {
		case "de":
			if i+1 < len(words) {
				if strings.HasPrefix(strings.ToLower(words[i+1]), "dekstr") {
					fromX = float64(b.scene.Width) + 150
				}
				i++
			}
		case "al":
			if i+1 < len(words) {
				if px, ok := parsePosition(words[i+1], float64(b.scene.Width)); ok {
					toX = px
				}
				i++
			}
		case "dum":
			if i+1 < len(words) {
				fmt.Sscanf(strings.TrimSuffix(words[i+1], "s"), "%g", &dur)
				i++
			}
		default:
			if strings.HasPrefix(w, "skalo=") {
				fmt.Sscanf(strings.TrimPrefix(w, "skalo="), "%g", &e.Scale)
			}
		}
	}
	if fromX > toX {
		e.Flip = true // entering from the right, face left
	}
	y := b.floorY(e.Scale, 0.88)
	e.Keyframes = append(e.Keyframes,
		Keyframe{Time: b.now, X: fromX, Y: y, Opacity: 1},
		Keyframe{Time: b.now + dur, X: toX, Y: y, Opacity: 1})
	b.now += dur
}

// exit: NOMO al maldekstre|dekstre [dum N]
func (b *sceneBuilder) exit(words []string) {
	if len(words) < 1 {
		return
	}
	id := strings.ToLower(words[0])
	e := b.getElement(id)
	if e == nil || len(e.Keyframes) == 0 {
		return
	}
	toX := -150.0
	dur := 3.0
	for i := 1; i < len(words); i++ {
		w := strings.ToLower(words[i])
		if strings.HasPrefix(w, "dekstr") {
			toX = float64(b.scene.Width) + 150
		}
		if w == "dum" && i+1 < len(words) {
			fmt.Sscanf(strings.TrimSuffix(words[i+1], "s"), "%g", &dur)
		}
	}
	last := e.Keyframes[len(e.Keyframes)-1]
	e.Keyframes = append(e.Keyframes,
		Keyframe{Time: b.now, X: last.X, Y: last.Y, Opacity: 1},
		Keyframe{Time: b.now + dur, X: toX, Y: last.Y, Opacity: 1})
	b.now += dur
}

// subDuration: reading-speed based (~18 chars/sec, clamped).
func subDuration(text string) float64 {
	d := 1.6 + 0.055*float64(len([]rune(text)))
	if d < 2.2 {
		d = 2.2
	}
	if d > 7.0 {
		d = 7.0
	}
	return d
}

// splitSpoken separates a line's written form from its spoken form.
//
// Notation is unreadable aloud: a synthesizer given "2001:db8::/32" says
// "colonslash", and "IPv6" comes out as "ipv six". But the viewer must see
// the notation, because the notation is the subject. {written|spoken} marks
// the places where the two have to differ, token by token, so the rest of
// the line stays a single piece of writing.
//
//	Every link gets a {/64|slash sixty-four}.
//	→ read:   Every link gets a /64.
//	→ spoken: Every link gets a slash sixty-four.
func splitSpoken(line string) (written, spoken string) {
	var w, s strings.Builder
	for {
		open := strings.Index(line, "{")
		if open < 0 {
			break
		}
		close := strings.Index(line[open:], "}")
		if close < 0 {
			break
		}
		close += open
		inner := line[open+1 : close]
		lhs, rhs, ok := strings.Cut(inner, "|")
		if !ok {
			lhs, rhs = inner, inner
		}
		w.WriteString(line[:open] + lhs)
		s.WriteString(line[:open] + rhs)
		line = line[close+1:]
	}
	w.WriteString(line)
	s.WriteString(line)
	return strings.TrimSpace(w.String()), strings.TrimSpace(s.String())
}

// isNarrator reports whether a speaker name means "the narrator" rather than
// a character standing somewhere.
func isNarrator(id string) bool {
	switch id {
	case "narrator", "rakontanto", "voĉo", "vocho", "voice", "vo":
		return true
	}
	return false
}

// Convert one fountain scene into scene JSONs (title cards split out).
func fountainSceneToScenes(fs FountainScene, reg *charRegistry, defaultLook, defaultDataPath string) []Scene {
	b := newSceneBuilder(fs.Heading, reg)
	if defaultLook != "" {
		b.applyLook(defaultLook)
	}
	if defaultDataPath != "" {
		b.scene.DataPath = defaultDataPath
	}
	var before, after []Scene
	hasContent := false
	var currentSpeaker string

	for _, el := range fs.Elements {
		switch el.Type {
		case "note":
			if tc := b.directive(el.Content); tc != nil {
				if hasContent {
					after = append(after, *tc)
				} else {
					before = append(before, *tc)
				}
			}
		case "speaker":
			currentSpeaker = el.Content
			b.ensureSpeaker(currentSpeaker)
		case "dialogue":
			written, spoken := splitSpoken(el.Content)
			dur := subDuration(spoken)
			sub := Sub{Time: b.now, Duration: dur, Text: written}
			if spoken != written {
				sub.Say = spoken
			}
			if e := b.ensureSpeaker(currentSpeaker); e != nil {
				sub.Speaker = e.ID
			}
			b.scene.Subtitles = append(b.scene.Subtitles, sub)
			b.now += dur + 0.4
			hasContent = true
		case "action":
			b.now += 1.5
		case "paren":
			b.now += 0.4
		}
	}

	b.scene.DurationSeconds = b.now + 1.2
	if b.scene.DurationSeconds < 5 {
		b.scene.DurationSeconds = 5
	}
	// Emit foreground elements first, then full-frame [[board:]] plates last
	// (video.go draws Elements in reverse order, so later elements sit behind).
	for _, e := range b.elems {
		if !strings.HasPrefix(e.ID, "board-") {
			b.scene.Elements = append(b.scene.Elements, *e)
		}
	}
	for _, e := range b.elems {
		if strings.HasPrefix(e.ID, "board-") {
			b.scene.Elements = append(b.scene.Elements, *e)
		}
	}
	out := append(before, b.scene)
	return append(out, after...)
}

// Process a fountain file: parse, split into scenes, write scene JSONs
func processFountain(fountainPath, scenesDir, charDir string) error {
	elements, err := parseFountain(fountainPath)
	if err != nil {
		return fmt.Errorf("parsing fountain: %w", err)
	}

	reg := loadCharRegistry(charDir)
	fscenes := splitIntoScenes(elements)

	// Leading title cards and file-level defaults ([[look:]], [[dataPath:]])
	// before the first scene heading.
	var all []Scene
	var defaultLook, defaultDataPath string
	for _, el := range elements {
		if el.Type == "scene" {
			break
		}
		if el.Type == "note" {
			name, args, _ := strings.Cut(el.Content, ":")
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "look", "aspekto":
				defaultLook = strings.TrimSpace(args)
				continue
			case "datapath":
				defaultDataPath = strings.TrimSpace(args)
				continue
			}
			tmp := newSceneBuilder("", reg)
			if tc := tmp.directive(el.Content); tc != nil {
				all = append(all, *tc)
			}
		}
	}

	fmt.Printf("Found %d scenes in %s\n", len(fscenes), fountainPath)
	for _, fs := range fscenes {
		all = append(all, fountainSceneToScenes(fs, reg, defaultLook, defaultDataPath)...)
	}

	// Scene IDs are namespaced by the fountain filename (ep01.fountain →
	// ep01-001…) so many episodes can share one project. A language tag
	// in the filename (ep01.eo.fountain — lexington auto-detects the
	// scene-header set from it) is not part of the episode name.
	prefix := strings.TrimSuffix(filepath.Base(fountainPath), ".fountain")
	if i := strings.LastIndex(prefix, "."); i >= 0 {
		prefix = prefix[:i]
	}

	// Clear this episode's previous scenes so removed scenes don't linger
	if old, err := filepath.Glob(filepath.Join(scenesDir, prefix+"-*.json")); err == nil {
		for _, f := range old {
			os.Remove(f)
		}
	}

	os.MkdirAll(scenesDir, 0755)
	for i := range all {
		all[i].ID = fmt.Sprintf("%s-%03d", prefix, i+1)
		data, err := json.MarshalIndent(all[i], "", "  ")
		if err != nil {
			return fmt.Errorf("marshaling scene %d: %w", i, err)
		}
		outFile := filepath.Join(scenesDir, all[i].ID+".json")
		if err := os.WriteFile(outFile, data, 0644); err != nil {
			return fmt.Errorf("writing %s: %w", outFile, err)
		}
		kind := ""
		if all[i].TitleCard != "" {
			kind = " [titolkarto]"
		}
		fmt.Printf("  %s: %s (%.0fs, %d subtitles)%s\n", all[i].ID, all[i].Title, all[i].DurationSeconds, len(all[i].Subtitles), kind)
	}
	return nil
}
