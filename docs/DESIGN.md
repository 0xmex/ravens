# Ravens: design 0.6

5 December 2026 · Ben

Ravens has two parts named after Odin's ravens: **Huginn** (thought), the mod that collects data on the server and,
opt-in, on clients; **Muninn** (memory), the offline analyser that reads the logs and Huginn's lines and writes the
report. This document is the single source for implementation. Version 0.2 (concept) set the attribution order and
Huginn's output; 0.3 (5 December 2026) records the frame sampler and the hitch detection as built and tested, and
takes over QM's versioning; 0.4 (6 December 2026) records the entity census and the modset from script; 0.5 (6 December 2026) the events
around a hitch; 0.6 (6 December 2026) report.txt and findings.json. Admin
documentation: [ADMIN.md](ADMIN.md); changes per release: [CHANGELOG.md](../CHANGELOG.md).

## Versioning

`<Reforger major>.<Reforger minor>.<release>` from the first public release on (decided by Ben on 6 December
2026): the Reforger version the release is built for, then a release counter from 0 that starts again with each
new Reforger version. The first public release is 1.9.0, then 1.9.1, 1.9.2 and so on; for Reforger 1.10 the
next is 1.10.0. `0.x.y` during development. Huginn and Muninn
have their own versions since 8 December 2026 (until 0.11.20 they shared one): Muninn changes often (analysis,
page, advice), Huginn only when the mod changes, and each Huginn release means a Workshop update for every server.
Huginn's start line and `muninn version` show the versions. Every release gets a tag `muninn-v<version>` or
`huginn-v<version>` and a section `[Muninn x.y.z]` or `[Huginn x.y.z]` in `CHANGELOG.md` and `CHANGELOG.de.md`.
The contract between both is Huginn's line format, which has its own number (`HGN 1`), raised only when a change
would break older Muninn versions; Muninn keeps reading every format it knows.

## Goal

Help server admins analyse a modset and test new mods: what costs server performance, when, and which mod is likely
behind it. Muninn, run by the admin on the downloaded logs, writes a `report.txt` that an admin can read, plus a
compact `findings.json` that can be handed to an AI for deeper analysis. Muninn is required: Huginn only writes log
lines and leaves nothing else on the server (decided 5 December 2026).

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
| Workbench script profiler | Time per script function with file path | only in Workbench, not on a live server | to be documented for mod developers |
| `System.GetTickCount()` | Millisecond clock in script; `GetTickCount(start)` returns the time since `start` | negligible | `scripts/Game/Generators/Common/SCR_TimeMeasurementHelper.c` (BeginMeasure, EndMeasure); also used by CryneX and Server Admin Tools |
| `GameSystem` at `ESystemPoint.Frame` | Called once per frame; the frame time comes from `System.GetTickCount()` between two calls (`GetTimeSliceSeconds()` reported a flat 100.0 ms on a 85 ms frame) | a few operations per frame | `scripts/Game/Systems/FireDamageSystem.c:3-8,19-21` (pattern, FixedFrame), `scripts/Game/Systems/EffectManagerSystem.c:7` (Frame) |
| `SCR_AddonTool.GetResourceAddons(prefab, true)` | The addons that ship or modify a prefab, so entities can be counted per mod | loads the prefab container on every call, needs a cache per prefab | `scripts/Game/Global/SCR_AddonTools.c:25` |
| `GameProject.GetLoadedAddons()` | Loaded addon GUIDs from script (modset without parsing the log) | once at start | `scripts/Game/Global/SCR_AddonTools.c`, method `LoadAddons`; built in 0.4.0 |
| `BaseWorld.QueryEntitiesByAABB(..., EQueryEntitiesFlags.DYNAMIC)` plus `GetSourceAddons` of the prefab | Dynamic entities per addon | one map tile per frame | built in 0.4.0; `GetSourceAddons` lists the defining addon first (Kunar modset, 6 December 2026). Not the `Dynam` count of `-logStats`: most entities are placed without prefab (Arland 3134 of 3894, Kunar 20890 of 23537) |
| `-checkInstance` + `DumpInstances(true)` | Script allocations as CSV in the log (count, class, file, line, method) | test server only | BI wiki "Script Profiling" |
| Diag server `ArmaReforgerServerDiag` | Same server with the Diag Menu: "Slow script" log (off, 1, 2, 5, 10 ms) and script profiler; settings can be loaded with `-diagMenu <file>` | test server only: a normal client cannot join a diag server (BI wiki "Development Executables") | BI wiki "Development Executables", "Diag Menu", "Startup Parameters"; the binary ships with the Linux server |

Not measurable from a mod: how long the scripts of other mods run. Enforce Script has no hook for timing foreign
functions. Attribution to a mod therefore comes from these sources, strongest first (decided 5 December 2026):

1. Script errors, warnings and log spam per mod (the lines carry a path).
2. Entities per mod: which mods the dynamic entities come from at a hitch (Huginn, a hint, not proof).
3. Comparing sessions (`muninn compare`): A/B runs or halving the modset, with each mod's dependencies kept
   together. This is how admins find heavy mods today (Terabit KB, Loafhosts); Muninn makes it measurable.
4. "Slow script" lines from the diag server: a parked idea, not planned for a release (Ben, 6 December 2026; see
   "Parked: diag server").
5. Start-up cost per mod (compile-only runs, optional).

The Workbench profiler is documented for mod developers, not as an admin tool. Class name prefixes are a weak hint:
`modded class SCR_...` keeps the vanilla name.

Still to verify before use: the Workshop API for dependency lookup; whether a `GameSystem` needs a systems config
entry and runs on the dedicated server; the format of the diag server's "Slow script" lines and whether
`-diagMenu <file>` enables them without a screen; whether `Print` from a frame callback can cause hitches; how a script path in a
warning maps to an addon when several addons ship the same path (modded classes); whether a mod can read the
`-logStats` values directly instead of parsing the log.

## Server requirements for a good analysis

Recommended start parameters (verified on 5 December 2026 with the Linux dedicated server). Muninn checks them on
the command line and against what the log actually contains:

- `-logStats 10000`: one stats line every 10 s. Each line carries avg/min/max frame time of its interval, so 10 s
  locates a drop six times better than 60 s. Cost: one log line per interval (about 3 MB per day at 10 s). 60000
  still works but only gives a minute grid. `-logStats` without a value means every second (BI wiki, confirmed on the
  test server); `-logStats 0` switches the lines off. Host panels may limit the interval: Loafhosts allows 120 to 600 s
  (default 600). Muninn reports the interval it finds in the log.
- Leave `-logLevel` out. With `-logLevel warning` the engine drops every normal line: the command line, the addon
  list, PROFILING and the stats lines (test server, 5 December 2026). Muninn recognises such a log by their absence.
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

Why a mod at all, when `-logStats` exists: many admins cannot get a fine stats interval (host panels allow 120 to 600 s,
or the panel does not expose the parameter), and `-logStats` cannot say what happened in the second of a hitch or
which mods the entities came from. Huginn adds exactly that and does not repeat what `-logStats` already gives for
free (entity, AI and vehicle counts, memory, network per client).

- **Frame sampler (built, version 0.1.0):** `HGN_FrameSamplerSystem`, a `GameSystem` at `ESystemPoint.Frame`, server
  only. It takes the frame time from the wall clock (`System.GetTickCount()` between two frames) and keeps, per
  second: the worst frame time, the number of frames, and the frames of 50 and 100 ms or more. A few operations per
  frame, values go into a ring buffer (fixed size, no allocation per sample, no static tables). Test server,
  5 December 2026: worst frame 88 ms against 91.2 ms in `-logStats`, frame counts within 0.3 %. The time slice
  (`GetTimeSliceSeconds()`) reported exactly 100.0 ms instead and is not used. `System.MemoryAllocationKB()` returns 0
  on the Linux dedicated server, so `mem=` is only written where it is above 0; `-logStats` has the memory.
