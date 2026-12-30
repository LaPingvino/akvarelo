package main

// Per-finger handshape model.
//
// The first rig had ten fixed handshape categories (open flat bent
// claw curved v thumb point pinch fist). Categories cannot say what
// real handshape systems need to say: ASL A/S/T differ ONLY in where
// the thumb sits on the same fist, U/V differ only in spread, M/N
// only in how many fingers fold over the thumb, and initialized
// signs and name signs are (gloss, handshape) pairs whose handshape
// is often a manual-alphabet letter. So handshapes are now composed
// from per-finger states, and the old categories survive as named
// presets over the model -- a preset is shorthand, not a ceiling.
//
// The model is still schematic: it has no palm facing (orientation
// remains finger direction), no contact constraints, and the drawn
// shapes are a cartoon of the states, not anatomy. What it buys is
// composition and checkability: a spec either names real states or
// it is an error, and two specs are the same handshape iff their
// signatures match -- which is what makes the ASL alphabet testable
// (26 letters, 26 distinct signatures).

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Finger states for index/middle/ring/pinky.
//
//	extended  straight, raised
//	bent      flexed at the base knuckle only, tip segment straight
//	          and angled in (the hook of X)
//	curved    flexed at every joint, an arc (C-hand fingers)
//	folded    curled down onto the palm (drawn as a bump)
//	touching  tip brought to the thumb tip (F/O fingers)
//	crossed   extended, tip crossed over the neighbouring finger (R)
var signFingerStates = []string{"extended", "bent", "curved", "folded", "touching", "crossed"}

// Thumb states. The thumb carries a disproportionate share of
// handshape contrast (A/S/T on one fist), so it gets its own enum:
//
//	out         extended away from the palm (open hand, L)
//	up          extended up alongside the index (thumbs-up)
//	side        up, tight against the fist's edge (A)
//	across      laid across the front of the folded fingers (S, fist)
//	between     tip poking up between index and middle (T; also K,
//	            where the tip meets the middle finger's base)
//	touching    tip meeting a finger tip (pinch, F, O)
//	bent        hooked (claw/C thumb)
//	tucked      folded into the palm, knuckle showing low (B, E)
//	under-two   hidden under index+middle folded over it (N)
//	under-three hidden under index+middle+ring folded over it (M)
var signThumbStates = []string{"out", "up", "side", "across", "between", "touching", "bent", "tucked", "under-two", "under-three"}

// signHandSpec is one hand's shape as per-finger states. JSON form
// is the object {"index": ..., "middle": ..., "ring": ...,
// "pinky": ..., "thumb": ..., "spread": bool}; a bare string names
// a preset ("fist") and unmarshals to that preset's spec.
type signHandSpec struct {
	Index  string `json:"index"`
	Middle string `json:"middle"`
	Ring   string `json:"ring"`
	Pinky  string `json:"pinky"`
	Thumb  string `json:"thumb"`
	Spread bool   `json:"spread,omitempty"`
}

func (s *signHandSpec) UnmarshalJSON(b []byte) error {
	var name string
	if err := json.Unmarshal(b, &name); err == nil {
		p, ok := signShapePresets()[name]
		if !ok {
			return fmt.Errorf("unknown handshape preset %q", name)
		}
		*s = p
		return nil
	}
	type plain signHandSpec
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*s = signHandSpec(p)
	return s.validate()
}

func (s signHandSpec) MarshalJSON() ([]byte, error) {
	type plain signHandSpec
	return json.Marshal(plain(s))
}

func fingerStateOK(v string) bool {
	for _, st := range signFingerStates {
		if v == st {
			return true
		}
	}
	return false
}

func thumbStateOK(v string) bool {
	for _, st := range signThumbStates {
		if v == st {
			return true
		}
	}
	return false
}

// validate rejects unknown states and combinations the model calls
// impossible -- an impossible spec is a data error, never something
// to draw approximately.
func (s signHandSpec) validate() error {
	for _, f := range []struct{ name, v string }{
		{"index", s.Index}, {"middle", s.Middle}, {"ring", s.Ring}, {"pinky", s.Pinky},
	} {
		if !fingerStateOK(f.v) {
			return fmt.Errorf("handshape: unknown %s finger state %q (want one of %s)", f.name, f.v, strings.Join(signFingerStates, ", "))
		}
	}
	if !thumbStateOK(s.Thumb) {
		return fmt.Errorf("handshape: unknown thumb state %q (want one of %s)", s.Thumb, strings.Join(signThumbStates, ", "))
	}
	if s.Pinky == "crossed" || s.Ring == "crossed" {
		return fmt.Errorf("handshape: only index/middle can be crossed (R-hand), not ring/pinky")
	}
	fingers := []string{s.Index, s.Middle, s.Ring, s.Pinky}
	anyTouching, anyFolded, anyRaised := false, false, false
	for _, v := range fingers {
		switch v {
		case "touching":
			anyTouching = true
		case "folded":
			anyFolded = true
		case "extended", "bent", "curved", "crossed":
			anyRaised = true
		}
	}
	if anyTouching && s.Thumb != "touching" {
		return fmt.Errorf("handshape: a finger tip touches the thumb, so thumb must be touching, not %q", s.Thumb)
	}
	if s.Thumb == "touching" && !anyTouching && !anyFolded {
		return fmt.Errorf("handshape: thumb touching with no finger touching or folded to meet it")
	}
	if s.Thumb == "under-two" && !(s.Index == "folded" && s.Middle == "folded") {
		return fmt.Errorf("handshape: thumb under-two needs index+middle folded over it (N-hand)")
	}
	if s.Thumb == "under-three" && !(s.Index == "folded" && s.Middle == "folded" && s.Ring == "folded") {
		return fmt.Errorf("handshape: thumb under-three needs index+middle+ring folded over it (M-hand)")
	}
	if s.Spread && !anyRaised {
		return fmt.Errorf("handshape: spread with no raised finger to spread")
	}
	return nil
}

