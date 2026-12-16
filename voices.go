package main

// Esperanto speech synthesis via espeak-ng.
//
// espeak-ng ships a native Esperanto voice (`-v eo`) with correct phonemes
// and correct penultimate stress — it is not a transliteration hack, it has
// its own letter-to-phoneme rules. What it lacks is prosody: no phrase
// melody, no emotional contour. It costs nothing to run, so it is the
// baseline voice track.
//
// Character voices come from espeak's variant system (`-v eo+m3`), which
// composes with the Esperanto phoneme set: 100+ variants ship with
// espeak-ng, tuned further per speaker with speed/pitch/amplitude/word-gap.
//
// Audio is the timing authority. Scene JSONs carry *authored* subtitle
// durations (someone's estimate of how long a line takes); the synthesized
// line has a real one. `voices --fit` writes the real numbers back so the
// animation is laid out around speech that actually exists, rather than
// time-stretching speech to fit a guess.

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// VoiceSpec is one character's voice. Voice is the espeak variant name only;
// Lang is the espeak language it decorates, so the full espeak voice string
// is Lang + "+" + Voice. An empty Voice means the plain language voice.
//
// Lang defaults to Esperanto, which is what this film is in. It exists
// because the pipeline turned out to be useful for things that are not this
// film, and a speech track hardcoded to one language is the only part of it
// that was ever language-specific. A per-speaker Lang also lets one character
// answer in another language, which the novel may yet want.
//
// Instruct/Ref/RefText are for neural engines (see voiceengine.go) and are
// ignored by espeak: Instruct describes a voice in words ("male, elderly,
// low pitch"), Ref/RefText clone one from a reference clip.
type VoiceSpec struct {
	Voice     string `json:"voice"`
	Lang      string `json:"lang,omitempty"` // espeak language code; default "eo"
	Speed     int    `json:"speed"`          // words per minute (espeak -s), default 160
	Pitch     int    `json:"pitch"`          // 0-99 (espeak -p), default 50
	Amplitude int    `json:"amplitude"`      // 0-200 (espeak -a), default 100
	Gap       int    `json:"gap"`            // word gap in 10ms units (espeak -g)
	Instruct  string `json:"instruct,omitempty"`
	Ref       string `json:"ref,omitempty"`
	RefText   string `json:"ref_text,omitempty"`
	Filter    string `json:"filter,omitempty"` // preset (radio|phone|reverb|warm|bright) or ffmpeg -af chain
	Note      string `json:"note,omitempty"`
}

// VoiceConfig maps speaker IDs to voices. Narrator covers subtitles with
// no speaker attribution; Default covers speakers with no entry.
//
// Engine selects the backend: "espeak" (default) or "command". EngineName
// labels a "command" engine in output and in the cache key, so two models
// behind the same script path do not share cached lines. Workers and Batch
// tune a "command" engine's throughput — see voiceengine.go.
type VoiceConfig struct {
	// Lang is the default espeak language for every voice in this project.
	// A VoiceSpec may override it.
	Lang string `json:"lang,omitempty"`

	Engine     string   `json:"engine,omitempty"`
	EngineName string   `json:"engine_name,omitempty"`
	Command    []string `json:"command,omitempty"`
	SampleRate int      `json:"sample_rate,omitempty"`
	Workers    int      `json:"workers,omitempty"`
	Batch      int      `json:"batch,omitempty"`

	// Ceilings on inherited silence, in seconds; 0 means no ceiling.
	//
	// Authored subtitle timings are estimates made before any speech existed,
	// and the pauses between them were estimated the same way. Most are beats
	// worth keeping — the silence before a punchline is pacing — but a few run
	// to six or seven seconds, which reads as the film having stalled rather
	// than as a pause. Capping keeps the short beats exactly as authored and
	// only trims the outliers.
	// Bed is an ambient track laid under the whole episode: room tone, not
	// music. Relative to the project directory. BedGainDB is how far down it
	// sits (negative dB; -26 is a sensible starting point) and BedDuck
	// sidechains it to the narration so it steps back under speech rather
	// than competing with it.
	Bed       string  `json:"bed,omitempty"`
	BedGainDB float64 `json:"bed_gain_db,omitempty"`
	BedDuck   bool    `json:"bed_duck,omitempty"`

	MaxGap   float64              `json:"max_gap_seconds,omitempty"`
	MaxTail  float64              `json:"max_tail_seconds,omitempty"`
	Narrator VoiceSpec            `json:"narrator"`
	Default  VoiceSpec            `json:"default"`
	Speakers map[string]VoiceSpec `json:"speakers"`
}

