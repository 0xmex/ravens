# Ravens: concept 0.1

5 December 2026. Ravens has two parts named after Odin's ravens: **Huginn** (thought), the mod that collects data on
the server and, opt-in, on clients; **Muninn** (memory), the offline analyser that reads the logs and Huginn's files
and writes the report.

## Goal

Help server admins analyse a modset and test new mods: what costs server performance, when, and which mod is likely
behind it. The result is a `report.txt` in the server's session log folder that an admin can read, plus a compact
`findings.json` that can be handed to an AI for deeper analysis.

The mod only observes. It never stops, changes or unloads scripts or mods.

## What is measurable (verified on 5 December 2026)

| Source | What it gives | Cost | Reference |
|---|---|---|---|
| Server parameter `-logStats <ms>` | One line per interval in console.log: `FPS: 60.0, frame time (avg, min, max, mean, median), Mem: <kB>, Player, AI, AIChar, Veh, Proj (S, M, G), Streaming(Dynam, Static, Disabled, New, Del, Bump)` | none, engine built in | QM dev server runs with `-logStats 60000`, see `~/arma/quartermaster/testdata/server/run.sh` and its logs |
| `System.GetFPS()` | Current FPS, from script | negligible | `scripts/Game/Network/NetworkedStats/Stats/SCR_ServerFPSNetworkedStat.c:24` |
| `System.MemoryAllocationKB()` | Allocated memory, from script | negligible | `scripts/Game/Network/NetworkedStats/Stats/SCR_MemoryNetworkedStat.c:31` |
| `$logs:` file system | Writing files into the current session log folder | file I/O, keep rare | `scripts/Game/GameMode/Statistics/SCR_GameModeStatistics.c:458` (`FileIO.OpenFile("$logs:/" + filename, FileMode.WRITE)`) |
| console.log `SCRIPT (W)` / `(E)` lines | Warnings and errors with the script path, e.g. `@"scripts/Game/....c,787"` | none (offline) | any server console.log |
| console.log `Module: Game; loaded Nx files; Nx classes; used N K of static memory` | Script init size of the whole modset | none (offline) | QM design, risk "Script init budget": with/without QM measured +332 K |
| console.log `PROFILING : <step> took: N ms` | Start-up phases: compiling, entities load, CreateEntities, Game::LoadEntities, road networks, string tables | none (offline) | any server console.log |
| console.log `gproj: '<path>/<Name>_<GUID>/addon.gproj' guid: '<GUID>'` | Loaded addons with folder name and GUID | none | any server console.log |
| Workbench script profiler | Time per script function with file path | only in Workbench, not on a live server | to be documented for admins |

Not measurable from a mod: how long the scripts of other mods run. Enforce Script has no hook for timing foreign
functions. Attribution to a mod therefore comes from the logs (errors and warnings carry a path), from start-up
comparisons (with and without a mod), and for silent slow scripts from the Workbench profiler.

Still to verify before use: the Workshop API for dependency lookup; `System.GetTickCount` or another millisecond clock in script; how a script path in a
warning maps to an addon when several addons ship the same path (modded classes); whether a mod can read the
`-logStats` values directly instead of parsing the log; file write limits on rented servers (`$logs:` vs `$profile:`).

## Server requirements for a good analysis

Recommended start parameters (verified on 5 December 2026 with the Linux dedicated server):

- `-logStats 10000`: one stats line every 10 s. Each line carries avg/min/max frame time of its interval, so 10 s
  locates a drop six times better than 60 s. Cost: one log line per interval (about 3 MB per day at 10 s). 60000
  still works but only gives a minute grid.
- `-logTime datetime`: every line in console.log, script.log and error.log starts with `2026-12-05 17:47:22.605`.
  Without it the default is `17:47:22.605` (no date, the analyser counts days from the file header; long sessions
  past midnight become guesswork). `-logTime none` removes timestamps completely, then only counts are possible.
  Unknown values are silently ignored (default format). There is no Unix time option.

