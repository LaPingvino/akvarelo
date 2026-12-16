package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Scene loading lives in voices.go (loadSceneFilesWithPaths) — the timing
// pass needs the file paths too, so there is one loader rather than two.

// assembleEpisode concatenates all scenes into a single Lottie + SRT.
// The speech track is synthesized first and the scenes are timed to it, so
// the SRT and the Lottie agree with the audio rather than with an estimate.
func assembleEpisode(name, scenesDir, outputDir, charDir, luaDir string, skipVoices bool) error {
	files, err := loadSceneFilesWithPaths(scenesDir, name)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no scenes in %s", scenesDir)
	}
	scenes, _, err := voicedEpisode(name, filepath.Dir(scenesDir), scenesDir, outputDir, files, skipVoices)
	if err != nil {
		return err
	}

	first := scenes[0]
	episode := Lottie{
		V: "5.7.0", Fr: first.FPS, IP: 0,
		W: first.Width, H: first.Height,
		Nm: name,
	}

	offset := 0
	var srt strings.Builder
	srtIndex := 1
	offsetSec := 0.0

	for _, scene := range scenes {
		if scene.FPS != first.FPS {
			return fmt.Errorf("scene %s has fps %d, episode uses %d", scene.ID, scene.FPS, first.FPS)
		}
		part := sceneToLottie(scene, charDir, luaDir, offset)
		episode.Layers = append(episode.Layers, part.Layers...)
		if part.Fonts != nil {
			episode.Fonts = part.Fonts
		}

		for _, sub := range scene.Subtitles {
			start := offsetSec + sub.Time
			end := start + sub.Duration
			srt.WriteString(fmt.Sprintf("%d\n%s --> %s\n%s\n\n",
				srtIndex, srtTime(start), srtTime(end), sub.Text))
			srtIndex++
		}

		frames := int(scene.DurationSeconds * float64(scene.FPS))
		offset += frames
		offsetSec += scene.DurationSeconds
		fmt.Printf("  + %s (%s, %.0fs)\n", scene.ID, scene.Title, scene.DurationSeconds)
	}
	episode.OP = offset

	// Indented to match the per-scene writer in main.go, and because the
	// episode Lottie is versioned: single-line JSON commits as an opaque
	// 600KB blob, whereas indented JSON gives git something to delta and
	// a reviewer something to read.
	out, err := json.MarshalIndent(episode, "", "  ")
	if err != nil {
		return err
	}
	lottieFile := filepath.Join(outputDir, name+".json")
	if err := os.WriteFile(lottieFile, out, 0644); err != nil {
		return err
	}
	srtFile := filepath.Join(outputDir, name+".srt")
	if err := os.WriteFile(srtFile, []byte(srt.String()), 0644); err != nil {
		return err
	}
	fmt.Printf("Episode: %s (%d scenes, %.0fs, %d frames)\n", lottieFile, len(scenes), offsetSec, offset)
	fmt.Printf("Subtitles: %s\n", srtFile)

	// Package the screenplay with the episode: copy the .fountain and,
	// when lexington is available, a formatted PDF next to it. The
	// .eo.fountain form is preferred — lexington auto-detects the
	// Esperanto scene-header set (EN./EKST.) from the filename.
	screenplayDir := filepath.Join(filepath.Dir(scenesDir), "screenplay")
	fountainSrc := filepath.Join(screenplayDir, name+".eo.fountain")
	if _, err := os.Stat(fountainSrc); err != nil {
		fountainSrc = filepath.Join(screenplayDir, name+".fountain")
	}
	if data, err := os.ReadFile(fountainSrc); err == nil {
		fountainDst := filepath.Join(outputDir, filepath.Base(fountainSrc))
		if err := os.WriteFile(fountainDst, data, 0644); err == nil {
			fmt.Printf("Screenplay: %s\n", fountainDst)
		}
		if lex := findLexington(); lex != "" {
			pdfFile := filepath.Join(outputDir, name+".pdf")
			args := []string{"-from", "fountain", "-to", "pdf", "-i", fountainSrc, "-o", pdfFile}
			if !strings.Contains(filepath.Base(fountainSrc), ".eo.") {
				// untagged filename: force the Esperanto header set
				args = append([]string{"-scenein", "eo"}, args...)
			}
			cmd := exec.Command(lex, args...)
			if out, err := cmd.CombinedOutput(); err != nil {
				fmt.Printf("  Note: lexington PDF failed: %v: %s\n", err, out)
			} else {
				fmt.Printf("Screenplay PDF: %s\n", pdfFile)
			}
		}
	}
	return nil
}

// findLexington locates the lexington screenplay tool (PATH or ~/go/bin).
func findLexington() string {
	if p, err := exec.LookPath("lexington"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	p := filepath.Join(home, "go", "bin", "lexington")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

func srtTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	h := int(sec) / 3600
	m := (int(sec) % 3600) / 60
	s := int(sec) % 60
	ms := int((sec - float64(int(sec))) * 1000)
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}
