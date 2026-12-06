#!/usr/bin/env bash
# Checks that Muninn's WebAssembly build (as used by the web page) prints exactly what the command line program
# prints and writes (report and findings.json). Without arguments it builds two synthetic logs (hand-made lines, several MB, so the browser stream delivers
# many chunks); with arguments it uses the given console.log files. ADDONS=<folder> also passes a mod folder
# (muninn -addons, the page's mod folder picker).
set -euo pipefail
REPO="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
ARGS=()
for a in "$@"; do
  [ -f "$a" ] || { echo "not a file: $a" >&2; exit 2; }
  ARGS+=("$(realpath "$a")")
done
cd "$REPO/analyser"
go build -o "$WORK/muninn" ./cmd/muninn
GOOS=js GOARCH=wasm go build -o "$WORK/muninn.wasm" ./cmd/muninn-web
EXEC="$(go env GOROOT)/lib/wasm/wasm_exec.js"

logs=("${ARGS[@]}")
if [ ${#logs[@]} -eq 0 ]; then
  for s in a b; do
    mkdir -p "$WORK/$s"
    python3 - "$WORK/$s/console.log" "$s" <<'PY'
import sys
path, s = sys.argv[1], sys.argv[2]
with open(path, "w") as f:
    f.write("Log /p/console.log started at 2026-12-05 20:00:00 (2026-12-05 19:00:00 UTC)\n")
    f.write("2026-12-05 20:00:00.000 ENGINE       : CLI Params: -server x -logStats 1000 -logTime datetime -maxFPS 60 -adminPassword secret\n")
    f.write("2026-12-05 20:00:00.100 ENGINE       : gproj: '/a/Keep_AAAA/addon.gproj' guid: 'AAAA' (packed)\n")
    if s == "a":
        f.write("2026-12-05 20:00:00.100 ENGINE       : gproj: '/a/Heavy_BBBB/addon.gproj' guid: 'BBBB' (packed)\n")
    f.write("2026-12-05 20:00:01.000 SCRIPT       : HGN 1 start version=0.3.0\n")
    for i in range(30000):
        t = 1 + i
        h, m, sec = 20 + t // 3600, t // 60 % 60, t % 60
        mx = 250.0 if (s == "a" and i % 997 == 0) else 17.0 + (i % 7) * 0.3
        dyn = 900 + i // 10
        f.write(f"2026-12-05 {h:02d}:{m:02d}:{sec:02d}.000 DEFAULT      : FPS: 59.0, frame time (avg: {16.5 + dyn / 10000:.1f} ms, min: 2.0 ms, max: {mx:.1f} ms, mean: 16.9 ms, median: 16.8 ms), Mem: {100000 + i} kB, Player: 10, AI: 50, AIChar: 40, Veh: 2 (0), Proj (S: 0, M: 0, G: 0 | 0), Streaming(Dynam: {dyn}, Static: 7000, Disabled: 20 | New: 0, Del: 0, Bump: 0)\n")
        if t % 60 == 0:
            f.write(f"2026-12-05 {h:02d}:{m:02d}:{sec:02d}.000 SCRIPT       : HGN 1 min s=60 frames=3590 worst=250 n50=1 n100=1 hitches=1 self=0\n")
        if s == "a" and i % 997 == 5:
            f.write(f"2026-12-05 {h:02d}:{m:02d}:{sec:02d}.000 SCRIPT       : HGN 1 hitch delay=5000 ms=250 n=1 base=16.7 players=10 ai=40 worst=17,17,250,17 frames=60,60,52,60\n")
PY
    logs+=("$WORK/$s/console.log")
  done
fi

same() {
  local name="$1" cli="$2" web="$3"
  if diff -u "$cli" "$web"; then
    echo "ok   $name ($(wc -l < "$cli") lines)"
  else
    echo "FAIL $name"; exit 1
  fi
}
check() {
  local name="$1"; shift
  if [ "$1" = compare ]; then
    shift
    rm -rf "$WORK/out"
    "$WORK/muninn" compare -o "$WORK/out" "$@" > "$WORK/cli.txt" 2>/dev/null
    cmp -s "$WORK/cli.txt" "$WORK/out/report.txt" || { echo "FAIL $name: report.txt differs from the printed comparison"; exit 1; }
    node "$REPO/tools/web-check.mjs" "$EXEC" "$WORK/muninn.wasm" "$@" > "$WORK/web.txt"
    same "$name" "$WORK/cli.txt" "$WORK/web.txt"
    node "$REPO/tools/web-check.mjs" --findings "$EXEC" "$WORK/muninn.wasm" "$@" > "$WORK/web.json"
    same "$name findings" "$WORK/out/findings.json" "$WORK/web.json"
    return
  fi
  local cliMods=() webMods=()
  if [ -n "${ADDONS:-}" ]; then cliMods=(-addons "$ADDONS"); webMods=(--addons "$ADDONS"); fi
  rm -rf "$WORK/out"
  "$WORK/muninn" -o "$WORK/out" "${cliMods[@]}" "$1" > "$WORK/cli.txt" 2>/dev/null
  cmp -s "$WORK/cli.txt" "$WORK/out/report.txt" || { echo "FAIL $name: report.txt differs from the printed report"; exit 1; }
  node "$REPO/tools/web-check.mjs" "${webMods[@]}" "$EXEC" "$WORK/muninn.wasm" "$1" > "$WORK/web.txt"
  same "$name" "$WORK/cli.txt" "$WORK/web.txt"
  node "$REPO/tools/web-check.mjs" "${webMods[@]}" --findings "$EXEC" "$WORK/muninn.wasm" "$1" > "$WORK/web.json"
  same "${name/report/findings}" "$WORK/out/findings.json" "$WORK/web.json"
  "$WORK/muninn" -o "$WORK/out" "${cliMods[@]}" -intervals 3 -hitches 1 -messages 2 "$1" >/dev/null 2>&1
  node "$REPO/tools/web-check.mjs" "${webMods[@]}" --findings --limits 3,1,2 "$EXEC" "$WORK/muninn.wasm" "$1" > "$WORK/web.json"
  same "${name/report/findings 3,1,2}" "$WORK/out/findings.json" "$WORK/web.json"
}
for l in "${logs[@]}"; do check "report $(basename "$(dirname "$l")")" "$l"; done
if [ ${#logs[@]} -ge 2 ]; then check "compare ${#logs[@]} sessions" compare "${logs[@]}"; fi
