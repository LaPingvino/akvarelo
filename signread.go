package main

// signread — the mechanical front-end for the VTT (video-to-text)
// direction of SignScore. It does NOT recognise signs. It does the
// part a machine can do deterministically and an LLM is expensive at:
// watch every frame, find where signing happens (motion-energy
// segmentation), pick one sharp still per run, crop around the motion,
// and package the result as a manifest + labelled contact sheet.
//
// The package is designed to be the WHOLE input a verifying LLM (or a
// human) needs: manifest.json + contact-sheet.jpg, never the raw
// video. The LLM fills the empty draft-gloss fields per segment with
// small corrections; a signer validates before anything ships. Empty
// fields stay empty — signread never invents a gloss.
//
// Pose/keypoints are the documented next layer: manifest segments
// carry a "keypoints" slot that a pose backend (MediaPipe/ONNX) will
// fill with a per-segment keypoints file path. See
// signscore/docs/roadmap.md, "The mechanical reader".

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ---------- options & manifest types ----------

type signReadOptions struct {
	SampleFPS   float64 // analysis frame rate (default 10)
	SampleWidth int     // analysis frame width, px (default 160)
	Threshold   float64 // motion-energy threshold 0..1; 0 = auto
	MergeGap    float64 // merge runs separated by less than this, seconds (default 0.3)
	MinDur      float64 // drop segments shorter than this, seconds (default 0.4)
	ValleyRatio float64 // split runs at valleys below this × lower peak (default 0.55)
	ValleyMin   float64 // minimum sub-segment from a valley split, seconds (default 0.6)
	Lexicon     string  // optional dictionary JSON (asl_lex phonology) for gloss candidates
	// Concept-keyed borrowed fallback candidates: Concepts is
	// signscore data/concepts.json, TargetLang the language being
	// read (engine code/alias), DonorLexicon the donor language's
	// render lexicon (poses scored, language declared in-file).
	// Borrowed candidates append below native ones when native
	// evidence is weak or a donor form matches at least as well.
	Concepts     string
	TargetLang   string
	DonorLexicon string
	// Verifier-supplied observed features applied to every segment
	// (single-sign videos / oracle bounds): handshape letter and
	// location code, e.g. Signuno g / @45. Never measured here.
	ObservedHandshape string
	ObservedLocation  string
	// Optional pose/keypoint layer (tools/signread-pose.py,
	// MediaPipe in its own venv): measured handshape family,
	// location anchors, two-handedness, contact, direction.
	// Off by default; signread never requires it.
	Pose       bool
	PosePython string
	PoseTool   string
}

func defaultSignReadOptions() signReadOptions {
	return signReadOptions{SampleFPS: 10, SampleWidth: 160, MergeGap: 0.3, MinDur: 0.4, ValleyRatio: 0.55, ValleyMin: 0.6}
}

// srUnknown is one thing the machine could NOT determine about a
// segment, addressed to the stage that can resolve it. This list is
// the handoff contract between stages: the mechanical reader emits
// it, the verifying LLM resolves what stills/crops show, a signer
// resolves the rest. Unknowns are only ever resolved — never
// silently filled. Downstream stages set Resolved=true (or drop the
// entry) and the per-video summary counts what remains, so a
// manifest's unknown count is a reliability meter that should only
// shrink as it moves down the pipeline.
type srUnknown struct {
	Field    string `json:"field"` // gloss | handshape | movement_type | non_manuals | locus | signer | segmentation | form
	Stage    string `json:"stage"` // llm_verification | signer_validation
	Detail   string `json:"detail"`
	Resolved bool   `json:"resolved"`
}

// srSegmentUnknowns returns the standard unknown set for a fresh
// segment, plus data-driven extras. Everything signread cannot
// measure is listed; nothing is guessed.
func srSegmentUnknowns(segDur float64) []srUnknown {
	u := []srUnknown{
		{Field: "gloss", Stage: "llm_verification", Detail: "machine cannot recognise signs; draft the gloss from the still/crop"},
		{Field: "handshape", Stage: "llm_verification", Detail: "not measurable from motion energy; observe from the still/crop, record as ^hs: or handshape name"},
		{Field: "movement_type", Stage: "llm_verification", Detail: "path/repetition/manner not classified mechanically; observe from the segment frames"},
		{Field: "non_manuals", Stage: "llm_verification", Detail: "brow/gaze/mouth not measured; observe from the still/crop, mark only what is visible"},
		{Field: "locus", Stage: "llm_verification", Detail: "spatial loci are not tracked mechanically; note pointing/agreement targets if visible"},
		{Field: "signer", Stage: "llm_verification", Detail: "who signs this segment is not determined mechanically (motion centroid is a hint, not an answer)"},
		{Field: "form", Stage: "signer_validation", Detail: "no gloss from this pipeline ships until a signer validates the form"},
	}
	if segDur < 0.7 {
		u = append(u, srUnknown{Field: "segmentation", Stage: "llm_verification",
			Detail: "short segment: may be a transition, a split sign, or two merged signs; check the neighbouring stills before glossing"})
	}
	return u
}

