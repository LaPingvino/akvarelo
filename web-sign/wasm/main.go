//go:build js && wasm

// SignScore playground WASM bridge: the exact akvarelo sign core in
// the browser, kasboek-style. scripts/build-sign-web.sh compiles this
// file together with sign.go, signlang.go and signhand.go (copied
// verbatim from the akvarelo root) into sign.wasm, so the page runs
// the same parser, validator and renderer as the CLI -- no second
// implementation. The utterance and lexicon never leave the browser.
//
// Exports (all take and return JSON strings):
//
//	signEngines()                          -> engine registry JSON
//	signEvaluate(text, lexiconJSON)        -> {ok, language, acronym, status, duration, warnings, segments} | {ok:false, error}
//	signFrame(text, lexiconJSON, t, hints[, style]) -> {ok:true, svg} | {ok:false, error}
//	signStyles()                           -> {styles:[{name,label},...]}
//
// lexiconJSON "" selects the built-in schematic demo lexicon
// (placeholder movements, not lexical forms of any language).
package main

import (
	"encoding/json"
	"strings"
	"syscall/js"
)

// xmlEscape is copied verbatim from video.go: the sign sources call
// it, and the WASM module is built from the sign files only.
func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func errJSON(err error) string {
	b, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
	return string(b)
}

func loadLex(lexJSON string) (signLexicon, error) {
	if strings.TrimSpace(lexJSON) == "" {
		return demoSignLexicon(), nil
	}
	var lex signLexicon
	if err := json.Unmarshal([]byte(lexJSON), &lex); err != nil {
		return lex, err
	}
	return lex, nil
}

func parseAndValidate(text, lexJSON string) (signUtterance, signLexicon, error) {
	lex, err := loadLex(lexJSON)
	if err != nil {
		return signUtterance{}, lex, err
	}
	u, err := parseSignWithEngine(text, nil, "")
	if err != nil {
		return u, lex, err
	}
	if err := validateSignLexicon(u, lex); err != nil {
		return u, lex, err
	}
	return u, lex, nil
}

func engines(_ js.Value, _ []js.Value) any {
	b, err := signEnginesJSON()
	if err != nil {
		return errJSON(err)
	}
	return string(b)
}

func evaluate(_ js.Value, args []js.Value) any {
	if len(args) != 2 {
		return `{"ok":false,"error":"signEvaluate(text, lexiconJSON)"}`
	}
	u, lex, err := parseAndValidate(args[0].String(), args[1].String())
	if err != nil {
		return errJSON(err)
	}
	type seg struct {
		Gloss  string  `json:"gloss"`
		Start  float64 `json:"start"`
		Dur    float64 `json:"dur"`
		Letter string  `json:"letter,omitempty"`
	}
	segs := []seg{}
	for _, s := range signSegments(u, lex) {
		segs = append(segs, seg{Gloss: s.tok.Gloss, Start: s.start, Dur: s.dur, Letter: s.letter})
	}
	b, _ := json.Marshal(map[string]any{
		"ok": true, "language": u.Language, "acronym": u.Engine.Acronym,
		"status": u.Engine.Status, "duration": signDuration(u, lex),
		"warnings": signLexiconWarnings(u, lex), "segments": segs,
	})
	return string(b)
}

func styles(_ js.Value, _ []js.Value) any {
	b, err := signStylesJSON()
	if err != nil {
		return errJSON(err)
	}
	return b
}

func frame(_ js.Value, args []js.Value) any {
	if len(args) != 4 && len(args) != 5 {
		return `{"ok":false,"error":"signFrame(text, lexiconJSON, elapsed, hints[, style])"}`
	}
	style := ""
	if len(args) == 5 {
		style = args[4].String()
		if err := validateSignStyleName(style); err != nil {
			return errJSON(err)
		}
	}
	u, lex, err := parseAndValidate(args[0].String(), args[1].String())
	if err != nil {
		return errJSON(err)
	}
	svg := signFrameSVGWithOptions(u, lex, args[2].Float(), signRenderOptions{Hints: args[3].Bool(), Style: style})
	b, _ := json.Marshal(map[string]any{"ok": true, "svg": svg})
	return string(b)
}

func main() {
	js.Global().Set("signEngines", js.FuncOf(engines))
	js.Global().Set("signEvaluate", js.FuncOf(evaluate))
	js.Global().Set("signFrame", js.FuncOf(frame))
	js.Global().Set("signStyles", js.FuncOf(styles))
	select {} // keep the runtime alive for callbacks
}
