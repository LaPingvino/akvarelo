package main

// SignScore prototype: elevated gloss -> deterministic signed-video frames.
//
// This is deliberately not a sign-language translator and ships no claimed
// lexical forms. A gloss is only renderable when a lexicon supplies its
// schematic pose keyframes. The built-in demo lexicon uses placeholder
// movements so the pipeline can be tested without inventing BSL/LSBF/LGP.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type signToken struct {
	Raw   string
	Gloss string
	// Fingerspelled holds the letters of an FS-... token (Gloss "FS");
	// Loan marks an ASL-style #BACK loan sign (Gloss "LOAN-BACK").
	Fingerspelled string
	Loan          bool
	// Pointing marks a pointing token: the pointing gloss itself
	// (IX(a), NI(a)) or a written person shorthand (NGT IK/JIJ,
	// gloss kept, From = reserved person locus 1/2).
	Pointing bool
	From, To string
	// Placement is the written locus placement on a binding pointing
	// token (IX(a)^right-high-far), normalised horizontal-vertical-
	// depth; "" when the locus takes its default slot.
	Placement string
	// Quirks are unofficial signer-specific markers as written
	// (IX(god)^pointingup): encoded and carried through captions/
	// timeline, warned about, never promoted to the official marker
	// inventory and never rendered as an invented form.
	Quirks []string
	// LocusPoints is the utterance's resolved locus geometry, stamped
	// after parsing so agreement/pointing honour written placement.
	LocusPoints map[string]signPoint3
	Repeat      int
	Hold        bool
	Hand        string // "" both | "lh" | "rh" (one-hand / buoy control)
	// Handshape is the ^hs: annotation: a per-finger spec overriding
	// the lexicon pose's shapes for this token (both hands, or the
	// lh:/rh: hand). HandshapeName is what was written (preset name
	// or letter-X), kept for captions/timeline.
	Handshape     *signHandSpec
	HandshapeName string
	// FallbackDonor is the ^fb:<code> whole-sign fallback opt-in:
	// the canonical engine code of the donor language whose form is
	// borrowed for this gloss (VANDAAG^fb:ase). Empty = no borrowing
	// claimed; a borrowed form never renders without it written.
	FallbackDonor string
	PauseDur      float64 // >0 for | pause tokens
	Markers       []string
	Scopes        []string
}

type signUtterance struct {
	Language string // canonical ISO 639-3 code (bfi, ase, dse...)
	Engine   signLanguageEngine
	Dominant string // "right" (default) | "left" -- signer property, mirrors the rig
	Warnings []string
	Tokens   []signToken
	// Loci holds written placements per letter locus (IX(a)^left-high);
	// unplaced loci take their default renderer slot.
	Loci map[string]signLocusPlacement
}

// signLocusPlacement is where a locus sits in signing space, per axis.
// Empty axis = the letter's default slot. Near/far are relative to the
// signer: near is close to the body, far is forward toward the
// addressee -- the demonstrative distance contrast.
type signLocusPlacement struct {
	Horizontal string // left | centre | right
	Vertical   string // high | low
	Depth      string // near | far
}

func (p signLocusPlacement) String() string {
	var parts []string
	for _, v := range []string{p.Horizontal, p.Vertical, p.Depth} {
		if v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, "-")
}

func (p signLocusPlacement) point(l string) signPoint3 {
	pt := locusPoint3(l)
	switch p.Horizontal {
	case "left":
		pt.x = 105
	case "centre":
		pt.x = 320
	case "right":
		pt.x = 535
	}
	switch p.Vertical {
	case "high":
		pt.y = 245
	case "low":
		pt.y = 455
	}
	switch p.Depth {
	case "near":
		pt.z = 0.1
	case "far":
		pt.z = 0.8
	}
	return pt
}

// parsePlacementMarker recognises ^left, ^right-high, ^centre-low-far
// and friends. ok=false means not a placement marker at all (fall
// through to movement-marker validation); a marker mixing placement
// words with anything else is likewise not placement, so ^left-up
// errors as the unknown marker it is.
func parsePlacementMarker(mk string) (signLocusPlacement, bool, error) {
	var p signLocusPlacement
	for _, part := range strings.Split(mk, "-") {
		switch part {
		case "left", "centre", "right":
			if p.Horizontal != "" && p.Horizontal != part {
				return p, true, fmt.Errorf("placement ^%s: one horizontal value per locus", mk)
			}
			p.Horizontal = part
		case "high", "low":
			if p.Vertical != "" && p.Vertical != part {
				return p, true, fmt.Errorf("placement ^%s: one vertical value per locus", mk)
			}
			p.Vertical = part
		case "near", "far":
			if p.Depth != "" && p.Depth != part {
				return p, true, fmt.Errorf("placement ^%s: one depth value per locus", mk)
			}
			p.Depth = part
		default:
			return signLocusPlacement{}, false, nil
		}
	}
	return p, true, nil
}

// mergePlacement folds src into dst axis-wise; a locus cannot move
// mid-utterance, so a conflicting axis is an error, not a relocation.
func mergePlacement(dst *signLocusPlacement, src signLocusPlacement) error {
	for _, ax := range []struct {
		name string
		d, s *string
	}{
		{"horizontal", &dst.Horizontal, &src.Horizontal},
		{"vertical", &dst.Vertical, &src.Vertical},
		{"depth", &dst.Depth, &src.Depth},
	} {
		if *ax.s == "" {
			continue
		}
		if *ax.d != "" && *ax.d != *ax.s {
			return fmt.Errorf("%s placement %q conflicts with earlier %q: a locus cannot move mid-utterance", ax.name, *ax.s, *ax.d)
		}
		*ax.d = *ax.s
	}
	return nil
}

// locusPoint3 resolves a locus in this utterance: written placement
// wins, otherwise the letter's default slot.
func (u signUtterance) locusPoint3(l string) signPoint3 {
	if p, ok := u.Loci[l]; ok {
		return p.point(l)
	}
	return locusPoint3(l)
}

type signPose struct {
	// Coordinates are in a 640x640 signing space, origin top-left.
	// Depth is the third axis: -1 at/behind the body plane, 0 in the
	// neutral signing space in front of the torso, +1 fully toward
	// the viewer. Depth is grammar, not decoration: agreement verbs
	// travel toward/away (GIVE(b>1) vs GIVE(1>b)), loci sit at
	// different depths, and contact with the body is negative depth.
	// The renderer projects with a slightly elevated camera, so a
	// hand moving purely toward the viewer grows, drops in frame and
	// casts a lower shadow while its x/y stay put.
	LeftHand   [2]float64 `json:"left_hand"`
	RightHand  [2]float64 `json:"right_hand"`
	LeftDepth  float64    `json:"left_depth,omitempty"`
	RightDepth float64    `json:"right_depth,omitempty"`
	LeftShape  string     `json:"left_shape,omitempty"`
	RightShape string     `json:"right_shape,omitempty"`
	// Per-finger handshape specs (signhand.go). When set, a spec
	// wins over the LeftShape/RightShape category name: categories
	// are presets over the same model, and initialized signs, name
	// signs and alphabet letters need the composed form.
	LeftHandSpec  *signHandSpec `json:"left_handshape,omitempty"`
	RightHandSpec *signHandSpec `json:"right_handshape,omitempty"`
	// Orientation is finger direction in degrees: 0 = fingers up,
	// positive = clockwise as seen by the viewer. Palm facing is
	// approximated in the schematic by the palm ellipse shading.
	LeftOrientation  float64 `json:"left_orientation,omitempty"`
	RightOrientation float64 `json:"right_orientation,omitempty"`
	HeadTilt         float64 `json:"head_tilt,omitempty"`
	Brow             string  `json:"brow,omitempty"` // neutral|raise|furrow
	Mouth            string  `json:"mouth,omitempty"`
	Gaze             string  `json:"gaze,omitempty"` // centre|left|right|down|up
	// Contact is grammar-bearing in many signs; capture it even though
	// the schematic can only mark it, not feel it.
	Contact string `json:"contact,omitempty"` // ""|touch|tap|brush|hold|rub
	Eyelids string `json:"eyelids,omitempty"` // ""|wide|narrow|closed
	// HeadPitch/HeadYaw are degrees; nod/shake scopes animate them.
	HeadPitch float64 `json:"head_pitch,omitempty"`
	HeadYaw   float64 `json:"head_yaw,omitempty"`
}

type signEntry struct {
	Duration float64    `json:"duration,omitempty"`
	Poses    []signPose `json:"poses"`
	// Handshape is the entry's canonical per-finger spec, applied
	// to both hands wherever a pose does not state its own spec.
	// It is a first-class lexicon field because for initialized
	// signs and (in the ASL pack's convention) name signs, the
	// handshape is half the sign's identity.
	Handshape *signHandSpec `json:"handshape,omitempty"`
	// HandshapeLetter/Location name the coded form where the system
	// is generative (Signuno letter @ location): signread observed
	// features match against them; the rig shape may still be generic.
	HandshapeLetter string `json:"handshape_letter,omitempty"`
	Location        string `json:"location,omitempty"`
	Note            string `json:"note,omitempty"`
	// Provenance: a real lexicon entry records where the form came
	// from. FullForm is the escape hatch (FSW SignWriting / SLIPA)
	// stored once in the dictionary, not in every sentence.
	FullForm    string `json:"full_form,omitempty"`
	Source      string `json:"source,omitempty"`
	Signer      string `json:"signer,omitempty"`
	Validated   bool   `json:"validated,omitempty"`
	Placeholder bool   `json:"placeholder,omitempty"`
	// Fallback marks a borrowed form (e.g. NGT #L/#R): renderable so
	// the signer does not stall, but not a documented entry of this
	// language; using it warns. Never validated, always placeholder.
	Fallback bool `json:"fallback,omitempty"`
	// Whole-sign concept fallback (generated by
	// tools/gen-fallback-lexicon.py from signscore
	// data/concepts.json): FallbackDonor is the donor engine code,
	// FallbackConcept the shared concept id, FallbackGloss the
	// donor gloss whose form is borrowed. All three set (with
	// Fallback) = borrowed whole sign, renderable only when the
	// token writes ^fb:<donor>; Fallback without them is the older
	// borrowed-letter kind (#L/#R), which needs no marker.
	FallbackDonor   string   `json:"fallback_donor,omitempty"`
	FallbackConcept string   `json:"fallback_concept,omitempty"`
	FallbackGloss   string   `json:"fallback_gloss,omitempty"`
	FallbackNote    string   `json:"fallback_note,omitempty"`
	Variants        []string `json:"variants,omitempty"`
}

type signLexicon struct {
	Version  int                  `json:"version,omitempty"`
	Language string               `json:"language"`
	Entries  map[string]signEntry `json:"entries"`
}

// Gloss labels are Unicode uppercase: Libras/LGP labels carry
// Portuguese diacritics (ENTENDER-NÃO), so ASCII-only would reject
// codified gloss in exactly the languages that need it.
// A bare digit gloss (1, 10) is a cardinal lemma in Signbank
// annotation (NGT numbers are documented under digit glosses), so
// digits alone are a gloss (5-DOLLARS likewise, ASL-LEX lemma shape);
// a digit locus still needs parentheses.
var signGlossRe = regexp.MustCompile(`^([\p{Lu}][\p{Lu}0-9:_-]*|[0-9]+(?:-[\p{Lu}0-9]+)*)(?:\(([a-z0-9][a-z0-9-]*)(?:>([a-z0-9][a-z0-9-]*))?\))?(\+\+)?(~)?$`)

// canonicalLocus: 1 and 2 are the reserved person loci (first and
// second person, always bound); letter and named loci (a, god,
// mother) are discourse referents bound by pointing -- a name carries
// who the locus is, placement carries where. Legacy s (signer)
// canonicalises to 1. There is deliberately no locus 3: third person
// has no fixed place, it is whichever locus the discourse bound.
func canonicalLocus(l string) string {
	if l == "s" {
		return "1"
	}
	return l
}

var signLocusNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var signQuirkRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func validLocus(l string) bool {
	return l == "" || l == "1" || l == "2" || signLocusNameRe.MatchString(l)
}

func parseSign(text string) (signUtterance, error) {
	return parseSignWithEngine(text, nil, "")
}

// parseSignWithEngine parses under a codified language engine: the
// # lang: directive (or --lang) selects it, an --engine pack
// overrides it. Directives are scanned first so the engine governs
// every token, wherever the directive line sits.
func parseSignWithEngine(text string, pack *signLanguageEngine, langOverride string) (signUtterance, error) {
	lang, dominant := "und", "right"
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# lang:") {
			lang = strings.TrimSpace(strings.TrimPrefix(line, "# lang:"))
		}
		if strings.HasPrefix(line, "# dominant:") {
			dominant = strings.TrimSpace(strings.TrimPrefix(line, "# dominant:"))
		}
	}
	if langOverride != "" {
		lang = langOverride
	}
	engine, err := signEngineFor(lang)
	if err != nil {
		return signUtterance{}, err
	}
	if pack != nil {
		engine = *pack
	}
	if dominant != "right" && dominant != "left" {
		return signUtterance{}, fmt.Errorf("dominant %q, want left or right", dominant)
	}
	u := signUtterance{Language: engine.Code, Engine: engine, Dominant: dominant}
	bound := map[string]bool{"1": true, "2": true} // person loci, always bound
	placements := map[string]signLocusPlacement{}
	var scopes []string
	openScope := func(scope string) error {
		if strings.HasPrefix(scope, "rs:") {
			scope = "rs:" + canonicalLocus(scope[3:])
			if !validLocus(scope[3:]) {
				return fmt.Errorf("role shift [%s: no locus %q -- third person is a bound locus, not a fixed place", scope, scope[3:])
			}
		}
		if !engine.validScope(scope) {
			return fmt.Errorf("unknown scope [%s for %s", scope, engine.Acronym)
		}
		if strings.HasPrefix(scope, "rs:") && !bound[scope[3:]] {
			return fmt.Errorf("role shift [%s to unbound locus %q (bind it with %s(%s) first)", scope, scope[3:], engine.PointingGloss, scope[3:])
		}
		if strings.HasPrefix(scope, "mouth:") && !engine.mouthingExpected(scope[6:]) {
			u.Warnings = append(u.Warnings, fmt.Sprintf("[mouth:%s in %s, expected mouthing %s", scope[6:], engine.Acronym, strings.Join(engine.Mouthing, "/")))
		}
		scopes = append(scopes, scope)
		return nil
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		// Comments are "# ..." or directives; a line starting #j-o-a-o
		// or #BACK is gloss (NGT fingerspelling / ASL loan notation).
		if line == "" || line == "#" || strings.HasPrefix(line, "# ") {
			continue
		}
		for _, field := range strings.Fields(line) {
			switch {
			case strings.HasPrefix(field, "[") && len(field) > 1:
				if err := openScope(strings.TrimPrefix(field, "[")); err != nil {
					return u, err
				}
			case field == "]":
				if len(scopes) == 0 {
					return u, fmt.Errorf("unmatched ]")
				}
				scopes = scopes[:len(scopes)-1]
			case strings.HasSuffix(field, "]") && len(field) > 1:
				tok, err := parseSignToken(strings.TrimSuffix(field, "]"), scopes, bound, placements, engine)
				if err != nil {
					return u, err
				}
				u.Tokens = append(u.Tokens, tok)
				if len(scopes) == 0 {
					return u, fmt.Errorf("unmatched ]")
				}
				scopes = scopes[:len(scopes)-1]
			case field == "|" || field == "||":
				d := 0.35
				if field == "||" {
					d = 0.7
				}
				u.Tokens = append(u.Tokens, signToken{Raw: field, Gloss: "PAUSE", Repeat: 1, PauseDur: d, Scopes: append([]string(nil), scopes...)})
			default:
				tok, err := parseSignToken(field, scopes, bound, placements, engine)
				if err != nil {
					return u, err
				}
				u.Tokens = append(u.Tokens, tok)
			}
		}
	}
	if len(scopes) != 0 {
		return u, fmt.Errorf("unclosed scope [%s", scopes[len(scopes)-1])
	}
	if len(u.Tokens) == 0 {
		return u, fmt.Errorf("no gloss tokens")
	}
	u.Loci = placements
	points := map[string]signPoint3{}
	for l := range bound {
		points[l] = u.locusPoint3(l)
	}
	for i := range u.Tokens {
		u.Tokens[i].LocusPoints = points
	}
	seenQuirk := map[string]bool{}
	for _, tok := range u.Tokens {
		for _, q := range tok.Quirks {
			if !seenQuirk[q] {
				seenQuirk[q] = true
				u.Warnings = append(u.Warnings, fmt.Sprintf("unofficial quirk marker ^%s on %s: encoded as written, not in the %s marker inventory; no form is invented for it", q, tok.Raw, engine.Acronym))
			}
		}
	}
	return u, nil
}