// srUnknownSummary counts UNRESOLVED unknowns across segments.
type srUnknownSummary struct {
	Total   int            `json:"total"`
	ByField map[string]int `json:"by_field"`
	ByStage map[string]int `json:"by_stage"`
}

func srSummariseUnknowns(segs []srSegment) srUnknownSummary {
	sum := srUnknownSummary{ByField: map[string]int{}, ByStage: map[string]int{}}
	for _, s := range segs {
		for _, u := range s.Unknowns {
			if u.Resolved {
				continue
			}
			sum.Total++
			sum.ByField[u.Field]++
			sum.ByStage[u.Stage]++
		}
	}
	return sum
}

// srDraft is the draft-gloss scaffold: the structured fields a
// verifying LLM fills in, per segment. All empty until verified.
type srDraft struct {
	Gloss      string `json:"gloss"`      // elevated-gloss token(s), "" until verified
	Handshape  string `json:"handshape"`  // observed ^hs: value or handshape name, "" until observed
	Loci       string `json:"loci"`       // loci bound/used, e.g. "a>b", "" until observed
	Signer     string `json:"signer"`     // who signs (material-dependent, e.g. "A"/"B"), "" until observed
	NonManuals string `json:"nonmanuals"` // brow/gaze/mouth observations, "" until observed
	Confidence string `json:"confidence"` // "" | "low" | "medium" | "high"
	Status     string `json:"status"`     // "unverified" until a human/signer checks it
	Notes      string `json:"notes"`
}

type srSegment struct {
	Index      int           `json:"index"`
	Start      float64       `json:"start"` // seconds
	End        float64       `json:"end"`   // seconds
	Duration   float64       `json:"duration"`
	PeakTime   float64       `json:"peak_time"`           // time of the representative still
	PeakEnergy float64       `json:"peak_energy"`         // max smoothed motion energy in segment
	CentroidX  float64       `json:"centroid_x"`          // motion centroid, 0..1 of frame width
	CentroidY  float64       `json:"centroid_y"`          // motion centroid, 0..1 of frame height
	Still      string        `json:"still"`               // full frame at peak_time, path relative to manifest
	Crop       string        `json:"crop"`                // crop around the motion centroid, relative path
	Keypoints  string        `json:"keypoints,omitempty"` // pose layer slot: per-segment keypoints file, when a backend has run
	Draft      srDraft       `json:"draft"`
	Features   *srFeatures   `json:"features,omitempty"`   // measured motion features (candidate matching input)
	Candidates []srCandidate `json:"candidates,omitempty"` // lexicon-backed gloss candidates, unvalidated; gloss unknown stays open
	Unknowns   []srUnknown   `json:"unknowns"`             // what the machine could not determine, addressed per stage
}

type srManifest struct {
	Tool       string                 `json:"tool"`
	Source     string                 `json:"source"`
	Duration   float64                `json:"duration"`
	Width      int                    `json:"width"`
	Height     int                    `json:"height"`
	SampleFPS  float64                `json:"sample_fps"`
	Params     map[string]interface{} `json:"params"`
	VerifyWith string                 `json:"verify_with"`
	Segments   []srSegment            `json:"segments"`
	Unknowns   srUnknownSummary       `json:"unknowns_summary"` // unresolved unknowns, per video: the reliability meter
}

// ---------- pure analysis (tested on synthetic frames) ----------

// srMotionEnergy returns per-frame motion energy: energy[i] is the
// mean absolute pixel difference between frame i-1 and frame i,
// normalised to 0..1. energy[0] is 0. Frames are grayscale, w*h bytes.
func srMotionEnergy(frames [][]byte) []float64 {
	energy := make([]float64, len(frames))
	for i := 1; i < len(frames); i++ {
		a, b := frames[i-1], frames[i]
		n := len(a)
		if len(b) < n {
			n = len(b)
		}
		if n == 0 {
			continue
		}
		var sum float64
		for j := 0; j < n; j++ {
			d := int(a[j]) - int(b[j])
			if d < 0 {
				d = -d
			}
			sum += float64(d)
		}
		energy[i] = sum / float64(n) / 255.0
	}
	return energy
}

