package main

// Speech backends.
//
// espeak-ng is the baseline (see the note at the top of voices.go) and stays
// the default: it is instant, deterministic, needs nothing installed, and its
// flatness is on-brand. But it is not the only way to say an Esperanto line,
// and the rest of the voice pipeline — the cache, the timing, the fitting —
// never cared how the WAV was produced. So the synthesis step is a plug:
//
//	espeak   built in, 22050 Hz, character voices via espeak variants
//	command  hands each line to an external program (a neural TTS behind a
//	         script) over a JSON request on stdin
//
// The `command` engine deliberately knows nothing about any particular model.
// Trying a different one is a `command` line in voices.json plus a script that
// writes a WAV — no Go changes. tools/tts/omnivoice.py is the first such
// script; docs/PIPELINE.md has the protocol.

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// engineOverride is set by --engine=NAME and wins over voices.json. It exists
// for A/B-ing the same episode through two backends without editing config.
var engineOverride string

// VoiceEngine turns one line of text into one WAV file.
type VoiceEngine interface {
	// Name is what shows up in messages and in the cache key namespace.
	Name() string
	// Available reports whether the engine can run right now — missing
	// binary, missing script. Checked once before an episode starts, so a
	// broken engine fails immediately rather than on line 400.
	Available() error
	// SampleRate is the rate of the WAVs it writes. The silence padding and
	// the concatenated track follow it, so the pieces splice without resampling.
	SampleRate() int
	// Synth writes the line to outFile.
	Synth(spec VoiceSpec, text, outFile string) error
	// Fingerprint is the engine-specific half of the cache key: everything
	// about the voice that changes the audio. Text is added by the caller.
	Fingerprint(spec VoiceSpec) string
}

// SynthJob is one line waiting to be spoken.
type SynthJob struct {
	Spec VoiceSpec
	Text string
	Out  string
}

// BatchEngine is an engine that would rather be handed the whole episode at
// once. espeak does not implement it — it is already faster than real time and
// has nothing to gain. A neural engine has two things to gain: several lines
// in one forward pass (bigger matmuls keep the CPU busier than one line at a
// time does) and several workers running at once. buildVoicePlan collects
// every uncached line up front and offers them here before laying anything out.
type BatchEngine interface {
	VoiceEngine
	SynthBatch(jobs []SynthJob) error
}

// newVoiceEngine builds the engine named by --engine, else by voices.json,
// else espeak. Relative paths in the config resolve against the project dir
// so a config is portable between checkouts.
func newVoiceEngine(cfg VoiceConfig, projectDir string) (VoiceEngine, error) {
	name := cfg.Engine
	if engineOverride != "" {
		name = engineOverride
	}
	switch name {
	case "", "espeak", "espeak-ng":
		return espeakEngine{}, nil
	case "command":
		if len(cfg.Command) == 0 {
			return nil, fmt.Errorf(`engine "command" needs a "command" array in voices.json`)
		}
		// argv is passed through untouched: like lua/ and projects/, a
		// relative path in it is relative to where akvarelo was run, which is the
		// repo root. Only `ref` clips resolve against the project, because
		// those are cast data belonging to that project.
		argv := append([]string(nil), cfg.Command...)
		rate := cfg.SampleRate
		if rate == 0 {
			rate = 24000 // what most neural vocoders emit
		}
		workers := cfg.Workers
		if workers < 1 {
			workers = 1
		}
		batch := cfg.Batch
		if batch < 1 {
			batch = 1
		}
		return &cmdEngine{
			argv: argv, rate: rate, dir: projectDir, label: cfg.EngineName,
			workers: make([]*cmdWorker, workers), batch: batch,
		}, nil
	}
	return nil, fmt.Errorf("unknown voice engine %q (want espeak or command)", name)
}

// lineKey fingerprints (text, voice, engine) so a re-run only re-synthesizes
// what actually changed. Dialogue is frozen, so after the first pass this is
// a cache hit for everything — which is what makes a slow neural engine
// tolerable: you pay once per line, ever.
func lineKey(eng VoiceEngine, spec VoiceSpec, text string) string {
	fp := eng.Fingerprint(spec)
	if spec.Filter != "" {
		fp += "|fx=" + spec.Filter
	}
	h := sha256.Sum256([]byte(text + "|" + fp))
	return fmt.Sprintf("%x", h[:8])
}

// --- espeak-ng -------------------------------------------------------------

type espeakEngine struct{}

func (espeakEngine) Name() string    { return "espeak" }
func (espeakEngine) SampleRate() int { return 22050 }

func (espeakEngine) Available() error {
	if _, err := exec.LookPath("espeak-ng"); err != nil {
		return fmt.Errorf("espeak-ng not found on PATH")
	}
	return nil
}

// Fingerprint keeps the exact field order the pre-engine code hashed, so an
// existing audio/lines cache survives this refactor untouched.
func (espeakEngine) Fingerprint(s VoiceSpec) string {
	key := fmt.Sprintf("%s|%d|%d|%d|%d", s.Voice, s.Speed, s.Pitch, s.Amplitude, s.Gap)
	// Esperanto keys stay byte-identical, so the film's existing cache is
	// untouched; only a project that names another language gets a new
	// namespace, which it must, or it would be served Esperanto audio.
	if l := s.lang(); l != "eo" {
		key += "|" + l
	}
	return key
}

