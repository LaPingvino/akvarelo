package main

import (
	"strings"
	"testing"
)

// The per-finger model must keep the ten presets distinct and
// drawable, or replacing categories with specs silently loses a
// shape the rig used to have.
func TestHandSpecPresetsDistinctAndComplete(t *testing.T) {
	presets := signShapePresets()
	if len(presets) != 10 {
		t.Fatalf("%d presets, want 10", len(presets))
	}
	sigs := map[string]string{}
	for name, spec := range presets {
		if err := spec.validate(); err != nil {
			t.Fatalf("preset %s invalid: %v", name, err)
		}
		if other, dup := sigs[spec.signature()]; dup {
			t.Fatalf("presets %s and %s collapse to one spec %q", other, name, spec.signature())
		}
		sigs[spec.signature()] = name
		svg := handSVG(100, 100, name, 1, 0)
		if got := strings.Count(svg, `data-finger="`); got != 5 {
			t.Fatalf("preset %s draws %d digits, want 5", name, got)
		}
		if !strings.Contains(svg, `data-hand-spec="`+spec.signature()+`"`) {
			t.Fatalf("preset %s frame lacks its spec signature", name)
		}
	}
	// The category API still validates exactly the preset names.
	for name := range presets {
		if !validSignShape(name) {
			t.Fatalf("validSignShape(%s) = false", name)
		}
	}
}

// Impossible/unknown specs are errors, never drawings.
func TestHandSpecValidationRejects(t *testing.T) {
	base := signHandSpec{Index: "extended", Middle: "extended", Ring: "extended", Pinky: "extended", Thumb: "out", Spread: true}
	if err := base.validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*signHandSpec){
		"unknown finger state": func(s *signHandSpec) { s.Index = "wiggly" },
		"unknown thumb state":  func(s *signHandSpec) { s.Thumb = "loose" },
		"crossed pinky":        func(s *signHandSpec) { s.Pinky = "crossed" },
		"touching without thumb": func(s *signHandSpec) {
			s.Index = "touching"
		},
		"thumb touching alone": func(s *signHandSpec) {
			s.Thumb = "touching"
			s.Spread = false
		},
		"under-two without folds": func(s *signHandSpec) { s.Thumb = "under-two" },
		"spread with all folded": func(s *signHandSpec) {
			s.Index, s.Middle, s.Ring, s.Pinky = "folded", "folded", "folded", "folded"
			s.Thumb = "across"
		},
	}
	for label, mutate := range cases {
		s := base
		mutate(&s)
		if err := s.validate(); err == nil {
			t.Fatalf("%s accepted: %+v", label, s)
		}
	}
	// JSON: a spec object with a bad state fails at load; a preset
	// name loads as that preset; a bogus name fails too.
	var spec signHandSpec
	if err := spec.UnmarshalJSON([]byte(`{"index":"wiggly","middle":"folded","ring":"folded","pinky":"folded","thumb":"across"}`)); err == nil {
		t.Fatal("bad JSON spec accepted")
	}
	if err := spec.UnmarshalJSON([]byte(`"fist"`)); err != nil || spec != signShapePresets()["fist"] {
		t.Fatalf("preset JSON: %+v %v", spec, err)
	}
	if err := spec.UnmarshalJSON([]byte(`"spock"`)); err == nil {
		t.Fatal("bogus preset name accepted")
	}
}

