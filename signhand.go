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

var signFingers = []fingerGeom{
	{"index", -12, -8, 30, 6.0, 5.4, -1.5, -6},
	{"middle", -4, -10, 33, 6.2, 5.6, 0, -2},
	{"ring", 4, -10, 31, 6.0, 5.4, 0.5, 2},
	{"pinky", 12, -8, 24, 5.4, 4.9, 2, 6},
}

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

// drawFinger renders one non-thumb finger in the given state.
// front collects the parts drawn over the palm (folded bumps).
func drawFinger(g fingerGeom, state string, spread bool, back, front *strings.Builder) {
	drawFingerStyled(g, state, spread, back, front, styleOrDefault(""))
}

func drawFingerStyled(g fingerGeom, state string, spread bool, back, front *strings.Builder, st signStyle) {
	fan := g.fanTogether
	if spread {
		fan = g.fanWide
	}
	towardCentre := 1.0
	if g.baseX > 0 {
		towardCentre = -1
	}
	switch state {
	case "extended":
		back.WriteString(fingerSVGStyled(g.name, g.baseX, g.baseY, fan*0.45, -g.length*0.55, fan*0.55, -g.length*0.45+3, g.width, st))
	case "bent": // base knuckle flexes, tip segment angles down-in
		back.WriteString(fingerSVGStyled(g.name, g.baseX, g.baseY, fan*0.30, -g.length*0.58, towardCentre*g.length*0.18, g.length*0.30, g.width, st))
	case "curved": // every joint flexes: tips curl down, barely inward
		back.WriteString(fingerSVGStyled(g.name, g.baseX, g.baseY, fan*0.30, -g.length*0.40, towardCentre*g.length*0.16, g.length*0.34, g.width, st))
	case "crossed": // extended, tip crossed over the neighbour
		cross := towardCentre
		if g.name == "index" {
			cross = 1 // index crosses over middle, against its centre side
		}
		back.WriteString(fingerSVGStyled(g.name, g.baseX, g.baseY, fan*0.45, -g.length*0.55, cross*g.length*0.48, -g.length*0.42, g.width, st))
	case "touching": // tip arcs down to the thumb tip point, bowed
		// outward so finger + thumb + palm enclose a visible hole
		// (the ring of D / F / O) instead of two sticks meeting.
		dx, dy := thumbTouchPoint[0]-g.baseX, thumbTouchPoint[1]-g.baseY
		_, _, px, py := segPerp(dx, dy)
		mx, my := g.baseX+dx*0.5, g.baseY+dy*0.5
		if px*mx+py*my < 0 { // bow away from the palm centre
			px, py = -px, -py
		}
		bow := math.Hypot(dx, dy) * 0.16
		back.WriteString(fingerSVGStyled(g.name, g.baseX, g.baseY, dx*0.5+px*bow, dy*0.5+py*bow, dx*0.5-px*bow, dy*0.5-py*bow, g.width, st))
	case "folded":
		front.WriteString(foldedSVGStyled(g.name, g.baseX, g.baseY+3, g.foldR, st))
	}
}

// drawThumb renders the thumb in its state. Every state is based
// at the palm heel (-11, 13) so the thumb reads as opposing from
// the heel instead of sticking out of the palm's side edge. Layer
// is part of the state's meaning: out reaches clear behind the
// palm's silhouette; up / side / bent lie along the palm's front
// edge; across / touching / tucked / between / under-* live on the
// palm's front. under-two / under-three draw the thumb TIP as a
// narrow tapered wedge poking up between the folded fingers at the
// anatomically read gap (middle|ring for two, ring|pinky for
// three) — that wedge position is the whole M/N distinction, so it
// must not collapse back into a bump in the folded row.
func drawThumb(state string, back, front *strings.Builder) {
	drawThumbStyled(state, back, front, styleOrDefault(""))
}

func drawThumbStyled(state string, back, front *strings.Builder, st signStyle) {
	switch state {
	case "out":
		back.WriteString(fingerSVGStyled("thumb", -11, 13, -11, -10, -4, -8, 7.0, st))
	case "up":
		front.WriteString(fingerSVGStyled("thumb", -12, 10, -2, -24, 1, -6, 7.4, st))
	case "side": // A: hugs the palm's front-left edge, tip at the index base
		front.WriteString(fingerSVGStyled("thumb", -12.5, 12, -1.5, -21, 0.5, -5, 7.0, st))
	case "bent":
		front.WriteString(fingerSVGStyled("thumb", -11, 12, -6, -6, 7, -8, 6.8, st))
	case "across": // S: from the heel across the lower palm, under the bump row
		front.WriteString(fingerSVGStyled("thumb", -12, 11, 11, -6, 12, -3, 7.2, st))
	case "touching": // tip lands exactly on thumbTouchPoint, bowed across the palm
		front.WriteString(fingerSVGStyled("thumb", -11, 13, 4, -14, -2, -19, 7.2, st))
	case "between": // T: tapered tip between the index and middle bumps
		front.WriteString(fingerSVGStyled("thumb", -7, -2, 0, -8, 0.5, -4, 6.4, st))
	case "tucked": // B/E: a short low capsule lying on the palm front
		front.WriteString(fingerSVGStyled("thumb", -11, 14, 8, -1, 7, -2, 6.2, st))
	case "under-two": // N: tip pokes up between middle and ring
		front.WriteString(fingerSVGStyled("thumb", 0, 1, 0.5, -11, 0, -4.5, 5.6, st))
	case "under-three": // M: tip pokes up between ring and pinky
		front.WriteString(fingerSVGStyled("thumb", 7, 1, 0.5, -11, 0, -4.5, 5.6, st))
	}
}

