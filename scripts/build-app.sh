#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

mkdir -p public/static/css public/static/js public/charts
cp web/index.html public/index.html
cp web/static/css/app.css public/static/css/app.css
cp web/static/js/app.js public/static/js/app.js
cp web/static/js/strategy.js public/static/js/strategy.js
cp web/static/js/hosted.js public/static/js/hosted.js
cp data/strategy/default.json public/charts/default.json
cp data/strategy/4d-s17-das.json public/charts/4d-s17-das.json
cp /usr/lib/go-1.22/misc/wasm/wasm_exec.js public/wasm_exec.js

GOTOOLCHAIN=local GOOS=js GOARCH=wasm go build -o public/king.wasm ./cmd/wasm
echo "built public/ ($(du -h public/king.wasm | awk '{print $1}') wasm)"
