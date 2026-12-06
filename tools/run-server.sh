#!/usr/bin/env bash
# Local dedicated server for Ravens test sessions, adapted from Quartermaster's testdata/server/run.sh.
# Runs in command line mode (a JSON config via -config cannot be combined with -addons).
#
# Environment:
#   SCENARIO   scenario resource, default vanilla Conflict Arland
#   MODS       comma-separated mod GUIDs, loaded from the game client's download folder
#   LOCALMODS  comma-separated GUIDs of unpacked projects in this repo (e.g. Huginn), loaded from the repo folder
#   LOGSTATS   -logStats interval in ms, default 10000 (Ravens recommendation)
#   PROFILE    server profile folder, default <repo>/testdata/server/profile (git-ignored)
#   DEFINES    comma-separated script defines, e.g. HGN_TEST (Huginn test stalls, never on a live server)
#   ADMINPW    admin password, only passed when set
#   SERVERBIN  server executable, default ArmaReforgerServer; ArmaReforgerServerDiag for the diag build
# Extra arguments are passed on to the server unchanged.
# The server listens on UDP 2001: the port is a config file entry (bindPort/publicPort), not a startup parameter,
# and command line mode has no config file (test 6 December 2026: -bindPort 2021 was ignored, it listened on 2001).
# Do not run it next to another local server on 2001 (QM's test server).
# Join from the client (Steam launch options of Arma Reforger), Huginn loaded from this repo:
#   -addonsDir "Z:\home\ben\arma\ravens" -addons [<MODS GUIDs>,]6B0B5C75E278A8F2 -client 10.13.24.50:2001
# with MODS=... put the same GUIDs before Huginn's (the server loads LOCALMODS last; another order fails the join
# with "checksum of loaded addons or their order does not match"). Use the machine's LAN address: Reforger rejects
# a client on 127.0.0.1.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="$(dirname "$HERE")"
SERVER="$HOME/.local/share/Steam/steamapps/common/Arma Reforger Server"
GAMEADDONS="$HOME/.local/share/Steam/steamapps/compatdata/1874880/pfx/drive_c/users/steamuser/Documents/My Games/ArmaReforger/addons"
PROFILE="${PROFILE:-$REPO/testdata/server/profile}"
mkdir -p "$PROFILE"

ARGS=(
  -server "${SCENARIO:-{C41618FD18E9D714\}Missions/23_Campaign_Arland.conf}"
  -profile "$PROFILE"
  -maxFPS 60
  -logStats "${LOGSTATS:-10000}"
  -logTime datetime
)
# -addonsDir takes a comma-separated list (BI wiki, Startup Parameters)
DIRS=() IDS=()
if [ -n "${MODS:-}" ]; then
  DIRS+=("$GAMEADDONS") IDS+=("$MODS")
fi
if [ -n "${LOCALMODS:-}" ]; then
  DIRS+=("$REPO") IDS+=("$LOCALMODS")
fi
if [ ${#IDS[@]} -gt 0 ]; then
  ARGS+=(-addonsDir "$(IFS=,; echo "${DIRS[*]}")" -addons "$(IFS=,; echo "${IDS[*]}")")
fi
# -scrDefine sets a script preprocessor definition, one parameter per name (BI wiki, Startup Parameters)
if [ -n "${DEFINES:-}" ]; then
  IFS=, read -ra DEFS <<< "$DEFINES"
  for d in "${DEFS[@]}"; do ARGS+=(-scrDefine "$d"); done
fi
if [ -n "${ADMINPW:-}" ]; then
  ARGS+=(-adminPassword "$ADMINPW")
fi

cd "$SERVER"
exec ./"${SERVERBIN:-ArmaReforgerServer}" "${ARGS[@]}" "$@"