- **Hitch detection (built, version 0.2.0):** a frame of at least `max(100 ms, 3 x baseline)`, where the baseline is
  an exponential moving average of the frame time (weight 0.01) that only learns from frames that are not hitches;
  not a fixed FPS threshold, since the capped FPS of an idle server is no signal. No detection in the first 30 s
  (loading the world). The first hitch frame opens an event, hitch frames in the next 5 s belong to it; then one
  line with the worst frame, the number of hitch frames, the baseline, players, active AI soldiers (`ai=`, the same
  count as `AIChar` in `-logStats`, checked with a spawned squad on 5 December 2026) and the per-second values
  of the 35 s around it. The next event starts at the earliest 10 s after the previous one; at most 60 lines per
  hour, events beyond are counted in the minute line. Test server, 5 December 2026: three planned events at the
  expected seconds (`-logStats` showed them in the same second), three stalls within 2 s gave one event with `n=3`.
- **Test stalls:** `HGN_TestStall` holds single frames on purpose so the detection can be checked; it compiles only
  with `-scrDefine HGN_TEST` (`tools/run-server.sh`: `DEFINES=HGN_TEST`) and warns in the log. The only place where
  Huginn changes what it measures, and never in a release build.
- **Entities per mod (built in 0.4.0, `HGN_EntityCensus`):** the world's bounding box in 32 x 32 tiles, one
  `QueryEntitiesByAABB` with `DYNAMIC` per frame, so a pass takes 1024 frames (about 17 s at 60 FPS); an entity
  counts only in the tile holding its origin. Each prefab's addon is looked up once (`GetSourceAddons`, first entry
  = defining addon) and cached, at most 20 new prefabs per frame. A tile of 5 ms or more splits the rest of the pass
  into quarters. A pass runs every 5 minutes and right after a hitch event. Counted by the defining addon on purpose:
  a mod that only modifies the vanilla soldier would otherwise get every soldier; the price is that entities a mod's
  script spawns from vanilla prefabs count as vanilla. A hint, not proof. Measured on 6 December 2026: Arland
  3900 entities, Kunar with 8 mods 23,500 entities, both 17 s per pass and 1 ms for the census' worst frame, no new
  hitches. Unlike CryneX (whole world in one frame every 5 minutes) it never holds a frame.
- **Events around a hitch (built in 0.5.0, `HGN_EventCounter`):** vanilla invokers of `SCR_BaseGameMode`
  (player connected, disconnected, spawned; controllable spawned and destroyed) and
  `SCR_EditableEntityCore.Event_OnEntityRegistered`, counted per frame, per second (ring of 64 s) and per minute.
  A frame's events belong to the interval the frame time measures, so `evh=` says what happened in the hitch frames
  themselves. Measured on 6 December 2026: `spawn` counts characters, AI included (a squad of 6 gave 6; its members
  spawn in the frames after the group), the group itself counts as `edit`; whether vehicles raise
  `OnControllableSpawned` is not verified. **Mods involved:** spawn, death and edit events keep their entity in a
  fixed buffer of 32 per frame; only in hitch frames are the prefab names read, and only when the event closes are
  they looked up (`GetSourceAddons`, all non-vanilla addons, defining or modifying, cached per prefab). Kunar test:
  the test squad's group gave `evmods=DCOAI:1`. Limit: a mod spawning unchanged vanilla prefabs from script stays
  invisible.
- **Modset from script (built in 0.4.0):** once at start, one line per addon from `GameProject.GetLoadedAddons()`
  with GUID, addon ID (the name the engine uses, e.g. in `GetSourceAddons`) and the vanilla flag, so Muninn maps IDs
  to GUIDs and knows the modset even when the gproj lines are missing from the log.
- **Own cost:** Huginn measures its own time per minute with `System.GetTickCount()` and reports it. The mod must
  cost less than it measures.
- **Output:** log lines only, see "Huginn output" below. No analysis on the server beyond simple thresholds.
- **Config (built in 0.7.0, Ben, 6 December 2026):** `$profile:huginn.json`, on the dedicated server
  `<-profile>/profile/huginn.json`, next to the settings of other mods. Huginn writes it at the first start with every
  switch on (admins should not have to create it), adds keys a newer version brings, and never overwrites a file it
  cannot read (warning, defaults). Switches `hitches`, `census`, `censusMinutes` (0: only after hitches), `events`,
  `eventMods`; the minute lines always run. The settings in effect go into `HGN 1 config ...`, so Muninn tells
  "switched off" from "nothing found". The only file Huginn writes; measurements stay in the log.
  Checked on the test server (6 December 2026): `$profile:` is `<-profile>/profile/`; the profile root above it
  (`$profile:../`, Ben's first wish) can be written and read, but `FileExists` and `OpenFile` fail there, so a
  missing file could not be told from a broken one; Ben then chose `$profile:`.
- **Script files of the mods: not from Huginn.** Checked on the test server (6 December 2026): `FileIO.FindFiles`
  finds files only in real folders (`$profile:`); for `$<AddonID>:scripts`, `scripts/` and the like it returns
  nothing, also for vanilla, and `FileExists("$Huginn:scripts/...c")` is false. Muninn reads the file lists from the
  packages instead (see Modset).

#### Huginn output (decided 5 December 2026)

Everything goes into console.log as compact lines, one timeline with `-logStats` and the engine messages:

- Prefix and format version on every line (`HGN 1 ...`), then `key=value` fields. The format can grow without breaking
  Muninn (the Grafana regex for `-logStats` broke in 2025 on a format change).
- One summary line per minute: frames, worst frame time, frames of 50 ms and 100 ms or more, memory, own cost.
  About 1440 lines and 0.3 MB per day.
- One line per hitch with the per-second values of the 30 s before it from the ring buffer, and the context. Rate
  limited: at most one per 10 s, at most 60 per hour, then one line with the number suppressed.
- A start line (version), one line per loaded addon, a census line per pass
  (`HGN 1 ents why=timer|hitch total= vanilla= noprefab= unknown= mods=<id>:<n>,... more= moresum= s= maxms=`, the
  10 largest mods, the rest summed up) and a shutdown line (session summary).
- Normal log level, so Huginn's own lines never count as warnings. With `-logLevel warning` they disappear together
  with `-logStats`, and Muninn says so.
- No files during the session; `report.txt` and `findings.json` come from Muninn.

### 1b. Client probe (opt-in, decided 5 December 2026)

**Status (6 December 2026, for 1.9.0):** built as described below, with these details: `HGN_ClientSettings`
(`m_bSendPerf`), `HGN_SettingsSubMenu` binding a No/Yes spin box `SendPerf` like vanilla's bool settings,
`HGN_ClientProbeSystem` (client-only `GameSystem`, wall-clock frames, 30 s warm-up, one summary per 60 s of frames,
setting read once per minute), RPC `RpcAsk_HGN_ClientMinute` in a modded `SCR_PlayerController` (the sender is the
controller's own player), `HGN_ClientHub` on the server (one report per 50 s and player, range checks, `drop=`
count, `clients` switch in `huginn.json`). Lines `HGN 1 player` and `HGN 1 client`, see ADMIN.md. Memory is sent in
MB; `System.GetFPS()` is not used (frames are counted). Muninn: CLIENTS section, findings, Client FPS chart, trend
rows. Still to verify in game: client system from the join on, memory on Windows and consoles, platform at join.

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
No AppImage needed, the Linux binary already runs without installation. The same code also runs as a web page
(built in 0.3.0, https://ravens-arma.github.io/ravens/): `cmd/muninn-web` compiles `internal/report` to WebAssembly and
reads the picked files as Blob streams, so the logs never leave the browser and large logs need little memory; a
content security policy limits every request to the page's own origin; CI checks that the web build prints exactly
what the program prints (`tools/web-parity.sh`). Charts in the page come in a later version. Windows code signing
is an open question
(without it SmartScreen warns on first start). Code: `muninn/`, tests with `go test ./...`.


**Other mods' measurements** (`internal/modperf`, built after 0.8.0 from the first live log, which had no
`-logStats`): ServerPerformanceByCryneX's health lines (FPS estimated from frames over wall-clock time in a window of a
few seconds, its dynamic entity count, players from the heartbeat line) become samples with frame time
1000 / FPS, so the -logStats summary gives FPS, interval and entity load from them; plus its alerts, Kova x ATAK's
`[GAZ_ATAK][health] ... Nms (budget Nms)` reports and BetterViewDistance's warning about missing network limits.
Formats from the mods' scripts (CryneX 6.3.1, Kova x ATAK, 6 December 2026); BetterViewDistance from the live log.