func validSignScope(scope string) bool {
	return genericSignEngine().validScope(scope)
}

func parseSignToken(field string, scopes []string, bound map[string]bool, placements map[string]signLocusPlacement, engine signLanguageEngine) (signToken, error) {
	hand := ""
	rest := field
	if strings.HasPrefix(rest, "lh:") || strings.HasPrefix(rest, "rh:") {
		hand = rest[:2]
		rest = rest[3:]
	}
	parts := strings.Split(rest, "^")
	rest, markers := parts[0], parts[1:]
	tok := signToken{Raw: field, Repeat: 1, Hand: hand, Scopes: append([]string(nil), scopes...)}
	var placement signLocusPlacement
	hasPlacement := false
	for _, mk := range markers {
		if pl, ok, err := parsePlacementMarker(mk); ok {
			if err != nil {
				return signToken{}, fmt.Errorf("%s: %w", field, err)
			}
			if err := mergePlacement(&placement, pl); err != nil {
				return signToken{}, fmt.Errorf("%s: %w", field, err)
			}
			hasPlacement = true
			continue
		}
		if mk == "fb" || strings.HasPrefix(mk, "fb:") {
			// Whole-sign fallback opt-in: ^fb:<donor-engine-code>,
			// e.g. VANDAAG^fb:ase borrows the ASL form for a concept
			// NGT has no documented sign for. Aliases canonicalise
			// (asl -> ase); self, unknown and duplicate donors are
			// parse errors -- borrowing must be explicit and exact,
			// never guessed. Whether a matching fallback entry
			// exists is validateSignLexicon's check.
			donor := strings.TrimPrefix(mk, "fb:")
			if donor == mk || donor == "" {
				return signToken{}, fmt.Errorf("%s: fallback marker wants ^fb:<donor-engine-code> (e.g. ^fb:ase)", field)
			}
			de, err := signEngineFor(donor)
			if err != nil || de.Code == "und" || de.Code == "demo" {
				return signToken{}, fmt.Errorf("%s: unknown fallback donor ^fb:%s (want a codified engine code or alias, e.g. ase/asl, dse/ngt, lpsl)", field, donor)
			}
			if de.Code == engine.Code {
				return signToken{}, fmt.Errorf("%s: ^fb:%s borrows from %s itself; a fallback donor must be another language", field, donor, engine.Acronym)
			}
			if tok.FallbackDonor != "" {
				return signToken{}, fmt.Errorf("%s: duplicate fallback marker ^fb:%s (already ^fb:%s); one donor per borrowed sign", field, donor, tok.FallbackDonor)
			}
			tok.FallbackDonor = de.Code
			continue
		}
		if strings.HasPrefix(mk, "hs:") {
			// Handshape annotation: ^hs:<preset> or ^hs:<letter>.
			// Not a movement marker -- it overrides the handshape
			// the lexicon pose would otherwise give this token.
			spec, name, err := resolveHandshapeMarker(strings.TrimPrefix(mk, "hs:"), engine)
			if err != nil {
				return signToken{}, fmt.Errorf("%s: %w", field, err)
			}
			tok.Handshape, tok.HandshapeName = spec, name
			continue
		}
		if !engine.validMarker(mk) {
			// Signer quirk escape hatch: a well-formed unofficial
			// marker is encoded as written (and warned about), so a
			// signer's own way -- IX(god)^pointingup -- survives in
			// the text without pretending to be codified. A marker
			// mixing placement words with other words is likelier a
			// placement typo, so that still errors.
			for _, part := range strings.Split(mk, "-") {
				switch part {
				case "left", "centre", "right", "high", "low", "near", "far":
					return signToken{}, fmt.Errorf("unknown marker ^%s in %s for %s (placement axes are left|centre|right, high|low, near|far)", mk, field, engine.Acronym)
				}
			}
			if !signQuirkRe.MatchString(mk) {
				return signToken{}, fmt.Errorf("unknown marker ^%s in %s for %s", mk, field, engine.Acronym)
			}
			tok.Quirks = append(tok.Quirks, mk)
			continue
		}
		tok.Markers = append(tok.Markers, mk)
	}
	// Repeat/hold suffixes apply to fingerspelling and loans too.
	if strings.HasSuffix(rest, "++") {
		tok.Repeat = 2
		rest = strings.TrimSuffix(rest, "++")
	}
	if strings.HasSuffix(rest, "~") {
		tok.Hold = true
		rest = strings.TrimSuffix(rest, "~")
	}
	// Fingerspelling: FS-JOAO everywhere; NGT corpus notation #j-o-a-o.
	fsLetters := ""
	switch {
	case engine.FingerspellingPrefix != "" && strings.HasPrefix(rest, engine.FingerspellingPrefix):
		fsLetters = strings.TrimPrefix(rest, engine.FingerspellingPrefix)
	case engine.FingerspellingAltPrefix != "" && strings.HasPrefix(rest, engine.FingerspellingAltPrefix) && strings.Contains(rest, "-"):
		fsLetters = strings.ReplaceAll(strings.TrimPrefix(rest, engine.FingerspellingAltPrefix), "-", "")
	}
	if fsLetters != "" {
		letters := strings.ToUpper(fsLetters)
		if err := engine.validateFingerspelling(letters); err != nil {
			return tok, fmt.Errorf("%s: %w", field, err)
		}
		if engine.FingerspellingHands == 2 && hand != "" {
			return tok, fmt.Errorf("%s: %s fingerspelling is two-handed, %s: one-hand control does not apply", field, engine.Acronym, hand)
		}
		if hasPlacement {
			return tok, fmt.Errorf("%s: placement ^%s only on pointing that binds a locus", field, placement)
		}
		tok.Gloss, tok.Fingerspelled = "FS", letters
		return tok, nil
	}
	// Single fingerspelled letter as a gloss: NGT dictionary entries
	// are #A..#Z (Signbank letter lemmas), distinct from hyphenated
	// #a-b fingerspelling above. Only where # is the fingerspelling
	// alt prefix; ASL #A stays a loan sign below.
	if engine.FingerspellingAltPrefix == "#" && len(rest) == 2 && rest[0] == '#' &&
		((rest[1] >= 'A' && rest[1] <= 'Z') || (rest[1] >= 'a' && rest[1] <= 'z')) {
		if hasPlacement {
			return tok, fmt.Errorf("%s: placement ^%s only on pointing that binds a locus", field, placement)
		}
		tok.Gloss = "#" + strings.ToUpper(rest[1:])
		return tok, nil
	}
	// Loan sign: ASL #BACK, a lexicalised fingerspelling, not FS-BACK.
	if engine.LoanPrefix != "" && strings.HasPrefix(rest, engine.LoanPrefix) {
		if hasPlacement {
			return tok, fmt.Errorf("%s: placement ^%s only on pointing that binds a locus", field, placement)
		}
		tok.Gloss, tok.Loan = "LOAN-"+strings.TrimPrefix(rest, engine.LoanPrefix), true
		if signGlossRe.FindStringSubmatch(tok.Gloss) == nil {
			return tok, fmt.Errorf("invalid loan token %q", field)
		}
		return tok, nil
	}
	m := signGlossRe.FindStringSubmatch(rest)
	if m == nil {
		return signToken{}, fmt.Errorf("invalid gloss token %q", field)
	}
	tok.Gloss, tok.From, tok.To = engine.canonicalGloss(m[1]), canonicalLocus(m[2]), canonicalLocus(m[3])
	for _, l := range []string{tok.From, tok.To} {
		if !validLocus(l) {
			return tok, fmt.Errorf("%s: no locus %q -- 1/2 are first/second person; third person is a bound locus (IX(a) binds it), not a fixed place", field, l)
		}
	}
	if locus, ok := engine.PointingShorthands[tok.Gloss]; ok {
		// Written person shorthand: IK = pointing at 1, JIJ at 2.
		// The gloss stays as written (person context); the locus is
		// fixed by the shorthand, so an explicit one is an error.
		if tok.From != "" || tok.To != "" {
			return tok, fmt.Errorf("%s is shorthand for %s(%s) in %s; write %s or %s(%s), not %s(...)", tok.Gloss, engine.PointingGloss, locus, engine.Acronym, tok.Gloss, engine.PointingGloss, locus, tok.Gloss)
		}
		tok.From, tok.Pointing = locus, true
	}
	if tok.Gloss == engine.PointingGloss {
		tok.Pointing = true
	}
	if hasPlacement {
		// Placement is written where the locus is bound, and only
		// there: person loci are fixed, verbs travel between loci
		// rather than placing them.
		if tok.Gloss != engine.PointingGloss || tok.To != "" || !signLocusNameRe.MatchString(tok.From) {
			return tok, fmt.Errorf("%s: placement ^%s only on pointing that binds a locus (e.g. %s(a)^%s); person loci 1/2 are fixed", field, placement, engine.PointingGloss, placement)
		}
		cur := placements[tok.From]
		if err := mergePlacement(&cur, placement); err != nil {
			return tok, fmt.Errorf("%s: locus %s: %w", field, tok.From, err)
		}
		placements[tok.From] = cur
		tok.Placement = placement.String()
	}
	if m[4] != "" {
		tok.Repeat = 2
	}
	tok.Hold = tok.Hold || m[5] != ""
	// IX(a) introduces/binds a locus; other (a>b) paths require both
	// bound (person loci 1 and 2 are always bound).
	if tok.Gloss == engine.PointingGloss && tok.From != "" && tok.To == "" {
		bound[tok.From] = true
	} else {
		if tok.From != "" && !bound[tok.From] {
			return tok, fmt.Errorf("unbound locus %q in %s", tok.From, field)
		}
		if tok.To != "" && !bound[tok.To] {
			return tok, fmt.Errorf("unbound locus %q in %s", tok.To, field)
		}
	}
	return tok, nil
}

func demoSignLexicon() signLexicon {
	restL := [2]float64{235, 455}
	restR := [2]float64{405, 455}
	mk := func(d float64, poses ...signPose) signEntry {
		return signEntry{Duration: d, Poses: poses, Note: "placeholder movement; not a lexical form", Placeholder: true}
	}
	// Depths are placeholder too, chosen to exercise the projection:
	// THANK-YOU starts at the chin (body plane, negative) and travels
	// toward the viewer; GIVE ends well in front of the torso.
	return signLexicon{Version: 1, Language: "demo", Entries: map[string]signEntry{
		"IX": mk(.65,
			signPose{LeftHand: restL, RightHand: restR, LeftDepth: .15, RightDepth: .15, LeftShape: "open", RightShape: "point"},
			signPose{LeftHand: restL, RightHand: [2]float64{470, 300}, LeftDepth: .15, RightDepth: .35, LeftShape: "open", RightShape: "point", Gaze: "right"}),
		"GIVE": mk(.9,
			signPose{LeftHand: [2]float64{270, 390}, RightHand: [2]float64{370, 390}, LeftDepth: .25, RightDepth: .25, LeftShape: "open", RightShape: "open"},
			signPose{LeftHand: [2]float64{250, 350}, RightHand: [2]float64{455, 330}, LeftDepth: .45, RightDepth: .6, LeftShape: "open", RightShape: "open", RightOrientation: 55, LeftOrientation: -55, Gaze: "right"}),
		"BOOK": mk(.9,
			signPose{LeftHand: [2]float64{300, 410}, RightHand: [2]float64{340, 410}, LeftDepth: .3, RightDepth: .3, LeftShape: "flat", RightShape: "flat", Contact: "touch"},
			signPose{LeftHand: [2]float64{245, 390}, RightHand: [2]float64{395, 390}, LeftDepth: .45, RightDepth: .45, LeftShape: "open", RightShape: "open"}),
		"HELLO": mk(.8,
			signPose{LeftHand: restL, RightHand: [2]float64{430, 300}, LeftDepth: .15, RightDepth: -.05, LeftShape: "open", RightShape: "open"},
			signPose{LeftHand: restL, RightHand: [2]float64{485, 245}, LeftDepth: .15, RightDepth: .2, LeftShape: "open", RightShape: "open", HeadTilt: -4}),
		"THANK-YOU": mk(.9,
			signPose{LeftHand: restL, RightHand: [2]float64{365, 285}, LeftDepth: .15, RightDepth: -.45, LeftShape: "open", RightShape: "open", Contact: "brush"},
			signPose{LeftHand: restL, RightHand: [2]float64{420, 390}, LeftDepth: .15, RightDepth: .6, LeftShape: "open", RightShape: "open", HeadTilt: 3}),
	}}
}