// lang is the espeak language for this voice, defaulting to Esperanto.
func (s VoiceSpec) lang() string {
	if s.Lang != "" {
		return s.Lang
	}
	return "eo"
}

func (s VoiceSpec) args(text string, outFile string) []string {
	voice := s.lang()
	if s.Voice != "" {
		voice = voice + "+" + s.Voice
	}
	a := []string{"-v", voice}
	if s.Speed > 0 {
		a = append(a, "-s", strconv.Itoa(s.Speed))
	}
	if s.Pitch > 0 {
		a = append(a, "-p", strconv.Itoa(s.Pitch))
	}
	if s.Amplitude > 0 {
		a = append(a, "-a", strconv.Itoa(s.Amplitude))
	}
	if s.Gap > 0 {
		a = append(a, "-g", strconv.Itoa(s.Gap))
	}
	return append(a, "-w", outFile, text)
}

// rejectUnknownFlag guards the name argument of episode/video/voices.
// An unrecognized --flag would otherwise be taken for an episode name, and
// a name that matches no scene prefix makes the loader fall back to loading
// *every* scene in the project — so a typo silently starts rendering the
// whole series as one episode instead of failing.
func rejectUnknownFlag(arg string) {
	if strings.HasPrefix(arg, "-") {
		log.Fatalf("unknown flag: %s", arg)
	}
}

// isNoVoicesFlag recognizes the render-silent flag. The Esperanto spelling
// keeps its circumflex — "voĉoj" is the word; "vocoj" is not, and this is
// not the project to write it that way. The x-system form is accepted too,
// since it survives shells and keyboards that the hat does not.
func isNoVoicesFlag(arg string) bool {
	switch arg {
	case "--no-voices", "--voiceless", "--sen-voĉoj", "--sen-vocxoj":
		return true
	}
	return false
}

// normalizeSpeaker strips the scene-number suffix the fountain parser
// appends when the same character speaks in several scenes (ana7, bob5,
// dog6). Without this the same character would draw a different voice
// in every scene.
func normalizeSpeaker(id string) string {
	return strings.TrimRight(id, "0123456789")
}

// defaultVoiceConfig is the starting cast written to a new project's
// voices.json: a narrator, a default, and a few example speakers to
// copy from. Recast by editing voices.json; speaker keys are character
// ids (lower case, scene-number suffix stripped).
func defaultVoiceConfig() VoiceConfig {
	return VoiceConfig{
		Narrator: VoiceSpec{Voice: "m3", Speed: 148, Pitch: 30, Gap: 2,
			Instruct: "male, elderly, low pitch", Note: "calm storyteller"},
		Default: VoiceSpec{Voice: "m1", Speed: 160, Pitch: 50, Instruct: "male, middle-aged, moderate pitch"},
		Speakers: map[string]VoiceSpec{
			"ana":   {Voice: "f2", Speed: 162, Pitch: 62, Instruct: "female, young adult, high pitch"},
			"bob":   {Voice: "m5", Speed: 158, Pitch: 38, Instruct: "male, middle-aged, low pitch"},
			"kid":   {Voice: "m8", Speed: 172, Pitch: 66, Instruct: "male, teenager, high pitch"},
			"elder": {Voice: "grandpa", Speed: 142, Pitch: 26, Gap: 3, Instruct: "male, elderly, very low pitch", Note: "slow and dry"},
			// Not "whisper": that instruct returns broadband hiss rather than
			// a voice — 21% of its energy above 6 kHz, against under 2% for
			// every usable clip. Squeaky suits a small animal better anyway.
			"dog": {Voice: "whisper", Speed: 170, Pitch: 80, Instruct: "child, very high pitch", Note: "a small animal that rarely speaks"},
		},
	}
}

func loadVoiceConfig(projectDir string) (VoiceConfig, string, error) {
	path := filepath.Join(projectDir, "voices.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		cfg := defaultVoiceConfig()
		out, _ := json.MarshalIndent(cfg, "", "  ")
		if err := os.WriteFile(path, append(out, '\n'), 0644); err != nil {
			return cfg, path, err
		}
		fmt.Printf("Created %s (edit to recast)\n", path)
		return cfg, path, nil
	}
	if err != nil {
		return VoiceConfig{}, path, err
	}
	var cfg VoiceConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, path, fmt.Errorf("parsing %s: %w", path, err)
	}
	cfg.applyLang()
	return cfg, path, nil
}

