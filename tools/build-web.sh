#!/usr/bin/env bash
# Builds the Muninn web page into dist/site: the files from web/, Go's wasm_exec.js and muninn.wasm.
# COMMIT sets the commit shown on the page (default: the current one).
set -euo pipefail
REPO="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$REPO/dist/site"
COMMIT="${COMMIT:-$(git -C "$REPO" rev-parse HEAD)}"
rm -rf "$OUT"
mkdir -p "$OUT"
cp "$REPO"/web/* "$OUT/"
cd "$REPO/analyser"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$OUT/"
GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.commit=$COMMIT" -o "$OUT/muninn.wasm" ./cmd/muninn-web
echo "built $OUT (commit $COMMIT), muninn.wasm $(sha256sum "$OUT/muninn.wasm" | cut -c1-64)"