// srSharpness estimates frame sharpness as the variance of the
// discrete Laplacian — a blurred frame scores far below a crisp one.
func srSharpness(frame []byte, w, h int) float64 {
	if w < 3 || h < 3 || len(frame) < w*h {
		return 0
	}
	var sum, sumSq, count float64
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			lap := float64(int(frame[i-1]) + int(frame[i+1]) + int(frame[i-w]) + int(frame[i+w]) - 4*int(frame[i]))
			sum += lap
			sumSq += lap * lap
			count++
		}
	}
	if count == 0 {
		return 0
	}
	mean := sum / count
	return sumSq/count - mean*mean
}

// srSmooth applies a centred moving average of the given odd window.
func srSmooth(energy []float64, window int) []float64 {
	if window <= 1 || len(energy) == 0 {
		return append([]float64(nil), energy...)
	}
	half := window / 2
	out := make([]float64, len(energy))
	for i := range energy {
		var sum float64
		var n int
		for k := i - half; k <= i+half; k++ {
			if k >= 0 && k < len(energy) {
				sum += energy[k]
				n++
			}
		}
		out[i] = sum / float64(n)
	}
	return out
}

// srAutoThreshold picks a motion threshold from the energy
// distribution. It anchors at the LOW end — p10 plus a step toward
// the median — because signing can be near-continuous: in the
// Conversation-1 test video the median frame is already mid-sign,
// and a median-anchored threshold erased almost everything. The low
// threshold separates true rest (pauses, title cards) from activity;
// the finer structure inside activity is recovered by valley
// splitting (srSplitValleys), not by the threshold.
func srAutoThreshold(energy []float64) float64 {
	if len(energy) == 0 {
		return 0.01
	}
	sorted := append([]float64(nil), energy...)
	sort.Float64s(sorted)
	pct := func(p float64) float64 {
		idx := int(p * float64(len(sorted)-1))
		return sorted[idx]
	}
	thr := pct(0.10) + 0.30*(pct(0.50)-pct(0.10))
	if thr < 0.002 {
		thr = 0.002
	}
	return thr
}

// srSplitValleys splits activity spans at prominent energy valleys.
// Back-to-back signs have no rest between them, but the motion dips
// as one sign hands over to the next; a local minimum below
// ratio × (lower neighbouring peak) is a candidate boundary. The
// grain this produces is honest: finer than turns, coarser than
// signs — candidate boundaries for the verifying stage to confirm,
// merge or split, recorded as such in the manifest's unknowns.
func srSplitValleys(energy []float64, fps float64, spans []srSpan, ratio, minSeg float64) []srSpan {
	minN := int(math.Round(minSeg * fps))
	var out []srSpan
	for _, sp := range spans {
		splits := []int{}
		cur := sp.A
		i := sp.A + 1
		for i < sp.B {
			if energy[i] <= energy[i-1] && energy[i] <= energy[i+1] {
				// Local minimum: measure the peaks around it.
				lp := 0.0
				for k := cur; k <= i; k++ {
					if energy[k] > lp {
						lp = energy[k]
					}
				}
				j := i
				for j < sp.B && energy[j] <= lp*0.98 && j-i <= int(math.Round(1.5*fps)) {
					j++
				}
				rp := 0.0
				for k := i; k <= j && k <= sp.B; k++ {
					if energy[k] > rp {
						rp = energy[k]
					}
				}
				lower := math.Min(lp, rp)
				if lower > 0 && energy[i] < ratio*lower && i-cur >= minN && sp.B-i >= minN {
					splits = append(splits, i)
					cur = i
				}
				if j > i {
					i = j
				} else {
					i++
				}
			} else {
				i++
			}
		}
		pts := append([]int{sp.A}, splits...)
		pts = append(pts, sp.B)
		for k := 0; k+1 < len(pts); k++ {
			out = append(out, srSpan{A: pts[k], B: pts[k+1]})
		}
	}
	return out
}

type srSpan struct{ A, B int } // inclusive sample indices into energy/frames

