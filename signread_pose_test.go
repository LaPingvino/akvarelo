package main

import (
	"strings"
	"testing"
)

func srTestLexEntry(hs, major string) srLexEntry {
	e := srLexEntry{}
	e.ASLLex = &struct {
		Frequency float64           `json:"frequency"`
		Phonology map[string]string `json:"phonology"`
	}{Phonology: map[string]string{
		"hs": hs, "major": major, "minor": "Neutral",
		"move": "Straight", "repeat": "0", "type": "OneHanded",
		"contact": "0",
	}}
	return e
}

// The pose handshape family must actually move the ranking: a
// segment measured as family "1" (index only) ranks a 1-handshape
// entry above an otherwise identical 5-handshape entry. Removing
// the family scoring makes this fail (tie broken by gloss).
func TestSignReadPoseFamilyScoring(t *testing.T) {
	lex := map[string]srLexEntry{
		"AAA-FIVE": srTestLexEntry("5", "Neutral"),
		"ZZZ-ONE":  srTestLexEntry("1", "Neutral"),
	}
	f := srFeatures{LocationBand: "neutral", Travel: 0.5,
		ObservedHandshapeFamily: "1", HandshapePattern: "FEFFF"}
	cands := srScoreCandidates(f, lex, 10)
	if len(cands) != 2 || cands[0].Gloss != "ZZZ-ONE" {
		t.Fatalf("family scoring: got %+v, want ZZZ-ONE first", cands)
	}
	if !strings.Contains(cands[0].Why, "pose handshape family 1") {
		t.Errorf("why should name the family evidence: %q", cands[0].Why)
	}
	// Exact verifier-observed handshape still outranks family.
	f.ObservedHandshape = "5"
	cands = srScoreCandidates(f, lex, 10)
	if cands[0].Gloss != "AAA-FIVE" {
		t.Fatalf("exact observed should win: got %+v", cands)
	}
}

// Render-lexicon entries: family matches pose shape names, and the
// measured wrist beats the motion centroid for location.
func TestSignReadPoseShapeScoring(t *testing.T) {
	mk := func(shape string, x, y float64) srLexEntry {
		e := srLexEntry{Duration: 0.8}
		e.Poses = []struct {
			LeftHand   [2]float64 `json:"left_hand"`
			RightHand  [2]float64 `json:"right_hand"`
			LeftShape  string     `json:"left_shape"`
			RightShape string     `json:"right_shape"`
		}{{LeftHand: [2]float64{235, 455}, RightHand: [2]float64{x, y},
			LeftShape: "open", RightShape: shape}}
		e.poseFeat = srDerivePoseFeatures(e)
		return e
	}
	lex := map[string]srLexEntry{
		"AAA-OPEN":  mk("open", 405, 455),
		"ZZZ-POINT": mk("point", 405, 455),
	}
	f := srFeatures{CentroidX: 0.5, CentroidY: 0.6, Travel: 0.5,
		ObservedHandshapeFamily: "1"}
	cands := srScoreCandidates(f, lex, 10)
	if len(cands) != 2 || cands[0].Gloss != "ZZZ-POINT" {
		t.Fatalf("pose shape family: got %+v, want ZZZ-POINT first", cands)
	}
}