// handSpecSVG draws a hand from a per-finger spec. name is the
// label recorded in data-hand-shape (a preset name, "spec", or a
// letter); the full state goes in data-hand-spec so frames can be
// audited and the alphabet test can read signatures back out of
// rendered output.
func handSpecSVG(x, y, depth float64, spec signHandSpec, name string, mirror, orientation float64) string {
	return handSpecSVGStyled(x, y, depth, spec, name, mirror, orientation, styleOrDefault(""))
}

func handSpecSVGStyled(x, y, depth float64, spec signHandSpec, name string, mirror, orientation float64, st signStyle) string {
	_, _, pscale := projectSign(signPoint3{x, y, depth})
	var back, front strings.Builder
	for _, g := range signFingers {
		drawFingerStyled(g, fingerStateOf(spec, g.name), spec.Spread, &back, &front, st)
	}
	drawThumbStyled(spec.Thumb, &back, &front, st)
	var b strings.Builder
	fmt.Fprintf(&b, `<g data-hand-shape="%s" data-hand-spec="%s" data-orientation="%.0f" data-depth="%.2f" transform="translate(%.1f %.1f) rotate(%.1f) scale(%.2f %.2f)" stroke="%s" stroke-width="%.1f" stroke-linecap="round" fill="%s">`,
		xmlEscape(name), xmlEscape(spec.signature()), orientation, depth, x, y, orientation, mirror*1.22*pscale*st.HandScale, 1.22*pscale*st.HandScale, st.Ink, 3*st.OutlineScale, st.Skin)
	b.WriteString(back.String())
	// Palm over the finger bases, then its volume cues: a soft
	// thenar (thumb-heel) mound on the thumb side and two crease
	// lines, then the front layer (folded domes and the thumb
	// states that live on the palm).
	fmt.Fprintf(&b, `<path d="M-17 -5 Q-18 9 -11 21 Q0 27 11 21 Q18 9 17 -5 Q8 -12 0 -12 Q-8 -12 -17 -5 Z" stroke-width="%.1f"/>`, 3*st.OutlineScale)
	fmt.Fprintf(&b, `<path d="M-14.5 -1 Q-15.5 11 -8.5 17.5 Q-1.5 12.5 -2.5 1.5 Q-6 -4 -14.5 -1 Z" fill="%s" stroke="none" opacity="0.6"/>`, st.SkinShade)
	fmt.Fprintf(&b, `<path data-palm-crease="1" d="M-11 0 Q0 6 11 -1" fill="none" stroke="%s" stroke-width="2.4"/>`, st.Crease)
	fmt.Fprintf(&b, `<path d="M-10 10 Q0.5 15 10.5 9" fill="none" stroke="%s" stroke-width="2" opacity="0.8"/>`, st.Crease)
	// Wrist shading: the palm heel darkens toward the forearm, the
	// one palm-facing cue the schematic honestly has (no palm
	// orientation in the data; thumb side + creases + wrist do it).
	fmt.Fprintf(&b, `<path data-wrist-shade="1" d="M-11 17 Q0 23 11 17 Q8 25 0 26 Q-8 25 -11 17 Z" fill="%s" stroke="none" opacity="0.55"/>`, st.SkinShade)
	b.WriteString(front.String())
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
	const cw, ch = 150, 185
	rows := (len(cells) + cols - 1) / cols
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d"><rect width="%d" height="%d" fill="#f7f3ea"/><text x="16" y="30" font-family="sans-serif" font-size="19" font-weight="700" fill="#263238">%s</text>`,
		cols*cw, rows*ch+44, cols*cw, rows*ch+44, cols*cw, rows*ch+44, xmlEscape(title))
	for i, c := range cells {
		cx := float64((i%cols)*cw) + cw/2
		cy := float64((i/cols)*ch) + 44 + 78
		fmt.Fprintf(&b, `<g transform="translate(%.0f %.0f) scale(1.65)">%s</g>`, cx, cy,
			handSpecSVG(0, 0, 0, c.Spec, c.Name, 1, c.Orientation))
		if c.Motion != "" {
			// A dashed hook/trace glyph beside the hand: the letter
			// is shape + this motion, and the sheet must say so.
			fmt.Fprintf(&b, `<path d="M%.0f %.0f q10 16 -4 26 q-10 8 -20 2" fill="none" stroke="#c2543a" stroke-width="2.5" stroke-dasharray="5 4"/>`, cx+34, cy-38)
		}
		sub := c.Sub
		if sub == "" {
			sub = c.Spec.shortSignature()
		}
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" text-anchor="middle" font-family="sans-serif" font-size="17" font-weight="700" fill="#263238">%s</text><text x="%.0f" y="%.0f" text-anchor="middle" font-family="monospace" font-size="8.5" fill="#7a6a55">%s</text>`,
			cx, cy+62, xmlEscape(c.Label), cx, cy+76, xmlEscape(sub))
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// signAlphabetSheetSVG renders an engine's whole manual alphabet,
// one cell per letter, in A-Z order.
func signAlphabetSheetSVG(e signLanguageEngine) (string, error) {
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
	return handSheetSVG(e.Acronym+" manual alphabet (schematic specs, unvalidated)", cells, 7), nil
}

// signHandshapeSheetSVG renders the preset inventory plus the
// composite minimal pairs the per-finger model exists for: the
// A/S/T thumb triple on one fist, U vs V (spread), M vs N (thumb
// depth), F and O (touching), R (crossed).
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