// resolveHandshapeMarker resolves a ^hs: value to a per-finger
// spec. Two forms: a preset name (^hs:fist, ^hs:thumb -- the
// category inventory) or a single letter (^hs:A), which resolves
// through the engine's codified manual alphabet -- the form
// initialized signs and ASL name signs want, since their handshape
// usually IS a letter hand. Anything else is an error: an unknown
// handshape in an annotation must fail, never render approximately.
func resolveHandshapeMarker(val string, engine signLanguageEngine) (*signHandSpec, string, error) {
	if spec, ok := signShapePresets()[val]; ok {
		s := spec
		return &s, val, nil
	}
	if len([]rune(val)) == 1 {
		letter := strings.ToUpper(val)
		if len(engine.ManualAlphabet) == 0 {
			return nil, "", fmt.Errorf("handshape ^hs:%s needs a letter hand, but no manual alphabet is codified for %s (presets work: %s)",
				val, engine.Acronym, strings.Join(signShapeNames(), ", "))
		}
		def, ok := engine.ManualAlphabet[letter]
		if !ok {
			return nil, "", fmt.Errorf("handshape ^hs:%s: letter %s not in the %s manual alphabet", val, letter, engine.Acronym)
		}
		s := def.Spec
		return &s, "letter-" + letter, nil
	}
	return nil, "", fmt.Errorf("unknown handshape ^hs:%s (want a preset: %s; or one letter of the %s manual alphabet)",
		val, strings.Join(signShapeNames(), ", "), engine.Acronym)
}

