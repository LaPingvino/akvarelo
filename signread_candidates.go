package main

// Lexicon-backed gloss candidates for signread segments.
//
// Mechanical/deterministic only, no ML claims: a segment's measured
// features (duration, motion centroid, centroid travel, energy-peak
// count) are scored against dictionary phonology (ASL-LEX 2.0 import
// in signscore lexicon/asl.json: major/minor location, movement,
// repetition, sign type, frequency). The result narrows the gloss
// unknown to a ranked candidate list for the verifying LLM/human;
// it does NOT resolve the unknown, and candidates are unvalidated.
// Handshape is not measurable from motion energy, so it is not
// scored here -- that unknown stays with the verifier/pose layer.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

type srCandidate struct {
	Gloss     string  `json:"gloss"`
	Score     float64 `json:"score"`
	Why       string  `json:"why"`
	Validated bool    `json:"validated"` // always false: candidates, not recognition
}

type srFeatures struct {
	Duration     float64 `json:"duration"`
	CentroidX    float64 `json:"centroid_x"`
	CentroidY    float64 `json:"centroid_y"`
	Travel       float64 `json:"centroid_travel"` // summed per-frame centroid movement, frame units
	EnergyPeaks  int     `json:"energy_peaks"`    // local maxima in smoothed energy: repetition hint
	MeanEnergy   float64 `json:"mean_energy"`
	LocationBand string  `json:"location_band"` // head | body | neutral, from centroid y
	// Observed constraints, supplied by the verifying LLM/human or a
	// pose backend (never measured from motion energy): when set,
	// they dominate the score, because handshape/minor location are
	// the discriminating channels motion energy cannot see.
	ObservedHandshape string `json:"observed_handshape,omitempty"`
	ObservedMinor     string `json:"observed_minor_location,omitempty"`
	ObservedType      string `json:"observed_sign_type,omitempty"`
}

// srSegmentFeatures measures what motion energy can honestly say.
func srSegmentFeatures(frames [][]byte, w, h, a, b int, smoothed []float64, fps, cx, cy float64) srFeatures {
	f := srFeatures{Duration: float64(b-a+1) / fps, CentroidX: cx, CentroidY: cy}
	switch {
	case cy < 0.38:
		f.LocationBand = "head"
	case cy > 0.62:
		f.LocationBand = "body"
	default:
		f.LocationBand = "neutral"
	}
	// Centroid travel: per-frame motion centroid, summed step length.
	var px, py float64
	havePrev := false
	for i := a + 1; i <= b && i < len(frames); i++ {
		x, y := srFrameCentroid(frames[i-1], frames[i], w, h)
		if x < 0 {
			continue
		}
		if havePrev {
			f.Travel += math.Hypot(x-px, y-py)
		}
		px, py, havePrev = x, y, true
	}
	f.Travel = round4(f.Travel)
	// Energy peaks + mean over the segment.
	var sum float64
	n := 0
	for i := a; i <= b && i < len(smoothed); i++ {
		sum += smoothed[i]
		n++
		if i > a && i < b && i+1 < len(smoothed) &&
			smoothed[i] >= smoothed[i-1] && smoothed[i] > smoothed[i+1] {
			f.EnergyPeaks++
		}
	}
	if n > 0 {
		f.MeanEnergy = round4(sum / float64(n))
	}
	return f
}

func srFrameCentroid(prev, cur []byte, w, h int) (float64, float64) {
	n := w * h
	if len(prev) < n || len(cur) < n {
		return -1, -1
	}
	var sx, sy, tot float64
	for j := 0; j < n; j++ {
		d := math.Abs(float64(cur[j]) - float64(prev[j]))
		if d < 12 {
			continue
		}
		sx += d * float64(j%w)
		sy += d * float64(j/w)
		tot += d
	}
	if tot == 0 {
		return -1, -1
	}
	return sx / tot / float64(w), sy / tot / float64(h)
}

// --- dictionary phonology (signscore lexicon shape) ---

type srLexEntry struct {
	ASLLex *struct {
		Frequency float64           `json:"frequency"`
		Phonology map[string]string `json:"phonology"`
	} `json:"asl_lex"`
}

func srLoadCandidateLexicon(path string) (map[string]srLexEntry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("signread: --lexicon: %w", err)
	}
	var dict struct {
		Entries map[string]srLexEntry `json:"entries"`
	}
	if err := json.Unmarshal(b, &dict); err != nil {
		return nil, fmt.Errorf("signread: --lexicon %s: %w", path, err)
	}
	out := map[string]srLexEntry{}
	for gloss, e := range dict.Entries {
		if e.ASLLex != nil && len(e.ASLLex.Phonology) > 0 {
			out[gloss] = e
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("signread: --lexicon %s: no entries with asl_lex phonology", path)
	}
	return out, nil
}

// srScoreCandidates ranks dictionary entries against measured
// features. Weights are deliberately coarse and documented: location
// band 2, movement presence 1.5, repetition 1, frequency prior up
// to 1. Ties break by gloss, so output is deterministic.
func srScoreCandidates(f srFeatures, lex map[string]srLexEntry, k int) []srCandidate {
	moving := f.Travel > 0.25 || f.MeanEnergy > 0.004
	repeated := f.EnergyPeaks >= 3
	var out []srCandidate
	for gloss, e := range lex {
		phon := e.ASLLex.Phonology
		score := 0.0
		var why []string
		major := strings.ToLower(phon["major"])
		switch {
		case f.LocationBand == "head" && major == "head":
			score += 2
			why = append(why, "head location")
		case f.LocationBand == "body" && (major == "body" || major == "arm"):
			score += 2
			why = append(why, "body location")
		case f.LocationBand == "neutral" && (major == "neutral" || major == "hand"):
			score += 2
			why = append(why, "neutral/hand location")
		}
		move := phon["move"]
		if moving && move != "None" && move != "" {
			score += 1.5
			why = append(why, "path movement "+move)
		}
		if !moving && move == "None" {
			score += 1.5
			why = append(why, "no path movement")
		}
		if repeated && phon["repeat"] == "1" {
			score += 1
			why = append(why, "repeated movement")
		}
		if !repeated && phon["repeat"] == "0" {
			score += 0.5
			why = append(why, "not repeated")
		}
		if f.ObservedHandshape != "" && phon["hs"] == f.ObservedHandshape {
			score += 3
			why = append(why, "observed handshape "+f.ObservedHandshape)
		}
		if f.ObservedMinor != "" && phon["minor"] == f.ObservedMinor {
			score += 2
			why = append(why, "observed location "+f.ObservedMinor)
		}
		if f.ObservedType != "" && phon["type"] == f.ObservedType {
			score += 1.5
			why = append(why, "observed sign type "+f.ObservedType)
		}
		if e.ASLLex.Frequency > 0 {
			score += math.Min(1, math.Max(0, (e.ASLLex.Frequency-3)/4))
		}
		out = append(out, srCandidate{Gloss: gloss, Score: round3(score),
			Why: strings.Join(why, "; "), Validated: false})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Gloss < out[j].Gloss
	})
	if k > 0 && len(out) > k {
		out = out[:k]
	}
	return out
}
