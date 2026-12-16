package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// FileChange records a detected file change
type FileChange struct {
	Path      string `json:"path"`
	Kind      string `json:"kind"` // "fountain", "character", "drawing"
	Timestamp string `json:"timestamp"`
	Status    string `json:"status"` // "detected", "regenerated", "failed"
	Error     string `json:"error,omitempty"`
}

// ChangeLog holds the list of recent changes and provides thread-safe access
type ChangeLog struct {
	mu      sync.Mutex
	Changes []FileChange `json:"changes"`
	logFile string
}

func newChangeLog(projectDir string) *ChangeLog {
	cl := &ChangeLog{
		logFile: filepath.Join(projectDir, "changes.json"),
	}
	// Load existing log
	data, err := os.ReadFile(cl.logFile)
	if err == nil {
		json.Unmarshal(data, &cl.Changes)
	}
	return cl
}

func (cl *ChangeLog) add(change FileChange) {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	cl.Changes = append(cl.Changes, change)
	// Keep only the last 100 changes
	if len(cl.Changes) > 100 {
		cl.Changes = cl.Changes[len(cl.Changes)-100:]
	}
	cl.save()
}

func (cl *ChangeLog) updateLast(status, errMsg string) {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if len(cl.Changes) > 0 {
		cl.Changes[len(cl.Changes)-1].Status = status
		cl.Changes[len(cl.Changes)-1].Error = errMsg
		cl.save()
	}
}

func (cl *ChangeLog) updateByPath(path, status, errMsg string) {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	// Find the most recent change with this path
	for i := len(cl.Changes) - 1; i >= 0; i-- {
		if cl.Changes[i].Path == path {
			cl.Changes[i].Status = status
			cl.Changes[i].Error = errMsg
			break
		}
	}
	cl.save()
}

func (cl *ChangeLog) getAll() []FileChange {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	result := make([]FileChange, len(cl.Changes))
	copy(result, cl.Changes)
	return result
}

func (cl *ChangeLog) save() {
	data, err := json.MarshalIndent(cl.Changes, "", "  ")
	if err == nil {
		os.WriteFile(cl.logFile, data, 0644)
	}
}

// mtimeCache tracks file modification times for polling
type mtimeCache map[string]time.Time

// watchProject polls a project directory for changes every pollInterval
func watchProject(projectDir, luaDir string, pollInterval time.Duration) {
	charDir := filepath.Join(projectDir, "characters")
	scenesDir := filepath.Join(projectDir, "scenes")
	outputDir := filepath.Join(projectDir, "output")
	screenplayDir := filepath.Join(projectDir, "screenplay")
	drawingsDir := filepath.Join(projectDir, "assets", "drawings")

	os.MkdirAll(outputDir, 0755)
	os.MkdirAll(scenesDir, 0755)

	changeLog := newChangeLog(projectDir)
	mtimes := make(mtimeCache)

	// Initial scan to populate mtimes
	scanDir(screenplayDir, ".fountain", mtimes)
	scanDir(charDir, ".json", mtimes)
	scanDir(drawingsDir, ".svg", mtimes)

	fmt.Printf("Watching project: %s\n", projectDir)
	fmt.Printf("  Screenplay: %s\n", screenplayDir)
	fmt.Printf("  Characters: %s\n", charDir)
	fmt.Printf("  Drawings:   %s\n", drawingsDir)
	fmt.Printf("  Poll interval: %v\n", pollInterval)
	fmt.Println("Press Ctrl+C to stop.")

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for range ticker.C {
		// Check fountain files
		checkDir(screenplayDir, ".fountain", mtimes, func(path string) {
			rel, _ := filepath.Rel(projectDir, path)
			fmt.Printf("[%s] Changed: %s\n", time.Now().Format("15:04:05"), rel)
			change := FileChange{
				Path:      rel,
				Kind:      "fountain",
				Timestamp: time.Now().Format(time.RFC3339),
				Status:    "detected",
			}
			changeLog.add(change)

			// Auto-regenerate: fountain -> scene JSONs
			err := processFountain(path, scenesDir, charDir)
			if err != nil {
				fmt.Printf("  ERROR: %v\n", err)
				changeLog.updateByPath(rel, "failed", err.Error())
			} else {
				fmt.Printf("  Regenerated scene JSONs from %s\n", rel)
				// Also regenerate Lottie from updated scenes
				regenErr := regenerateAllScenes(scenesDir, outputDir, charDir, luaDir)
				if regenErr != nil {
					fmt.Printf("  ERROR regenerating Lottie: %v\n", regenErr)
					changeLog.updateByPath(rel, "failed", regenErr.Error())
				} else {
					changeLog.updateByPath(rel, "regenerated", "")
				}
			}
		})

		// Check character files
		checkDir(charDir, ".json", mtimes, func(path string) {
			rel, _ := filepath.Rel(projectDir, path)
			fmt.Printf("[%s] Changed: %s\n", time.Now().Format("15:04:05"), rel)
			change := FileChange{
				Path:      rel,
				Kind:      "character",
				Timestamp: time.Now().Format(time.RFC3339),
				Status:    "detected",
			}
			changeLog.add(change)

			// Regenerate all scenes that might use this character
			err := regenerateAllScenes(scenesDir, outputDir, charDir, luaDir)
			if err != nil {
				fmt.Printf("  ERROR: %v\n", err)
				changeLog.updateByPath(rel, "failed", err.Error())
			} else {
				fmt.Printf("  Regenerated Lottie outputs after character change\n")
				changeLog.updateByPath(rel, "regenerated", "")
			}
		})

		// Check drawing files
		checkDir(drawingsDir, ".svg", mtimes, func(path string) {
			rel, _ := filepath.Rel(projectDir, path)
			fmt.Printf("[%s] New/changed drawing: %s\n", time.Now().Format("15:04:05"), rel)
			change := FileChange{
				Path:      rel,
				Kind:      "drawing",
				Timestamp: time.Now().Format(time.RFC3339),
				Status:    "detected",
			}
			changeLog.add(change)
			// Drawings are just logged for review, no auto-regen
		})
	}
}

