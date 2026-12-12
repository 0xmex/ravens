# Changelog

All notable changes to Ravens are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
Versions: `<Reforger major>.<Reforger minor>.<release>` from the first public release (1.9.0) on, the release
counter starting at 0 for each Reforger version; `0.x.y` during development.
Huginn (mod) and Muninn (analyser) have their own versions since 8 December 2026: a section `[Muninn x.y.z]` or
`[Huginn x.y.z]` belongs to that part's release. Every Muninn reads every Huginn of the same line format (`HGN 1`).
Up to 0.11.20 both shared one number (sections `[x.y.z]`).
German version: [CHANGELOG.de.md](CHANGELOG.de.md).

## [Unreleased]

## [Muninn 0.11.27] - 2026-12-12 (player guide)

### Added
- The web page has the guide for players, in English and German (players.html, players.de.html, from
  docs/PLAYER.md): why admins ask, what the game sends, what it costs, how anonymous it is, and every player line
  in the log, with an example chart in light and dark.

### Changed
- Charts: brighter impact colours in dark mode, so "slight" and "clear" stay apart on the dark background.

## [Huginn 1.9.1] - 2026-12-12 (impact fields)

### Added
- The minute line gets `t33=`, `t50=` and `t100=` (milliseconds spent in frames of 33, 50 and
  100 ms or more), `world=` (game time against the wall clock: a frame of more than 100 ms advances the world by
  100 ms only) and `ai=` (active AI).

## [Muninn 0.11.26] - 2026-12-12 (impact on players)

### Added
- Charts: the server FPS, frame time and client FPS charts show the impact on players as their background, in four
  levels from "players notice nothing" to "game slows down" (hatched), each chart with its own legend; the frame time
  chart has dashed lines at 33, 50 and 100 ms. With Huginn 1.9.1 per minute, else estimated from `-logStats`.
- Charts: the colours of that background are a setting, red to green or colour-blind safe (one hue); the page keeps
  the choice, `muninn -chart -colors rg|cb` sets it for chart.html.
- Charts: the tooltip names the minute's impact, game speed, FPS, longest frame and active AI.
- Charts: every reporting player gets a line of their own (before: seven, the rest shared one); the Client FPS chart
  switches platforms on and off and can show one median line per platform instead.
- Findings `game_slowed` (how long the game ran slower than real time, the lowest game speed) and `player_impact`
  (how long players were likely to notice the server), each with the FPS against `-maxFPS` in the worst minute.
- A game client's log is recognised (`-client` on its command line): Muninn says so (`client_log`) and leaves out
  the server's findings, such as a missing `-maxFPS`, `-logStats` or Huginn.

### Changed
- `muninn initcost -read <folder>` needs nothing else: the folders of the starts tell the mods and the kind of
  measurement (`-alone`, `-whole`, `-limits`). `-only <GUID>,…` submits only these of the measured mods.

## [Muninn 0.11.25] - 2026-12-09 (four runs a day)

### Changed
- Measurement requests: ravens-data's `ci/rules.json` takes `runs_per_day` (runs evenly spaced from `run_at`), so the
  queue is measured several times a day; the expected run in a reply follows it.
- Measurement requests: the expected run in a reply links to timeanddate.com, which shows it in the reader's own
  time zone (GitHub has no markup for that).

## [Muninn 0.11.24] - 2026-12-09 (requests recheck)

### Fixed
- Measurement requests measure a `recheck` entry again instead of answering it as already measured.

## [Muninn 0.11.23] - 2026-12-09 (recheck, quieter start-up)

### Changed
- Community data: a mod that needs two or more others and was measured only before Muninn 0.11.12 (which fixed the
  load order of needed mods) is marked `recheck` in the index; requests, the daily run and `initcost -skip-known`
  measure it again. A measurement from 0.11.12 or later supersedes the older ones of that entry instead of making
  it `differs` (they stay in the history).
- Messages: `Wrong GUID/name ... .st" in property "StringTableSource"` is no longer listed as an error. A packed
  mod ships only its runtime string tables, so the engine says this for every mod with its own texts at each start
  (37 on a live server with 145 mods, Huginn among them); the texts work.

## [Muninn 0.11.22] - 2026-12-09 (own server, measuring, security)

### Added
- Web page: a **Community data** link to https://ravens-arma.github.io/ravens-data/ (and the data page links back
  to the Muninn page).
- muninn-web and muninn-measure hardened: security headers with a content security policy, HSTS over HTTPS, server
  timeouts, and request-size limits; the `/measure/` proxy forwards only the add-on's four paths and treats its
  answers as sandboxed JSON; muninn-web serves only the data files (JSON) from an unverified copy, never pages or
  scripts, and bounds a copy's size. muninn-measure keeps the auth token out of the environment the untrusted
  Workshop mod code runs in, requires a token of at least 16 characters on every endpoint, runs steamcmd from the
  volume so the root filesystem can be read-only, and prunes old runs. The compose files run both containers
  read-only, drop every Linux capability, forbid new privileges, and limit processes and memory; the README adds an
  egress firewall for the measuring container.
- `muninn data withdraw -mod <GUID>` takes back one mod's submissions from an issue and keeps the issue's other
  mods; in ravens-data as `/withdraw <GUID> <reason>`.