Each log file header gives local start time and UTC (`started at 2026-12-05 17:47:22 (2026-12-05 16:47:22 UTC)`),
so the analyser converts every timestamp to Unix milliseconds (UTC) internally. `report.txt` shows server time
`HH:MM:SS.mmm` (easy to find in console.log), `findings.json` uses Unix milliseconds.

console.log logs the full command line: `ENGINE : CLI Params: -server ... -logStats 10000 -logTime datetime`. The
analyser reads it, warns when `-logStats` or `-logTime datetime` is missing, and puts the parameters into
`findings.json`. It must redact secrets such as `-adminPassword` and `-rconPassword` before writing anything.

Test server: `tools/run-server.sh` (vanilla Conflict Arland by default, `MODS=guid,guid` for a modset).

## Parts

### 1. Huginn, the mod (server side, lightweight)

- Samples `System.GetFPS()` and `System.MemoryAllocationKB()` once per second into a ring buffer (fixed size, no
  allocation per sample, no static tables).
- Detects drops: FPS below a threshold (config, default for example 20) or a sudden fall against the moving average.
  For each drop it records the time and the context of the moment: player count, AI count, recent events in the last
  seconds (player joined or left, respawn wave, GM placements, vehicle spawns), as far as vanilla events offer them
  cheaply.
- Memory trend: growth per hour over the session (leak suspicion).
- Writes `$logs:huginn_report.txt` and `$logs:huginn_findings.json` every N minutes (default 10) and at shutdown.
  No analysis on the server beyond simple thresholds, so the mod cannot cause drops itself.
- Config in `$profile:Huginn/config.json` (thresholds, intervals), created with defaults on first start.

### 1b. Client probe (opt-in, decided 5 December 2026)

Every mod in the server's mod list is loaded by all clients (PC and consoles), so the mod can also measure on clients.
Goal: tell server lag, client lag and network problems apart. The client only measures and sends rarely; the server
collects, checks and writes everything.

- **Player setting, off by default:** own tab in the game options, "Send performance data to the server" (on/off).
  Admins ask players to switch it on before an event they want to analyse. Stored client-side in a
  `HGN_Settings : ModuleGameSettings` module (vanilla pattern: `scripts/Game/Global/SCR_GameplaySettings.c:9`, read via
  `GetGame().GetGameUserSettings().GetModule(...)`, `scripts/Game/Global/Functions.c:23`; CSI saves with
  `GetGame().SaveUserSettings()`). Switching it on during a session takes effect at once.
- **Options tab:** a layout override of `UI/layouts/Menus/SettingsMenu/SettingsSuperMenu.layout` that only adds one
  `SCR_TabViewContent` entry (tab layout, button text, identifier) to `SCR_TabViewComponent` `{546B27D01CA8A38D}`. ACE
  (`ACECoreDev`, tab `ace-anvil`) and CSI (`COALITIONSquadInterface`, tab `CSI`) do exactly this and coexist. The tab
  script extends `SCR_SettingsSubMenuBase` (`scripts/Game/UI/Menu/SettingsMenu/SCR_SettingsSubMenuBase.c:1`), like
  `ACE_SettingsSubMenu` and `CSI_SettingsSubMenu`. Ben creates the layouts in Workbench (override in addon); no
  hand-made layout files or GUIDs.
- **Data:** while on, the client samples FPS, frame time and memory with the same sampler as the server (to verify:
  `System.GetFPS()` and `System.MemoryAllocationKB()` on clients) and sends one small summary per minute (FPS min/avg,
  worst frame time with time, memory). Network quality is already in the server's `-logStats` line per client.
- **Platform comes from the server, not the client:** `PlayerManager.GetPlatformKind(playerId)`
  (`scripts/Game/generated/Network/PlayerManager.c:58`, values STEAM, XBOX, PSN, NONE, see
  `scripts/Game/Global/Functions.c:40-49`). The server looks it up once when a player joins and writes it to its log
  and report, for every player, also without the setting (platform icons are public in game anyway). Cheaper than
  sending it with every message, and a client cannot fake it. To verify on the dedicated server for remote players.