// applyLang pushes the project language down into every voice that has not
// named one of its own, so the rest of the pipeline only ever reads the spec.
func (c *VoiceConfig) applyLang() {
	if c.Lang == "" {
		return
	}
	fill := func(s *VoiceSpec) {
		if s.Lang == "" {
			s.Lang = c.Lang
		}
	}
	fill(&c.Narrator)
	fill(&c.Default)
	for id, s := range c.Speakers {
		fill(&s)
		c.Speakers[id] = s
	}
}

func (c VoiceConfig) specFor(speaker string) VoiceSpec {
	if speaker == "" {
		return c.Narrator
	}
	if s, ok := c.Speakers[normalizeSpeaker(speaker)]; ok {
		return s
	}
	return c.Default
}

// sceneFile pairs a parsed scene with the path it came from, so --fit can
// write measured durations back to the right file.
type sceneFile struct {
	Scene Scene
	Path  string
}

func loadSceneFilesWithPaths(scenesDir, name string) ([]sceneFile, error) {
	entries, err := os.ReadDir(scenesDir)
	if err != nil {
		return nil, err
	}
	var names, matching []string
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".json" {
			names = append(names, e.Name())
			if strings.HasPrefix(e.Name(), name+"-") {
				matching = append(matching, e.Name())
			}
		}
	}
	if len(matching) > 0 {
		names = matching
	}
	sort.Strings(names)

	var out []sceneFile
	for _, n := range names {
		p := filepath.Join(scenesDir, n)
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var s Scene
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", n, err)
		}
		out = append(out, sceneFile{Scene: s, Path: p})
	}
	return out, nil
}

func audioDuration(path string) (float64, error) {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-show_entries", "format=duration", "-of", "csv=p=0", path).Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe %s: %w", filepath.Base(path), err)
	}
	return strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
}

// synthLine renders one line, reusing the cached WAV when the text, voice
// settings and engine are unchanged.
func synthLine(eng VoiceEngine, spec VoiceSpec, text, cacheDir string) (string, float64, error) {
	out := filepath.Join(cacheDir, lineKey(eng, spec, text)+".wav")
	if _, err := os.Stat(out); err != nil {
		if err := eng.Synth(spec, text, out); err != nil {
			return "", 0, err
		}
		if spec.Filter != "" {
			if err := applyVoiceFilter(out, spec.Filter, eng.SampleRate()); err != nil {
				os.Remove(out)
				return "", 0, err
			}
		}
	}
	d, err := audioDuration(out)
	return out, d, err
}

// silenceFile makes a padding clip of the given length, matching the engine's
// output format (mono at its own rate) so the pieces concatenate cleanly. It
// returns the clip's *actual* length, which is the request rounded to a
// whole millisecond — the caller advances its cursor by that rather than
// by the request, so the bookkeeping cannot drift away from the audio.
func silenceFile(sec float64, rate int, cacheDir string) (string, float64, error) {
	ms := int(sec*1000 + 0.5)
	actual := float64(ms) / 1000.0
	out := filepath.Join(cacheDir, fmt.Sprintf("sil-%d-%dms.wav", rate, ms))
	if _, err := os.Stat(out); err == nil {
		return out, actual, nil
	}
	cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error",
		"-f", "lavfi", "-i", fmt.Sprintf("anullsrc=r=%d:cl=mono", rate),
		"-t", fmt.Sprintf("%.3f", actual),
		"-c:a", "pcm_s16le", out)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return "", 0, fmt.Errorf("ffmpeg silence: %v: %s", err, msg)
	}
	return out, actual, nil
}

// VoicePlan is an episode's speech laid out in time: the segments that make
// up the track, and copies of the scenes adjusted so the picture matches it.
// Nothing here is written into the project — the caller decides what, if
// anything, to persist.
type VoicePlan struct {
	Scenes    []Scene
	Segments  []string
	Lines     int
	Unvoiced  int
	Stretched int
	Missing   []string
	SpokenSec float64
	AddedSec  float64
	Trimmed   float64 // silence removed by max_gap_seconds / max_tail_seconds
}