Input: a session log folder (`console.log`, `script.log`, `error.log`, the mod's report and findings). Output: a
`report.txt` (and the same as JSON) with:

- **Modset**: loaded addons from the `gproj:` lines (name, GUID), completed with dependencies and versions. Source
  order: the packages' own metadata where available (each Workshop download has `ServerData.json` with id, name,
  version and `dependencies` [{assetId, assetName, version}], verified on 5 December 2026), then a Workshop lookup
  for anything missing (optional, needs network, API still to verify). The result is the full modset with the
  dependency tree, so findings can name the mod a dependency was pulled in by.
  Built in 0.7.0 from the packages (`-addons <folder>`, on the page a mod folder picker): `addon.gproj` (addon ID,
  GUID, dependencies), `ServerData.json` (name, version, dependencies with versions) and the file tree of `data.pak`
  (`internal/pak`, format after enfusion_tools, MIT: chunks FORM/HEAD/DATA/FILE, the FILE chunk a depth-first tree;
  only the headers and the tree are read, a few KB of multi-GB packages; checked on 244 Workshop packages against
  the enfusion CLI, 6 December 2026). Unpacked projects (Huginn from `-addonsDir`) give their folder's file list.
  The Workshop lookup is not built.

- **Server performance**: timeline from `-logStats` and the mod. Max frame time per interval is the main measure
  (median, p95, p99, worst; share of intervals with a frame of 100 ms or more), FPS only next to it and relative to
  the `-maxFPS` cap. Worst intervals are ranked by max frame time. The average frame time per 1000 dynamic entities
  (first live log: about +0.3 ms) relates load to frame time. The real stats interval comes from the timestamps.
- **Timeline and charts** (0.10.0, `internal/report/timeline.go`, `internal/chart`): every series with a time
  (stats lines, Huginn's minute lines and census, CryneX health lines, log messages and Huginn's events per minute)
  and every event (hitches, CryneX alerts, over-budget reports, message and event minutes per mod) go into one
  timeline (`Timeline`, JSON schema `version` 1, times are the server's clock stored as UTC milliseconds; series
  thinned to 3000 points by min/max buckets). One renderer, `chart.js` with `chart.css` (plain SVG, no libraries,
  no network), draws it on the page (Charts view; the WebAssembly `analyse` returns `timeline`) and in the offline
  `chart.html` of `muninn -chart` (script, style and data inline, CSP `default-src 'none'`). Stacked small
  multiples, one y axis each, a shared crosshair and zoom, an event lane with filters. The terminal gets a
  TIMELINE section with sparklines and `muninn events`.
- **Script errors and warnings per mod** (built in 0.7.0, `internal/logmsg`): every line with a channel is counted
  and grouped by channel, level and normalized text (numbers to N, UUIDs to `<id>`, resource GUIDs kept);
  continuation lines without a channel belong to the entry before (script exception blocks: reason, class,
  function, stack). Start-up (until `PROFILING : Game::LoadEntities took`, the world loaded; else the first stats or
  Huginn line) is counted apart from the running phase. Mapping to a mod, strongest first: a script path the message
  or the exception stack names (topmost frame in a mod, "stack"), a `$Addon:` file system prefix, a resource file
  a mod ships; a script path no mod ships is vanilla, the rest `unknown`. When several mods ship the same path
  (modded classes, same file name), the last in load order wins (the index keeps load order; before 6 December 2026
  it sorted the owners by name). Added for 1.9.0 from the live log of 6 December 2026, where about 700 errors and
  the loudest lines stayed `unknown`: a leading `[Tag]` goes to the mod whose script file names are `Tag.c` or
  `Tag_*.c` (via `tag`; a tag with `_` and no match is tried with its first part; several candidates go to the one
  all others depend on, e.g. MCF Core for `[MCF]`, else `unknown`). This is a guess by names, but mods name their
  classes and files with the tag they print. Errors without a file of their own take the file of the engine
  context line before them (`GetResourceObject`, `Config load`, `Prefab load`, `Entity prefab load`,
  `SpawnEntityPrefab @"{GUID}path"`), within 40 lines and a second, a run of errors keeping it; not for the
  channels SCRIPT, INPUT, RPL, NETWORK, BACKEND, PLATFORM, GUI, PROFILING, INIT, ENGINE, AI. They go to the mod only
  when one mod ships the file (via `loading`); the report and `findings.json` (`load_errors`) list the files with
  their owners in load order. Findings `script_exceptions`, `log_flood` (30/min over 10 min, at least 300),
  `load_errors`, `startup_errors`, `mods_unknown`.
  Checked on a Kunar test run (loading screen errors to KunarProvince) and with test exceptions under HGN_TEST
  (all 5 to Huginn). Error floods are a common real cause of drops.
- **Start-up costs** (built after 0.7.0, `internal/startup`): time from the first log line to `Starting RPL server`
  (else the world loaded), the script modules (`Module: Game; loaded Nx files; Nx classes; used NK of static
  memory`) with their compile time, the PROFILING phases with their indentation, the longest silent stretches, and
  the reason when the start failed (`Unable to initialize the game`, with the error logged before it). The engine
  names no mod in these lines; per mod the cost shows in `compare` (STARTUP row and the change against the first
  session, warning when the scenarios differ). Findings `startup_failed`, `slow_startup` (120 s or more).
- **Correlation**: log lines in the seconds around each drop.
- **Hints**: plain-language findings ranked by impact ("Mod X logs 400 errors per minute, starting with ...").

**Compare sessions** (`muninn compare <session> <session> [...]`, decided 5 December 2026): one row per session with
frame time percentiles, hitch share, load and memory trend, changes against the first session, the modset diff, and
warnings when the load differs (players or AI by more than 25 %) or a side has fewer than 30 samples. A logs folder
stands for all its sessions in time order, so the same command serves A/B tests, halving a modset and long-term
trends over many sessions. To do: a trend view over many sessions (per day or week) and a significance measure that
respects that consecutive samples are not independent.