// signature is the canonical identity of a spec: two specs draw the
// same handshape iff their signatures are equal. Tests pin alphabet
// distinctness on this, so a letter silently collapsing into another
// letter fails loudly.
func (s signHandSpec) signature() string {
	sig := fmt.Sprintf("i:%s m:%s r:%s p:%s t:%s", s.Index, s.Middle, s.Ring, s.Pinky, s.Thumb)
	if s.Spread {
		sig += " spread"
	}
	return sig
}

// signShapePresets keeps the original ten renderer categories as
// named specs over the per-finger model. Lexicon poses may still
// write "flat"; new data writes specs where a category is not
// enough (initialized signs, name signs, alphabet letters).
func signShapePresets() map[string]signHandSpec {
	return map[string]signHandSpec{
		"open":   {Index: "extended", Middle: "extended", Ring: "extended", Pinky: "extended", Thumb: "out", Spread: true},
		"flat":   {Index: "extended", Middle: "extended", Ring: "extended", Pinky: "extended", Thumb: "side"},
		"bent":   {Index: "bent", Middle: "bent", Ring: "bent", Pinky: "bent", Thumb: "bent"},
		"claw":   {Index: "curved", Middle: "curved", Ring: "curved", Pinky: "curved", Thumb: "bent", Spread: true},
		"curved": {Index: "curved", Middle: "curved", Ring: "curved", Pinky: "curved", Thumb: "bent"},
		"v":      {Index: "extended", Middle: "extended", Ring: "folded", Pinky: "folded", Thumb: "across", Spread: true},
		"thumb":  {Index: "folded", Middle: "folded", Ring: "folded", Pinky: "folded", Thumb: "up"},
		"point":  {Index: "extended", Middle: "folded", Ring: "folded", Pinky: "folded", Thumb: "across"},
		"pinch":  {Index: "touching", Middle: "extended", Ring: "extended", Pinky: "extended", Thumb: "touching"},
		"fist":   {Index: "folded", Middle: "folded", Ring: "folded", Pinky: "folded", Thumb: "across"},
	}
}

func presetHandSpec(name string) (signHandSpec, bool) {
	if name == "" {
		name = "open"
	}
	s, ok := signShapePresets()[name]
	return s, ok
}

// signLetter is one manual-alphabet letter as data: a hand spec,
// the finger-direction orientation it is signed at, and an optional
// motion the static shape alone does not carry (J hooks, Z traces).
// A letter IS its spec+orientation+motion; the signature test pins
// all three.
type signLetter struct {
	Spec        signHandSpec `json:"spec"`
	Orientation float64      `json:"orientation,omitempty"` // degrees, 0 = fingers up
	Motion      string       `json:"motion,omitempty"`      // "" | hook | trace
	// Fallback marks a borrowed letter form: codified so fingerspelling
	// can render, but NOT documented for this language. Using one must
	// warn (signLexiconWarnings); it never counts as documented.
	Fallback     bool   `json:"fallback,omitempty"`
	FallbackNote string `json:"fallback_note,omitempty"`
}

func (l signLetter) signature() string {
	sig := l.Spec.signature()
	if l.Orientation != 0 {
		sig += fmt.Sprintf(" o:%.0f", l.Orientation)
	}
	if l.Motion != "" {
		sig += " motion:" + l.Motion
	}
	if l.Fallback {
		sig += " fallback"
	}
	return sig
}

// shortSignature is the sheet-display form: one letter per finger
// (e extended, b bent, c curved, f folded, t touching, x crossed),
// an abbreviated thumb, sp for spread. The full signature is the
// identity; this is just what fits under a drawn hand.
func (s signHandSpec) shortSignature() string {
	fingerAbbr := map[string]string{
		"extended": "e", "bent": "b", "curved": "c", "folded": "f", "touching": "t", "crossed": "x",
	}
	thumbAbbr := map[string]string{
		"out": "out", "up": "up", "side": "side", "across": "acr", "between": "btw",
		"touching": "tch", "bent": "bent", "tucked": "tuck", "under-two": "und2", "under-three": "und3",
	}
	out := fingerAbbr[s.Index] + fingerAbbr[s.Middle] + fingerAbbr[s.Ring] + fingerAbbr[s.Pinky] + " " + thumbAbbr[s.Thumb]
	if s.Spread {
		out += " sp"
	}
	return out
}