// srSegmentEnergy finds runs of energy above threshold, merges runs
// separated by less than mergeGap seconds (a held sign's still phase
// must not split it from its movement), and drops runs shorter than
// minDur seconds.
func srSegmentEnergy(energy []float64, fps, threshold, mergeGap, minDur float64) []srSpan {
	var spans []srSpan
	start := -1
	for i, e := range energy {
		if e >= threshold && start < 0 {
			start = i
		}
		if (e < threshold || i == len(energy)-1) && start >= 0 {
			end := i - 1
			if e >= threshold {
				end = i
			}
			spans = append(spans, srSpan{A: start, B: end})
			start = -1
		}
	}
	// Merge across short gaps.
	mergeN := int(math.Round(mergeGap * fps))
	var merged []srSpan
	for _, s := range spans {
		if len(merged) > 0 && s.A-merged[len(merged)-1].B-1 <= mergeN {
			merged[len(merged)-1].B = s.B
		} else {
			merged = append(merged, s)
		}
	}
	// Drop too-short segments.
	minN := int(math.Round(minDur * fps))
	out := merged[:0]
	for _, s := range merged {
		if s.B-s.A+1 >= minN {
			out = append(out, s)
		}
	}
	return out
}

// srPickStill returns the frame index in [a,b] with the highest
// sharpness; ties break toward the segment centre.
func srPickStill(sharp []float64, a, b int) int {
	best := a
	centre := float64(a+b) / 2
	for i := a; i <= b && i < len(sharp); i++ {
		if sharp[i] > sharp[best]+1e-9 {
			best = i
		} else if math.Abs(sharp[i]-sharp[best]) <= 1e-9 && math.Abs(float64(i)-centre) < math.Abs(float64(best)-centre) {
			best = i
		}
	}
	return best
}

// srCentroid returns the motion centroid (0..1) over frames a..b:
// accumulated absolute differences, centroid of the mass. Falls back
// to frame centre when there is no measurable motion.
func srCentroid(frames [][]byte, w, h, a, b int) (float64, float64) {
	if b <= a || w <= 0 || h <= 0 {
		return 0.5, 0.5
	}
	acc := make([]float64, w*h)
	for i := a + 1; i <= b && i < len(frames); i++ {
		prev, cur := frames[i-1], frames[i]
		n := w * h
		if len(prev) < n || len(cur) < n {
			continue
		}
		for j := 0; j < n; j++ {
			d := int(cur[j]) - int(prev[j])
			if d < 0 {
				d = -d
			}
			acc[j] += float64(d)
		}
	}
	var mass, sx, sy float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := acc[y*w+x]
			mass += v
			sx += v * float64(x)
			sy += v * float64(y)
		}
	}
	if mass <= 0 {
		return 0.5, 0.5
	}
	return (sx / mass) / float64(w-1), (sy / mass) / float64(h-1)
}

// ---------- ffmpeg shell ----------

type srProbe struct {
	Duration float64
	Width    int
	Height   int
}

func srProbeVideo(path string) (srProbe, error) {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=width,height:format=duration",
		"-of", "json", path).Output()
	if err != nil {
		return srProbe{}, fmt.Errorf("signread: ffprobe %s: %w", path, err)
	}
	var parsed struct {
		Streams []struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return srProbe{}, fmt.Errorf("signread: parse ffprobe output: %w", err)
	}
	if len(parsed.Streams) == 0 {
		return srProbe{}, fmt.Errorf("signread: no video stream in %s", path)
	}
	dur, _ := strconv.ParseFloat(parsed.Format.Duration, 64)
	return srProbe{Duration: dur, Width: parsed.Streams[0].Width, Height: parsed.Streams[0].Height}, nil
}

// srSampleFrames extracts grayscale frames at the analysis rate via
// ffmpeg rawvideo on stdout.
func srSampleFrames(path string, opt signReadOptions, srcW, srcH int) ([][]byte, int, int, error) {
	w := opt.SampleWidth
	h := int(math.Round(float64(w) * float64(srcH) / float64(srcW)))
	if h%2 == 1 {
		h++
	}
	vf := fmt.Sprintf("fps=%g,scale=%d:%d,format=gray", opt.SampleFPS, w, h)
	cmd := exec.Command("ffmpeg", "-v", "error", "-i", path,
		"-vf", vf, "-f", "rawvideo", "-")
	var buf bytes.Buffer
	cmd.Stdout = &buf
	if err := cmd.Run(); err != nil {
		return nil, 0, 0, fmt.Errorf("signread: ffmpeg sampling: %w", err)
	}
	frameSize := w * h
	n := buf.Len() / frameSize
	if n == 0 {
		return nil, 0, 0, fmt.Errorf("signread: no frames sampled from %s", path)
	}
	raw := buf.Bytes()
	frames := make([][]byte, n)
	for i := 0; i < n; i++ {
		frames[i] = raw[i*frameSize : (i+1)*frameSize]
	}
	return frames, w, h, nil
}

