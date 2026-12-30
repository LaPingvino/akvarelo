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
	// Token is the written token that would encode this candidate:
	// the gloss itself for a native candidate, GLOSS^fb:<donor> for
	// a borrowed whole-sign fallback (the explicit opt-in).
	Token string `json:"token,omitempty"`
	// Borrowed whole-sign fallback candidates (concept-keyed, from
	// signscore data/concepts.json): Fallback marks them, Concept
	// is the shared concept id, DonorLanguage the donor engine
	// code. Gloss stays the TARGET gap gloss (VANDAAG), never the
	// donor gloss -- the candidate is "the signer may have borrowed
	// the donor form for this concept", not a native sign.
	Fallback      bool   `json:"fallback,omitempty"`
	Concept       string `json:"concept,omitempty"`
	DonorLanguage string `json:"donor_language,omitempty"`
}

// srFallbackNativeThreshold is the native-strength bar for borrowed
// candidates: fallback candidates are appended (below every native
// candidate) when the best native score is below this, when there
// is no native lexicon, or when the best borrowed form explains the
// segment at least as well as the best native entry. The last rule
// matters: feature-level measurement over the documented NGT set
// showed some native entry always scores above 3.0 (pose scoring
// tops out near 6), so a threshold alone would never surface an
// actually-borrowed sign -- the donor form matching better than
// every native entry is exactly the borrowed-sign signal. Borrowed
// candidates never displace native top-k, whatever their score, so
// native recall is unchanged by construction.
const srFallbackNativeThreshold = 3.0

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
	// Pose-layer observed features (3D-LEX calibration,
	// tools/calibrate-3dlex.py): measured major-location anchor
	// band (Head|Body|Hand|Neutral), two-handedness and contact.
	// Adding these to motion-only features doubled recall@10
	// (14 -> 41 of 982) on 3D-LEX ASL ground truth; handshape
	// oracle bound was 401, so handshape stays the bottleneck.
	ObservedMajor     string `json:"observed_major_location,omitempty"`
	ObservedTwoHanded *bool  `json:"observed_two_handed,omitempty"`
	ObservedContact   *bool  `json:"observed_contact,omitempty"`
	// Pose-layer handshape family (tools/signread-pose.py):
	// selected-finger pattern classified to a coarse family
	// (5|b|v|1|l|y|horns|w|f|o|c|fist|i), matched against the
	// SET of lexicon handshapes in that family -- landmarks do
	// not separate a/s/t or v/h/r, so exact ObservedHandshape
	// (verifier/oracle) still scores higher.
	ObservedHandshapeFamily string  `json:"observed_handshape_family,omitempty"`
	HandshapePattern        string  `json:"handshape_pattern,omitempty"`  // thumb..pinky E/B/F
	ObservedDirection       string  `json:"observed_direction,omitempty"` // image coords
	ObservedRepeated        *bool   `json:"observed_repeated,omitempty"`
	WristX                  float64 `json:"wrist_x,omitempty"` // dominant wrist median, frame units
	WristY                  float64 `json:"wrist_y,omitempty"`
	PoseConfidence          float64 `json:"pose_confidence,omitempty"`
	PoseHandRate            float64 `json:"pose_hand_detection_rate,omitempty"`
	PoseRate                float64 `json:"pose_detection_rate,omitempty"`
	DominantHand            string  `json:"dominant_hand,omitempty"`
}

// srHandshapeFamilies maps a pose-measured family to the ASL-LEX
// phonology hs values it covers. Coarse by design: the family is
// what selected-finger extension can honestly say.
var srHandshapeFamilies = map[string][]string{
	"5":     {"5", "curved_5", "flatspread_5", "stacked_5"},
	"b":     {"open_b", "flat_b", "closed_b"},
	"v":     {"v", "h", "r", "k", "bent_v", "curved_v", "flat_v", "flat_h", "open_h", "curved_h"},
	"1":     {"1", "g", "bent_1", "curved_1", "flat_1"},
	"l":     {"l", "curved_l", "bent_l"},
	"y":     {"y"},
	"i":     {"i"},
	"horns": {"horns", "ily", "flat_horns", "flat_ily"},
	"w":     {"w", "3", "4", "flat_4", "curved_4", "7"},
	"f":     {"f", "open_f", "8", "open_8", "d"},
	"o":     {"o", "baby_o", "flat_o"},
	"c":     {"c", "curved_l"},
	"fist":  {"a", "s", "t", "e", "closed_e", "open_e", "spread_open_e", "flat_m", "flat_n"},
}