func signShapeNames() []string {
	names := make([]string, 0, len(signShapePresets()))
	for n := range signShapePresets() {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// validSignShape is the renderer's schematic handshape inventory.
// It is a drawing vocabulary, not a claim that these exhaust any
// language's phonemic handshapes; a lexicon can record full form
// (SignWriting/SLIPA) alongside.
func validSignShape(shape string) bool {
	switch shape {
	case "", "open", "flat", "bent", "claw", "curved", "v", "thumb", "point", "pinch", "fist":
		return true
	}
	return false
}

func loadSignLexicon(path string) (signLexicon, error) {
	if path == "" {
		return demoSignLexicon(), nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return signLexicon{}, err
	}
	var lex signLexicon
	if err := json.Unmarshal(b, &lex); err != nil {
		return lex, err
	}
	if len(lex.Entries) == 0 {
		return lex, fmt.Errorf("lexicon has no entries")
	}
	return lex, nil
}

// wholeSignFallback reports whether an entry is a borrowed whole
// sign (concept-keyed, donor named), as opposed to a borrowed
// letter (#L/#R: Fallback with no donor fields).
func (e signEntry) wholeSignFallback() bool {
	return e.Fallback && e.FallbackDonor != ""
}

// fallbackDonorAcronym names a donor engine code for warnings
// (ase -> ASL); unknown codes pass through uppercased.
func fallbackDonorAcronym(code string) string {
	if e, err := signEngineFor(code); err == nil {
		return e.Acronym
	}
	return strings.ToUpper(code)
}

func validateSignLexicon(u signUtterance, lex signLexicon) error {
	if lex.Language != "demo" && lex.Language != "und" && u.Language != "und" &&
		canonicalSignLanguage(lex.Language) != u.Language {
		return fmt.Errorf("lexicon language %s does not match utterance language %s (%s): gloss labels are per-language, refusing to render one language with another's lexicon",
			lex.Language, u.Language, u.Engine.Acronym)
	}
	var missing []string
	seen := map[string]bool{}
	for _, t := range u.Tokens {
		if t.PauseDur > 0 {
			continue
		}
		// Fingerspelling with a codified manual alphabet needs no
		// lexicon entry: the letters ARE the entry. Coverage is
		// checked letter by letter -- a missing letter form is an
		// error, not a gap to improvise over.
		if t.Fingerspelled != "" && len(u.Engine.ManualAlphabet) > 0 {
			if t.FallbackDonor != "" {
				return fmt.Errorf("%s: ^fb:%s on fingerspelling; the whole-sign fallback marker only opts in a borrowed whole sign, not letters", t.Raw, t.FallbackDonor)
			}
			for _, ch := range t.Fingerspelled {
				if _, ok := u.Engine.ManualAlphabet[string(ch)]; !ok {
					return fmt.Errorf("fingerspelled letter %s has no form in the %s manual alphabet", string(ch), u.Engine.Acronym)
				}
			}
			continue
		}
		e, ok := u.Engine.entryFor(lex, t)
		// Whole-sign fallback contract: a borrowed form renders
		// only under its explicit written opt-in, and the opt-in
		// only ever names a borrowed form. Bare VANDAAG errors
		// (the gap must stay visible in the text), VANDAAG^fb:ase
		// renders with a warning, a wrong donor errors, and ^fb:
		// on a documented entry errors -- documented signs are
		// never silently replaced by a donor's form.
		if ok && e.FallbackDonor != "" && !e.wholeSignFallback() {
			return fmt.Errorf("lexicon entry %s: fallback_donor %q without fallback:true; a borrowed whole sign must be marked fallback, placeholder and unvalidated", t.Gloss, e.FallbackDonor)
		}
		if ok && e.wholeSignFallback() {
			if e.FallbackConcept == "" || e.FallbackGloss == "" {
				return fmt.Errorf("lexicon entry %s: whole-sign fallback needs fallback_concept and fallback_gloss (the concept mapping is the provenance)", t.Gloss)
			}
			if !e.Placeholder || e.Validated {
				return fmt.Errorf("lexicon entry %s: borrowed whole-sign fallback must be placeholder:true and validated:false", t.Gloss)
			}
			donor := canonicalSignLanguage(e.FallbackDonor)
			if t.FallbackDonor == "" {
				return fmt.Errorf("%s: borrowed whole-sign fallback (%s %s for concept %s, not documented %s) requires the explicit fallback marker: write %s^fb:%s",
					t.Gloss, fallbackDonorAcronym(donor), e.FallbackGloss, e.FallbackConcept, u.Engine.Acronym, t.Gloss, donor)
			}
			if t.FallbackDonor != donor {
				return fmt.Errorf("%s: ^fb:%s names the wrong donor; the borrowed form is %s %s for concept %s, write %s^fb:%s",
					t.Raw, t.FallbackDonor, fallbackDonorAcronym(donor), e.FallbackGloss, e.FallbackConcept, t.Gloss, donor)
			}
		} else if t.FallbackDonor != "" {
			if ok && e.Fallback {
				return fmt.Errorf("%s: ^fb:%s on a borrowed fallback letter; letter fallbacks (#L/#R) need no marker -- it is only for borrowed whole signs", t.Raw, t.FallbackDonor)
			}
			if ok {
				return fmt.Errorf("%s: ^fb:%s on documented %s entry %s; the fallback marker only opts in a borrowed whole sign where %s has a documented gap -- remove the marker",
					t.Raw, t.FallbackDonor, u.Engine.Acronym, t.Gloss, u.Engine.Acronym)
			}
			return fmt.Errorf("%s: ^fb:%s but no borrowed whole-sign fallback entry for %s from %s (refusing to invent forms)",
				t.Raw, t.FallbackDonor, t.Gloss, fallbackDonorAcronym(t.FallbackDonor))
		}
		if !ok && !seen[t.Gloss] {
			missing = append(missing, t.Gloss)
			seen[t.Gloss] = true
		}
		if ok && len(e.Poses) == 0 {
			return fmt.Errorf("lexicon entry %s has no poses", t.Gloss)
		}
		if ok {
			if e.Handshape != nil {
				if err := e.Handshape.validate(); err != nil {
					return fmt.Errorf("lexicon entry %s: %w", t.Gloss, err)
				}
			}
			for _, pose := range e.Poses {
				for _, shape := range []string{pose.LeftShape, pose.RightShape} {
					if !validSignShape(shape) {
						return fmt.Errorf("lexicon entry %s: unknown handshape %q", t.Gloss, shape)
					}
				}
				for _, spec := range []*signHandSpec{pose.LeftHandSpec, pose.RightHandSpec} {
					if spec != nil {
						if err := spec.validate(); err != nil {
							return fmt.Errorf("lexicon entry %s: %w", t.Gloss, err)
						}
					}
				}
				switch pose.Contact {
				case "", "touch", "tap", "brush", "hold", "rub":
				default:
					return fmt.Errorf("lexicon entry %s: unknown contact %q", t.Gloss, pose.Contact)
				}
				for _, h := range [][2]float64{pose.LeftHand, pose.RightHand} {
					if h[0] < 0 || h[0] > 640 || h[1] < 0 || h[1] > 640 {
						return fmt.Errorf("lexicon entry %s: hand outside signing space %v", t.Gloss, h)
					}
				}
				for _, d := range []float64{pose.LeftDepth, pose.RightDepth} {
					if d < -1 || d > 1 {
						return fmt.Errorf("lexicon entry %s: depth %v outside -1..1 (body plane to viewer)", t.Gloss, d)
					}
				}
				for _, kv := range []struct {
					name, val string
					ok        []string
				}{
					{"brow", pose.Brow, []string{"", "neutral", "raise", "furrow"}},
					{"gaze", pose.Gaze, []string{"", "centre", "left", "right", "down", "up"}},
					{"mouth", pose.Mouth, []string{"", "closed", "open", "round", "teeth", "flat"}},
					{"eyelids", pose.Eyelids, []string{"", "wide", "narrow", "closed"}},
				} {
					valid := false
					for _, v := range kv.ok {
						if kv.val == v {
							valid = true
						}
					}
					if !valid {
						return fmt.Errorf("lexicon entry %s: unknown %s %q", t.Gloss, kv.name, kv.val)
					}
				}
			}
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		hint := ""
		for _, m := range missing {
			if m == "FS" {
				hint = "; FS needs a fingerspelling entry (letter forms are per-language, " + u.Engine.Acronym + " is " +
					map[int]string{1: "one-handed", 2: "two-handed"}[u.Engine.FingerspellingHands] + ")"
			}
		}
		return fmt.Errorf("no lexicon entry for %s (refusing to invent forms)%s", strings.Join(missing, ", "), hint)
	}
	return nil
}

// signLexiconWarnings surfaces provenance gaps instead of letting
// placeholder/unvalidated forms pass silently.
func signLexiconWarnings(u signUtterance, lex signLexicon) []string {
	out := append([]string(nil), u.Warnings...)
	if u.Engine.Status == "schematic-unvalidated" && u.Language != "und" && u.Language != "demo" {
		out = append(out, fmt.Sprintf("%s engine scope semantics are schematic-unvalidated; codify them with --engine=pack.json after signer/grammar checking", u.Engine.Acronym))
	}
	if lex.Language == "demo" && u.Language != "und" && u.Language != "demo" {
		out = append(out, fmt.Sprintf("demo placeholder lexicon used for lang=%s; forms are not %s", u.Language, u.Engine.Acronym))
	}
	// Name-sign convention, only where an engine pack declares one
	// (ASL: name sign = gloss + handshape). A NAME-SIGN gloss with
	// no handshape from the line (^hs:) or the entry is exactly the
	// half-representation the convention exists to catch.
	if u.Engine.NameSignConvention != "" {
		for _, t := range u.Tokens {
			if !strings.HasPrefix(t.Gloss, "NAME-SIGN") || t.Handshape != nil {
				continue
			}
			e, ok := lex.Entries[t.Gloss]
			hasSpec := ok && e.Handshape != nil
			if ok && !hasSpec {
				for _, p := range e.Poses {
					if p.LeftHandSpec != nil || p.RightHandSpec != nil {
						hasSpec = true
					}
				}
			}
			if ok && !hasSpec {
				out = append(out, fmt.Sprintf("%s: %s name sign without a handshape (convention: gloss+handshape -- add the entry handshape field or a ^hs: annotation)", t.Gloss, u.Engine.Acronym))
			}
		}
	}
	// Borrowed fallback letters/forms warn by name: renderable is not
	// documented, and the warning is what keeps that visible.
	fallbackSeen := map[string]bool{}
	for _, t := range u.Tokens {
		warnFallback := func(what string) {
			if fallbackSeen[what] {
				return
			}
			fallbackSeen[what] = true
			out = append(out, fmt.Sprintf("%s: borrowed fallback letter -- not documented %s; common French-tradition/ASL shape used until %s evidence confirms", what, u.Engine.Acronym, u.Engine.Acronym))
		}
		if e, ok := u.Engine.entryFor(lex, t); ok && e.wholeSignFallback() {
			what := t.Gloss + "^fb:" + canonicalSignLanguage(e.FallbackDonor)
			if !fallbackSeen[what] {
				fallbackSeen[what] = true
				out = append(out, fmt.Sprintf("%s: borrowed whole-sign fallback -- %s %s for concept %s, not documented %s; documenting %s in %s removes this fallback",
					what, fallbackDonorAcronym(e.FallbackDonor), e.FallbackGloss,
					e.FallbackConcept, u.Engine.Acronym, t.Gloss, u.Engine.Acronym))
			}
		} else if e, ok := u.Engine.entryFor(lex, t); ok && e.Fallback {
			warnFallback(t.Gloss)
		}
		for _, ch := range t.Fingerspelled {
			if def, ok := u.Engine.ManualAlphabet[string(ch)]; ok && def.Fallback {
				warnFallback("FS-" + t.Fingerspelled + " letter " + string(ch))
			}
		}
		if strings.HasPrefix(t.HandshapeName, "letter-") {
			letter := strings.TrimPrefix(t.HandshapeName, "letter-")
			if def, ok := u.Engine.ManualAlphabet[letter]; ok && def.Fallback {
				warnFallback("^hs:" + letter)
			}
		}
	}
	seen := map[string]bool{}
	for _, t := range u.Tokens {
		e, ok := u.Engine.entryFor(lex, t)
		if !ok || seen[t.Gloss] {
			continue
		}
		seen[t.Gloss] = true
		if e.Placeholder {
			out = append(out, t.Gloss+": placeholder movement")
		} else {
			if !e.Validated {
				out = append(out, t.Gloss+": not signer-validated")
			}
			if e.FullForm == "" {
				out = append(out, t.Gloss+": no full_form (SignWriting/SLIPA) recorded")
			}
			if e.Source == "" && e.Signer == "" {
				out = append(out, t.Gloss+": no source/signer provenance")
			}
		}
	}
	sort.Strings(out)
	return out
}

func lerp(a, b, f float64) float64 { return a + (b-a)*f }

// lerpAngle interpolates along the shortest arc, so 350° -> 10° passes
// through 0°, not backwards through 180°.
func lerpAngle(a, b, f float64) float64 {
	d := math.Mod(b-a+540, 360) - 180
	return math.Mod(a+d*f+360, 360)
}
func smooth(f float64) float64 { return f * f * (3 - 2*f) }

func poseAt(entry signEntry, f float64) signPose {
	if len(entry.Poses) == 1 || f <= 0 {
		return entry.Poses[0]
	}
	if f >= 1 {
		return entry.Poses[len(entry.Poses)-1]
	}
	x := f * float64(len(entry.Poses)-1)
	i := int(math.Floor(x))
	local := smooth(x - float64(i))
	a, b := entry.Poses[i], entry.Poses[i+1]
	p := b // discrete channels switch at segment end/start via b
	p.LeftHand = [2]float64{lerp(a.LeftHand[0], b.LeftHand[0], local), lerp(a.LeftHand[1], b.LeftHand[1], local)}
	p.RightHand = [2]float64{lerp(a.RightHand[0], b.RightHand[0], local), lerp(a.RightHand[1], b.RightHand[1], local)}
	p.LeftDepth = lerp(a.LeftDepth, b.LeftDepth, local)
	p.RightDepth = lerp(a.RightDepth, b.RightDepth, local)
	p.HeadTilt = lerp(a.HeadTilt, b.HeadTilt, local)
	p.HeadPitch = lerp(a.HeadPitch, b.HeadPitch, local)
	p.HeadYaw = lerp(a.HeadYaw, b.HeadYaw, local)
	p.LeftOrientation = lerpAngle(a.LeftOrientation, b.LeftOrientation, local)
	p.RightOrientation = lerpAngle(a.RightOrientation, b.RightOrientation, local)
	if local < .5 {
		p.LeftShape, p.RightShape, p.Brow, p.Mouth, p.Gaze, p.Contact, p.Eyelids = a.LeftShape, a.RightShape, a.Brow, a.Mouth, a.Gaze, a.Contact, a.Eyelids
		p.LeftHandSpec, p.RightHandSpec = a.LeftHandSpec, a.RightHandSpec
	}
	return p
}

// signPoint3 is a point in signing space: x right, y down (640x640),
// z depth toward the viewer (-1 body plane .. +1 fully forward).
type signPoint3 struct{ x, y, z float64 }

func clampDepth(z float64) float64 { return math.Max(-1, math.Min(1, z)) }

// projectSign maps signing space to screen from a recessed-avatar
// camera: the signer sits back at the body plane, smaller and higher
// in frame, and the signing space occupies the foreground. It is
// still a tilt, not a three-quarter turn, so the face/non-manuals
// stay frontal and legible, but perspective is now strong enough
// that depth is the composition, not a garnish: toward the viewer a
// point grows markedly, expands away from centre, and drops over
// the signing-space plane; at the body plane it shrinks and rises
// behind that plane. Returns screen x, y and perspective scale.
func projectSign(pt signPoint3) (float64, float64, float64) {
	z := clampDepth(pt.z)
	scale := 1 + 0.30*z
	sx := 320 + (pt.x-320)*scale
	sy := 340 + (pt.y-340)*scale + z*68
	return sx, sy, scale
}

// signAvatarBody is the avatar itself in signing space. Until now
// only the hands, loci and plane had depth: the torso was a flat
// cut-out with fixed shoulders, so the signer never leaned into a
// forward sign, turned toward a locus, or let a reaching hand pull
// its shoulder with it. The body is now derived continuously from
// the pose (which already blends between signs, so the body moves
// smoothly too):
//
//   - Lean: hands forward in space pull the chest/head toward the
//     viewer (lower, larger, shoulders forward); body contact
//     settles the signer back.
//   - Yaw: signing off to one side turns the whole upper body that
//     way -- the far shoulder comes forward, the near shoulder goes
//     back, the chest foreshortens and the head turns with it, while
//     staying frontal enough for non-manuals to read.
//   - Pitch: high signing lifts the head/chest, low signing drops
//     them.
//
// Each shoulder is also pulled by its own hand, so reaching forward
// or across visibly moves the shoulder the arm hangs from. Arms
// attach to these projected shoulder points, never to fixed pixels.
type signAvatarBody struct {
	Lean, Yaw, Pitch float64 // -1..1, derived from the pose
	LeftShoulder     signPoint3
	RightShoulder    signPoint3
	LeftWaist        signPoint3
	RightWaist       signPoint3
	NeckBase         signPoint3
	HeadCentre       signPoint3
	HeadScale        float64 // >1 leaning toward the viewer
	HeadWidthScale   float64 // <1 as the head turns (foreshortening)
}

func clampUnit(v float64) float64 { return math.Max(-1, math.Min(1, v)) }

func avatarBodyForPose(pose signPose) signAvatarBody {
	// Weight each hand by how far it is from its rest position, so a
	// one-handed sign turns/leans the body toward the signing hand
	// and the resting hand does not cancel it out; two-handed signs
	// average. Rest pose therefore gives a neutral body.
	weight := func(hand, rest [2]float64) float64 {
		return 0.25 + math.Min(1, math.Hypot(hand[0]-rest[0], hand[1]-rest[1])/190)
	}
	lw := weight(pose.LeftHand, [2]float64{235, 455})
	rw := weight(pose.RightHand, [2]float64{405, 455})
	cx := (pose.LeftHand[0]*lw + pose.RightHand[0]*rw) / (lw + rw)
	cy := (pose.LeftHand[1]*lw + pose.RightHand[1]*rw) / (lw + rw)
	cz := (pose.LeftDepth*lw + pose.RightDepth*rw) / (lw + rw)

	lean := clampUnit((cz - 0.15) * 0.95)
	yaw := clampUnit((cx-320)/250 + (pose.RightDepth-pose.LeftDepth)*0.16 + pose.HeadYaw*0.012)
	pitch := clampUnit((cy - 395) / 230)

	centreX := 320 + yaw*16 + (cx-320)*0.045
	shoulderY := 348 + lean*34 + pitch*7
	halfWidth := 88 * (1 - math.Abs(yaw)*0.11 + lean*0.05)
	// Turning toward screen-right (yaw>0): the screen-left shoulder
	// comes toward the viewer, the screen-right shoulder goes back.
	// Each shoulder is additionally pulled by its own hand's reach.
	left := signPoint3{
		x: centreX - halfWidth + (pose.LeftHand[0]-235)*0.045,
		y: shoulderY + yaw*5 + (pose.LeftHand[1]-455)*0.028,
		z: -0.35 + lean*0.45 + yaw*0.50 + clampDepth(pose.LeftDepth)*0.13,
	}
	right := signPoint3{
		x: centreX + halfWidth + (pose.RightHand[0]-405)*0.045,
		y: shoulderY - yaw*5 + (pose.RightHand[1]-455)*0.028,
		z: -0.35 + lean*0.45 - yaw*0.50 + clampDepth(pose.RightDepth)*0.13,
	}
	waistShift := (centreX - 320) * 0.35
	return signAvatarBody{
		Lean: lean, Yaw: yaw, Pitch: pitch,
		LeftShoulder: left, RightShoulder: right,
		LeftWaist:      signPoint3{212 + waistShift, 645, -0.55 + lean*0.10},
		RightWaist:     signPoint3{428 + waistShift, 645, -0.55 + lean*0.10},
		NeckBase:       signPoint3{centreX, 355 + lean*22 + pitch*6, -0.32 + lean*0.34},
		HeadCentre:     signPoint3{320 + yaw*24 + (cx-320)*0.05, 230 + lean*30 + pitch*9, -0.45 + lean*0.38},
		HeadScale:      0.97 + lean*0.08, // face fills the frame: non-manuals are grammar, not garnish
		HeadWidthScale: 1 - math.Abs(yaw)*0.09,
	}
}

// avatarTorsoSVG renders the torso/neck as projected 3-D points:
// shoulder line, chest plane, side shading on the turning side and
// a centre seam that shifts with yaw, so twist reads as volume
// rather than a flat shirt sliding sideways.
func avatarTorsoSVG(body signAvatarBody) string {
	return avatarTorsoSVGStyled(body, styleOrDefault(""))
}

func avatarTorsoSVGStyled(body signAvatarBody, st signStyle) string {
	proj := func(pt signPoint3) (float64, float64) {
		x, y, _ := projectSign(pt)
		return x, y
	}
	lsx, lsy := proj(body.LeftShoulder)
	rsx, rsy := proj(body.RightShoulder)
	lwx, lwy := proj(body.LeftWaist)
	rwx, rwy := proj(body.RightWaist)
	nx, ny := proj(body.NeckBase)
	// Chest plane: inset from the shoulders, dropped toward the
	// waist; its centre seam drifts opposite the waist seam under
	// yaw, which is the visible signature of a twisted torso.
	clx, cly := lsx+(lwx-lsx)*0.30+16, lsy+(lwy-lsy)*0.30
	crx, cry := rsx+(rwx-rsx)*0.30-16, rsy+(rwy-rsy)*0.30
	seamTopX := (lsx+rsx)/2 + body.Yaw*26
	seamBotX := (lwx + rwx) / 2
	// Side shade on whichever side turns away from the viewer.
	shade := ""
	if body.Yaw > 0.04 { // turning screen-right: right side recedes
		shade = fmt.Sprintf(`<path d="M%.1f %.1f Q%.1f %.1f %.1f %.1f L%.1f %.1f Q%.1f %.1f %.1f %.1f Z" fill="%s" opacity="%.2f"/>`,
			rsx, rsy, rsx+10, (rsy+rwy)/2, rwx, rwy, seamBotX+34, rwy, seamTopX+30, (lsy+lwy)/2, seamTopX+26, (lsy+rsy)/2+16, st.TorsoShade, 0.25+0.45*body.Yaw)
	} else if body.Yaw < -0.04 {
		shade = fmt.Sprintf(`<path d="M%.1f %.1f Q%.1f %.1f %.1f %.1f L%.1f %.1f Q%.1f %.1f %.1f %.1f Z" fill="%s" opacity="%.2f"/>`,
			lsx, lsy, lsx-10, (lsy+lwy)/2, lwx, lwy, seamBotX-34, rwy, seamTopX-30, (lsy+lwy)/2, seamTopX-26, (lsy+rsy)/2+16, st.TorsoShade, 0.25-0.45*body.Yaw)
	}
	return fmt.Sprintf(`<g data-avatar-3d="lean:%.2f yaw:%.2f pitch:%.2f" data-left-shoulder-depth="%.2f" data-right-shoulder-depth="%.2f">
<path d="M%.1f %.1f L%.1f %.1f L%.1f %.1f L%.1f %.1f Z" fill="%s"/>
<path d="M%.1f %.1f Q%.1f %.1f %.1f %.1f L%.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f Z" fill="%s" stroke="%s" stroke-width="%.1f"/>
<path d="M%.1f %.1f L%.1f %.1f L%.1f %.1f L%.1f %.1f Z" fill="%s" opacity="0.18"/>
%s
<path d="M%.1f %.1f Q%.1f %.1f %.1f %.1f" fill="none" stroke="%s" stroke-width="4" opacity="0.55"/>
<path d="M%.1f %.1f Q%.1f %.1f %.1f %.1f" fill="none" stroke="%s" stroke-width="3" opacity="0.35"/>
</g>`,
		body.Lean, body.Yaw, body.Pitch, body.LeftShoulder.z, body.RightShoulder.z,
		// Neck: head bottom to neck base, width follows head scale.
		nx-30*body.HeadScale, ny-34, nx+30*body.HeadScale, ny-34, nx+21, ny+16, nx-21, ny+16, st.Neck,
		// Torso outline through the projected shoulders/waist.
		lsx, lsy, (lsx+lwx)/2-14, (lsy+lwy)/2, lwx, lwy, rwx, rwy,
		(rsx+rwx)/2+14, (rsy+rwy)/2, rsx, rsy,
		(lsx+rsx)/2, math.Min(lsy, rsy)-26, lsx, lsy, st.Torso, st.Ink, torsoStrokeW(st),
		// Chest plane.
		clx, cly, crx, cry, seamBotX+52, rwy, seamBotX-52, lwy, st.Chest,
		shade,
		// Collar following the (possibly tilted) shoulder line.
		lsx+18, lsy+8, nx, ny+22, rsx-18, rsy+8, st.Seam,
		// Centre seam, twisted by yaw.
		seamTopX, (lsy+rsy)/2+24, (seamTopX+seamBotX)/2, (lsy+lwy)/2, seamBotX, rwy, st.Seam)
}

// locusPoint3 places discourse loci in signing space. 1 is the
// signer (body plane, negative depth), 2 the addressee (centre, well
// toward the viewer); a/b are the classic left/right
// referent spots in neutral space; c/d higher and nearer the body,
// e/f lower and further forward. These are discourse variables, not
// geography: the same letter must stay put for the whole utterance,
// which the renderer now guarantees -- in depth as well as x/y, so
// GIVE(1>b) travels toward the viewer and GIVE(b>1) away from them.
func locusPoint3(l string) signPoint3 {
	switch l {
	case "1":
		return signPoint3{320, 390, -0.45}
	case "2":
		return signPoint3{320, 355, 0.85}
	case "a":
		return signPoint3{105, 355, 0.35}
	case "b":
		return signPoint3{535, 355, 0.35}
	case "c":
		return signPoint3{170, 245, 0}
	case "d":
		return signPoint3{470, 245, 0}
	case "e":
		return signPoint3{145, 455, 0.65}
	case "f":
		return signPoint3{495, 455, 0.65}
	}
	return signPoint3{320, 300, 0.2}
}

func locusPoint(l string) [2]float64 {
	pt := locusPoint3(l)
	return [2]float64{pt.x, pt.y}
}

func boundLoci(u signUtterance) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range u.Tokens {
		for _, l := range []string{t.From, t.To} {
			if l != "" && l != "1" && l != "2" && !seen[l] {
				seen[l] = true
				out = append(out, l)
			}
		}
	}
	sort.Strings(out)
	return out
}

// poseForToken resolves a token at phase f: lexicon pose, then spatial
// grammar. IX(x) points at locus x; VERB(x>y) travels x->y, so swapping
// the loci visibly reverses the sign, as agreement should.
func poseForToken(tok signToken, entry signEntry, f float64) signPose {
	p := poseAt(entry, f)
	near := func(l string) signPoint3 {
		pt, ok := tok.LocusPoints[l]
		if !ok {
			pt = locusPoint3(l)
		}
		// Stop short of the locus marker, toward the signer, with the
		// hand slightly toward the viewer from the locus itself.
		return signPoint3{pt.x + (320-pt.x)*0.22, pt.y + 35, pt.z + 0.1}
	}
	switch {
	case tok.Pointing && tok.From != "":
		target := near(tok.From)
		k := smooth(math.Min(1, f*1.6))
		p.RightHand = [2]float64{lerp(p.RightHand[0], target.x, k), lerp(p.RightHand[1], target.y, k)}
		p.RightDepth = lerp(p.RightDepth, target.z, k)
		p.RightShape = "point"
		switch {
		case target.x < 260:
			p.Gaze = "left"
		case target.x > 380:
			p.Gaze = "right"
		default:
			p.Gaze = "centre"
		}
	case tok.From != "" && tok.To != "":
		from, to := near(tok.From), near(tok.To)
		k := smooth(f)
		path := signPoint3{lerp(from.x, to.x, k), lerp(from.y, to.y, k) + 20 - math.Sin(f*math.Pi)*18, lerp(from.z, to.z, k)}
		p.RightHand = [2]float64{lerp(p.RightHand[0], path.x, .78), lerp(p.RightHand[1], path.y, .78)}
		p.RightDepth = lerp(p.RightDepth, path.z, .78)
		p.LeftHand = [2]float64{lerp(p.LeftHand[0], path.x-58, .45), lerp(p.LeftHand[1], path.y+42, .45)}
		p.LeftDepth = lerp(p.LeftDepth, path.z-0.15, .45)
	case tok.From != "":
		target := near(tok.From)
		p.RightHand = [2]float64{lerp(p.RightHand[0], target.x, .65), lerp(p.RightHand[1], target.y, .65)}
		p.RightDepth = lerp(p.RightDepth, target.z, .65)
	}
	// Sparse movement markers: only what a synthesiser cannot guess
	// from the gloss. Defaults stay silent (detail budget).
	for _, mk := range tok.Markers {
		switch mk {
		case "arc":
			lift := math.Sin(f*math.Pi) * 13
			p.LeftHand[1] -= lift
			p.RightHand[1] -= lift
		case "circle":
			dx, dy := math.Cos(f*2*math.Pi)*34, math.Sin(f*2*math.Pi)*34
			p.LeftHand[0] += dx
			p.LeftHand[1] += dy
			p.RightHand[0] += dx
			p.RightHand[1] += dy
		case "toward", "away":
			// Pure depth movement: x/y stay, the projection grows/
			// shrinks and drops/lifts the hands. This is the movement
			// a flat gloss line and a flat rig both lose.
			d := (f - 0.5) * 1.1
			if mk == "away" {
				d = -d
			}
			p.LeftDepth = clampDepth(p.LeftDepth + d)
			p.RightDepth = clampDepth(p.RightDepth + d)
		case "big", "small":
			k := 1.28
			if mk == "small" {
				k = 0.72
			}
			for _, h := range []*[2]float64{&p.LeftHand, &p.RightHand} {
				h[0] = 320 + (h[0]-320)*k
				h[1] = 380 + (h[1]-380)*k
			}
		}
	}
	// One-hand control: the named hand does the sign (spatial result
	// transfers to the left hand for lh:), the other rests — the buoy
	// base a following rh: sign can build on.
	switch tok.Hand {
	case "lh":
		p.LeftHand, p.LeftShape, p.LeftOrientation, p.LeftDepth = p.RightHand, p.RightShape, -p.RightOrientation, p.RightDepth
		p.LeftHandSpec = p.RightHandSpec
		p.RightHand = [2]float64{405, 455}
		p.RightDepth = .15
		p.RightShape = "open"
		p.RightHandSpec = nil
	case "rh":
		p.LeftHand = [2]float64{235, 455}
		p.LeftDepth = .15
		p.LeftShape = "open"
		p.LeftHandSpec = nil
	}
	// Handshape layering, weakest first: the lexicon entry's
	// canonical handshape fills hands the pose left unspecified;
	// the token's ^hs: annotation wins over both, because the line
	// is where a signer/writer states this utterance's form (an
	// initialized variant, a name sign's letter hand). With lh:/rh:
	// the annotation binds only to the working hand.
	if entry.Handshape != nil {
		if p.LeftHandSpec == nil {
			p.LeftHandSpec = entry.Handshape
		}
		if p.RightHandSpec == nil {
			p.RightHandSpec = entry.Handshape
		}
	}
	if tok.Handshape != nil {
		switch tok.Hand {
		case "lh":
			p.LeftHandSpec = tok.Handshape
		case "rh":
			p.RightHandSpec = tok.Handshape
		default:
			p.LeftHandSpec, p.RightHandSpec = tok.Handshape, tok.Handshape
		}
	}
	return p
}

// applyScopes applies the generic engine's schematic scope
// semantics; real utterances go through their language engine.
func applyScopes(p signPose, scopes []string, phase float64) signPose {
	return genericSignEngine().applyScopes(p, scopes, phase)
}

// segPerp returns the unit perpendicular of a segment (and the unit
// direction alongside), guarding zero-length segments.
func segPerp(dx, dy float64) (ux, uy, px, py float64) {
	l := math.Hypot(dx, dy)
	if l < 0.001 {
		return 0, -1, 1, 0
	}
	return dx / l, dy / l, -dy / l, dx / l
}

// digitSVG is one digit as ONE solid filled U path, drawn over
// the palm (see handSpecSVGStyled): the path itself is open (up
// one leg, over the tip, down the other), SVG fill implicitly
// closes it across the leg ends, and the stroke traces only the
// open U -- so the digit is filled skin unified with the palm,
// with no O-bottom line across its base. Splitting fill and
// outline into layers under/over the palm left every digit that
// lies ON the palm (thumb across/tucked, between/under wedges,
// C/O/claw arcs) hollow: the palm fill covered the digit fill
// and only the outline loop showed (Joop, 2026-12-30: "U shape
// should be filled").
type digitSVG string

// fingerSVG draws one finger as a filled long U, not a long O
// (Joop, 2026-12-30): near-parallel sides, a semicircular tip,
// and legs that curve outward into the palm like webbing -- no
// closed oval bottom, no pinch where finger meets palm, no
// detached sausage. No knuckle crease, no
// fingernail, no joint disc either: internal line work at signing
// size is clutter, selected-vs-folded and the gaps between fingers
// are the signal. Coordinates are hand-local: palm centre near
// origin, fingers point up (-y) before orientation is applied.
func fingerSVG(name string, x, y, dx, dy, curlX, curlY, width float64) digitSVG {
	return fingerSVGStyled(name, x, y, dx, dy, curlX, curlY, width, styleOrDefault(""))
}

func fingerSVGStyled(name string, x, y, dx, dy, curlX, curlY, width float64, st signStyle) digitSVG {
	return fingerPathSVG(name, [][2]float64{{x, y}, {x + dx, y + dy}, {x + dx + curlX, y + dy + curlY}}, width, st)
}

// U-finger geometry, in units of the finger's width. The sides
// stay near-parallel (tip 90% of base width, not a tapered oval)
// and the legs run back into the palm flaring wider than the
// finger, so the join is a curved web. The flared leg ends stay
// narrower than the 9.5 base spacing, so neighbouring fingers
// keep their gap above the webbing.
const (
	fingerTipTaper = 0.90 // tip width / base width: near-parallel
	fingerEmbed    = 0.78 // leg reach into the palm, x width
	// Flare trimmed as fingers thickened (padding round): 7.2-wide
	// fingers at the old 1.30 flare would web the whole 9.5 gap.
	fingerFlare    = 1.22 // filled base width budget / finger width
	fingerLegFlare = 1.12 // leg-end width / finger width
)

// fingerPathSVG is the filled-U builder: pts is the finger's
// centreline (base first, tip last), width the base width. It
// emits ONE path -- the open U (up one leg, over the tip, down
// the other, legs flaring out at the bottom) with solid style
// fill and contour stroke. Fill implicitly closes across the leg
// ends inside the palm; the stroke never draws that chord, so
// no O bottom shows, and a digit lying on the palm is solid skin
// over it instead of a hollow outline loop.
func fingerPathSVG(name string, pts [][2]float64, width float64, st signStyle) digitSVG {
	n := len(pts)
	left := make([][2]float64, n)
	right := make([][2]float64, n)
	for i, p := range pts {
		// Direction at p: segment ahead, or behind for the tip.
		var dx, dy float64
		if i < n-1 {
			dx, dy = pts[i+1][0]-p[0], pts[i+1][1]-p[1]
		} else {
			dx, dy = p[0]-pts[i-1][0], p[1]-pts[i-1][1]
		}
		_, _, px, py := segPerp(dx, dy)
		frac := float64(i) / float64(n-1)
		hw := width / 2 * (1 - (1-fingerTipTaper)*frac)
		left[i] = [2]float64{p[0] + px*hw, p[1] + py*hw}
		right[i] = [2]float64{p[0] - px*hw, p[1] - py*hw}
	}
	tip := pts[n-1]
	ux, uy, _, _ := segPerp(tip[0]-pts[n-2][0], tip[1]-pts[n-2][1])
	cap := width / 2 * fingerTipTaper // semicircular tip, radius = tip half-width
	tipCap := [2]float64{tip[0] + ux*cap, tip[1] + uy*cap}
	// Base connection: from the centreline base, run back into the
	// palm, widening -- the curved fillet that replaces the oval's
	// closed bottom.
	bux, buy, bpx, bpy := segPerp(pts[1][0]-pts[0][0], pts[1][1]-pts[0][1])
	base := pts[0]
	// Legs end just below the base for fingers (at the webbing
	// level, curving out to meet the palm top edge); the thumb's
	// legs run deeper so they reach the palm edge they grow from
	// instead of ending mid-palm. The fill's implicit closing
	// chord between the leg ends lies inside the palm, same skin,
	// unstroked -- invisible, and the digit above it is solid.
	legFrac := 0.30
	if name == "thumb" {
		legFrac = 0.60
	}
	legC := [2]float64{base[0] - bux*width*fingerEmbed*legFrac, base[1] - buy*width*fingerEmbed*legFrac}
	legHW := width / 2 * fingerLegFlare
	legL := [2]float64{legC[0] + bpx*legHW, legC[1] + bpy*legHW}
	legR := [2]float64{legC[0] - bpx*legHW, legC[1] - bpy*legHW}

	mid := func(a, b [2]float64) [2]float64 { return [2]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2} }
	// smooth writes an open polyline through pts, quadratics via
	// edge midpoints so knuckle/curl points round instead of
	// kinking, endpoints exact (the U legs end where they flare).
	smooth := func(b *strings.Builder, poly [][2]float64) {
		fmt.Fprintf(b, `M%.1f %.1f`, poly[0][0], poly[0][1])
		for i := 1; i < len(poly)-1; i++ {
			m := mid(poly[i], poly[i+1])
			fmt.Fprintf(b, ` Q%.1f %.1f %.1f %.1f`, poly[i][0], poly[i][1], m[0], m[1])
		}
		last := poly[len(poly)-1]
		fmt.Fprintf(b, ` L%.1f %.1f`, last[0], last[1])
	}
	// One filled U: legs start at the flare, already curving
	// outward, so the finger grows out of the palm instead of
	// sitting on it; fill closes across the leg ends (unstroked,
	// inside the palm), stroke traces the open U only.
	outline := [][2]float64{legL}
	outline = append(outline, left...)
	outline = append(outline, tipCap)
	for i := n - 1; i >= 0; i-- {
		outline = append(outline, right[i])
	}
	outline = append(outline, legR)
	var b strings.Builder
	fmt.Fprintf(&b, `<path data-finger="%s" data-finger-shape="filled-u" d="`, name)
	smooth(&b, outline)
	fmt.Fprintf(&b, `" fill="%s" stroke="%s" stroke-width="%.1f" stroke-linecap="round" stroke-linejoin="round"/>`,
		st.Skin, st.Ink, 1.7*st.OutlineScale)
	return digitSVG(b.String())
}

// foldedSVG draws a folded finger as a solid filled knuckle dome
// merged into the palm: one filled-U path, the arc's ends flaring
// outward and down into the palm like the U fingers' legs, fill
// closing unstroked across the buried base -- a dome that grows
// out of the palm, not a bump sitting on it, and never a hollow
// arc over the palm fill.
// No fold crease, no inner shade arc: the dome's height against
// its neighbours is the whole signal (tucked = visibly shorter
// than selected).
func foldedSVG(name string, x, y, r float64) digitSVG {
	return foldedSVGStyled(name, x, y, r, styleOrDefault(""))
}

func foldedSVGStyled(name string, x, y, r float64, st signStyle) digitSVG {
	top := y - r*1.02
	bot := y + r*0.62
	// Padded dome: taller and fuller-shouldered than the old bump,
	// ends flare to +-1.08r (narrower than the base spacing, so
	// neighbouring domes keep a valley between them) and drop
	// below bot, curving into the palm.
	arc := fmt.Sprintf(`M%.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f`,
		x-r*1.08, bot+r*0.18, x-r*0.98, bot-r*0.10, x-r*0.94, top+r*0.58,
		x, top-r*0.38, x+r*0.94, top+r*0.58,
		x+r*0.98, bot-r*0.10, x+r*1.08, bot+r*0.18)
	return digitSVG(fmt.Sprintf(`<path data-finger="%s" data-folded="1" data-finger-shape="filled-u" d="%s" fill="%s" stroke="%s" stroke-width="%.1f" stroke-linecap="round"/>`,
		name, arc, st.Skin, st.Ink, 1.7*st.OutlineScale))
}

func handSVG(x, y float64, shape string, mirror, orientation float64) string {
	return handSVGDepth(x, y, 0, shape, mirror, orientation)
}

// handSVGDepth draws the hand at a signing-space depth: perspective
// scale from projectSign, so a forward hand is visibly larger than a
// body-plane hand at the same x/y. The shape name resolves to its
// per-finger preset spec; drawing itself lives in signhand.go.
func handSVGDepth(x, y, depth float64, shape string, mirror, orientation float64) string {
	spec, _ := presetHandSpec(shape)
	return handSpecSVG(x, y, depth, spec, shape, mirror, orientation)
}

// handPoseSVG draws a pose hand: the per-finger spec when the pose
// carries one, else the shape category's preset.
func handPoseSVG(x, y, depth float64, shape string, spec *signHandSpec, mirror, orientation float64) string {
	return handPoseSVGStyled(x, y, depth, shape, spec, mirror, orientation, styleOrDefault(""))
}

func handPoseSVGStyled(x, y, depth float64, shape string, spec *signHandSpec, mirror, orientation float64, st signStyle) string {
	if spec != nil {
		return handSpecSVGStyled(x, y, depth, *spec, "spec", mirror, orientation, st)
	}
	preset, _ := presetHandSpec(shape)
	return handSpecSVGStyled(x, y, depth, preset, shape, mirror, orientation, st)
}

// armSVGDepth draws the two-segment arm from the avatar's actual
// 3-D shoulder (which leans/turns/reaches with the body) to a hand
// at depth: the forearm thickens toward the viewer, the elbow sits
// at mid-depth and tucks in as the hand comes forward
// (foreshortening), so the arm reads as coming forward out of a
// body that is itself in the space, not sliding across a backdrop.
func armSVGDepth(shoulder signPoint3, hand [2]float64, depth, side float64) string {
	return armSVGDepthStyled(shoulder, hand, depth, side, styleOrDefault(""))
}

func armSVGDepthStyled(shoulder signPoint3, hand [2]float64, depth, side float64, st signStyle) string {
	sx, sy, sscale := projectSign(shoulder)
	hx, hy, hscale := projectSign(signPoint3{hand[0], hand[1], depth})
	foreshorten := 1 - 0.35*math.Max(0, clampDepth(depth)-shoulder.z)
	elbow := signPoint3{
		(shoulder.x+hand[0])/2 + side*42*foreshorten,
		math.Max(shoulder.y, hand[1]) + 38*foreshorten,
		(shoulder.z + depth) / 2,
	}
	ex, ey, _ := projectSign(elbow)
	// Sleeve width interpolates shoulder->hand scale along the arm;
	// a single stroke takes the mean, still visibly thicker when
	// the whole arm is forward.
	mean := (sscale + hscale) / 2
	outer, inner := 34*mean*st.ArmScale, 27*mean*st.ArmScale
	out := fmt.Sprintf(`<path data-arm-shoulder="%.1f,%.1f" d="M%.1f %.1f Q%.1f %.1f %.1f %.1f" fill="none" stroke="%s" stroke-width="%.1f" stroke-linecap="round"/><path d="M%.1f %.1f Q%.1f %.1f %.1f %.1f" fill="none" stroke="%s" stroke-width="%.1f" stroke-linecap="round"/>`,
		sx, sy, sx, sy, ex, ey, hx, hy, st.ArmOutline, outer, sx, sy, ex, ey, hx, hy, st.Arm, inner)
	// Point on the arm curve at its midpoint (the elbow is the
	// quadratic control point, which floats off the drawn arm).
	midx, midy := 0.25*sx+0.5*ex+0.25*hx, 0.25*sy+0.5*ey+0.25*hy
	if st.Mode == "line" {
		// Joint dots: shoulder, elbow, wrist -- the line figure's
		// skeleton made explicit, so arm geometry reads at a glance.
		for _, j := range []struct {
			name string
			x, y float64
		}{{"shoulder", sx, sy}, {"elbow", midx, midy}, {"wrist", hx, hy}} {
			out += fmt.Sprintf(`<circle data-joint="%s" cx="%.1f" cy="%.1f" r="5" fill="%s"/>`, j.name, j.x, j.y, st.Ink)
		}
	}
	if st.Mode == "robot" {
		// Segmented arm: panel rings at elbow and mid-forearm.
		out += fmt.Sprintf(`<circle data-arm-panel="elbow" cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="%s" stroke-width="3"/><circle data-arm-panel="forearm" cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="%s" stroke-width="3"/>`,
			midx, midy, 13*mean, st.Ink, (midx+hx)/2, (midy+hy)/2, 11*mean, st.Ink)
	}
	return out
}

// handShadowSVG drops a soft shadow from the hand onto the
// signing-space plane: lower and larger as the hand comes forward,
// which is the depth cue a signer\'s hands give over a table.
func handShadowSVG(hand [2]float64, depth float64) string {
	return handShadowSVGStyled(hand, depth, styleOrDefault(""))
}

func handShadowSVGStyled(hand [2]float64, depth float64, st signStyle) string {
	if hand[1] < 250 {
		return "" // hands up by the face cast no plane shadow
	}
	sx, _, scale := projectSign(signPoint3{hand[0], hand[1], depth})
	// Shadow lands on the plane at the hand's depth, however high
	// the hand is: plane y runs 355 (body) to 562 (front edge).
	cy := 355 + (clampDepth(depth)+0.5)/1.5*207
	return fmt.Sprintf(`<ellipse data-hand-shadow="%.2f" cx="%.1f" cy="%.1f" rx="%.1f" ry="%.1f" fill="%s" opacity="%.2f"/>`,
		depth, sx, cy, 36*scale*st.HandScale, 10*scale, st.Shadow, 0.10+0.07*clampDepth(depth))
}

// signingSpaceSVG is the volume the signer sits behind: a back
// wall at the body plane and a floor trapezoid widening toward the
// viewer. The avatar is recessed against the back wall, smaller
// and higher; the floor is the foreground hands sign over. Depth
// grid lines widen and drop toward the viewer.
func signingSpaceSVG() string {
	return signingSpaceSVGStyled(styleOrDefault(""))
}

func signingSpaceSVGStyled(st signStyle) string {
	// Showcase polish 2026-12-30: the perspective box (walls, floor
	// grid) made the signer look small inside a wireframe room and
	// read as a checkered shirt over the waist. What matters is the
	// signer, hands and face; depth is carried by hand size, shadow
	// and locus markers. So: one soft ground ellipse and a faint
	// horizon arc, nothing else competing with the signing.
	return fmt.Sprintf(`<g data-signing-space="tilted-plane" data-camera="recessed-avatar"><ellipse cx="320" cy="540" rx="255" ry="46" fill="%s" fill-opacity="0.16"/><path d="M70 540 Q320 492 570 540" fill="none" stroke="%s" stroke-width="2" opacity="0.22"/></g>`,
		st.SpaceFront, st.Space)
}

// signingSpaceFrontSVG kept as a no-op layer: the foreground floor
// grid over the waist is gone (see above); the function remains so
// frame composition order is unchanged.
func signingSpaceFrontSVG() string {
	return signingSpaceFrontSVGStyled(styleOrDefault(""))
}

func signingSpaceFrontSVGStyled(st signStyle) string {
	return fmt.Sprintf(`<g data-signing-space="front-edge"></g>`)
}

type signSegment struct {
	tok        signToken
	entry      signEntry
	start, dur float64
	// letter/letterDef are set for fingerspelling letter segments:
	// an FS- token with a codified manual alphabet expands to one
	// segment per letter, each rendered from the letter's spec.
	letter    string
	letterDef signLetter
}

// mustEntry is entryFor for call sites past validation, where the
// entry is known to exist (zero entry otherwise, as before).
func mustEntry(engine signLanguageEngine, lex signLexicon, tok signToken) signEntry {
	entry, _ := engine.entryFor(lex, tok)
	return entry
}

func segmentDuration(tok signToken, lex signLexicon) float64 {
	return segmentDurationEngine(tok, lex, genericSignEngine())
}

func segmentDurationEngine(tok signToken, lex signLexicon, engine signLanguageEngine) float64 {
	if tok.PauseDur > 0 {
		return tok.PauseDur
	}
	entry, _ := engine.entryFor(lex, tok)
	d := entry.Duration
	if d <= 0 {
		d = .8
	}
	if tok.Fingerspelled != "" && engine.FingerspellingRate > 0 {
		// Fingerspelling takes letter time: FS-JOAO is four letters,
		// not one gloss beat, at the engine's codified rate. With a
		// codified alphabet the letter time IS the duration (the
		// token renders as letter segments); without one it is a
		// floor over the lexicon entry's duration.
		fs := float64(len([]rune(tok.Fingerspelled))) * engine.FingerspellingRate
		if len(engine.ManualAlphabet) > 0 || fs > d {
			d = fs
		}
	}
	if tok.Hold {
		d *= 1.45
	}
	for _, mk := range tok.Markers {
		switch mk {
		case "fast":
			d *= 0.68
		case "slow":
			d *= 1.45
		}
	}
	return d
}

func tokenDuration(tok signToken, lex signLexicon) float64 {
	return segmentDuration(tok, lex) * float64(tok.Repeat)
}

func tokenDurationEngine(tok signToken, lex signLexicon, engine signLanguageEngine) float64 {
	return segmentDurationEngine(tok, lex, engine) * float64(tok.Repeat)
}

func signSegments(u signUtterance, lex signLexicon) []signSegment {
	var segs []signSegment
	t := 0.0
	for _, tok := range u.Tokens {
		d := segmentDurationEngine(tok, lex, u.Engine)
		if tok.Fingerspelled != "" && len(u.Engine.ManualAlphabet) > 0 {
			letters := []rune(tok.Fingerspelled)
			per := d / float64(len(letters))
			for r := 0; r < tok.Repeat; r++ {
				for _, ch := range letters {
					letter := string(ch)
					segs = append(segs, signSegment{
						tok: tok, entry: mustEntry(u.Engine, lex, tok), start: t, dur: per,
						letter: letter, letterDef: u.Engine.ManualAlphabet[letter],
					})
					t += per
				}
			}
			continue
		}
		for r := 0; r < tok.Repeat; r++ {
			segs = append(segs, signSegment{tok: tok, entry: mustEntry(u.Engine, lex, tok), start: t, dur: d})
			t += d
		}
	}
	return segs
}

func blendPose(a, b signPose, k float64) signPose {
	k = smooth(math.Max(0, math.Min(1, k)))
	p := b
	// Hands travel in a slight arc between signs, as hands do;
	// a straight-line slide reads as teleporting through the torso.
	lift := math.Sin(k*math.Pi) * 14
	p.LeftHand = [2]float64{lerp(a.LeftHand[0], b.LeftHand[0], k), lerp(a.LeftHand[1], b.LeftHand[1], k) - lift}
	p.RightHand = [2]float64{lerp(a.RightHand[0], b.RightHand[0], k), lerp(a.RightHand[1], b.RightHand[1], k) - lift}
	p.LeftDepth = lerp(a.LeftDepth, b.LeftDepth, k)
	p.RightDepth = lerp(a.RightDepth, b.RightDepth, k)
	p.HeadTilt = lerp(a.HeadTilt, b.HeadTilt, k)
	p.HeadPitch = lerp(a.HeadPitch, b.HeadPitch, k)
	p.HeadYaw = lerp(a.HeadYaw, b.HeadYaw, k)
	p.LeftOrientation = lerpAngle(a.LeftOrientation, b.LeftOrientation, k)
	p.RightOrientation = lerpAngle(a.RightOrientation, b.RightOrientation, k)
	if k < .5 {
		p.LeftShape, p.RightShape, p.Brow, p.Mouth, p.Gaze, p.Contact, p.Eyelids = a.LeftShape, a.RightShape, a.Brow, a.Mouth, a.Gaze, a.Contact, a.Eyelids
		p.LeftHandSpec, p.RightHandSpec = a.LeftHandSpec, a.RightHandSpec
	}
	return p
}

// fingerspellPose renders one manual-alphabet letter: dominant
// hand up at shoulder height in neutral space, shaped by the
// letter's spec at the letter's orientation, other hand at rest.
// Motion letters move: hook (J) dips in a small hook, trace (Z)
// draws its path across the segment. This is the schematic letter
// rendering -- the shapes are the codified specs, not traced forms.
func fingerspellPose(seg signSegment, f float64) signPose {
	def := seg.letterDef
	p := signPose{
		LeftHand: [2]float64{235, 455}, RightHand: [2]float64{440, 292},
		LeftDepth: .15, RightDepth: .35,
		LeftShape: "open", RightHandSpec: &def.Spec,
		RightOrientation: def.Orientation,
	}
	switch def.Motion {
	case "hook":
		k := math.Sin(f * math.Pi)
		p.RightHand[0] -= 9 * k
		p.RightHand[1] += 15 * k
	case "trace":
		// Z path: right, down-left, right -- in thirds.
		pts := [][2]float64{{0, 0}, {17, -11}, {-13, 10}, {17, 10}}
		x := f * 3
		i := int(math.Floor(x))
		if i > 2 {
			i = 2
		}
		lf := x - float64(i)
		p.RightHand[0] += lerp(pts[i][0], pts[i+1][0], lf)
		p.RightHand[1] += lerp(pts[i][1], pts[i+1][1], lf)
	}
	return p
}

func segmentPose(u signUtterance, seg signSegment, f float64) signPose {
	if seg.letter != "" {
		return u.Engine.applyScopes(fingerspellPose(seg, f), seg.tok.Scopes, f)
	}
	if seg.tok.PauseDur > 0 {
		// Rest pose: hands down, neutral face. Scopes still apply so a
		// pause inside [? ...] keeps the question face.
		return u.Engine.applyScopes(signPose{
			LeftHand: [2]float64{235, 455}, RightHand: [2]float64{405, 455},
			LeftDepth: .15, RightDepth: .15,
			LeftShape: "open", RightShape: "open",
		}, seg.tok.Scopes, f)
	}
	if seg.tok.Hold {
		f = math.Min(1, f/0.65) // move, then hold the final pose
	}
	return u.Engine.applyScopes(poseForToken(seg.tok, seg.entry, f), seg.tok.Scopes, f)
}

// poseAtTime resolves the whole timeline, crossfading 140ms at segment
// boundaries (coarticulation) so hands travel between signs.
func poseAtTime(u signUtterance, lex signLexicon, elapsed float64) (signPose, signSegment, float64) {
	segs := signSegments(u, lex)
	total := segs[len(segs)-1].start + segs[len(segs)-1].dur
	if elapsed > total {
		elapsed = total
	}
	if elapsed < 0 {
		elapsed = 0
	}
	idx := len(segs) - 1
	for i, seg := range segs {
		if elapsed >= seg.start && elapsed <= seg.start+seg.dur {
			idx = i
			break
		}
	}
	seg := segs[idx]
	f := (elapsed - seg.start) / seg.dur
	pose := segmentPose(u, seg, f)
	const fade = 0.18
	if idx > 0 && elapsed-seg.start < fade {
		prev := segmentPose(u, segs[idx-1], 1)
		pose = blendPose(prev, pose, (elapsed-seg.start)/fade)
	}
	if u.Dominant == "left" {
		pose = mirrorSignPose(pose)
	}
	return pose, seg, f
}

// mirrorSignPose flips a pose for a left-dominant signer: hands swap
// sides and roles, loci mirror with them (frame drawing mirrors
// locus markers to match), gaze/yaw invert. Depth is unchanged --
// toward the viewer is toward the viewer for either hand.
func mirrorSignPose(p signPose) signPose {
	p.LeftHand, p.RightHand = [2]float64{640 - p.RightHand[0], p.RightHand[1]}, [2]float64{640 - p.LeftHand[0], p.LeftHand[1]}
	p.LeftDepth, p.RightDepth = p.RightDepth, p.LeftDepth
	p.LeftShape, p.RightShape = p.RightShape, p.LeftShape
	p.LeftHandSpec, p.RightHandSpec = p.RightHandSpec, p.LeftHandSpec
	p.LeftOrientation, p.RightOrientation = -p.RightOrientation, -p.LeftOrientation
	p.HeadYaw = -p.HeadYaw
	p.HeadTilt = -p.HeadTilt
	switch p.Gaze {
	case "left":
		p.Gaze = "right"
	case "right":
		p.Gaze = "left"
	}
	return p
}

// signRenderOptions carries presentation-only render choices. None
// of these touch the .sgn encoding, the lexicon, the timeline or
// the VTT track: they change what a frame shows, never what the
// utterance means.
type signRenderOptions struct {
	// Hints draws subtitle-style learning hints over the frame:
	// the current fingerspelled letter (large, with the spelled
	// word building up letter by letter) and, for handshape-
	// carrying glosses, "GLOSS · handshape: name". Default ON --
	// they help a learner pick up TTV output. Turn them OFF for
	// clean output and always for comprehension testing, where the
	// hint would give the answer away.
	Hints bool
	// Style names a signer presentation from signStyles()
	// (signstyle.go): palette/proportions only, e.g. "big-hands"
	// or "blueprint". Empty is the default avatar. Presentation
	// only, like Hints: it never enters any text output.
	Style string
}

var signDefaultRenderOptions = signRenderOptions{Hints: true}

// signHint is one frame's learning hint, resolved from the current
// segment. Kind is "fs" (fingerspelling: Letter is the letter on
// screen, Progress the spelled word so far, e.g. "J O A _") or
// "handshape" / "fallback" (Text is the full hint line; fallback
// names the donor form a borrowed whole sign stands in for).
type signHint struct {
	Kind     string
	Letter   string
	Progress string
	Text     string
}

// handshapeDisplayName humanises a HandshapeName for the hint line:
// "letter-F" reads "letter F"; preset names pass through.
func handshapeDisplayName(name string) string {
	if strings.HasPrefix(name, "letter-") {
		return "letter " + strings.TrimPrefix(name, "letter-")
	}
	return name
}

// presetNameForSpec names an entry-level handshape spec for the
// hint line: the preset it matches, or "custom" for a composed
// per-finger spec.
func presetNameForSpec(spec *signHandSpec) string {
	if spec == nil {
		return ""
	}
	for name, p := range signShapePresets() {
		if p.signature() == spec.signature() {
			return name
		}
	}
	return "custom"
}

// signHintAt resolves the learning hint for the segment playing at
// elapsed, or nil when the segment carries nothing a hint teaches.
// Fingerspelling wins over the handshape hint (a letter segment's
// token is FS-..., which carries no ^hs: of its own in practice).
func signHintAt(u signUtterance, lex signLexicon, elapsed float64) *signHint {
	segs := signSegments(u, lex)
	idx := -1
	for i, seg := range segs {
		if elapsed >= seg.start && elapsed <= seg.start+seg.dur {
			idx = i
			break
		}
	}
	if idx < 0 {
		idx = len(segs) - 1
	}
	seg := segs[idx]
	if seg.letter != "" {
		// Position within this FS token's run of letter segments:
		// walk back to the first letter of the same spelled word.
		start := idx
		for start > 0 && segs[start-1].letter != "" && segs[start-1].tok.Fingerspelled == seg.tok.Fingerspelled && segs[start-1].tok.Raw == seg.tok.Raw {
			start--
		}
		pos := idx - start
		letters := []rune(seg.tok.Fingerspelled)
		parts := make([]string, len(letters))
		for i, ch := range letters {
			if i <= pos {
				parts[i] = string(ch)
			} else {
				parts[i] = "_"
			}
		}
		return &signHint{Kind: "fs", Letter: seg.letter, Progress: strings.Join(parts, " ")}
	}
	if seg.entry.wholeSignFallback() {
		// The borrowed sign teaches its own status: caption gloss
		// stays the target gloss (VANDAAG), the pill names the
		// donor form it is standing in for.
		return &signHint{Kind: "fallback", Text: seg.tok.Gloss +
			" · fallback: " + fallbackDonorAcronym(seg.entry.FallbackDonor) +
			" " + seg.entry.FallbackGloss + " (not documented " + u.Engine.Acronym + ")"}
	}
	name := seg.tok.HandshapeName
	if name == "" && strings.HasPrefix(seg.tok.Gloss, "NAME-SIGN") && seg.entry.Handshape != nil {
		// A name sign whose handshape lives in its lexicon entry
		// (the ASL convention) still teaches via the hint line.
		name = presetNameForSpec(seg.entry.Handshape)
	}
	if name == "" {
		return nil
	}
	return &signHint{Kind: "handshape", Text: seg.tok.Gloss + " · handshape: " + handshapeDisplayName(name)}
}

// signHintSVG draws the hint in the top-left of the frame, clear of
// the signer, the loci and the caption bar: a dark tile with the
// current letter for fingerspelling, a light pill for the
// handshape line. Pure presentation -- like a caption, it is not
// part of the sign.
func signHintSVG(h *signHint) string {
	return signHintSVGStyled(h, styleOrDefault(""))
}

func signHintSVGStyled(h *signHint, st signStyle) string {
	if h == nil {
		return ""
	}
	switch h.Kind {
	case "fs":
		return fmt.Sprintf(`<g data-hint="fs" data-hint-letter="%s"><rect x="20" y="20" width="72" height="86" rx="12" fill="%s"/><text x="56" y="82" text-anchor="middle" font-family="sans-serif" font-size="54" font-weight="700" fill="%s">%s</text><text x="22" y="138" font-family="sans-serif" font-size="26" font-weight="700" fill="%s">%s</text></g>`,
			xmlEscape(h.Letter), st.HintTileBG, st.HintTileInk, xmlEscape(h.Letter), st.HintProgress, xmlEscape(h.Progress))
	case "handshape", "fallback":
		w := float64(len([]rune(h.Text)))*10.6 + 36
		stroke := st.HintStroke
		if h.Kind == "fallback" {
			stroke = st.HintFallbackStroke // orange, never red/green alone
		}
		return fmt.Sprintf(`<g data-hint="`+h.Kind+`"><rect x="20" y="20" width="%.0f" height="42" rx="21" fill="%s" opacity="0.94" stroke="`+stroke+`" stroke-width="2"/><text x="38" y="48" font-family="sans-serif" font-size="19" font-weight="700" fill="%s">%s</text></g>`,
			w, st.HintPillBG, st.HintPillInk, xmlEscape(h.Text))
	}
	return ""
}

func signFrameSVG(u signUtterance, lex signLexicon, elapsed float64) string {
	return signFrameSVGWithOptions(u, lex, elapsed, signDefaultRenderOptions)
}

func signFrameSVGWithOptions(u signUtterance, lex signLexicon, elapsed float64, opts signRenderOptions) string {
	st := styleOrDefault(opts.Style)
	pose, curSeg, _ := poseAtTime(u, lex, elapsed)
	cur := curSeg
	browY, browTilt := 216.0, 0.0
	if pose.Brow == "raise" {
		browY = 194 // deliberately legible at contact-sheet size
	}
	if pose.Brow == "furrow" {
		browY = 226
		browTilt = 11
	}
	gazeX, gazeY := 0.0, 0.0
	switch pose.Gaze {
	case "left":
		gazeX = -7
	case "right":
		gazeX = 7
	case "down":
		gazeY = 6
	case "up":
		gazeY = -6
	}
	eyelidSVG := ""
	switch pose.Eyelids {
	case "wide":
		eyelidSVG = fmt.Sprintf(`<circle cx="285" cy="232" r="13" fill="none" stroke="%s" stroke-width="3"/><circle cx="355" cy="232" r="13" fill="none" stroke="%s" stroke-width="3"/>`, st.Feature, st.Feature)
	case "narrow":
		eyelidSVG = fmt.Sprintf(`<path d="M270 226 L300 226 M340 226 L370 226" stroke="%s" stroke-width="5" stroke-linecap="round"/>`, st.Feature)
	case "closed":
		eyelidSVG = fmt.Sprintf(`<path d="M270 234 Q285 242 300 234 M340 234 Q355 242 370 234" fill="none" stroke="%s" stroke-width="5" stroke-linecap="round"/>`, st.Feature)
	}
	mouth := fmt.Sprintf(`<path d="M300 275 Q320 286 340 275" fill="none" stroke="%s" stroke-width="5" stroke-linecap="round"/>`, st.Feature)
	switch pose.Mouth {
	case "open":
		mouth = fmt.Sprintf(`<ellipse cx="320" cy="278" rx="13" ry="17" fill="%s"/>`, st.MouthFill)
	case "round":
		mouth = fmt.Sprintf(`<circle cx="320" cy="278" r="10" fill="%s"/>`, st.MouthFill)
	case "teeth":
		mouth = fmt.Sprintf(`<rect x="298" y="268" width="44" height="16" rx="7" fill="%s" stroke="%s" stroke-width="4"/><path d="M309 268 L309 284 M320 268 L320 284 M331 268 L331 284" stroke="%s" stroke-width="2"/>`, st.Teeth, st.Feature, st.Feature)
	case "flat":
		mouth = fmt.Sprintf(`<path d="M302 278 L338 278" stroke="%s" stroke-width="5" stroke-linecap="round"/>`, st.Feature)
	}
	if st.Mode == "robot" {
		// Mouth sits below the visor on the metal face: dark ink,
		// whatever the visor feature colour is.
		mouth = strings.ReplaceAll(mouth, st.Feature, st.Ink)
		if pose.Mouth == "open" || pose.Mouth == "round" {
			mouth = strings.ReplaceAll(mouth, st.MouthFill, st.Ink)
		}
	}
	// The avatar body in the same 3-D space as the hands: lean,
	// yaw and pitch derived from the pose, shoulders/neck/head all
	// projected points. Head pitch/yaw from scopes add on top.
	body := avatarBodyForPose(pose)
	gazeX += body.Yaw * 4 // eyes travel with the body turn
	headDX := pose.HeadYaw*0.9 + (body.HeadCentre.x - 320)
	headDY := pose.HeadPitch*1.1 + (body.HeadCentre.y - 245)
	var loci strings.Builder
	for _, l := range boundLoci(u) {
		pt := u.locusPoint3(l)
		if u.Dominant == "left" {
			pt.x = 640 - pt.x
		}
		sx, sy, scale := projectSign(pt)
		fmt.Fprintf(&loci, `<g data-locus="%s" data-depth="%.2f"><circle cx="%.0f" cy="%.0f" r="%.0f" fill="%s" fill-opacity="0.55" stroke="%s" stroke-width="3"/><text x="%.0f" y="%.0f" text-anchor="middle" font-family="sans-serif" font-size="20" font-weight="700" fill="%s">%s</text></g>`, l, pt.z, sx, sy, 11*scale, st.LocusFill, st.LocusStroke, sx, sy-20*scale, st.LocusInk, l)
	}
	if cur.tok.From != "" && cur.tok.To != "" {
		a, b := u.locusPoint3(cur.tok.From), u.locusPoint3(cur.tok.To)
		if u.Dominant == "left" {
			a.x, b.x = 640-a.x, 640-b.x
		}
		ax, ay, _ := projectSign(a)
		bx, by, _ := projectSign(b)
		// Control point at mid-depth, lifted: the dashed path bows
		// through signing space, and its screen slope shows the
		// toward/away component when depths differ (s>b vs b>s).
		mx, my, _ := projectSign(signPoint3{(a.x + b.x) / 2, math.Min(a.y, b.y) - 72, (a.z + b.z) / 2})
		fmt.Fprintf(&loci, `<path data-agreement="%s&gt;%s" d="M%.0f %.0f Q%.0f %.0f %.0f %.0f" fill="none" stroke="%s" stroke-width="3" stroke-dasharray="7 8" opacity="0.65"/>`, cur.tok.From, cur.tok.To, ax, ay, mx, my, bx, by, st.LocusStroke)
	}
	contactSVG := ""
	if pose.Contact != "" {
		mid := signPoint3{(pose.LeftHand[0] + pose.RightHand[0]) / 2, (pose.LeftHand[1] + pose.RightHand[1]) / 2, (pose.LeftDepth + pose.RightDepth) / 2}
		// For one-hand-to-body contact the midpoint is off; anchor near
		// the dominant (right) hand when hands are far apart.
		if math.Hypot(pose.LeftHand[0]-pose.RightHand[0], pose.LeftHand[1]-pose.RightHand[1]) > 150 {
			mid = signPoint3{pose.RightHand[0], pose.RightHand[1], pose.RightDepth}
		}
		mx, my, mscale := projectSign(mid)
		contactSVG = fmt.Sprintf(`<g data-contact="%s" fill="none" stroke="%s" stroke-width="4"><circle cx="%.0f" cy="%.0f" r="%.0f" opacity="0.85"/><circle cx="%.0f" cy="%.0f" r="%.0f" opacity="0.4"/></g>`, xmlEscape(pose.Contact), st.Contact, mx, my, 26*mscale, mx, my, 38*mscale)
	}
	// Hands/arms projected; farther hand drawn first so the nearer
	// hand occludes it, as in real signing space.
	lhx, lhy, _ := projectSign(signPoint3{pose.LeftHand[0], pose.LeftHand[1], pose.LeftDepth})
	rhx, rhy, _ := projectSign(signPoint3{pose.RightHand[0], pose.RightHand[1], pose.RightDepth})
	leftArm := armSVGDepthStyled(body.LeftShoulder, pose.LeftHand, pose.LeftDepth, -1, st)
	rightArm := armSVGDepthStyled(body.RightShoulder, pose.RightHand, pose.RightDepth, 1, st)
	leftHand := handPoseSVGStyled(lhx, lhy, pose.LeftDepth, pose.LeftShape, pose.LeftHandSpec, -1, pose.LeftOrientation, st)
	rightHand := handPoseSVGStyled(rhx, rhy, pose.RightDepth, pose.RightShape, pose.RightHandSpec, 1, pose.RightOrientation, st)
	arms, hands := leftArm+rightArm, leftHand+rightHand
	if pose.RightDepth < pose.LeftDepth {
		arms, hands = rightArm+leftArm, rightHand+leftHand
	}
	shadows := handShadowSVGStyled(pose.LeftHand, pose.LeftDepth, st) + handShadowSVGStyled(pose.RightHand, pose.RightDepth, st)
	scope := ""
	if len(cur.tok.Scopes) > 0 {
		scope = " [" + strings.Join(cur.tok.Scopes, " ") + "]"
	}
	hintSVG := ""
	if opts.Hints {
		hintSVG = signHintSVGStyled(signHintAt(u, lex, elapsed), st)
	}
	headSVG := signHeadSVG(st, pose, body, headDX, headDY, browY, browTilt, gazeX, gazeY, eyelidSVG, mouth)
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="550" height="570" viewBox="45 70 550 570" data-style="%s">
<rect width="640" height="640" fill="%s"/>
%s
%s
%s
%s
%s
%s
%s
%s%s
%s<rect x="70" y="548" width="500" height="58" rx="14" fill="%s" opacity="0.92"/>
<text x="320" y="585" text-anchor="middle" font-family="sans-serif" font-size="28" font-weight="700" fill="%s">%s%s</text>
<text x="320" y="630" text-anchor="middle" font-family="sans-serif" font-size="15" fill="%s">schematic prototype · placeholder forms · not %s</text>
</svg>`, st.Name, st.BG, signingSpaceSVGStyled(st), avatarTorsoSVGStyled(body, st), signingSpaceFrontSVGStyled(st), loci.String(), shadows, arms,
		headSVG,
		hands, contactSVG,
		hintSVG, st.CaptionBG, st.CaptionInk,
		xmlEscape(cur.tok.Raw), xmlEscape(scope), st.SubInk, xmlEscape(u.Engine.Acronym))
}

func signDuration(u signUtterance, lex signLexicon) float64 {
	total := 0.0
	for _, tok := range u.Tokens {
		total += tokenDurationEngine(tok, lex, u.Engine)
	}
	return total
}

func renderSignVideo(u signUtterance, lex signLexicon, out string, fps int) error {
	return renderSignVideoWithOptions(u, lex, out, fps, signDefaultRenderOptions)
}

func renderSignVideoWithOptions(u signUtterance, lex signLexicon, out string, fps int, opts signRenderOptions) error {
	if fps <= 0 {
		fps = 24
	}
	dur := signDuration(u, lex)
	frames := int(math.Ceil(dur * float64(fps)))
	cmd := exec.Command("ffmpeg", "-y", "-f", "image2pipe", "-framerate", strconv.Itoa(fps), "-i", "-",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart", out)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	for i := 0; i < frames; i++ {
		svg := signFrameSVGWithOptions(u, lex, float64(i)/float64(fps), opts)
		rsvg := exec.Command("rsvg-convert", "-w", "640", "-h", "640")
		rsvg.Stdin = strings.NewReader(svg)
		rsvg.Stdout = stdin
		rsvg.Stderr = os.Stderr
		if err := rsvg.Run(); err != nil {
			stdin.Close()
			cmd.Wait()
			return fmt.Errorf("rsvg-convert: %w", err)
		}
	}
	stdin.Close()
	return cmd.Wait()
}

func vttTime(sec float64) string {
	ms := int(sec*1000 + 0.5)
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, (ms/60000)%60, (ms/1000)%60, ms%1000)
}

// signVTT emits gloss captions aligned to segments, so a signed video
// carries a correctable text track (the lattice surface, in miniature).
func signVTT(u signUtterance, lex signLexicon) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for _, seg := range signSegments(u, lex) {
		label := seg.tok.Raw
		if seg.letter != "" {
			label += " (" + seg.letter + ")"
		}
		if len(seg.tok.Scopes) > 0 {
			label += " [" + strings.Join(seg.tok.Scopes, " ") + "]"
		}
		fmt.Fprintf(&b, "%s --> %s\n%s\n\n", vttTime(seg.start), vttTime(seg.start+seg.dur), label)
	}
	return b.String()
}

type signTimelineEntry struct {
	Start         float64  `json:"start"`
	End           float64  `json:"end"`
	Gloss         string   `json:"gloss"`
	Raw           string   `json:"raw"`
	From          string   `json:"from,omitempty"`
	To            string   `json:"to,omitempty"`
	Hand          string   `json:"hand,omitempty"`
	Fingerspelled string   `json:"fingerspelled,omitempty"`
	Letter        string   `json:"letter,omitempty"`
	Handshape     string   `json:"handshape,omitempty"`
	FallbackDonor string   `json:"fallback_donor,omitempty"`
	Loan          bool     `json:"loan,omitempty"`
	Placement     string   `json:"placement,omitempty"`
	Quirks        []string `json:"quirks,omitempty"`
	Markers       []string `json:"markers,omitempty"`
	Scopes        []string `json:"scopes,omitempty"`
}

func signTimelineJSON(u signUtterance, lex signLexicon) ([]byte, error) {
	var out []signTimelineEntry
	for _, seg := range signSegments(u, lex) {
		out = append(out, signTimelineEntry{
			Start: seg.start, End: seg.start + seg.dur,
			Gloss: seg.tok.Gloss, Raw: seg.tok.Raw,
			From: seg.tok.From, To: seg.tok.To, Hand: seg.tok.Hand,
			Fingerspelled: seg.tok.Fingerspelled, Letter: seg.letter,
			Handshape: seg.tok.HandshapeName, FallbackDonor: seg.tok.FallbackDonor, Loan: seg.tok.Loan,
			Placement: seg.tok.Placement, Quirks: seg.tok.Quirks,
			Markers: seg.tok.Markers, Scopes: seg.tok.Scopes,
		})
	}
	return json.MarshalIndent(out, "", "  ")
}

// signSheetSVG is the visual QA contact sheet: midpoint frame per
// segment, wrapped at four columns so long utterances stay readable.
func signSheetSVG(u signUtterance, lex signLexicon) string {
	return signSheetSVGWithOptions(u, lex, signDefaultRenderOptions)
}

func signSheetSVGWithOptions(u signUtterance, lex signLexicon, opts signRenderOptions) string {
	segs := signSegments(u, lex)
	cols := 4
	if len(segs) < cols {
		cols = len(segs)
	}
	rows := (len(segs) + 3) / 4
	var cells strings.Builder
	for i, seg := range segs {
		x, y := (i%4)*320, (i/4)*320
		frame := signFrameSVGWithOptions(u, lex, seg.start+seg.dur/2, opts)
		// Cell header must match signFrameSVGWithOptions' current
		// header exactly; when the showcase crop changed it, this
		// replace silently stopped matching and every cell stacked
		// at the origin. Test pins x/y placement.
		frame = strings.Replace(frame, `<svg xmlns="http://www.w3.org/2000/svg" width="550" height="570" viewBox="45 70 550 570" data-style="`+styleOrDefault(opts.Style).Name+`">`,
			fmt.Sprintf(`<svg x="%d" y="%d" width="320" height="320" viewBox="45 70 550 570">`, x, y), 1)
		cells.WriteString(frame)
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d"><rect width="%d" height="%d" fill="%s"/>%s</svg>`,
		cols*320, rows*320, cols*320, rows*320, cols*320, rows*320, styleOrDefault(opts.Style).BG, cells.String())
}

