package main

import (
	"os"
	"strings"
	"testing"
)

func TestParseSignScopesAndLoci(t *testing.T) {
	u, err := parseSign("# lang: bsl\n[? IX(a) GIVE(a>b) BOOK ]")
	if err == nil {
		t.Fatal("expected unbound b")
	}
	u, err = parseSign("# lang: bsl\nIX(b) [? IX(a) GIVE(a>b) BOOK ]")
	if err != nil {
		t.Fatal(err)
	}
	if u.Language != "bfi" || u.Engine.Acronym != "BSL" || len(u.Tokens) != 4 {
		t.Fatalf("%+v", u)
	}
	if got := u.Tokens[2].Scopes; len(got) != 1 || got[0] != "?" {
		t.Fatalf("scopes %v", got)
	}
}
func TestParseSignRejectsUnclosed(t *testing.T) {
	if _, err := parseSign("[neg BOOK"); err == nil || !strings.Contains(err.Error(), "unclosed") {
		t.Fatal(err)
	}
}
func TestSignRefusesUnknownGloss(t *testing.T) {
	u, _ := parseSign("IX(a) UNKNOWN")
	if err := validateSignLexicon(u, demoSignLexicon()); err == nil || !strings.Contains(err.Error(), "refusing to invent") {
		t.Fatal(err)
	}
}
func TestSignFrameDeterministicAndScoped(t *testing.T) {
	u, _ := parseSign("# lang: bsl\nIX(b) [? IX(a) GIVE(a>b) BOOK ]")
	a := signFrameSVG(u, demoSignLexicon(), 1.2)
	b := signFrameSVG(u, demoSignLexicon(), 1.2)
	if a != b {
		t.Fatal("nondeterministic")
	}
	if !strings.Contains(a, "placeholder forms") || !strings.Contains(a, "not BSL") {
		t.Fatal(a)
	}
}
func TestPoseInterpolationMidpoint(t *testing.T) {
	e := signEntry{Poses: []signPose{{RightHand: [2]float64{0, 0}}, {RightHand: [2]float64{100, 50}}}}
	p := poseAt(e, .5)
	if p.RightHand != [2]float64{50, 25} {
		t.Fatal(p.RightHand)
	}
}

func TestOrientationShortestArc(t *testing.T) {
	e := signEntry{Poses: []signPose{{RightOrientation: 350}, {RightOrientation: 10}}}
	if got := poseAt(e, .5).RightOrientation; got != 0 {
		t.Fatalf("orientation midpoint = %v, want 0", got)
	}
	u, _ := parseSign("IX(b) [? IX(a) GIVE(a>b) BOOK ]")
	if frame := signFrameSVG(u, demoSignLexicon(), 1.8); !strings.Contains(frame, "data-orientation=") {
		t.Fatal("frame lacks orientation")
	}
}

func TestContactRenderedAndValidated(t *testing.T) {
	u, _ := parseSign("BOOK")
	// BOOK starts in touch contact.
	if frame := signFrameSVG(u, demoSignLexicon(), 0.05); !strings.Contains(frame, `data-contact="touch"`) {
		t.Fatal("contact marker missing")
	}
	lex := demoSignLexicon()
	e := lex.Entries["BOOK"]
	e.Poses[0].Contact = "squish"
	lex.Entries["BOOK"] = e
	if err := validateSignLexicon(u, lex); err == nil || !strings.Contains(err.Error(), "unknown contact") {
		t.Fatal(err)
	}
}

func TestHandshapeInventory(t *testing.T) {
	for _, shape := range []string{"open", "flat", "bent", "claw", "curved", "v", "thumb", "point", "pinch", "fist"} {
		if !validSignShape(shape) {
			t.Fatalf("shape %s rejected", shape)
		}
		if svg := handSVG(100, 100, shape, 1, 0); !strings.Contains(svg, `data-hand-shape="`+shape+`"`) {
			t.Fatalf("shape %s not rendered", shape)
		}
	}
	u, _ := parseSign("BOOK")
	lex := demoSignLexicon()
	e := lex.Entries["BOOK"]
	e.Poses[0].LeftShape = "spock"
	lex.Entries["BOOK"] = e
	if err := validateSignLexicon(u, lex); err == nil || !strings.Contains(err.Error(), "unknown handshape") {
		t.Fatal(err)
	}
}

func TestNonManualScopesAnimate(t *testing.T) {
	base := signPose{}
	if p := applyScopes(base, []string{"?"}, .5); p.Brow != "raise" || p.Eyelids != "wide" {
		t.Fatalf("question scope %+v", p)
	}
	early := applyScopes(base, []string{"neg"}, .1).HeadYaw
	late := applyScopes(base, []string{"neg"}, .6).HeadYaw
	if early == late || early*late > 0 {
		t.Fatalf("neg shake should change sign: %v %v", early, late)
	}
	u, _ := parseSign("[? BOOK ]")
	if frame := signFrameSVG(u, demoSignLexicon(), .4); !strings.Contains(frame, `data-brow="raise"`) {
		t.Fatal("brow raise not in frame")
	}
}

func TestLociAreSpatial(t *testing.T) {
	lex := demoSignLexicon()
	ab, _ := parseSign("IX(a) IX(b) GIVE(a>b)")
	ba, _ := parseSign("IX(a) IX(b) GIVE(b>a)")
	endAB := poseForToken(ab.Tokens[2], lex.Entries["GIVE"], 1).RightHand
	endBA := poseForToken(ba.Tokens[2], lex.Entries["GIVE"], 1).RightHand
	if !(endAB[0] > 400 && endBA[0] < 240) {
		t.Fatalf("agreement direction not spatial: a>b ends %v, b>a ends %v", endAB, endBA)
	}
	ix := poseForToken(ab.Tokens[0], lex.Entries["IX"], 1).RightHand
	if ix[0] > 240 {
		t.Fatalf("IX(a) should point left, got %v", ix)
	}
	frame := signFrameSVG(ab, lex, 2.2)
	if !strings.Contains(frame, `data-locus="a"`) || !strings.Contains(frame, "data-agreement=") {
		t.Fatal("loci/path not rendered")
	}
}

