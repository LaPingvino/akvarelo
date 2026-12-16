package main

import (
	"fmt"
	"strings"
)

func galleryHTML(chars []Character, luaDir string) string {
	var sb strings.Builder

	sb.WriteString(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>Akvarelo — Karakteroj</title>
<style>
  * { margin: 0; padding: 0; box-sizing: border-box; }
  body { background: #1a1a1a; color: #eee; font-family: sans-serif; padding: 1rem; }
  header { padding: 1rem 0; border-bottom: 1px solid #444; margin-bottom: 2rem; display: flex; align-items: center; }
  header h1 { font-size: 1.4rem; }
  header a { color: #8af; margin-left: 2rem; }
  .char-card { background: #252525; border: 1px solid #444; border-radius: 8px; padding: 1rem; margin-bottom: 2rem; }
  .char-card h2 { margin-bottom: 0.5rem; font-size: 1.1rem; }
  .char-card .desc { color: #aaa; font-size: 0.9rem; margin-bottom: 1rem; }
  .poses { display: flex; gap: 1rem; flex-wrap: wrap; align-items: flex-end; }
  .pose { text-align: center; cursor: pointer; transition: transform 0.15s; }
  .pose:hover { transform: scale(1.05); }
  .pose svg { background: #f5f0e8; border-radius: 4px; }
  .pose-label { font-size: 0.75rem; color: #888; margin-top: 0.3rem; }
  .error { color: #f66; background: #331111; padding: 0.5rem; border-radius: 4px; font-size: 0.85rem; }
  .traits { display: flex; gap: 2rem; margin-top: 1rem; font-size: 0.85rem; }
  .traits dt { color: #888; }
  .traits dd { margin-bottom: 0.3rem; }

  .lightbox { display: none; position: fixed; top: 0; left: 0; right: 0; bottom: 0;
    background: rgba(0,0,0,0.85); z-index: 100; justify-content: center; align-items: center;
    flex-direction: column; cursor: pointer; }
  .lightbox.active { display: flex; }
  .lightbox .big-char { background: #f5f0e8; border-radius: 8px; padding: 1rem; }
  .lightbox .big-char svg { width: 300px; height: 600px; }
  .lightbox .char-name { color: #eee; font-size: 1.2rem; margin-top: 1rem; font-style: italic; }

  @keyframes idle-bob {
    0%, 100% { transform: translateY(0px); }
    50% { transform: translateY(-8px); }
  }
  .lightbox .big-char { animation: idle-bob 2s ease-in-out infinite; }
</style>
</head>
<body>
<header>
  <h1>Karakteroj — Character Gallery</h1>
  <a href="/">← Antaŭvido</a>
</header>

<div class="lightbox" id="lightbox" onclick="this.classList.remove('active')">
  <div class="big-char" id="lightbox-content"></div>
  <div class="char-name" id="lightbox-name"></div>
</div>
`)

	for _, ch := range chars {
		sb.WriteString(`<div class="char-card">`)
		sb.WriteString(fmt.Sprintf(`<h2>%s</h2>`, ch.Name))
		sb.WriteString(fmt.Sprintf(`<div class="desc">%s</div>`, ch.Description))

		sb.WriteString(`<div class="poses">`)
		for _, pose := range ch.Poses {
			svg, err := renderCharacterAuto(ch, pose, 150, 300, luaDir)
			// Clicking copies the SVG into the lightbox and scales it up via CSS
			sb.WriteString(fmt.Sprintf(`<div class="pose" onclick="showBig(this, '%s — %s')">`,
				ch.Name, pose))

			if err != nil {
				sb.WriteString(fmt.Sprintf(`<div class="error">%s</div>`, err.Error()))
			} else {
				sb.WriteString(svg)
			}
			sb.WriteString(fmt.Sprintf(`<div class="pose-label">%s</div>`, pose))
			sb.WriteString(`</div>`)
		}
		sb.WriteString(`</div>`)

		sb.WriteString(`<div class="traits">`)
		sb.WriteString(fmt.Sprintf(`<dl><dt>Build</dt><dd>%s, %s</dd></dl>`, ch.Body.Height, ch.Body.Build))
		sb.WriteString(fmt.Sprintf(`<dl><dt>Head</dt><dd>%s</dd></dl>`, ch.Head.Shape))
		if len(ch.Features) > 0 {
			sb.WriteString(fmt.Sprintf(`<dl><dt>Features</dt><dd>%s</dd></dl>`, strings.Join(ch.Features, ", ")))
		}
		sb.WriteString(fmt.Sprintf(`<dl><dt>Script</dt><dd>%s.lua</dd></dl>`, ch.Script))
		sb.WriteString(`</div>`)

		sb.WriteString(`</div>`)
	}

	sb.WriteString(`
<script>
function showBig(el, name) {
  var svg = el.querySelector('svg');
  if (!svg) return;
  document.getElementById('lightbox-content').innerHTML = svg.outerHTML;
  document.getElementById('lightbox-name').textContent = name;
  document.getElementById('lightbox').classList.add('active');
}
</script>
</body></html>`)
	return sb.String()
}