func (l signLetter) shortSignature() string {
	sig := l.Spec.shortSignature()
	if l.Orientation != 0 {
		sig += fmt.Sprintf(" o%.0f", l.Orientation)
	}
	if l.Motion != "" {
		sig += " " + l.Motion
	}
	if l.Fallback {
		sig += " fallback"
	}
	return sig
}

// aslManualAlphabet is the ASL one-handed manual alphabet A-Z as
// per-finger specs. These are the standard taught letter shapes,
// recorded as schematic specs (status of the ASL engine stays
// schematic-unvalidated; a Deaf signer checks renderings before
// anyone calls them correct). The classic minimal sets are the
// point: A/S/T are one fist with three thumb placements, U/V are
// spread alone, M/N are thumb depth alone, P/Q are K/G rotated,
// J/Z are shapes plus motion.
func aslManualAlphabet() map[string]signLetter {
	f, e := "folded", "extended"
	mk := func(i, m, r, p, thumb string, spread bool) signLetter {
		return signLetter{Spec: signHandSpec{Index: i, Middle: m, Ring: r, Pinky: p, Thumb: thumb, Spread: spread}}
	}
	return map[string]signLetter{
		"A": mk(f, f, f, f, "side", false),
		"B": mk(e, e, e, e, "tucked", false),
		"C": {Spec: signHandSpec{Index: "curved", Middle: "curved", Ring: "curved", Pinky: "curved", Thumb: "bent"}},
		"D": mk(e, "touching", "touching", "touching", "touching", false),
		"E": mk(f, f, f, f, "tucked", false),
		"F": mk("touching", e, e, e, "touching", true),
		"G": {Spec: signHandSpec{Index: e, Middle: f, Ring: f, Pinky: f, Thumb: "out"}, Orientation: 90},
		"H": {Spec: signHandSpec{Index: e, Middle: e, Ring: f, Pinky: f, Thumb: "tucked"}, Orientation: 90},
		"I": mk(f, f, f, e, "across", false),
		"J": {Spec: signHandSpec{Index: f, Middle: f, Ring: f, Pinky: e, Thumb: "across"}, Motion: "hook"},
		"K": mk(e, e, f, f, "between", true),
		"L": mk(e, f, f, f, "out", false),
		"M": mk(f, f, f, f, "under-three", false),
		"N": mk(f, f, f, f, "under-two", false),
		"O": mk("touching", "touching", "touching", "touching", "touching", false),
		"P": {Spec: signHandSpec{Index: e, Middle: e, Ring: f, Pinky: f, Thumb: "between", Spread: true}, Orientation: 160},
		"Q": {Spec: signHandSpec{Index: e, Middle: f, Ring: f, Pinky: f, Thumb: "out"}, Orientation: 180},
		"R": mk(e, "crossed", f, f, "across", false),
		"S": mk(f, f, f, f, "across", false),
		"T": mk(f, f, f, f, "between", false),
		"U": mk(e, e, f, f, "across", false),
		"V": mk(e, e, f, f, "across", true),
		"W": mk(e, e, e, f, "touching", true),
		"X": mk("bent", f, f, f, "across", false),
		"Y": mk(f, f, f, e, "out", false),
		"Z": {Spec: signHandSpec{Index: e, Middle: f, Ring: f, Pinky: f, Thumb: "across"}, Motion: "trace"},
	}
}