func (espeakEngine) Synth(spec VoiceSpec, text, outFile string) error {
	cmd := exec.Command("espeak-ng", spec.args(text, outFile)...)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("espeak-ng: %v: %s", err, msg)
	}
	return nil
}

// --- external command ------------------------------------------------------

// cmdEngine drives one long-lived worker process: a JSON request per line in,
// a JSON reply per line out. Not a process per line — a neural model spends
// tens of seconds loading weights, and paying that per line of dialogue would
// cost more than the synthesis. The worker starts on the first line that is
// not already cached, so a fully cached episode never loads a model at all.
//
// Requests are JSON rather than argv because dialogue is full of quotes,
// apostrophes and circumflexes, and none of that should have to survive a
// shell.
type cmdEngine struct {
	argv  []string
	rate  int
	dir   string
	label string

	// One worker is the simple case. More than one trades memory (a model
	// per worker) for throughput, which is worth it when a single stream
	// leaves most of the CPU idle. batch is how many lines go into one
	// request; the script decides whether it can do anything clever with them.
	workers []*cmdWorker
	batch   int
	mu      sync.Mutex        // guards lazy worker creation and refs
	refs    map[string]string // reference clip path -> content digest
}

// cmdWorker is one process. Its mutex serializes the request/reply exchange:
// the protocol is a stream, so two callers must not interleave on it.
type cmdWorker struct {
	mu   sync.Mutex
	proc *exec.Cmd
	in   io.WriteCloser
	out  *bufio.Reader
}

func (e *cmdEngine) Name() string {
	if e.label != "" {
		return e.label
	}
	return filepath.Base(e.argv[0])
}

func (e *cmdEngine) SampleRate() int { return e.rate }

func (e *cmdEngine) Available() error {
	prog := e.argv[0]
	if strings.ContainsRune(prog, filepath.Separator) {
		return nil // a path — let the run report a missing file
	}
	if _, err := exec.LookPath(prog); err != nil {
		return fmt.Errorf("%s not found on PATH", prog)
	}
	return nil
}

// synthRequest is the protocol. Fields a given backend does not understand
// are simply ignored by it — the script decides what it can honour.
type synthRequest struct {
	Text       string  `json:"text"`
	Out        string  `json:"out"`
	Voice      string  `json:"voice,omitempty"`
	Instruct   string  `json:"instruct,omitempty"`
	Ref        string  `json:"ref,omitempty"`
	RefText    string  `json:"ref_text,omitempty"`
	Speed      float64 `json:"speed,omitempty"`
	SampleRate int     `json:"sample_rate"`
}

func (e *cmdEngine) Fingerprint(s VoiceSpec) string {
	// The label, not the argv: the same model reached by a different path is
	// still the same model, and re-synthesizing hours of dialogue because a
	// script moved would be a bad trade.
	//
	// The reference clip goes in by *content*, not by path. Recasting a part
	// (tools/tts/cast.py --pick) replaces assets/voices/<id>.wav in place, so
	// the path is identical before and after and a path-based key would serve
	// that character's old voice out of the cache forever.
	key := fmt.Sprintf("%s|%s|%s|%s|%s|%d",
		e.Name(), s.Voice, s.Instruct, e.refHash(s.Ref), s.RefText, s.Speed)
	if l := s.lang(); l != "eo" {
		key += "|" + l
	}
	return key
}

// refHash digests a reference clip, memoized per path — a cast is a few dozen
// clips read once, not once per line.
func (e *cmdEngine) refHash(ref string) string {
	if ref == "" {
		return ""
	}
	path := ref
	if !filepath.IsAbs(path) {
		path = filepath.Join(e.dir, path)
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if e.refs == nil {
		e.refs = map[string]string{}
	}
	if h, ok := e.refs[path]; ok {
		return h
	}
	// A missing clip hashes to its path: the synthesis will fail and say so,
	// which is more use than a cache key that silently means nothing.
	h := ref
	if data, err := os.ReadFile(path); err == nil {
		sum := sha256.Sum256(data)
		h = fmt.Sprintf("%x", sum[:8])
	}
	e.refs[path] = h
	return h
}

// synthReply is what the worker writes back, one line per request. Results
// carries one entry per item of a batch, in the order they were sent; a
// single-item request may answer with the bare ok/error instead.
type synthReply struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Results []struct {
		OK    bool   `json:"ok"`
		Error string `json:"error,omitempty"`
	} `json:"results,omitempty"`
}

func (e *cmdEngine) request(spec VoiceSpec, text, outFile string) synthRequest {
	ref := spec.Ref
	if ref != "" && !filepath.IsAbs(ref) {
		ref = filepath.Join(e.dir, ref)
	}
	return synthRequest{
		Text:       text,
		Out:        outFile,
		Voice:      spec.Voice,
		Instruct:   spec.Instruct,
		Ref:        ref,
		RefText:    spec.RefText,
		Speed:      espeakSpeedToFactor(spec.Speed),
		SampleRate: e.rate,
	}
}