// srPoseShapeFamilies maps a family to render-lexicon pose shape
// names (right_shape/left_shape vocabulary).
var srPoseShapeFamilies = map[string][]string{
	"5": {"open"}, "b": {"flat", "open"}, "v": {"v"},
	"1": {"point"}, "l": {"point", "thumb"}, "y": {"thumb"},
	"i": {"point"}, "horns": {"v"}, "w": {"open", "v"},
	"f": {"pinch"}, "o": {"pinch", "curved"}, "c": {"curved", "claw"},
	"fist": {"fist"},
}

func srFamilyContains(table map[string][]string, family, value string) bool {
	for _, v := range table[family] {
		if v == value {
			return true
		}
	}
	return false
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
	// Render-lexicon shape (akvarelo examples/sign-lexicon-*.json):
	// schematic pose keyframes. When present, candidate features are
	// derived from the poses themselves (hand centroid, travel,
	// repetition, handedness) -- this is what lets signread rank
	// glosses for languages whose dictionary is prose descriptions
	// (luka pona, NGT) via their generated render lexicon.
	Duration float64 `json:"duration"`
	// Generative-system code (Signuno): observed handshape letter /
	// location from the verifier match these exactly -- for Signuno
	// they ARE the sign identity (letter @ location + movement),
	// the channel motion energy cannot see.
	HandshapeLetter string `json:"handshape_letter,omitempty"`
	Location        string `json:"location,omitempty"`
	// Whole-sign fallback marking (render lexica): such an entry is
	// a borrowed donor form, not a native candidate -- the native
	// scorer skips it and the concept path re-adds it, marked and
	// below native candidates.
	Fallback        bool   `json:"fallback,omitempty"`
	FallbackDonor   string `json:"fallback_donor,omitempty"`
	FallbackConcept string `json:"fallback_concept,omitempty"`
	FallbackGloss   string `json:"fallback_gloss,omitempty"`
	Poses           []struct {
		LeftHand   [2]float64 `json:"left_hand"`
		RightHand  [2]float64 `json:"right_hand"`
		LeftShape  string     `json:"left_shape"`
		RightShape string     `json:"right_shape"`
	} `json:"poses"`
	poseFeat *srPoseFeatures
}

// srPoseFeatures are candidate-matching features derived from a
// render entry's pose keyframes, in normalised frame units
// (signing space is 640x640).
type srPoseFeatures struct {
	CentroidX, CentroidY float64 // mean active-hand position
	Travel               float64 // summed keyframe hand movement
	Repeated             bool    // path reverses / many keyframes
	TwoHanded            bool
	Duration             float64
	Shape                string // dominant (right, else left) pose shape name
}

func srDerivePoseFeatures(e srLexEntry) *srPoseFeatures {
	if len(e.Poses) == 0 {
		return nil
	}
	f := &srPoseFeatures{Duration: e.Duration}
	for _, p := range e.Poses {
		if p.RightShape != "" && p.RightShape != "open" {
			f.Shape = p.RightShape
			break
		}
		if f.Shape == "" {
			f.Shape = p.RightShape
		}
	}
	var sx, sy float64
	n := 0
	restL := [2]float64{235, 455}
	for i, p := range e.Poses {
		sx += p.RightHand[0]
		sy += p.RightHand[1]
		n++
		if p.LeftHand != restL {
			f.TwoHanded = true
			sx += p.LeftHand[0]
			sy += p.LeftHand[1]
			n++
		}
		if i > 0 {
			prev := e.Poses[i-1]
			f.Travel += math.Hypot(p.RightHand[0]-prev.RightHand[0],
				p.RightHand[1]-prev.RightHand[1]) / 640
			if p.LeftHand != restL && prev.LeftHand != restL {
				f.Travel += math.Hypot(p.LeftHand[0]-prev.LeftHand[0],
					p.LeftHand[1]-prev.LeftHand[1]) / 640
			}
		}
	}
	f.CentroidX = sx / float64(n) / 640
	f.CentroidY = sy / float64(n) / 640
	// Repetition hint: 3+ keyframes whose path returns near its
	// start, or 4+ keyframes (circle/alternating derivations).
	if len(e.Poses) >= 4 {
		f.Repeated = true
	} else if len(e.Poses) == 3 {
		a, c := e.Poses[0].RightHand, e.Poses[2].RightHand
		if math.Hypot(c[0]-a[0], c[1]-a[1]) < 40 && f.Travel > 0.08 {
			f.Repeated = true
		}
	}
	return f
}

