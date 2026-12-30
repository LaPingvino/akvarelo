package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// ASL-LEX 2.0 proof of concept: the dictionary is a database import
// (signscore tools/import-asl-lex.py) and the render lexicon is
// generated from it (tools/gen-asl-render-lexicon.py). These tests
// pin: every documented entry renders, imported entries carry
// licence/credit provenance, and the playground sample uses only
// documented high-frequency signs.

func loadASLRenderLexicon(t *testing.T) signLexicon {
	t.Helper()
	lex, err := loadSignLexicon("examples/sign-lexicon-asl.json")
	if err != nil {
		t.Fatal(err)
	}
	if lex.Language != "ase" {
		t.Fatalf("render lexicon language %q, want ase", lex.Language)
	}
	return lex
}

type aslDictEntry struct {
	Placeholder bool            `json:"placeholder"`
	Validated   bool            `json:"validated"`
	Source      string          `json:"source"`
	Provenance  string          `json:"provenance"`
	ASLLex      json.RawMessage `json:"asl_lex"`
}

func documentedASL(t *testing.T) map[string]aslDictEntry {
	t.Helper()
	b, err := os.ReadFile("../signscore/lexicon/asl.json")
	if err != nil {
		t.Logf("signscore sibling not present (%v); pinning generated set only", err)
		return nil
	}
	var dict struct {
		Entries map[string]aslDictEntry `json:"entries"`
	}
	if err := json.Unmarshal(b, &dict); err != nil {
		t.Fatal(err)
	}
	return dict.Entries
}

func TestASLEveryDocumentedEntryRenders(t *testing.T) {
	lex := loadASLRenderLexicon(t)
	documented := documentedASL(t)
	if len(lex.Entries) < 2731 {
		t.Fatalf("render lexicon has %d entries, want at least 2730 documented + IX", len(lex.Entries))
	}
	imported := 0
	if documented != nil {
		for gloss, e := range documented {
			if _, ok := lex.Entries[gloss]; !ok {
				t.Errorf("documented ASL entry %s has no render entry; regenerate with tools/gen-asl-render-lexicon.py", gloss)
			}
			if len(e.ASLLex) > 0 {
				imported++
				if !strings.Contains(e.Source, "Sehyr") && !strings.Contains(e.Provenance, "database-import") {
					t.Errorf("%s: imported entry without credit/provenance", gloss)
				}
				if !strings.Contains(e.Provenance, "database-import") {
					t.Errorf("%s: imported entry provenance %q, want database-import", gloss, e.Provenance)
				}
			}
			if e.Validated || !e.Placeholder {
				t.Errorf("%s: documented entry must stay placeholder/unvalidated", gloss)
			}
		}
		if imported < 2723 {
			t.Errorf("only %d entries carry an ASL-LEX record, want 2723 rows imported", imported)
		}
		for gloss := range lex.Entries {
			if _, ok := documented[gloss]; !ok && gloss != "IX" {
				t.Errorf("render entry %s is not a documented ASL entry or IX", gloss)
			}
		}
	}
	for gloss, entry := range lex.Entries {
		if !entry.Placeholder || entry.Validated {
			t.Errorf("%s: placeholder=%v validated=%v, want placeholder unvalidated", gloss, entry.Placeholder, entry.Validated)
		}
		if entry.Source == "" || len(entry.Poses) == 0 {
			t.Errorf("%s: render entry must carry source and poses", gloss)
		}
		if documented != nil {
			if e, ok := documented[gloss]; ok && len(e.ASLLex) > 0 {
				if !strings.Contains(entry.Source, "Sehyr") ||
					!strings.Contains(entry.Source, "CC BY-NC") ||
					!strings.Contains(entry.FullForm, "orientation not in source") {
					t.Errorf("%s: imported render entry missing credit/licence/orientation flag", gloss)
				}
			}
		}
		token := gloss
		if gloss == "IX" {
			token = "IX(b)"
		}
		u, err := parseSign("# lang: asl\n" + token)
		if err != nil {
			t.Errorf("%s: parse: %v", gloss, err)
			continue
		}
		if err := validateSignLexicon(u, lex); err != nil {
			t.Errorf("%s: validate: %v", gloss, err)
			continue
		}
		if svg := signFrameSVG(u, lex, 0.2); !strings.Contains(svg, "<svg") {
			t.Errorf("%s: frame did not render", gloss)
		}
	}
}

func TestASLSampleAndDigitGlosses(t *testing.T) {
	lex := loadASLRenderLexicon(t)
	// Playground sample: high-frequency documented signs only.
	u, err := parseSign("# lang: asl\nHELLO IX(b) | [? HOW IX(b) ] || IX(1) DEAF-1 YES | IX(1) WANT-2 LEARN | THANK-YOU")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSignLexicon(u, lex); err != nil {
		t.Fatal(err)
	}
	// ASL-LEX lemma shapes with leading digits parse as glosses.
	for _, gloss := range []string{"5-DOLLARS", "1-DOLLAR", "9-OCLOCK", "THIS-IT", "TYPE-2"} {
		u, err := parseSign("# lang: asl\n" + gloss)
		if err != nil {
			t.Errorf("%s: parse: %v", gloss, err)
			continue
		}
		if err := validateSignLexicon(u, lex); err != nil {
			t.Errorf("%s: validate: %v", gloss, err)
		}
	}
}

// Generic displacement (movement coded, no second location) points
// toward the midline, calibrated against 3D-LEX + StudioGalt mocap
// 2026-12-30 (measured side 46%/38% vs down 25%/14% for that
// subset; see signscore docs/gaps.md). 9-OCLOCK is such an entry:
// right hand must travel leftward more than downward.
func TestASLGenericDisplacementTowardMidline(t *testing.T) {
	lex := loadASLRenderLexicon(t)
	entry, ok := lex.Entries["9-OCLOCK"]
	if !ok || len(entry.Poses) < 2 {
		t.Fatalf("9-OCLOCK render entry missing or single pose")
	}
	a, b := entry.Poses[0], entry.Poses[len(entry.Poses)-1]
	dx := b.RightHand[0] - a.RightHand[0]
	dy := b.RightHand[1] - a.RightHand[1]
	if dx >= -40 || dy > -dx {
		t.Errorf("9-OCLOCK displacement dx=%.0f dy=%.0f, want toward midline (dx<=-40, |dx|>dy)", dx, dy)
	}
}
