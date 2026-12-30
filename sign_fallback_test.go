package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Concept-keyed whole-sign fallback: VANDAAG/GAAN/WERKEN are
// documented NGT gaps (signscore data/concepts.json); the ASL forms
// TODAY/GO/WORK may stand in ONLY under the explicit written
// opt-in ^fb:ase. Bare gloss errors, wrong donor errors, ^fb: on a
// documented entry errors, and the fallback never counts as
// documented. (NACHT left this list 2026-12-30 when NACHT-A was
// documented; its fallback was removed by the generator.)

var ngtFallbackGaps = []struct{ gloss, concept, donorGloss string }{
	{"VANDAAG", "today", "TODAY"},
	{"GAAN", "go", "GO"},
	{"WERKEN", "work", "WORK"},
}

func TestWholeSignFallbackEntriesPresent(t *testing.T) {
	lex := loadNGTRenderLexicon(t)
	asl, err := loadSignLexicon("examples/sign-lexicon-asl.json")
	if err != nil {
		t.Fatal(err)
	}
	wholeSign, letters := 0, 0
	for gloss, entry := range lex.Entries {
		switch {
		case entry.wholeSignFallback():
			wholeSign++
			if entry.FallbackDonor != "ase" {
				t.Errorf("%s fallback donor %q, want ase", gloss, entry.FallbackDonor)
			}
		case entry.Fallback:
			letters++
		}
	}
	if wholeSign != 3 || letters != 2 {
		t.Fatalf("fallback entries: %d whole-sign, %d letters; want 3 + #L/#R", wholeSign, letters)
	}
	if len(lex.Entries) != 86 {
		t.Fatalf("NGT render entries = %d, want 78 documented + IX/IK/JIJ + #L/#R + 3 borrowed", len(lex.Entries))
	}
	for _, gap := range ngtFallbackGaps {
		entry, ok := lex.Entries[gap.gloss]
		if !ok {
			t.Fatalf("%s: no fallback render entry; run tools/gen-fallback-lexicon.py", gap.gloss)
		}
		if !entry.Fallback || !entry.Placeholder || entry.Validated {
			t.Errorf("%s: fallback=%v placeholder=%v validated=%v, want borrowed placeholder unvalidated",
				gap.gloss, entry.Fallback, entry.Placeholder, entry.Validated)
		}
		if entry.FallbackConcept != gap.concept || entry.FallbackGloss != gap.donorGloss {
			t.Errorf("%s: concept/gloss = %q/%q, want %q/%q",
				gap.gloss, entry.FallbackConcept, entry.FallbackGloss, gap.concept, gap.donorGloss)
		}
		donor := asl.Entries[gap.donorGloss]
		if entry.Duration != donor.Duration || !reflect.DeepEqual(entry.Poses, donor.Poses) ||
			!reflect.DeepEqual(entry.Handshape, donor.Handshape) {
			t.Errorf("%s: poses/handshape/duration must be copied from ASL %s", gap.gloss, gap.donorGloss)
		}
		for _, want := range []string{"not documented NGT", "ASL-LEX", "CC BY-NC", gap.donorGloss} {
			if !strings.Contains(entry.Source, want) {
				t.Errorf("%s source %q missing %q (donor credit travels with the form)", gap.gloss, entry.Source, want)
			}
		}
		if !strings.Contains(entry.FullForm, "FALLBACK "+gap.gloss+"^fb:ase") ||
			!strings.Contains(entry.FallbackNote, "documenting "+gap.gloss) ||
			!strings.Contains(entry.Note, "Not documented NGT") {
			t.Errorf("%s must say borrowed/not documented/documenting-removes in full_form, note, fallback_note: %+v", gap.gloss, entry)
		}
	}
	// Documented dictionary: 78, gaps absent.
	if documented := documentedNGTGlosses(t); documented != nil {
		if len(documented) != 78 {
			t.Fatalf("documented NGT entries = %d, want 78 (fallbacks never count as documented)", len(documented))
		}
		for _, gap := range ngtFallbackGaps {
			if documented[gap.gloss] {
				t.Errorf("%s snuck into the documented dictionary; it is a borrowed fallback until evidenced", gap.gloss)
			}
		}
	}
	// Concept spine, when the sibling checkout has it, agrees.
	if b, err := os.ReadFile("../signscore/data/concepts.json"); err == nil {
		var file srConceptFile
		if err := json.Unmarshal(b, &file); err != nil {
			t.Fatal(err)
		}
		gaps := map[string]string{} // target gloss -> concept
		for _, concept := range file.Concepts {
			for _, form := range concept.Forms["dse"] {
				if form.Status == "gap" {
					gaps[form.Gloss] = concept.ID
				}
			}
		}
		if len(gaps) != 3 {
			t.Fatalf("concepts.json dse gaps = %v, want the 3 known gaps", gaps)
		}
		for _, gap := range ngtFallbackGaps {
			if gaps[gap.gloss] != gap.concept {
				t.Errorf("concepts.json gap %s concept %q, want %q", gap.gloss, gaps[gap.gloss], gap.concept)
			}
		}
	}
}

