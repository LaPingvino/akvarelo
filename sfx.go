package main

// Procedural sound effects (pure Go PCM WAV synthesis) and timed SFX track
// mixing. Any screenplay can drop [[sfx: chime]] or [[sfx: assets/door.wav]]
// right on the beat, and the cue automatically stays aligned when speech
// stretches or trims a scene.

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const sfxSampleRate = 48000

// builtInSFXNames lists the procedural foley presets synthesized by Go with
// zero external assets.
var builtInSFXNames = []string{
	"click", "tick", "pop", "chime", "ping", "whoosh",
	"thud", "drop", "klaxon", "snap", "shimmer", "riser",
}

func isBuiltInSFX(name string) bool {
	lo := strings.ToLower(strings.TrimSpace(name))
	for _, n := range builtInSFXNames {
		if n == lo {
			return true
		}
	}
	return false
}

// ensureBuiltInSFX generates a built-in sound effect WAV into cacheDir if it
// does not already exist, and returns its path.
func ensureBuiltInSFX(name, cacheDir string) (string, error) {
	lo := strings.ToLower(strings.TrimSpace(name))
	if !isBuiltInSFX(lo) {
		return "", fmt.Errorf("unknown built-in sfx %q", name)
	}
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return "", err
	}
	out := filepath.Join(cacheDir, "builtin-"+lo+".wav")
	if _, err := os.Stat(out); err == nil {
		return out, nil
	}
	left, right := synthesizeSFX(lo)
	if err := writeStereoWAV(out, sfxSampleRate, left, right); err != nil {
		return "", err
	}
	return out, nil
}

