package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// International Sign has no standardised lexicon and no importable
// openly licensed dictionary (checked 2026-12-30): the dictionary is
// deliberately empty and the render lexicon may contain ONLY generic
// IX plus borrowed whole-sign fallbacks (^fb:ase), each flagged
// placeholder/unvalidated. Bare HELLO must error naming the marker --
// a borrowed ASL form is never documented IS.
func TestILSRenderLexiconIsBorrowedOnly(t *testing.T) {
	lex, err := loadSignLexicon("examples/sign-lexicon-ils.json")
	if err != nil {
		t.Fatal(err)
	}
	if lex.Language != "ils" {
		t.Fatalf("render lexicon language %q, want ils", lex.Language)
	}
	if b, err := os.ReadFile("../signscore/lexicon/ils.json"); err == nil {
		var dict struct {
			Entries map[string]json.RawMessage `json:"entries"`
			Note    string                     `json:"note"`
		}
		if err := json.Unmarshal(b, &dict); err != nil {
			t.Fatal(err)
		}
		if len(dict.Entries) != 0 {
			t.Fatalf("ils dictionary has %d entries; documented IS "+
				"forms need per-item provenance and a generator "+
				"update, not silent filling", len(dict.Entries))
		}
		if !strings.Contains(dict.Note, "Deliberately empty") {
			t.Fatal("ils dictionary note must state deliberately empty")
		}
	}
	borrowed := 0
	for gloss, entry := range lex.Entries {
		if !entry.Placeholder || entry.Validated {
			t.Errorf("%s: must be placeholder and unvalidated", gloss)
		}
		if gloss == "IX" {
			continue
		}
		if !entry.wholeSignFallback() {
			t.Errorf("%s: render entry is not a borrowed fallback; "+
				"IS has no documented forms to render", gloss)
			continue
		}
		borrowed++
		if entry.FallbackDonor == "ils" || entry.FallbackDonor == "" {
			t.Errorf("%s: fallback donor %q must be another language",
				gloss, entry.FallbackDonor)
		}
		if !strings.Contains(entry.FullForm, "Not a documented") &&
			!strings.Contains(entry.FallbackNote, "Not documented") {
			t.Errorf("%s: fallback must say not documented IS", gloss)
		}
	}
	if borrowed != 45 {
		t.Fatalf("borrowed fallback entries = %d, want 45 concept gaps",
			borrowed)
	}
	// Demo evaluates with explicit opt-in; bare gloss errors.
	u, err := parseSign("# lang: ils\nHELLO^fb:ase IX(b) | " +
		"IX(1) WANT^fb:ase LEARN^fb:ase | GOOD^fb:ase DAY^fb:ase")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSignLexicon(u, lex); err != nil {
		t.Fatal(err)
	}
	u, err = parseSign("# lang: ils\nHELLO")
	if err != nil {
		t.Fatal(err)
	}
	err = validateSignLexicon(u, lex)
	if err == nil || !strings.Contains(err.Error(), "^fb:") {
		t.Fatalf("bare HELLO in ils must error naming ^fb: marker, got %v", err)
	}
}