// The ASL alphabet: 26 letters, 26 distinct rendered signatures.
// The minimal sets are pinned individually so a future geometry
// tweak that merges two letters names the pair it merged.
func TestASLAlphabetDistinct(t *testing.T) {
	alpha := aslManualAlphabet()
	if len(alpha) != 26 {
		t.Fatalf("%d letters, want 26", len(alpha))
	}
	sigs := map[string]string{}
	for letter, def := range alpha {
		if err := def.Spec.validate(); err != nil {
			t.Fatalf("letter %s invalid: %v", letter, err)
		}
		if other, dup := sigs[def.signature()]; dup {
			t.Fatalf("letters %s and %s collapse: %q", other, letter, def.signature())
		}
		sigs[def.signature()] = letter
		svg := handSpecSVG(100, 100, 0, def.Spec, "letter-"+letter, 1, def.Orientation)
		if got := strings.Count(svg, `data-finger="`); got != 5 {
			t.Fatalf("letter %s draws %d digits, want 5", letter, got)
		}
		if !strings.Contains(svg, `data-hand-spec="`+def.Spec.signature()+`"`) {
			t.Fatalf("letter %s frame lacks its signature", letter)
		}
	}
	// Minimal sets: A/S/T differ ONLY in thumb placement on the
	// same fist; U/V only in spread; M/N only in thumb depth;
	// G/Q and K/P are the same hand at a different orientation;
	// I/J are the same hand, J with its hook motion.
	thumbOnly := func(a, b string) {
		da, db := alpha[a].Spec, alpha[b].Spec
		da.Thumb, db.Thumb = "", ""
		if da != db {
			t.Fatalf("%s/%s differ beyond the thumb: %+v vs %+v", a, b, alpha[a].Spec, alpha[b].Spec)
		}
		if alpha[a].Spec.Thumb == alpha[b].Spec.Thumb {
			t.Fatalf("%s/%s thumb states identical (%s)", a, b, alpha[a].Spec.Thumb)
		}
	}
	thumbOnly("A", "S")
	thumbOnly("A", "T")
	thumbOnly("M", "N")
	if alpha["U"].Spec.Spread || !alpha["V"].Spec.Spread {
		t.Fatal("U/V must differ by spread")
	}
	u, v := alpha["U"].Spec, alpha["V"].Spec
	u.Spread, v.Spread = false, false
	if u != v {
		t.Fatal("U/V differ beyond spread")
	}
	if alpha["G"].Spec != alpha["Q"].Spec || alpha["G"].Orientation == alpha["Q"].Orientation {
		t.Fatal("G/Q must be one hand at two orientations")
	}
	if alpha["K"].Spec != alpha["P"].Spec || alpha["K"].Orientation == alpha["P"].Orientation {
		t.Fatal("K/P must be one hand at two orientations")
	}
	if alpha["I"].Spec != alpha["J"].Spec || alpha["J"].Motion != "hook" || alpha["Z"].Motion != "trace" {
		t.Fatal("I/J/Z motion letters wrong")
	}
	// The engine carries the alphabet as data, and only ASL has
	// the name-sign convention declared.
	ase, _ := signEngineFor("asl")
	if len(ase.ManualAlphabet) != 26 || ase.NameSignConvention != "gloss+handshape" {
		t.Fatalf("asl engine alphabet/convention: %d %q", len(ase.ManualAlphabet), ase.NameSignConvention)
	}
	for _, tag := range []string{"bsl", "lsfb", "ngt", "lgp", "libras", "luka-pona", "signuno"} {
		e, _ := signEngineFor(tag)
		if e.NameSignConvention != "" {
			t.Fatalf("%s inherited the ASL name-sign convention", tag)
		}
	}
	// BSL's slot stays empty: two-handed is a different mechanism,
	// not one-handed shapes in a trench coat.
	bsl, _ := signEngineFor("bsl")
	if len(bsl.ManualAlphabet) != 0 {
		t.Fatal("BSL alphabet slot filled with one-handed forms")
	}
}

// ^hs: annotation: presets and letters resolve, unknown values
// error, and the spec reaches the pose on the right hands.
func TestHandshapeAnnotation(t *testing.T) {
	u, err := parseSign("# lang: asl\nNAME-SIGN-A^hs:thumb FAMILY^hs:F")
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Tokens[0].Handshape; got == nil || *got != signShapePresets()["thumb"] || u.Tokens[0].HandshapeName != "thumb" {
		t.Fatalf("preset annotation %+v", u.Tokens[0])
	}
	fSpec := aslManualAlphabet()["F"].Spec
	if got := u.Tokens[1].Handshape; got == nil || *got != fSpec || u.Tokens[1].HandshapeName != "letter-F" {
		t.Fatalf("letter annotation %+v", u.Tokens[1])
	}
	// It is not a movement marker and does not change duration.
	if len(u.Tokens[0].Markers) != 0 {
		t.Fatalf("hs leaked into markers: %v", u.Tokens[0].Markers)
	}
	for _, bad := range []string{"BOOK^hs:bogus", "BOOK^hs:ZZ", "BOOK^hs:"} {
		if _, err := parseSign("# lang: asl\n" + bad); err == nil || !strings.Contains(err.Error(), "handshape") {
			t.Fatalf("%s accepted or wrong error: %v", bad, err)
		}
	}
	// A letter hand in a language with no codified alphabet errors
	// honestly instead of borrowing ASL's.
	if _, err := parseSign("# lang: bsl\nBOOK^hs:A"); err == nil || !strings.Contains(err.Error(), "no manual alphabet") {
		t.Fatal(err)
	}
	// Pose application: both hands by default, working hand only
	// under lh:/rh:.
	lex := demoSignLexicon()
	entry := lex.Entries["BOOK"]
	both, _ := parseSign("BOOK^hs:fist")
	p := poseForToken(both.Tokens[0], entry, 0.5)
	fist := signShapePresets()["fist"]
	if p.LeftHandSpec == nil || *p.LeftHandSpec != fist || p.RightHandSpec == nil || *p.RightHandSpec != fist {
		t.Fatalf("both-hands application %+v", p)
	}
	lh, _ := parseSign("lh:BOOK^hs:fist")
	p = poseForToken(lh.Tokens[0], entry, 0.5)
	if p.LeftHandSpec == nil || *p.LeftHandSpec != fist || p.RightHandSpec != nil {
		t.Fatalf("lh application %+v", p)
	}
	// Entry handshape fills in under the annotation: entry first,
	// annotation wins.
	withEntry := entry
	spec := signShapePresets()["v"]
	withEntry.Handshape = &spec
	p = poseForToken(both.Tokens[0], withEntry, 0.5)
	if *p.RightHandSpec != fist {
		t.Fatalf("annotation should win over entry handshape: %+v", p.RightHandSpec)
	}
	plain, _ := parseSign("BOOK")
	p = poseForToken(plain.Tokens[0], withEntry, 0.5)
	if p.RightHandSpec == nil || *p.RightHandSpec != spec {
		t.Fatalf("entry handshape not applied: %+v", p)
	}
}