- **Trust and privacy:** the server caps message size and rate and drops implausible values; client data is a hint,
  never a decision. Reports show players as pseudonyms (player A, B, ...) with platform, no names or Identity IDs.
  Admins can switch the client probe off in the server config.
- **Languages:** all user-facing text in the 13 languages Reforger offers, same workflow as Quartermaster: a CSV as
  source of truth (English source, German reviewed, others drafts until a native speaker reviews them), string tables
  generated by a script (QM: `translations/qm_strings.csv`, `tools/qm_strings.py`). No hardcoded user-facing text.
- **Offline extra:** a player can run the analyser on their own client `console.log` (best with `-logTime datetime`
  in the game's launch options) and send it to the admin, who lays it next to the server log.

### 2. Muninn, the analyser (offline, Go, one file per platform)

Written in Go (decided 5 December 2026): one static binary per platform (Windows, Linux, macOS), cross-compiled
from Linux, no runtime to install, standard library only. Admins download it from GitHub releases (with SHA256
checksums) and run it on a log folder; most will run it on Windows with logs downloaded from a rented server.
No AppImage needed, the Linux binary already runs without installation. Later option: the same code compiled to
WebAssembly as a web page where the logs never leave the browser. Windows code signing is an open question
(without it SmartScreen warns on first start). Code: `analyser/`, tests with `go test ./...`.


Input: a session log folder (`console.log`, `script.log`, `error.log`, the mod's report and findings). Output: a
`report.txt` (and the same as JSON) with:

- **Modset**: loaded addons from the `gproj:` lines (name, GUID), completed with dependencies and versions. Source
  order: the packages' own metadata where available (each Workshop download has `ServerData.json` with id, name,
  version and `dependencies` [{assetId, assetName, version}], verified on 5 December 2026), then a Workshop lookup
  for anything missing (optional, needs network, API still to verify). The result is the full modset with the
  dependency tree, so findings can name the mod a dependency was pulled in by.

- **Server FPS**: timeline from `-logStats` and the mod, worst minutes, drops with their context.
- **Script errors and warnings per mod**: counts and rate per minute, the noisiest paths, mapped to the addon.
  Error floods are a common real cause of drops.
- **Start-up costs**: total static script memory, files and classes; the slow start-up phases.
- **Correlation**: log lines in the seconds around each drop.
- **Hints**: plain-language findings ranked by impact ("Mod X logs 400 errors per minute, starting with ...").

Optional, as a separate command: **init cost per mod**. Compile-only runs of the dedicated server, each with one mod
left out, compare `used N K of static memory` and compile time. Runs on Ben's Linux server without players, like
QM's `testdata/server/compile-check-mods.sh`. Needs dependency handling (a mod that others depend on cannot be left
out alone).

### 3. Report for an AI

`findings.json`: compact, no raw logs, every finding with evidence lines (shortened), the modset with GUIDs and
versions, server parameters, and the time range. Small enough to paste into a chat.

## Milestones (proposal)

1. **Analyser first**, on existing logs only: log reader (both timestamp formats), CLI params, `-logStats`, warnings
   and errors per mod, start-up costs, modset with dependencies, report.
   Gives value with zero risk and no mod needed. Test data: QM dev server logs.
2. **Mod**: sampler, drop detection with context, report files in `$logs:`.
   2b. **Client probe**: options tab with the opt-in setting (13 languages), client sampler, summaries to the server,
   platform per player from the server.
3. **Correlation and hints** in the analyser, reading the mod's files.
4. **Init cost per mod** command.
5. Workshop release (console compatible: scripts only, small).

## Open questions for Ben

- Public Workshop mod or for the group only?
- Should the analyser also run as a website (WebAssembly) besides the binaries?