func TestWholeSignFallbackMarkerContract(t *testing.T) {
	lex := loadNGTRenderLexicon(t)
	parseValidate := func(line string) (signUtterance, error) {
		u, err := parseSign("# lang: ngt\n" + line)
		if err != nil {
			return u, err
		}
		return u, validateSignLexicon(u, lex)
	}
	for _, gap := range ngtFallbackGaps {
		// Bare gap gloss errors, naming the required marker.
		if _, err := parseValidate(gap.gloss); err == nil ||
			!strings.Contains(err.Error(), "explicit fallback marker") ||
			!strings.Contains(err.Error(), gap.gloss+"^fb:ase") {
			t.Errorf("bare %s error = %v, want explicit-marker error naming %s^fb:ase", gap.gloss, err, gap.gloss)
		}
		// Marked: renders, warns, caption gloss stays the target.
		u, err := parseValidate(gap.gloss + "^fb:ase")
		if err != nil {
			t.Fatalf("%s^fb:ase: %v", gap.gloss, err)
		}
		if u.Tokens[0].FallbackDonor != "ase" || u.Tokens[0].Gloss != gap.gloss {
			t.Errorf("token = %+v, want gloss %s donor ase", u.Tokens[0], gap.gloss)
		}
		joined := strings.Join(signLexiconWarnings(u, lex), "; ")
		for _, want := range []string{"borrowed whole-sign fallback", "ASL " + gap.donorGloss,
			"concept " + gap.concept, "not documented NGT"} {
			if !strings.Contains(joined, want) {
				t.Errorf("%s warnings %q missing %q", gap.gloss, joined, want)
			}
		}
		if strings.Contains(joined, "borrowed fallback letter") {
			t.Errorf("%s warned as a fallback LETTER; whole-sign warning must be distinct: %q", gap.gloss, joined)
		}
		svg := signFrameSVG(u, lex, 0.2)
		if !strings.Contains(svg, `data-hint="fallback"`) ||
			!strings.Contains(svg, gap.gloss+" · fallback: ASL "+gap.donorGloss) {
			t.Errorf("%s frame missing fallback hint pill", gap.gloss)
		}
		segs := signSegments(u, lex)
		if len(segs) != 1 || segs[0].tok.Gloss != gap.gloss {
			t.Errorf("%s segment gloss = %+v, want %s (caption stays target gloss)", gap.gloss, segs, gap.gloss)
		}
		if vtt := signVTT(u, lex); !strings.Contains(vtt, gap.gloss+"^fb:ase") {
			t.Errorf("%s VTT %q must carry the written marker", gap.gloss, vtt)
		}
		timeline, err := signTimelineJSON(u, lex)
		if err != nil || !strings.Contains(string(timeline), `"fallback_donor": "ase"`) {
			t.Errorf("%s timeline = %s, %v; want fallback_donor ase", gap.gloss, timeline, err)
		}
	}
	// Alias canonicalises: ^fb:asl is ^fb:ase.
	u, err := parseValidate("VANDAAG^fb:asl")
	if err != nil || u.Tokens[0].FallbackDonor != "ase" {
		t.Errorf("VANDAAG^fb:asl = %+v, %v; want donor canonicalised to ase", u.Tokens, err)
	}
	// Wrong donor, self donor, unknown donor, duplicate, empty.
	for line, want := range map[string]string{
		"VANDAAG^fb:lpsl":       "wrong donor",
		"VANDAAG^fb:dse":        "itself",
		"VANDAAG^fb:ngt":        "itself",
		"VANDAAG^fb:xyz":        "unknown fallback donor",
		"VANDAAG^fb:ase^fb:ase": "duplicate fallback marker",
		"VANDAAG^fb:":           "^fb:<donor-engine-code>",
		"VANDAAG^fb":            "^fb:<donor-engine-code>",
		// Documented entry with marker: never silently replaced.
		"HALLO^fb:ase": "documented",
		// Marker without a fallback entry / unknown gloss.
		"ONBEKEND^fb:ase": "no borrowed whole-sign fallback entry",
		"ONBEKEND":        "refusing to invent forms",
		// Letter fallbacks and fingerspelling take no marker.
		"#L^fb:ase":       "fallback letter",
		"FS-LEREN^fb:ase": "fingerspelling",
	} {
		if _, err := parseValidate(line); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s error = %v, want containing %q", line, err, want)
		}
	}
	// Documented-only and letter-fallback lines unchanged.
	if _, err := parseValidate("HALLO #L FS-LEREN"); err != nil {
		t.Errorf("documented + letter fallback line: %v", err)
	}
}

