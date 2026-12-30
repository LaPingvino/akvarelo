package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// srSynthFrames builds w×h grayscale frames: a bright square that
// moves during the given frame ranges and is static elsewhere.
func srSynthFrames(n, w, h int, moving map[int]bool) [][]byte {
	frames := make([][]byte, n)
	for i := 0; i < n; i++ {
		f := make([]byte, w*h)
		// Square position: drifts while "moving", frozen otherwise.
		pos := 2
		for k := 0; k <= i; k++ {
			if moving[k] {
				pos++
			}
		}
		if pos > w-8 {
			pos = w - 8
		}
		for y := 4; y < 10; y++ {
			for x := pos; x < pos+6; x++ {
				f[y*w+x] = 230
			}
		}
		frames[i] = f
	}
	return frames
}

func TestSignReadSegmentsSynthetic(t *testing.T) {
	w, h, fps := 64, 36, 10.0
	moving := map[int]bool{}
	for i := 20; i < 40; i++ { // burst 1: 2.0–3.9s
		moving[i] = true
	}
	for i := 60; i < 70; i++ { // burst 2: 6.0–6.9s
		moving[i] = true
	}
	frames := srSynthFrames(100, w, h, moving)
	energy := srMotionEnergy(frames)
	if energy[0] != 0 {
		t.Fatalf("energy[0] = %v, want 0", energy[0])
	}
	if energy[25] <= 0 {
		t.Fatalf("energy during movement = %v, want > 0", energy[25])
	}
	if energy[50] != 0 {
		t.Fatalf("energy while static = %v, want 0", energy[50])
	}
	smoothed := srSmooth(energy, 3)
	thr := srAutoThreshold(smoothed)
	spans := srSegmentEnergy(smoothed, fps, thr, 0.8, 0.4)
	if len(spans) != 2 {
		t.Fatalf("got %d segments, want 2: %+v", len(spans), spans)
	}
	// Segment times should roughly cover the two movement bursts.
	s0 := float64(spans[0].A) / fps
	e0 := float64(spans[0].B) / fps
	if s0 < 1.5 || s0 > 2.3 || e0 < 3.4 || e0 > 4.4 {
		t.Errorf("segment 1 = %.1f–%.1fs, want ≈2.0–3.9s", s0, e0)
	}
	s1 := float64(spans[1].A) / fps
	if s1 < 5.5 || s1 > 6.3 {
		t.Errorf("segment 2 starts %.1fs, want ≈6.0s", s1)
	}
}

func TestSignReadMergeGap(t *testing.T) {
	// Two bursts 0.5s apart must merge with mergeGap 0.8 and stay
	// split with mergeGap 0.2: a held sign's still phase must not
	// split it from its movement.
	energy := make([]float64, 100)
	for i := 10; i < 20; i++ {
		energy[i] = 0.05
	}
	for i := 25; i < 35; i++ {
		energy[i] = 0.05
	}
	if got := srSegmentEnergy(energy, 10, 0.01, 0.8, 0.1); len(got) != 1 {
		t.Errorf("mergeGap 0.8: got %d segments, want 1", len(got))
	}
	if got := srSegmentEnergy(energy, 10, 0.01, 0.2, 0.1); len(got) != 2 {
		t.Errorf("mergeGap 0.2: got %d segments, want 2", len(got))
	}
	// A 0.2s blip is dropped by minDur 0.4.
	blip := make([]float64, 100)
	for i := 50; i < 52; i++ {
		blip[i] = 0.05
	}
	if got := srSegmentEnergy(blip, 10, 0.01, 0.8, 0.4); len(got) != 0 {
		t.Errorf("minDur: got %d segments, want 0", len(got))
	}
}

func TestSignReadSharpnessAndStillPick(t *testing.T) {
	w, h := 32, 24
	blurred := make([]byte, w*h)
	for i := range blurred {
		blurred[i] = 128
	}
	sharpF := make([]byte, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if (x+y)%2 == 0 {
				sharpF[y*w+x] = 255
			}
		}
	}
	if srSharpness(sharpF, w, h) <= srSharpness(blurred, w, h) {
		t.Fatal("checkerboard should be sharper than a flat frame")
	}
	scores := []float64{1, 1, 9, 1, 1}
	if got := srPickStill(scores, 0, 4); got != 2 {
		t.Errorf("pickStill = %d, want 2 (sharpest)", got)
	}
	// Tie: prefer the frame closest to centre.
	ties := []float64{5, 5, 5, 5, 5, 5, 5}
	if got := srPickStill(ties, 0, 6); got != 3 {
		t.Errorf("pickStill tie = %d, want 3 (centre)", got)
	}
}