// scanDir populates the mtime cache for all matching files in a directory
func scanDir(dir, ext string, cache mtimeCache) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ext {
			continue
		}
		path := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		cache[path] = info.ModTime()
	}
}

// checkDir looks for new or modified files and calls onChange for each
func checkDir(dir, ext string, cache mtimeCache, onChange func(string)) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ext {
			continue
		}
		path := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		mtime := info.ModTime()
		if prev, ok := cache[path]; !ok || mtime.After(prev) {
			cache[path] = mtime
			if ok {
				// Only trigger onChange for files that existed before (skip initial)
				onChange(path)
			}
		}
	}
}

// regenerateAllScenes re-generates Lottie JSON for all scene files
func regenerateAllScenes(scenesDir, outputDir, charDir, luaDir string) error {
	entries, err := os.ReadDir(scenesDir)
	if err != nil {
		return fmt.Errorf("reading scenes dir: %w", err)
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		if err := generate(filepath.Join(scenesDir, e.Name()), outputDir, charDir, luaDir); err != nil {
			return fmt.Errorf("generating %s: %w", e.Name(), err)
		}
	}
	return nil
}

// registerChangesHandler adds the /changes web UI and API endpoints
func registerChangesHandler(projectDir string) {
	changeLog := newChangeLog(projectDir)

	// API: list changes
	http.HandleFunc("/api/changes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(changeLog.getAll())
	})

	// API: trigger regeneration for a specific change
	http.HandleFunc("/api/regenerate", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST required", 405)
			return
		}
		path := r.URL.Query().Get("path")
		kind := r.URL.Query().Get("kind")
		if path == "" || kind == "" {
			http.Error(w, "path and kind required", 400)
			return
		}

		baseDir, _ := os.Getwd()
		luaDir := filepath.Join(baseDir, "lua")
		charDir := filepath.Join(projectDir, "characters")
		scenesDir := filepath.Join(projectDir, "scenes")
		outputDir := filepath.Join(projectDir, "output")

		var err error
		fullPath := filepath.Join(projectDir, path)

		switch kind {
		case "fountain":
			err = processFountain(fullPath, scenesDir, charDir)
			if err == nil {
				err = regenerateAllScenes(scenesDir, outputDir, charDir, luaDir)
			}
		case "character":
			err = regenerateAllScenes(scenesDir, outputDir, charDir, luaDir)
		case "drawing":
			// No auto-regeneration for drawings
		}

		if err != nil {
			changeLog.updateByPath(path, "failed", err.Error())
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"ok":false,"error":"%s"}`, err.Error())
		} else {
			changeLog.updateByPath(path, "regenerated", "")
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"ok":true}`)
		}
	})

	// HTML page
	http.HandleFunc("/changes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, changesHTML)
	})
}