// prefetchLines gives a batch-capable engine the whole episode at once, before
// the layout pass walks it line by line. Everything it produces lands in the
// cache, so the layout pass then finds each line already there and the two
// stay in one order: nothing about the timing depends on this having run.
//
// Only uncached lines are offered, and duplicates are collapsed — the same
// line said twice by the same character is one job, and both readings of it
// are the same file. For engines with nothing to batch (espeak) this returns
// immediately and synthesis happens in the layout pass exactly as before.
func prefetchLines(eng VoiceEngine, cfg VoiceConfig, files []sceneFile, cacheDir string) error {
	batcher, ok := eng.(BatchEngine)
	if !ok {
		return nil
	}
	var jobs []SynthJob
	seen := map[string]bool{}
	for i := range files {
		for _, sub := range files[i].Scene.Subtitles {
			text := strings.TrimSpace(sub.Spoken())
			if text == "" {
				continue
			}
			spec := cfg.specFor(sub.Speaker)
			out := filepath.Join(cacheDir, lineKey(eng, spec, text)+".wav")
			if seen[out] {
				continue
			}
			seen[out] = true
			if _, err := os.Stat(out); err == nil {
				continue
			}
			jobs = append(jobs, SynthJob{Spec: spec, Text: text, Out: out})
		}
	}
	if len(jobs) == 0 {
		return nil
	}
	fmt.Printf("  voices (%s): synthesizing %d line(s)…\n", eng.Name(), len(jobs))
	if err := batcher.SynthBatch(jobs); err != nil {
		return err
	}
	for _, j := range jobs {
		if j.Spec.Filter != "" {
			if err := applyVoiceFilter(j.Out, j.Spec.Filter, eng.SampleRate()); err != nil {
				os.Remove(j.Out)
				return err
			}
		}
	}
	return nil
}