// synthesizeSFX generates deterministic stereo float64 PCM samples (-1..1)
// at 48 kHz for each built-in foley preset.
func synthesizeSFX(name string) (left, right []float64) {
	sr := float64(sfxSampleRate)
	rng := rand.New(rand.NewSource(42))
	noise := func() float64 { return rng.Float64()*2 - 1 }
	alloc := func(dur float64) ([]float64, []float64, int) {
		n := int(dur * sr)
		return make([]float64, n), make([]float64, n), n
	}

	switch name {
	case "click":
		L, R, n := alloc(0.045)
		for i := 0; i < n; i++ {
			t := float64(i) / sr
			env := math.Exp(-t * 140)
			v := (math.Sin(2*math.Pi*1900*t)*0.55 + math.Sin(2*math.Pi*4200*t)*0.25 + noise()*0.35) * env * 0.75
			L[i], R[i] = v, v
		}
		return L, R

	case "tick":
		L, R, n := alloc(0.032)
		for i := 0; i < n; i++ {
			t := float64(i) / sr
			env := math.Exp(-t * 190)
			v := (math.Sin(2*math.Pi*2800*t)*0.45 + noise()*0.55) * env * 0.65
			L[i], R[i] = v, v
		}
		return L, R

	case "pop":
		L, R, n := alloc(0.11)
		phase := 0.0
		for i := 0; i < n; i++ {
			t := float64(i) / sr
			freq := 520 * math.Exp(-t*14)
			phase += 2 * math.Pi * freq / sr
			env := math.Sin(math.Min(t/0.008, 1)*math.Pi/2) * math.Exp(-t*32)
			v := math.Sin(phase) * env * 0.8
			L[i], R[i] = v, v
		}
		return L, R

	case "chime":
		// Warm ascending major-9th bell chord.
		L, R, n := alloc(1.05)
		notes := []struct {
			freq, delay, pan float64
		}{
			{523.25, 0.00, -0.25}, // C5
			{659.25, 0.06, 0.25},  // E5
			{783.99, 0.12, -0.15}, // G5
			{1174.66, 0.18, 0.15}, // D6
		}
		for _, nt := range notes {
			start := int(nt.delay * sr)
			for i := start; i < n; i++ {
				t := float64(i-start) / sr
				env := math.Min(t/0.008, 1) * math.Exp(-t*4.2)
				v := (math.Sin(2*math.Pi*nt.freq*t) + 0.32*math.Sin(2*math.Pi*nt.freq*2*t)*math.Exp(-t*6)) * env * 0.26
				L[i] += v * (0.5 - nt.pan*0.5) * 1.4
				R[i] += v * (0.5 + nt.pan*0.5) * 1.4
			}
		}
		return L, R

	case "ping":
		L, R, n := alloc(0.75)
		for i := 0; i < n; i++ {
			t := float64(i) / sr
			env := math.Min(t/0.004, 1) * math.Exp(-t*6.5)
			v := (math.Sin(2*math.Pi*1320*t) + 0.25*math.Sin(2*math.Pi*2640*t)*math.Exp(-t*9)) * env * 0.6
			L[i], R[i] = v, v
		}
		return L, R

	case "whoosh":
		// Stereo filtered noise sweep for smooth camera zooms & transitions.
		L, R, n := alloc(0.60)
		lpL, lpR := 0.0, 0.0
		for i := 0; i < n; i++ {
			t := float64(i) / sr
			u := t / 0.60
			env := math.Sin(u * math.Pi)
			env = env * env
			cutoff := 220 + 2400*math.Sin(u*math.Pi)
			alpha := math.Min(2*math.Pi*cutoff/sr, 0.85)
			lpL += alpha * (noise() - lpL)
			lpR += alpha * (noise() - lpR)
			pan := (u - 0.5) * 0.6
			L[i] = lpL * env * (0.7 - pan*0.4) * 0.9
			R[i] = lpR * env * (0.7 + pan*0.4) * 0.9
		}
		return L, R

	case "thud":
		L, R, n := alloc(0.42)
		phase := 0.0
		for i := 0; i < n; i++ {
			t := float64(i) / sr
			freq := 130*math.Exp(-t*18) + 42
			phase += 2 * math.Pi * freq / sr
			env := math.Min(t/0.004, 1) * math.Exp(-t*11)
			v := (math.Sin(phase)*0.85 + noise()*0.25*math.Exp(-t*45)) * env * 0.85
			L[i], R[i] = v, v
		}
		return L, R

	case "drop":
		// Dramatic cinematic sub-bass drop.
		L, R, n := alloc(1.15)
		phase := 0.0
		for i := 0; i < n; i++ {
			t := float64(i) / sr
			freq := 105*math.Exp(-t*4.5) + 34
			phase += 2 * math.Pi * freq / sr
			env := math.Min(t/0.012, 1) * math.Exp(-t*2.6)
			v := math.Tanh((math.Sin(phase)+0.35*math.Sin(phase*2))*1.4) * env * 0.82
			L[i], R[i] = v, v
		}
		return L, R

	case "klaxon":
		// Two-pulse sci-fi warning horn.
		L, R, n := alloc(0.68)
		for i := 0; i < n; i++ {
			t := float64(i) / sr
			pulse := 0.0
			if t < 0.26 {
				pulse = math.Sin(math.Min(t/0.01, 1)*math.Pi/2) * math.Sin(math.Min((0.26-t)/0.02, 1)*math.Pi/2)
			} else if t >= 0.34 && t < 0.60 {
				dt := t - 0.34
				pulse = math.Sin(math.Min(dt/0.01, 1)*math.Pi/2) * math.Sin(math.Min((0.26-dt)/0.02, 1)*math.Pi/2)
			}
			v := (math.Sin(2*math.Pi*440*t)*0.55 + math.Sin(2*math.Pi*587*t)*0.35 + math.Sin(2*math.Pi*880*t)*0.20) * pulse * 0.55
			L[i], R[i] = v, v
		}
		return L, R

	case "snap":
		L, R, n := alloc(0.24)
		for i := 0; i < n; i++ {
			t := float64(i) / sr
			crack := noise() * math.Exp(-t*95) * 0.7
			ring := (math.Sin(2*math.Pi*1680*t)*0.5 + math.Sin(2*math.Pi*2520*t)*0.3) * math.Exp(-t*18) * 0.45
			v := crack + ring
			L[i], R[i] = v, v
		}
		return L, R

	case "shimmer":
		// Ascending pentatonic harp sparkle cascade.
		L, R, n := alloc(1.30)
		freqs := []float64{523.25, 587.33, 659.25, 783.99, 880.00, 1046.50, 1174.66, 1318.51}
		for idx, f := range freqs {
			start := int(float64(idx) * 0.055 * sr)
			pan := -0.6 + 1.2*float64(idx)/float64(len(freqs)-1)
			for i := start; i < n; i++ {
				t := float64(i-start) / sr
				env := math.Min(t/0.006, 1) * math.Exp(-t*4.8)
				v := (math.Sin(2*math.Pi*f*t) + 0.25*math.Sin(2*math.Pi*f*2*t)*math.Exp(-t*8)) * env * 0.20
				L[i] += v * (0.5 - pan*0.4) * 1.4
				R[i] += v * (0.5 + pan*0.4) * 1.4
			}
		}
		return L, R

	case "riser":
		L, R, n := alloc(1.05)
		phase := 0.0
		lp := 0.0
		for i := 0; i < n; i++ {
			t := float64(i) / sr
			u := t / 1.05
			freq := 140 + 520*u*u
			phase += 2 * math.Pi * freq / sr
			env := u * u * math.Sin(math.Min((1-u)/0.06, 1)*math.Pi/2)
			lp += 0.08 * (noise() - lp)
			v := (math.Sin(phase)*0.55 + lp*0.45) * env * 0.65
			L[i], R[i] = v, v
		}
		return L, R
	}
	return allocZero(0.1)
}