// No landmarks -> features untouched (motion-only fallback);
// verifier-supplied minor location wins over the pose guess.
func TestSignReadApplyPoseFallback(t *testing.T) {
	f := srFeatures{LocationBand: "head"}
	srApplyPose(&f, srPoseSegment{HandDetectionRate: 0, PoseDetectionRate: 0.9})
	if f.ObservedHandshapeFamily != "" || f.ObservedMajor != "" {
		t.Errorf("no-hand segment must not assert pose features: %+v", f)
	}
	if f.PoseRate != 0.9 {
		t.Errorf("detection rates should still record: %+v", f)
	}
	two := true
	conf := 0.4
	f2 := srFeatures{ObservedMinor: "Chin"}
	srApplyPose(&f2, srPoseSegment{
		HandDetectionRate: 0.8, DominantHand: "Right",
		Observed: &srPoseObserved{
			HandshapeFamily: "v", HandshapePattern: "FEEFF",
			MajorLocation: "Head", MinorLocation: "Forehead",
			MinorDistanceSW: &conf, TwoHanded: &two,
			MovementDirection: "down", Confidence: 0.7,
			WristMedian: [2]float64{0.5, 0.35},
		}})
	if f2.ObservedMinor != "Chin" {
		t.Errorf("verifier minor must win over pose: %q", f2.ObservedMinor)
	}
	if f2.ObservedMajor != "Head" || f2.ObservedHandshapeFamily != "v" ||
		f2.ObservedTwoHanded == nil || !*f2.ObservedTwoHanded {
		t.Errorf("pose features not applied: %+v", f2)
	}
	// Minor anchor too far away -> not asserted.
	far := 1.4
	f3 := srFeatures{}
	srApplyPose(&f3, srPoseSegment{Observed: &srPoseObserved{
		MinorLocation: "Mouth", MinorDistanceSW: &far}})
	if f3.ObservedMinor != "" {
		t.Errorf("far minor anchor must not assert: %q", f3.ObservedMinor)
	}
}

// Unknowns resolve only at the measured level and only with
// confidence; gloss/form/non-manuals never resolve from pose.
func TestSignReadPoseUnknowns(t *testing.T) {
	unknowns := srSegmentUnknowns(1.0)
	ps := srPoseSegment{HandDetectionRate: 0.8, Observed: &srPoseObserved{
		HandshapeFamily: "b", HandshapePattern: "BEEEE",
		HandshapeConfidence: 0.7, MovementDirection: "image_right",
		MovementMagnitude: 0.14, MajorLocation: "Head", MinorLocation: "CheekNose"}}
	out := srPoseUnknowns(unknowns, ps)
	byField := map[string]srUnknown{}
	for _, u := range out {
		byField[u.Field] = u
	}
	if !byField["handshape"].Resolved ||
		!strings.Contains(byField["handshape"].Detail, "family-level only") {
		t.Errorf("handshape should resolve at family level: %+v", byField["handshape"])
	}
	if !byField["movement_type"].Resolved {
		t.Errorf("movement should resolve: %+v", byField["movement_type"])
	}
	for _, field := range []string{"gloss", "form", "non_manuals", "signer", "locus"} {
		if byField[field].Resolved {
			t.Errorf("%s must stay unresolved from pose alone", field)
		}
	}
	// Low confidence: hint only, stays open.
	low := srPoseUnknowns(srSegmentUnknowns(1.0), srPoseSegment{
		HandDetectionRate: 0.3, Observed: &srPoseObserved{
			HandshapeFamily: "c", HandshapePattern: "FBBBB",
			HandshapeConfidence: 0.2}})
	for _, u := range low {
		if u.Field == "handshape" && u.Resolved {
			t.Errorf("low-confidence family must not resolve handshape")
		}
	}
	// No hand detected: stays open, says so.
	none := srPoseUnknowns(srSegmentUnknowns(1.0),
		srPoseSegment{HandDetectionRate: 0})
	for _, u := range none {
		if u.Field == "handshape" &&
			(u.Resolved || !strings.Contains(u.Detail, "detected no hand")) {
			t.Errorf("no-hand handshape unknown wrong: %+v", u)
		}
	}
}

func TestSignReadPoseToolLookup(t *testing.T) {
	if _, err := srFindPoseTool("/nonexistent/signread-pose.py"); err == nil {
		t.Error("explicit missing pose tool must error")
	}
	if got := srFindPosePython("/opt/venv/bin/python"); got != "/opt/venv/bin/python" {
		t.Errorf("explicit pose python: got %q", got)
	}
}