**Init cost per mod** (built after 0.7.0, first as a developer tool, then on Ben's wish as `muninn initcost
-config <server config.json>`, `internal/initcost`: the only Muninn command that starts anything).
Each start uses a copy of the admin's config (other mods, `game.visible` false, own port, without rcon, a2s,
passwords and admins). The server downloads the mods itself (`-addonDownloadDir`, a cache); `-addonsDir` with mods
from elsewhere was dropped after a test where the server updated two mods into the download folder and loaded the
others in older versions, which did not compile together. A server started with a config loads the game without
mods first, then destroys and reloads it with the mods; the start-up parser keeps only the last load. After a
failed load it reloads without mods again, so a failed start is a failed run, with the compile error as reason.
Mods the scenario needs are measured on vanilla Game Master Everon (`{59AD59368755F41A}Missions/21_GM_Eden.conf`,
Ben's idea, 6 December 2026) against the full modset on it, as is the start without mods; their script costs
compare with the rest, their world load only among them. Drift: the starts without one mod are often faster
or slower than the two full starts as a whole. Compile drift is the median difference of the mods without scripts
(no change in files or classes); world load drift the median of all starts without one mod, since any mod can
change the world load. Both are subtracted from each row (FschJgRgt modset, 6 December 2026: 26 ms and 303 ms).
Noise: the 10th to 90th percentile of the mods without scripts after the drift (±9 ms compile there); the fallback
group, with too few of them, borrows the main group's noise; the full starts' spread only as a last resort. The two
full starts alone understated the noise (7 ms against ±40 ms before the drift was taken out). The mods downloaded during a measurement are removed at the end (`-keep-mods` keeps them; with `-cache`
only the new ones go), the dependencies stay in `<out>/packages.json` for `-read`.
On 6 December 2026 this showed that the published Kunar modset does not compile with the current Workshop versions
(Silence PVE Remix 1.1.73 against DCO Commanders 1.0.3, `SPDC_Zones.c:562`). One start without mods, two with the full modset (the spread is the noise), one per mod without
it and the mods that need it; each start is stopped once the server listens, and the Game script module and the
world load are compared. The scenario defaults to vanilla Arland so that every subset starts; the world load of
map mods therefore does not show. First measurement (Kunar modset, 6 December 2026, 11 starts of about 10 s):
compile noise about ±25 ms; DCO_AI with DCO Commanders +406 script files, +2260 classes, +8.9 MB static memory,
+350 ms compile; every other mod below +0.5 MB and within the noise. Whether admins get it (as `muninn` command
or script) is open. The original idea:
Optional, as a separate command: **init cost per mod**. Compile-only runs of the dedicated server, each with one mod
left out, compare `used N K of static memory` and compile time. Runs on Ben's Linux server without players, like
QM's `testdata/server/compile-check-mods.sh`. Needs dependency handling (a mod that others depend on cannot be left
out alone).

#### Script limits (6 December 2026)

Two engine limits that vanilla and all mods share; Bohemia publishes no number for either. Huginn cannot read them:
both are spent when the scripts load, there is no script API, and a server over a limit never runs Huginn.

1. **Functions and generic types** (BI tracker [ARGF-881](https://report.bistudio.com/issues/ARGF-881), reporter
   vking, created 12 November 2026, state Assigned, no Bohemia answer visible on 6 December 2026). The Game module
   compiles, then the server crashes: `SCRIPT (E): Virtual Machine Exception`, continuation lines `Reason: NULL
   pointer to instance` (or "Access violation"), `Function: '#InitGlobals'`, a stack line in whatever file came
   last, then `ENGINE (E): Application crashed! Generated memory dump: ...`. The ticket's measurements (about 600
   runs, vanilla 1.9.0.37): each distinct non-empty script function that is called somewhere counts, each new
   generic instantiation too (`array<ref T>` about 14 functions, `array<T>` about 6 plus 1 per method used);
   empty or uncalled functions, classes, members, constants, string literals, body length and repeated calls do
   not. The count is per script module (a guess in the ticket: a 16-bit index). Vanilla leaves room for about
   4,560 new `array<ref T>` types; a 20,000-line vehicle mod costs about 210, about 125 popular mods leave under
   300. A server owner reports a working server that stopped starting (Linux, 1.9.0.42, 6 December 2026).
2. **Static initializers** (old BI tracker [T200535](https://feedback.bistudio.com/T200535)). The compiler puts
   every statically initialized value of the module into one generated init function with an instruction limit.
   Over it the module does not compile: `SCRIPT (E): @"<file>,<line>": Too many instructions per function`
   (followed by `Incompatible parameter '<name>'`) for each initializer that did not fit, then `Can't compile
   "Game" script module!` and `Unable to initialize the game`. The files named only came after the budget ran out
   in compile order, vanilla files too.

Other sources: the Workshop mod [InitGlobals Budget Fix](https://reforger.armaplatform.com/workshop/B8ED52DBF80F518C)
(same author as both tickets; moves the static arrays and objects of 223 vanilla scripts to first use and empties
unused vanilla subsystems; a 112-mod list was "over the limit by about 74 units");
[ArmaCommanderReforger PR #185](https://github.com/propst-design/ArmaCommanderReforger/pull/185) and
[Life-Framework issue #2756](https://github.com/Life-Framework/Life-Framework/issues/2756) (mods moving their
statics out of the shared init).

Measured on the test server (engine version 193598, Linux, scenario Arland). The probe is the addon `RavensProbe`
(GUID 6B0D0E38E04B6D22, created in Workbench): Muninn writes `Scripts/Game/RVN_Probe.c` and loads it after the
mods. The server only compiles scripts in folders its `resourceDatabase.rdb` knows, so the Workbench database (with
`Scripts/Game`) ships with it. A start can stop at the line `SCRIPT : Module: Game; loaded ...`: the engine prints
it after `#InitGlobals`, a crash or compile failure comes before it. About 2-5 s per start, so a binary search takes
30-70 s.
- Limit 1, probe `class RVN_P<i> { ref array<ref RVN_P<i>> m; }` (a new class with its own `array<ref>` member,
  three classes each in the module line): vanilla 4557 run, 4558 crash in `#InitGlobals`, twice. That matches
  ARGF-881 ("between 4,560 and 4,565 new types" on 1.9.0.37). The Kunar modset (7 mods) leaves 2867, so it takes
  1690. The stack line of the crash only says where in `#InitGlobals` it happened, not where the limit lies (a first
  search that trusted it reported 1861).
- Limit 2, probe `static ref array<int> A<i> = {<i>};`: vanilla 774 compile, 775 do not; the Kunar modset leaves
  778, more than vanilla, repeatably: mods that replace vanilla scripts can free part of it, so a mod's share can be
  negative. Default values of parameters count too (Huginn freed one by dropping two). `static const string` and
  `static int` with constant values cost nothing (5000 of each compile).
- The number of `Too many instructions` lines says how much did not fit, but not in a fixed unit.
- A start whose mods are missing still runs, with vanilla only: check the `Loaded addons:` list.

Plan (Ben, 6 December 2026):
1. Muninn recognizes both in a log (done): findings `script_limit_crash` and `init_budget_exceeded`, and the
   warning that the files named are not the cause.
2. Headroom measurement and share per mod (done): `muninn initcost -limits`, table SCRIPT LIMITS.
3. For 1.9.0: `initcost.json` next to `initcost.txt` (game and engine version, per mod GUID, name, version, the start-up
   costs and both shares) and a view of it on the web page (upload, table, bars; nothing leaves the browser).
4. After 1.9.0: community data in a separate repo (`ravens-arma/ravens-data`): an issue form "submit a measurement" takes
   an `initcost.json`; a GitHub Action checks it against the schema and against impossible values, files the values
   per mod version and game version, commits and closes the issue; GitHub Pages shows the table (search by mod,
   history over versions), and Muninn and the page can read it later ("your modset takes about X, Y left").
   Since the measurement is exact (repeated searches give the same unit), one measurement per mod version and game
   version is enough: further submissions confirm it, and differing ones are a finding of their own (a mod that
   behaves differently next to other mods, e.g. because it replaces vanilla scripts). Submissions carry only mod
   GUIDs, names, versions and numbers, no server names, players or config. A separate upload site with a backend
   was considered and not needed.
   Own share (Ben, 6 December 2026, for 0.11.3): besides the mod with its needs against no mods, each mod gets
   `own` = start(mod + needs) − start(needs). Exact, because both starts are; it is what the mod adds when its needs
   are there anyway, which they always are. Both values are kept: `own` adds up over a modset (a shared core counts
   once), *with needs* is what installing the mod costs (RHS and its content packs: the content packs have their own
   rows, RHS's own share is only its own code). The start with only the needs is usually another mod's alone start;
   missing sets get one start each (`needs-<sha1 of the sorted GUIDs>`). `-read -complete` adds the missing runs to
   an older measurement. Sums of own shares are an estimate (shared generic types are paid once).
   Measured as a whole (Ben, 7 December 2026, 0.11.9): on a server with 146 mods the own shares add up to 4,749 of
   the 4,557 vanilla leaves, although the server starts; measured as a whole the mods take 4,556 (1 free). The first
   whole measurement said static initializers 752 taken (22 free) against 457 added up. Analysis (same day): two
   dependency-closed halves of the modset added up within 13; the last static probe start had crashed in
   #InitGlobals (named only in crash.log), not "Too many instructions": the static ref array probes take room under
   the functions/types limit too, so with that limit full the static search measured it instead. Plain int statics
   (`static int A = Math.AbsInt(i)`) and vector statics take none: 832 of 1936 and 554 of 1290 free, both 43 %, all
   failures "Too many instructions"; converted 333 of 774 free (sum: 317). Muninn now tells the failures apart
   (crash.log read too) and, when the types limit stopped the static search, measures it again with int probes and
   converts with the vanilla rooms of both probes (`statics_int`, `vanilla_statics_int`); the usual probe stays, so
   community values keep their unit. If even that fails, `statics_blocked` marks a lower bound and the page adds up. For the exact room `muninn initcost -whole -limits` starts
   only vanilla and the full modset and writes the modset (GUID, name, version) into initcost.json (`mode: "whole"`,
   `modset`). The page's script budget takes it together with the log and matches the two modsets by GUID: equal is
   measured, up to a fifth different is estimated with the community shares of the difference, another game or mod
   version asks for a new measurement. No change to Huginn or the log (it lists the loaded addons), and nothing is
   uploaded: a whole modset identifies a server and helps no other. Later, perhaps: collect only mods, sum and
   measured value (no mod list) to learn how much the sum overestimates, for a better estimate for everyone.
   Built 6 December 2026 (Ben: start before 1.9.0): `muninn initcost -alone` (each mod with what it needs against no
   mods, `mode: "alone"` and `needs` with versions in initcost.json; the full modset is started once to download and
   may fail), `muninn data check|add|index` (`internal/community`: checks, files, status), and the question at the end
   of `initcost -alone` that opens the issue form filled through URL parameters (summary plus the measurement as
   gzip+base64 in a ```ravens-initcost block; above 8000 characters the empty form and a file to paste). Rules that
   make the values authoritative (Ben asked for values that do not change): the key is game version, mod version and
   the versions of the mods it needs; append only; status submitted / confirmed (two logins, same values) / differs
   (never averaged); times are information only. Repo `~/arma/ravens-data` (own Git repo): issue form, workflow
   `file.yml` (latest Muninn release, checked against SHA256SUMS; the issue body only reaches Muninn as a file),
   page `index.html` on GitHub Pages from main. Later: a CI run that measures a submitted mod again ("verified"),
   see 5.
5. Idea (Ben, 6 December 2026, noted for later): measure the X most popular Workshop mods automatically in GitHub
   Actions (e.g. weekly), each alone against vanilla with its dependencies, and fill the community data without
   submissions. To check first: whether steamcmd can fetch the dedicated server anonymously, whether a runner's disk
   and time suffice (the server, the mods, about a minute per mod), how to find "the most popular" (Workshop API),
   and whether Bohemia's terms allow downloading Workshop content in CI.
6. Later, calibrated against the community data: a fast estimate without a server, counting functions, generic
   types and static initializers in the mods' packed scripts. Expected accuracy without a real Enforce Script parser
   about ±30-50 % (modded overrides that replace vanilla methods, names used twice, negative shares not visible):
   enough to rank mods, not to tell whether a modset just fits. Ship it only if it comes within about ±20 % of the
   measured mods.

### 3. Report for an AI

`findings.json`: compact, no raw logs, every finding with evidence lines (shortened), the modset with GUIDs and
versions, server parameters, and the time range. Small enough to paste into a chat. Built in 0.6.0 (schema 1,
`internal/report/json.go`): `muninn <session>` writes it next to `report.txt` (current folder or `-o`), the web
page saves it for a single session. Shareable by design: evidence comes only from lines without player names
(stats lines by line number, Huginn's hitch lines shortened to 240 characters, the command line), parameter paths
are cut to their last element and passwords and addresses removed. Findings carry an id and a severity; besides
the start parameter hints: `hitch_share` (5 % of the stats intervals or more), `entity_load` (r ≥ 0.5),
`hitches_with_spawns`, `entity_growth` (a mod's entities +500 per hour or more over 30 minutes or more),
`no_huginn`. The list lengths are options (`-intervals`, `-hitches`, 0 to 100, default 10, written as `limits`);
thresholds, evidence length and redaction stay fixed so findings mean the same in every file. 0.7.0 adds versions,
dependencies, required-by and script counts to the modset, `huginn.settings`, and a `messages` block (`-messages`,
default 10). Message texts are redacted: player names collected from the engine's `### Creating/Updating player`
lines become `<player>`, UUIDs `<id>`, home folders `~`, quoted text that does not look like code `'…'`.
`compare` has its own findings.json (`"kind": "compare"`, after 0.10.1): sessions, changes against the first one and
between neighbours, each with a 95 % range from a moving block bootstrap (blocks of about 5 minutes, 1000 rounds,
fixed seed so program and page agree) and a verdict.

## Milestones (proposal)

1. **Analyser first**, on existing logs only: log reader (both timestamp formats), CLI params, `-logStats`, warnings
   and errors per mod (0.7.0), start-up costs, modset with dependencies (0.7.0), report (0.6.0).
   Gives value with zero risk and no mod needed. Test data: QM dev server logs.
2. **Compare sessions** (`muninn compare`, first version done 5 December 2026), then the trend view.
3. **Mod**: frame sampler (0.1.0), hitch detection with context (0.2.0), entities per mod and modset from script
   (0.4.0), events around a hitch with the mods involved (0.5.0), log lines.
4. **Correlation and hints** in the analyser, reading Huginn's lines. The diag server's "Slow script" lines are a
   parked idea (see "Parked: diag server").
5. **Client probe** (1b): options tab with the opt-in setting (13 languages), client sampler, summaries to the
   server, platform per player from the server. Moved back on 5 December 2026: it only measures FPS, causes on the
   client (meshes, textures, particles) only show in the diag executable. Done for 1.9.0; join test passed on
   6 December 2026 (PC under Proton: reports once a minute while switched on, none after switching off, no `mem=`).
6. **Init cost per mod** command.
7. Workshop release (console compatible: scripts only, small).

## Network calibration (7 December 2026)

What `-logStats` `PktLoss`/`Rtt` and the engine's `Replication.GetConnectionStats` mean, measured instead of guessed:
test server and one client (Ben, PC/Proton) on the same machine, game port 2001 on `lo` shaped with tc netem in
90 s steps (`tools/netcal.sh`), compared with `tools/netcal-eval.py`; Huginn built with `-scrDefine HGN_NETCAL`
logged the connection stats once a second on both sides. Means per step (first 15 s skipped):

| Step | -logStats PktLoss | server GetPacketLoss | client GetPacketLoss | -logStats Rtt | server / client rtt ms |
| --- | --- | --- | --- | --- | --- |
| none | 0 | 0 | 0 | 0 | 0.14 / 0.07 |
| loss 1 % server -> client | 0.6 | 0.01 | 0 | 0 | 0.14 / 0.08 |
| loss 5 % server -> client | 4.0 | 0.05 | 0 | 0 | 0.14 / 0.08 |
| loss 20 % server -> client | 18.9 | 0.19 | 0 | 0 | 0.14 / 0.08 |
| loss 5 % client -> server | 0 | 0 | 0.04 | 0 | 0.15 / 0.08 |
| delay 50 ms server -> client | 0 | 0 | 0 | 50 | 50.2 / 50.2 |
| delay 150 ms server -> client | 0 | 0 | 0 | 150 | 150.2 / 150.1 |
| delay 50 ms each way | 0 | 0 | 0 | 100 | 100.2 / 100.1 |
| jitter 50 +/- 40 ms server -> client | 2.9 (up to 17) | 0.03 | 0 | 49.7 (up to 89) | 52.0 / 47.6 |
| server frame of 400 ms every 10 s | 0 | 0 | 0 | 0 | 0.14 / 0.09 |

- **PktLoss** is the percentage of the packets the *sender* lost on the way out: `-logStats` and the server's stats
  show server -> client only, a client's stats client -> server only. Reordered or late packets count as lost
  (jitter without any loss gave up to 17). The engine's value is a share over a short window (seen 1/33, 3/67,
  22/69), so a single value jumps; the means match the shaped loss.
- **Rtt** is the full round trip, `-logStats` in whole ms, the stats API with fractions. It is measured by the
  network layer: a server frame of 400 ms did not raise it at all. A shared round trip spike is therefore the network
  or an overloaded host, not the game's frame; Muninn's texts say so (finding `lag_spikes_widespread`).
- **The server gets the stats of every player's connection** (`PlayerController.GetRplIdentity()` passed to
  `Replication.GetConnectionStats`), from the second after the join (the first call at the join returned null).
  Huginn can report loss and round trip per player without anything from the client. What a client loses on its
  way up only its own stats show (opt-in client probe).

## Experiment: the script limits from the scripts (7 December 2026)

Question: can Muninn predict from the mods' scripts why the community values of a modset add up to more than the
modset measured as a whole (Ben's live server, 146 mods: own shares sum to 4749 functions/types, measured 4556, so
193 counted twice), and correct the added-up values on the page?

Method (a research script, not in Muninn): the scripts of all 146 packages and of vanilla (server paks core and
data) unpacked; comments and strings removed; generic types (`array<...>`, `set<...>`, `map<...>` and the templates
declared with `<Class T>`) and functions with a body collected by name; vanilla's set subtracted, the own sets taken
without what the needed mods bring.

- **The overlap is not predictable this way.** Generic types several mods use that vanilla does not: 13. Vanilla
  functions with a unique name that vanilla never calls but several mods do: 14. Weighted with the fitted unit costs
  that is 17, not 193. The overcount comes from what a name-based count cannot see: which vanilla functions and
  generic types are actually reached (called) only once mods call into vanilla, which needs type resolution across
  all scripts. The added-up value stays an upper bound; the whole-modset measurement stays the way to the true room.
- **By-product: a mod's own share is predictable.** Fitted over the 107 mods with scripts: about 1.16 probe units
  per new generic type and 0.13 per function with a body (only called ones count, about one in eight). On the 31
  mods over 20 units the error is 9 % median, 18 % at the 80th percentile, 92 % worst; the modset sums to 4499 against
  4561 measured. In-sample (two parameters fitted on the same mods) and with the packages of Ben's client, whose
  versions can differ from the measured ones. Usable as a marked estimate for mods not measured yet, not as a value.
- **Out of sample it does not hold** (checked the same day): on 41 other mods of the community data with clean
  entries (11 over 20 units) the error is 32 % median, 60 % at the 80th percentile; fitted on those mods instead,
  the weights change from 1.16 to 0.28 per generic type. The model does not capture the mechanism, so it is not
  shown anywhere. The check also found 34 community entries with an empty "needs" (fixed in initcost, see the
  changelog), which had made the first, in-sample numbers look better than they are.

## Plan: self-hosting and measuring for everyone (8 December 2026)

Decided with Ben on 8 December 2026. Goal: the community data survives without GitHub (decentralised copies), units
can host Muninn themselves, and nobody needs to know Docker or Go to get their modset measured. Order of work:
`muninn-web`, measurement requests on GitHub with the "Measure modset" tab, `muninn-measure` with a Pelican/Pterodactyl
egg (sent as a PR to the egg repository), a GitHub App only if Muninn ever has to submit without a browser.

**The single source of truth is `ravens-arma/ravens-data` on GitHub.** Every copy says it is one; submissions go
only there.

### `muninn-web` (image `ghcr.io/ravens-arma/muninn-web`)

- One small image built by the Muninn release from the same page and `muninn.wasm`, attested like the release files;
  sources in `docker/` of this repository (no repository of its own, so versions cannot drift). A small Go server
  from this repository, no shell: serves the page, keeps the community data, health check for Docker.
- Community data: fetched at start, then every 6 hours counted from the last successful fetch (a restart starts
  over). Kept in a volume: without GitHub at start the last copy is served, without any copy the page runs without
  the Script budget. Served under `/data/` of the same origin, so the page's `connect-src 'self'` stays as it is
  (the page gets a setting for its data source).
- Decentralised: every instance is a mirror. `RAVENS_DATA_SOURCE` names another instance to fetch from, but only
  when GitHub cannot be reached: GitHub first, a mirror as the fallback. Every data state carries its
  `ravens-data` commit; the instance checks it against GitHub as soon as GitHub answers again, so a mirror cannot
  slip in made-up data unnoticed.
- The page always shows source, date and commit of the data; from a mirror a yellow note ("copy of
  ravens-arma/ravens-data, state <date>, GitHub not reachable"), older than about 7 days also "outdated".
- Reverse proxies and sub-paths work as is: the page uses relative paths only.
- HTTPS as an option: `MUNINN_WEB_TLS_CERT` and `MUNINN_WEB_TLS_KEY`, reloaded when the files change, so a renewal
  from outside needs no restart. Let's Encrypt itself stays outside (Caddy in front, or certbot): an ACME client is
  not in Go's standard library, and writing one is security work we do not need to own.
- Built (8 December 2026): `muninn/internal/mirror` (sync, blob hashes, fallback), `muninn/cmd/muninn-web-server`,
  `docker/muninn-web/` (Dockerfile, compose.yml, README), job `image` in the release workflow. Tested with Podman:
  13.8 MB, first fetch 3 s (8 downloads at a time), a second instance without internet took the first one's copy
  as unverified.

### Measurement requests on GitHub

- A request is an issue in `ravens-data` (filled in by the "Measure modset" tab). The key is mod GUID **and**
  version (Ben, 8 December 2026): a unit gets its own version measured even when other versions of the mod are in
  the data already; only when that exact GUID and version exists does the answer say "already measured". The
  workflow puts the missing pairs into `watchlist.json`, each with the issue it came from, and answers with one line
  per mod: `Mod A 1.2.0 | added, next run about <time>` or `Mod B 2.0.1 | already measured, results: <link>`.
  Doubles cost nothing: each pair is measured once, whoever asked for it.
- Load rules in a file in the repository, visible to everyone: at most X mods per run, the rest moves to the next
  run (the answer shows the later date); each run is also packed by download size (the Workshop gives the size of
  each version), so a run stays under the runner's disk budget (Ben, 8 December 2026); one request per user and week, a
  maintainer's label on a user's first request. No continuous operation, only a longer queue.
- Measured per mod (`-alone`): the room of the whole modset is added up from the shares, an estimate; the answer
  says so and points to measuring oneself for the exact figure (`-whole -limits`).
- When the queue is too long, the answer suggests measuring oneself, with the modset already filled in: a workflow
  file for the unit's own repository (its own Actions minutes), a `docker-compose.yml` and the egg's values.

### "Measure modset" tab on the page

- Drop the server's `config.json`: Muninn reads only the mod list and the scenario and shows them; the file never
  leaves the browser (it holds the admin, RCON and game passwords).
- "Have GitHub measure it" opens the filled-in request issue. "Measure it yourself" stays greyed out with a pointer
  to `muninn-measure`, active when `muninn-web` is connected to it. "Workflow for my repository" gives the file for
  the unit's own Actions minutes.

### `muninn-measure` (add-on to `muninn-web`)

- Large image: steamcmd and Muninn; the dedicated server and the mods are downloaded at run time into a volume
  (Bohemia's server is not ours to redistribute). Runs only together with `muninn-web` in one compose file.
- `muninn-web` gets `MUNINN_MEASURE=http://muninn-measure:8080` and forwards `/measure/` to it, so the page still
  talks to its own origin only. `muninn-measure` is reachable only in the internal Docker network; starting a
  measurement needs `MUNINN_MEASURE_TOKEN`, as anyone reaching the page could otherwise start one.
- Progress on the page with a remaining-time estimate (Ben, 8 December 2026): downloads by size and speed so far,
  then per mod start from the starts already done (about 12 s each on Ben's machine, more for heavy mods).
- The result appears on the page and is kept as `initcost.json` in the unit's volume. Submitting goes through the
  user's own browser with the filled-in issue link, signed in to GitHub there, and only to `ravens-data`: no token in
  the container, no GitHub App needed for now.
- The documentation warns: a measurement starts the server several times and costs CPU and memory; on the live
  server's machine only outside play time and on other ports.

## Plan: `muninn bisect` (9 December 2026, next: Muninn 0.11.28)

Ben's idea: find the mod behind a log message by splitting the modset, instead of by hand. It goes out with Muninn
0.11.28. Ben released 0.11.26 on 12 December 2026 without it, with the player-impact background, the platform
toggles, client logs and the `-read` change of `eaa7126`; the rest of this plan moved to 0.11.28 (0.11.27 was the player guide).

- `muninn bisect -config server.json -match "<text>"` (or `-mods`, `-regex`); the match is a text, script path or
  identifier, searched in console.log, script.log and error.log of each start.
- Two checks first: the full modset must show the message (else: it does not come at start-up, see `-join` and
  `-wait`), the start without mods must not (else vanilla logs it, no mod to blame).
- Search: halve the modset, each half with what its mods need (initcost's closure, load order and start code:
  `modset`, `withNeeded`, `loadOrder`, `runConfig`, `start`, `newestLog`), about 8-10 starts for 145 mods from the
  cache. When neither half shows it, two mods together cause it: go on with delta debugging (ddmin with
  complements) to the smallest combination. Then narrow inside its dependency closure (a needed mod may be it).
- Result: the mod or smallest combination, the starts with their hits, a command to check it again.
- `-join`: for messages that need a player (Can't open config file "" with the Fsch modset comes at the
  SCR_PlayerController of a join): each half waits for a join or Enter. `-wait <duration>`: keep the server
  running before the log is read, for messages after some play time.
- Findable: the report and the page print the `muninn bisect` command next to an error whose mod is unknown
  ("shipped by: unknown"); a section in docs/ADMIN.md.
- Tests: the search against a simulated server (which subsets show the message), then one real run on the test
  server with a start-up message from the Fsch modset; `-join` tested with Ben on the Fsch case.
- Effort: about half a day.
- With it (Ben, 9 December 2026): ravens-data's measuring runs start the next run themselves while requests wait
  (the done job dispatches measure.yml), the schedule only as a fallback: GitHub ran the 04:17 run of 9 December at
  17:55 and dropped the 10:17 and 16:17 ones. Also: watched mods whose measurement waits for review are planned
  again by the next run (the index lacks them until filed); skip mods with an open `ci-review` issue.
- Also with it (10 December 2026): "Failed to fetch addon details from workshop API" stops the whole full start, so a
  whole group goes unmeasured (#30, #36, #39 in ravens-data). Not a missing dependency version and not one mod: the
  same mods start locally and in other CI groups. Retry the full start (after a pause) before giving up, and keep the
  server's console log of a failed start in the artifact so the cause can be seen.

### Also in 0.11.28 (Ben, 10 December 2026, from the Quartermaster session's feedback; moved from 0.11.26)

Planned, not started. Source: the QM session's notes (testdata/feedback-from-qm-2026-12-09.md, not in Git) and its
test-run analyses.

- **Mod folders from the log first** (prerequisite for showing `bisect` next to "shipped by: unknown", else the hint
  would also show for messages whose mod is knowable): the console.log's `CLI Params` line carries `-addonsDir` and
  `-addons`, the engine logs "Adding package '<path>'". CLI: use those folders as the default for `-addons` when they
  exist on this machine (an explicit `-addons` still wins). Web page: it cannot read paths from disk, so it names the
  folders the log used ("pick C:/qmaddons and …/ArmaReforger/addons") next to the folder picker and asks only for
  those; Ben noticed the page always making him pick the folder by hand.
- **`initcost -add <GUID>` and `-add-local <project>`**: the cost of one mod in a modset, two starts (the modset from
  `-config` with and without the mod, `-whole -limits`), reported as that mod's share in this modset next to its
  standalone share (shared vanilla code makes it smaller). The mod author's most common question ("what does QM cost
  in our 144-mod modset?"). Shares the subset-start code with `bisect` (closure, load order, run config).
- **"Add a mod" on the web page** (Ben, 10 December 2026), on an initcost.json of a `-whole -limits` measurement of
  the admin's modset (check that it carries the modset and the room left; add them if not). Three steps, the page
  offers what applies, and always shows the CLI command `muninn initcost -config … -add <GUID>` to copy:
  1. **Estimate from the community data** (page and CLI the same, web-parity test): the mod's own share plus the
     shares of the mods it needs that the modset lacks, against the room left: "at most +121 functions/types
     (2.66 %), at least 503 left". Says it is an estimate: next to other mods a mod usually costs less.
  2. **Exact, with the admin's own muninn-measure**: `/measure/start` takes an `add` field and runs the two starts of
     `-add` (progress and cancel over both). Only where the page runs with MUNINN_MEASURE; elsewhere (the public
     GitHub Pages page included) the step says it needs a deployed muninn-measure (Docker), which we do not host,
     and links docker/muninn-measure/README.md.
  3. **No community data yet: a measurement request** in ravens-data, the same request runs users file by issue
     today: a link to a prefilled request issue with the GUID (the user files it with their own GitHub account, Ben
     approves as now; the page creates nothing). Says clearly that the run measures the mod alone, with only the mods
     it needs, not together with the admin's modset; once filed, step 1 works.
  Effort: about three quarters of a day on top (step 2 the most).
- **A server that did not start** (Ben, 10 December 2026; seen in a Pelican server's log: Smokeable Smokes 3.2.6
  did not compile on game 1.9.0.47, `SPK_CharacterControllerComponent.c,442: Can't find variable 'Default'`):
  - Name the mod behind the failing script even without `-addons`: the script path is known, and the console.log
    lists every mod folder ("Adding package '<folder>' ... under name <name>"); the mod folder names carry the GUID.
    Where the files are not on this machine (a container), say which mods could ship the path instead of nothing
    (prefix match like `SPK_`, or the mods whose folders the log names) and point at `bisect`.
  - The short form of the error in WHAT TO DO is cut in the middle of words ("Can'…'Default'…"): shorten at word
    or quote boundaries, and keep file, line and the message itself whole ("SPK_CharacterControllerComponent.c,442:
    Can't find variable 'Default'").
  - When the server did not start, drop the findings that only make sense for a running server ("-logStats is
    set, but the log has no stats line", FPS, hitches); say instead that the session never started.
  - Also say the game version next to the error when it differs from the version the mod was built for (Workshop
    `gameVersion`, with `-workshop`): here 1.9.0.47 against 1.9.0.42.
- **Client logs** (Ben's -maxFPS lab, 12 December 2026, ~/arma/fpslab-2026-12-12, not in Git): Muninn reads a
  client's console.log as a server log and reports "-maxFPS is missing", "-logStats is missing" and "Huginn is not
  loaded" (Huginn was loaded; it logs on the server only). Recognise a client log (CLI Params with `-client`, an
  `ArmaReforgerSteam.exe`/game executable, no server config, no "listening" line) and say so at the top; then drop
  the server findings (start parameters, Huginn, stats timeline) and keep what holds on a client: script
  exceptions, resource errors, mods, and the client's own frame times if the log has them. The page the same.
- **Game time slower than real time.** A frame longer than 100 ms advances the world by 100 ms at most, so under
  overload the game runs slow (lab: world/wall 0.7 at 6.9 FPS, ping doubled, AI updates a quarter). Muninn now only
  says "100 % of the intervals had a frame of 100 ms or more". Muninn: a finding of its own ("the game ran at 70 %
  of real time for N minutes"), from Huginn's minute line; without Huginn, estimate it from the long frames and
  say it is an estimate. Huginn (1.9.1, released with Muninn 0.11.26): the minute line gets the
  world time that passed (`BaseWorld.GetWorldTime()` against `System.GetTickCount()`, both used by the lab mod
  `LAB_FpsLab.c`), e.g. `world=0.70`.
- **Game time and -maxFPS together** (Ben, 12 December 2026): the slow-game-time finding and the -maxFPS findings
  are shown in context: for the minutes the game ran slow, say the server's FPS against its cap ("6.9 FPS against
  -maxFPS 60: the server was far below its cap, the cap played no part; the load did"), and the cap findings
  mention the deepest dips of the session (lowest FPS and how long), so an admin sees whether a dip reached the
  range where the game slows (below 10 FPS) or players feel it (below about 30).
- **The -maxFPS advice waits for a test** (Ben, 12 December 2026). Ben's experience on the FschJgRgt server (the
  A400M mod, later load tests): with a high cap, dips under load stayed at 50-70/100 FPS instead of falling to 30 or
  below. The lab did not refute that: its load was a fixed time per frame (busy waiting N ms), which by design cannot
  show the two open effects, the CPU clock (at a low cap the CPU clocks down, and a spike meets a slower core) and
  per-frame queues. Before changing advice.go and docs/ADMIN.md ("Bohemia recommends 60 to 120", source not found):
  1. Lab test with fixed work per frame instead of fixed time (the open item of the lab), cap 60 against 120 against
     360/none, same work, the CPU governor and clock logged; compare the FPS during the dips.
  2. If available, the FschJgRgt logs around the A400M dips (with Huginn): lowest FPS and how long, against the cap.
  Then word the advice by the result: either "a higher cap softens dips (CPU clock)" with the measured numbers and a
  note on the CPU cost (lab: 171 against 512 CPU seconds), or "above 120 costs CPU only". Cite Bohemia only with a
  source.
- **Player impact as a coloured background** (Ben, 12 December 2026). Huginn and Muninn together:
  - Huginn's minute line gets raw values, cheap per frame (one addition): `t33=`, `t50=`, `t100=` (milliseconds of
    the minute spent in frames of 33, 50 and 100 ms or more: time, not count), `world=` (game time over wall time,
    `BaseWorld.GetWorldTime()` against `System.GetTickCount()`) and `ai=` (active AI at the minute's end,
    `AIWorld.GetCurrentNumOfActiveAIs()`, already read for the hitch lines). No AI update rate on the server (it
    would walk every AI each minute: not cheap, and says little when the AI stands still; it stays a lab value).
  - Muninn computes the impact per minute from those (the curve lives in Muninn, so it can change without a Workshop
    release): a frame of 100 ms or more counts 100 % (the game slows from there, `world` gives it exactly), below
    it rises in steps over 33, 50 and 100 ms, time-weighted (a minute of 120 ms frames is 100 %, one 400 ms spike a
    small bump). The weights below 100 ms are provisional until the fixed-work lab test (after the release) and the
    report says so. Without the new fields (older Huginn, no Huginn): estimated from the stats FPS, marked as such.
  - Shown as the background of the three time charts on one time axis: server FPS, frame times, client FPS. Never
    as a coloured line (the client chart's lines already carry one colour per player).
  - Readable without prior knowledge: each chart carries its own legend strip for the bands ("players notice
    nothing", "slight", "clear", "game slows down") with the thresholds, and the frame-time chart dashed lines at
    33, 50 and 100 ms with their labels; game time slowed (100 ms and more) is hatched on top of the colour.
  - Colours as a setting: red-to-green (default, Ben's choice) and a colour-blind-safe scale (one hue, stronger with
    the impact; Ben's unit leader has a red-green weakness); the page keeps the choice (localStorage), the CLI
    charts take `-colors` (default red-green). Both checked in light and dark mode.
  - Tooltip on every chart: the minute, impact in %, game speed (e.g. 0.92), server FPS, longest frame, active AI.
- **Players on the page: grouping on request, players and platforms on and off** (moved here from the ideas, Ben,
  12 December 2026): grouping by platform (and PC/console) only when the reader picks it; every player (pseudonym,
  never the session id) and every platform can be switched on and off, for the tables and the charts alike; with
  the impact background this shows whether, say, the console players felt the server's dips. The CLI report shows
  the same groups.
- The fixed-work lab test (Ben's high-cap thesis) comes after the release.
- **Percent next to functions/types**: everywhere a function/type count stands against the room (initcost, `-local`,
  the page, findings), also its share of the vanilla room, e.g. "121 functions/types (2.66 %)".
- **`-h`, `-help`, `--help`** print the usage (top level and every subcommand) and exit 0 instead of
  "unknown option".
- Later, not 0.11.28: when a client is kicked for a script checksum mismatch, hint at mods loaded unpacked on a
  Linux server whose script folder differs in case (`Scripts/` against `scripts/`); seen with QM and Bacon.
- Effort with `bisect`: about one day, plus "Add a mod" on the page.

## Plan: Huginn 1.9.2, the same player after a rejoin (Ben, 12 December 2026)

Today a player who leaves and joins again usually gets a new session player ID from the game (QM retest server,
9 December 2026: a rejoin after 2 min 18 s got PlayerId 2 instead of 1), so Muninn shows one player as two. Ben thought
Huginn already recognised a rejoin; it does not. Planned:

- Huginn, on each join (the existing `OnPlayerConnected` hook in HGN_ClientHub/HGN_EventCounter), reads the account's
  identity with `SCR_PlayerIdentityUtils.GetPlayerIdentityId(int playerId)` (returns `UUID`,
  `scripts/Game/Utilities/SCR_PlayerIdentityUtils.c:7`; the vanilla reconnect handling keys its data by it,
  `scripts/Game/GameMode/Components/SCR_ReconnectComponent.c:125,136`). It keeps a map identity → a session number
  (1, 2, 3, … in order of the first join since the server start), in memory only.
- The player line gets the number: `HGN 1 player id=3 p=2 plat=STEAM [rejoin=1]`. The identity is never written, not
  even hashed: the number means nothing outside this server run, and it restarts with every server start.
- Muninn: pseudonyms by `p` when present (else by `id`, as now), so a rejoining player stays "player A"; the CLIENTS
  section and the net and client lines of both connections fold into one player; the report counts rejoins.
- Cost: one map entry per distinct player per server run (a few hundred at most), one lookup per join.
- To check on the test server (`TODO(verify-api)`): the identity is already set when `OnPlayerConnected` fires (the
  reconnect component reads it at disconnect and at spawn), and it is the same after a rejoin; Ben rejoins once
  quickly (within the slot reservation) and once after it. Also what `UUID` offers to be a map key (`UUID.ToString`
  or the type itself), checked in data007 before writing the code.
- Docs: PLAYER.md and PLAYER.de.md ("Rejoining"/"Neu beitreten"), ADMIN.md, the line format in HGN_ClientHub.c.

## Ideas (Ben, 10 December 2026), not planned for a release yet

- **Why the server stopped.** The report could say how the session ended: a stop command or an admin's shutdown,
  a crash (the log ends without the engine's shutdown lines; crash files in the log folder), the script-limit crash
  Muninn already finds, or something else (the log just ends: killed from outside, out of memory, the host
  restarting). Before building: collect the last lines of real logs for each case (normal stop, `#shutdown`, crash,
  `docker stop`/SIGTERM, kill) and check which files the engine leaves; never guess the engine's wording.

## Parked: diag server ("Slow script")

Parked as an idea on 6 December 2026 (Ben), no longer a release item. Findings so far:

- A normal client cannot join a diag server (BI wiki "Development Executables"), so it never runs live; testing
  needs the diag client (`ArmaReforgerSteamDiag.exe`) on a test server.
- Idle cost measured on vanilla Arland with Huginn, 5 minutes each at 60 FPS: frame time 17.3 against 17.0 ms
  (median of the per-second maxima), static script memory 30.5 against 25.9 MB, engine memory 380 against 187 MB.
  Under load not measured. `System.MemoryAllocationKB()` is non-zero only in the diag build.
- "Slow script" (Diag Menu, values off, 1, 2, 5, 10 ms) can only be switched on without a screen through a saved diag
  menu file (`-diagMenu <file>`, default `$profile:diagmenu.save`). The diag server writes none by itself; the file
  has to be saved once from the Diag Menu in Workbench's game mode. The format of the log lines is unknown.
- Value for an admin who does not mod: small. Slow scripts show under real load, which a test server with one diag
  client rarely has, and the hitch events (mods involved), `initcost` and other mods' measurements already point at
  heavy mods on the live server. Useful for mod developers chasing a known slow mod.

## Decisions

- Muninn runs as a web page on GitHub Pages besides the programs; the programs stay for those who do not trust the
  page (decided 5 December 2026).
- Ravens is published openly for everyone, Huginn included (public Workshop mod, public repository, MIT license),
  decided 5 December 2026.

## Open questions for Ben