func allocZero(dur float64) ([]float64, []float64) {
	n := int(dur * sfxSampleRate)
	return make([]float64, n), make([]float64, n)
}

func writeStereoWAV(path string, rate int, left, right []float64) error {
	n := len(left)
	dataBytes := uint32(n * 4) // 2 channels * 2 bytes/sample
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	// RIFF/WAVE PCM header (44 bytes).
	hdr := make([]byte, 44)
	copy(hdr[0:4], "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:8], 36+dataBytes)
	copy(hdr[8:12], "WAVE")
	copy(hdr[12:16], "fmt ")
	binary.LittleEndian.PutUint32(hdr[16:20], 16)
	binary.LittleEndian.PutUint16(hdr[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(hdr[22:24], 2) // stereo
	binary.LittleEndian.PutUint32(hdr[24:28], uint32(rate))
	binary.LittleEndian.PutUint32(hdr[28:32], uint32(rate*4))
	binary.LittleEndian.PutUint16(hdr[32:34], 4)
	binary.LittleEndian.PutUint16(hdr[34:36], 16)
	copy(hdr[36:40], "data")
	binary.LittleEndian.PutUint32(hdr[40:44], dataBytes)
	if _, err := f.Write(hdr); err != nil {
		return err
	}

	buf := make([]byte, n*4)
	clamp16 := func(v float64) int16 {
		if v > 0.99 {
			v = 0.99
		} else if v < -0.99 {
			v = -0.99
		}
		return int16(v * 32767)
	}
	for i := 0; i < n; i++ {
		binary.LittleEndian.PutUint16(buf[i*4:i*4+2], uint16(clamp16(left[i])))
		binary.LittleEndian.PutUint16(buf[i*4+2:i*4+4], uint16(clamp16(right[i])))
	}
	_, err = f.Write(buf)
	return err
}

// resolveSFXFile locates an SFX asset — either synthesizing a built-in name
// or finding an external audio file relative to the project.
func resolveSFXFile(sound, projectDir, cacheDir string) (string, error) {
	if isBuiltInSFX(sound) {
		return ensureBuiltInSFX(sound, cacheDir)
	}
	if filepath.IsAbs(sound) {
		if _, err := os.Stat(sound); err == nil {
			return sound, nil
		}
		return "", fmt.Errorf("sfx file not found: %s", sound)
	}
	for _, c := range []string{
		filepath.Join(projectDir, sound),
		filepath.Join(projectDir, "assets", sound),
		filepath.Join(projectDir, "audio", sound),
		sound,
	} {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	return "", fmt.Errorf("sfx %q not found (built-in: %s)", sound, strings.Join(builtInSFXNames, ", "))
}

// buildSFXTrack mixes all timed [[sfx:]] cues across all scenes into a single
// 48 kHz stereo WAV aligned to the episode timeline. Returns "" when no scenes
// declare any SFX.
func buildSFXTrack(scenes []Scene, sceneOffsets []float64, projectDir, outputDir, name string, totalDur float64) (string, error) {
	type resolvedCue struct {
		path   string
		ms     int
		gainDB float64
	}
	cacheDir := filepath.Join(projectDir, "audio", "sfx")
	var cues []resolvedCue
	for si, sc := range scenes {
		base := 0.0
		if si < len(sceneOffsets) {
			base = sceneOffsets[si]
		}
		for _, c := range sc.SFX {
			p, err := resolveSFXFile(c.Sound, projectDir, cacheDir)
			if err != nil {
				fmt.Printf("  Note: %v — skipping cue\n", err)
				continue
			}
			t := base + c.Time
			if t < 0 {
				t = 0
			}
			gain := c.GainDB
			if gain == 0 {
				gain = -6
			}
			cues = append(cues, resolvedCue{path: p, ms: int(t*1000 + 0.5), gainDB: gain})
		}
	}
	if len(cues) == 0 {
		return "", nil
	}

	outFile := filepath.Join(outputDir, name+"-sfx.wav")
	args := []string{"-y", "-loglevel", "error",
		"-f", "lavfi", "-t", fmt.Sprintf("%.3f", totalDur), "-i", fmt.Sprintf("anullsrc=r=%d:cl=stereo", sfxSampleRate),
	}
	for _, c := range cues {
		args = append(args, "-i", c.path)
	}
	var fc strings.Builder
	var mixInputs strings.Builder
	mixInputs.WriteString("[0:a]")
	for i, c := range cues {
		inIdx := i + 1
		lbl := fmt.Sprintf("[s%d]", inIdx)
		fmt.Fprintf(&fc, "[%d:a]aformat=sample_rates=%d:channel_layouts=stereo,volume=%.1fdB,adelay=%d|%d%s;",
			inIdx, sfxSampleRate, c.gainDB, c.ms, c.ms, lbl)
		mixInputs.WriteString(lbl)
	}
	fmt.Fprintf(&fc, "%samix=inputs=%d:duration=first:normalize=0,alimiter=limit=0.95[sfxout]",
		mixInputs.String(), len(cues)+1)

	args = append(args,
		"-filter_complex", fc.String(),
		"-map", "[sfxout]",
		"-c:a", "pcm_s16le", "-ar", fmt.Sprint(sfxSampleRate), "-ac", "2",
		outFile)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("ffmpeg sfx mix: %v: %s", err, out)
	}
	fmt.Printf("  sfx: mixed %d cue(s) -> %s\n", len(cues), filepath.Base(outFile))
	return outFile, nil
}

// voiceFilterChain resolves a named speaker audio filter preset (or passes a
// custom ffmpeg -af chain through).
func voiceFilterChain(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "":
		return ""
	case "radio", "intercom", "cockpit":
		return "highpass=f=360,lowpass=f=3300,acompressor=threshold=-18dB:ratio=4,volume=1.15"
	case "phone", "telephone":
		return "highpass=f=450,lowpass=f=2800,acompressor=threshold=-20dB:ratio=5,volume=1.1"
	case "reverb", "dream", "hall":
		return "aecho=0.8:0.72:45|78:0.32|0.20"
	case "warm":
		return "equalizer=f=180:width_type=o:width=1.2:g=3,lowpass=f=9500"
	case "bright", "crisp":
		return "highpass=f=110,equalizer=f=3200:width_type=o:width=1.0:g=3"
	default:
		return name
	}
}

// applyVoiceFilter processes a synthesized mono WAV in-place with an ffmpeg
// audio filter while preserving its exact sample rate and mono 16-bit PCM format.
func applyVoiceFilter(wavPath, filter string, rate int) error {
	chain := voiceFilterChain(filter)
	if chain == "" {
		return nil
	}
	tmp := wavPath + ".fx.wav"
	cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error",
		"-i", wavPath,
		"-af", chain,
		"-c:a", "pcm_s16le", "-ar", fmt.Sprint(rate), "-ac", "1",
		tmp)
	if out, err := cmd.CombinedOutput(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("voice filter %q: %v: %s", filter, err, out)
	}
	return os.Rename(tmp, wavPath)
}