func TestLocusPlacementMarkers(t *testing.T) {
	// Written placement at binding time: where the index points is
	// encoding, not just a renderer slot. Unspecified axes keep the
	// letter's default slot; near/far are relative to the signer.
	lex := demoSignLexicon()
	u, err := parseSign("IX(a)^right-high-far IX(b)^left-low-near GIVE(a>b)")
	if err != nil {
		t.Fatal(err)
	}
	if u.Tokens[0].Placement != "right-high-far" {
		t.Fatalf("placement not recorded: %+v", u.Tokens[0])
	}
	a, b := u.locusPoint3("a"), u.locusPoint3("b")
	if !(a.x > 400 && a.y < 300 && a.z > b.z && b.x < 240 && b.y > 400) {
		t.Fatalf("placed loci: a %+v b %+v", a, b)
	}
	pa := poseForToken(u.Tokens[0], lex.Entries["IX"], 1)
	pb := poseForToken(u.Tokens[1], lex.Entries["IX"], 1)
	if !(pa.RightHand[0] > 400 && pa.RightDepth > pb.RightDepth && pa.Gaze == "right" && pb.Gaze == "left") {
		t.Fatalf("pointing poses: a %+v b %+v", pa, pb)
	}
	// Agreement travels to the placed locus, not the default slot.
	end := poseForToken(u.Tokens[2], lex.Entries["GIVE"], 1)
	if end.RightHand[0] > 240 {
		t.Fatalf("GIVE(a>b) should end at placed b (left)... got %v", end.RightHand)
	}
	// Partial placements merge axis-wise across re-pointing.
	u, err = parseSign("IX(a)^left IX(a)^high")
	if err != nil || u.locusPoint3("a").y >= 300 || u.locusPoint3("a").x >= 240 {
		t.Fatalf("merged placement: %+v %v", u.locusPoint3("a"), err)
	}
	// Conflicts and misplaced placement are errors, never guesses.
	for _, bad := range []string{
		"IX(a)^left IX(a)^right",     // locus cannot move mid-utterance
		"IX(a)^left-right",           // one value per axis
		"IX(1)^left",                 // person loci are fixed
		"# lang: ngt\nIK^left",       // shorthand locus is fixed
		"IX(a) IX(b) GIVE(a>b)^left", // placement binds, verbs travel
		"IX(a)^left-up",              // not a placement word
	} {
		if _, err := parseSign(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	// Timeline carries the written placement.
	u, _ = parseSign("IX(a)^right-high")
	b2, err := signTimelineJSON(u, lex)
	if err != nil || !strings.Contains(string(b2), `"placement": "right-high"`) {
		t.Fatalf("timeline placement: %s %v", b2, err)
	}
}

func TestSignerQuirksAndNamedLoci(t *testing.T) {
	// A signer's own way of pointing is encodable even when no pack
	// codifies it: named loci carry who, quirk markers carry how.
	// Quirks are recorded as written and warned about, never silently
	// promoted to official markers or rendered as invented forms.
	lex := demoSignLexicon()
	u, err := parseSign("IX(god)^high^pointingup GIVE(1>god) [rs:god BOOK ]")
	if err != nil {
		t.Fatal(err)
	}
	if u.Tokens[0].From != "god" || len(u.Tokens[0].Quirks) != 1 || u.Tokens[0].Quirks[0] != "pointingup" {
		t.Fatalf("named locus/quirk: %+v", u.Tokens[0])
	}
	if u.locusPoint3("god").y >= 300 {
		t.Fatalf("god locus should sit high: %+v", u.locusPoint3("god"))
	}
	warned := false
	for _, w := range u.Warnings {
		if strings.Contains(w, "pointingup") && strings.Contains(w, "unofficial") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("quirk must warn as unofficial: %v", u.Warnings)
	}
	b, err := signTimelineJSON(u, lex)
	if err != nil || !strings.Contains(string(b), `"quirks"`) || !strings.Contains(string(b), "pointingup") {
		t.Fatalf("timeline quirks: %s %v", b, err)
	}
	// Unbound named locus and malformed quirk still error.
	for _, bad := range []string{"GIVE(1>god)", "IX(god)^PointingUp", "IX(3)^pointingup"} {
		if _, err := parseSign(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestTimingPausesHoldsTransitions(t *testing.T) {
	lex := demoSignLexicon()
	plain, _ := parseSign("BOOK")
	held, _ := parseSign("BOOK~")
	paused, _ := parseSign("BOOK | BOOK")
	if !(signDuration(held, lex) > signDuration(plain, lex)) {
		t.Fatal("hold should lengthen")
	}
	if got := signDuration(paused, lex); got < 2.1 || got > 2.2 {
		t.Fatalf("pause duration %v", got)
	}
	// Hands must not teleport at the BOOK|HELLO boundary.
	u, _ := parseSign("BOOK HELLO")
	boundary := segmentDuration(u.Tokens[0], lex)
	before, _, _ := poseAtTime(u, lex, boundary-0.01)
	after, _, _ := poseAtTime(u, lex, boundary+0.01)
	d := before.RightHand[0] - after.RightHand[0]
	if d < -40 || d > 40 {
		t.Fatalf("teleport at boundary: %v -> %v", before.RightHand, after.RightHand)
	}
}

func TestOneHandControl(t *testing.T) {
	lex := demoSignLexicon()
	u, err := parseSign("lh:IX(a) rh:HELLO")
	if err != nil {
		t.Fatal(err)
	}
	if u.Tokens[0].Hand != "lh" || u.Tokens[1].Hand != "rh" {
		t.Fatalf("%+v", u.Tokens)
	}
	p := poseForToken(u.Tokens[0], lex.Entries["IX"], 1)
	if p.LeftHand[0] > 240 || p.RightHand != [2]float64{405, 455} {
		t.Fatalf("lh IX(a) pose %+v", p)
	}
	p = poseForToken(u.Tokens[1], lex.Entries["HELLO"], 1)
	if p.LeftHand != [2]float64{235, 455} {
		t.Fatalf("rh HELLO left hand should rest: %+v", p)
	}
}

func TestMovementMarkers(t *testing.T) {
	lex := demoSignLexicon()
	u, err := parseSign("IX(a) IX(b) GIVE(a>b)^arc^fast BOOK^slow")
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Tokens[2].Markers; len(got) != 2 || got[0] != "arc" {
		t.Fatalf("markers %v", got)
	}
	if !(segmentDuration(u.Tokens[2], lex) < segmentDuration(u.Tokens[3], lex)) {
		t.Fatal("fast should be shorter than slow")
	}
	plain, _ := parseSign("IX(a) IX(b) GIVE(a>b)")
	arcMid := poseForToken(u.Tokens[2], lex.Entries["GIVE"], .5).RightHand
	plainMid := poseForToken(plain.Tokens[2], lex.Entries["GIVE"], .5).RightHand
	if !(arcMid[1] < plainMid[1]-10) {
		t.Fatalf("arc should lift: %v vs %v", arcMid, plainMid)
	}
	// Unknown well-formed marker = signer quirk, encoded + warned;
	// malformed marker still errors.
	wq, err := parseSign("BOOK^wobbly")
	if err != nil || len(wq.Tokens[0].Quirks) != 1 || len(wq.Warnings) == 0 {
		t.Fatalf("quirk marker: %+v %v", wq.Tokens, err)
	}
	if _, err := parseSign("BOOK^Wobbly"); err == nil {
		t.Fatal("malformed marker accepted")
	}
	// Classifier glosses parse as ordinary ID-glosses.
	if _, err := parseSign("IX(a) IX(b) CL:VEHICLE(a>b)^arc"); err != nil {
		t.Fatal(err)
	}
}

func TestLexiconProvenanceAndSchema(t *testing.T) {
	u, _ := parseSign("# lang: bsl\nBOOK")
	w := signLexiconWarnings(u, demoSignLexicon())
	joined := strings.Join(w, ";")
	if !strings.Contains(joined, "placeholder") || !strings.Contains(joined, "not BSL") {
		t.Fatalf("warnings %v", w)
	}
	lex := demoSignLexicon()
	e := lex.Entries["BOOK"]
	e.Placeholder = false
	lex.Entries["BOOK"] = e
	joined = strings.Join(signLexiconWarnings(u, lex), ";")
	for _, want := range []string{"not signer-validated", "full_form", "provenance"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %v", want, joined)
		}
	}
	e.Poses[0].RightHand = [2]float64{999, 0}
	lex.Entries["BOOK"] = e
	if err := validateSignLexicon(u, lex); err == nil || !strings.Contains(err.Error(), "outside signing space") {
		t.Fatal(err)
	}
	if _, err := parseSign("[bogus BOOK ]"); err == nil {
		t.Fatal("unknown scope accepted")
	}
	if _, err := parseSign("[mouth:pt BOOK ]"); err != nil {
		t.Fatal(err)
	}
}

func TestSignOutputs(t *testing.T) {
	lex := demoSignLexicon()
	u, _ := parseSign("rh:HELLO IX(b) [? IX(a) GIVE(a>b)^arc BOOK~ ] | THANK-YOU")
	vtt := signVTT(u, lex)
	if !strings.HasPrefix(vtt, "WEBVTT") || !strings.Contains(vtt, "GIVE(a>b)^arc [?]") || !strings.Contains(vtt, "00:00:") {
		t.Fatal(vtt)
	}
	tl, err := signTimelineJSON(u, lex)
	if err != nil || !strings.Contains(string(tl), `"gloss": "GIVE"`) {
		t.Fatal(string(tl), err)
	}
	sheet := signSheetSVG(u, lex) // 7 segments -> 4 cols x 2 rows
	if !strings.Contains(sheet, `width="1280" height="640"`) {
		t.Fatal(sheet[:200])
	}
	// Cells are placed, not stacked at the origin: the second
	// cell carries x=320 (a stale frame-header replace once
	// silently unplaced every cell).
	if !strings.Contains(sheet, `<svg x="320" y="0"`) {
		t.Fatal("contact sheet cells not placed: " + sheet[:300])
	}
}

func TestHandDrawsFiveDigits(t *testing.T) {
	// Every shape draws all five digits -- extended, folded or
	// tucked -- so a missing thumb/finger cannot silently return.
	for _, shape := range []string{"open", "flat", "bent", "claw", "curved", "v", "thumb", "point", "pinch", "fist"} {
		svg := handSVG(100, 100, shape, 1, 0)
		if got := strings.Count(svg, `data-finger="`); got != 5 {
			t.Fatalf("shape %s draws %d digits, want 5", shape, got)
		}
		for _, digit := range []string{"index", "middle", "ring", "pinky", "thumb"} {
			if !strings.Contains(svg, `data-finger="`+digit+`"`) {
				t.Fatalf("shape %s missing %s", shape, digit)
			}
		}
	}
	// Folded fingers are bumps, not absent.
	if svg := handSVG(100, 100, "point", 1, 0); strings.Count(svg, `data-folded="1"`) != 3 {
		t.Fatalf("point should fold middle/ring/pinky: %s", svg)
	}
	// No internal line work: fingers are clean silhouettes, palm a
	// clean shape. Knuckle creases, nails, palm creases and wrist
	// shading made fingers unreadable at signing size (Joop,
	// 2026-12-30) and must not creep back.
	for _, shape := range []string{"open", "flat", "claw", "fist", "pinch"} {
		svg := handSVG(100, 100, shape, 1, 0)
		for _, banned := range []string{"data-knuckle", "data-palm-crease", "data-wrist-shade", "<ellipse"} {
			if strings.Contains(svg, banned) {
				t.Fatalf("%s hand contains internal line work %q", shape, banned)
			}
		}
		// Element budget: 5 digits (one filled-U path each) + palm
		// (fill + side/wrist outline) + 3 padding shapes
		// (thenar/hypothenar/knuckle volume, shade not lines).
		if got := strings.Count(svg, "<path"); got > 10 {
			t.Fatalf("%s hand has %d paths, want <= 10 (silhouette budget)", shape, got)
		}
		if got := strings.Count(svg, `data-palm-padding="`); got != 3 {
			t.Fatalf("%s hand has %d palm padding shapes, want 3", shape, got)
		}
		if got := strings.Count(svg, `data-finger-shape="filled-u"`); got != 5 {
			t.Fatalf("%s hand has %d filled-U digits, want 5", shape, got)
		}
	}
	// Filled U (Joop, 2026-12-30: "U shape should be filled"):
	// every digit is ONE solid path -- style skin fill, contour
	// stroke, open U (a Z close is the oval bottom coming back),
	// never stroke-only -- layered OVER the palm fill, so digits
	// lying on the palm (thumb across/tucked, between/under
	// wedges, C/O/claw arcs) are solid instead of hollow loops
	// where the palm covered their fill layer. Checked across
	// every style, preset and ASL letter: removing the fill or
	// sinking digits under the palm must fail here.
	assertFilledU := func(label, svg string, st signStyle) {
		t.Helper()
		palmAt := strings.Index(svg, `data-palm="1"`)
		if palmAt < 0 {
			t.Fatalf("%s: no palm", label)
		}
		digits := 0
		for _, seg := range strings.Split(svg, "<path")[1:] {
			if !strings.Contains(seg, "data-finger=") {
				continue
			}
			digits++
			if !strings.Contains(seg, `fill="`+st.Skin+`"`) || strings.Contains(seg, `fill="none"`) {
				t.Fatalf("%s: digit not solid-filled in style skin: <path%s", label, seg)
			}
			if !strings.Contains(seg, `stroke="`+st.Ink+`"`) {
				t.Fatalf("%s: digit lacks contour stroke: <path%s", label, seg)
			}
			if strings.Contains(seg, ` Z"`) {
				t.Fatalf("%s: digit closes into an O: <path%s", label, seg)
			}
		}
		if digits != 5 {
			t.Fatalf("%s: %d digit paths, want 5", label, digits)
		}
		if strings.Index(svg, "data-finger=") < palmAt {
			t.Fatalf("%s: digits under palm fill (hollow on-palm digits return)", label)
		}
	}
	for _, st := range signStyles() {
		for name, spec := range signShapePresets() {
			assertFilledU(st.Name+"/"+name, handSpecSVGStyled(100, 100, 0, spec, name, 1, 0, st), st)
		}
		for letter, def := range aslManualAlphabet() {
			assertFilledU(st.Name+"/letter-"+letter, handSpecSVGStyled(100, 100, 0, def.Spec, "letter-"+letter, 1, def.Orientation, st), st)
		}
	}
	// U geometry: sides near-parallel (not a tapered oval), base
	// flares wider than the finger so it connects into the palm,
	// but the flare stays narrower than the base spacing so
	// neighbouring fingers keep their gap above the webbing.
	if fingerTipTaper < 0.85 {
		t.Fatalf("finger tip taper %.2f: sides pinch into an oval", fingerTipTaper)
	}
	if fingerFlare <= 1.1 || fingerLegFlare <= 1.0 {
		t.Fatalf("finger flare %.2f/%.2f: base does not connect into palm", fingerFlare, fingerLegFlare)
	}
	if fingerEmbed < 0.6 {
		t.Fatalf("finger embed %.2f: fill does not reach into palm", fingerEmbed)
	}
	// Finger gap geometry: adjacent bases further apart than a
	// finger plus its outline, and than the flared base, so
	// selected fingers never merge.
	for i := 0; i+1 < len(signFingers); i++ {
		gap := signFingers[i+1].baseX - signFingers[i].baseX
		if gap <= signFingers[i].width+1.7 {
			t.Fatalf("finger gap %.1f <= width+outline %.1f: fingers merge", gap, signFingers[i].width+1.7)
		}
		if gap <= signFingers[i].width*fingerFlare {
			t.Fatalf("finger gap %.1f <= flared base %.1f: webbing swallows the gap", gap, signFingers[i].width*fingerFlare)
		}
	}
	// Volume (Joop, 2026-12-30: filling/padding, true hands):
	// fingers padded to ~7 wide while the gap above stays
	// positive, folded domes padded, palm wide with a wrist stub
	// -- area proxy (width x knuckle-to-wrist length) well above
	// the old mitt's ~41x36.
	for _, g := range signFingers {
		if g.width < 6.2 || g.foldR < 4.4 {
			t.Fatalf("finger %s width %.1f foldR %.1f: padding thinned back", g.name, g.width, g.foldR)
		}
	}
	if area := 2 * palmHalfWidth * (palmWristY - palmTopY); area < 2000 {
		t.Fatalf("palm area proxy %.0f: palm thinned back to a mitt", area)
	}
	for _, st := range signStyles() {
		if st.SkinShade == "" || st.SkinShade == st.Skin {
			t.Fatalf("style %s has no distinct palm padding shade", st.Name)
		}
	}
	// Left hand mirrors, keeping the thumb on the inner side.
	// scale = 1.22 rig x 1.28 default hand scale, mirrored negative
	if svg := handSVG(100, 100, "open", -1, 0); !strings.Contains(svg, "scale(-1.56 1.56)") {
		t.Fatalf("left hand not mirrored: %s", svg)
	}
}

func TestSignDepthProjection(t *testing.T) {
	// Same x/y, different depth: toward the viewer must grow and drop
	// in frame; at the body plane it must shrink and rise. If the
	// tilt/projection is removed, all three coincide and this fails.
	_, backY, backScale := projectSign(signPoint3{320, 390, -0.6})
	_, midY, midScale := projectSign(signPoint3{320, 390, 0})
	frontX, frontY, _ := projectSign(signPoint3{455, 390, 0.8})
	_, _, frontCentreScale := projectSign(signPoint3{320, 390, 0.8})
	if !(backScale < midScale && midScale < frontCentreScale) {
		t.Fatalf("depth scale not monotonic: %v %v %v", backScale, midScale, frontCentreScale)
	}
	if !(backY < midY && midY < frontY) {
		t.Fatalf("forward hand should drop in frame: %v %v %v", backY, midY, frontY)
	}
	if frontX <= 455 {
		t.Fatalf("forward hand should expand from centre, got x=%v", frontX)
	}
	// Depth interpolates like x/y.
	e := signEntry{Poses: []signPose{{RightDepth: -0.5}, {RightDepth: 0.5}}}
	if got := poseAt(e, .5).RightDepth; got != 0 {
		t.Fatalf("depth midpoint = %v, want 0", got)
	}
	// Frame carries the tilted plane, shadows and per-hand depth.
	u, _ := parseSign("IX(b) [? IX(a) GIVE(a>b)^arc BOOK~ ] | THANK-YOU")
	frame := signFrameSVG(u, demoSignLexicon(), 4.6)
	for _, want := range []string{`data-signing-space="tilted-plane"`, "data-hand-shadow=", "data-depth="} {
		if !strings.Contains(frame, want) {
			t.Fatalf("frame missing %s", want)
		}
	}
	// Out-of-range depth is a lexicon error, not silently clamped data.
	lex := demoSignLexicon()
	en := lex.Entries["BOOK"]
	en.Poses[0].RightDepth = 2
	lex.Entries["BOOK"] = en
	book, _ := parseSign("BOOK")
	if err := validateSignLexicon(book, lex); err == nil || !strings.Contains(err.Error(), "depth") {
		t.Fatal(err)
	}
}

func TestAvatarAdjustsToSigningSpace(t *testing.T) {
	rest := signPose{
		LeftHand: [2]float64{235, 455}, RightHand: [2]float64{405, 455},
		LeftDepth: .15, RightDepth: .15, LeftShape: "open", RightShape: "open",
	}
	neutral := avatarBodyForPose(rest)
	if neutral.Lean != 0 || neutral.Yaw != 0 {
		t.Fatalf("rest body should be neutral, got lean %v yaw %v", neutral.Lean, neutral.Yaw)
	}
	// Both hands forward: the avatar leans into the space --
	// shoulders come forward and drop in frame, head grows.
	// A flat cut-out torso fails every one of these.
	forward := rest
	forward.LeftHand, forward.RightHand = [2]float64{260, 390}, [2]float64{380, 390}
	forward.LeftDepth, forward.RightDepth = .8, .8
	leaning := avatarBodyForPose(forward)
	if leaning.Lean <= 0.4 {
		t.Fatalf("forward hands should lean the body in, lean=%v", leaning.Lean)
	}
	if leaning.LeftShoulder.z <= neutral.LeftShoulder.z || leaning.RightShoulder.z <= neutral.RightShoulder.z {
		t.Fatalf("shoulders should come forward: %v/%v vs %v", leaning.LeftShoulder.z, leaning.RightShoulder.z, neutral.LeftShoulder.z)
	}
	_, neutralShoulderY, _ := projectSign(neutral.RightShoulder)
	_, leaningShoulderY, _ := projectSign(leaning.RightShoulder)
	if leaningShoulderY <= neutralShoulderY {
		t.Fatalf("leaning shoulder should drop in frame: %v vs %v", leaningShoulderY, neutralShoulderY)
	}
	if leaning.HeadScale <= neutral.HeadScale || leaning.HeadCentre.y <= neutral.HeadCentre.y {
		t.Fatalf("leaning head should grow and drop: scale %v y %v vs %v", leaning.HeadScale, leaning.HeadCentre.y, neutral.HeadCentre.y)
	}
	// Body contact settles the signer back instead.
	back := rest
	back.RightHand = [2]float64{365, 285}
	back.RightDepth = -.45
	if got := avatarBodyForPose(back).Lean; got >= 0 {
		t.Fatalf("body-contact sign should settle back, lean=%v", got)
	}
	// Signing off to one side turns the body that way: yaw sign
	// flips with the side, and the far shoulder comes forward
	// while the near shoulder recedes (twist, not translation).
	right := rest
	right.RightHand = [2]float64{520, 280}
	right.RightDepth = .4
	turnedRight := avatarBodyForPose(right)
	left := rest
	left.LeftHand = [2]float64{120, 280}
	left.LeftDepth = .4
	turnedLeft := avatarBodyForPose(left)
	if turnedRight.Yaw <= 0.15 || turnedLeft.Yaw >= -0.15 {
		t.Fatalf("yaw should follow the signing side: right %v left %v", turnedRight.Yaw, turnedLeft.Yaw)
	}
	if turnedRight.LeftShoulder.z <= turnedRight.RightShoulder.z {
		t.Fatalf("turning right: far (left) shoulder should be forward: %v vs %v", turnedRight.LeftShoulder.z, turnedRight.RightShoulder.z)
	}
	if turnedLeft.RightShoulder.z <= turnedLeft.LeftShoulder.z {
		t.Fatalf("turning left: far (right) shoulder should be forward: %v vs %v", turnedLeft.RightShoulder.z, turnedLeft.LeftShoulder.z)
	}
	if turnedRight.HeadWidthScale >= 1 || turnedRight.HeadCentre.x <= neutral.HeadCentre.x {
		t.Fatalf("turned head should foreshorten and move: width %v x %v", turnedRight.HeadWidthScale, turnedRight.HeadCentre.x)
	}
	// Showcase composition (2026-12-30): signer fills the frame --
	// face near life-size so non-manuals read, shoulders wide --
	// while depth projection still separates foreground hands from
	// the body plane. Reverting to the recessed wireframe-box
	// composition fails the head/shoulder checks.
	if neutral.HeadScale < 0.9 || neutral.HeadScale > 1.05 {
		t.Fatalf("head scale = %v, want ~0.97 (face fills frame)", neutral.HeadScale)
	}
	lsx, lsy, _ := projectSign(neutral.LeftShoulder)
	rsx, _, _ := projectSign(neutral.RightShoulder)
	if lsy > 380 || rsx-lsx < 140 {
		t.Fatalf("shoulders should project wide: y=%v width=%v", lsy, rsx-lsx)
	}
	_, bodyY, bodyScale := projectSign(signPoint3{320, 390, -0.45})
	_, foreY, foreScale := projectSign(signPoint3{320, 390, 0.65})
	if foreScale < bodyScale*1.35 || foreY-bodyY < 90 {
		t.Fatalf("foreground should dominate body plane: scale %v vs %v, y %v vs %v", foreScale, bodyScale, foreY, bodyY)
	}
	// Loci live in the foreground space, not beside the head.
	if pt := locusPoint3("a"); pt.z < 0.3 || pt.y < 330 {
		t.Fatalf("locus a should sit forward in signing space: %+v", pt)
	}
	// The frame carries the body, and arms attach to its projected
	// shoulders -- not to the old fixed (245,405)/(395,405) pixels.
	u, _ := parseSign("IX(b) GIVE(a>b)^toward BOOK~")
	frame := signFrameSVG(u, demoSignLexicon(), 1.0)
	for _, want := range []string{`data-avatar-3d="lean:`, "data-left-shoulder-depth=", "data-avatar-head=", "data-arm-shoulder=", `data-camera="recessed-avatar"`} {
		if !strings.Contains(frame, want) {
			t.Fatalf("frame missing %s", want)
		}
	}
	if strings.Contains(frame, `data-arm-shoulder="245`) || strings.Contains(frame, `data-arm-shoulder="395`) {
		t.Fatal("arm still attached to a fixed flat shoulder")
	}
}

func TestTowardAwayAndAgreementDepth(t *testing.T) {
	lex := demoSignLexicon()
	// ^toward: depth rises through the sign while gloss x/y path is
	// unchanged; ^away reverses it.
	toward, err := parseSign("BOOK^toward")
	if err != nil {
		t.Fatal(err)
	}
	away, _ := parseSign("BOOK^away")
	tStart := poseForToken(toward.Tokens[0], lex.Entries["BOOK"], 0).RightDepth
	tEnd := poseForToken(toward.Tokens[0], lex.Entries["BOOK"], 1).RightDepth
	aStart := poseForToken(away.Tokens[0], lex.Entries["BOOK"], 0).RightDepth
	aEnd := poseForToken(away.Tokens[0], lex.Entries["BOOK"], 1).RightDepth
	if !(tEnd > tStart+0.5 && aEnd < aStart-0.5) {
		t.Fatalf("toward/away depth: start %v toward-end %v away-end %v", tStart, tEnd, aEnd)
	}
	if sq, err := parseSign("BOOK^sideways"); err != nil || len(sq.Tokens[0].Quirks) != 1 {
		t.Fatalf("sideways quirk: %+v %v", sq.Tokens, err)
	}
	// Agreement along z: GIVE(1>b) travels toward the viewer,
	// GIVE(b>1) travels away, even though b is one locus.
	out, _ := parseSign("IX(b) GIVE(1>b)")
	in, _ := parseSign("IX(b) GIVE(b>1)")
	outStart := poseForToken(out.Tokens[1], lex.Entries["GIVE"], 0).RightDepth
	outEnd := poseForToken(out.Tokens[1], lex.Entries["GIVE"], 1).RightDepth
	inEnd := poseForToken(in.Tokens[1], lex.Entries["GIVE"], 1).RightDepth
	if !(outEnd > outStart && inEnd < outEnd-0.3) {
		t.Fatalf("agreement depth direction: s>b %v->%v, b>s end %v", outStart, outEnd, inEnd)
	}
}

func TestSignLanguageEnginesCodified(t *testing.T) {
	// Registry: ISO codes, aliases resolve, structural facts differ.
	want := map[string]struct {
		alias string
		hands int
		gloss string
	}{
		"bfi": {"bsl", 2, "en"}, "sfb": {"lsfb", 1, "fr"}, "dse": {"ngt", 1, "nl"},
		"ase": {"asl", 1, "en"}, "psr": {"lgp", 1, "pt"}, "bzs": {"libras", 1, "pt"},
		"lpsl": {"luka-pona", 1, "tok"}, "sgnu": {"signuno", 1, "eo"},
		"swl": {"sts", 1, "sv"}, "gsg": {"dgs", 1, "de"},
		"ils": {"international-sign", 1, "en"},
	}
	if got := len(builtinSignEngines()); got != len(want) {
		t.Fatalf("%d engines, want %d", got, len(want))
	}
	for code, w := range want {
		e, err := signEngineFor(w.alias)
		if err != nil || e.Code != code || e.FingerspellingHands != w.hands || e.GlossLanguage != w.gloss {
			t.Fatalf("%s -> %+v, %v", w.alias, e, err)
		}
		if e.Status != "schematic-unvalidated" || len(e.Sources) == 0 {
			t.Fatalf("%s must carry status+sources: %+v", code, e)
		}
	}
	if _, err := signEngineFor("xyz"); err == nil || !strings.Contains(err.Error(), "--engine") {
		t.Fatal("unknown language must error with pack hint")
	}
	// LGP and Libras share gloss language pt but are different engines.
	lgp, _ := signEngineFor("lgp")
	libras, _ := signEngineFor("libras")
	if lgp.Code == libras.Code {
		t.Fatal("LGP/Libras conflated")
	}
}

func TestSignEngineConventions(t *testing.T) {
	// BSL fingerspelling is two-handed: one-hand control rejected.
	if _, err := parseSign("# lang: bsl\nrh:FS-JOAO"); err == nil || !strings.Contains(err.Error(), "two-handed") {
		t.Fatal(err)
	}
	// ASL one-handed FS + # loan sign, distinct tokens.
	u, err := parseSign("# lang: asl\nrh:FS-JOAO #BACK")
	if err != nil {
		t.Fatal(err)
	}
	if u.Tokens[0].Gloss != "FS" || u.Tokens[0].Fingerspelled != "JOAO" || u.Tokens[1].Gloss != "LOAN-BACK" || !u.Tokens[1].Loan {
		t.Fatalf("%+v", u.Tokens)
	}
	// NGT corpus notation #j-o-a-o is fingerspelling, not a loan.
	u, err = parseSign("# lang: ngt\n#j-o-a-o")
	if err != nil || u.Tokens[0].Fingerspelled != "JOAO" {
		t.Fatalf("%+v %v", u.Tokens, err)
	}
	// Charset is per language: Ç fingerspells in LGP, errors in ASL.
	if _, err := parseSign("# lang: lgp\nFS-AÇORES"); err != nil {
		t.Fatal(err)
	}
	if _, err := parseSign("# lang: asl\nFS-AÇORES"); err == nil || !strings.Contains(err.Error(), "charset") {
		t.Fatal(err)
	}
	// Unicode gloss labels (Libras NÃO) parse; aliases canonicalise.
	u, err = parseSign("# lang: libras\nENTENDER-NÃO INDEX(a)")
	if err != nil || u.Tokens[1].Gloss != "IX" {
		t.Fatalf("%+v %v", u.Tokens, err)
	}
	// Mouthing mismatch warns; role shift needs a bound locus.
	u, err = parseSign("# lang: bsl\n[mouth:pt BOOK ]")
	if err != nil || len(u.Warnings) != 1 {
		t.Fatalf("warnings %v %v", u.Warnings, err)
	}
	if _, err := parseSign("# lang: bsl\n[rs:a BOOK ]"); err == nil || !strings.Contains(err.Error(), "unbound") {
		t.Fatal(err)
	}
	// Fingerspelling duration scales with letters at engine rate.
	lex := demoSignLexicon()
	e := lex.Entries["BOOK"]
	lex.Entries["FS"] = e
	fs, _ := parseSign("# lang: asl\nFS-JOAO")
	if d := segmentDurationEngine(fs.Tokens[0], lex, fs.Engine); d < 1.1 {
		t.Fatalf("FS-JOAO duration %v, want letter time", d)
	}
}

func TestSignNGTPointingShorthands(t *testing.T) {
	// IK/JIJ are NGT writing shorthand for pointing at the two
	// reserved person loci, not separate Signbank lemmas:
	// IK = IX(1) (first person), JIJ = IX(2) (second). Both loci
	// are always bound, so agreement needs no prior IX. The digit
	// loci generalise: any pack can shorthand its person glosses
	// onto 1/2. There is no IX(3): third person is a discourse
	// locus (IX(a) binds it), not a fixed place.
	u, err := parseSign("# lang: ngt\nIK JIJ GIVE(1>2) GIVE(2>1)")
	if err != nil {
		t.Fatal(err)
	}
	// The written gloss stays IK/JIJ -- that person context is the
	// point of the shorthand -- while From carries the locus.
	if u.Tokens[0].Gloss != "IK" || u.Tokens[0].From != "1" || !u.Tokens[0].Pointing ||
		u.Tokens[1].Gloss != "JIJ" || u.Tokens[1].From != "2" || !u.Tokens[1].Pointing {
		t.Fatalf("shorthand expansion: %+v", u.Tokens[:2])
	}
	// No IK/JIJ lexicon entries needed: they resolve to the pointing
	// entry, and JIJ points further toward the viewer than IK.
	lex := demoSignLexicon()
	lex.Language = "dse"
	if err := validateSignLexicon(u, lex); err != nil {
		t.Fatal(err)
	}
	ik := poseForToken(u.Tokens[0], lex.Entries["IX"], 1)
	jij := poseForToken(u.Tokens[1], lex.Entries["IX"], 1)
	if jij.RightDepth <= ik.RightDepth || jij.RightShape != "point" {
		t.Fatalf("JIJ should point at the addressee: ik %+v jij %+v", ik, jij)
	}
	if pt := locusPoint3("2"); pt.x != 320 || pt.z <= locusPoint3("b").z {
		t.Fatalf("addressee locus should sit centre, in front: %+v", pt)
	}
	// The shorthand already fixes its locus; an explicit one is an error.
	if _, err := parseSign("# lang: ngt\nIK(a)"); err == nil ||
		!strings.Contains(err.Error(), "shorthand") {
		t.Fatal(err)
	}
	// IX(1)/IX(2) themselves parse in any language; IX(3) does not,
	// and legacy IX(s) canonicalises to IX(1).
	u, err = parseSign("# lang: asl\nIX(1) IX(2) IX(s) [rs:2 BOOK ]")
	if err != nil || u.Tokens[2].From != "1" {
		t.Fatalf("person loci: %+v %v", u.Tokens, err)
	}
	if _, err := parseSign("# lang: ngt\nIX(3)"); err == nil ||
		!strings.Contains(err.Error(), "third person") {
		t.Fatal(err)
	}
	// Per-language only: IK is not shorthand in ASL.
	u, err = parseSign("# lang: asl\nIK")
	if err != nil || u.Tokens[0].Gloss != "IK" || u.Tokens[0].From != "" {
		t.Fatalf("ASL IK must not expand: %+v %v", u.Tokens, err)
	}
	// Registry carries the codified shorthand as data.
	b, err := signEnginesJSON()
	if err != nil || !strings.Contains(string(b), `"pointing_shorthands"`) {
		t.Fatalf("registry missing pointing_shorthands: %v", err)
	}
}

func TestSignEnginePackAndLexiconLanguage(t *testing.T) {
	// A pack codifies validated scope semantics over the defaults.
	pack := signLanguageEngine{Code: "bfi", Status: "signer-validated",
		Scopes: map[string]signScopeSemantics{"?": {Brow: "furrow"}}}
	base, _ := signEngineFor("bsl")
	merged := mergeSignEngine(base, pack)
	if merged.Scopes["?"].Brow != "furrow" || merged.Scopes["neg"].Shake != 14 || merged.Status != "signer-validated" {
		t.Fatalf("merge %+v", merged.Scopes)
	}
	if err := (signLanguageEngine{Scopes: map[string]signScopeSemantics{"?": {Brow: "wiggle"}}}).validate(); err == nil {
		t.Fatal("bad brow accepted")
	}
	// Lexicon language must match utterance language (alias-aware).
	u, _ := parseSign("# lang: ngt\nBOOK")
	lex := demoSignLexicon()
	lex.Language = "bsl"
	if err := validateSignLexicon(u, lex); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatal(err)
	}
	lex.Language = "dse"
	if err := validateSignLexicon(u, lex); err != nil {
		t.Fatal(err)
	}
	// Registry JSON is the codified data, all engines present.
	b, err := signEnginesJSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{`"bfi"`, `"sfb"`, `"dse"`, `"ase"`, `"psr"`, `"bzs"`} {
		if !strings.Contains(string(b), code) {
			t.Fatalf("registry JSON missing %s", code)
		}
	}
}

func TestSignDominantLeftMirrors(t *testing.T) {
	u, err := parseSign("# lang: bsl\n# dominant: left\nIX(a) GIVE(a>s)")
	if err != nil {
		t.Fatal(err)
	}
	pose, _, _ := poseAtTime(u, demoSignLexicon(), 1.4)
	// Right-dominant GIVE(a>s) ends centre-right; mirrored it must
	// end centre-left with hands swapped.
	r, _ := parseSign("# lang: bsl\nIX(a) GIVE(a>s)")
	rpose, _, _ := poseAtTime(r, demoSignLexicon(), 1.4)
	// Dominant hand mirrors: left-dom left hand is the mirror image
	// of right-dom right hand, depth carried across.
	if pose.LeftHand[0] != 640-rpose.RightHand[0] || pose.LeftDepth != rpose.RightDepth {
		t.Fatalf("mirror failed: left-dom left %v d%v vs right-dom right %v d%v",
			pose.LeftHand, pose.LeftDepth, rpose.RightHand, rpose.RightDepth)
	}
}

func TestSignLanguagesExampleInSync(t *testing.T) {
	// examples/sign-languages.json is generated by
	// `akvarelo sign --languages=json`; it must not drift from code.
	b, err := os.ReadFile("examples/sign-languages.json")
	if err != nil {
		t.Fatal(err)
	}
	want, err := signEnginesJSON()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(b)) != strings.TrimSpace(string(want)) {
		t.Fatal("examples/sign-languages.json out of sync; regenerate with akvarelo sign --languages=json")
	}
	// The pack template loads and merges.
	e, err := loadSignEnginePack("examples/sign-language-engine-template.json")
	if err != nil || e.Code != "bfi" || e.FingerspellingHands != 2 {
		t.Fatalf("template pack %+v %v", e, err)
	}
}

func TestSignConstructedExemplarEngines(t *testing.T) {
	// Registry carries both constructed exemplar packs.
	b, err := signEnginesJSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{`"lpsl"`, `"sgnu"`} {
		if !strings.Contains(string(b), code) {
			t.Fatalf("registry JSON missing %s", code)
		}
	}
	// LPSL: the pointing gloss is NI, not IX -- NI(a) binds a locus,
	// and a verb path between bound loci parses (SOV example from the
	// community dictionary: SOWELI NI-1 PAN NI-2 MOKU).
	lp, err := signEngineFor("luka-pona")
	if err != nil || lp.PointingGloss != "NI" || lp.GlossLanguage != "tok" {
		t.Fatalf("lpsl engine %+v %v", lp, err)
	}
	u, err := parseSign("# lang: lpsl\nSOWELI NI(a) PAN NI(b) MOKU")
	if err != nil {
		t.Fatal(err)
	}
	if u.Tokens[1].Gloss != "NI" || u.Tokens[1].From != "a" {
		t.Fatalf("NI token %+v", u.Tokens[1])
	}
	// LPSL yes/no questions are a confused expression / head tilt,
	// NOT the shared brow-raise: the pack override must bite.
	q, _ := parseSign("# lang: lpsl\n[? SINA PONA ]")
	pose := q.Engine.applyScopes(signPose{}, q.Tokens[0].Scopes, 0.5)
	if pose.Brow != "furrow" || pose.HeadTilt != 8 {
		t.Fatalf("lpsl ? scope = %+v, want furrow+tilt override", pose)
	}
	bsl, _ := parseSign("# lang: bsl\n[? BOOK ]")
	if bpose := bsl.Engine.applyScopes(signPose{}, bsl.Tokens[0].Scopes, 0.5); bpose.Brow != "raise" {
		t.Fatalf("bsl ? scope changed by lpsl override: %+v", bpose)
	}
	// LPSL manual alphabet has only the 14 Toki Pona letters.
	if err := lp.validateFingerspelling("AEIJKLMNOPSTUW"); err != nil {
		t.Fatal(err)
	}
	if _, err := parseSign("# lang: lpsl\nFS-BON"); err == nil || !strings.Contains(err.Error(), "charset") {
		t.Fatal("FS-BON must fail the LPSL charset (no b in Toki Pona)")
	}
	// Signuno: Esperanto diacritics are in the fingerspelling charset,
	// and gloss labels are Esperanto words.
	sg, err := signEngineFor("signuno")
	if err != nil || sg.GlossLanguage != "eo" {
		t.Fatalf("sgnu engine %+v %v", sg, err)
	}
	if _, err := parseSign("# lang: sgnu\nFS-ĈU"); err != nil {
		t.Fatal(err)
	}
	u2, err := parseSign("# lang: sgnu\nMI LERNAS LINGVON")
	if err != nil || len(u2.Tokens) != 3 {
		t.Fatalf("signuno sentence %+v %v", u2.Tokens, err)
	}
}
