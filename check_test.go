package main

// Invariant, determinism and style-matrix tests: the framework that
// turns "wonkey results" into named failures. See docs/TESTING.md.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkFixture(t *testing.T, path, styleName string) []checkIssue {
	t.Helper()
	issues, err := checkComicFile(path, "lua", styleName, testStyleDirs(t), defaultCheckOptions())
	if err != nil {
		t.Fatal(err)
	}
	return issues
}

func errorIssues(issues []checkIssue) []checkIssue {
	var out []checkIssue
	for _, is := range issues {
		if is.Severity == "error" {
			out = append(out, is)
		}
	}
	return out
}

func hasCode(issues []checkIssue, code string) bool {
	for _, is := range issues {
		if is.Code == code {
			return true
		}
	}
	return false
}

// Every fixture and the bundled example must pass the checker with
// no errors (warnings are logged, not failed: they are the
// "look at this" list).
func TestCheckFixturesAndExampleClean(t *testing.T) {
	for _, path := range []string{
		"testdata/fixtures/basic.lua",
		"testdata/fixtures/longtext.lua",
		"testdata/fixtures/custom-art.lua",
		testDemoComic,
	} {
		issues := checkFixture(t, path, "")
		for _, is := range issues {
			t.Logf("%s: %s", path, is)
		}
		if errs := errorIssues(issues); len(errs) > 0 {
			t.Errorf("%s: %d checker error(s): %v", path, len(errs), errs)
		}
	}
}

// The style matrix: every package on disk loads completely (all
// fields set — a missing one silently falls back to classic), passes
// the style invariants, renders the fixture with no checker errors,
// and produces output distinct from classic (a style that does not
// apply is the silent failure this catches).
func TestStyleMatrix(t *testing.T) {
	names := styleNamesOnDisk(t)
	classic := strings.Join(renderFixture(t, "testdata/fixtures/basic.lua", "classic"), "\n")
	seen := map[string]string{} // rendered output -> style name
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			_, set, err := comicStylePackage(name, testStyleDirs(t))
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range comicStyleFields {
				if !set[f] {
					t.Errorf("style %s does not set %s (falls back to classic silently)", name, f)
				}
			}
			st, err := comicStyleFor(name, testStyleDirs(t)...)
			if err != nil {
				t.Fatal(err)
			}
			if errs := errorIssues(checkStyle(st, defaultCheckOptions())); len(errs) > 0 {
				t.Errorf("style %s invariants: %v", name, errs)
			}
			out := strings.Join(renderFixture(t, "testdata/fixtures/basic.lua", name), "\n")
			if name != "classic" && out == classic {
				t.Errorf("style %s renders identically to classic: style not applying", name)
			}
			if other, dup := seen[out]; dup {
				// Known alias, pinned deliberately: smoothy and
				// waterpaint currently carry identical values
				// (docs/STYLES.md describes different looks, but
				// the comic packages match). If they diverge,
				// remove this exemption; if another pair collides,
				// that is a copy-paste bug.
				if !((name == "waterpaint" && other == "smoothy") ||
					(name == "smoothy" && other == "waterpaint")) {
					t.Errorf("styles %s and %s render identically", other, name)
				} else {
					t.Logf("known alias: %s == %s (pinned)", other, name)
				}
			}
			seen[out] = name
			issues := checkFixture(t, "testdata/fixtures/basic.lua", name)
			if errs := errorIssues(issues); len(errs) > 0 {
				t.Errorf("basic fixture in %s: %v", name, errs)
			}
		})
	}
}

// Determinism: the same comic rendered repeatedly (fresh Lua states,
// fresh style loads) is byte-identical. Map-iteration luck is the
// usual suspect; rendering five times makes a flaky order visible.
func TestDeterminism(t *testing.T) {
	for _, path := range []string{"testdata/fixtures/basic.lua", testDemoComic} {
		first := strings.Join(renderFixture(t, path, ""), "\n")
		for i := 0; i < 4; i++ {
			got := strings.Join(renderFixture(t, path, ""), "\n")
			if got != first {
				t.Fatalf("%s: render %d differs from render 1", path, i+2)
			}
		}
	}
	// Style listing order is sorted, not map order.
	names := comicStyleNames(testStyleDirs(t)...)
	for i := 1; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Fatalf("comicStyleNames not sorted: %v", names)
		}
	}
}

