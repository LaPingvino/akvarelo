package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// DGS entries are SignDict video-link documentation with no
// phonology: every documented entry must render as a neutral flagged
// placeholder (never an invented form), and the sample must use only
// documented German glosses.
func TestDGSEveryDocumentedEntryRendersVideoOnly(t *testing.T) {
	lex, err := loadSignLexicon("examples/sign-lexicon-dgs.json")
	if err != nil {
		t.Fatal(err)
	}
	if lex.Language != "gsg" {
		t.Fatalf("render lexicon language %q, want gsg", lex.Language)
	}
	var documented map[string]bool
	if b, err := os.ReadFile("../signscore/lexicon/dgs.json"); err == nil {
		var dict struct {
			Entries map[string]struct {
				VideoOnly   bool `json:"video_only"`
				Placeholder bool `json:"placeholder"`
				Validated   bool `json:"validated"`
				Links       []struct {
					URL     string `json:"url"`
					Licence string `json:"licence"`
				} `json:"links"`
			} `json:"entries"`
		}
		if err := json.Unmarshal(b, &dict); err != nil {
			t.Fatal(err)
		}
		documented = map[string]bool{}
		for gloss, e := range dict.Entries {
			documented[gloss] = true
			if !e.VideoOnly || !e.Placeholder || e.Validated {
				t.Errorf("%s: dictionary entry must be video_only placeholder unvalidated", gloss)
			}
			if len(e.Links) == 0 || !strings.HasPrefix(e.Links[0].URL, "https://signdict.org/entry/") {
				t.Errorf("%s: dictionary entry must link its SignDict entry page", gloss)
			}
			if _, ok := lex.Entries[gloss]; !ok {
				t.Errorf("documented DGS entry %s has no render entry; regenerate with tools/gen-dgs-render-lexicon.py", gloss)
			}
		}
	}
	for gloss, entry := range lex.Entries {
		if documented != nil && !documented[gloss] && gloss != "IX" &&
			!entry.wholeSignFallback() {
			t.Errorf("render entry %s is not documented DGS, IX, or borrowed fallback", gloss)
		}
		if !entry.Placeholder || entry.Validated {
			t.Errorf("%s: render entry must be placeholder and unvalidated", gloss)
		}
		if gloss != "IX" && !entry.wholeSignFallback() &&
			!strings.Contains(entry.FullForm, "video-only") {
			t.Errorf("%s: full_form must flag video-only, got %q", gloss, entry.FullForm)
		}
		if len(entry.Poses) == 0 {
			t.Errorf("%s: no poses", gloss)
		}
	}
	if len(lex.Entries) < 4755 {
		t.Fatalf("render lexicon has %d entries, want at least 4754 documented + IX", len(lex.Entries))
	}
	// Sample sentence evaluates; unknown gloss still errors.
	u, err := parseSign("# lang: dgs\nHALLO IX(b) | DANKE | JA | WASSER ESSEN")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSignLexicon(u, lex); err != nil {
		t.Fatal(err)
	}
	u, err = parseSign("# lang: dgs\nNICHTDA")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSignLexicon(u, lex); err == nil {
		t.Fatal("unknown DGS gloss NICHTDA must error, not invent a form")
	}
}