// buildVoicePlan synthesizes every line, then lays the episode out around
// the result. Speech is the authority: a line occupies exactly as long as it
// takes to say, while the pause *between* lines is carried over from the
// authored timing — so the beats survive even as the slots stretch.
//
// Segments run end to end (silence, line, silence, ...) rather than being
// mixed, which keeps the ffmpeg graph flat no matter how many lines an
// episode has.
func buildVoicePlan(eng VoiceEngine, cfg VoiceConfig, files []sceneFile, cacheDir string) (*VoicePlan, error) {
	plan := &VoicePlan{}
	casted := map[string]bool{}
	rate := eng.SampleRate()

	if err := prefetchLines(eng, cfg, files, cacheDir); err != nil {
		return nil, err
	}

	for i := range files {
		scene := files[i].Scene // struct copy — the caller's scenes stay intact
		subs := append([]Sub(nil), scene.Subtitles...)
		sort.SliceStable(subs, func(a, b int) bool { return subs[a].Time < subs[b].Time })

		cursor := 0.0      // position on the finished track, within this scene
		authoredEnd := 0.0 // where the previous line ended, as authored
		spokenHere := 0    // lines actually spoken in this scene
		for j := range subs {
			sub := &subs[j]
			text := strings.TrimSpace(sub.Spoken())
			if text == "" {
				continue
			}
			// The pause *between* lines is the authored pacing — a beat
			// before a reply, the silence left before a punchline. Derive
			// the gap from the authored geometry, never from the running
			// cursor: once a line overruns, the cursor is already past the
			// next line's authored start, and measuring from it would
			// silently swallow the pause.
			gap := sub.Time - authoredEnd
			if gap < 0 {
				gap = 0 // authored lines overlapped — run them back to back
			}
			if cfg.MaxGap > 0 && gap > cfg.MaxGap {
				plan.Trimmed += gap - cfg.MaxGap
				gap = cfg.MaxGap
			}
			authoredEnd = sub.Time + sub.Duration

			spec := cfg.specFor(sub.Speaker)
			if sub.Speaker == "" {
				plan.Unvoiced++
			} else {
				id := normalizeSpeaker(sub.Speaker)
				_, known := cfg.Speakers[id]
				casted[id] = known
			}

			wav, dur, err := synthLine(eng, spec, text, cacheDir)
			if err != nil {
				return nil, fmt.Errorf("scene %s line %d: %w", scene.ID, j, err)
			}

			if gap > 0.0005 {
				sil, actual, err := silenceFile(gap, rate, cacheDir)
				if err != nil {
					return nil, err
				}
				plan.Segments = append(plan.Segments, sil)
				cursor += actual
			}
			plan.Segments = append(plan.Segments, wav)
			sub.Time = cursor
			sub.Duration = dur
			cursor += dur
			plan.SpokenSec += dur
			plan.Lines++
			spokenHere++
		}

		// Pad out to the scene's declared length so audio and animation stay
		// aligned from one scene to the next.
		if tail := scene.DurationSeconds - cursor; tail > 0.0005 {
			// A scene with no dialogue is not padding — it *is* its duration.
			// The proverb title cards between chapters are exactly this, and
			// trimming them would cut the card off mid-read.
			if cfg.MaxTail > 0 && spokenHere > 0 && tail > cfg.MaxTail {
				plan.Trimmed += tail - cfg.MaxTail
				tail = cfg.MaxTail
			}
			sil, actual, err := silenceFile(tail, rate, cacheDir)
			if err != nil {
				return nil, err
			}
			plan.Segments = append(plan.Segments, sil)
			cursor += actual
		}

		scene.Subtitles = subs
		// The scene now runs for as long as its audio does, in either
		// direction: speech that overran stretches it, and a trimmed tail
		// shortens it. Either way the keyframes are rescaled to match, or the
		// picture would drift out of step with the track.
		if math.Abs(cursor-scene.DurationSeconds) > 0.0005 {
			if cursor > scene.DurationSeconds {
				plan.AddedSec += cursor - scene.DurationSeconds
			}
			// Stretching a scene without touching its element keyframes
			// would leave the animation finishing early and the picture
			// frozen on its last pose for the remainder (elementAt holds
			// the final keyframe). Scale the keyframe times by the same
			// factor so entrances, exits and business keep their position
			// in the scene. fade_in/fade_out and pan are derived from
			// duration_seconds and follow on their own.
			if scene.DurationSeconds > 0 {
				f := cursor / scene.DurationSeconds
				elems := make([]Element, len(scene.Elements))
				copy(elems, scene.Elements)
				for ei := range elems {
					kfs := make([]Keyframe, len(elems[ei].Keyframes))
					copy(kfs, elems[ei].Keyframes)
					for ki := range kfs {
						kfs[ki].Time *= f
					}
					elems[ei].Keyframes = kfs
				}
				scene.Elements = elems
				if len(scene.Camera) > 0 {
					cams := make([]CameraKey, len(scene.Camera))
					copy(cams, scene.Camera)
					for ci := range cams {
						cams[ci].Time *= f
					}
					scene.Camera = cams
				}
				if len(scene.SFX) > 0 {
					cues := make([]SFXCue, len(scene.SFX))
					copy(cues, scene.SFX)
					for si := range cues {
						cues[si].Time *= f
					}
					scene.SFX = cues
				}
				plan.Stretched++
			}
			scene.DurationSeconds = cursor
		}
		plan.Scenes = append(plan.Scenes, scene)
	}

	for id, known := range casted {
		if !known {
			plan.Missing = append(plan.Missing, id)
		}
	}
	sort.Strings(plan.Missing)
	return plan, nil
}

// writeVoiceTrack concatenates the plan's segments into output/<name>.wav.
func writeVoiceTrack(plan *VoicePlan, rate int, cacheDir, outputDir, name string) (string, float64, error) {
	if len(plan.Segments) == 0 {
		return "", 0, fmt.Errorf("no dialogue to synthesize")
	}
	listPath := filepath.Join(cacheDir, name+"-concat.txt")
	var list strings.Builder
	for _, s := range plan.Segments {
		abs, _ := filepath.Abs(s)
		list.WriteString("file '" + strings.ReplaceAll(abs, "'", `'\''`) + "'\n")
	}
	if err := os.WriteFile(listPath, []byte(list.String()), 0644); err != nil {
		return "", 0, err
	}
	outFile := filepath.Join(outputDir, name+".wav")
	cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error",
		"-f", "concat", "-safe", "0", "-i", listPath,
		"-c:a", "pcm_s16le", "-ar", strconv.Itoa(rate), "-ac", "1", outFile)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return "", 0, fmt.Errorf("ffmpeg concat: %v: %s", err, msg)
	}
	total, err := audioDuration(outFile)
	return outFile, total, err
}

