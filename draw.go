package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const drawHTML = `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>Akvarelo — Desegni</title>
<style>
  * { margin: 0; padding: 0; box-sizing: border-box; }
  body { background: #1a1a1a; color: #eee; font-family: sans-serif; }
  header { padding: 0.8rem 1rem; background: #222; border-bottom: 1px solid #444; display: flex; align-items: center; gap: 2rem; }
  header h1 { font-size: 1.1rem; }
  header a { color: #8af; font-size: 0.9rem; }
  .wrap { display: flex; gap: 0.5rem; padding: 0.5rem; height: calc(100vh - 50px); }
  .canvas-area { flex: 1; display: flex; flex-direction: column; position: relative; }
  .canvas-stack { position: relative; flex: 1; }
  .canvas-stack canvas, .canvas-stack img { position: absolute; top: 0; left: 0; border-radius: 4px; }
  #ref-img { pointer-events: none; object-fit: contain; }
  #canvas { background: transparent; cursor: crosshair; z-index: 2; }
  #bg-canvas { background: #f5f0e8; z-index: 0; }
  .tools { padding: 0.4rem; background: #222; display: flex; gap: 0.5rem; align-items: center; flex-wrap: wrap; font-size: 0.85rem; }
  .tools button { padding: 0.2rem 0.6rem; cursor: pointer; border: 1px solid #555; background: #333; color: #eee; border-radius: 3px; font-size: 0.8rem; }
  .tools button.active { background: #555; border-color: #8af; }
  .tools button.accent { background: #744; border-color: #f88; }
  .tools input[type=color] { width: 30px; height: 24px; border: none; cursor: pointer; }
  .tools input[type=range] { width: 70px; }
  .tools label { color: #aaa; }
  .tools .sep { border-left: 1px solid #444; height: 20px; }
  .sidebar { width: 180px; background: #222; border-radius: 4px; padding: 0.5rem; overflow-y: auto; font-size: 0.85rem; }
  .sidebar h3 { font-size: 0.85rem; margin-bottom: 0.5rem; color: #aaa; }
  .saved-item { padding: 0.3rem; margin-bottom: 0.3rem; cursor: pointer; border: 1px solid #444; border-radius: 3px; }
  .saved-item:hover { border-color: #8af; }
  #trace-result { margin-top: 0.5rem; font-size: 0.8rem; color: #8f8; }
</style>
</head>
<body>
<header>
  <h1>Desegni — Sketch & Trace</h1>
  <a href="/">Antaŭvido</a>
  <a href="/characters">Karakteroj</a>
</header>
<div class="wrap">
  <div class="canvas-area">
    <div class="canvas-stack" id="canvas-stack">
      <canvas id="bg-canvas"></canvas>
      <img id="ref-img" style="display:none;">
      <canvas id="canvas"></canvas>
    </div>
    <div class="tools">
      <button id="btn-pen" class="active" onclick="setTool('pen')">Pen</button>
      <button id="btn-line" onclick="setTool('line')">Line</button>
      <button id="btn-circle" onclick="setTool('circle')">Circle</button>
      <button id="btn-rect" onclick="setTool('rect')">Rect</button>
      <div class="sep"></div>
      <label>Stroke:</label>
      <input type="color" id="color" value="#222222">
      <label>Fill:</label>
      <input type="color" id="fill-color" value="#ffffff">
      <label><input type="checkbox" id="use-fill"> On</label>
      <label>Size:</label>
      <input type="range" id="size" min="1" max="20" value="3">
      <div class="sep"></div>
      <button onclick="undo()">Undo</button>
      <button onclick="clearCanvas()">Clear</button>
      <button onclick="saveSVG()">Save SVG</button>
      <div class="sep"></div>
      <label>Ref:</label>
      <input type="file" id="ref-file" accept="image/*" style="width:100px" onchange="loadRef(this)">
      <label>Opacity:</label>
      <input type="range" id="ref-opacity" min="0" max="100" value="30" oninput="setRefOpacity(this.value)">
      <button class="accent" onclick="autoTrace()">Auto-Trace</button>
    </div>
  </div>
  <div class="sidebar">
    <h3>Saved</h3>
    <div id="saved-list"></div>
    <div id="trace-result"></div>
  </div>
</div>
<script>
const canvas = document.getElementById('canvas');
const bgCanvas = document.getElementById('bg-canvas');
const ctx = canvas.getContext('2d');
const bgCtx = bgCanvas.getContext('2d');
const refImg = document.getElementById('ref-img');
let tool = 'pen';
let drawing = false;
let strokes = [];
let currentStroke = null;
let startX, startY;
let refDataUrl = null;

function resize() {
  const stack = document.getElementById('canvas-stack');
  const rect = stack.getBoundingClientRect();
  const w = rect.width, h = rect.height;
  canvas.width = bgCanvas.width = w;
  canvas.height = bgCanvas.height = h;
  refImg.style.width = w + 'px';
  refImg.style.height = h + 'px';
  bgCtx.fillStyle = '#f5f0e8';
  bgCtx.fillRect(0, 0, w, h);
  redraw();
}
window.addEventListener('resize', resize);
setTimeout(resize, 100);

function setTool(t) {
  tool = t;
  document.querySelectorAll('.tools button[id^=btn]').forEach(b => b.classList.remove('active'));
  var el = document.getElementById('btn-' + t);
  if (el) el.classList.add('active');
}

function getColor() { return document.getElementById('color').value; }
function getFill() { return document.getElementById('use-fill').checked ? document.getElementById('fill-color').value : null; }
function getSize() { return parseInt(document.getElementById('size').value); }

// === REFERENCE IMAGE ===
function loadRef(input) {
  const file = input.files[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = function(e) {
    refDataUrl = e.target.result;
    refImg.src = refDataUrl;
    refImg.style.display = 'block';
    setRefOpacity(document.getElementById('ref-opacity').value);
  };
  reader.readAsDataURL(file);
}

function setRefOpacity(v) {
  refImg.style.opacity = v / 100;
}

// Paste image from clipboard
document.addEventListener('paste', function(e) {
  const items = e.clipboardData.items;
  for (let i = 0; i < items.length; i++) {
    if (items[i].type.indexOf('image') !== -1) {
      const file = items[i].getAsFile();
      const reader = new FileReader();
      reader.onload = function(ev) {
        refDataUrl = ev.target.result;
        refImg.src = refDataUrl;
        refImg.style.display = 'block';
        setRefOpacity(document.getElementById('ref-opacity').value);
      };
      reader.readAsDataURL(file);
      break;
    }
  }
});

// === AUTO TRACE ===
function autoTrace() {
  if (!refDataUrl) { alert('Load a reference image first'); return; }
  document.getElementById('trace-result').textContent = 'Tracing...';
  fetch('/api/trace', {
    method: 'POST',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({image: refDataUrl})
  }).then(r => r.json()).then(d => {
    if (d.error) {
      document.getElementById('trace-result').textContent = 'Error: ' + d.error;
      return;
    }
    // Parse SVG paths from trace result and add as strokes
    const parser = new DOMParser();
    const doc = parser.parseFromString(d.svg, 'image/svg+xml');
    const paths = doc.querySelectorAll('path');
    const color = getColor();
    const size = getSize();
    paths.forEach(p => {
      strokes.push({type: 'svg-path', d: p.getAttribute('d'), color: color, size: size, fill: getFill()});
    });
    redraw();
    document.getElementById('trace-result').textContent = paths.length + ' paths traced';
  }).catch(e => {
    document.getElementById('trace-result').textContent = 'Error: ' + e;
  });
}

// === DRAWING ===
canvas.addEventListener('mousedown', e => {
  drawing = true;
  const r = canvas.getBoundingClientRect();
  startX = e.clientX - r.left; startY = e.clientY - r.top;
  if (tool === 'pen') {
    currentStroke = {type:'pen', points:[{x:startX,y:startY}], color:getColor(), size:getSize(), fill:getFill()};
  }
});
canvas.addEventListener('mousemove', e => {
  if (!drawing) return;
  const r = canvas.getBoundingClientRect();
  const x = e.clientX - r.left, y = e.clientY - r.top;
  if (tool === 'pen' && currentStroke) {
    currentStroke.points.push({x,y});
    redraw(); drawStroke(currentStroke);
  } else { redraw(); previewShape(startX, startY, x, y); }
});
canvas.addEventListener('mouseup', e => {
  if (!drawing) return;
  drawing = false;
  const r = canvas.getBoundingClientRect();
  const x = e.clientX - r.left, y = e.clientY - r.top;
  if (tool === 'pen' && currentStroke) { strokes.push(currentStroke); currentStroke = null; }
  else { strokes.push({type:tool, x1:startX, y1:startY, x2:x, y2:y, color:getColor(), size:getSize(), fill:getFill()}); }
  redraw();
});
canvas.addEventListener('touchstart', e => { e.preventDefault(); const t=e.touches[0]; canvas.dispatchEvent(new MouseEvent('mousedown',{clientX:t.clientX,clientY:t.clientY})); });
canvas.addEventListener('touchmove', e => { e.preventDefault(); const t=e.touches[0]; canvas.dispatchEvent(new MouseEvent('mousemove',{clientX:t.clientX,clientY:t.clientY})); });
canvas.addEventListener('touchend', e => { e.preventDefault(); canvas.dispatchEvent(new MouseEvent('mouseup',{})); });

function drawStroke(s) {
  ctx.strokeStyle = s.color; ctx.lineWidth = s.size;
  ctx.lineCap = 'round'; ctx.lineJoin = 'round';
  if (s.type === 'pen') {
    ctx.beginPath(); ctx.moveTo(s.points[0].x, s.points[0].y);
    for (let i=1;i<s.points.length;i++) ctx.lineTo(s.points[i].x, s.points[i].y);
    ctx.stroke();
  } else if (s.type === 'line') {
    ctx.beginPath(); ctx.moveTo(s.x1,s.y1); ctx.lineTo(s.x2,s.y2); ctx.stroke();
  } else if (s.type === 'circle') {
    const r = Math.sqrt((s.x2-s.x1)**2+(s.y2-s.y1)**2);
    ctx.beginPath(); ctx.arc(s.x1,s.y1,r,0,Math.PI*2);
    if (s.fill) { ctx.fillStyle=s.fill; ctx.fill(); } ctx.stroke();
  } else if (s.type === 'rect') {
    ctx.beginPath(); ctx.rect(s.x1,s.y1,s.x2-s.x1,s.y2-s.y1);
    if (s.fill) { ctx.fillStyle=s.fill; ctx.fill(); } ctx.stroke();
  } else if (s.type === 'svg-path') {
    const p = new Path2D(s.d); ctx.strokeStyle = s.color; ctx.lineWidth = s.size;
    if (s.fill) { ctx.fillStyle = s.fill; ctx.fill(p); }
    ctx.stroke(p);
  }
}

function previewShape(x1,y1,x2,y2) {
  ctx.strokeStyle=getColor(); ctx.lineWidth=getSize(); ctx.setLineDash([5,5]);
  if (tool==='line') { ctx.beginPath(); ctx.moveTo(x1,y1); ctx.lineTo(x2,y2); ctx.stroke(); }
  else if (tool==='circle') { const r=Math.sqrt((x2-x1)**2+(y2-y1)**2); ctx.beginPath(); ctx.arc(x1,y1,r,0,Math.PI*2); ctx.stroke(); }
  else if (tool==='rect') { ctx.beginPath(); ctx.rect(x1,y1,x2-x1,y2-y1); ctx.stroke(); }
  ctx.setLineDash([]);
}

function redraw() {
  ctx.clearRect(0,0,canvas.width,canvas.height);
  strokes.forEach(drawStroke);
}
function undo() { strokes.pop(); redraw(); }
function clearCanvas() { strokes=[]; redraw(); }

function strokesToSVG() {
  let svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 '+canvas.width+' '+canvas.height+'">\n';
  for (const s of strokes) {
    if (s.type==='pen') {
      let d='M'+s.points[0].x.toFixed(1)+' '+s.points[0].y.toFixed(1);
      for (let i=1;i<s.points.length;i++) d+=' L'+s.points[i].x.toFixed(1)+' '+s.points[i].y.toFixed(1);
      svg+='  <path d="'+d+'" stroke="'+s.color+'" stroke-width="'+s.size+'" fill="none" stroke-linecap="round"/>\n';
    } else if (s.type==='line') {
      svg+='  <line x1="'+s.x1.toFixed(1)+'" y1="'+s.y1.toFixed(1)+'" x2="'+s.x2.toFixed(1)+'" y2="'+s.y2.toFixed(1)+'" stroke="'+s.color+'" stroke-width="'+s.size+'"/>\n';
    } else if (s.type==='circle') {
      const r=Math.sqrt((s.x2-s.x1)**2+(s.y2-s.y1)**2);
      svg+='  <circle cx="'+s.x1.toFixed(1)+'" cy="'+s.y1.toFixed(1)+'" r="'+r.toFixed(1)+'" stroke="'+s.color+'" stroke-width="'+s.size+'" fill="'+(s.fill||'none')+'"/>\n';
    } else if (s.type==='rect') {
      svg+='  <rect x="'+Math.min(s.x1,s.x2).toFixed(1)+'" y="'+Math.min(s.y1,s.y2).toFixed(1)+'" width="'+Math.abs(s.x2-s.x1).toFixed(1)+'" height="'+Math.abs(s.y2-s.y1).toFixed(1)+'" stroke="'+s.color+'" stroke-width="'+s.size+'" fill="'+(s.fill||'none')+'"/>\n';
    } else if (s.type==='svg-path') {
      svg+='  <path d="'+s.d+'" stroke="'+s.color+'" stroke-width="'+s.size+'" fill="'+(s.fill||'none')+'"/>\n';
    }
  }
  svg+='</svg>';
  return svg;
}

function saveSVG() {
  const name = prompt('Name:', 'sketch-'+Date.now());
  if (!name) return;
  fetch('/api/save-drawing', {method:'POST', headers:{'Content-Type':'application/json'},
    body:JSON.stringify({name:name, svg:strokesToSVG()})
  }).then(r=>r.json()).then(d=>{ if(d.ok) loadSaved(); });
}

function loadSaved() {
  fetch('/api/drawings').then(r=>r.json()).then(list => {
    const el=document.getElementById('saved-list');
    el.innerHTML='';
    (list||[]).forEach(name => {
      const div=document.createElement('div'); div.className='saved-item';
      div.textContent=name;
      div.onclick=()=>window.open('/assets/drawings/'+name+'.svg');
      el.appendChild(div);
    });
  });
}
loadSaved();
</script>
</body>
</html>`