func srLoadCandidateLexicon(path string) (map[string]srLexEntry, error) {
	_, out, err := srLoadCandidateLexiconFile(path)
	return out, err
}

// srLoadCandidateLexiconFile also returns the lexicon's declared
// language (canonical engine code, "" if undeclared) -- the donor
// lexicon for fallback candidates must name its language, so a
// donor form is never attributed to the wrong language.
func srLoadCandidateLexiconFile(path string) (string, map[string]srLexEntry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", nil, fmt.Errorf("signread: --lexicon: %w", err)
	}
	var dict struct {
		Language string                `json:"language"`
		Entries  map[string]srLexEntry `json:"entries"`
	}
	if err := json.Unmarshal(b, &dict); err != nil {
		return "", nil, fmt.Errorf("signread: --lexicon %s: %w", path, err)
	}
	out := map[string]srLexEntry{}
	for gloss, e := range dict.Entries {
		e.poseFeat = srDerivePoseFeatures(e)
		if (e.ASLLex != nil && len(e.ASLLex.Phonology) > 0) || e.poseFeat != nil {
			out[gloss] = e
		}
	}
	if len(out) == 0 {
		return "", nil, fmt.Errorf("signread: --lexicon %s: no entries with asl_lex phonology or render poses", path)
	}
	return canonicalSignLanguage(dict.Language), out, nil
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
		if e.Fallback && e.FallbackDonor != "" {
			continue // borrowed form, not a native candidate
		}
		if e.ASLLex == nil && e.poseFeat != nil {
			out = append(out, srScorePoseCandidate(gloss, f, e, moving, repeated))
			continue
		}
		phon := e.ASLLex.Phonology
		score := 0.0
		var why []string
		major := strings.ToLower(phon["major"])
		// Pose-layer observed major location overrides the
		// motion-centroid band (measured anchor beats centroid).
		if f.ObservedMajor != "" {
			major = ""
		}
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
		if f.ObservedHandshape == "" && f.ObservedHandshapeFamily != "" &&
			srFamilyContains(srHandshapeFamilies, f.ObservedHandshapeFamily, phon["hs"]) {
			score += 2.5
			why = append(why, "pose handshape family "+f.ObservedHandshapeFamily+" covers "+phon["hs"])
		}
		if f.ObservedRepeated != nil && (phon["repeat"] == "0" || phon["repeat"] == "1") &&
			(phon["repeat"] == "1") == *f.ObservedRepeated {
			score += 0.75
			why = append(why, "pose-observed repetition")
		}
		if f.ObservedMinor != "" && phon["minor"] == f.ObservedMinor {
			score += 2
			why = append(why, "observed location "+f.ObservedMinor)
		}
		if f.ObservedType != "" && phon["type"] == f.ObservedType {
			score += 1.5
			why = append(why, "observed sign type "+f.ObservedType)
		}
		if f.ObservedMajor != "" && (phon["major"] == f.ObservedMajor ||
			(f.ObservedMajor == "Neutral" && phon["major"] == "Arm")) {
			score += 2
			why = append(why, "observed major location "+f.ObservedMajor)
		}
		if f.ObservedTwoHanded != nil &&
			(phon["type"] != "OneHanded") == *f.ObservedTwoHanded {
			score += 1.5
			why = append(why, "observed handedness")
		}
		if f.ObservedContact != nil && (phon["contact"] == "0" || phon["contact"] == "1") &&
			(phon["contact"] == "1") == *f.ObservedContact {
			score += 1
			why = append(why, "observed contact")
		}
		if e.ASLLex.Frequency > 0 {
			score += math.Min(1, math.Max(0, (e.ASLLex.Frequency-3)/4))
		}
		out = append(out, srCandidate{Gloss: gloss, Score: round3(score),
			Why: strings.Join(why, "; "), Validated: false, Token: gloss})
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

