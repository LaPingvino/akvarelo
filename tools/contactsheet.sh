#!/bin/sh
# Render the basic fixture in every style into one HTML contact
# sheet for eyeballing. Usage: tools/contactsheet.sh [out.html] [fixture.lua]
set -eu
cd "$(dirname "$0")/.."
command -v go >/dev/null 2>&1 || PATH="$HOME/opt/go/bin:$PATH"
export PATH
out="${1:-/tmp/akvarelo-contactsheet.html}"
AKVARELO_CONTACT_SHEET="$out" go test -run TestContactSheet -count=1 . >/dev/null
echo "contact sheet: $out"