func srExtractStill(video string, t float64, out string) error {
	cmd := exec.Command("ffmpeg", "-v", "error", "-ss", strconv.FormatFloat(t, 'f', 3, 64),
		"-i", video, "-frames:v", "1", "-q:v", "3", "-y", out)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("signread: still at %.2fs: %w", t, err)
	}
	return nil
}

func srExtractCrop(video string, t float64, cx, cy float64, srcW, srcH int, out string) error {
	cw := int(float64(srcW) * 0.62)
	ch := srcH
	x := int(cx*float64(srcW)) - cw/2
	if x < 0 {
		x = 0
	}
	if x+cw > srcW {
		x = srcW - cw
	}
	y := int(cy*float64(srcH)) - ch/2
	if y < 0 {
		y = 0
	}
	vf := fmt.Sprintf("crop=%d:%d:%d:%d", cw, ch, x, y)
	cmd := exec.Command("ffmpeg", "-v", "error", "-ss", strconv.FormatFloat(t, 'f', 3, 64),
		"-i", video, "-frames:v", "1", "-vf", vf, "-q:v", "3", "-y", out)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("signread: crop at %.2fs: %w", t, err)
	}
	return nil
}

// srContactSheet tiles the labelled stills into one sheet. Labels are
// drawn with drawtext (segment number + time range) so the sheet is
// self-describing next to the manifest. Falls back to an unlabelled
// tile if drawtext fails.
func srContactSheet(stills []string, labels []string, out string) error {
	tmp, err := os.MkdirTemp("", "signread-sheet")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	labelled := make([]string, len(stills))
	font := "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
	for i, s := range stills {
		dst := filepath.Join(tmp, fmt.Sprintf("sheet-%03d.jpg", i))
		vf := fmt.Sprintf("drawtext=fontfile=%s:text='%s':x=8:y=8:fontsize=22:fontcolor=white:borderw=2:bordercolor=black", font, labels[i])
		cmd := exec.Command("ffmpeg", "-v", "error", "-i", s, "-vf", vf, "-frames:v", "1", "-y", dst)
		if err := cmd.Run(); err != nil {
			labelled[i] = s // fall back to the plain still
		} else {
			labelled[i] = dst
		}
	}
	cols := int(math.Ceil(math.Sqrt(float64(len(stills)))))
	if cols < 1 {
		cols = 1
	}
	rows := int(math.Ceil(float64(len(stills)) / float64(cols)))
	// Feed the stills as an image sequence through a concat list so
	// tile sees them as successive frames.
	listPath := filepath.Join(tmp, "list.txt")
	var lb strings.Builder
	for _, p := range labelled {
		abs, _ := filepath.Abs(p)
		fmt.Fprintf(&lb, "file '%s'\n", abs)
	}
	if err := os.WriteFile(listPath, []byte(lb.String()), 0644); err != nil {
		return err
	}
	vf := fmt.Sprintf("tile=%dx%d:margin=4:padding=4", cols, rows)
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "concat", "-safe", "0",
		"-i", listPath, "-vf", vf, "-frames:v", "1", "-y", out)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("signread: contact sheet: %w", err)
	}
	return nil
}

// ---------- the command ----------

