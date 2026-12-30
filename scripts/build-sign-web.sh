#!/bin/sh
# Build the SignScore playground for GitHub Pages into ${1:-_site-sign},
# kasboek-style: web-sign/index.html + app.js, the akvarelo sign core
# compiled to WebAssembly, and the lexica the page ships.
#
# The sign core lives in the akvarelo root package (package main), so
# the WASM module is assembled in a scratch dir: sign.go, signlang.go
# and signhand.go copied verbatim, plus web-sign/wasm/main.go as the
# JS bridge. Same code as the CLI -- no second implementation.
#
# Dictionary (lookup) lexica come from the signscore repo, expected at
# ${SIGNSCORE_DIR:-../signscore} (the Pages workflow checks it out
# beside akvarelo). Render lexica (schematic poses) live in examples/.
set -eu
cd "$(dirname "$0")/.."
root=$(pwd)
out=${1:-_site-sign}
signscore=${SIGNSCORE_DIR:-../signscore}
mkdir -p "$out/lexicon-render" "$out/lexicon"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp sign.go signlang.go signhand.go signstyle.go signcontour.go web-sign/wasm/main.go "$tmp/"
cat > "$tmp/go.mod" <<'EOF'
module signscorewasm

go 1.25
EOF
(cd "$tmp" && GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$root/$out/sign.wasm" .)
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/" 2>/dev/null ||
  cp "$(go env GOROOT)/misc/wasm/wasm_exec.js" "$out/"
cp web-sign/index.html web-sign/app.js "$out/"
cp examples/sign-languages.json "$out/engines.json"
# Render lexica: schematic pose sets the signer rig can animate.
cp examples/sign-lexicon-lukapona.json "$out/lexicon-render/lukapona.json"
cp examples/sign-lexicon-signuno.json "$out/lexicon-render/signuno.json"
# ASL render lexicon is generated from the signscore dictionary
# (tools/gen-asl-render-lexicon.py; ASL-LEX 2.0 import, CC BY-NC
# 4.0 adopted, Sehyr et al. 2021 / Caselli et al. 2017).
cp examples/sign-lexicon-asl.json "$out/lexicon-render/asl.json"
# NGT render lexicon is generated from the signscore dictionary
# (tools/gen-ngt-render-lexicon.py); every documented entry renders.
cp examples/sign-lexicon-ngt.json "$out/lexicon-render/ngt.json"
# DGS render lexicon: neutral flagged placeholders for SignDict
# video-link entries (tools/gen-dgs-render-lexicon.py; no phonology
# in source, videos linked never copied/hotlinked).
cp examples/sign-lexicon-dgs.json "$out/lexicon-render/dgs.json"
# IS render lexicon: IX + borrowed ASL fallbacks only (empty
# dictionary; tools/gen-ils-render-lexicon.py + fallback generator).
cp examples/sign-lexicon-ils.json "$out/lexicon-render/ils.json"
# Concept spine: documented forms vs gaps per language; the page
# uses it for borrowed-fallback detail (gap/donor evidence). The
# fallback render entries themselves are already in the render
# lexica above (tools/gen-fallback-lexicon.py).
if [ -f "$signscore/data/concepts.json" ]; then
  cp "$signscore/data/concepts.json" "$out/concepts.json"
else
  echo "warning: $signscore/data/concepts.json missing; fallback detail will degrade" >&2
fi
# Lookup lexica: the signscore dictionaries, provenance and all.
for f in "$signscore"/lexicon/*.json; do
  cp "$f" "$out/lexicon/signscore-$(basename "$f")"
done
# Hero counts, generated from the lexica just shipped so the landing
# numbers cannot drift from the dictionaries on the same page.
python3 - "$out" <<'PYEOF'
import json, os, sys
out = sys.argv[1]
counts = {}
for name in sorted(os.listdir(os.path.join(out, "lexicon"))):
    if not (name.startswith("signscore-") and name.endswith(".json")):
        continue
    with open(os.path.join(out, "lexicon", name)) as fh:
        entries = json.load(fh).get("entries", {})
    counts[name[len("signscore-"):-len(".json")]] = {
        "documented": len(entries),
        "validated": sum(1 for e in entries.values() if e.get("validated")),
    }
with open(os.path.join(out, "counts.json"), "w") as fh:
    json.dump(counts, fh, sort_keys=True)
print("counts.json:", counts)
PYEOF
ls -lh "$out"