// ngtManualAlphabet codifies the letters documented in signscore
// lexicon/ngt.json (learner runs 2026-12-23..26, Global Signbank
// phonology tables, CC BY 4.0): 24 of 26 documented. #L's page is
// not public and the #R gloss does not exist in the dataset, so L
// and R are codified only as explicit FALLBACKS (Joop, 2026-12-30):
// the common French-tradition/ASL shapes (L = index up + thumb out,
// R = index+middle crossed; NGT's alphabet is French-tradition
// one-handed, so these likely fit), marked Fallback so every use
// warns and nothing counts them as documented NGT until evidence
// confirms. Specs are the schematic class-label-to-rig
// approximation shared with tools/gen-ngt-render-lexicon.py (the
// Signbank class name is a label, not a per-finger spec): most
// letters carry their own class name, but #H/#N/#U are all class N
// (index+middle together; #H fingers up, #N fingers down, observed
// in Vera de Kok's CC BY-SA 4.0 hand-alphabet video; #U palm
// orientation + supination, which the rig only approximates), #J is
// class I plus an arc (hook motion), #Q is Baby_beak_open, #X is
// 1_curved with flexion, #D/#Z are class 1 (#Z motivated-shape
// path, trace motion). Letter orientation beyond #H/#N is mostly
// unrecorded in the tables and is not claimed here.
func ngtManualAlphabet() map[string]signLetter {
	f, e := "folded", "extended"
	mk := func(i, m, r, p, thumb string, spread bool) signLetter {
		return signLetter{Spec: signHandSpec{Index: i, Middle: m, Ring: r, Pinky: p, Thumb: thumb, Spread: spread}}
	}
	two := mk(e, e, f, f, "tucked", false) // class N: index+middle together
	return map[string]signLetter{
		"A": mk(f, f, f, f, "side", false),
		"B": mk(e, e, e, e, "tucked", false),
		"C": {Spec: signHandSpec{Index: "curved", Middle: "curved", Ring: "curved", Pinky: "curved", Thumb: "bent"}},
		"D": mk(e, f, f, f, "across", false), // class 1, downwards
		"E": mk(f, f, f, f, "tucked", false),
		"F": mk("touching", e, e, e, "touching", true),
		"G": mk(e, f, f, f, "out", false),
		"H": two, // fingers up (observed)
		"I": mk(f, f, f, e, "across", false),
		"J": {Spec: signHandSpec{Index: f, Middle: f, Ring: f, Pinky: e, Thumb: "across"}, Motion: "hook"},
		"K": mk(e, e, f, f, "between", true),
		"L": {Spec: signHandSpec{Index: e, Middle: f, Ring: f, Pinky: f, Thumb: "out"},
			Fallback: true, FallbackNote: "borrowed fallback (common French-tradition/ASL L: index up + thumb out); NGT #L page not public, not documented NGT"},
		"M": mk(f, f, f, f, "under-three", false),
		"N": {Spec: two.Spec, Orientation: 180}, // fingers down (observed)
		"O": mk("touching", "touching", "touching", "touching", "touching", false),
		"P": mk(e, e, f, f, "between", true),
		"Q": mk("touching", "curved", "curved", f, "touching", false), // Baby_beak_open
		"R": {Spec: signHandSpec{Index: e, Middle: "crossed", Ring: f, Pinky: f, Thumb: "across"},
			Fallback: true, FallbackNote: "borrowed fallback (common French-tradition/ASL R: index+middle crossed); NGT #R gloss does not exist in Signbank, not documented NGT"},
		"S": mk(f, f, f, f, "across", false),
		"T": mk(f, f, f, f, "between", false),
		"U": two, // class N + palm/supination (rig approximates)
		"V": mk(e, e, f, f, "across", true),
		"W": mk(e, e, e, f, "touching", true),
		"X": mk("bent", f, f, f, "across", false), // 1_curved + flexion
		"Y": mk(f, f, f, e, "out", false),
		"Z": {Spec: signHandSpec{Index: e, Middle: f, Ring: f, Pinky: f, Thumb: "across"}, Motion: "trace"},
	}
}

// --- Drawing a hand from a spec ------------------------------------

// fingerGeom is the drawing geometry of one finger: base position
// on the palm's top edge, total length, stroke width, bump radius
// when folded, and fan (sideways lean) together vs spread.
type fingerGeom struct {
	name                 string
	baseX, baseY         float64
	length, width, foldR float64
	fanTogether, fanWide float64
}

// Bases 9.5 apart, fingers ~7 wide (padded 2026-12-30, Joop:
// filling/padding so hands read as true hands, not thin mitts):
// the gap between selected fingers (9.5 - 7.0 - outline) stays
// positive at every style, where the old 8-apart/9.4-stroked
// capsules overlapped into one mass. Folded domes padded to
// match: a folded finger is a knuckle with volume, not a bump.
var signFingers = []fingerGeom{
	{"index", -14.25, -8, 31, 7.0, 4.9, -2.5, -7},
	{"middle", -4.75, -10, 34, 7.2, 5.0, -0.8, -2.5},
	{"ring", 4.75, -10, 32, 7.0, 4.9, 0.8, 2.5},
	{"pinky", 14.25, -8, 25, 6.2, 4.4, 2.5, 7},
}

// Palm volume proxies (hand-local units), pinned by test so the
// padding round cannot silently thin back to a mitt: palm spans
// +-palmHalfWidth, wrist stub reaches palmWristY below centre.
const (
	palmHalfWidth = 21.5
	palmWristY    = 39.0
	palmTopY      = -11.0 // knuckle ridge peak
)

// thumbTouchPoint is where touching finger tips and the thumb tip
// meet, in hand-local coordinates.
var thumbTouchPoint = [2]float64{-9, -20}

func fingerStateOf(spec signHandSpec, name string) string {
	switch name {
	case "index":
		return spec.Index
	case "middle":
		return spec.Middle
	case "ring":
		return spec.Ring
	}
	return spec.Pinky
}

// writeDigit appends one solid filled-U digit. Digits draw over
// the palm (see handSpecSVGStyled), so a digit lying on the palm
// -- thumb across/tucked, between/under wedge, C/O/claw arc --
// is solid skin there, never a hollow outline loop where the
// palm fill used to cover its fill layer.
func writeDigit(digits *strings.Builder, d digitSVG) {
	digits.WriteString(string(d))
}