func registerDrawHandlers(dir string) {
	drawingsDir := filepath.Join(dir, "assets", "drawings")
	os.MkdirAll(drawingsDir, 0755)

	http.HandleFunc("/draw", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, drawHTML)
	})

	http.HandleFunc("/api/save-drawing", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		var req struct {
			Name string `json:"name"`
			SVG  string `json:"svg"`
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if req.Name == "" {
			req.Name = fmt.Sprintf("sketch-%d", time.Now().Unix())
		}
		outFile := filepath.Join(drawingsDir, req.Name+".svg")
		if err := os.WriteFile(outFile, []byte(req.SVG), 0644); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	})

	http.HandleFunc("/api/drawings", func(w http.ResponseWriter, r *http.Request) {
		entries, _ := os.ReadDir(drawingsDir)
		var names []string
		for _, e := range entries {
			name := e.Name()
			if filepath.Ext(name) == ".svg" {
				names = append(names, name[:len(name)-4])
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(names)
	})

	// Auto-trace API — uses potrace to convert bitmap to SVG paths
	http.HandleFunc("/api/trace", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		var req struct {
			Image string `json:"image"` // data URL
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &req); err != nil {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"error":"bad request: %s"}`, err)
			return
		}

		// Decode data URL
		parts := strings.SplitN(req.Image, ",", 2)
		if len(parts) != 2 {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"error":"invalid data URL"}`)
			return
		}
		imgData, err := base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"error":"base64 decode: %s"}`, err)
			return
		}

		// Write temp file
		tmpDir := filepath.Join(os.TempDir(), "akvarelo-trace")
		os.MkdirAll(tmpDir, 0755)
		tmpIn := filepath.Join(tmpDir, "input.png")
		tmpBmp := filepath.Join(tmpDir, "input.bmp")
		tmpOut := filepath.Join(tmpDir, "output.svg")

		if err := os.WriteFile(tmpIn, imgData, 0644); err != nil {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"error":"write temp: %s"}`, err)
			return
		}

		// Convert to BMP (potrace needs PBM/PGM/PPM/BMP)
		cmd := exec.Command("convert", tmpIn, "-colorspace", "gray", "-threshold", "50%", tmpBmp)
		if out, err := cmd.CombinedOutput(); err != nil {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"error":"convert: %s %s"}`, err, string(out))
			return
		}

		// Run potrace
		cmd = exec.Command("potrace", tmpBmp, "-s", "-o", tmpOut, "--flat")
		if out, err := cmd.CombinedOutput(); err != nil {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"error":"potrace: %s %s"}`, err, string(out))
			return
		}

		// Read SVG result
		svgData, err := os.ReadFile(tmpOut)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"error":"read output: %s"}`, err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		result := map[string]string{"svg": string(svgData)}
		json.NewEncoder(w).Encode(result)
	})
}