// srScorePoseCandidate scores a render-lexicon entry's derived pose
// features against measured segment features. Weights: centroid
// proximity up to 3 (the discriminating channel motion energy does
// carry), travel match up to 1.5, repetition 1, duration match up
// to 0.5. Coarse and documented, like the phonology scorer.
func srScorePoseCandidate(gloss string, f srFeatures, e srLexEntry, moving, repeated bool) srCandidate {
	pf := e.poseFeat
	score := 0.0
	var why []string
	if f.CentroidX > 0 || f.CentroidY > 0 {
		// Motion centroid is compressed toward frame centre relative
		// to hand position: arm, body lean and caption motion all
		// contribute energy nearer the centre than the hand. The
		// luka pona round-trip (tools/signread-roundtrip.py) measured
		// this compression; calibrate pose centroid into expected
		// motion-centroid space before comparing.
		ex := 0.5 + (pf.CentroidX-0.5)*0.45
		ey := 0.52 + (pf.CentroidY-0.53)*0.5
		d := math.Hypot(f.CentroidX-ex, f.CentroidY-ey)
		s := math.Max(0, 3-6*d)
		score += s
		if s > 1.5 {
			why = append(why, "hand centroid near documented location")
		}
	}
	poseMoving := pf.Travel > 0.08
	switch {
	case moving && poseMoving:
		// Measured centroid travel sums per-frame jitter, so it
		// runs several times the keyframe path length.
		score += 1.5 - math.Min(1, math.Abs(f.Travel-3*pf.Travel)/2)
		why = append(why, "path movement")
	case !moving && !poseMoving:
		score += 1.5
		why = append(why, "no path movement")
	}
	switch {
	case repeated && pf.Repeated:
		score += 1
		why = append(why, "repeated movement")
	case !repeated && !pf.Repeated:
		score += 0.5
	}
	if pf.Duration > 0 && f.Duration > 0 {
		score += math.Max(0, 0.5-math.Abs(f.Duration-pf.Duration))
	}
	if pf.TwoHanded {
		why = append(why, "two-handed form")
	}
	if f.ObservedTwoHanded != nil && pf.TwoHanded == *f.ObservedTwoHanded {
		score += 1.5
		why = append(why, "observed handedness")
	}
	if f.ObservedHandshape != "" && e.HandshapeLetter != "" && f.ObservedHandshape == e.HandshapeLetter {
		score += 3
		why = append(why, "observed handshape letter "+e.HandshapeLetter)
	}
	if f.ObservedHandshapeFamily != "" && pf.Shape != "" &&
		srFamilyContains(srPoseShapeFamilies, f.ObservedHandshapeFamily, pf.Shape) {
		score += 2
		why = append(why, "pose handshape family "+f.ObservedHandshapeFamily+" covers shape "+pf.Shape)
	}
	if (f.WristX > 0 || f.WristY > 0) && pf.CentroidX > 0 {
		// Measured wrist vs documented hand centroid, both in
		// frame units -- no motion-centroid compression here.
		d := math.Hypot(f.WristX-pf.CentroidX, f.WristY-pf.CentroidY)
		s := math.Max(0, 2-4*d)
		score += s
		if s > 1 {
			why = append(why, "wrist near documented hand location")
		}
	}
	if f.ObservedRepeated != nil && pf.Repeated == *f.ObservedRepeated {
		score += 0.75
		why = append(why, "pose-observed repetition")
	}
	if f.ObservedMinor != "" && e.Location != "" && f.ObservedMinor == e.Location {
		score += 2
		why = append(why, "observed location "+e.Location)
	}
	return srCandidate{Gloss: gloss, Score: round3(score),
		Why: strings.Join(why, "; "), Validated: false, Token: gloss}
}

// --- concept-keyed borrowed fallback candidates ---

// srConceptFile is signscore data/concepts.json: the concept spine
// mapping a shared concept to documented forms and documented gaps
// per engine code (ase/dse/lpsl).
type srConceptFile struct {
	Version  int         `json:"version"`
	Concepts []srConcept `json:"concepts"`
}

type srConcept struct {
	ID         string                     `json:"id"`
	Label      string                     `json:"label"`
	Forms      map[string][]srConceptForm `json:"forms"`
	Provenance json.RawMessage            `json:"provenance,omitempty"`
}

type srConceptForm struct {
	Gloss    string          `json:"gloss"`
	Status   string          `json:"status"` // documented | gap
	Evidence json.RawMessage `json:"evidence,omitempty"`
}

// srFallbackSpec is one borrowable gap: the target gloss has no
// documented form, the donor gloss does, and the donor render entry
// supplies the poses the candidate is scored from.
type srFallbackSpec struct {
	Concept     string
	TargetGloss string
	DonorCode   string
	DonorGloss  string
	DonorEntry  srLexEntry
}

