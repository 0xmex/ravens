#!/usr/bin/env bash
# Builds the Muninn web page into dist/site: the files from web/, Go's wasm_exec.js and muninn.wasm.
# COMMIT sets the commit shown on the page (default: the current one). The references to style.css, wasm_exec.js,
# app.js and muninn.wasm get "?v=<commit>", so browsers load a new release at once: GitHub Pages sends
# max-age=600 and browsers kept 0.5.0 after the 0.6.0 release (6 December 2026).
set -euo pipefail
REPO="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$REPO/dist/site"
COMMIT="${COMMIT:-$(git -C "$REPO" rev-parse HEAD)}"
rm -rf "$OUT"
mkdir -p "$OUT"
cp "$REPO"/web/* "$OUT/"
cp "$REPO"/muninn/internal/chart/chart.js "$REPO"/muninn/internal/chart/chart.css "$REPO"/muninn/internal/chart/*.woff2 \
  "$REPO"/muninn/internal/chart/OFL-JetBrainsMono.txt "$OUT/"
cd "$REPO/muninn"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$OUT/"
V="${COMMIT:0:12}"
sed -i -e "s|href=\"style.css\"|href=\"style.css?v=$V\"|" -e "s|src=\"wasm_exec.js\"|src=\"wasm_exec.js?v=$V\"|" \
  -e "s|src=\"app.js\"|src=\"app.js?v=$V\"|" -e "s|href=\"chart.css\"|href=\"chart.css?v=$V\"|" \
  -e "s|src=\"chart.js\"|src=\"chart.js?v=$V\"|" -e "s|src=\"initcost.js\"|src=\"initcost.js?v=$V\"|" \
  -e "s|src=\"budget.js\"|src=\"budget.js?v=$V\"|" -e "s|src=\"measure.js\"|src=\"measure.js?v=$V\"|" -e "s|src=\"reports.js\"|src=\"reports.js?v=$V\"|" -e "s|src=\"deps.js\"|src=\"deps.js?v=$V\"|" "$OUT/index.html"
sed -i "s|fetch(\"muninn.wasm\")|fetch(\"muninn.wasm?v=$V\")|" "$OUT/app.js"
for ref in "style.css?v=$V" "wasm_exec.js?v=$V" "app.js?v=$V" "chart.css?v=$V" "chart.js?v=$V" "initcost.js?v=$V" "budget.js?v=$V" "measure.js?v=$V"; do
  grep -qF "$ref" "$OUT/index.html" || { echo "build-web: $ref not set in index.html" >&2; exit 1; }
done
grep -qF "muninn.wasm?v=$V" "$OUT/app.js" || { echo "build-web: muninn.wasm?v= not set in app.js" >&2; exit 1; }
# the guide for players as pages of the site, from the same Markdown as on GitHub
go run ./cmd/mdpage -lang en -title "Huginn for players – Muninn (Ravens)" "$REPO/docs/PLAYER.md" > "$OUT/players.html"
go run ./cmd/mdpage -lang de -title "Huginn für Spieler – Muninn (Ravens)" "$REPO/docs/PLAYER.de.md" > "$OUT/players.de.html"
sed -i "s|href=\"style.css\"|href=\"style.css?v=$V\"|" "$OUT/players.html" "$OUT/players.de.html"
cp "$REPO/docs/player-chart.png" "$REPO/docs/player-chart-dark.png" "$OUT/"
GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.commit=$COMMIT" -o "$OUT/muninn.wasm" ./cmd/muninn-web
echo "built $OUT (commit $COMMIT), muninn.wasm $(sha256sum "$OUT/muninn.wasm" | cut -c1-64)"