func TestWholeSignFallbackMutationSensitivity(t *testing.T) {
	lex := loadNGTRenderLexicon(t)
	clone := func() signLexicon {
		out := lex
		out.Entries = map[string]signEntry{}
		for gloss, entry := range lex.Entries {
			out.Entries[gloss] = entry
		}
		return out
	}
	validate := func(l signLexicon, line string) error {
		u, err := parseSign("# lang: ngt\n" + line)
		if err != nil {
			return err
		}
		return validateSignLexicon(u, l)
	}
	// Strip fallback:true (donor fields kept): malformed, errors.
	mut := clone()
	e := mut.Entries["VANDAAG"]
	e.Fallback = false
	mut.Entries["VANDAAG"] = e
	if err := validate(mut, "VANDAAG^fb:ase"); err == nil ||
		!strings.Contains(err.Error(), "fallback:true") {
		t.Errorf("fallback-stripped entry error = %v, want fallback:true requirement", err)
	}
	// Strip placeholder: borrowed form claiming to be real, errors.
	mut = clone()
	e = mut.Entries["VANDAAG"]
	e.Placeholder = false
	mut.Entries["VANDAAG"] = e
	if err := validate(mut, "VANDAAG^fb:ase"); err == nil ||
		!strings.Contains(err.Error(), "placeholder:true") {
		t.Errorf("placeholder-stripped entry error = %v", err)
	}
	// Strip ALL fallback marking: bare VANDAAG now validates and no
	// borrowed warning fires -- i.e. the contract assertions above
	// WOULD fail on this mutation, which is the point of pinning it.
	mut = clone()
	e = mut.Entries["VANDAAG"]
	e.Fallback, e.FallbackDonor, e.FallbackConcept, e.FallbackGloss = false, "", "", ""
	mut.Entries["VANDAAG"] = e
	if err := validate(mut, "VANDAAG"); err != nil {
		t.Fatalf("fully stripped entry should (wrongly) validate bare: %v", err)
	}
	u, _ := parseSign("# lang: ngt\nVANDAAG")
	if joined := strings.Join(signLexiconWarnings(u, mut), "; "); strings.Contains(joined, "borrowed whole-sign") {
		t.Errorf("stripped entry still warns borrowed: %q", joined)
	}
}

