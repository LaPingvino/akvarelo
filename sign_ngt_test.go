package main

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// The NGT render lexicon is generated from signscore's documented
// dictionary (tools/gen-ngt-render-lexicon.py). These tests pin the
// contract Joop asked for: every documented entry renders in the
// signer, the playground sample uses only documented glosses, and
// the undocumented letters #L/#R stay missing instead of invented.

func loadNGTRenderLexicon(t *testing.T) signLexicon {
	t.Helper()
	lex, err := loadSignLexicon("examples/sign-lexicon-ngt.json")
	if err != nil {
		t.Fatal(err)
	}
	if lex.Language != "dse" {
		t.Fatalf("render lexicon language %q, want dse", lex.Language)
	}
	return lex
}

// documentedNGTGlosses reads the sibling signscore checkout when it
// is present (Pages build, local workspace). Without it, the test
// still pins the generated set's size and shape, so removing an
// entry from the render lexicon fails either way.
func documentedNGTGlosses(t *testing.T) map[string]bool {
	t.Helper()
	b, err := os.ReadFile("../signscore/lexicon/ngt.json")
	if err != nil {
		t.Logf("signscore sibling not present (%v); pinning generated set only", err)
		return nil
	}
	var dict struct {
		Entries map[string]json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(b, &dict); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for gloss := range dict.Entries {
		out[gloss] = true
	}
	return out
}

func TestNGTEveryDocumentedEntryRenders(t *testing.T) {
	lex := loadNGTRenderLexicon(t)
	documented := documentedNGTGlosses(t)
	if documented != nil {
		for gloss := range documented {
			if _, ok := lex.Entries[gloss]; !ok {
				t.Errorf("documented NGT entry %s has no render entry; regenerate with tools/gen-ngt-render-lexicon.py", gloss)
			}
		}
		for gloss := range lex.Entries {
			if !documented[gloss] && gloss != "IX" && gloss != "IK" && gloss != "JIJ" {
				t.Errorf("render entry %s is not a documented NGT entry or pointing gloss", gloss)
			}
		}
	}
	if len(lex.Entries) < 75 {
		t.Fatalf("render lexicon has %d entries, want at least 72 documented + IX/IK/JIJ", len(lex.Entries))
	}
	for gloss, entry := range lex.Entries {
		if !entry.Placeholder || entry.Validated {
			t.Errorf("%s: placeholder=%v validated=%v, want placeholder unvalidated schematic", gloss, entry.Placeholder, entry.Validated)
		}
		if entry.Source == "" || entry.FullForm == "" {
			t.Errorf("%s: render entry must carry source and full_form provenance", gloss)
		}
		if len(entry.Poses) == 0 {
			t.Errorf("%s: no poses", gloss)
		}
		// Every entry parses, validates and renders as a gloss line.
		token := gloss
		if gloss == "IX" {
			token = "IX(2)"
		}
		u, err := parseSign("# lang: ngt\n" + token)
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
	// Pointing in context: shorthand and bound loci.
	u, err := parseSign("# lang: ngt\nHALLO JIJ | IK WILLEN LEREN | IX(a) GEVEN(a>1)")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSignLexicon(u, lex); err != nil {
		t.Fatal(err)
	}
}

func TestNGTMissingLettersStayMissing(t *testing.T) {
	lex := loadNGTRenderLexicon(t)
	for _, gloss := range []string{"#L", "#R"} {
		if _, ok := lex.Entries[gloss]; ok {
			t.Errorf("%s must stay absent until documented", gloss)
		}
	}
	engine, err := signEngineFor("ngt")
	if err != nil {
		t.Fatal(err)
	}
	if len(engine.ManualAlphabet) != 24 {
		t.Fatalf("NGT manual alphabet has %d letters, want 24 documented", len(engine.ManualAlphabet))
	}
	for _, letter := range []string{"L", "R"} {
		if _, ok := engine.ManualAlphabet[letter]; ok {
			t.Errorf("letter %s codified without documentation", letter)
		}
	}
	// FS- over documented letters renders; L/R error clearly.
	u, err := parseSign("# lang: ngt\nFS-JOOP")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSignLexicon(u, lex); err != nil {
		t.Fatal(err)
	}
	u, err = parseSign("# lang: ngt\nFS-LEREN")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSignLexicon(u, lex); err == nil ||
		!strings.Contains(err.Error(), "letter L has no form") {
		t.Fatalf("FS-LEREN must error on undocumented L, got %v", err)
	}
	// #H up vs #N down: the observed orientation contrast.
	if got := lex.Entries["#H"].Poses[0].RightOrientation; got != 0 {
		t.Errorf("#H orientation %v, want 0 (fingers up)", got)
	}
	if got := lex.Entries["#N"].Poses[0].RightOrientation; got != 180 {
		t.Errorf("#N orientation %v, want 180 (fingers down)", got)
	}
}

func TestNGTPlaygroundSampleUsesDocumentedGlosses(t *testing.T) {
	lex := loadNGTRenderLexicon(t)
	documented := documentedNGTGlosses(t)
	b, err := os.ReadFile("web-sign/app.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)dse: \{\s+//.*?demo: "([^"]+)"`).FindSubmatch(b)
	if m == nil {
		t.Fatal("could not find dse demo sample in web-sign/app.js")
	}
	sample := strings.ReplaceAll(string(m[1]), `\n`, "\n")
	u, err := parseSign(sample)
	if err != nil {
		t.Fatalf("sample does not parse: %v", err)
	}
	if err := validateSignLexicon(u, lex); err != nil {
		t.Fatalf("sample does not evaluate with shipped render lexicon: %v", err)
	}
	for _, tok := range u.Tokens {
		if tok.PauseDur > 0 {
			continue
		}
		if documented != nil && !documented[tok.Gloss] &&
			tok.Gloss != "IX" && tok.Gloss != "IK" && tok.Gloss != "JIJ" {
			t.Errorf("sample token %s is not a documented NGT gloss", tok.Gloss)
		}
		if _, ok := lex.Entries[tok.Gloss]; !ok {
			t.Errorf("sample token %s has no render entry", tok.Gloss)
		}
	}
	if svg := signFrameSVG(u, lex, 0.4); !strings.Contains(svg, "<svg") {
		t.Fatal("sample frame did not render")
	}
}

func TestNGTLetterAndDigitGlossParsing(t *testing.T) {
	u, err := parseSign("# lang: ngt\n#A #h 1 10 WEEKEND")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"#A", "#H", "1", "10", "WEEKEND"}
	if len(u.Tokens) != len(want) {
		t.Fatalf("tokens %+v", u.Tokens)
	}
	for i, gloss := range want {
		if u.Tokens[i].Gloss != gloss {
			t.Errorf("token %d gloss %q, want %q", i, u.Tokens[i].Gloss, gloss)
		}
	}
	// Hyphenated corpus notation is still fingerspelling, not a gloss.
	u, err = parseSign("# lang: ngt\n#j-o-o-p")
	if err != nil {
		t.Fatal(err)
	}
	if u.Tokens[0].Fingerspelled != "JOOP" {
		t.Fatalf("#j-o-o-p parsed as %+v, want fingerspelling JOOP", u.Tokens[0])
	}
	// ASL #A stays a loan sign; the letter-gloss rule is NGT notation.
	u, err = parseSign("# lang: asl\n#A")
	if err != nil {
		t.Fatal(err)
	}
	if u.Tokens[0].Gloss != "LOAN-A" {
		t.Fatalf("ASL #A parsed as %q, want LOAN-A", u.Tokens[0].Gloss)
	}
}