func TestSignReadCentroid(t *testing.T) {
	w, h := 40, 20
	mk := func(cx int) []byte {
		f := make([]byte, w*h)
		for y := 8; y < 12; y++ {
			for x := cx; x < cx+4; x++ {
				f[y*w+x] = 200
			}
		}
		return f
	}
	frames := [][]byte{mk(4), mk(8), mk(12)} // square moves right
	cx, _ := srCentroid(frames, w, h, 0, 2)
	if cx < 0.15 || cx > 0.45 {
		t.Errorf("centroid x = %.2f, want ≈0.25 (left-of-centre motion)", cx)
	}
	// No motion → centre fallback.
	still := [][]byte{mk(4), mk(4)}
	cx, cy := srCentroid(still, w, h, 0, 1)
	if math.Abs(cx-0.5) > 1e-9 || math.Abs(cy-0.5) > 1e-9 {
		t.Errorf("static centroid = (%.2f, %.2f), want (0.5, 0.5)", cx, cy)
	}
}

func TestSignReadValleySplit(t *testing.T) {
	// Two bursts joined by a deep valley (dip to 20% of the peaks)
	// must split; the same bursts joined by a shallow valley (80%)
	// must not.
	mk := func(valley float64) []float64 {
		e := make([]float64, 100)
		for i := 10; i < 40; i++ {
			e[i] = 0.10
		}
		for i := 60; i < 90; i++ {
			e[i] = 0.10
		}
		for i := 40; i < 60; i++ {
			e[i] = valley
		}
		e[50] = valley // local minimum at the valley floor
		return e
	}
	span := []srSpan{{A: 10, B: 89}}
	deep := srSplitValleys(mk(0.02), 10, span, 0.55, 0.6)
	if len(deep) != 2 {
		t.Errorf("deep valley: got %d segments, want 2: %+v", len(deep), deep)
	}
	shallow := srSplitValleys(mk(0.08), 10, span, 0.55, 0.6)
	if len(shallow) != 1 {
		t.Errorf("shallow valley: got %d segments, want 1: %+v", len(shallow), shallow)
	}
}

func TestSignReadUnknownsHandoff(t *testing.T) {
	// A fresh segment carries the full standard unknown set, each
	// addressed to a stage; nothing is pre-resolved.
	u := srSegmentUnknowns(1.2)
	if len(u) != 7 {
		t.Fatalf("standard unknowns = %d, want 7", len(u))
	}
	stages := map[string]int{}
	for _, x := range u {
		if x.Resolved {
			t.Errorf("fresh unknown %s/%s must be unresolved", x.Field, x.Stage)
		}
		if x.Stage != "llm_verification" && x.Stage != "signer_validation" {
			t.Errorf("unknown %s addressed to unknown stage %q", x.Field, x.Stage)
		}
		stages[x.Stage]++
	}
	if stages["signer_validation"] != 1 || stages["llm_verification"] != 6 {
		t.Errorf("stage split = %v, want 6 llm + 1 signer", stages)
	}
	// Short segments earn the extra segmentation unknown.
	if got := srSegmentUnknowns(0.5); len(got) != 8 {
		t.Errorf("short segment unknowns = %d, want 8", len(got))
	}
	// Summary counts only unresolved unknowns, by field and stage.
	segs := []srSegment{
		{Unknowns: srSegmentUnknowns(1.2)},
		{Unknowns: srSegmentUnknowns(0.5)},
	}
	segs[0].Unknowns[0].Resolved = true // an LLM settled one gloss
	sum := srSummariseUnknowns(segs)
	if sum.Total != 7+8-1 {
		t.Errorf("summary total = %d, want %d", sum.Total, 7+8-1)
	}
	if sum.ByField["gloss"] != 1 { // two segments, one resolved
		t.Errorf("by_field[gloss] = %d, want 1", sum.ByField["gloss"])
	}
	if sum.ByStage["signer_validation"] != 2 {
		t.Errorf("by_stage[signer_validation] = %d, want 2", sum.ByStage["signer_validation"])
	}
}