// digitWire is the wireframe skeleton of one digit: joint points
// (base first, tip last) plus width -- the shared definition both
// hand renderers contour from. The filled-U renderer offsets the
// centreline into a U path; the contour renderer (signcontour.go)
// unions capsules around these segments with the palm and traces
// the silhouette. One skeleton, two skins: a state change here
// moves both.
type digitWire struct {
	name      string
	state     string // finger/thumb state this wire was built from
	pts       [][2]float64
	width     float64
	folded    bool
	foldR     float64
	occlusion bool // lies over palm/neighbour: contour union alone would swallow it
}

// svg renders the wire as a solid filled U (folded: filled dome).
func (w digitWire) svg(st signStyle) digitSVG {
	if w.folded {
		return foldedSVGStyled(w.name, w.pts[0][0], w.pts[0][1], w.foldR, st)
	}
	return fingerPathSVG(w.name, w.pts, w.width, st)
}

// handWires is the full skeleton for a spec: four fingers + thumb.
func handWires(spec signHandSpec) []digitWire {
	wires := make([]digitWire, 0, 5)
	for _, g := range signFingers {
		wires = append(wires, fingerWire(g, fingerStateOf(spec, g.name), spec.Spread))
	}
	return append(wires, thumbWire(spec.Thumb, spec))
}

func fingerWire(g fingerGeom, state string, spread bool) digitWire {
	fan := g.fanTogether
	if spread {
		fan = g.fanWide
	}
	towardCentre := 1.0
	if g.baseX > 0 {
		towardCentre = -1
	}
	w := digitWire{name: g.name, state: state, width: g.width}
	switch state {
	case "extended":
		w.pts = [][2]float64{{g.baseX, g.baseY}, {g.baseX + fan*0.45, g.baseY - g.length*0.55}, {g.baseX + fan, g.baseY - g.length*0.55 - g.length*0.45 + 3}}
	case "bent": // long rise, then a hook down-in: the X
		// silhouette. Four centreline points so the hook curves
		// instead of folding the outline back on itself.
		w.pts = [][2]float64{
			{g.baseX, g.baseY},
			{g.baseX + fan*0.30, g.baseY - g.length*0.42},
			{g.baseX + fan*0.45 + towardCentre*g.length*0.04, g.baseY - g.length*0.62},
			{g.baseX + fan*0.45 + towardCentre*g.length*0.20, g.baseY - g.length*0.46},
		}
	case "curved": // every joint flexes: a three-point arc, tip
		// curling in and down past the peak -- the C silhouette,
		// no single angle anywhere
		w.pts = [][2]float64{
			{g.baseX, g.baseY},
			{g.baseX + fan*0.30, g.baseY - g.length*0.42},
			{g.baseX + fan*0.55 + towardCentre*g.length*0.08, g.baseY - g.length*0.58},
			{g.baseX + fan*0.55 + towardCentre*g.length*0.34, g.baseY - g.length*0.36},
		}
	case "crossed": // extended, tip crossed over the neighbour;
		// occlusion: the crossing must stay visible over it
		cross := towardCentre
		if g.name == "index" {
			cross = 1 // index crosses over middle, against its centre side
		}
		w.occlusion = true
		w.pts = [][2]float64{{g.baseX, g.baseY}, {g.baseX + fan*0.45, g.baseY - g.length*0.55}, {g.baseX + fan*0.45 + cross*g.length*0.48, g.baseY - g.length*0.55 - g.length*0.42}}
	case "touching": // tip arcs down toward the thumb tip, bowed
		// outward so finger + thumb + palm enclose a visible hole
		// (the ring of D / F / O) instead of two sticks meeting.
		// Tips land spread along the arc -- all four on one point
		// collapsed O into a blob.
		tip := touchTipFor(g.name)
		dx, dy := tip[0]-g.baseX, tip[1]-g.baseY
		_, _, px, py := segPerp(dx, dy)
		mx, my := g.baseX+dx*0.5, g.baseY+dy*0.5
		if px*mx+py*my < 0 { // bow away from the palm centre
			px, py = -px, -py
		}
		bow := math.Hypot(dx, dy) * 0.22
		w.pts = [][2]float64{
			{g.baseX, g.baseY},
			{mx + px*bow, my + py*bow},
			{tip[0], tip[1]},
		}
	case "folded":
		w.folded = true
		w.foldR = g.foldR
		w.pts = [][2]float64{{g.baseX, g.baseY - 1}, {g.baseX, g.baseY - 1 - g.foldR}}
	}
	return w
}

