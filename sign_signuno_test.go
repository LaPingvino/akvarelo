package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The Signuno render lexicon is generated from signscore's dictionary
// (tools/gen-signuno-render-lexicon.py), itself imported from
// reta-lernejo/relo-signuno under GPL-2.0 carve-out. Contract: every
// documented root renders, GPL credit on every entry, handshape
// letters uncodified except b/C and flagged as such, sample uses
// documented glosses only.
func TestSignunoEveryDocumentedEntryRenders(t *testing.T) {
	lex, err := loadSignLexicon("examples/sign-lexicon-signuno.json")
	if err != nil {
		t.Fatal(err)
	}
	if lex.Language != "sgnu" {
		t.Fatalf("render lexicon language %q, want sgnu", lex.Language)
	}
	if len(lex.Entries) != 3217 {
		t.Fatalf("render lexicon has %d entries, want 3211 roots + 6 derived", len(lex.Entries))
	}
	if b, err := os.ReadFile("../signscore/lexicon/signuno.json"); err == nil {
		var dict struct {
			Entries map[string]struct {
				Code      string `json:"code"`
				Handshape string `json:"handshape"`
				Licence   string `json:"licence"`
			} `json:"entries"`
		}
		if err := json.Unmarshal(b, &dict); err != nil {
			t.Fatal(err)
		}
		if len(dict.Entries) != len(lex.Entries) {
			t.Fatalf("dictionary %d entries, render %d", len(dict.Entries), len(lex.Entries))
		}
		for gloss, de := range dict.Entries {
			re, ok := lex.Entries[gloss]
			if !ok {
				t.Errorf("documented Signuno entry %s has no render entry; regenerate with tools/gen-signuno-render-lexicon.py", gloss)
				continue
			}
			if !strings.Contains(de.Licence, "GPL-2.0") {
				t.Errorf("%s: dictionary licence lacks GPL-2.0 carve-out: %q", gloss, de.Licence)
			}
			// Uncodified handshape letters must be flagged, never
			// presented as a known shape; b/C are the codified two.
			uncodified := strings.Contains(re.FullForm, "not rig-codified")
			if de.Handshape == "b" || de.Handshape == "C" {
				if uncodified {
					t.Errorf("%s: handshape %s is codified but flagged uncodified", gloss, de.Handshape)
				}
			} else if !uncodified {
				t.Errorf("%s: handshape %s must flag not-rig-codified in full_form", gloss, de.Handshape)
			}
		}
		for gloss := range lex.Entries {
			if _, ok := dict.Entries[gloss]; !ok {
				t.Errorf("render entry %s is not a documented Signuno entry", gloss)
			}
		}
	}
	for gloss, entry := range lex.Entries {
		if !entry.Placeholder || entry.Validated {
			t.Errorf("%s: placeholder=%v validated=%v, want placeholder unvalidated", gloss, entry.Placeholder, entry.Validated)
		}
		if !strings.Contains(entry.Source, "GPL-2.0") {
			t.Errorf("%s: source lacks GPL-2.0 credit: %q", gloss, entry.Source)
		}
		if len(entry.Poses) == 0 {
			t.Errorf("%s: no poses", gloss)
		}
		u, err := parseSign("# lang: sgnu\n" + gloss)
		if err != nil {
			t.Errorf("%s: parse: %v", gloss, err)
			continue
		}
		if err := validateSignLexicon(u, lex); err != nil {
			t.Errorf("%s: validate: %v", gloss, err)
		}
	}
	// Playground sample: documented glosses only, evaluates.
	u, err := parseSign("# lang: sgnu\nMI LERNAS LINGVON")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSignLexicon(u, lex); err != nil {
		t.Fatalf("sample does not evaluate: %v", err)
	}
}
