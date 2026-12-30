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
// #L/#R exist only as marked borrowed fallbacks, never documented.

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
		for gloss, entry := range lex.Entries {
			if !documented[gloss] && gloss != "IX" && gloss != "IK" && gloss != "JIJ" &&
				gloss != "#L" && gloss != "#R" && !entry.wholeSignFallback() {
				t.Errorf("render entry %s is not a documented NGT entry, pointing gloss, #L/#R fallback letter, or borrowed whole-sign fallback", gloss)
			}
			if documented[gloss] && entry.wholeSignFallback() {
				t.Errorf("documented entry %s must not be a borrowed fallback", gloss)
			}
		}
		for _, gloss := range []string{"#L", "#R"} {
			if documented[gloss] {
				t.Errorf("%s snuck into the documented dictionary; it is a borrowed fallback until evidenced", gloss)
			}
		}
	}
	if len(lex.Entries) < 77 {
		t.Fatalf("render lexicon has %d entries, want at least 78 documented + IX/IK/JIJ + #L/#R fallback", len(lex.Entries))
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
		if entry.wholeSignFallback() {
			// Borrowed whole signs render only under the explicit
			// opt-in marker; bare gloss errors (pinned in
			// sign_fallback_test.go).
			token = gloss + "^fb:" + entry.FallbackDonor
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

func TestNGTFallbackLettersWarnAndStayUndocumented(t *testing.T) {
	lex := loadNGTRenderLexicon(t)
	engine, err := signEngineFor("ngt")
	if err != nil {
		t.Fatal(err)
	}
	if len(engine.ManualAlphabet) != 26 {
		t.Fatalf("NGT manual alphabet has %d letters, want 24 documented + 2 fallback", len(engine.ManualAlphabet))
	}
	fallbackCount := 0
	for letter, def := range engine.ManualAlphabet {
		if def.Fallback {
			fallbackCount++
			if letter != "L" && letter != "R" {
				t.Errorf("letter %s marked fallback; only L/R are borrowed", letter)
			}
			if !strings.Contains(def.FallbackNote, "not documented NGT") {
				t.Errorf("letter %s fallback note %q must say not documented NGT", letter, def.FallbackNote)
			}
		}
	}
	if fallbackCount != 2 {
		t.Fatalf("fallback letters = %d, want exactly L and R", fallbackCount)
	}
	// Borrowed shapes are the common French-tradition/ASL ones.
	asl := aslManualAlphabet()
	for _, letter := range []string{"L", "R"} {
		if engine.ManualAlphabet[letter].Spec != asl[letter].Spec {
			t.Errorf("NGT fallback %s spec %+v, want ASL/French-tradition %+v",
				letter, engine.ManualAlphabet[letter].Spec, asl[letter].Spec)
		}
		entry, ok := lex.Entries["#"+letter]
		if !ok || !entry.Fallback || !entry.Placeholder || entry.Validated {
			t.Errorf("#%s render entry %+v ok=%v, want fallback placeholder unvalidated", letter, entry, ok)
		}
		if !strings.Contains(entry.FullForm, "FALLBACK") ||
			!strings.Contains(entry.Source, "not documented NGT") ||
			!strings.Contains(entry.Note, "not documented NGT") {
			t.Errorf("#%s must be marked fallback in full_form/source/note: %+v", letter, entry)
		}
	}
	// Documented letters are not fallback.
	for _, gloss := range []string{"#H", "#N", "HALLO"} {
		if lex.Entries[gloss].Fallback {
			t.Errorf("%s is documented and must not be marked fallback", gloss)
		}
	}
	warningsFor := func(line string) []string {
		u, err := parseSign("# lang: ngt\n" + line)
		if err != nil {
			t.Fatalf("%s parse: %v", line, err)
		}
		if err := validateSignLexicon(u, lex); err != nil {
			t.Fatalf("%s validate: %v", line, err)
		}
		if svg := signFrameSVG(u, lex, 0.2); !strings.Contains(svg, "<svg") {
			t.Fatalf("%s frame did not render", line)
		}
		return signLexiconWarnings(u, lex)
	}
	hasFallbackWarning := func(ws []string, what string) bool {
		for _, w := range ws {
			if strings.Contains(w, what) &&
				strings.Contains(w, "borrowed fallback letter -- not documented NGT") {
				return true
			}
		}
		return false
	}
	if ws := warningsFor("FS-LEREN"); !hasFallbackWarning(ws, "FS-LEREN letter L") {
		t.Errorf("FS-LEREN warnings %v, want borrowed-fallback warning for L", ws)
	}
	if ws := warningsFor("FS-ROOD"); !hasFallbackWarning(ws, "FS-ROOD letter R") {
		t.Errorf("FS-ROOD warnings %v, want borrowed-fallback warning for R", ws)
	}
	for _, gloss := range []string{"#L", "#R"} {
		if ws := warningsFor(gloss); !hasFallbackWarning(ws, gloss+":") {
			t.Errorf("%s warnings %v, want borrowed-fallback warning", gloss, ws)
		}
	}
	if ws := warningsFor("HALLO^hs:L"); !hasFallbackWarning(ws, "^hs:L") {
		t.Errorf("^hs:L warnings %v, want borrowed-fallback warning", ws)
	}
	// Documented-only lines carry no fallback warning.
	for _, w := range warningsFor("FS-JOOP #H #N HALLO") {
		if strings.Contains(w, "borrowed fallback") {
			t.Errorf("documented-only line warned fallback: %v", w)
		}
	}
	// Other undocumented glosses still error.
	u, err := parseSign("# lang: ngt\nONBEKEND")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSignLexicon(u, lex); err == nil {
		t.Fatal("undocumented gloss ONBEKEND must still error")
	}
	// #H up vs #N down: the observed orientation contrast, unchanged.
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
