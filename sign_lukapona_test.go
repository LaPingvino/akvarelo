package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The luka pona render lexicon is generated from signscore's
// documented dictionary (tools/gen-lukapona-render-lexicon.py).
// Contract: every documented entry renders in the signer (complete
// small language), provenance/credit on every entry, form-undocumented
// entries flagged, sample uses documented glosses only.

func TestLukaPonaEveryDocumentedEntryRenders(t *testing.T) {
	lex, err := loadSignLexicon("examples/sign-lexicon-lukapona.json")
	if err != nil {
		t.Fatal(err)
	}
	if lex.Language != "lpsl" {
		t.Fatalf("render lexicon language %q, want lpsl", lex.Language)
	}
	if len(lex.Entries) != 143 {
		t.Fatalf("render lexicon has %d entries, want 143 documented", len(lex.Entries))
	}
	// Set equality with the sibling signscore dictionary when present.
	if b, err := os.ReadFile("../signscore/lexicon/lukapona.json"); err == nil {
		var dict struct {
			Entries map[string]json.RawMessage `json:"entries"`
		}
		if err := json.Unmarshal(b, &dict); err != nil {
			t.Fatal(err)
		}
		for gloss := range dict.Entries {
			if _, ok := lex.Entries[gloss]; !ok {
				t.Errorf("documented luka pona entry %s has no render entry; regenerate with tools/gen-lukapona-render-lexicon.py", gloss)
			}
		}
		for gloss := range lex.Entries {
			if _, ok := dict.Entries[gloss]; !ok {
				t.Errorf("render entry %s is not a documented luka pona entry", gloss)
			}
		}
	}
	for gloss, entry := range lex.Entries {
		if !entry.Placeholder || entry.Validated {
			t.Errorf("%s: placeholder=%v validated=%v, want placeholder unvalidated", gloss, entry.Placeholder, entry.Validated)
		}
		if !strings.Contains(entry.Source, "CC BY-SA") {
			t.Errorf("%s: source lacks CC BY-SA credit: %q", gloss, entry.Source)
		}
		if len(entry.Poses) == 0 {
			t.Errorf("%s: no poses", gloss)
		}
		// Every entry parses and validates as a one-sign utterance.
		u, err := parseSign("# lang: lpsl\n" + gloss)
		if err != nil {
			t.Errorf("%s: parse: %v", gloss, err)
			continue
		}
		if err := validateSignLexicon(u, lex); err != nil {
			t.Errorf("%s: validate: %v", gloss, err)
		}
	}
	// Form-undocumented entries must say so, never pose as documented.
	for _, gloss := range []string{"JELO", "SELI", "SOKO", "KU", "PU"} {
		e := lex.Entries[gloss]
		if !strings.Contains(e.FullForm, "unknowns:") {
			t.Errorf("%s: full_form must flag undocumented form, got %q", gloss, e.FullForm)
		}
	}
	// Playground sample: documented glosses only, evaluates.
	u, err := parseSign("# lang: lpsl\nSOWELI NI(a) PAN NI(b) MOKU | MI LUKA | SINA PONA | [? SINA LUKIN MUN ]")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSignLexicon(u, lex); err != nil {
		t.Fatalf("sample does not evaluate: %v", err)
	}
	if svg := signFrameSVG(u, lex, 0.2); !strings.Contains(svg, "<svg") {
		t.Fatal("sample frame did not render")
	}
}
