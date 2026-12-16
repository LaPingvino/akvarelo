package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The style packages live in lua/styles/; the tests run in the repo
// root, so that directory is the shared one.
func testStyleDirs(t *testing.T) []string {
	t.Helper()
	return comicStyleDirs("", "lua")
}

func TestComicStyleClassic(t *testing.T) {
	st, err := comicStyleFor("classic", testStyleDirs(t)...)
	if err != nil {
		t.Fatal(err)
	}
	if st.Fill != "#ffffff" || st.CaptionFill != "#fff2b0" || st.Text != "#222222" {
		t.Errorf("classic = %+v", st)
	}
	if st.StrokeWidth != 3.5 || st.Radius != 14 || st.TailHalf != 12 || st.FontSize != 24 {
		t.Errorf("classic numbers = %+v", st)
	}
}

func TestComicStyleSoft(t *testing.T) {
	st, err := comicStyleFor("soft", testStyleDirs(t)...)
	if err != nil {
		t.Fatal(err)
	}
	if st.Radius != 24 || st.StrokeWidth != 2.5 || st.TailHalf != 16 || st.FontSize != 23 {
		t.Errorf("soft = %+v", st)
	}
}

func TestComicStyleWigglyIsTheMp4(t *testing.T) {
	st, err := comicStyleFor("wiggly", testStyleDirs(t)...)
	if err != nil {
		t.Fatal(err)
	}
	// The film's own constants: paper/ink, the baked-subtitle plate,
	// the sketch stroke, the banner red.
	if st.Fill != "#fffef0" || st.Text != "#1a1a1a" || st.Stroke != "#1a1a1a" {
		t.Errorf("wiggly paper/ink = %+v", st)
	}
	if st.CaptionFill != "#1a1a1a" || st.CaptionText != "#fffef0" {
		t.Errorf("wiggly captions = %+v", st)
	}
	if st.StrokeWidth != 3.5 || st.Accent != "#d8241c" {
		t.Errorf("wiggly stroke/accent = %+v", st)
	}
}

func TestComicStyleUnknownNames(t *testing.T) {
	_, err := comicStyleFor("bogus", testStyleDirs(t)...)
	if err == nil {
		t.Fatal("bogus style loaded")
	}
	for _, want := range []string{"classic", "wiggly", "soft"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not list %s", err, want)
		}
	}
}

func TestComicStyleBadName(t *testing.T) {
	for _, name := range []string{"../x", "a/b", "", "a b"} {
		if _, err := comicStyleFor(name, testStyleDirs(t)...); err == nil {
			t.Errorf("name %q accepted", name)
		}
	}
}

func TestComicStylePartialPackageAndProjectWins(t *testing.T) {
	dir := t.TempDir()
	styles := filepath.Join(dir, "styles")
	if err := os.MkdirAll(styles, 0755); err != nil {
		t.Fatal(err)
	}
	// A package that sets one field only: the rest is classic.
	if err := os.WriteFile(filepath.Join(styles, "mia.lua"),
		[]byte("return { fill = \"#123456\" }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	st, err := comicStyleFor("mia", comicStyleDirs(dir, "lua")...)
	if err != nil {
		t.Fatal(err)
	}
	if st.Fill != "#123456" {
		t.Errorf("mia fill = %s", st.Fill)
	}
	if st.Stroke != "#222222" || st.FontSize != 24 {
		t.Errorf("mia fell back wrong: %+v", st)
	}
	// A project-local package wins over the shared one of the
	// same name.
	if err := os.WriteFile(filepath.Join(styles, "soft.lua"),
		[]byte("return { fill = \"#654321\" }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	st, err = comicStyleFor("soft", comicStyleDirs(dir, "lua")...)
	if err != nil {
		t.Fatal(err)
	}
	if st.Fill != "#654321" {
		t.Errorf("project soft fill = %s (shared won)", st.Fill)
	}
	// Missing fields fall back to classic, not to the shared
	// package of the same name: the local file replaces it.
	if st.Radius != 14 {
		t.Errorf("project soft radius = %v (want classic's 14)", st.Radius)
	}
}

func TestComicStyleWrongFieldKind(t *testing.T) {
	dir := t.TempDir()
	styles := filepath.Join(dir, "styles")
	if err := os.MkdirAll(styles, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(styles, "bad.lua"),
		[]byte("return { radius = \"wide\" }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := comicStyleFor("bad", comicStyleDirs(dir, "lua")...); err == nil {
		t.Error("a string radius loaded")
	}
}

// A package that exists but is broken must report itself, not fall
// back to a builtin of the same name or claim the style is unknown.
func TestComicStyleBrokenPackageNamesTheFile(t *testing.T) {
	dir := t.TempDir()
	styles := filepath.Join(dir, "styles")
	if err := os.MkdirAll(styles, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"soft", "mia"} { // soft is also a builtin
		if err := os.WriteFile(filepath.Join(styles, name+".lua"),
			[]byte("return { radus = 0 }\n"), 0644); err != nil {
			t.Fatal(err)
		}
		_, err := comicStyleFor(name, comicStyleDirs(dir, "lua")...)
		if err == nil {
			t.Errorf("%s: typo'd field loaded (fell back to a builtin)", name)
			continue
		}
		if !strings.Contains(err.Error(), "radus") || !strings.Contains(err.Error(), name+".lua") {
			t.Errorf("%s: error does not name the field and file: %v", name, err)
		}
	}
}