// srLoadConceptFallbacks reads concepts.json and resolves every gap
// in targetLang that the donor lexicon can fill. donorLang is the
// donor lexicon's declared language; only documented donor forms in
// that language with render poses qualify (scoring is from donor
// poses, so a phonology-only donor entry cannot be borrowed here).
func srLoadConceptFallbacks(conceptsPath, targetLang, donorLang string, donorLex map[string]srLexEntry) ([]srFallbackSpec, error) {
	target := canonicalSignLanguage(targetLang)
	if _, err := signEngineFor(target); err != nil || target == "und" || target == "demo" {
		return nil, fmt.Errorf("signread: --target-lang %q: want a codified engine code or alias (e.g. dse/ngt)", targetLang)
	}
	if donorLang == "" || donorLang == "und" {
		return nil, fmt.Errorf("signread: --donor-lexicon must declare its language (top-level \"language\" field); refusing to guess the donor")
	}
	if donorLang == target {
		return nil, fmt.Errorf("signread: donor lexicon language %s is the target language; a fallback donor must be another language", donorLang)
	}
	b, err := os.ReadFile(conceptsPath)
	if err != nil {
		return nil, fmt.Errorf("signread: --concepts: %w", err)
	}
	var file srConceptFile
	if err := json.Unmarshal(b, &file); err != nil {
		return nil, fmt.Errorf("signread: --concepts %s: %w", conceptsPath, err)
	}
	if file.Version != 1 {
		return nil, fmt.Errorf("signread: --concepts %s: version %d, want 1", conceptsPath, file.Version)
	}
	var specs []srFallbackSpec
	for _, concept := range file.Concepts {
		var gaps, donors []srConceptForm
		for code, forms := range concept.Forms {
			for _, form := range forms {
				switch {
				case code == target && form.Status == "gap":
					gaps = append(gaps, form)
				case code == donorLang && form.Status == "documented":
					donors = append(donors, form)
				}
			}
		}
		for _, gap := range gaps {
			for _, donor := range donors {
				entry, ok := donorLex[donor.Gloss]
				if !ok || entry.poseFeat == nil ||
					(entry.Fallback && entry.FallbackDonor != "") {
					continue
				}
				specs = append(specs, srFallbackSpec{
					Concept: concept.ID, TargetGloss: gap.Gloss,
					DonorCode: donorLang, DonorGloss: donor.Gloss,
					DonorEntry: entry,
				})
				break // one donor form per gap, deterministic
			}
		}
	}
	sort.Slice(specs, func(i, j int) bool {
		if specs[i].TargetGloss != specs[j].TargetGloss {
			return specs[i].TargetGloss < specs[j].TargetGloss
		}
		return specs[i].Concept < specs[j].Concept
	})
	return specs, nil
}

// srAppendFallbackCandidates appends borrowed candidates BELOW the
// native list when native evidence is weak (best native score below
// srFallbackNativeThreshold, or no native candidates) or when the
// best borrowed form scores at least the best native entry. A
// borrowed candidate never displaces a native one, whatever its
// score. Fallback candidates are scored from the donor entry's
// poses and carry the target gap gloss + ^fb: token.
func srAppendFallbackCandidates(f srFeatures, native []srCandidate, specs []srFallbackSpec, targetLang string, k int) []srCandidate {
	if len(specs) == 0 {
		return native
	}
	moving := f.Travel > 0.25 || f.MeanEnergy > 0.004
	repeated := f.EnergyPeaks >= 3
	targetName := fallbackDonorAcronym(targetLang)
	var borrowed []srCandidate
	for _, spec := range specs {
		c := srScorePoseCandidate(spec.TargetGloss, f, spec.DonorEntry, moving, repeated)
		c.Fallback = true
		c.Concept = spec.Concept
		c.DonorLanguage = spec.DonorCode
		c.Token = spec.TargetGloss + "^fb:" + spec.DonorCode
		why := fmt.Sprintf("borrowed whole-sign fallback: %s %s for concept %s, not documented %s; write %s to opt in",
			fallbackDonorAcronym(spec.DonorCode), spec.DonorGloss,
			spec.Concept, targetName, c.Token)
		if c.Why != "" {
			c.Why += "; "
		}
		c.Why += why
		borrowed = append(borrowed, c)
	}
	sort.Slice(borrowed, func(i, j int) bool {
		if borrowed[i].Score != borrowed[j].Score {
			return borrowed[i].Score > borrowed[j].Score
		}
		return borrowed[i].Gloss < borrowed[j].Gloss
	})
	if len(native) > 0 && native[0].Score >= srFallbackNativeThreshold &&
		(len(borrowed) == 0 || borrowed[0].Score < native[0].Score) {
		return native
	}
	if k > 0 && len(borrowed) > k {
		borrowed = borrowed[:k]
	}
	return append(append([]srCandidate(nil), native...), borrowed...)
}