func runSign(args []string) error {
	var input, out, lexPath, sheet, captions, timeline, lang, enginePath string
	var alphabetSheet, handshapeSheet, contourSheet, filledUSheet string
	fps := 24
	checkOnly := false
	renderOpts := signDefaultRenderOptions
	listLanguages := ""
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "--alphabet="):
			alphabetSheet = strings.TrimPrefix(a, "--alphabet=")
		case strings.HasPrefix(a, "--handsheet="):
			handshapeSheet = strings.TrimPrefix(a, "--handsheet=")
		case strings.HasPrefix(a, "--contour-handsheet="):
			contourSheet = strings.TrimPrefix(a, "--contour-handsheet=")
		case strings.HasPrefix(a, "--filled-u-handsheet="):
			filledUSheet = strings.TrimPrefix(a, "--filled-u-handsheet=")
		case strings.HasPrefix(a, "--lexicon="):
			lexPath = strings.TrimPrefix(a, "--lexicon=")
		case strings.HasPrefix(a, "--fps="):
			fps, _ = strconv.Atoi(strings.TrimPrefix(a, "--fps="))
		case strings.HasPrefix(a, "--sheet="):
			sheet = strings.TrimPrefix(a, "--sheet=")
		case strings.HasPrefix(a, "--captions="):
			captions = strings.TrimPrefix(a, "--captions=")
		case strings.HasPrefix(a, "--timeline="):
			timeline = strings.TrimPrefix(a, "--timeline=")
		case strings.HasPrefix(a, "--lang="):
			lang = strings.TrimPrefix(a, "--lang=")
		case strings.HasPrefix(a, "--engine="):
			enginePath = strings.TrimPrefix(a, "--engine=")
		case a == "--languages" || a == "--languages=json":
			listLanguages = strings.TrimPrefix(a, "--languages")
			if listLanguages == "" {
				listLanguages = "text"
			}
		case a == "--check":
			checkOnly = true
		case strings.HasPrefix(a, "--style="):
			renderOpts.Style = strings.TrimPrefix(a, "--style=")
			if err := validateSignStyleName(renderOpts.Style); err != nil {
				return err
			}
		case a == "--styles":
			for _, st := range signStyles() {
				fmt.Printf("%s -- %s\n", st.Name, st.Label)
			}
			return nil
		case a == "--hints" || a == "--hints=true":
			renderOpts.Hints = true
		case a == "--no-hints" || a == "--hints=false":
			renderOpts.Hints = false
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown flag %s", a)
		case input == "":
			input = a
		case out == "":
			out = a
		default:
			return fmt.Errorf("unexpected argument %s", a)
		}
	}
	if listLanguages == "=json" {
		b, err := signEnginesJSON()
		if err != nil {
			return err
		}
		fmt.Println(string(b))
		return nil
	}
	if listLanguages == "text" {
		for _, e := range builtinSignEngines() {
			fmt.Printf("%s (%s) %s -- gloss/mouthing %s, fingerspelling %d-handed, %s\n",
				e.Code, strings.Join(e.Aliases, ","), e.Acronym+" "+e.Name,
				e.GlossLanguage, e.FingerspellingHands, e.Status)
		}
		return nil
	}
	if alphabetSheet != "" {
		engine, err := signEngineFor(lang)
		if err != nil {
			return err
		}
		if lang == "" {
			engine, _ = signEngineFor("asl")
		}
		sheetSVG, err := signAlphabetSheetSVGStyled(engine, styleOrDefault(renderOpts.Style))
		if err != nil {
			return err
		}
		if err := os.WriteFile(alphabetSheet, []byte(sheetSVG), 0644); err != nil {
			return err
		}
		fmt.Println("alphabet sheet:", alphabetSheet)
		return nil
	}
	if contourSheet != "" {
		if err := os.WriteFile(contourSheet, []byte(handContourInventorySheetSVG(styleOrDefault(renderOpts.Style))), 0644); err != nil {
			return err
		}
		fmt.Println("contour handshape sheet:", contourSheet)
		return nil
	}
	if filledUSheet != "" {
		if err := os.WriteFile(filledUSheet, []byte(signHandInventorySheetRenderer(styleOrDefault(renderOpts.Style), handFilledUSVGStyled, "filled-u")), 0644); err != nil {
			return err
		}
		fmt.Println("filled-u handshape sheet:", filledUSheet)
		return nil
	}
	if handshapeSheet != "" {
		if err := os.WriteFile(handshapeSheet, []byte(signHandInventorySheetSVG(styleOrDefault(renderOpts.Style))), 0644); err != nil {
			return err
		}
		fmt.Println("handshape sheet:", handshapeSheet)
		return nil
	}
	if input == "" {
		return fmt.Errorf("usage: akvarelo sign <file.sgn> [out.mp4] [--lang=bsl] [--engine=pack.json] [--lexicon=lexicon.json] [--fps=24] [--sheet=out.svg] [--captions=out.vtt] [--timeline=out.json] [--hints|--no-hints] [--style=<name>] [--check] | akvarelo sign --languages[=json] | akvarelo sign --alphabet=out.svg [--lang=asl] | akvarelo sign --handsheet=out.svg")
	}
	var pack *signLanguageEngine
	if enginePath != "" {
		e, err := loadSignEnginePack(enginePath)
		if err != nil {
			return err
		}
		pack = &e
	}
	b, err := os.ReadFile(input)
	if err != nil {
		return err
	}
	u, err := parseSignWithEngine(string(b), pack, lang)
	if err != nil {
		return err
	}
	lex, err := loadSignLexicon(lexPath)
	if err != nil {
		return err
	}
	if err := validateSignLexicon(u, lex); err != nil {
		return err
	}
	fmt.Printf("sign: %d gloss tokens, %.2fs, language=%s (%s, gloss %s, fingerspelling %d-handed, %s), lexicon=%s\n",
		len(u.Tokens), signDuration(u, lex), u.Language, u.Engine.Acronym, u.Engine.GlossLanguage,
		u.Engine.FingerspellingHands, u.Engine.Status, lex.Language)
	for _, w := range signLexiconWarnings(u, lex) {
		fmt.Println("warning:", w)
	}
	if checkOnly {
		return nil
	}
	if sheet != "" {
		if err := os.WriteFile(sheet, []byte(signSheetSVGWithOptions(u, lex, renderOpts)), 0644); err != nil {
			return err
		}
		fmt.Println("sheet:", sheet)
	}
	if captions != "" {
		if err := os.WriteFile(captions, []byte(signVTT(u, lex)), 0644); err != nil {
			return err
		}
		fmt.Println("captions:", captions)
	}
	if timeline != "" {
		b, err := signTimelineJSON(u, lex)
		if err != nil {
			return err
		}
		if err := os.WriteFile(timeline, append(b, '\n'), 0644); err != nil {
			return err
		}
		fmt.Println("timeline:", timeline)
	}
	if out == "" {
		out = strings.TrimSuffix(input, filepath.Ext(input)) + ".mp4"
	}
	if err := renderSignVideoWithOptions(u, lex, out, fps, renderOpts); err != nil {
		return err
	}
	fmt.Println("video:", out)
	return nil
}
