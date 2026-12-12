# Ravens: notes for Claude Code

## Project

- **Ravens**, performance analytics for Arma Reforger servers (named 5 December 2026, after Odin's ravens). Two parts:
  **Huginn**, the mod that collects on the server and opt-in on clients (Workshop: "Huginn - Ravens Server
  Monitor", 30 characters; the publish dialog allows only letters, digits, space, dash, dot and underscore, so
  Ben's first choice "Huginn (Ravens) Server Monitor" of 7 December 2026 became this on 8 December 2026), and **Muninn**, the offline analyser that remembers and evaluates (`muninn` / `muninn.exe`).
  Started 5 December 2026 as a side project next to Quartermaster (QM, `~/arma/quartermaster`). Folder `~/arma/ravens`.
- Goal: make it easier for admins to analyse a modset and test new mods. Output: Muninn writes `report.txt` and
  `findings.json` (for an AI) from the downloaded logs. Huginn only writes log lines into console.log, no files on the
  server, so Muninn is required (decided 5 December 2026). The mod only observes, it never stops or changes scripts or mods.
- Design: `docs/DESIGN.md` (read it first). It lists what is verified measurable and what is not. Admin guide:
  `docs/ADMIN.md`. Changes: `CHANGELOG.md` and `CHANGELOG.de.md`. License: MIT (decided 5 December 2026, also for
  Huginn on the Workshop, entered there as a custom license).
- Versioning (Ben, 6 December 2026): `<Reforger major>.<Reforger minor>.<release>`, the release counter starting at 0
  for each Reforger version; first public release 1.9.0 (then 1.9.1, ...; Reforger 1.10 gives 1.10.0). `0.x.y`
  until then. Huginn and Muninn have their own versions since 8 December 2026 (Ben: no Workshop update for every
  Muninn change): Muninn's is `report.Version` in `muninn/internal/report/report.go`, Huginn's `HGN_VERSION` in
  `HGN_FrameSamplerSystem.c`, raised only when the mod changes. Their only contract is the line format `HGN n`.
  Update `CHANGELOG.md` with every user-visible change and `CHANGELOG.de.md` (German translation) at each release at
  the latest; a release moves its part's entries from Unreleased into `## [Muninn x.y.z] - date` or
  `## [Huginn x.y.z] - date`; tag `muninn-v<version>` or `huginn-v<version>`, no tag without the German section. Release notes and announcements carry both changelogs, English
  and German (Ben, 6 December 2026); the release workflow puts both sections into the GitHub release.
- Own Git repo (`main`), ignored by the outer `~/arma` repo. Hosted on GitHub in the org `ravens-arma` (moved from
  Ben's account `0xmex` on 8 December 2026, with Arma 4 in mind): `ravens-arma/ravens` (Huginn and Muninn together,
  public) and `ravens-arma/ravens-data`; the page is https://ravens-arma.github.io/ravens/, and
  0xmex.github.io/ravens redirects there. Never create repos named `ravens` or `ravens-data` under `0xmex`: that
  would break GitHub's redirects of the old URLs. Ravens is open for
  everyone, Huginn included as a public Workshop mod (Ben, 5 December 2026).
- Ben decides scope and priorities; Claude leads the technical side. Talk to Ben in German; everything in the repo is
  English (code, comments, commits, docs).

## Rules carried over from Ben's other mods (see ~/arma/CLAUDE.md and ~/arma/quartermaster/CLAUDE.md)

1. Never guess engine APIs. Check every vanilla class or method in the game's scripts through the arga-enfusion tools
   (pak_grep, pak_cat; scripts live in data007) and cite file:line. Mark anything unverified with `// TODO(verify-api)`.
2. Do not create or hand-edit `.meta`, `.gproj` or GUIDs, never invent GUIDs. Ben creates resources in Workbench,
   Claude edits their text afterwards; resolve GUIDs with rdb_guid_of.
3. Workbench only through Steam. Check that port 5775 listens before any wb_* call. Never use wb_launch or mod_build.
4. Remove the EnfusionMCP handlers (`Scripts/WorkbenchGame/EnfusionMCP/`, git-ignored) before every publish.
5. No statically initialized tables or large static arrays (script init budget). Fixed-size buffers, no allocation per
   sample. The mod must cost less than it measures.
6. Prefix everything in the mod with `HGN_` (Huginn).
7. Server-side by default. The opt-in client probe (concept 1b) only measures and sends rarely; the server evaluates
   and writes everything.
8. Commit after each step, style `area: change`, messages end with
   `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Never push, tag or rewrite history without Ben's OK.
9. Never commit logs or test data (player names, Identity IDs).
10. Every time Ben is to join the test server or start the game to test something, post with the request the
    server's startup parameters and the client's Steam launch options, ready to paste (Ben, 6 December 2026). Client
    for the test server: `-addonsDir "Z:\home\ben\arma\ravens" -addons [<MODS GUIDs>,]6B0B5C75E278A8F2
    -client 10.13.24.50:2001` (the client loads the unpacked Huginn project). Use this machine's LAN address
    10.13.24.50, not 127.0.0.1: Reforger rejects the loopback client (Ben, 6 December 2026, known from QM; the
    server logs "Trying to register connection of possibly unauthorized client"). With other
    mods put Huginn's GUID **last** (`-addons <MODS GUIDs>,6B0B5C75E278A8F2`): run-server.sh loads LOCALMODS after
    MODS, and a different order fails the join with "checksum of loaded addons or their order does not match"
    (6 December 2026).
11. All user-facing text in the 13 Reforger languages via a CSV and generated string tables, like QM (concept 1b).

## Environment (Ben's machine, CachyOS)

- Dedicated server (Linux): `~/.local/share/Steam/steamapps/common/Arma Reforger Server/ArmaReforgerServer`.
  QM's scripts in `~/arma/quartermaster/testdata/server/` show how Ben runs it: `run.sh` (command line mode,
  `-logStats 60000`, `-maxFPS 60`, `-profile`, `-addonsDir`, `-addons`), `compile-check-mods.sh` (compile and stop).
  Copy the approach, not the files (testdata is git-ignored there).
- Workshop mods downloaded by the client: `~/.local/share/Steam/steamapps/compatdata/1874880/pfx/drive_c/users/steamuser/Documents/My Games/ArmaReforger/addons/<Name>_<GUID>/`.
- Server logs: `<profile>/logs/logs_<date>_<time>/console.log`, `script.log`, `error.log`.
  Real sample logs: `~/arma/quartermaster/testdata/server/profile/logs/` (local only, do not copy into this repo).
- Client logs (Reforger runs in the Workbench Proton prefix 1874880): `.../compatdata/1874880/pfx/drive_c/users/steamuser/Documents/My Games/ArmaReforger/logs/`.
- Workbench addons folder: `.../compatdata/1874880/pfx/drive_c/users/steamuser/Documents/My Games/ArmaReforgerWorkbench/addons/`
  (Ben's addons are symlinked there).

## Log formats seen (5 December 2026)

- `-logStats`: `DEFAULT      : FPS: 60.0, frame time (avg: 16.7 ms, min: 2.5 ms, max: 55.9 ms, mean: 16.7 ms, median: 16.5 ms), Mem: 178154 kB, Player: 0, AI: 4, AIChar: 0, Veh: 0 (0), Proj (S: 0, M: 0, G: 0 | 0), Streaming(Dynam: 81, Static: 6958, Disabled: 25 | New: 0, Del: 0, Bump: 16)`
- Script warnings (path starts with `Scripts/`, capital S): `SCRIPT    (W): @"Scripts/Game/Editor/.../SCR_EditableEntityComponent.c,787": 'GetPlayerPlatformKind' is obsolete`
- Init size: `SCRIPT       : Module: Game; loaded Nx files; Nx classes; used N K of static memory; ...`
- Start-up phases: `PROFILING    : Compiling Game scripts took: N ms`, also `CreateEntities`, `Game::LoadEntities`,
  `Entities load`, `Initializing road networks...`, `Loading StringTable`, `ScriptProjectManager init`.
- Addons: `ENGINE       : gproj: '<path>/<Name>_<GUID>/addon.gproj' guid: '<GUID>' (packed)`.
  The engine prints the list twice: under `Available addons:` (everything in `-addonsDir`) and under `Loaded addons:`
  (the modset). Only the second one is the modset (6 December 2026, 243 against 11).
- With a player connected the stats line ends with `, [C0], PktLoss: 0/100, Rtt: 0 ms` (one block per client).
- Timestamps: default `HH:MM:SS.mmm`, `-logTime datetime` gives `YYYY-MM-DD HH:MM:SS.mmm`, `-logTime none` none.
  Command line: `ENGINE : CLI Params: ...` (may contain passwords, redact).
- Test server: `tools/run-server.sh` (UDP port 2001: `-bindPort` is no startup parameter, only a config entry, so
  the script does not set it; profile in git-ignored `testdata/server/profile`).
- `-logStats 0` switches the stats lines off (live server log, 6 h, no stats line). Muninn warns since `2c332e1`.
  `-logStats` without a value logs every second (test server, 5 December 2026).
- `-logLevel warning` drops every normal line: no `CLI Params`, no `gproj:`, no PROFILING, no stats lines; only
  warnings, errors and a few context lines remain (test server, 5 December 2026). Muninn detects it by their absence.
- Context lines: a log entry can be preceded by indented engine context lines with the same timestamp
  (`WORLD : UpdateEntities`, ` WORLD : Frame`, `  RPL : rpl::Pip::ProcessNetToGame`, then the indented message).
  They are not hitches or errors, only where in the frame the message was logged.
- Third-party mods that log useful numbers (first live log, Pelican-hosted PvE server, 145 addons, 5 December 2026):
  - ServerPerformance_ByCryneX: every 5 min `[SERVER PERF] Health: lastFPS~N | baselineFPS~N | alerts=N | dynamicEntities=N`
    plus `[SERVER PERF] Heartbeat: ... players=N`; alerts as `[SERVER PERF HEALTH] WARNING | ... estimatedFPS~N | frameMs=N`.
  - BetterViewDistance (BVD): warns `unlimited BVD character holds ... Local sliders do not reduce server replication`
    when no network limit is configured; joins log `characterHoldEntities=N, networkLimit=Nm`.
  - KovaxATAK: `[GAZ_ATAK][health] player-store write Nms (budget Nms) — disk-write hitch on the server frame`.

## Lessons from the first live log (5 December 2026, analysed by hand)

- The log was a 6 h session without `-logStats`; FPS came only from the CryneX mod. FPS fell from about 200 to 88 while
  players stayed at 27-29 and dynamic entities doubled (19k to 39k), about +0.3 ms frame time per 1000 entities.
  The entity count was the most telling number: Huginn should sample it with FPS (concept part 1, not yet in the doc).
- `maxFPS 360` on an idle server is just the cap; a single 1 s alert value is not the session's FPS. Reports must
  show the timeline, not the extremes alone.
- Attribution stayed a hypothesis (BVD without a network limit, entity accumulation from AI/corpses/gear). With
  `-logStats 10000` the AI/AIChar/Veh counts would have told what the entities were.
- Ben puts sample logs into the repo root (`console.log`); `*.log` is git-ignored, never commit or copy them.

## Status (5 December 2026)

- Muninn reads console.log (both timestamp formats, header, CLI params with redaction, `-logStats` lines, addon list)
  and prints a summary: max frame time percentiles, hitch share, entity load, worst intervals by max frame time, and
  hints checked against the log content. `muninn compare` compares two or more sessions (modset diff, load check).
  Not yet: trend view. Init cost per mod: `muninn initcost -config <server.json> -cache testdata/initcost/cache
  -o testdata/initcost/<name>` (starts the local server once per mod, ~12 s each; `-read <folder>` evaluates
  earlier runs; the cache holds the Kunar mods, 2.2 GB; mods already in `-cache` stay, new downloads are removed
  at the end unless `-keep-mods`).
- Huginn 0.1.0 (5 December 2026): project `Huginn/` (GUID `6B0B5C75E278A8F2`, symlinked into the Workbench addons),
  `HGN_FrameSamplerSystem` registered via a `ChimeraSystemsConfig.conf` override, prints `HGN 1 start|min|stop` lines;
  verified on the test server (`LOCALMODS=6B0B5C75E278A8F2 tools/run-server.sh`, the server compiles the unpacked
  project itself). Engine lessons: `Print(stringVariable)` logs `string line = '...'`, use `PrintFormat("%1", line,
  level: ...)`; `OnCleanup` runs on Ctrl+C shutdown; `System.MemoryAllocationKB()` is 0 on the Linux server.
- Huginn 0.2.0 (5 December 2026): hitch detection with context (`HGN 1 hitch ...`), test stalls only with
  `DEFINES=HGN_TEST tools/run-server.sh` (`-scrDefine HGN_TEST`). Muninn lists the hitch events in its HUGINN section.
- Huginn 0.4.0 (6 December 2026): modset lines and the entity census (`HGN_EntityCensus`,
  `HGN 1 ents ...`). Engine lessons: `vanilla` is a keyword (only in modded classes), never a variable name;
  `GetSourceAddons` lists the defining addon first; most `DYNAMIC` entities have no prefab (`GenericEntity`), so the
  census total is not `-logStats` `Dynam`. Modded test server: Kunar modset from `~/arma/kunar/publish/
  server-config-snippet.json` with `SCENARIO='{67760B769C2D1E5F}Missions/SilencePVEKunar.conf' MODS=<its 8 GUIDs>`.
- Huginn 0.5.0 (6 December 2026): `HGN_EventCounter`, events around hitches (`evh`, `ev10`,
  `evmods`, minute `ev`). Engine lessons: `out` is a keyword too; an AI group spawns its members in the frames after
  the group (squad: hitch frame `edit:1`, members later `spawn:6`). Join test with Ben (6 December 2026): join,
  pspawn, death and left all counted. Events before the 30 s warm-up are dropped (world load: 667 edit).
- Muninn 0.6.0 (6 December 2026, released): `report.txt` and `findings.json` (schema 1, `internal/report/
  json.go`), `-o`/`-n`/`-intervals`/`-hitches`, web button with two fields and `muninn.analyse`; `tools/web-parity.sh` compares both files. Huginn only
  changes its version number.
- 0.7.0 (6 December 2026, released): messages per mod (`internal/logmsg`), mod packages (`internal/pak`,
  `internal/modpkg`, `muninn -addons`, page mod folder picker), Huginn's `$profile:huginn.json` (on the server
  `<-profile>/profile/huginn.json`, Ben chose it after `$profile:../` turned out to lack FileExists/OpenFile).
  Engine lessons: `FileIO.FindFiles` only sees real folders, Huginn cannot list mod scripts; the running phase
  starts at `PROFILING : Game::LoadEntities took`. Check with a Workshop folder:
  `ADDONS=<.../ArmaReforger/addons> tools/web-parity.sh <console.log>`.
- Concept 0.2 (5 December 2026): attribution order, frame sampler via `GameSystem`, entities per mod, client probe
  moved back. Huginn's output: log lines only (`HGN 1 ...`), decided 5 December 2026.
- Third-party perf lines (`internal/modperf`, after 0.8.0): CryneX health lines as fallback FPS timeline, CryneX
  alerts, Kova x ATAK over-budget reports, BVD without network limit (sections SERVER PERFORMANCE (CryneX) and
  OTHER MODS' REPORTS, `other_mods` in findings.json), and in `muninn compare` (FPS ESTIMATES table, changes without -logStats).
  Checked on Ben's live log in `testdata/server/console.log` (11.5 h, 139 CryneX values, 52 ATAK reports).
- Charts (0.10.0, released): timeline (`internal/report/timeline.go`), renderer `internal/chart/chart.js`+`chart.css`
  shared by the page (Charts tab, copied by build-web.sh) and `muninn -chart` (`chart.html`, embedded); TIMELINE
  sparklines in report.txt, `muninn events`. Look at the charts with headless Brave (`brave --headless=new
  --screenshot=...`, or the DevTools protocol for the page with a file input) before calling it done.

- Client probe (for 1.9.0, 6 December 2026): scripts `HGN_ClientHub`, `HGN_PlayerController`, `HGN_ClientSettings`,
  `HGN_ClientProbeSystem`, `HGN_SettingsSubMenu`; texts in `translations/hgn_strings.csv` (`tools/hgn_strings.py`);
  Muninn `internal/report/clients.go`. Workbench resources done (system entry, `HGN_SettingsSubMenu.layout`,
  `SettingsSuperMenu.layout` override, string tables in Huginn's own definition); join test passed on 6 December 2026
  (PC, Proton). String tables: every `LanguageDefinition` needs an explicit `Code` line; Workbench omits the default
  `Code "en_us"` and the game then finds no English table (checked with `WidgetManager.Translate` on the server).

- Script limits (6 December 2026, for 1.9.0): Muninn recognizes both limits in a failed start (findings
  `script_limit_crash`, `init_budget_exceeded`); `muninn initcost -limits` measures the headroom with the probe addon
  `RavensProbe/` (GUID 6B0D0E38E04B6D22, created in Workbench; its `resourceDatabase.rdb` is committed because the
  server only compiles scripts in folders the rdb knows; `muninn/internal/initcost/probe/` holds copies, a test
  checks they match). See docs/DESIGN.md "Script limits".

- Community data (6 December 2026, started before 1.9.0 on Ben's wish): `muninn initcost -alone` (each mod with what
  it needs against no mods), `muninn data check|add|index` (`internal/community`), the question at the end of
  `initcost -alone` that opens the filled issue form. Repo `~/arma/ravens-data` (own Git repo, local only until Ben's
  OK; ignored by the outer ~/arma repo): issue form, workflow `file.yml` (needs a Muninn release with `data`, i.e.
  0.11.0), page `index.html`. Hidden pre-release 0.11.0 of Huginn on Ben's live server once the Workshop takes uploads
  again (about 8/9 December 2026), then public 1.9.0.

## Workflow

- Plan mode before engine work. Small steps, Ben compiles and tests, then continue.
- Start with milestone 1 (offline analyser on existing logs), see `docs/DESIGN.md`.
- Analyser: Go, standard library only, in `muninn/`. Check with `gofmt -l .`, `go vet ./...`, `go test ./...`;
  build with `go build -o muninn ./cmd/muninn` (Windows: `GOOS=windows GOARCH=amd64`). Binaries are git-ignored.
  Shared report code lives in `internal/report` (reads `io.Reader` only, no `os`); `cmd/muninn-web` is the
  WebAssembly build for the page in `web/`. Also run `GOOS=js GOARCH=wasm go vet ./...` and `tools/web-parity.sh`.
  Releases: Muninn: bump `report.Version`, both changelogs, tag `muninn-v<version>` and push it; GitHub Actions
  builds the binaries, the page (GitHub Pages) and the release (marked latest: ravens-data downloads Muninn from
  it). Huginn: bump `HGN_VERSION`, both changelogs, tag `huginn-v<version>`; the workflow publishes a release with
  the notes only, never latest; the mod goes to the Workshop from the Workbench. Do not build releases by hand any more.
  Test fixtures are hand-written lines in the tests, never copies of real logs.
- `muninn-web` (8 December 2026): `cmd/muninn-web-server` + `internal/mirror`, image from `docker/muninn-web/`
  (needs `tools/build-web.sh` first; `.dockerignore` lets only `muninn/` and `dist/site` in). Test locally with
  Podman: `podman build -f docker/muninn-web/Dockerfile -t localhost/muninn-web:test .`. Plan for measuring:
  docs/DESIGN.md "Plan: self-hosting and measuring for everyone".
- `muninn-measure` (9 December 2026): `cmd/muninn-measure-server` + `internal/measure`, image from
  `docker/muninn-measure/` (Debian trixie-slim, steamcmd checked against its SHA-256), behind muninn-web's
  `/measure/` proxy only; hardened (token not in the child environment, read-only root, caps dropped, see
  `SECURITY.md`). Docker 29 with compose is installed: `sudo docker ...`, Ben is not in the docker group on purpose.
  The egress rules in `docker/muninn-measure/README.md` were checked on real Docker (LAN dropped, internet kept).
- Images (9 December 2026): `.github/workflows/images.yml` builds both images for a release (called by release.yml)
  and checks them daily (Debian updates in muninn-measure, Trivy fixable HIGH/CRITICAL, govulncheck → issue);
  rebuilds take the release's source and main's Dockerfiles, tags `:<v>`, `:<v>-<date>`, `:latest`. Dependabot
  digest-only PRs of the base images are merged by ci.yml once both images build, which then dispatches
  images.yml. Every workflow builds with `go-version: stable` (0.11.21 was built with Go 1.24 from go.mod's go line).
  Actions are pinned by commit SHA in both repos. Both ghcr.io packages are public (Ben, 9 December 2026).
- Release speed: tag right after the push; the release job runs the tests itself (about 6 minutes in all).
- Community data (9 December 2026): entries with two or more needed mods measured only before Muninn 0.11.12
  (load order fix) are `recheck` in the index and measured again; a newer submission supersedes the older ones.
  ravens-data measures four times a day (`ci/rules.json` `runs_per_day`; only the 04:17 run takes the watchlist),
  eight runners in parallel. Withdraw one mod with `/withdraw <GUID> <reason>` (label `partly-withdrawn`). Ben is
  org owner (role admin) but comments as MEMBER: workflows check the repository permission, not the association.
- Muninn skips `Wrong GUID/name ... .st" in property "StringTableSource"`: every packed mod with own string tables
  logs it (37 on Ben's live server), it is no Huginn bug.
- Muninn 0.11.26 and Huginn 1.9.1 (12 December 2026, Ben wanted them the same day): impact on players as the
  charts' background (Huginn's `t33/t50/t100/world/ai`, Muninn `internal/report/impact.go`), colour schemes,
  platform toggles, client logs, findings `game_slowed`/`player_impact`, and the `-read`/`-only` change.
- Muninn 0.11.27 (12 December 2026): the player guide on the page and brighter dark-mode impact colours.
- Next: Muninn 0.11.28 with `muninn bisect` (docs/DESIGN.md "Plan: `muninn bisect`") and the rest planned there
  (Ben, 10 December 2026, not started): mod folders from the log's CLI Params, `initcost -add`, percent next to
  functions/types, `-h`/`--help`, the not-started-server fixes, and ravens-data's retry and self-starting runs.
- Huginn 1.9.2 (Ben, 12 December 2026): the same session number for a player after a rejoin (DESIGN.md "Plan: Huginn
  1.9.2"). Player guide: docs/PLAYER.md and PLAYER.de.md, also on the page as players.html (cmd/mdpage, build-web.sh).