func runSignRead(args []string) error {
	opt := defaultSignReadOptions()
	var positional []string
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "--fps="):
			v, err := strconv.ParseFloat(strings.TrimPrefix(a, "--fps="), 64)
			if err != nil {
				return fmt.Errorf("signread: bad --fps: %w", err)
			}
			opt.SampleFPS = v
		case strings.HasPrefix(a, "--threshold="):
			v, err := strconv.ParseFloat(strings.TrimPrefix(a, "--threshold="), 64)
			if err != nil {
				return fmt.Errorf("signread: bad --threshold: %w", err)
			}
			opt.Threshold = v
		case strings.HasPrefix(a, "--merge-gap="):
			v, err := strconv.ParseFloat(strings.TrimPrefix(a, "--merge-gap="), 64)
			if err != nil {
				return fmt.Errorf("signread: bad --merge-gap: %w", err)
			}
			opt.MergeGap = v
		case strings.HasPrefix(a, "--min-dur="):
			v, err := strconv.ParseFloat(strings.TrimPrefix(a, "--min-dur="), 64)
			if err != nil {
				return fmt.Errorf("signread: bad --min-dur: %w", err)
			}
			opt.MinDur = v
		case strings.HasPrefix(a, "--valley-ratio="):
			v, err := strconv.ParseFloat(strings.TrimPrefix(a, "--valley-ratio="), 64)
			if err != nil {
				return fmt.Errorf("signread: bad --valley-ratio: %w", err)
			}
			opt.ValleyRatio = v
		case strings.HasPrefix(a, "--lexicon="):
			opt.Lexicon = strings.TrimPrefix(a, "--lexicon=")
		case strings.HasPrefix(a, "--concepts="):
			opt.Concepts = strings.TrimPrefix(a, "--concepts=")
		case strings.HasPrefix(a, "--target-lang="):
			opt.TargetLang = strings.TrimPrefix(a, "--target-lang=")
		case strings.HasPrefix(a, "--donor-lexicon="):
			opt.DonorLexicon = strings.TrimPrefix(a, "--donor-lexicon=")
		case strings.HasPrefix(a, "--observed-handshape="):
			opt.ObservedHandshape = strings.TrimPrefix(a, "--observed-handshape=")
		case strings.HasPrefix(a, "--observed-location="):
			opt.ObservedLocation = strings.TrimPrefix(a, "--observed-location=")
		case a == "--pose":
			opt.Pose = true
		case strings.HasPrefix(a, "--pose-python="):
			opt.PosePython = strings.TrimPrefix(a, "--pose-python=")
			opt.Pose = true
		case strings.HasPrefix(a, "--pose-tool="):
			opt.PoseTool = strings.TrimPrefix(a, "--pose-tool=")
			opt.Pose = true
		case strings.HasPrefix(a, "--valley-min="):
			v, err := strconv.ParseFloat(strings.TrimPrefix(a, "--valley-min="), 64)
			if err != nil {
				return fmt.Errorf("signread: bad --valley-min: %w", err)
			}
			opt.ValleyMin = v
		case strings.HasPrefix(a, "--"):
			return fmt.Errorf("signread: unknown flag %s", a)
		default:
			positional = append(positional, a)
		}
	}
	if len(positional) != 2 {
		return fmt.Errorf("usage: akvarelo signread <video> <outdir> [--fps=10] [--threshold=0] [--merge-gap=0.3] [--min-dur=0.4] [--valley-ratio=0.55] [--valley-min=0.6] [--lexicon=path] [--concepts=path --target-lang=dse --donor-lexicon=path] [--pose [--pose-python=path] [--pose-tool=path]]")
	}
	video, outdir := positional[0], positional[1]
	var candLex map[string]srLexEntry
	if opt.Lexicon != "" {
		var err error
		candLex, err = srLoadCandidateLexicon(opt.Lexicon)
		if err != nil {
			return err
		}
	}
	var fallbackSpecs []srFallbackSpec
	if opt.Concepts != "" || opt.TargetLang != "" || opt.DonorLexicon != "" {
		if opt.Concepts == "" || opt.TargetLang == "" || opt.DonorLexicon == "" {
			return fmt.Errorf("signread: borrowed fallback candidates need all of --concepts=path --target-lang=<code> --donor-lexicon=path")
		}
		donorLang, donorLex, err := srLoadCandidateLexiconFile(opt.DonorLexicon)
		if err != nil {
			return err
		}
		fallbackSpecs, err = srLoadConceptFallbacks(opt.Concepts, opt.TargetLang, donorLang, donorLex)
		if err != nil {
			return err
		}
	}

	probe, err := srProbeVideo(video)
	if err != nil {
		return err
	}
	frames, sw, sh, err := srSampleFrames(video, opt, probe.Width, probe.Height)
	if err != nil {
		return err
	}
	energy := srMotionEnergy(frames)
	smoothWin := int(math.Round(0.3 * opt.SampleFPS))
	if smoothWin%2 == 0 {
		smoothWin++
	}
	smoothed := srSmooth(energy, smoothWin)
	threshold := opt.Threshold
	if threshold <= 0 {
		threshold = srAutoThreshold(smoothed)
	}
	spans := srSegmentEnergy(smoothed, opt.SampleFPS, threshold, opt.MergeGap, opt.MinDur)
	spans = srSplitValleys(smoothed, opt.SampleFPS, spans, opt.ValleyRatio, opt.ValleyMin)
	if len(spans) == 0 {
		// Hold / small-motion signs must not vanish: the luka pona
		// round-trip showed half of single-sign videos segmenting to
		// nothing (energy under the auto-threshold floor, or spans
		// under min-dur). Fall back to one span over the activity
		// that is there; unknowns stay open as usual.
		if sp, ok := srFallbackSpan(smoothed); ok {
			spans = []srSpan{sp}
		}
	}

	var poseResult *srPoseResult
	if opt.Pose {
		var err error
		poseResult, err = srRunPose(video, spans, opt.SampleFPS, opt)
		if err != nil {
			return err
		}
	}

	sharp := make([]float64, len(frames))
	for i, f := range frames {
		sharp[i] = srSharpness(f, sw, sh)
	}

	if err := os.MkdirAll(outdir, 0755); err != nil {
		return err
	}
	manifest := srManifest{
		Tool:      "akvarelo signread",
		Source:    filepath.Base(video),
		Duration:  probe.Duration,
		Width:     probe.Width,
		Height:    probe.Height,
		SampleFPS: opt.SampleFPS,
		Params: map[string]interface{}{
			"threshold": threshold, "merge_gap": opt.MergeGap,
			"min_dur": opt.MinDur, "smooth_window": smoothWin,
			"valley_ratio": opt.ValleyRatio, "valley_min": opt.ValleyMin,
		},
		VerifyWith: "Feed manifest.json + contact-sheet.jpg to the verifying LLM or human — not the raw video. Work the unknowns list, not the video: fill each segment's draft fields from the stills/crops, mark each unknown resolved as you settle it, leave blank what the stills do not show. Unknowns are never silently filled; the unknowns_summary counts what remains. A signer validates before any gloss ships.",
	}
	if poseResult != nil {
		manifest.Params["pose_backend"] = poseResult.Backend.Name + " " + poseResult.Backend.Version
		manifest.Params["pose_licence"] = poseResult.Backend.Licence
		manifest.Params["pose_runtime_s"] = poseResult.RuntimeS
	}
	if len(fallbackSpecs) > 0 {
		manifest.Params["concepts"] = filepath.Base(opt.Concepts)
		manifest.Params["target_lang"] = canonicalSignLanguage(opt.TargetLang)
		manifest.Params["donor_lexicon"] = filepath.Base(opt.DonorLexicon)
		manifest.Params["fallback_native_threshold"] = srFallbackNativeThreshold
		manifest.Params["fallback_specs"] = len(fallbackSpecs)
	}
	var stillPaths, labels []string
	for i, sp := range spans {
		stillIdx := srPickStill(sharp, sp.A, sp.B)
		peakTime := float64(stillIdx) / opt.SampleFPS
		start := float64(sp.A) / opt.SampleFPS
		end := math.Min(float64(sp.B+1)/opt.SampleFPS, probe.Duration)
		cx, cy := srCentroid(frames, sw, sh, sp.A, sp.B)
		peak := 0.0
		for k := sp.A; k <= sp.B && k < len(smoothed); k++ {
			if smoothed[k] > peak {
				peak = smoothed[k]
			}
		}
		stillName := fmt.Sprintf("still-%03d.jpg", i+1)
		cropName := fmt.Sprintf("crop-%03d.jpg", i+1)
		if err := srExtractStill(video, peakTime, filepath.Join(outdir, stillName)); err != nil {
			return err
		}
		if err := srExtractCrop(video, peakTime, cx, cy, probe.Width, probe.Height, filepath.Join(outdir, cropName)); err != nil {
			return err
		}
		seg := srSegment{
			Index: i + 1, Start: round3(start), End: round3(end), Duration: round3(end - start),
			PeakTime: round3(peakTime), PeakEnergy: round4(peak),
			CentroidX: round3(cx), CentroidY: round3(cy),
			Still: stillName, Crop: cropName,
			Draft:    srDraft{Status: "unverified"},
			Unknowns: srSegmentUnknowns(end - start),
		}
		if poseResult != nil {
			ps := poseResult.Segments[i]
			kpName := fmt.Sprintf("keypoints-%03d.json", i+1)
			kpDoc := map[string]interface{}{
				"tool": "signread-pose", "backend": poseResult.Backend,
				"segment": ps.Index, "start": ps.Start, "end": ps.End,
				"hand_detection_rate": ps.HandDetectionRate,
				"pose_detection_rate": ps.PoseDetectionRate,
				"dominant_hand":       ps.DominantHand,
				"observed":            ps.Observed,
				"keypoints":           ps.Keypoints,
			}
			kpJSON, err := json.MarshalIndent(kpDoc, "", "  ")
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(outdir, kpName), append(kpJSON, '\n'), 0644); err != nil {
				return err
			}
			seg.Keypoints = kpName
			seg.Unknowns = srPoseUnknowns(seg.Unknowns, ps)
		}
		if candLex != nil || len(fallbackSpecs) > 0 || poseResult != nil {
			feats := srSegmentFeatures(frames, sw, sh, sp.A, sp.B, smoothed, opt.SampleFPS, cx, cy)
			feats.ObservedHandshape = opt.ObservedHandshape
			feats.ObservedMinor = opt.ObservedLocation
			if poseResult != nil {
				srApplyPose(&feats, poseResult.Segments[i])
			}
			seg.Features = &feats
			var native []srCandidate
			if candLex != nil {
				native = srScoreCandidates(feats, candLex, 10)
			}
			seg.Candidates = srAppendFallbackCandidates(feats, native, fallbackSpecs, canonicalSignLanguage(opt.TargetLang), 10)
			// Candidates narrow the gloss unknown; they do not resolve it.
			// Native and borrowed candidates are named distinctly:
			// a borrowed form is a donor sign standing in for a
			// documented gap, never a native entry.
			var glosses, borrowed []string
			for _, c := range seg.Candidates {
				if c.Fallback {
					borrowed = append(borrowed, fmt.Sprintf("%s (%s donor form for concept %s)",
						c.Token, fallbackDonorAcronym(c.DonorLanguage), c.Concept))
				} else {
					glosses = append(glosses, c.Gloss)
				}
			}
			for j := range seg.Unknowns {
				if seg.Unknowns[j].Field == "gloss" {
					if len(glosses) > 0 {
						seg.Unknowns[j].Detail += "; lexicon candidates (unvalidated, mechanical match on location/movement/repetition/frequency): " + strings.Join(glosses, ", ")
					}
					if len(borrowed) > 0 {
						seg.Unknowns[j].Detail += "; borrowed whole-sign fallback candidates below the native ones (not documented " +
							fallbackDonorAcronym(canonicalSignLanguage(opt.TargetLang)) +
							", donor forms for concept gaps, appended below native candidates; the ^fb: token is the explicit opt-in): " +
							strings.Join(borrowed, ", ")
					}
				}
			}
		}
		manifest.Segments = append(manifest.Segments, seg)
		stillPaths = append(stillPaths, filepath.Join(outdir, stillName))
		labels = append(labels, fmt.Sprintf("S%02d %.1f-%.1fs", i+1, start, end))
	}
	manifest.Unknowns = srSummariseUnknowns(manifest.Segments)
	if len(stillPaths) > 0 {
		if err := srContactSheet(stillPaths, labels, filepath.Join(outdir, "contact-sheet.jpg")); err != nil {
			return err
		}
	}
	// Energy curve, for tuning segmentation by eye.
	var eb strings.Builder
	eb.WriteString("time,energy,smoothed,threshold\n")
	for i := range energy {
		fmt.Fprintf(&eb, "%.2f,%.5f,%.5f,%.5f\n", float64(i)/opt.SampleFPS, energy[i], smoothed[i], threshold)
	}
	if err := os.WriteFile(filepath.Join(outdir, "energy.csv"), []byte(eb.String()), 0644); err != nil {
		return err
	}
	mj, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outdir, "manifest.json"), append(mj, '\n'), 0644); err != nil {
		return err
	}
	fmt.Printf("signread: %s (%.1fs, %dx%d) → %d segments (threshold %.4f), %d unresolved unknowns (%d for LLM verification, %d for signer validation) in %s\n",
		filepath.Base(video), probe.Duration, probe.Width, probe.Height, len(manifest.Segments), threshold,
		manifest.Unknowns.Total, manifest.Unknowns.ByStage["llm_verification"], manifest.Unknowns.ByStage["signer_validation"], outdir)
	for _, s := range manifest.Segments {
		fmt.Printf("  S%02d  %5.2f–%5.2fs  still %.2fs  centroid (%.2f, %.2f)\n",
			s.Index, s.Start, s.End, s.PeakTime, s.CentroidX, s.CentroidY)
	}
	return nil
}

func round3(f float64) float64 { return math.Round(f*1000) / 1000 }
func round4(f float64) float64 { return math.Round(f*10000) / 10000 }

// srFallbackSpan returns one span covering frames at >=25% of peak
// smoothed energy, for videos where threshold segmentation found
// nothing but motion exists. ok=false only for a truly static video.
func srFallbackSpan(energy []float64) (srSpan, bool) {
	peak := 0.0
	for _, e := range energy {
		if e > peak {
			peak = e
		}
	}
	if peak <= 0 {
		return srSpan{}, false
	}
	a, b := -1, -1
	for i, e := range energy {
		if e >= 0.25*peak {
			if a < 0 {
				a = i
			}
			b = i
		}
	}
	if a < 0 {
		return srSpan{}, false
	}
	return srSpan{A: a, B: b}, true
}