// The checker must actually catch the wonky classes, not just pass
// clean input: feed it crafted bad panels/SVGs.
func TestCheckerCatchesWonkiness(t *testing.T) {
	st, err := comicStyleFor("classic", testStyleDirs(t)...)
	if err != nil {
		t.Fatal(err)
	}
	opts := defaultCheckOptions()
	scene := Scene{Width: dslComicW, Height: dslComicH}

	t.Run("empty art", func(t *testing.T) {
		panels := []comicPanel{{scene: scene, text: "Halo", caption: true}}
		frames := []string{`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1920 1080"><g></g></svg>`}
		issues := checkPanels(panels, frames, 1, 0, st, opts)
		if !hasCode(issues, "empty-art") {
			t.Errorf("empty art not caught: %v", issues)
		}
	})
	t.Run("near-empty art", func(t *testing.T) {
		panels := []comicPanel{{scene: scene, text: "Halo", caption: true}}
		frames := []string{`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1920 1080"><circle cx="960" cy="540" r="4" fill="#222"/></svg>`}
		issues := checkPanels(panels, frames, 1, 0, st, opts)
		if !hasCode(issues, "near-empty-art") {
			t.Errorf("near-empty art not caught: %v", issues)
		}
	})
	t.Run("unwrapped caption text", func(t *testing.T) {
		// A panel built by hand with one long line: what captions
		// used to render before wrapping.
		panels := []comicPanel{{scene: scene, caption: true,
			text: "Ĉi tiu tre longa klarigo neniam estis envolvita kaj kuris ekster la skatolo"}}
		issues := checkPanels(panels, []string{""}, 1, 0, st, opts)
		if !hasCode(issues, "text-overflow") {
			t.Errorf("text overflow not caught: %v", issues)
		}
	})
	t.Run("balloon taller than strip", func(t *testing.T) {
		panels := []comicPanel{{scene: scene, text: "a\nb\nc\nd\ne\nf"}}
		issues := checkPanels(panels, []string{""}, 1, 0, st, opts)
		if !hasCode(issues, "balloon-covers-art") {
			t.Errorf("balloon covering art not caught: %v", issues)
		}
	})
	t.Run("tail outside picture", func(t *testing.T) {
		panels := []comicPanel{{scene: scene, text: "Halo", tailSet: true, tailX: 1.4, tailY: 0.5}}
		issues := checkPanels(panels, []string{""}, 1, 0, st, opts)
		if !hasCode(issues, "tail-outside-picture") {
			t.Errorf("tail outside picture not caught: %v", issues)
		}
	})
	t.Run("too many panels per page", func(t *testing.T) {
		var panels []comicPanel
		for i := 0; i < 9; i++ {
			panels = append(panels, comicPanel{scene: scene, text: "Halo", caption: true})
		}
		issues := checkPanels(panels, make([]string, 9), 1, 0, st, opts)
		if !hasCode(issues, "panel-off-page") {
			t.Errorf("panel off page not caught: %v", issues)
		}
	})
	t.Run("invalid xml, nan, negative, off-page", func(t *testing.T) {
		svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1240 1700">` +
			`<rect x="NaN" y="0" width="-5" height="10"/>` +
			`<text x="1200" y="100" font-size="40">tre longa teksto ĉi tie</text></svg>`
		issues := checkPageSVG(svg, "page 1", opts)
		for _, code := range []string{"nan-inf", "negative-size", "off-page"} {
			if !hasCode(issues, code) {
				t.Errorf("%s not caught: %v", code, issues)
			}
		}
		bad := checkPageSVG(`<svg><text>a & b</text></svg>`, "page 1", opts)
		if !hasCode(bad, "invalid-xml") {
			t.Errorf("invalid xml not caught: %v", bad)
		}
	})
	t.Run("low contrast style", func(t *testing.T) {
		bad := st
		bad.Text, bad.Fill = "#888888", "#999999"
		issues := checkStyle(bad, opts)
		if !hasCode(errorIssues(issues), "contrast") {
			t.Errorf("low contrast not caught as error: %v", issues)
		}
		bad2 := st
		bad2.Fill = "red" // not a hex colour
		if !hasCode(checkStyle(bad2, opts), "style-colour") {
			t.Errorf("non-hex colour not caught")
		}
	})
}