// Fingerspelling renders letter by letter from the engine
// alphabet: no FS lexicon entry needed, each letter segment
// carries a different spec, and letter time is the duration.
func TestFingerspellingRendersLetters(t *testing.T) {
	u, err := parseSign("# lang: asl\nFS-JOAO")
	if err != nil {
		t.Fatal(err)
	}
	lex := demoSignLexicon() // deliberately has no FS entry
	if err := validateSignLexicon(u, lex); err != nil {
		t.Fatalf("ASL fingerspelling should not need an FS entry: %v", err)
	}
	segs := signSegments(u, lex)
	if len(segs) != 4 {
		t.Fatalf("%d segments, want 4 letters", len(segs))
	}
	sigs := map[string]bool{}
	for _, seg := range segs {
		if seg.letter == "" {
			t.Fatalf("segment without letter: %+v", seg)
		}
		pose := segmentPose(u, seg, 0.5)
		if pose.RightHandSpec == nil {
			t.Fatalf("letter %s pose has no spec", seg.letter)
		}
		sigs[pose.RightHandSpec.signature()] = true
		frame := signFrameSVG(u, lex, seg.start+seg.dur/2)
		if !strings.Contains(frame, `data-hand-spec="`+pose.RightHandSpec.signature()+`"`) {
			t.Fatalf("letter %s frame lacks its spec", seg.letter)
		}
	}
	if len(sigs) != 3 {
		t.Fatalf("J/O/A/O rendered %d distinct specs, want 3 (O repeats)", len(sigs))
	}
	if d := signDuration(u, lex); d < 1.11 || d > 1.13 {
		t.Fatalf("FS-JOAO duration %v, want 4 letters x 0.28", d)
	}
	// Timeline names the letters; VTT labels them too.
	tl, _ := signTimelineJSON(u, lex)
	if !strings.Contains(string(tl), `"letter": "J"`) || !strings.Contains(string(tl), `"fingerspelled": "JOAO"`) {
		t.Fatal(string(tl))
	}
	if vtt := signVTT(u, lex); !strings.Contains(vtt, "FS-JOAO (J)") {
		t.Fatal(vtt)
	}
	// Without a codified alphabet (BSL), FS still needs a lexicon
	// entry -- the old honest behaviour, unchanged.
	ub, _ := parseSign("# lang: bsl\nFS-JOAO")
	if err := validateSignLexicon(ub, lex); err == nil || !strings.Contains(err.Error(), "FS") {
		t.Fatal(err)
	}
}

// The ASL name-sign convention warns when a name sign carries no
// handshape anywhere; other languages never see the warning.
func TestASLNameSignConventionWarning(t *testing.T) {
	lex := demoSignLexicon()
	e := lex.Entries["BOOK"]
	e.Placeholder = false
	lex.Entries["NAME-SIGN-Z"] = e
	lex.Language = "ase"
	u, _ := parseSign("# lang: asl\nNAME-SIGN-Z")
	joined := strings.Join(signLexiconWarnings(u, lex), ";")
	if !strings.Contains(joined, "name sign without a handshape") {
		t.Fatalf("warnings %v", joined)
	}
	// Entry handshape recorded: warning gone.
	spec := signShapePresets()["thumb"]
	e.Handshape = &spec
	lex.Entries["NAME-SIGN-Z"] = e
	joined = strings.Join(signLexiconWarnings(u, lex), ";")
	if strings.Contains(joined, "name sign without a handshape") {
		t.Fatalf("warnings %v", joined)
	}
	// Or the ^hs: annotation in the line itself.
	u2, _ := parseSign("# lang: asl\nNAME-SIGN-Z^hs:A")
	e.Handshape = nil
	lex.Entries["NAME-SIGN-Z"] = e
	joined = strings.Join(signLexiconWarnings(u2, lex), ";")
	if strings.Contains(joined, "name sign without a handshape") {
		t.Fatalf("warnings %v", joined)
	}
}

// Alphabet + handshape sheets render with every cell present.
func TestSignSheetsRender(t *testing.T) {
	ase, _ := signEngineFor("asl")
	sheet, err := signAlphabetSheetSVG(ase)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(sheet, `data-hand-spec="`); got != 26 {
		t.Fatalf("alphabet sheet has %d hands, want 26", got)
	}
	for _, l := range []string{"A", "S", "T", "J", "Z"} {
		if !strings.Contains(sheet, "letter-"+l) {
			t.Fatalf("alphabet sheet missing %s", l)
		}
	}
	bsl, _ := signEngineFor("bsl")
	if _, err := signAlphabetSheetSVG(bsl); err == nil {
		t.Fatal("BSL alphabet sheet should refuse (no codified alphabet)")
	}
	hs := signHandshapeSheetSVG()
	if got := strings.Count(hs, `data-hand-spec="`); got != 20 {
		t.Fatalf("handshape sheet has %d hands, want 20 (10 presets + 10 composites)", got)
	}
}