func (e *cmdEngine) Synth(spec VoiceSpec, text, outFile string) error {
	return e.SynthBatch([]SynthJob{{Spec: spec, Text: text, Out: outFile}})
}

// SynthBatch deals the jobs round-robin across the workers and runs them at
// once. Round-robin rather than contiguous chunks because line length varies
// a lot — a chunk of the narrator's paragraphs would finish long after a
// chunk of one-word replies, and the run is only as fast as its slowest worker.
func (e *cmdEngine) SynthBatch(jobs []SynthJob) error {
	if len(jobs) == 0 {
		return nil
	}
	n := len(e.workers)
	if n > len(jobs) {
		n = len(jobs) // no sense loading a model that gets nothing to say
	}
	lanes := make([][]SynthJob, n)
	for i, j := range jobs {
		lanes[i%n] = append(lanes[i%n], j)
	}

	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = e.runLane(i, lanes[i])
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// runLane feeds one worker its share, e.batch lines per request.
func (e *cmdEngine) runLane(i int, jobs []SynthJob) error {
	w, err := e.worker(i)
	if err != nil {
		return err
	}
	for start := 0; start < len(jobs); start += e.batch {
		end := start + e.batch
		if end > len(jobs) {
			end = len(jobs)
		}
		chunk := jobs[start:end]
		reqs := make([]synthRequest, len(chunk))
		for k, j := range chunk {
			reqs[k] = e.request(j.Spec, j.Text, j.Out)
		}
		if err := e.exchange(w, reqs); err != nil {
			return err
		}
	}
	return nil
}

// exchange writes one request line and reads one reply line. A batch of one is
// sent as a bare request object so a script that only implements the simple
// form still works; anything longer is wrapped in {"batch": [...]}.
func (e *cmdEngine) exchange(w *cmdWorker, reqs []synthRequest) error {
	var body []byte
	var err error
	if len(reqs) == 1 {
		body, err = json.Marshal(reqs[0])
	} else {
		body, err = json.Marshal(struct {
			Batch []synthRequest `json:"batch"`
		}{reqs})
	}
	if err != nil {
		return err
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if _, err := w.in.Write(append(body, '\n')); err != nil {
		return fmt.Errorf("%s: worker gone: %w", e.Name(), err)
	}
	line, err := w.out.ReadBytes('\n')
	if err != nil {
		return fmt.Errorf("%s: worker gone (no reply): %w", e.Name(), err)
	}
	var reply synthReply
	if err := json.Unmarshal(line, &reply); err != nil {
		return fmt.Errorf("%s: bad reply %q", e.Name(), strings.TrimSpace(string(line)))
	}
	for k, r := range reply.Results {
		if !r.OK {
			return fmt.Errorf("%s: %q: %s", e.Name(), truncate(reqs[k].Text, 40), r.Error)
		}
	}
	if !reply.OK && len(reply.Results) == 0 {
		return fmt.Errorf("%s: %s", e.Name(), reply.Error)
	}
	return nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// worker launches worker i on first use. Its stderr is left attached to ours
// so a model download or a Python traceback is visible while it happens,
// rather than being swallowed and reported as a timeout.
func (e *cmdEngine) worker(i int) (*cmdWorker, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if w := e.workers[i]; w != nil {
		return w, nil
	}
	cmd := exec.Command(e.argv[0], e.argv[1:]...)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting %s: %w", strings.Join(e.argv, " "), err)
	}
	w := &cmdWorker{proc: cmd, in: in, out: bufio.NewReader(out)}
	e.workers[i] = w
	return w, nil
}

// Close shuts the workers down. Closing stdin is the quit signal; they would
// die with us anyway, but an explicit wait lets the models release their
// memory before ffmpeg starts concatenating.
func (e *cmdEngine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	var err error
	for i, w := range e.workers {
		if w == nil {
			continue
		}
		w.in.Close()
		if werr := w.proc.Wait(); werr != nil && err == nil {
			err = werr
		}
		e.workers[i] = nil
	}
	return err
}

// closeEngine shuts down an engine that holds a worker process. Engines that
// hold nothing (espeak) do not implement io.Closer and this is a no-op.
func closeEngine(eng VoiceEngine) {
	if c, ok := eng.(io.Closer); ok {
		c.Close()
	}
}

// espeakSpeedToFactor reinterprets the cast's espeak words-per-minute as a
// relative rate, so the pacing already tuned per character (a fast talker,
// a slow elder) carries over to an engine that has no notion of wpm. 160 wpm
// is espeak's default and maps to 1.0.
func espeakSpeedToFactor(wpm int) float64 {
	if wpm <= 0 {
		return 0
	}
	f := float64(wpm) / 160.0
	// Two decimals: keeps the cache key stable against trivial re-tuning.
	r, _ := strconv.ParseFloat(fmt.Sprintf("%.2f", f), 64)
	return r
}