func TestSignReadManifestScaffold(t *testing.T) {
	m := srManifest{
		Tool:   "akvarelo signread",
		Source: "clip.webm",
		Segments: []srSegment{{
			Index: 1, Start: 1, End: 2, Still: "still-001.jpg", Crop: "crop-001.jpg",
			Draft: srDraft{Status: "unverified"},
		}},
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{`"gloss":""`, `"handshape":""`, `"loci":""`, `"status":"unverified"`} {
		if !strings.Contains(s, want) {
			t.Errorf("manifest missing scaffold field %s in %s", want, s)
		}
	}
}

func TestSignReadCandidates(t *testing.T) {
	mk := func(freq float64, phon map[string]string) srLexEntry {
		var e srLexEntry
		e.ASLLex = &struct {
			Frequency float64           `json:"frequency"`
			Phonology map[string]string `json:"phonology"`
		}{Frequency: freq, Phonology: phon}
		return e
	}
	lex := map[string]srLexEntry{
		"HELLO": mk(6.5, map[string]string{"major": "Head", "move": "Straight", "repeat": "0"}),
		"BOOK":  mk(6.7, map[string]string{"major": "Hand", "move": "Straight", "repeat": "0"}),
		"YES":   mk(6.9, map[string]string{"major": "Neutral", "move": "Straight", "repeat": "1"}),
	}
	head := srFeatures{LocationBand: "head", Travel: 0.6, MeanEnergy: 0.01, EnergyPeaks: 1}
	got := srScoreCandidates(head, lex, 10)
	if len(got) != 3 || got[0].Gloss != "HELLO" {
		t.Fatalf("head/moving segment candidates = %+v, want HELLO first", got)
	}
	for _, c := range got {
		if c.Validated {
			t.Errorf("candidate %s marked validated; candidates are never recognition", c.Gloss)
		}
	}
	// Deterministic: same input, same order.
	again := srScoreCandidates(head, lex, 10)
	if again[0] != got[0] || again[2] != got[2] {
		t.Errorf("candidate scoring not deterministic: %+v vs %+v", got, again)
	}
}

func TestSignReadCandidatesObserved(t *testing.T) {
	// Verifier-supplied observed features (handshape + minor
	// location) are the discriminating channels: with them, the
	// matching entry must win over a higher-frequency neighbour.
	mk := func(freq float64, phon map[string]string) srLexEntry {
		var e srLexEntry
		e.ASLLex = &struct {
			Frequency float64           `json:"frequency"`
			Phonology map[string]string `json:"phonology"`
		}{Frequency: freq, Phonology: phon}
		return e
	}
	lex := map[string]srLexEntry{
		"HELLO": mk(6.5, map[string]string{"hs": "closed_b", "major": "Head", "minor": "Forehead", "move": "Straight", "repeat": "0"}),
		"HOME":  mk(6.9, map[string]string{"hs": "flat_o", "major": "Head", "minor": "CheekNose", "move": "Curved", "repeat": "0"}),
	}
	f := srFeatures{LocationBand: "head", Travel: 0.6, MeanEnergy: 0.01, EnergyPeaks: 1,
		ObservedHandshape: "closed_b", ObservedMinor: "Forehead"}
	got := srScoreCandidates(f, lex, 10)
	if got[0].Gloss != "HELLO" {
		t.Fatalf("observed-feature candidates = %+v, want HELLO first", got)
	}
}

func TestSignReadCandidatesObservedPoseLayer(t *testing.T) {
	// 3D-LEX calibration: pose-layer observed major location,
	// two-handedness and contact must lift the matching entry
	// over a same-band neighbour (recall@10 14 -> 41 of 982).
	mk := func(freq float64, phon map[string]string) srLexEntry {
		var e srLexEntry
		e.ASLLex = &struct {
			Frequency float64           `json:"frequency"`
			Phonology map[string]string `json:"phonology"`
		}{Frequency: freq, Phonology: phon}
		return e
	}
	lex := map[string]srLexEntry{
		"BOOK": mk(5.0, map[string]string{"major": "Neutral", "move": "Curved", "repeat": "1", "type": "SymmetricalOrAlternating", "contact": "1"}),
		"IDEA": mk(6.9, map[string]string{"major": "Head", "move": "Curved", "repeat": "1", "type": "SymmetricalOrAlternating", "contact": "1"}),
	}
	two, contact := true, true
	f := srFeatures{LocationBand: "head", Travel: 0.6, MeanEnergy: 0.01, EnergyPeaks: 3,
		ObservedMajor: "Neutral", ObservedTwoHanded: &two, ObservedContact: &contact}
	got := srScoreCandidates(f, lex, 10)
	if got[0].Gloss != "BOOK" {
		t.Fatalf("pose-layer observed candidates = %+v, want BOOK first", got)
	}
}

func TestSignReadPoseCandidates(t *testing.T) {
	// Render-lexicon entries: candidate features derive from poses.
	// A head-location moving sign must outrank a neutral hold for a
	// head-band moving segment, and candidates stay unvalidated.
	lexJSON := []byte(`{"entries":{
		"HEADMOVE":{"duration":0.9,"poses":[
			{"left_hand":[235,455],"right_hand":[430,220]},
			{"left_hand":[235,455],"right_hand":[430,300]}]},
		"NEUTRALHOLD":{"duration":0.8,"poses":[
			{"left_hand":[235,455],"right_hand":[425,400]},
			{"left_hand":[235,455],"right_hand":[425,395]}]}
	}}`)
	var dict struct {
		Entries map[string]srLexEntry `json:"entries"`
	}
	if err := json.Unmarshal(lexJSON, &dict); err != nil {
		t.Fatal(err)
	}
	lex := map[string]srLexEntry{}
	for gloss, e := range dict.Entries {
		e.poseFeat = srDerivePoseFeatures(e)
		if e.poseFeat == nil {
			t.Fatalf("%s: no pose features derived", gloss)
		}
		lex[gloss] = e
	}
	// Motion centroid compressed toward centre from hand at
	// (430,260)/640=(0.67,0.41): expect ~(0.58,0.46).
	f := srFeatures{Duration: 0.9, CentroidX: 0.58, CentroidY: 0.46,
		Travel: 0.4, MeanEnergy: 0.008, EnergyPeaks: 1, LocationBand: "neutral"}
	got := srScoreCandidates(f, lex, 10)
	if len(got) != 2 || got[0].Gloss != "HEADMOVE" {
		t.Fatalf("pose candidates = %+v, want HEADMOVE first", got)
	}
	for _, c := range got {
		if c.Validated {
			t.Errorf("candidate %s marked validated", c.Gloss)
		}
	}
}

func TestSignReadFallbackSpan(t *testing.T) {
	// Small-motion/hold sign: energy never crosses the auto floor,
	// threshold segmentation finds nothing, fallback must keep one
	// span instead of dropping the sign entirely.
	energy := []float64{0, 0.0004, 0.001, 0.0012, 0.0009, 0.0003, 0}
	sp, ok := srFallbackSpan(energy)
	if !ok || sp.A != 1 || sp.B != 5 {
		t.Fatalf("fallback span = %+v ok=%v, want {1 5} true", sp, ok)
	}
	if _, ok := srFallbackSpan([]float64{0, 0, 0}); ok {
		t.Fatal("static video must not invent a segment")
	}
}

func TestSignReadPoseCandidatesObservedLetterLocation(t *testing.T) {
	// Signuno: letter @ location IS the sign identity, and motion
	// energy cannot see the letter -- same-location roots tie
	// exactly. Verifier-observed letter/location must break the tie
	// toward the matching entry (oracle bound for the round-trip).
	lexJSON := []byte(`{"entries":{
		"MI":{"duration":0.8,"handshape_letter":"g","location":"@45","poses":[
			{"left_hand":[235,455],"right_hand":[398,412]},
			{"left_hand":[235,455],"right_hand":[380,390]}]},
		"NI":{"duration":0.8,"handshape_letter":"S","location":"@45","poses":[
			{"left_hand":[235,455],"right_hand":[398,412]},
			{"left_hand":[235,455],"right_hand":[380,390]}]}
	}}`)
	var dict struct {
		Entries map[string]srLexEntry `json:"entries"`
	}
	if err := json.Unmarshal(lexJSON, &dict); err != nil {
		t.Fatal(err)
	}
	for g, e := range dict.Entries {
		e.poseFeat = srDerivePoseFeatures(e)
		dict.Entries[g] = e
	}
	f := srFeatures{LocationBand: "neutral", Travel: 0.4, MeanEnergy: 0.01,
		ObservedHandshape: "g", ObservedMinor: "@45"}
	got := srScoreCandidates(f, dict.Entries, 10)
	if len(got) != 2 || got[0].Gloss != "MI" {
		t.Fatalf("observed letter/location candidates = %+v, want MI first", got)
	}
	// Without observed features the tie is exact (deterministic
	// alphabetical order) -- the ambiguity is real, not hidden.
	f.ObservedHandshape, f.ObservedMinor = "", ""
	got = srScoreCandidates(f, dict.Entries, 10)
	if got[0].Score != got[1].Score {
		t.Fatalf("same-location roots should tie without observed letter: %+v", got)
	}
}