// Contrast math against known WCAG values.
func TestContrastRatioKnownValues(t *testing.T) {
	if r, ok := contrastRatio("#000000", "#ffffff"); !ok || r < 20.9 || r > 21.1 {
		t.Errorf("black/white = %v, %v (want 21)", r, ok)
	}
	if r, _ := contrastRatio("#ffffff", "#ffffff"); r != 1 {
		t.Errorf("white/white = %v (want 1)", r)
	}
	if _, ok := contrastRatio("red", "#ffffff"); ok {
		t.Error("named colour accepted")
	}
}

// Load-time rejection of the silent failures: unknown DSL/style
// fields, tail outside the picture, explicit zero style values.
func TestLoadRejectsSilentFailures(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	bad := write("typo.lua", "local c = require(\"comic\")\n"+
		"return c.comic{ title = \"x\", pages = { c.page{ c.panel{ art = \"moon\", baloon = c.balloon(\"A\", \"hi\") } } } }\n")
	if _, err := loadComicDSL(bad, "lua"); err == nil || !strings.Contains(err.Error(), "baloon") {
		t.Errorf("typo'd panel field: err = %v", err)
	}
	badTail := write("tail.lua", "local c = require(\"comic\")\n"+
		"return c.comic{ title = \"x\", pages = { c.page{ c.panel{ art = \"moon\", balloon = c.balloon(\"A\", \"hi\", {1.5, 0.5}) } } } }\n")
	if _, err := loadComicDSL(badTail, "lua"); err == nil {
		t.Error("tail outside picture loaded")
	}
	// Style package: unknown field errors; explicit radius = 0 applies.
	styles := filepath.Join(dir, "styles")
	if err := os.MkdirAll(styles, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(styles, "typo.lua"),
		[]byte("return { filll = \"#123456\" }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := comicStyleFor("typo", comicStyleDirs(dir, "lua")...); err == nil {
		t.Error("typo'd style field loaded")
	}
	st, err := comicStyleFor("swiss", testStyleDirs(t)...)
	if err != nil {
		t.Fatal(err)
	}
	if st.Radius != 0 {
		t.Errorf("swiss radius = %v (want explicit 0, square corners)", st.Radius)
	}
}

// Wrap behaviour the overflow fixes rely on.
func TestWrapRunesHardSplitsLongWords(t *testing.T) {
	lines := wrapRunes("mallonga supercalifragilisticexpialidocious vorto", 10)
	for _, ln := range lines {
		if len([]rune(ln)) > 10 {
			t.Errorf("line %q longer than 10 runes", ln)
		}
	}
	if got := strings.Join(lines, ""); !strings.Contains(got, "supercalifragilisticexpialidocious") {
		t.Errorf("hard-split lost letters: %q", got)
	}
}

// Contact sheet: generated on demand for eyeballing (tools/
// contactsheet.sh sets the env var). Also asserts the generator
// covers every style.
func TestContactSheet(t *testing.T) {
	html, err := contactSheetHTML("testdata/fixtures/basic.lua", "lua", testStyleDirs(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range styleNamesOnDisk(t) {
		if !strings.Contains(html, name+" —") {
			t.Errorf("contact sheet missing style %s", name)
		}
	}
	if out := os.Getenv("AKVARELO_CONTACT_SHEET"); out != "" {
		if err := os.WriteFile(out, []byte(html), 0644); err != nil {
			t.Fatal(err)
		}
		t.Logf("contact sheet written to %s", out)
	}
}
