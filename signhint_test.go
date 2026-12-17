package main

import (
	"strings"
	"testing"
)

// Visual hints are a presentation layer: while a fingerspelled
// letter is on screen the frame carries a subtitle-style hint --
// the current letter large, and the spelled word building up
// letter by letter -- so a learner can follow FS sequences that
// are hard to read by necessity.
func TestSignHintsFingerspellingProgress(t *testing.T) {
	u, err := parseSign("# lang: asl\nFS-JOAO")
	if err != nil {
		t.Fatal(err)
	}
	lex := demoSignLexicon() // no FS entry needed (codified alphabet)
	segs := signSegments(u, lex)
	if len(segs) != 4 {
		t.Fatalf("%d segments, want 4 letters", len(segs))
	}
	wantProgress := []string{"J _ _ _", "J O _ _", "J O A _", "J O A O"}
	for i, seg := range segs {
		frame := signFrameSVG(u, lex, seg.start+seg.dur/2)
		if !strings.Contains(frame, `data-hint="fs"`) || !strings.Contains(frame, `data-hint-letter="`+seg.letter+`"`) {
			t.Fatalf("letter %s frame lacks its hint", seg.letter)
		}
		if !strings.Contains(frame, ">"+wantProgress[i]+"</text>") {
			t.Fatalf("letter %s frame lacks progressive word %q", seg.letter, wantProgress[i])
		}
		hint := signHintAt(u, lex, seg.start+seg.dur/2)
		if hint == nil || hint.Kind != "fs" || hint.Letter != seg.letter || hint.Progress != wantProgress[i] {
			t.Fatalf("hint at letter %d: %+v", i, hint)
		}
	}
}

// Hints off: no hint elements anywhere, and the rest of the frame
// is untouched (the hint is an overlay, not part of the sign).
func TestSignHintsOff(t *testing.T) {
	u, err := parseSign("# lang: asl\nFS-JOAO NAME-SIGN-A^hs:thumb")
	if err != nil {
		t.Fatal(err)
	}
	lex := demoSignLexicon()
	e := lex.Entries["BOOK"]
	lex.Entries["NAME-SIGN-A"] = e
	off := signRenderOptions{Hints: false}
	segs := signSegments(u, lex)
	for _, seg := range segs {
		at := seg.start + seg.dur/2
		frame := signFrameSVGWithOptions(u, lex, at, off)
		if strings.Contains(frame, "data-hint") || strings.Contains(frame, "handshape:") {
			t.Fatalf("hints-off frame at %.2f carries a hint", at)
		}
		// Deterministic: same options, same frame, byte for byte.
		if again := signFrameSVGWithOptions(u, lex, at, off); again != frame {
			t.Fatal("hints-off rendering is not deterministic")
		}
		// The caption (part of the output, not a hint) survives.
		if !strings.Contains(frame, seg.tok.Raw) {
			t.Fatalf("hints-off frame lost its caption at %.2f", at)
		}
		if on := signFrameSVGWithOptions(u, lex, at, signRenderOptions{Hints: true}); len(on) <= len(frame) {
			t.Fatal("hints-on frame should add elements over hints-off")
		}
	}
	// Default rendering has hints on.
	if d := signFrameSVG(u, lex, segs[0].start+segs[0].dur/2); !strings.Contains(d, `data-hint="fs"`) {
		t.Fatal("default frame lacks the FS hint")
	}
}

// Handshape hints: a ^hs: sign teaches via the subtitle line --
// gloss plus handshape name -- and so does a NAME-SIGN whose
// handshape lives in its lexicon entry. Plain glosses get none.
func TestSignHintsHandshape(t *testing.T) {
	lex := demoSignLexicon()
	e := lex.Entries["BOOK"]
	lex.Entries["NAME-SIGN-A"] = e

	u, err := parseSign("# lang: asl\nNAME-SIGN-A^hs:thumb")
	if err != nil {
		t.Fatal(err)
	}
	segs := signSegments(u, lex)
	frame := signFrameSVG(u, lex, segs[0].start+segs[0].dur/2)
	if !strings.Contains(frame, `data-hint="handshape"`) || !strings.Contains(frame, "NAME-SIGN-A · handshape: thumb") {
		t.Fatal("name-sign frame lacks its handshape hint")
	}
	if hint := signHintAt(u, lex, segs[0].start+segs[0].dur/2); hint == nil || hint.Text != "NAME-SIGN-A · handshape: thumb" {
		t.Fatalf("hint: %+v", hint)
	}

	// Letter handshapes read as letters in the hint.
	u2, err := parseSign("# lang: asl\nNAME-SIGN-A^hs:A")
	if err != nil {
		t.Fatal(err)
	}
	if hint := signHintAt(u2, lex, 0.1); hint == nil || hint.Text != "NAME-SIGN-A · handshape: letter A" {
		t.Fatalf("letter hint: %+v", hint)
	}

	// Entry-level handshape on a name sign (no ^hs: in the line).
	spec := signShapePresets()["v"]
	e2 := e
	e2.Handshape = &spec
	lex.Entries["NAME-SIGN-A"] = e2
	u3, err := parseSign("# lang: asl\nNAME-SIGN-A")
	if err != nil {
		t.Fatal(err)
	}
	if hint := signHintAt(u3, lex, 0.1); hint == nil || hint.Text != "NAME-SIGN-A · handshape: v" {
		t.Fatalf("entry hint: %+v", hint)
	}

	// A plain gloss carries no hint.
	u4, err := parseSign("BOOK")
	if err != nil {
		t.Fatal(err)
	}
	if hint := signHintAt(u4, demoSignLexicon(), 0.1); hint != nil {
		t.Fatalf("plain gloss got a hint: %+v", hint)
	}
	if frame := signFrameSVG(u4, demoSignLexicon(), 0.4); strings.Contains(frame, "data-hint") {
		t.Fatal("plain gloss frame carries a hint element")
	}
}

// Hints never leak into the text outputs: VTT and timeline are the
// correctable record of the utterance, hints are not in them.
func TestSignHintsStayOutOfTextOutputs(t *testing.T) {
	u, err := parseSign("# lang: asl\nFS-JOAO")
	if err != nil {
		t.Fatal(err)
	}
	lex := demoSignLexicon()
	if vtt := signVTT(u, lex); strings.Contains(vtt, "handshape:") || strings.Contains(vtt, "_ _") {
		t.Fatalf("hint leaked into VTT:\n%s", vtt)
	}
	tl, _ := signTimelineJSON(u, lex)
	if strings.Contains(string(tl), "handshape:") {
		t.Fatal("hint leaked into timeline")
	}
}