// The generator asserts a gap gloss is absent from the target
// dictionary. Simulate a dictionary that (wrongly, or newly)
// contains VANDAAG in a temp signscore tree: generation must fail
// before writing anything.
func TestFallbackGeneratorRejectsDocumentedGap(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not available")
	}
	root := t.TempDir()
	for _, name := range []string{"asl", "ngt", "lukapona", "dgs", "ils"} {
		dir := filepath.Join(root, "lexicon")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		entries := "{}"
		if name == "ngt" {
			entries = `{"VANDAAG":{}}`
		}
		if err := os.WriteFile(filepath.Join(dir, name+".json"),
			[]byte(`{"entries":`+entries+`}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	concepts := `{"version":1,"concepts":[{"id":"today","label":"today",` +
		`"forms":{"ase":[{"gloss":"TODAY","status":"documented"}],` +
		`"dse":[{"gloss":"VANDAAG","status":"gap"}]}}]}`
	if err := os.WriteFile(filepath.Join(root, "data", "concepts.json"),
		[]byte(concepts), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(python, "tools/gen-fallback-lexicon.py", root).CombinedOutput()
	if err == nil || !strings.Contains(string(out), "is in the NGT dictionary") {
		t.Fatalf("generator with VANDAAG documented: err=%v out=%s, want dictionary assertion", err, out)
	}
}

func TestSignReadFallbackCandidates(t *testing.T) {
	if _, err := os.Stat("../signscore/data/concepts.json"); err != nil {
		t.Skip("signscore concepts.json not present")
	}
	donorLang, donorLex, err := srLoadCandidateLexiconFile("examples/sign-lexicon-asl.json")
	if err != nil {
		t.Fatal(err)
	}
	if donorLang != "ase" {
		t.Fatalf("donor lexicon language %q, want ase", donorLang)
	}
	specs, err := srLoadConceptFallbacks("../signscore/data/concepts.json", "ngt", donorLang, donorLex)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 3 {
		t.Fatalf("fallback specs = %+v, want 3 NGT gaps", specs)
	}
	byGloss := map[string]srFallbackSpec{}
	for _, spec := range specs {
		byGloss[spec.TargetGloss] = spec
	}
	for _, gap := range ngtFallbackGaps {
		spec, ok := byGloss[gap.gloss]
		if !ok || spec.Concept != gap.concept || spec.DonorGloss != gap.donorGloss || spec.DonorCode != "ase" {
			t.Errorf("spec for %s = %+v ok=%v", gap.gloss, spec, ok)
		}
	}
	// Donor/target confusion is an error, never a guess.
	if _, err := srLoadConceptFallbacks("../signscore/data/concepts.json", "dse", "dse", donorLex); err == nil {
		t.Error("donor == target must error")
	}
	if _, err := srLoadConceptFallbacks("../signscore/data/concepts.json", "dse", "", donorLex); err == nil {
		t.Error("undeclared donor language must error")
	}

	feats := srFeatures{Duration: 0.9, CentroidX: 0.5, CentroidY: 0.5,
		Travel: 0.4, MeanEnergy: 0.008, EnergyPeaks: 1, LocationBand: "neutral"}
	// Native strong AND better than every borrowed form: native only.
	strong := []srCandidate{{Gloss: "HALLO", Score: 99, Token: "HALLO"}}
	if got := srAppendFallbackCandidates(feats, strong, specs, "dse", 10); len(got) != 1 || got[0].Fallback {
		t.Errorf("strong native candidates = %+v, want native only", got)
	}
	// Native strong but a borrowed form explains the segment at
	// least as well: borrowed appended BELOW native (measured:
	// some native entry always clears the threshold, so this rule
	// is what surfaces an actually-borrowed sign).
	beaten := []srCandidate{{Gloss: "HALLO", Score: srFallbackNativeThreshold, Token: "HALLO"}}
	gotBeaten := srAppendFallbackCandidates(feats, beaten, specs, "dse", 10)
	if len(gotBeaten) != 4 || gotBeaten[0].Gloss != "HALLO" || gotBeaten[0].Fallback {
		t.Errorf("beaten native candidates = %+v, want native first then 3 borrowed", gotBeaten)
	}
	for _, c := range gotBeaten[1:] {
		if !c.Fallback {
			t.Errorf("appended candidate %+v not marked fallback", c)
		}
	}
	// Native weak: borrowed appended BELOW native, marked, tokened.
	weak := []srCandidate{{Gloss: "HALLO", Score: 1, Token: "HALLO"},
		{Gloss: "JA", Score: 0.5, Token: "JA"}}
	got := srAppendFallbackCandidates(feats, weak, specs, "dse", 10)
	if len(got) != 5 || got[0].Gloss != "HALLO" || got[1].Gloss != "JA" {
		t.Fatalf("weak native candidates = %+v, want 2 native then 3 borrowed", got)
	}
	for _, c := range got[2:] {
		if !c.Fallback || c.DonorLanguage != "ase" || c.Concept == "" ||
			c.Token != c.Gloss+"^fb:ase" || c.Validated ||
			!strings.Contains(c.Why, "not documented NGT") {
			t.Errorf("borrowed candidate = %+v, want marked/tokened/unvalidated", c)
		}
	}
	// No native lexicon: borrowed candidates still surface.
	if got := srAppendFallbackCandidates(feats, nil, specs, "dse", 10); len(got) != 3 {
		t.Errorf("no-native candidates = %+v, want 3 borrowed", got)
	}
	// The native scorer never offers a borrowed form as native:
	// scoring the NGT render lexicon itself yields no gap glosses.
	ngtLex, err := srLoadCandidateLexicon("examples/sign-lexicon-ngt.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range srScoreCandidates(feats, ngtLex, 0) {
		if c.Fallback {
			t.Errorf("native scorer returned fallback candidate %+v", c)
		}
		for _, gap := range ngtFallbackGaps {
			if c.Gloss == gap.gloss {
				t.Errorf("native scorer offered borrowed %s as a native candidate", gap.gloss)
			}
		}
	}
}

func TestPlaygroundFallbackWiring(t *testing.T) {
	app, err := os.ReadFile("web-sign/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"VANDAAG^fb:ase", "GAAN^fb:ase", "WERKEN^fb:ase",
		"not documented NGT", "(fallback)", "concepts.json",
		"borrowed fallback signs", "borrowed fallback letters",
		"Gap evidence", "Donor evidence",
	} {
		if !strings.Contains(string(app), want) {
			t.Errorf("web-sign/app.js missing %q", want)
		}
	}
	build, err := os.ReadFile("scripts/build-sign-web.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(build), "data/concepts.json") ||
		!strings.Contains(string(build), "concepts.json\"") {
		t.Error("build-sign-web.sh must ship concepts.json")
	}
}
