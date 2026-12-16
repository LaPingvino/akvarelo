package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Character definition
type Character struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Body        CharBody          `json:"body"`
	Head        CharHead          `json:"head"`
	Features    []string          `json:"features"`
	Poses       []string          `json:"poses"`
	Script      string            `json:"script"`           // Lua script name (default: "human")
	Colors      map[string]string `json:"colors,omitempty"` // e.g. {"body": "#b98a4a", "accent": "#7a2f2f"}
}

type CharBody struct {
	Height string `json:"height"`
	Build  string `json:"build"`
}

type CharHead struct {
	Shape string `json:"shape"`
}

func loadCharacter(path string) (Character, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Character{}, err
	}
	var ch Character
	err = json.Unmarshal(data, &ch)
	if ch.Script == "" {
		ch.Script = "human"
	}
	return ch, err
}

func loadAllCharacters(dir string) ([]Character, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var chars []Character
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".json" {
			ch, err := loadCharacter(filepath.Join(dir, e.Name()))
			if err != nil {
				return nil, fmt.Errorf("loading %s: %w", e.Name(), err)
			}
			chars = append(chars, ch)
		}
	}
	return chars, nil
}

// Render a character by running its Lua or Fennel script
func renderCharacterAuto(ch Character, pose string, width, height int, luaDir string) (string, error) {
	// Try .fennel first, fall back to .lua
	scriptPath := filepath.Join(luaDir, ch.Script+".fennel")
	if _, err := os.Stat(scriptPath); err != nil {
		scriptPath = filepath.Join(luaDir, ch.Script+".lua")
	}
	return runLuaCharacter(scriptPath, ch, pose, width, height)
}

func generateCharacterAssets(charDir, luaDir, outputDir string) error {
	chars, err := loadAllCharacters(charDir)
	if err != nil {
		return err
	}

	assetDir := filepath.Join(outputDir, "assets", "characters")
	os.MkdirAll(assetDir, 0755)

	for _, ch := range chars {
		for _, pose := range ch.Poses {
			svg, err := renderCharacterAuto(ch, pose, 200, 400, luaDir)
			if err != nil {
				return fmt.Errorf("rendering %s/%s: %w", ch.ID, pose, err)
			}
			outFile := filepath.Join(assetDir, fmt.Sprintf("%s_%s.svg", ch.ID, pose))
			if err := os.WriteFile(outFile, []byte(svg), 0644); err != nil {
				return fmt.Errorf("writing %s: %w", outFile, err)
			}
			fmt.Printf("  Character: %s [%s]\n", ch.Name, pose)
		}
	}
	return nil
}