const changesHTML = `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>Akvarelo — Ŝanĝoj / Changes</title>
<style>
  * { margin: 0; padding: 0; box-sizing: border-box; }
  body { background: #1a1a1a; color: #eee; font-family: sans-serif; }
  header { padding: 0.8rem 1rem; background: #222; border-bottom: 1px solid #444; display: flex; align-items: center; gap: 2rem; }
  header h1 { font-size: 1.1rem; }
  header a { color: #8af; font-size: 0.9rem; }
  .container { max-width: 960px; margin: 2rem auto; padding: 0 1rem; }
  .empty { color: #888; font-style: italic; padding: 2rem 0; }
  table { width: 100%; border-collapse: collapse; }
  th { text-align: left; padding: 0.5rem; border-bottom: 2px solid #444; color: #aaa; font-size: 0.85rem; }
  td { padding: 0.5rem; border-bottom: 1px solid #333; font-size: 0.9rem; }
  .kind { display: inline-block; padding: 0.15rem 0.5rem; border-radius: 3px; font-size: 0.75rem; font-weight: bold; }
  .kind-fountain { background: #2a4a3a; color: #6d6; }
  .kind-character { background: #4a3a2a; color: #da6; }
  .kind-drawing { background: #2a3a4a; color: #6ad; }
  .status { font-size: 0.8rem; }
  .status-detected { color: #aaa; }
  .status-regenerated { color: #6d6; }
  .status-failed { color: #f66; }
  .error-msg { color: #f66; font-size: 0.75rem; display: block; margin-top: 0.2rem; }
  .btn { padding: 0.25rem 0.7rem; background: #335; color: #8af; border: 1px solid #557;
         border-radius: 3px; cursor: pointer; font-size: 0.8rem; }
  .btn:hover { background: #446; }
  .btn:disabled { opacity: 0.5; cursor: default; }
  .auto-refresh { color: #888; font-size: 0.8rem; margin-left: auto; }
</style>
</head>
<body>
<header>
  <h1>Ŝanĝoj / Changes</h1>
  <a href="/">Antauvido</a>
  <a href="/characters">Karakteroj</a>
  <a href="/draw">Desegni</a>
  <span class="auto-refresh">Auto-refresh: 5s</span>
</header>
<div class="container">
  <div id="content"><p class="empty">Loading...</p></div>
</div>

<script>
function kindClass(kind) {
  return 'kind kind-' + kind;
}

function statusClass(status) {
  return 'status status-' + status;
}

function timeAgo(ts) {
  const d = new Date(ts);
  const now = new Date();
  const sec = Math.floor((now - d) / 1000);
  if (sec < 60) return sec + 's ago';
  if (sec < 3600) return Math.floor(sec/60) + 'm ago';
  if (sec < 86400) return Math.floor(sec/3600) + 'h ago';
  return d.toLocaleDateString();
}

async function regenerate(path, kind, btn) {
  btn.disabled = true;
  btn.textContent = '...';
  try {
    const res = await fetch('/api/regenerate?path=' + encodeURIComponent(path) + '&kind=' + encodeURIComponent(kind), {method: 'POST'});
    const data = await res.json();
    if (data.ok) {
      btn.textContent = 'Done';
    } else {
      btn.textContent = 'Failed';
    }
  } catch(e) {
    btn.textContent = 'Error';
  }
  setTimeout(loadChanges, 1000);
}

async function loadChanges() {
  try {
    const res = await fetch('/api/changes');
    const changes = await res.json();
    const el = document.getElementById('content');

    if (!changes || changes.length === 0) {
      el.innerHTML = '<p class="empty">No changes detected yet. Run "akvarelo watch" to start monitoring files.</p>';
      return;
    }

    let html = '<table><thead><tr><th>Time</th><th>File</th><th>Type</th><th>Status</th><th></th></tr></thead><tbody>';
    // Show newest first
    const sorted = changes.slice().reverse();
    for (const c of sorted) {
      html += '<tr>';
      html += '<td>' + timeAgo(c.timestamp) + '</td>';
      html += '<td>' + c.path + '</td>';
      html += '<td><span class="' + kindClass(c.kind) + '">' + c.kind + '</span></td>';
      html += '<td><span class="' + statusClass(c.status) + '">' + c.status + '</span>';
      if (c.error) html += '<span class="error-msg">' + c.error + '</span>';
      html += '</td>';
      html += '<td>';
      if (c.kind !== 'drawing') {
        html += '<button class="btn" onclick="regenerate(\'' + c.path.replace(/'/g, "\\'") + '\', \'' + c.kind + '\', this)">Regenerate</button>';
      }
      html += '</td>';
      html += '</tr>';
    }
    html += '</tbody></table>';
    el.innerHTML = html;
  } catch(e) {
    // silently retry
  }
}

loadChanges();
setInterval(loadChanges, 5000);
</script>
</body>
</html>`