- Web page: a server's `config.json` opens **Measure modset** (only the mod list is read, in the browser): a
  button opens a filled-in measurement request in ravens-data, the `muninn initcost` command can be copied, and
  "Measure on this server" waits for the `muninn-measure` add-on. The Script budget tab requests the versions the
  community data lacks the same way.
- Measurement requests (community data): `muninn data request` answers an issue that lists mods (GUID and
  version; the key is both, so a unit's version is measured even when others are known) with one line per mod:
  already measured, already waiting, added with the expected run, or not queued when the queue is full. Runs are
  packed by mod count and download size within ravens-data's `ci/rules.json`; `muninn data watch -queue` plans the
  requests due in a run as groups pinned to their versions.
- `muninn initcost -mods GUID@version` measures that version instead of the newest.
- `muninn-web`, a Docker image (`ghcr.io/ravens-arma/muninn-web`) with Muninn's page and a copy of the community
  data for your own server: fetched from GitHub at start and every 6 hours, only changed files, each checked against
  GitHub's hash; kept in a volume for GitHub outages; every instance can be another's mirror (used only when GitHub
  cannot be reached, shown on the page as not verified). Optional HTTPS with certificate files that are reloaded on
  renewal. Built and signed by the Muninn release. Setup: `docker/muninn-web/README.md`.
- Web page: behind `muninn-web` the Script budget tab says where the community data came from (commit and date) and
  warns when it is a mirror's copy or was not fetched for more than 7 days.
- Images kept current: a daily check rebuilds muninn-web and muninn-measure of the newest release when Debian has
  an update for a package in them or Trivy finds a fixable vulnerability (new tag `:<version>-<date>`, with an
  SBOM); Dependabot's new base image digests are merged and rebuilt once both images build. muninn-measure is now
  published with each release. Releases, the page and the images are built with the newest Go (0.11.21 was built
  with Go 1.24, which no longer gets security fixes); govulncheck runs on every change. The GitHub Actions are
  pinned by commit.
- `SECURITY.md`: how to report a vulnerability privately, what each part can reach, and the container check.

## [Huginn 1.9.0] - 2026-12-08 (first public release)

Huginn on the Workshop for everyone: "Huginn - Ravens Server Monitor" (6B0B5C75E278A8F2), for Reforger 1.9.
Tested on a live server with players on PC and PlayStation 5.

### Changed
- The server line takes the name from the new `serverName` key in `huginn.json` and is written at the start. The
  dedicated server cannot read its own name from the game (no line came on a live server); existing files get the
  key added, empty.

## [Muninn 0.11.21] - 2026-12-08 (own versions)

### Changed
- Huginn and Muninn have their own versions and releases (tags `muninn-v…` and `huginn-v…`): a Muninn release needs
  no Workshop update of Huginn, and Huginn gets a new version only when the mod changes. Muninn reads every Huginn of
  line format 1.

## [0.11.20] - 2026-12-08 (moved to ravens-arma)

### Changed
- Ravens moved to the GitHub organisation `ravens-arma`: the repository is https://github.com/ravens-arma/ravens and
  the web page https://ravens-arma.github.io/ravens/. Old GitHub links redirect, the old page address forwards to the
  new one. The community data moved along (`ravens-arma/ravens-data`).

## [0.11.19] - 2026-12-08 (trust box at the top)

### Changed
- Web page: the green "Your logs never leave your browser" box with "Don't trust us: check it yourself" moved to the
  top, above the feature tiles. The check adds a way without any tools (search the newest attestation on GitHub for
  the SHA-256 the page shows) and the GitHub CLI commands for Windows, macOS and Linux.

## [0.11.18] - 2026-12-08 (check it yourself)

### Added
- Web page: a box "Don't trust us: check it yourself" under the pickers: the offline test, what the browser's network
  tab shows, and how to check that the page is the code on GitHub.
- Release: GitHub signs a build provenance for every release file and every file of the web page; check one with
  `gh attestation verify <file> --repo ravens-arma/ravens`. The release notes and the admin guide say how.

## [0.11.17] - 2026-12-07 (server FPS read right)

### Added
- Findings `max_fps_missing` (warning: the server runs without `-maxFPS`) and `max_fps_above_recommended` (info:
  `-maxFPS` above Bohemia's recommended 60 to 120, so FPS above that are spare capacity and a drop from the cap is no
  problem by itself).
- Admin guide and AI guide: a section "Server FPS and frame time" on why the longest frames matter for players and
  the mean FPS does not, with Bohemia's recommendation and tracker reports.

### Changed
- `mod_over_budget` weighs the reports against the session: below one an hour it is info ("rare, negligible"), from
  one an hour on a warning with the rate. Its advice no longer suggests settings the mod may not have.
- findings.json: `about` tells an AI how to read server FPS and to weigh findings by how often they happened;
  `package` in `modset` is `not_in_folder` instead of `missing` and explained in `about.terms`: it only means the mod
  folder given to Muninn lacked the package, not that the server missed the mod. An AI had read "missing" as
  "install these mods".

## [0.11.16] - 2026-12-07 (right mods in the reports for mod authors)

Version 0.11.15 was tagged but never released (GitHub's release run failed to start); 0.11.16 carries its changes.

### Fixed
- Reports for mod authors blamed the wrong mod for a missing file named by a prefab that several mods change (Smokeable
  Smokes for Ratnik gear named by `Character_USSR_BaseLoadout.et`, which 4 mods change): such files are no longer put
  on any of them; report.txt names all, "the reference is in one of them". A referring prefab is only blamed for
  missing files, not for errors in the content of a game file.
- Numbers in resource paths were replaced by N in message texts (`Helmet_6B47_Close.et` shown as
  `Helmet_NBN_Close.et`), which also put different files into one message group. They now stay.
- Quoted text without letters is kept in the redacted texts (`Unknown keyword/data '<<'`, merge conflict markers in a
  prefab, was shown as `'…'`).

## [0.11.14] - 2026-12-07 (reports for mod authors, Dependencies tab, split mod packages)

### Fixed
- Mods split over several archives (`data.pak`, `data001.pak`, ...; BundeswehrMod and 9 more in a 149-mod modset)
  were read from `data.pak` only, so files in the other archives were "shipped by no mod of the modset". Muninn now
  reads all of them (`-addons`, the page's mod folder, initcost).

### Added
- Muninn's page: a Dependencies tab draws the modset as a graph (an arrow from each mod to the mods it needs, bigger
  dots for mods many others need, colours for mods with errors). Zoom with the wheel or the buttons, pan by dragging
  the background, drag a mod to pin it (double-click frees it), find a mod by name, game addons on request. Needs
  the mod folder.
- Reports for mod authors: per mod the exceptions and errors of the session with a template to copy, and a state:
  update first (a newer Workshop version, with `muninn -workshop`), check first (the mod is inferred) or ready to
  report. In `mod-reports.md`, report.txt (FOR MOD AUTHORS), findings.json (`mod_reports`) and the page's new Mod
  authors tab. Muninn sends nothing; the checklist asks to look for earlier reports first (Workshop page, the mod's
  Discord or GitHub, Arma Discord #enf_showcases).
- A file in no mod (missing, or a wrong path) is put on the mod whose prefab or config named it, the last one loaded
  before it: report.txt says "named by <prefab> of <mod>", findings.json `named_by` and `named_by_in`, the message
  group's mod with `via: referrer` (7 December 2026: ArsArmaBelt.xob, named by a belt prefab of RussianArmedForces-Core).

## [0.11.13] - 2026-12-07 (disconnects with their causes, chart lines to hide, taller charts)

### Added
- Disconnects: Muninn reads the engine's RPL lines and lists every player connection that ended as a timeout, a
  leave or an end by the server (kick, ban, error, with the engine's codes), each with its connection's round trip
  and loss in the 3 minutes before and whether most players lagged at once (report.txt NETWORK, `disconnects` in
  findings.json with every end, findings `disconnect_timeouts_widespread`, `disconnect_timeouts_own`,
  `disconnect_timeouts`, `disconnects_by_server`; events in Charts). The identity in those lines is the
  `-logStats` connection index C<n> (checked on a live log: 53 of 55 ends).
- Charts: every line can be hidden and shown by clicking its name (with many lines also all or none at once), and
  the chart height is chosen above the charts (small, medium, large; medium is the new default, taller than before).
- Muninn's page, Script budget tab: the estimate notice names the mods of the modset that are not in the community
  data; their room is missing from the sum, so the real free room is smaller than shown.

## [0.11.12] - 2026-12-07 (community data: fixed load order, game version a mod was built for; budget estimate notice)

### Added
- `muninn data built-for`: fills in, from the Workshop, the game version each measured mod version was published
  for (`built_for` in the community data; the Workshop page lists the last 10 versions, older ones get "unknown").
  The filing workflow runs it after `data add`; the community data page marks a mod version built for an older game
  than the one it was measured on.
- Muninn's page, Script budget tab: a notice above the bars that without a measurement of the whole modset they are
  an estimate, that the server most likely uses less room (shared code counts once there), and how to get the exact
  figure (`initcost.json` of `muninn initcost -whole -limits`, picked with the log).

### Fixed
- `muninn initcost -alone` loads every modset in one fixed order (each mod after the mods it needs, otherwise by
  GUID). The order changes the values slightly (RHS with WCS_Armaments: 2 K static memory and 1 function/type), and
  the order of a `-mods` list differs from run to run, so the same mod measured "differs" in the community data
  (Bundeswehr Equipment - Stable 3.0.0, #11 against #15 and #18).

## [0.11.11] - 2026-12-07 (community data: needed mods with -mods, mod lists measured once)

### Added
- `muninn initcost -no-lists`: measures a mod list as one mod instead of measuring its mods one by one. The
  measuring workflow of the community data uses it: its plan gives every mod to one group, and resolving lists
  there measured the same mods (RHS, WCS_Armaments) in several groups of one run.

### Fixed
- `muninn initcost -alone` with `-mods` (the community data's measuring workflow) took a mod whose needed mods were
  not in the list for a mod that needs nothing: the server loaded them anyway, so its value held theirs, "needs"
  was empty and its own share equalled the value. The needed mods now join the modset from the packages (measured
  alone only when listed). Found in 34 community entries, e.g. Silence PVE - Kunar: own share 104, in truth 9.

## [0.11.10] - 2026-12-07 (network: packet loss and round trip per player, advice per finding, initcost -local)

### Added
- `muninn initcost -local <project folder>`: estimates the start-up cost of a mod in the making from its unpacked
  Workbench project, with the Workshop mods it needs, against no mods (script files, classes, static memory, share
  of the script limits, its own share). Prints the result only, marked as an estimate; nothing is saved or
  submitted. Checked against a Workshop package measured both ways: same values.
- Network: the packet loss and round trip time of every connected client, from the `-logStats` lines (read before,
  shown nowhere). The report (SERVER PERFORMANCE, network) and findings.json (`network`) tell whether clients lost
  packets together (a shared cause: the host's network or a server hitch) or each on their own (their connection);
  findings `packet_loss_widespread` and `packet_loss_clients`. Lag spikes many players share at once (a round trip
  of twice their own median and 100 ms more) are counted and checked against server hitches in the same interval:
  finding `lag_spikes_widespread`. What PktLoss and Rtt mean was calibrated on a test server (tools/netcal.sh,
  docs/DESIGN.md): PktLoss is the % of the server's packets to the client lost or late, Rtt the full round trip,
  which a server frame hitch does not raise. Charts
  has **Packet loss**, **Round trip time** with one line per connection, and **Clients affected at once**.
- Huginn measures each player's connection on the server every second (`net` lines per player and minute,
  `netwide` lines for seconds in which most players lag or lose packets at once; `huginn.json` key `net`); nothing
  is sent by the players for it. The opt-in client probe also reports the player's own ping and the packet loss on
  its way to the server, which the server cannot see (the options text says so in 13 languages). Muninn shows it
  per player by pseudonym and platform, checks shared seconds against Huginn's hitch times and takes its network
  findings from it (`net_widespread`, `net_players`, `net_upload_loss`); Charts marks the shared seconds.
- Advice: every finding carries Muninn's first step (`advice` in findings.json), and report.txt starts with
  **WHAT TO DO**: the findings, problems first, each with its step. An AI reading findings.json takes it as a
  starting point (docs/AI.md).

### Fixed
- Client probe: the player's choice to share performance was lost every time the game left a modded server (the
  game drops unknown settings in the vanilla main menu), so players had to switch it on again on every visit.
  Huginn now also keeps it in `huginn_client.json` in the player's profile and restores it when a world with Huginn
  loads.
- Community data: the summary of a measurement lists the mods Muninn left out, each with the reason, marks mods
  without scripts as "no scripts" instead of zeros, and shows a mod's own share next to the value with the mods it
  needs. A mod skipped because its package was not downloaded now names the failed full start as the cause.
- Community data: `muninn data watch` leaves out mods that need a mod no longer on the Workshop (its page is gone,
  while the pages of the mods that need it still list it). The server cannot download it, so their measurement
  failed every time; the plan lists them under "left out", and they come back once their author fixes it.

## [0.11.9] - 2026-12-07 (modset measured as a whole, static initializer fix, removed Workshop mods)

### Added
- `muninn initcost -whole`: starts only the game without mods and the full modset (no start per mod); with `-limits`
  it measures the exact room the modset leaves under both script limits. initcost.json now names the measured modset
  (`modset`: GUID, name, version; `mode: "whole"`).
- Script budget on the page: pick an `initcost.json` of the whole modset together with the log, and the tab shows the
  measured free room instead of the sum of the community shares (which is too high for large modsets). The modsets
  are matched by GUID: the same modset is measured, a few mods more or fewer are estimated and named, another game
  or mod version asks for a new measurement. The tab explains why and how; so does the admin guide (new section
  "The script budget on Muninn's page"). The measurement stays local, it is not community data.
- Script budget: added-up figures are marked ≈ and the notes say for which limit the sum is too high (functions and
  generic types); the tab warns when less than 2 % of a limit is left.

### Fixed
- `initcost -limits`: with the functions/types limit nearly full, the static initializer search ran into that limit
  (every `static ref` object takes room there too) and showed far too little room (a 146-mod server: 22 free instead
  of 333). Muninn now tells the two failures apart (the crash in `#InitGlobals` is named in `crash.log`) and then
  measures the static initializers again with plain `static int` probes, converted to the usual unit
  (initcost.json `statics_int`, `vanilla_statics_int`; `statics_blocked` when even that fails). Community values
  keep their unit.
- `initcost`: when the first start fails because a mod or one it needs is no longer on the Workshop ("Addon ... was
  not found on workshop", e.g. CIE Marder 1A3, which several Bundeswehr mods need), Muninn leaves those mods out
  (looked up on the Workshop), says why, and starts again; the mods left out are listed as not measured. And with
  `-alone` a mod whose package (or the package of a mod it needs) is missing is no longer measured: alone it would
  bring its dependencies along unseen, and its value would include theirs. Both happened in the measuring workflow
  on 7 December 2026 (five groups with values that included dependencies, rejected).
- Page: an `initcost.json` picked after a log is added to the open sessions instead of replacing them (and a log
  picked after an `initcost.json` keeps it), so log and measurement can be picked one after the other. An
  `initcost.json` of `-whole` on its own lists the measured modset and says to pick it with the log.

## [0.11.8] - 2026-12-07 (official addons, any .gproj)

### Added
- Official addons: the game's own addons (core, data and DLCs such as Rally) are recognized by their path in the
  server's `./addons` folder. The report names them apart ("146 mods, game and DLC core, data, rally"),
  findings.json marks them `"official": true`, `initcost` does not measure them (the game loads them in every start,
  also without mods, so they are in the start without mods; a start would try to download them from the Workshop)
  and the script budget leaves them out.
- Script budget: on a server that started, a sum of own shares over a limit is explained as an overestimate (mods
  that share generic types count them each) instead of being reported as over the limit.

### Fixed
- Mod packages whose project file is not named `addon.gproj` (ACE's dev builds: `dev.gproj`,
  `BetterViewDistance.gproj`, ...) were not found: their names, versions and dependencies were missing in the report,
  in `initcost` and on the page, and such a measurement could not be submitted. Muninn now takes any `<name>.gproj`.

## [0.11.7] - 2026-12-07 (script budget explained)

### Changed
- Script budget: each limit says which error a server over it logs, and a link leads to the explanation in the
  admin guide. The crash in `#InitGlobals` belongs to functions/types, not to static initializers as the first
  version said.

### Fixed
- Script budget: the game's own addons (core, data) are no longer counted as mods without a measurement; their
  scripts are part of the room the game leaves.

## [0.11.6] - 2026-12-07 (script budget)

### Added
- Muninn page: tab **Script budget** for a session. It takes the modset from the log and what each mod takes from
  the community data (ravens-data) and shows both script limits as bars: the seven largest mods in colour, the
  other measured mods, and what is free; mods not measured yet are listed (idea: Ben).
- findings.json: `session.game_version`, the game's version from the log.

## [0.11.5] - 2026-12-07 (measuring workflow)

### Added
- Community data: the maintainer can withdraw a submission shown to be wrong (`muninn data withdraw`, comment
  `/withdraw <reason>` on its issue); it stays in the history and counts nothing, status *withdrawn*.
- `muninn data watch` plans the measuring workflow of ravens-data from a watchlist (Workshop authors, name parts,
  mods, mod lists): the mods whose current versions have no value yet, in groups for one runner each.
  `muninn data body` writes the issue text for a measurement.
- Submissions of the measuring workflow (`github-actions[bot]`) are marked `ci` in the index; the maintainer reviews
  each run before it is filed.

### Changed
- Repository: the folder `analyser/` is now `muninn/`, next to `Huginn/` (Go module `github.com/ravens-arma/ravens/muninn`).

## [0.11.4] - 2026-12-06 (confirm measurements)

### Added
- `muninn initcost -alone -skip-confirmed`: skips only the confirmed mods and measures those with a single
  measurement, to confirm them (idea: Ben). The ravens-data page shows the three ways to measure and when to use
  them.

### Changed
- `-skip-known` measures a mod again when its entry has no own share yet (submitted with Muninn 0.11.2 or older).

## [0.11.3] - 2026-12-06 (own share per mod)

### Added
- `muninn initcost -alone` measures each mod's **own share** besides the mod with what it needs: what it adds to the
  mods it needs (idea: Ben). The start with only those is usually another mod's start already; missing ones are
  added, each once. `initcost.json` carries it as `own`, the community data stores it, the ravens-data page shows
  both (own, with needs), and Muninn's page estimates the modset's room from the own shares.
- `muninn initcost -read <folder> -complete` starts only the runs an earlier measurement lacks.

## [0.11.2] - 2026-12-06 (AI context, skip known mods)

### Changed
- Community data: a mod's version is `mod_version` in `data/index.json` and `data/mods/<GUID>.json` (was `version`,
  easy to mix up with `game_version`). The existing data was converted; Muninn 0.11.1 and older file new
  measurements with the old name, so the filing workflow needs 0.11.2.

### Added
- `findings.json` starts with an `about` block: what the file is, how to read it (leads are not verdicts, `unknown` is
  not the game, lists are cut), the key terms, and a suggested task, so that any AI makes sense of it without other
  context (idea: Ben, after Gemini made less of it). New `docs/AI.md` explains every field and finding id; `about`
  links it and `ADMIN.md` for the same Muninn version.
- `muninn initcost -alone -skip-known` skips mods the community data already holds for the same game version, mod
  version and versions of the mods they need (idea: Ben). Muninn downloads the public index for that; it sends
  nothing.

### Fixed
- `muninn initcost`: a first start that downloads many mods no longer runs into the 10 minute timeout (each new
  download moves the deadline), and a start that times out is reported as such; `-alone` stops after it instead of
  measuring with incomplete packages.

## [0.11.1] - 2026-12-06 (server name, wrap lines)

### Added
- Huginn writes the server's name into the log once (`HGN 1 server name="..."`). Muninn shows it at the top of
  `report.txt`, next to the session on the web page and in the charts' heading; it never goes into `findings.json`,
  which is meant for sharing.
- The web page can wrap long report lines (Wrap lines, remembered in the browser).
- The Workshop texts and images mention the community data, with a new screenshot of Muninn's report.

## [0.11.0] - 2026-12-06 (community data)

### Changed
- Memory is labelled as what it is: the `Mem:` value of `-logStats` counts only what the engine tracks, several
  times less than the server process uses (187 MB against 1.3 GB on an idle vanilla server). The report and the
  chart say so; use it for the trend.

### Added
- `muninn initcost -alone` measures each mod with only the mods it needs against a start without mods: values that
  do not depend on the rest of the modset. At the end Muninn asks whether to share them with the community data
  (github.com/ravens-arma/ravens-data) and opens the filled-in issue form; Muninn itself sends nothing. `muninn data`
  checks and files such measurements (used by the community data's workflow).
- Muninn maps more log messages to mods: a line starting with a tag such as `[MCF]` goes to the mod whose script
  files carry it (`MCF_*.c`), and an error without a file of its own goes to the file the engine was loading at the
  time. The new **errors while loading files** list (and the `load_errors` finding) shows those files with the mods
  that ship them, e.g. an `Unknown class` in `AvailableActions.conf` that 13 mods ship. On the live log of
  6 December 2026 this mapped the loudest lines and showed two broken configs.
- `muninn initcost -limits` measures how much room a modset leaves under both script limits and each mod's share,
  with a probe addon (RavensProbe) that Muninn loads after the mods and grows until the server no longer starts.
  Vanilla 1.9 leaves 4557 probe types, the figure of the BI ticket ARGF-881.
- `muninn initcost` also writes `initcost.json` (game and engine version, totals, per mod its version, start-up
  costs and script limit shares; no paths or server names), and the web page shows it: pick or drop the file for
  the free room under both limits and a sortable table with bars per mod.
- Script limits: Muninn recognizes the two engine limits all scripts of a modset share. A crash in `#InitGlobals`
  after the scripts compiled (too many distinct called functions and generic types, BI tracker ARGF-881) gives the
  finding `script_limit_crash`; `Too many instructions per function` (too many static initializers) gives
  `init_budget_exceeded` with the number that did not fit. STARTUP names the limit instead of the last file the
  engine named, which is not the cause, and a crash at start-up now counts as "did not start". The admin guide
  explains both, with sources.
- Log messages around Huginn's hitches: for each hitch the report lists what was logged from 2 s before it until
  Huginn's line (errors and exceptions first, with their time from the hitch), `findings.json` has them as
  `log_around` (normalized and redacted), and the charts' event table names the first of them.
- `muninn compare` tells real changes from noise: each change against the first session gets a 95 % range from
  resampling the sessions in blocks of about five minutes, with the verdict real, within the noise or too few values.
- Trend: from three sessions on, `compare` shows each measure as a sparkline over the sessions, marks modset
  changes and lists the real changes between neighbouring sessions with the modset change before them.
- `findings.json` for `compare` (`"kind": "compare"`): figures per session, changes with ranges and verdicts,
  modset changes and the findings `regression`, `improvement`, `load_differs` and `too_short`. The program writes it
  with `report.txt` (`-o`, `-n`), the page saves it with **Save findings.json**.
- Client probe (opt-in): players can switch on **Share performance with the server** in a new **Huginn** tab of the
  game options (off by default; 13 languages). Their game then sends one summary per minute (frames, worst frame,
  long frames, slowest second, memory); the server checks it and logs a `client` line. Every join gets a `player`
  line with the platform. Admins can refuse client reports with `"clients": false` in `huginn.json`. The admin
  guide has a short text in English and German to post for players.
- Muninn's **CLIENTS** section: joins by platform and the reporting players under pseudonyms (player A, B, ...),
  grouped by platform (PC with Steam or without, Xbox, PlayStation) with PC and consoles side by side, their FPS
  and stutter minutes, split by whether the server ran smoothly at the time; findings `client_lag`,
  `server_lag_seen_by_clients`, `client_low_fps`, `consoles_struggle`, `pc_struggle`, `all_clients_struggle` and
  `client_reports_refused`, a `clients` block in `findings.json` (with `by_platform` and `by_group`),
  a **Client FPS** chart with client stutter as event kind (`muninn events -kind client`), and client rows in the
  `compare` trend (all clients, PC, consoles).

### Fixed
- When several mods ship the same file, Muninn now gives a message to the mod loaded last, as documented; it took
  the last by name before.

## [0.10.1] - 2026-12-06 (page layout)

### Changed
- The web page has a new layout: a top bar, the pickers as cards, a compact bar once logs are loaded and a toolbar
  that stays at the top; the `findings.json` lengths moved into a small menu. The page and `chart.html` use
  JetBrains Mono (SIL Open Font License 1.1) on every computer: the font is part of the page (in `chart.html`
  embedded), not loaded from a font service. Charts fit narrow windows, and the event table scrolls on its
  own instead of widening the page.
- Huginn only changes its version number.

## [0.10.0] - 2026-12-06 (charts)

### Added
- Charts: the web page has a **Charts** view next to the report, `muninn -chart` writes the same as one offline
  `chart.html`. FPS, frame time, players, AI, entities, Huginn's events and log messages per minute, one chart
  under the other on a common time axis, with values of all charts on hover, zoom by dragging, an event lane and an
  event table filtered by kind, mod and count per minute (spawn spam, message floods).
- `report.txt` ends with a TIMELINE section: one sparkline per measure over the session.
- `muninn events` lists the session's events with their times, filtered by kind, mod, count per minute and time of
  day.

### Changed
- Huginn only changes its version number.

## [0.9.0] - 2026-12-06 (other mods' measurements)

### Added
- Muninn reads the performance lines of other mods. With ServerPerformanceByCryneX loaded it shows that mod's FPS
  estimates as a timeline with the dynamic entities, the frame time per 1000 entities and the mod's FPS alerts; on a
  server without `-logStats` this is the only FPS timeline. Mods that report their own work as over budget (Kova x
  ATAK) and BetterViewDistance without a network limit get their own section. `findings.json` has them under
  `other_mods`, with the findings `fps_from_other_mod`, `other_mod_alerts`, `mod_over_budget` and
  `bvd_no_network_limit`.
- `muninn compare` shows the CryneX figures per session (FPS median, 10th percentile, at peak load, entities,
  alerts, over-budget reports) and compares sessions by them when they have no `-logStats` lines.

### Changed
- A missing `-logStats` is a warning instead of a problem when ServerPerformanceByCryneX supplies FPS values.

## [0.8.0] - 2026-12-06 (start-up costs)

### Added
- The report has a STARTUP section: how long the server needed until it listens, the script module (files,
  classes, static memory, compile time), the engine's start-up phases, the longest stretches without a log line, and
  why the server did not start if it failed. `findings.json` has it under `startup`, with the findings
  `startup_failed` and `slow_startup`.
- `muninn compare` shows the start-up of each session and the change against the first, so adding or removing a mod
  shows its start-up cost.
- `muninn initcost -config <server config.json>` measures the start-up cost of each mod on a local dedicated
  server: it starts the server once per mod with a copy of your config, without that mod, and lists the extra
  compile time, script files, classes, static memory and world load of each. It also tells when the modset does
  not start at all, with the script error.
  - Mod lists (mods that only pull in others, like a modpack) are measured as their mods, one by one, plus their
    own content.
  - The noise comes from the mods without scripts; compile time and world load are corrected for the drift between
    the starts.
  - If the scenario comes from a mod, that mod and the mods it needs are measured on vanilla Game Master Everon.
  - The mods the server downloaded during the measurement are removed at the end (`-keep-mods` keeps them); with
    `-cache` only the new ones. See the admin guide before pointing `-cache` at an existing folder.
  - Tested with the Linux dedicated server; the Windows build is untested.

## [0.7.0] - 2026-12-06 (messages per mod, mod packages, huginn.json)

### Added
- Muninn counts the log's warnings, errors and script exceptions, at start-up (until the world is loaded) and while
  running, groups repeated messages, and names the loudest ones with their rate per minute (new section MESSAGES).
  New findings: `script_exceptions`, `log_flood`, `startup_errors`, `mods_unknown`; `-messages` (and a field on the
  page) sets how many message groups `findings.json` lists.
- `-addons <folder>` (on the page: "Optional: choose a mod folder") reads the modset's packages from the server's
  addons folder or the game's Workshop download folder: the report lists each mod with version, script files and
  the mods that require it, and maps messages to the mod they come from (by script path, exception stack, `$Mod:`
  path or resource file). Only headers and file lists are read, a few KB even of multi-GB packages.
- Huginn's settings file `huginn.json` in the server profile's `profile` folder, written at the first start with
  everything on: switch off hitch lines, the entity count (or set its interval), event counting or the mods
  involved in hitches. Huginn logs the settings in effect, Muninn shows them.

### Changed
- `findings.json` redacts player names, IDs and home folders in message texts.

## [0.6.1] - 2026-12-06 (web page loads new releases at once)

### Fixed
- The web page could keep showing the previous version for a while after a release (browsers kept the old files,
  GitHub Pages lets them cache for 10 minutes). Its files are now loaded with the release's commit in the address,
  so a new release shows up at the next visit. Muninn's output is unchanged; Huginn only changes its version number.

## [0.6.0] - 2026-12-06 (report.txt and findings.json)

### Added
- Muninn writes `report.txt` (the printed report) and `findings.json` into the current folder, or into the folder
  given with `-o`; `-n` writes no files. On the web page, "Save findings.json" saves it for a single session.
  `-intervals` and `-hitches` (on the page: two fields next to the button) set how many worst intervals and
  hitches it lists, 10 by default.
- `findings.json` is a compact summary for AI assistants: time range, start parameters, modset, frame time figures
  with the worst intervals and their line numbers, Huginn's hitches with events and mods, entities per addon, and
  findings with id, severity, text and evidence. Made to be shared: no player names, no raw log, paths cut to the
  last folder, passwords and addresses removed.
- New findings besides the start parameter hints: a high hitch share, a clear entity load, hitches that come with
  spawns, and mods whose entities keep growing.

### Changed
- The report hides server addresses (`-publicAddress`, `-bindIP` and the like) the way it hides passwords.

## [0.5.0] - 2026-12-06 (events around hitches)

### Added
- Huginn counts what happens around a hitch: joins, leaves, player spawns, character spawns (AI included),
  deaths and registered editable entities (Game Master placements, AI groups, compositions). The hitch line says
  what happened in the hitch frames themselves (`evh=`) and in the 10 s before (`ev10=`), the minute line counts
  them per minute (`ev=`).
- Huginn names the mods involved in a hitch (`evmods=`): the mods that define or modify the prefabs of the entities
  spawned, killed or registered in the hitch frames. Looked up only when there is a hitch; outside hitches the
  counting costs one addition per event. A mod that spawns unchanged vanilla prefabs from its scripts stays
  invisible, the engine does not say cheaply who asked for a spawn.
- Muninn shows these events below each hitch, lists the mods most often involved, warns when most hitches come
  with spawns, and sums the events of the session.

## [0.4.0] - 2026-12-06 (entities per mod)

### Added
- Huginn counts the dynamic entities in the world per addon (`HGN 1 ents ...`) every 5 minutes and right after a
  hitch. An entity counts for the addon that defines its prefab; entities a mod spawns from vanilla prefabs count
  as vanilla, so the numbers are a hint, not proof. The count is spread over about 17 s (one map tile per frame);
  on Kunar with 23,500 entities its most expensive frame took 1 ms.
- Huginn writes the loaded addons at start (`HGN 1 addon guid=... id=...`).
- Muninn shows the entities per addon in the HUGINN section (first against last count, growth per hour), the
  entities next to each hitch, and the largest addons per session in `muninn compare`. Without the engine's addon
  lines (for example with `-logLevel warning`) it takes the addon list from Huginn.

### Fixed
- Muninn counted every addon in the server's `-addonsDir` as loaded: the engine lists them all under
  `Available addons:` and only then the modset under `Loaded addons:`. Muninn now takes the second list, so the
  number of addons and the modset diff in `muninn compare` are right on servers with other downloads in the addons
  folder (test server: 243 available, 11 loaded).

### Changed
- Muninn's hitch list says "AI soldiers": Huginn's `ai=` counts active AI soldiers, the same as `AIChar` in the
  `-logStats` lines (checked with a spawned squad on the test server). The admin guide explains the difference to
  `AI`, which also counts AI groups and vehicle agents.

## [0.3.0] - 2026-12-05 (Muninn in the browser)

### Added
- Muninn as a web page: https://ravens-arma.github.io/ravens/. Pick a `console.log`, several of them or a logs folder (or
  drop them on the page); the report is the same as the program's, character for character. The logs are read
  inside the browser and never uploaded: the page's content security policy allows requests to its own site only.
  The page shows the version, the commit and the SHA-256 of the WebAssembly file it runs.
- Muninn downloads for Windows, Linux and macOS (amd64, arm64) with SHA256 checksums on the GitHub releases page,
  from 0.2.0 on; from 0.3.0 on GitHub builds them, the web page and the release from the tag.
- Every push is checked on GitHub: format, vet, tests natively and as WebAssembly, and a check that the web build
  prints exactly what the program prints.

### Changed
- Huginn has no changes of its own; its version follows the shared Ravens number.

## [0.2.0] - 2026-12-05 (hitch detection)

### Added
- Huginn detects hitches: a frame of 100 ms or more that is at least three times the normal frame time, from 30 s
  after the start. One line per hitch event with the worst frame, the number of hitch frames within 5 s, the normal
  frame time, players and active AI, and the worst frame and frame count of each second from 30 s before to 5 s
  after. At most one line every 10 s and 60 per hour; the minute line counts all events (`hitches=`) and the
  suppressed lines (`hsup=`).
- Muninn lists the hitch events in its HUGINN section, worst first, with the time of the first hitch frame, players,
  AI and the worst frame in the 30 s before.
- `muninn version` prints the Ravens version.
- Admin guide (`docs/ADMIN.md`), README, MIT license.
- Test server: `DEFINES` in `tools/run-server.sh` passes script defines (`-scrDefine`); `HGN_TEST` compiles test stalls
  that hold frames on purpose. Never use it on a live server.

### Changed
- The design document is now `docs/DESIGN.md` (was `docs/CONCEPT.md`) and records versioning.
- Huginn's minute line names its own time `self` for all its lines, hitch lines included.

## [0.1.0] - 2026-12-05 (first analyser and frame sampler)

### Added
- Muninn reads a session's `console.log`: both timestamp formats, the log header, the command line (passwords
  hidden), the loaded addons and the engine's `-logStats` lines.
- Report: max frame time per interval (median, p95, p99, worst), share of intervals with a frame of 100 ms or more,
  FPS next to the `-maxFPS` cap, peak load, dynamic entities and the frame time per 1000 entities, memory trend, and
  the worst intervals ranked by max frame time.
- Checks of the start parameters against the log content: missing or coarse `-logStats`, `-logStats 0`, bare
  `-logStats` (every second), `-logLevel warning` and above, missing dates in the timestamps.
- `muninn compare` for two or more sessions (or a logs folder for all its sessions): frame time, hitches and load
  per session, changes against the first, addon differences, warnings for unequal load or few samples.
- Huginn 0.1.0, a server system that measures every frame from the wall clock and writes a start line, one summary
  line per minute (frames, worst frame, frames of 50 and 100 ms or more, own time) and a stop line. Muninn reads them
  in its HUGINN section.