// thumbWire: every state is based at the palm heel (-11, 13) so
// the thumb reads as opposing from the heel instead of sticking
// out of the palm's side edge. under-two / under-three draw the
// thumb TIP as a narrow tapered wedge poking up between the
// folded fingers at the anatomically read gap (middle|ring for
// two, ring|pinky for three) — that wedge position is the whole
// M/N distinction, so it must not collapse back into a bump in
// the folded row. States lying on the palm front (across,
// tucked, touching) are occlusion digits: a silhouette union
// would swallow them whole.
func thumbWire(state string, spec signHandSpec) digitWire {
	w := digitWire{name: "thumb", state: state}
	seg := func(x, y, dx, dy, curlX, curlY, width float64) digitWire {
		w.width = width
		w.pts = [][2]float64{{x, y}, {x + dx, y + dy}, {x + dx + curlX, y + dy + curlY}}
		return w
	}
	switch state {
	case "out":
		return seg(-12, 13, -11, -10, -4, -8, 7.4)
	case "up":
		return seg(-13.5, 10, -2, -24, 1, -6, 7.6)
	case "side": // A: hugs the palm's front-left edge, tip at the index base
		return seg(-14, 12, -1.5, -21, 0.5, -5, 7.2)
	case "bent": // hooked arc opposing the fingers (C/claw thumb)
		w.width = 7.6
		w.pts = [][2]float64{{-11, 12}, {-16, -2}, {-10, -14}}
		return w
	case "across": // S: from the heel across the lower palm, under the bump row
		w.occlusion = true
		return seg(-13.5, 11, 10, -5, 11, -3, 8.0)
	case "touching":
		w.occlusion = true
		if spec.Pinky == "folded" && spec.Index == "extended" {
			// W: thumb meets the folded pinky across the palm front,
			// not a fourth vertical finger on the index side.
			return seg(-12, 12, 12, -8, 11, -5, 7.4)
		} // tip lands at the index touch point, bowed across the palm
		return seg(-12, 13, 4, -14, -2, -19, 7.4)
	case "between": // T: tapered tip between the index and middle bumps
		return seg(-9.5, -2, 0, -9, 0.5, -5, 6.8)
	case "tucked": // B/E: a short low capsule lying on the palm front
		w.occlusion = true
		return seg(-12, 14, 7, -1, 6, -2, 7.2)
	case "under-two": // N: tip pokes up between middle and ring
		return seg(0, 1, 0.5, -12, 0, -5, 6.4)
	case "under-three": // M: tip pokes up between ring and pinky
		return seg(9.5, 1, 0.5, -12, 0, -5, 6.4)
	}
	return w
}

// touchTipFor is where a touching finger's tip lands: spread
// along the ring arc, index nearest the thumb tip.
func touchTipFor(name string) [2]float64 {
	switch name {
	case "index":
		return [2]float64{-11, -19}
	case "middle":
		return [2]float64{-6, -22}
	case "ring":
		return [2]float64{-1, -21}
	}
	return [2]float64{3, -18} // pinky
}

// handSpecSVG draws a hand from a per-finger spec. name is the
// label recorded in data-hand-shape (a preset name, "spec", or a
// letter); the full state goes in data-hand-spec so frames can be
// audited and the alphabet test can read signatures back out of
// rendered output.
func handSpecSVG(x, y, depth float64, spec signHandSpec, name string, mirror, orientation float64) string {
	return handSpecSVGStyled(x, y, depth, spec, name, mirror, orientation, styleOrDefault(""))
}

// handSpecSVGStyled is the playground/frame renderer: the hybrid
// (signcontour.go) -- contour silhouette base carrying palm +
// extended/folded mass and webbing, filled-U occlusion digits
// over it where a minimal pair lives. Joop, 2026-12-30: "I think
// we might need a bit of both..."
func handSpecSVGStyled(x, y, depth float64, spec signHandSpec, name string, mirror, orientation float64, st signStyle) string {
	return handHybridSVGStyled(x, y, depth, spec, name, mirror, orientation, st)
}

