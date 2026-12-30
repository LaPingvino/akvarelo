package main

// Optional pose/keypoint layer for signread: shells out to
// tools/signread-pose.py (MediaPipe Hands+Pose, Apache-2.0, pinned
// in its own venv -- see that file's header for setup). The layer
// is strictly optional: signread without --pose never looks for
// Python or MediaPipe, and a segment with no detected landmarks
// falls back to motion-only features. What it adds is the channel
// motion energy cannot see: selected-finger pattern -> handshape
// family, wrist-vs-face/torso location, two-handedness, contact,
// movement direction. Family-level, confidence-carrying, never a
// gloss claim.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// srPoseSegment is one segment of signread-pose.py output.
type srPoseSegment struct {
	Index             int             `json:"index"`
	Start             float64         `json:"start"`
	End               float64         `json:"end"`
	Frames            int             `json:"frames"`
	HandFrames        int             `json:"hand_frames"`
	PoseFrames        int             `json:"pose_frames"`
	HandDetectionRate float64         `json:"hand_detection_rate"`
	PoseDetectionRate float64         `json:"pose_detection_rate"`
	DominantHand      string          `json:"dominant_hand"`
	Observed          *srPoseObserved `json:"observed"`
	Keypoints         json.RawMessage `json:"keypoints"`
}

type srPoseObserved struct {
	HandshapeFamily     string             `json:"handshape_family"`
	HandshapePattern    string             `json:"handshape_pattern"`
	SelectedFingers     []string           `json:"selected_fingers"`
	FingerStraightness  map[string]float64 `json:"finger_straightness"`
	HandshapeConfidence float64            `json:"handshape_confidence"`
	MajorLocation       string             `json:"major_location"`
	MinorLocation       string             `json:"minor_location"`
	MinorDistanceSW     *float64           `json:"minor_distance_sw"`
	TwoHanded           *bool              `json:"two_handed"`
	Contact             *bool              `json:"contact"`
	MovementDirection   string             `json:"movement_direction"`
	MovementMagnitude   float64            `json:"movement_magnitude"`
	Repeated            bool               `json:"repeated"`
	WristMedian         [2]float64         `json:"wrist_median"`
	Confidence          float64            `json:"confidence"`
}

type srPoseResult struct {
	Tool    string `json:"tool"`
	Backend struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		Licence string `json:"licence"`
		Models  string `json:"models"`
	} `json:"backend"`
	RuntimeS float64         `json:"runtime_s"`
	Segments []srPoseSegment `json:"segments"`
}

const srPoseSetupHint = "optional pose layer setup:\n" +
	"  python3 -m venv ~/.cache/signscore/pose-venv\n" +
	"  ~/.cache/signscore/pose-venv/bin/pip install \"mediapipe==0.10.21\" \"protobuf>=4.25.3,<5\"\n" +
	"(on small-tmpfs machines set TMPDIR to a disk path first), then " +
	"signread --pose finds that venv automatically, or pass " +
	"--pose-python=/path/to/python. signread without --pose needs none of this."

// srFindPoseTool locates tools/signread-pose.py: explicit flag,
// env, cwd, executable dir and its parent (repo root when the
// binary sits in the repo or a subdir of it).
func srFindPoseTool(explicit string) (string, error) {
	if explicit != "" {
		if _, err := os.Stat(explicit); err != nil {
			return "", fmt.Errorf("signread: --pose-tool %s: %w", explicit, err)
		}
		return explicit, nil
	}
	var candidates []string
	if env := os.Getenv("AKVARELO_SIGNREAD_POSE"); env != "" {
		candidates = append(candidates, env)
	}
	candidates = append(candidates, filepath.Join("tools", "signread-pose.py"))
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "tools", "signread-pose.py"),
			filepath.Join(dir, "..", "tools", "signread-pose.py"))
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	return "", fmt.Errorf("signread: --pose: tools/signread-pose.py not found (looked in %s); run from the akvarelo repo or pass --pose-tool=/path/to/signread-pose.py",
		strings.Join(candidates, ", "))
}

// srFindPosePython locates a Python with MediaPipe: explicit flag,
// env, the documented venv, then python3 (the tool itself reports
// clearly if mediapipe is missing there).
func srFindPosePython(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if env := os.Getenv("AKVARELO_POSE_PYTHON"); env != "" {
		return env
	}
	if home, err := os.UserHomeDir(); err == nil {
		venv := filepath.Join(home, ".cache", "signscore", "pose-venv", "bin", "python")
		if _, err := os.Stat(venv); err == nil {
			return venv
		}
	}
	return "python3"
}

