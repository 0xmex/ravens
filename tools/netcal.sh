#!/usr/bin/env bash
# Network calibration for Ravens: what do -logStats PktLoss/Rtt and the engine's connection stats mean?
#
# Adds packet loss and delay in steps with tc netem to the game traffic (UDP port 2001) of a local test server and a
# client on the same machine, and writes when each step started to a stage file. tools/netcal-eval.py then compares
# every step with the server's -logStats lines and Huginn's "HGN netcal" lines (Huginn built with HGN_NETCAL).
#
# Needs root (tc). Client and server on this machine talk over lo, so lo is shaped, but only UDP port 2001:
# source port 2001 is server -> client, destination port 2001 is client -> server.
#
#   sudo tools/netcal.sh            run all steps (about 17 minutes), the client must be in the game before
#   sudo tools/netcal.sh clear      remove the shaping (also done on exit and Ctrl+C)
#
# Environment: PORT (2001), DEV (lo), STEP_S (90 seconds per step), PROFILE (the server profile, for the stall file),
# STAGES (stage file, default testdata/netcal/stages.txt).
set -euo pipefail

REPO="$(cd "$(dirname "$0")/.." && pwd)"
PORT="${PORT:-2001}"
DEV="${DEV:-lo}"
STEP_S="${STEP_S:-90}"
PROFILE="${PROFILE:-$REPO/testdata/server/profile}"
STALL="$PROFILE/profile/hgn_netcal_stall"
STAGES="${STAGES:-$REPO/testdata/netcal/stages.txt}"

clear_all() {
  tc qdisc del dev "$DEV" root 2>/dev/null || true
  rm -f "$STALL"
}

if [ "${1:-}" = clear ]; then
  clear_all
  echo "netcal: shaping on $DEV removed"
  exit 0
fi
if [ "$(id -u)" != 0 ]; then
  echo "netcal: needs root for tc, run with sudo" >&2
  exit 1
fi

trap 'clear_all; echo "netcal: shaping removed"' EXIT
clear_all

# prio with 4 bands, everything to band 1 by default; band 3 (1:3) client -> server, band 4 (1:4) server -> client
tc qdisc add dev "$DEV" root handle 1: prio bands 4 priomap 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0
tc qdisc add dev "$DEV" parent 1:3 handle 30: netem delay 0ms
tc qdisc add dev "$DEV" parent 1:4 handle 40: netem delay 0ms
tc filter add dev "$DEV" parent 1: protocol ip prio 1 u32 match ip protocol 17 0xff match ip dport "$PORT" 0xffff flowid 1:3
tc filter add dev "$DEV" parent 1: protocol ip prio 2 u32 match ip protocol 17 0xff match ip sport "$PORT" 0xffff flowid 1:4

mkdir -p "$(dirname "$STAGES")"
: > "$STAGES"
[ -n "${SUDO_UID:-}" ] && chown "$SUDO_UID:${SUDO_GID:-$SUDO_UID}" "$(dirname "$STAGES")" "$STAGES"

# step <name> <server->client netem> <client->server netem> [stall]
step() {
  local name="$1" s2c="$2" c2s="$3" stall="${4:-}"
  # shellcheck disable=SC2086
  tc qdisc change dev "$DEV" parent 1:4 handle 40: netem $s2c
  # shellcheck disable=SC2086
  tc qdisc change dev "$DEV" parent 1:3 handle 30: netem $c2s
  if [ -n "$stall" ]; then touch "$STALL"; else rm -f "$STALL"; fi
  printf '%s %s | s2c: %s | c2s: %s%s\n' "$(date '+%Y-%m-%d %H:%M:%S.%3N')" "$name" "$s2c" "$c2s" "${stall:+ | server stall}" | tee -a "$STAGES"
  sleep "$STEP_S"
}

N="delay 0ms"
step baseline        "$N"                       "$N"
step loss1-s2c       "loss 1%"                  "$N"
step loss5-s2c       "loss 5%"                  "$N"
step loss20-s2c      "loss 20%"                 "$N"
step loss5-c2s       "$N"                       "loss 5%"
step delay50-s2c     "delay 50ms"               "$N"
step delay150-s2c    "delay 150ms"              "$N"
step delay50-both    "delay 50ms"               "delay 50ms"
step jitter-s2c      "delay 50ms 40ms"          "$N"
step stall           "$N"                       "$N"         stall
step baseline-end    "$N"                       "$N"
printf '%s end\n' "$(date '+%Y-%m-%d %H:%M:%S.%3N')" | tee -a "$STAGES"