// handFilledUSVGStyled is the pure filled-U renderer the hybrid
// replaced: palm fill + padding + five solid filled-U digits.
// Kept for the three-way comparison sheet.
func handFilledUSVGStyled(x, y, depth float64, spec signHandSpec, name string, mirror, orientation float64, st signStyle) string {
	_, _, pscale := projectSign(signPoint3{x, y, depth})
	var digits strings.Builder
	for _, w := range handWires(spec) {
		writeDigit(&digits, w.svg(st))
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<g data-hand-shape="%s" data-hand-spec="%s" data-hand-renderer="filled-u" data-orientation="%.0f" data-depth="%.2f" transform="translate(%.1f %.1f) rotate(%.1f) scale(%.2f %.2f)" stroke="%s" stroke-width="%.1f" stroke-linecap="round" fill="%s">`,
		xmlEscape(name), xmlEscape(spec.signature()), orientation, depth, x, y, orientation, mirror*1.22*pscale*st.HandScale, 1.22*pscale*st.HandScale, st.Ink, 2.1*st.OutlineScale, st.Skin)
	// Layering (filled-U round, Joop 2026-12-30: "U shape should
	// be filled"): palm fill first, then palm padding, then the
	// palm's side/bottom/wrist outline -- deliberately NOT its
	// top edge, which would draw a line across every finger
	// base -- then the solid filled-U digits over all of it.
	// Digits over palm is what makes thumb-across/tucked,
	// between/under wedges and C/O/claw arcs solid skin instead
	// of hollow outline loops (their fill layer used to sit
	// under the palm fill). Same skin fill as the palm, so a
	// digit base merges into the palm; only its contour stroke
	// shows, legs curving into the palm top edge as webbing.
	// Gaps between selected fingers stay background: nothing
	// fills between the U legs of neighbouring digits.
	//
	// Volume round (Joop, 2026-12-30: "add some filling and
	// where necessary padding to make it read more like true
	// hands"): palm widened, its top edge a knuckle ridge
	// (bumps at the finger bases, valleys between), a wrist stub
	// tapering down into the sleeve, and thenar/hypothenar/
	// knuckle padding as soft two-tone filled shapes. Padding is
	// silhouette and shade only -- crease lines, nails and wrist
	// shading lines stay banned; internal line work at signing
	// size reads as clutter, not volume.
	fmt.Fprintf(&b, `<path data-palm="1" d="M-20.5 -5 Q-22 10 -17.5 22 Q-14.5 28 -12 32 L-10.5 39 Q0 42.5 10.5 39 L12 32 Q14.5 28 17.5 22 Q22 10 20.5 -5 Q18 -9 14.25 -10 Q9.5 -7.5 4.75 -11 Q0 -8 -4.75 -11 Q-9.5 -7.5 -14.25 -10 Q-18 -9 -20.5 -5 Z" stroke="none"/>`+
		`<path data-palm-padding="thenar" d="M-18.5 4 Q-19.5 16 -12 24 Q-5 27 -2.5 18 Q-1 7 -7 0 Q-15 -3 -18.5 4 Z" fill="%s" opacity="0.30" stroke="none"/>`+
		`<path data-palm-padding="hypothenar" d="M13 0 Q19.5 4 18.5 14 Q17.5 22 12 24 Q8 19 9 9 Q10 2 13 0 Z" fill="%s" opacity="0.26" stroke="none"/>`+
		`<path data-palm-padding="knuckle" d="M-17 -6 Q0 -11 17 -6 Q17 0 0 -1 Q-17 0 -17 -6 Z" fill="%s" opacity="0.18" stroke="none"/>`+
		`<path d="M-20.5 -5 Q-22 10 -17.5 22 Q-14.5 28 -12 32 L-10.5 39 Q0 42.5 10.5 39 L12 32 Q14.5 28 17.5 22 Q22 10 20.5 -5" fill="none" stroke-width="%.1f"/>`,
		st.SkinShade, st.SkinShade, st.SkinShade, 2.1*st.OutlineScale)
	b.WriteString(digits.String())
	b.WriteString(`</g>`)
	return b.String()
}

// --- Contact sheets -------------------------------------------------

type handSheetCell struct {
	Label, Sub  string
	Spec        signHandSpec
	Name        string
	Orientation float64
	Motion      string
}

// handSheetSVG lays cells out in a grid: the hand large, its label
// and signature under it. Sheets are the visual QA surface -- the
// alphabet sheet is eyeballed letter by letter, and the signature
// printed under each hand is the state the test pinned.
func handSheetSVG(title string, cells []handSheetCell, cols int) string {
	return handSheetSVGStyled(title, cells, cols, styleOrDefault(""))
}

// handSheetSVGStyled is the sheet in one signer style, on that
// style's frame background, so hand legibility is checked where it
// will actually be read. Cell scale keeps the whole hand (fingers
// up, thumb out) inside its cell with the label clear below.
// handRenderer draws one hand in a sheet cell / frame: filled-U,
// contour and hybrid share the signature so sheets compare skins
// over one skeleton.
type handRenderer func(x, y, depth float64, spec signHandSpec, name string, mirror, orientation float64, st signStyle) string

func handSheetSVGStyled(title string, cells []handSheetCell, cols int, st signStyle) string {
	return handSheetSVGRenderer(title, cells, cols, st, handSpecSVGStyled)
}

func handSheetSVGRenderer(title string, cells []handSheetCell, cols int, st signStyle, render handRenderer) string {
	const cw, ch = 160, 208
	rows := (len(cells) + cols - 1) / cols
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d"><rect width="%d" height="%d" fill="%s"/><text x="16" y="30" font-family="sans-serif" font-size="19" font-weight="700" fill="%s">%s</text>`,
		cols*cw, rows*ch+44, cols*cw, rows*ch+44, cols*cw, rows*ch+44, st.BG, st.Ink, xmlEscape(title))
	for i, c := range cells {
		cx := float64((i%cols)*cw) + cw/2
		cy := float64((i/cols)*ch) + 44 + 82
		// Normalise by style hand scale: big-hands/high-contrast
		// hands would otherwise bury the label under the wrist.
		// The sheet compares shapes; stage size is checked live.
		cellScale := 0.95 * 1.28 / st.HandScale
		if cellScale > 0.95 {
			cellScale = 0.95
		}
		fmt.Fprintf(&b, `<g transform="translate(%.0f %.0f) scale(%.2f)">%s</g>`, cx, cy, cellScale,
			render(0, 0, 0, c.Spec, c.Name, 1, c.Orientation, st))
		if c.Motion != "" {
			// A dashed hook/trace glyph beside the hand: the letter
			// is shape + this motion, and the sheet must say so.
			fmt.Fprintf(&b, `<path d="M%.0f %.0f q10 16 -4 26 q-10 8 -20 2" fill="none" stroke="#c2543a" stroke-width="2.5" stroke-dasharray="5 4"/>`, cx+34, cy-38)
		}
		sub := c.Sub
		if sub == "" {
			sub = c.Spec.shortSignature()
		}
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" text-anchor="middle" font-family="sans-serif" font-size="17" font-weight="700" fill="%s">%s</text><text x="%.0f" y="%.0f" text-anchor="middle" font-family="monospace" font-size="8.5" fill="%s">%s</text>`,
			cx, cy+76, st.Ink, xmlEscape(c.Label), cx, cy+90, st.SubInk, xmlEscape(sub))
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// signAlphabetSheetSVG renders an engine's whole manual alphabet,
// one cell per letter, in A-Z order.
func signAlphabetSheetSVG(e signLanguageEngine) (string, error) {
	return signAlphabetSheetSVGStyled(e, styleOrDefault(""))
}

func signAlphabetSheetSVGStyled(e signLanguageEngine, st signStyle) (string, error) {
	if len(e.ManualAlphabet) == 0 {
		return "", fmt.Errorf("%s: no manual alphabet codified for %s", e.Acronym, e.Name)
	}
	letters := make([]string, 0, len(e.ManualAlphabet))
	for l := range e.ManualAlphabet {
		letters = append(letters, l)
	}
	sort.Strings(letters)
	cells := make([]handSheetCell, 0, len(letters))
	for _, l := range letters {
		def := e.ManualAlphabet[l]
		label := l
		if def.Fallback {
			label = l + "*"
		}
		cells = append(cells, handSheetCell{
			Label: label, Sub: def.shortSignature(), Spec: def.Spec,
			Name: "letter-" + l, Orientation: def.Orientation, Motion: def.Motion,
		})
	}
	return handSheetSVGStyled(e.Acronym+" manual alphabet (schematic specs, unvalidated)", cells, 7, st), nil
}

// signHandshapeSheetSVG renders the preset inventory plus the
// composite minimal pairs the per-finger model exists for: the
// A/S/T thumb triple on one fist, U vs V (spread), M vs N (thumb
// depth), F and O (touching), R (crossed).
// signHandInventorySheetSVG is the legibility test sheet: the
// handshape contrasts that must read at signing size, in one
// style. Flat vs fist variants (thumb alone), selected-finger
// counts (V/W/Y/I/L), C vs O vs claw vs bent (silhouette alone),
// point, pinch, spread-5.
func signHandInventorySheetSVG(st signStyle) string {
	return handSheetSVGStyled("Handshape inventory hybrid ("+st.Name+")", handInventoryCells(), 4, st)
}

// signHandInventorySheetRenderer is the inventory in one named
// skin, for the filled-U / contour / hybrid comparison.
func signHandInventorySheetRenderer(st signStyle, render handRenderer, label string) string {
	return handSheetSVGRenderer("Handshape inventory "+label+" ("+st.Name+")", handInventoryCells(), 4, st, render)
}

func handInventoryCells() []handSheetCell {
	alpha := aslManualAlphabet()
	presets := signShapePresets()
	var cells []handSheetCell
	for _, l := range []string{"B", "A", "S", "T", "V", "W", "Y", "I", "L", "C", "O", "X", "G", "F"} {
		def := alpha[l]
		cells = append(cells, handSheetCell{
			Label: l + "-hand", Sub: def.shortSignature(), Spec: def.Spec,
			Name: "letter-" + l, Orientation: def.Orientation, Motion: def.Motion,
		})
	}
	for _, n := range []string{"claw", "open"} {
		cells = append(cells, handSheetCell{Label: n, Spec: presets[n], Name: n})
	}
	return cells
}

func signHandshapeSheetSVG() string {
	var cells []handSheetCell
	presets := signShapePresets()
	names := []string{"open", "flat", "bent", "claw", "curved", "v", "thumb", "point", "pinch", "fist"}
	for _, n := range names {
		cells = append(cells, handSheetCell{Label: n, Spec: presets[n], Name: n})
	}
	alpha := aslManualAlphabet()
	for _, l := range []string{"A", "S", "T", "U", "V", "M", "N", "F", "O", "R"} {
		def := alpha[l]
		cells = append(cells, handSheetCell{
			Label: l + "-hand", Sub: def.shortSignature(), Spec: def.Spec,
			Name: "letter-" + l, Orientation: def.Orientation, Motion: def.Motion,
		})
	}
	return handSheetSVG("Handshapes: presets + per-finger composites (ASL letter hands)", cells, 5)
}