// srRunPose runs the pose tool over the segment spans and returns
// per-segment results keyed by segment index.
func srRunPose(video string, spans []srSpan, fps float64, opt signReadOptions) (*srPoseResult, error) {
	tool, err := srFindPoseTool(opt.PoseTool)
	if err != nil {
		return nil, err
	}
	python := srFindPosePython(opt.PosePython)
	tmp, err := os.MkdirTemp("", "signread-pose")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	type segIn struct {
		Index int     `json:"index"`
		Start float64 `json:"start"`
		End   float64 `json:"end"`
	}
	in := make([]segIn, len(spans))
	for i, sp := range spans {
		in[i] = segIn{Index: i + 1,
			Start: float64(sp.A) / fps, End: float64(sp.B+1) / fps}
	}
	inPath := filepath.Join(tmp, "segments.json")
	inJSON, _ := json.Marshal(in)
	if err := os.WriteFile(inPath, inJSON, 0644); err != nil {
		return nil, err
	}
	outPath := filepath.Join(tmp, "pose.json")
	cmd := exec.Command(python, tool, video, inPath, outPath,
		fmt.Sprintf("--fps=%g", fps))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("signread: --pose: %s %s failed: %v\n%s\n%s",
			python, tool, err, strings.TrimSpace(string(out)), srPoseSetupHint)
	}
	b, err := os.ReadFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("signread: --pose: %w", err)
	}
	var result srPoseResult
	if err := json.Unmarshal(b, &result); err != nil {
		return nil, fmt.Errorf("signread: --pose: parse pose output: %w", err)
	}
	if len(result.Segments) != len(spans) {
		return nil, fmt.Errorf("signread: --pose: got %d pose segments for %d signread segments",
			len(result.Segments), len(spans))
	}
	return &result, nil
}

// srApplyPose merges one pose segment into measured features.
// Only detected evidence is asserted: no landmarks -> features
// untouched (motion-only fallback); minor location only when the
// wrist is actually near the anchor; verifier-supplied observed
// handshape/location (oracle flags) win over pose guesses.
func srApplyPose(f *srFeatures, ps srPoseSegment) {
	f.PoseHandRate = ps.HandDetectionRate
	f.PoseRate = ps.PoseDetectionRate
	f.DominantHand = ps.DominantHand
	obs := ps.Observed
	if obs == nil {
		return
	}
	f.ObservedHandshapeFamily = obs.HandshapeFamily
	f.HandshapePattern = obs.HandshapePattern
	f.PoseConfidence = obs.Confidence
	if obs.MajorLocation != "" {
		f.ObservedMajor = obs.MajorLocation
	}
	if f.ObservedMinor == "" && obs.MinorLocation != "" &&
		obs.MinorDistanceSW != nil && *obs.MinorDistanceSW < 0.6 {
		f.ObservedMinor = obs.MinorLocation
	}
	if obs.TwoHanded != nil {
		f.ObservedTwoHanded = obs.TwoHanded
	}
	if obs.Contact != nil {
		f.ObservedContact = obs.Contact
	}
	f.ObservedDirection = obs.MovementDirection
	f.ObservedRepeated = &obs.Repeated
	f.WristX = obs.WristMedian[0]
	f.WristY = obs.WristMedian[1]
}

// srPoseUnknowns narrows the unknowns list with what the pose
// layer measured. Handshape/movement unknowns resolve only at the
// level actually measured (family / direction+repetition), and
// only when confidence clears the bar; the detail says exactly
// what remains for the verifier. Everything else stays open.
func srPoseUnknowns(unknowns []srUnknown, ps srPoseSegment) []srUnknown {
	obs := ps.Observed
	for i := range unknowns {
		switch unknowns[i].Field {
		case "handshape":
			if obs == nil {
				unknowns[i].Detail += fmt.Sprintf(
					"; pose layer ran but detected no hand in this segment (hand detection %.0f%% of frames), so handshape stays unmeasured",
					ps.HandDetectionRate*100)
			} else if obs.HandshapeConfidence >= 0.35 {
				unknowns[i].Resolved = true
				unknowns[i].Detail = fmt.Sprintf(
					"pose layer measured handshape family %q (selected-finger pattern %s thumb..pinky E/B/F, confidence %.2f, hand detection %.0f%% of frames); family-level only -- exact handshape/orientation still for the verifier from the still/crop",
					obs.HandshapeFamily, obs.HandshapePattern,
					obs.HandshapeConfidence, ps.HandDetectionRate*100)
			} else {
				unknowns[i].Detail += fmt.Sprintf(
					"; pose layer suggests handshape family %q (pattern %s) at low confidence %.2f -- treat as a hint, observe from the still/crop",
					obs.HandshapeFamily, obs.HandshapePattern, obs.HandshapeConfidence)
			}
		case "movement_type":
			if obs != nil && obs.MovementDirection != "" {
				unknowns[i].Resolved = true
				rep := "not repeated"
				if obs.Repeated {
					rep = "repeated/oscillating"
				}
				unknowns[i].Detail = fmt.Sprintf(
					"pose layer measured wrist movement: direction %s (image coordinates), magnitude %.2f frame units, %s; path manner (straight/curved/circular) still for the verifier",
					obs.MovementDirection, obs.MovementMagnitude, rep)
			}
		case "locus":
			if obs != nil && obs.MajorLocation != "" {
				unknowns[i].Detail += fmt.Sprintf(
					"; pose layer location anchor: major %s, minor %s (wrist vs face/torso landmarks) -- pointing/agreement targets still to note",
					obs.MajorLocation, obs.MinorLocation)
			}
		}
	}
	return unknowns
}