// voicedEpisode is the front door for `episode` and `video`: it synthesizes
// the speech, writes the track, and hands back scenes already timed to it.
//
// This is why there is no separate fitting step — measuring comes first and
// the picture is built around the result, in one pass, without rewriting
// anything in the project. When speech is unavailable (no espeak-ng, no
// dialogue, or --no-voices) it returns the authored scenes and an empty
// track path, and the caller renders silent exactly as before.
func voicedEpisode(name, projectDir, scenesDir, outputDir string, files []sceneFile, skip bool) ([]Scene, string, error) {
	authored := make([]Scene, len(files))
	for i := range files {
		authored[i] = files[i].Scene
	}
	if skip {
		return authored, "", nil
	}
	cfg, _, err := loadVoiceConfig(projectDir)
	if err != nil {
		return nil, "", err
	}
	eng, err := newVoiceEngine(cfg, projectDir)
	if err != nil {
		return nil, "", err
	}
	if err := eng.Available(); err != nil {
		fmt.Printf("  Note: %v — rendering silent, authored timings\n", err)
		return authored, "", nil
	}
	defer closeEngine(eng)
	cacheDir := filepath.Join(projectDir, "audio", "lines")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return nil, "", err
	}
	plan, err := buildVoicePlan(eng, cfg, files, cacheDir)
	if err != nil {
		return nil, "", err
	}
	if plan.Lines == 0 {
		return authored, "", nil
	}
	track, _, err := writeVoiceTrack(plan, eng.SampleRate(), cacheDir, outputDir, name)
	if err != nil {
		return nil, "", err
	}
	fmt.Printf("  voices (%s): %d lines, %.0fs spoken", eng.Name(), plan.Lines, plan.SpokenSec)
	if plan.AddedSec > 0.05 {
		fmt.Printf(", +%.0fs to fit speech (%d scene(s) rescaled)", plan.AddedSec, plan.Stretched)
	}
	fmt.Println()
	if len(plan.Missing) > 0 {
		fmt.Printf("  voices: %d speaker(s) on the default voice (add to voices.json): %s\n",
			len(plan.Missing), strings.Join(plan.Missing, ", "))
	}
	return plan.Scenes, track, nil
}

// synthesizeEpisode is the standalone `voices` command: build the track and
// report on it. With persist, the fitted timings are also written back into
// the scene JSONs — not needed for rendering (episode/video compute them
// each run), but useful when the scene files themselves are the handoff,
// e.g. into Glaxnimate.
func synthesizeEpisode(name, projectDir, scenesDir, outputDir string, persist bool) error {
	cfg, cfgPath, err := loadVoiceConfig(projectDir)
	if err != nil {
		return err
	}
	eng, err := newVoiceEngine(cfg, projectDir)
	if err != nil {
		return err
	}
	if err := eng.Available(); err != nil {
		return err
	}
	defer closeEngine(eng)
	files, err := loadSceneFilesWithPaths(scenesDir, name)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no scenes for %s in %s", name, scenesDir)
	}
	cacheDir := filepath.Join(projectDir, "audio", "lines")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return err
	}
	plan, err := buildVoicePlan(eng, cfg, files, cacheDir)
	if err != nil {
		return err
	}
	outFile, total, err := writeVoiceTrack(plan, eng.SampleRate(), cacheDir, outputDir, name)
	if err != nil {
		return err
	}

	fmt.Printf("Voices: %s (%s)\n", outFile, eng.Name())
	fmt.Printf("  %d lines, %.0fs spoken, %.0fs total\n", plan.Lines, plan.SpokenSec, total)
	if plan.Unvoiced > 0 {
		fmt.Printf("  %d unattributed line(s) → narrator voice\n", plan.Unvoiced)
	}
	if len(plan.Missing) > 0 {
		fmt.Printf("  %d speaker(s) on the default voice (add to %s): %s\n",
			len(plan.Missing), filepath.Base(cfgPath), strings.Join(plan.Missing, ", "))
	}
	if plan.AddedSec > 0.05 {
		fmt.Printf("  +%.1fs of speech beyond the authored timings (%d scene(s) rescaled)\n",
			plan.AddedSec, plan.Stretched)
		if !persist {
			fmt.Printf("  `episode` and `video` apply this automatically — --fit only if you\n")
			fmt.Printf("  want it written into the scene JSONs as well\n")
		}
	}
	if persist {
		for i := range plan.Scenes {
			out, err := json.MarshalIndent(plan.Scenes[i], "", "  ")
			if err != nil {
				return err
			}
			if err := os.WriteFile(files[i].Path, append(out, '\n'), 0644); err != nil {
				return err
			}
		}
		fmt.Printf("  wrote fitted timings into %d scene file(s)\n", len(files))
	}
	return nil
}
