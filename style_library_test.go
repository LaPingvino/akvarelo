package main

import "testing"

// The public style library: every film look has a matching comic
// style package of the same name, and every package loads.
func TestStyleLibraryEveryLookHasPackage(t *testing.T) {
	for _, lk := range builtInLooks() {
		st, err := comicStyleFor(lk.Name, testStyleDirs(t)...)
		if err != nil {
			t.Errorf("look %q has no comic style package: %v", lk.Name, err)
			continue
		}
		if st.Fill == "" || st.Text == "" || st.Accent == "" {
			t.Errorf("style %q incomplete: %+v", lk.Name, st)
		}
	}
}

func TestPopLookIsClean(t *testing.T) {
	lk, ok := findLook("pop")
	if !ok {
		t.Fatal("pop look missing")
	}
	if lk.Wobble == nil || *lk.Wobble != 0 {
		t.Errorf("pop wobble = %v, want 0 (no wiggly thing)", lk.Wobble)
	}
	if lk.RenderFPS != 24 {
		t.Errorf("pop fps = %d, want 24", lk.RenderFPS)
	}
	st, err := comicStyleFor("pop", testStyleDirs(t)...)
	if err != nil {
		t.Fatal(err)
	}
	if st.Accent != "#ff2e88" || st.Radius != 36 {
		t.Errorf("pop package = %+v", st)
	}
}
