# Ravens: admin guide

Ravens helps you find what costs your Arma Reforger server its performance. **Huginn** is a server mod that measures
every frame and writes compact lines into `console.log`. **Muninn** is a program you run on your own computer on the
downloaded logs. Muninn also works without Huginn, on the engine's own log lines; Huginn adds the exact second of each
hitch and what was going on around it.

Ravens is in development (0.x): Huginn is not on the Workshop yet. Muninn is a single file per system on the
[releases page](https://github.com/ravens-arma/ravens/releases) (Windows: `muninn-<version>-windows-amd64.exe`), no
installation needed; check it against `SHA256SUMS`, or its GitHub-signed build provenance with
`gh attestation verify <file> --repo ravens-arma/ravens`. The files are not code-signed, so Windows SmartScreen and macOS
Gatekeeper may warn on first start. To build it yourself, see the [README](../README.md). The easiest way needs no
download at all: **https://ravens-arma.github.io/ravens/** runs Muninn in the browser (see below).

To run the page on your own server, with a copy of the community data that also works when GitHub is down, use
the Docker image `muninn-web`: [docker/muninn-web/README.md](../docker/muninn-web/README.md).

Huginn and Muninn have their own versions: update Muninn whenever you like, it reads the lines of every Huginn
(format `HGN 1`). Huginn gets a new version only when the mod changes; its changelog section says what changed.

## 1. Server start parameters

Muninn reads the server's start parameters from the log and checks them against what the log actually contains.
Recommended:

| Parameter | Why |
| --- | --- |
| `-logStats 10000` | One engine stats line every 10 s: FPS, frame time (avg, min, max), memory, players, AI, vehicles, dynamic entities. Each line carries the worst frame of its interval, so 10 s locates a drop six times better than 60 s. About 3 MB of log per day. |
| `-logTime datetime` | Every log line starts with date and time. Without it lines carry only the time of day, and sessions past midnight become guesswork. |
| `-maxFPS 60` (up to 120) | Bohemia's recommended cap for dedicated servers (60 to 120). Without a cap the server takes all the CPU it gets; above 120 the extra FPS are spare capacity, not smoother play (see "Server FPS and frame time" below). Muninn reports a missing cap (`max_fps_missing`) and one above 120 (`max_fps_above_recommended`). |
| no `-logLevel` | With `-logLevel warning` (or error, fatal) the engine drops every normal line: the command line, the addon list, the stats lines and Huginn's lines. |

Pitfalls:

- `-logStats` without a value logs every second; `-logStats 0` switches the lines off.
- Some host panels only allow 120 to 600 s for `-logStats`. Muninn still works, but locates drops only to that grid;
  Huginn's lines fill the gap.
- The command line in the log can contain passwords (`-adminPassword`, `-rconPassword`). Muninn hides them in its
  output. Do not share raw logs publicly.

## 2. Huginn on the server

Add Huginn to the server's mod list like any other mod. It measures on the server and needs no configuration.
Clients load it too; their game measures only for players who switch it on themselves (see "Client probe" below). Check after the start that `console.log` contains:

```
SCRIPT       : HGN 1 start version=1.9.0
SCRIPT       : HGN 1 config file=created hitches=1 census=1 censusMinutes=5 events=1 eventMods=1 clients=1 net=1
```

### huginn.json

At the first start Huginn writes its settings file `huginn.json` into the `profile` folder inside the server's
profile folder (`<-profile>/profile/huginn.json`, where other mods keep their settings too), with everything on:

```json
{
    "_help": "https://github.com/ravens-arma/ravens/blob/main/docs/ADMIN.md#huginnjson",
    "serverName": "",
    "hitches": true,
    "census": true,
    "censusMinutes": 5,
    "events": true,
    "eventMods": true,
    "clients": true,
    "net": true
}
```

| Key | Default | What it does when off |
| --- | --- | --- |
| `serverName` | `""` | your server's name for the `server` line, which Muninn shows in the report and on the page. Enter it yourself: the dedicated server cannot read its own name from the game. Empty: no name |
| `hitches` | `true` | no hitch lines (the minute lines still count hitch frames) |
| `census` | `true` | no entity count per addon (`ents` lines) |
| `censusMinutes` | `5` | minutes between two entity counts; `0` counts only after a hitch |
| `events` | `true` | no event counting (joins, spawns, deaths, ...) and no `ev`, `evh`, `ev10`, `evmods` fields |
| `eventMods` | `true` | events are counted, but the mods involved in a hitch (`evmods`) are not looked up |
| `clients` | `true` | the server ignores the players' client reports (no `client` lines); `player` lines stay |
| `net` | `true` | no `net` and `netwide` lines (each player's connection as the server sees it) |

Switch something off when you suspect it costs too much or causes trouble; Muninn's report shows which switches were
off, so a missing section is not mistaken for "nothing found". The basic measurement (minute lines) always runs; to
stop Huginn completely, remove it from the mod list. Changes take effect at the next server start.

Huginn never overwrites your file. When a newer version brings a new key, it adds that key with its default and
keeps your values (`file=completed` in the config line). When the file cannot be read (a typo in the JSON), Huginn
warns in the log, runs with the defaults and leaves the file as it is: fix it, or delete it to get a fresh one. When
the profile folder is read-only, Huginn warns and runs with the defaults.

Lines Huginn writes (format version `1`, read by Muninn):

| Line | When | Content |
| --- | --- | --- |
| `HGN 1 start version=...` | server start | Huginn's version |
| `HGN 1 config file=... hitches=1 ...` | server start | the settings in effect and what happened to `huginn.json` (`created`, `read`, `completed`, `broken`, `unwritable`) |
| `HGN 1 addon guid=... id=... vanilla=0` | server start, one per loaded addon | GUID, addon ID (the name the game uses), whether it is part of the game |
| `HGN 1 server name="..."` | server start | the name from `serverName` in `huginn.json`; Muninn shows it in `report.txt` and on the page, never in `findings.json` (which is meant for sharing). Without `serverName` there is no line: the game gives the name only to clients, not to the dedicated server (checked on a live server, 8 December 2026) |
| `HGN 1 ents why=timer total=... vanilla=... noprefab=... mods=ModA:120,... s=17 maxms=1` | every 5 minutes and after a hitch | dynamic entities per addon, see below |
| `HGN 1 min s=60 frames=3598 worst=124 n50=2 n100=1 hitches=1 self=0 ev=spawn:12,death:3` | every minute | frames, worst frame in ms, frames of 50 and 100 ms or more, hitch events, Huginn's own time in ms, events of the minute (see below); `hsup=` when hitch lines were suppressed |
| `HGN 1 hitch delay=5003 ms=312 n=2 base=16.8 players=4 ai=120 worst=... frames=... evh=spawn:6 ev10=join:1 evmods=DCOAI:1` | after a hitch | see below |
| `HGN 1 player id=3 plat=STEAM` | every join | the session's player number (not an identity) and the platform: `STEAM`, `XBOX`, `PSN`, `NONE` |
| `HGN 1 client id=3 plat=STEAM s=60 frames=3540 worst=48 n50=0 n100=0 low=52 mem=6120 rtt=24 rttmax=61 uloss=0.3 ulossmax=4` | every minute per player who switched the client probe on | the player's own game: frames, worst frame in ms, frames of 50 and 100 ms or more, fewest frames in one second, memory in MB (when the game reports it), and its own connection: round trip mean and worst in ms, and the share in % of its packets to the server that were lost or late (`uloss`, the way up, which the server cannot see); `drop=` counts refused reports |
| `HGN 1 net id=3 s=60 rtt=21 rttmax=53 loss=0.4 lossmax=18 lossy=3 spikes=1` | every minute per connected player | each player's connection as the server sees it, read every second: round trip mean and worst in ms, the share in % of the server's packets to that player that were lost or late (mean and worst), seconds with 5 % or more (`lossy`) and seconds with a round trip spike (twice the player's own normal value and 100 ms more); nothing is sent by the player for this. `wsup=` counts `netwide` seconds not logged |
| `HGN 1 netwide players=8 spiking=6 lossy=2 rttmax=420 lossmax=12` | a second in which at least half of 3 or more players spiked or lost 5 % or more at once (at most one line per 10 s, 30 an hour) | a cause the players share: the host's network or the route to it. A server frame hitch alone does not raise the round trip (calibrated, see DESIGN.md "Network calibration"), so one next to a hitch points at an overloaded host |
| `HGN 1 stop s=... frames=... worst=...` | clean shutdown | session totals |

**Hitch:** a frame of 100 ms or more that is also at least three times the server's normal frame time. Huginn
waits 5 s after the first hitch frame, collects further hitch frames into the same event (`n`), then writes one line
with the worst frame (`ms`), the normal frame time before it (`base`), players and active AI soldiers (`ai`, the
same count as `AIChar` in the `-logStats` lines; their `AI` also counts AI groups and vehicle agents) at the moment of the
hitch, and the worst frame and frame count of each second around it (30 s before, 5 s after). The first 30 s after
the start are skipped, because loading the world always stalls. At most one hitch line every 10 s and 60 per hour;
further events are only counted in the minute line, so the totals stay complete.

**Events:** Huginn counts `join` and `left` (players connecting and leaving), `pspawn` (player spawns), `spawn`
(characters spawning, AI included), `death` (characters or vehicles destroyed) and `edit` (editable entities
appearing: Game Master placements, AI groups, compositions), from 30 s after the start on (loading the world
registers hundreds of editable entities). A hitch line has them for the hitch frames
themselves (`evh`) and for the 10 s before (`ev10`); `-` means none. `evmods` names the mods involved: the mods
that define or modify the prefabs of the entities spawned, killed or registered in the hitch frames (`vanilla`
when none, `more` when there were more than 32). It is a hint: a mod that spawns the game's own prefabs from its
scripts, unchanged, does not show up.

**Entities per addon:** Huginn counts the dynamic entities in the world (characters, vehicles, items, props that
can move or break) and credits each one to the addon that defines its prefab: `vanilla` for the game's own,
`mods=` for the 10 largest mods (`more` and `moresum` for the rest), `noprefab` for entities placed in the world
without a prefab (they stay the same all session), `unknown` when the addon could not be found. Entities a mod
spawns from the game's own prefabs (AI soldiers of a mission mod, for example) count as vanilla, so a growing
`vanilla` number can still come from a mod. `total` is not the `Dynam` number of the `-logStats` lines, which counts
something else. One count takes about 17 s, one map tile per frame (`s`), and `maxms` is its most expensive frame.

Cost: a few additions and comparisons per frame and one map tile per frame for the entity count (1 ms at most on
Kunar with 23,500 entities), no files besides `huginn.json`, about 1600 short lines per day plus the hitch lines.
Huginn only observes; it never changes, stops or slows other mods.

### Client probe (players opt in)

"The players stutter, but is it the server?" Huginn can ask the players' games. In the game options, tab **Huginn**,
each player can switch on **Share performance with the server** (off by default, saved with the game's settings).
Their game then measures its own frames the same way the server does and sends one short summary per minute: frames,
worst frame, frames of 50 and 100 ms or more, the slowest second, where the game reports it its memory, and its ping
and packet loss (the loss on its way to the server, which the server cannot see itself). No name, no other data. The server checks each report (at most one per 50 s and player, plausible values only) and writes it
as a `client` line; the platform comes from the server, not from the client. Switching it on or off takes effect
with the next minute. The choice lasts: Huginn also keeps it in `huginn_client.json` in the player's profile folder,
because the game drops the setting of a mod whenever it shows the main menu without mods (the Huginn tab is only
there on a server with Huginn). After joining, the game waits 30 seconds before it measures, so the first report comes about
a minute and a half after the join.

Ask your players to switch it on before an evening you want to analyse; a few players are enough. Muninn's
**CLIENTS** section shows them only as pseudonyms (player A, B, ... in the order of their first report) and compares
each of their minutes with the server's: a client that stutters while the server runs smoothly has its cause on the
client side (hardware, graphics settings, client-side scripts of mods). The section is split by platform (PC with
Steam or without, Xbox, PlayStation) and puts PC and consoles side by side: when players complain, the consoles'
weaker hardware is often the cause, and the comparison shows whether PC players are hit too. A minute counts as bad
when the client stuttered while the server ran smoothly or ran below 30 FPS. To turn client reports off for your server,
set `"clients": false` in `huginn.json`.

For your players: [PLAYER.md](PLAYER.md) ([German](PLAYER.de.md)) explains why you ask, what is sent, what it costs
their game and connection, how anonymous it is, and every line in the log. Link it with the text below.

A text you can post for your players (English and German):

> **Help us find the lag:** In the game options, tab **Huginn**, switch on **Share performance with the server**.
> Your game then sends its frame rate, frame times, ping and packet loss to our server once a minute, so we can tell
> server lag from lag on your side or on your connection. No name and no other data are sent, and you can switch it
> off at any time.

> **Hilf uns, die Ruckler zu finden:** In den Spieloptionen, Reiter **Huginn**, **Leistungsdaten an den Server
> senden** einschalten. Dein Spiel schickt dann einmal pro Minute Bildrate, Frame-Zeiten, Ping und Paketverlust an
> unseren Server, damit wir Server-Lag von Lag auf deiner Seite oder deiner Verbindung unterscheiden können. Kein
> Name, keine anderen Daten, jederzeit abschaltbar.

**Never start a live server with `-scrDefine HGN_TEST`.** That switch compiles Huginn's test stalls, which hold
frames on purpose for testing; the log then warns `HGN test stalls are on`.

## 3. Running Muninn

Download the session's log folder from the server (`<profile>/logs/logs_<date>_<time>/`, it holds `console.log`).

**In the browser:** open https://ravens-arma.github.io/ravens/ and choose the `console.log`, several of them, or a logs
folder (or drop them on the page). One session gives its report, several give the comparison plus each session's
report; copy the text or save it as `report.txt`. For a single session, **Save findings.json** saves the summary
for AI tools (see below). **Optional: choose a mod folder** takes the folder with the mod packages (see `-addons`
below); the page reads only their headers and file lists, even of multi-GB packages. The logs are read inside your browser and never uploaded: the
page's content security policy only allows requests to the page's own site, which you can check in the browser's
developer tools (network tab). For a single session, **Charts** next to **Report** shows the session on one time
axis (see "Charts" below). The footer shows the version, the commit and the SHA-256 of the WebAssembly file;
it matches `muninn-<version>.wasm` in `SHA256SUMS` of the release. Every file of the page and of the release has a
build provenance signed by GitHub (which workflow built it from which commit): save a file of the page, such as
`muninn.wasm`, and run `gh attestation verify muninn.wasm --repo ravens-arma/ravens`. Without any tools: load the page,
go offline and drop a log; the report still appears, only the Script budget tab needs the internet. The page's
**Don't trust us: check it yourself** box at the top says the same, with the commands for Windows, macOS and
Linux, and a check without any tools: search the newest attestation on GitHub for the SHA-256 the page shows there.

**As a program** (same report, character for character):

```
muninn [-o <folder>] [-n] [-chart] [-addons <folder>]... [-intervals N] [-hitches N] [-messages N] <session folder or console.log>
muninn compare [-o <folder>] [-n] <session> <session> [<session> ...]
muninn events [-kind <kinds>] [-mod <name>] [-min N] [-from HH:MM] [-to HH:MM] [-addons <folder>] <session>
muninn initcost -config <server config.json> [options]     (see below)
muninn version
```

A single session is printed and written to `report.txt` (the same text) and `findings.json` in the current folder;
`-o <folder>` writes them elsewhere, `-n` writes no files. Existing files are overwritten. `-intervals` and
`-hitches` set how many worst intervals and hitches `findings.json` lists, `-messages` how many message groups
(default 10 each, 0 to 100); the printed report does not change. On the web page the three fields next to "Save
findings.json" do the same.

`findings.json` is made for an AI: hand it to one with a question such as "which mod is the problem, and what should
I test next?". It starts with an `about` block that tells the AI what the file is and how to read it, so it needs no
other context; agents that can open links also get [AI.md](AI.md), which explains every field and finding id.

`-addons <folder>` (repeatable) points Muninn to the mod packages: the server's `addons` folder, or on your own
computer the game's Workshop download folder (Windows: `Documents\My Games\ArmaReforger\addons`), or a single mod
folder. Muninn reads the packages of the session's modset there (other mods in the folder are skipped): name,
version, dependencies and the list of files. With them the report shows the modset with versions and "required by",
and maps log messages to the mod they come from. Without `-addons` the messages are still counted, as `unknown`. `compare` takes the
first session as the baseline. A folder without a `console.log` (such as `<profile>/logs`)
stands for all sessions in it, in time order, so `muninn compare logs` gives a long-term view.

### Charts and events

The charts put everything the log has with a time on one time axis, one chart under the other: server FPS (from
`-logStats`, else Huginn's or ServerPerformanceByCryneX's), frame time, players, AI and vehicles, dynamic entities,
Huginn's events per minute (spawns, deaths, joins, Game Master edits), log messages per minute (errors, warnings,
script exceptions) and memory. Each chart has its own scale, so a rise in entities and a fall in FPS line up in time.
Hover over any chart for the values of all charts at that moment; drag across a chart to zoom in, **Show all** to
go back. A burst far above the rest (a flood of messages at shutdown, say) is cut at the top of its chart and
marked ▲, so the rest stays readable; hovering shows the real value.

Above the charts a lane shows the events: Huginn's hitches, CryneX alerts, mods over their own budget, script
exceptions, and on request errors, warnings, spawns, deaths and the other counts per minute. The filters choose the
kinds, one mod (with `-addons` or the page's mod folder; else messages are `unknown`), and "at least N per minute"
for the counts, which finds spawn spam or message floods. The chosen events are drawn as thin lines through the
charts too, and listed with time, mod, count and text in the table below (300 rows at most: narrow the filters or
zoom in for the rest).

On the page: **Charts** next to **Report**. As a program: `muninn -chart <session>` writes `chart.html` next to
`report.txt` (with `-n` only `chart.html`). It is one file with the same charts and filters, loads nothing from
the internet and opens in any browser, offline too. Like `report.txt` it shows the messages as they are, player
names included: look at it before you share it.

In the terminal, `report.txt` ends with a TIMELINE section: one line per measure over the whole session, each
character the lowest FPS or the highest value of the rest in its stretch of time (`▁▂▃▄▅▆▇█`, scale from 0 to the
highest value; `↑` marks a burst above the scale). `muninn events` lists the events with their times, with the same
filters as the page:

```
muninn events logs_2026-12-05_14-44-00                              hitches, alerts, over budget, exceptions
muninn events -kind spawn -min 50 <session>                         minutes with 50 spawns or more
muninn events -kind error,warning -mod "Kova x ATAK" -addons <folder> <session>
muninn events -kind all -from 19:00 -to 21:30 <session>             everything in that time (server clock)
```

Kinds: `hitch`, `alert`, `budget`, `exception`, `error`, `warning`, `spawn`, `death`, `edit`, `pspawn`, `join`,
`left`, or `all`. Muninn needs nothing else installed for any of this: no Python, no plotting tools, no browser
extension; `chart.html` needs only a browser.

### Start-up cost per mod: muninn initcost

`muninn initcost` measures what each mod of your modset costs when the server starts. It needs the dedicated
server installed on the computer you run it on (Steam, "Arma Reforger Server" under Tools; free) and an internet
connection, and it starts that server many times. Give it your server config:

```
muninn initcost -config config.json [-cache <folder>] [-keep-mods] [-o <folder>] [-scenario <resource>] [-runs N] [-port N] [-server <server folder>]
```

It starts the server with your full modset twice (the spread of the times is the noise), once without mods, and
once per mod without that mod (and without the mods that need it, which cannot load without it). Each start stops
as soon as the server is ready; a few seconds each, the first one longer because the server downloads the mods.
Each start uses a copy of your config with other mods, hidden from the server browser, on port 2301 (`-port`),
and without rcon, a2s, passwords and admins, so it does not disturb a live server on the same machine and keeps no
passwords in its folders.

The server downloads the mods itself, into `<out>/download`. **At the end initcost removes what it downloaded**, which
can be many GB. To keep them, for example to measure again soon, add `-keep-mods`. With `-cache <folder>` the
server uses that folder instead and only downloads what is missing there; at the end initcost removes only the mods
that were downloaded during this measurement, the ones that were already in the folder stay. The mods'
dependencies are saved in `<out>/packages.json`, so `-read` works after the mods are gone.

**Never point `-cache` at a folder that something else uses:** not at your live server's addons folder, and not at
the game's Workshop folder (Windows: `Documents\My Games\ArmaReforger\addons`). The test server updates the mods in
it to the versions your config asks for, which can leave the live server or your game with versions it did not
expect, and a dependency that was missing there is downloaded and removed again at the end. To save the download
when the mods are already on your computer, copy that folder and give the copy:

```
# Linux (on Btrfs or XFS the copy takes almost no extra space)
mkdir -p ~/initcost-cache
cp -a --reflink=auto "<Workshop folder>" ~/initcost-cache/addons
muninn initcost -config config.json -cache ~/initcost-cache

# Windows
robocopy "%USERPROFILE%\Documents\My Games\ArmaReforger\addons" C:\initcost-cache\addons /E
muninn initcost -config config.json -cache C:\initcost-cache
```

The copy must be named `addons` inside the folder you give, because that is where the server looks for downloaded
mods. Delete the copy yourself when you no longer need it; initcost only removes what it downloaded.

Instead of a config, `-mods <GUID>,<GUID>,...` takes a list (scenario: Conflict Arland). The result
is printed and written to `initcost.txt` and `initcost.json`; `-read <folder>` prints an earlier measurement again
(and writes both files anew). With `-whole` only the start without mods and the full modset run, for the room
the modset leaves (see "The script budget on Muninn's page"). `initcost.json` holds the game and engine version, the totals and, per mod, its
version and what leaving it out saves; no paths, server names or config. Open it on the
[web page](https://ravens-arma.github.io/ravens/) (the same file button as for logs, or drop it on the page) for a table
with bars, sortable by each column.

What it tells you: per mod the extra compile time, script files, classes and static memory, and the extra time to
load the world. Files, classes and memory are exact on any computer; the times depend on the CPU, so compare them
with the noise line. The noise comes from the mods without scripts: their compile and world load differences are
chance, so anything in that range means nothing. The drift line says how much faster or slower the starts without
one mod compiled and loaded the world than the full starts on the whole (disk cache, CPU clock); it is subtracted
from every row. A mod list (a mod that only pulls in other mods, like a modpack) is measured as its mods, one by one;
the `mod lists` line is what the list adds itself (its own overrides).

If your scenario comes from a mod, the server cannot load it without that mod. initcost then measures that mod and
the mods it needs on vanilla Game Master Everon, against the full modset started on Game Master Everon as well. Their
script costs (compile, files, classes, memory) compare with all the others; their world load only among them, marked
`[GM Everon]`, since it is another map. Their noise is taken from the other mods, since it depends on the computer. The start without mods runs on Game Master Everon too. What it does not tell you: what a mod costs while players are on the
server. That is what the session logs, Huginn and `muninn compare` are for.

If the full modset does not start (a mod does not compile with the current versions of the others, for example),
initcost says so with the script error and stops. That alone is worth knowing before a restart of the live server.

#### Each mod alone, and the community data

With `-alone` initcost measures each mod differently: started with only the mods it needs, against a start without
mods (instead of left out of your full modset). Its values then do not depend on the rest of your modset, so they
compare with anyone else's measurement of the same mod and game version. Next to other mods a mod can cost less
than alone (shared code, mods that replace the same vanilla scripts); for your own modset the measurement without
`-alone` is the right one. With `-alone` the full modset is started once (it downloads the mods), and the
measurement goes on even if the full modset does not start: each mod alone may.

Each mod gets two values. **With needs** is the mod with everything it needs against no mods: what it costs on a
server of its own. **Own** is what it adds to the mods it needs: the start with them against the start with only
them (idea: Ben). For a mod that needs nothing both are the same. ACE Medical's own share leaves ACE Core out,
which has its own row; a mod that ships its content as separate packs (RHS and its content packs) shows little of
its own, and its *with needs* value is what installing it costs. To estimate a modset, add up the own shares: *with
needs* would count a shared core once for every mod that needs it. The sum is a little high, because mods that use
the same generic types pay for them once; the measurement without `-alone` gives the exact room. The start with only
a mod's needs is usually another mod's start already (ACE Medical needs ACE Core, which is measured anyway); the
sets that are not get a start of their own (`needs-<id>` in the run folder), each once.

`-read <folder> -complete` evaluates an earlier measurement and starts only the runs it lacks, for example the
starts for the own shares in a measurement made with Muninn 0.11.2 or older.

```
muninn initcost -config config.json -alone -limits
```

At the end Muninn asks whether to share the measurement with the community data
([ravens-arma/ravens-data](https://github.com/ravens-arma/ravens-data), table at https://ravens-arma.github.io/ravens-data/). If you
answer yes, it opens the repo's issue form in your browser, filled in with a readable summary and the measurement; you
check it and submit it under your GitHub account. Muninn itself sends nothing. `-submit` opens the form without
asking, `-no-submit` does not ask; `-read <folder> -submit` submits an earlier measurement (the folder alone is
enough, its starts tell the mods and the kind of measurement). `-only <GUID>,<GUID>` submits only these of the
measured mods, for example not your own unpublished ones. `-skip-known` skips
the mods the community data already holds for the same game version, mod version and versions of the mods they
need (Muninn downloads the public index for that, nothing is sent). `-skip-confirmed` skips only the confirmed
ones and measures the mods with a single measurement so far, to confirm them (a confirmation counts when someone
else made the first measurement). Both measure again the mods whose measurements differ and those submitted
without an own share (Muninn 0.11.2 and older). Without either option every mod is measured. A measurement holds
only mod GUIDs, names and versions, the game version, the server's OS, Muninn's version and the numbers. Only
measurements with `-alone -limits` are taken.

A GitHub Action checks the submission and files it. Since the measurement is exact, every key (game version, the
mod's version, the versions of the mods it needs) has one right value: values are never changed, only added; one
measurement is *submitted*, two by different people with the same values *confirmed*, and disagreeing ones are
marked *differs* and shown separately, never averaged.

#### A mod in the making: -local

For mod authors: `muninn initcost -local <project folder>` estimates what your mod will cost before you upload it,
from the unpacked Workbench project (the folder with `addon.gproj`). The server downloads the Workshop mods the
project names as dependencies, then starts without mods, with only those, and with your mod as well, and measures
script files, classes, static memory and the share of both script limits, as `-alone` does for a Workshop mod:
the value with what it needs and its own share.

```
muninn initcost -local ~/mods/MyMod
```

It only prints the result: nothing is saved, nothing is submitted, and the values are no community data. They are an
estimate of the package you will upload, and should equal a measurement of it: on 7 December 2026 an unpacked
Workshop package (Game Master Enhanced 1.3.9) gave the same files, classes and limit shares as its measurement in the
community data, the static memory 1 K apart. They can differ when the project's `resourceDatabase.rdb` does not list
a new script folder yet (the server only compiles the folders it lists; opening the project in Workbench updates it)
or when the upload leaves files out. Takes about two minutes, plus downloads.

### Script limits: "Too many instructions per function" and crashes in #InitGlobals

All scripts of a modset, vanilla and every mod, share two engine limits. Bohemia publishes no figure for either,
and no script can read them, so Huginn cannot report them; Muninn recognizes both in a log of a failed start.

1. **Functions and generic types.** The scripts compile, then the server crashes a few seconds later:
   `Virtual Machine Exception`, `Reason: NULL pointer to instance` (or an access violation),
   `Function: '#InitGlobals'`, then `Application crashed!`. The count that runs out is the distinct script functions
   that are called somewhere plus every new generic type such as `array<ref SomeClass>`. Muninn: finding
   `script_limit_crash`.
2. **Static initializers.** The scripts do not compile: the log fills with `Too many instructions per function`,
   then `Can't compile "Game" script module!`. The values set when the scripts load (static arrays and objects,
   default values of parameters) share one init function with an instruction limit. Muninn: finding
   `init_budget_exceeded`, with the number of initializers that did not fit.

In both cases the file the errors or the stack trace name is not the cause: it is only what came last, often a
vanilla file. A server that worked can stop starting after a mod update that adds a few functions.

**How much room is left: `muninn initcost -limits`.** With `-limits`, initcost also measures both limits: for the
full modset, without mods, and without each mod. It loads a small probe addon (RavensProbe, shipped inside Muninn,
never published) after the mods with a generated script of n probe declarations and searches the largest n that
still starts; each probe start stops as soon as the scripts are set up (2 to 5 seconds), a search takes about 10 to
20 of them. The result is a table at the end of `initcost.txt`:

```
SCRIPT LIMITS (shared by vanilla and all mods; units: probe declarations, see docs/ADMIN.md)
  functions and generic types (a crash in #InitGlobals when exceeded):
    free with all mods: 2867 of 4557 that vanilla leaves (the mods take +1690 (37%))
  static initializers ("Too many instructions per function" when exceeded):
    free with all mods: 778 of 774 that vanilla leaves (the mods take -4 (-1%))

  left out (with the mods that need it)                functions/types   static initializers
  ...
```

The unit is the probe's declaration: for the first limit a new class with an `array<ref>` of itself (vanilla 1.9
leaves room for 4557, the same as the 4,560 of the BI ticket below), for the second a static array. Use the
numbers to compare: how much a mod takes against the room left. A negative share means the mod frees room, which
happens when it replaces vanilla scripts. The free room with all mods is what a new mod may take; a script-heavy
mod can take a few hundred of the first limit.

The two limits are not independent: every static variable that holds an object (`static ref array<…>`,
`static ref SomeClass`) also takes room under the first limit, so mods with many static objects use up both. When
the first limit is nearly full, Muninn's usual static probes (`static ref array<int>`) run into it before the second
limit and would show far too little room (a server with 1 left under the first limit: 22 instead of 333). Muninn
sees which error stopped a probe start (the crash in `#InitGlobals` is named in `crash.log`); when it was the first
limit, it measures the static initializers again with plain `static int` probes, which take no room there, and
converts them with the room without mods (`initcost.txt` says "measured with int probes"; initcost.json
`statics_int`). Measured 7 December 2026: both an int probe and a vector probe gave 57 % taken, the sum 59 %.

What helps: leave out a script-heavy mod (compare with `muninn initcost -limits`), or add a mod that frees part of
vanilla's share, such as [InitGlobals Budget Fix](https://reforger.armaplatform.com/workshop/B8ED52DBF80F518C) (a
third-party mod that overrides vanilla scripts; check it after every game update).

Sources (reports by modders; no official statement so far):
- BI tracker [ARGF-881](https://report.bistudio.com/issues/ARGF-881): the crash in `#InitGlobals`, what counts
  and what does not (about 600 test runs), vanilla 1.9.0.37 leaving room for about 4,560 new generic types, a
  server with about 125 popular mods having under 300 left.
- Old BI tracker [T200535](https://feedback.bistudio.com/T200535): one generated init function for all static
  initializers, "Too many instructions per function" pointing at unrelated vanilla files.
- Mods that moved their statics out of the shared budget:
  [ArmaCommanderReforger PR #185](https://github.com/propst-design/ArmaCommanderReforger/pull/185),
  [Life-Framework issue #2756](https://github.com/Life-Framework/Life-Framework/issues/2756).

### The script budget on Muninn's page: added up or measured

The **Script budget** tab of [Muninn's page](https://ravens-arma.github.io/ravens/) shows how much of both limits the mods
of a session take. It works two ways:

**Added up from the community data (always).** The page takes the modset from the log and looks up each mod in
the [community data](https://ravens-arma.github.io/ravens-data/): what that mod adds on its own, measured by admins and
the measuring workflow with `muninn initcost -alone -limits`. Only that public table is downloaded; the log stays in
the browser. The sum is a good guide to which mods are heavy, but not to how much room is left:

| 146 mods, game 1.9.0.42 | added up | measured as a whole |
|---|---|---|
| functions and generic types (vanilla leaves 4,557) | 4,749 taken, "192 over" | 4,556 taken, **1 free** |
| static initializers (vanilla leaves 774) | 457 taken, 317 free | 441 taken, 333 free |

Functions and generic types come out too high: mods that use the same generic types (`array<ref SCR_AIGroup>`, for
example) each count them in their own share, the server creates them once. When the sum is over the limit for a
server that starts, the page says "under the limit (this server started)". Static initializers add up closely (two
halves of this modset, measured each as a whole, were 0 and 13 off their sums). On this server the sum looked like
192 over the first limit, in truth 1 was left: the next mod update that adds a single function would stop it.

**Measured as a whole (exact, for your server).** For the real room of your modset, measure it in one piece:

```
muninn initcost -mods <GUIDs> -whole -limits -runs 1      # or -config <your server config.json>
```

`-whole` starts only the game without mods and your full modset (with `-limits` about 20 to 40 short starts, 15 to
30 minutes; no start per mod). Pick the `initcost.json` it writes together with the session's `console.log` on
Muninn's page. The tab then shows the measured free room instead of the sum; the mods' own shares only split the
bar.

Why it is worth it:
- **The real reserve.** Before adding a mod or updating one, you know how much room is left: a mod of 300
  functions/types fits into 500 free, not into 150. The sum cannot tell you that: the server above looked like it
  was 192 over the first limit and had 1 left, so the next mod update that adds a single function stops it from
  starting. The page warns when less than 2 % are left.
- **Nothing to keep track of.** The `initcost.json` names the measured mods with their versions, the game version
  and the date. The page compares that list with the mods of the log: the same modset shows the measured value;
  a few mods more or fewer (up to a fifth) show an estimate, the measurement corrected by the community shares of
  the differing mods, and names them; another game version or newer mod versions ask for a new measurement. Huginn
  and the log need nothing extra: the log already lists the loaded mods.
- **It stays yours.** The measurement is for your exact modset, which no other server shares and which says a lot
  about your server. It is not uploaded and not part of the community data; only `-alone` measurements (per mod)
  are submitted.

When to measure again: after a game update, after mod updates that add scripts, and when the page says the
modset differs by more than a few mods.


### Getting mods measured: the "Measure modset" view

Drop your server's `config.json` on [Muninn's page](https://ravens-arma.github.io/ravens/) (it never leaves the
browser; only the mod list is read, never the passwords). The page offers three ways:

- **GitHub measures it:** opens a [measurement request](https://github.com/ravens-arma/ravens-data/issues/new?template=request.yml)
  filled in with GUIDs and versions. You submit it with your GitHub account; the reply lists per mod whether it is
  already measured (with a link), already waiting, or queued with the expected run. The key is mod **and** version,
  so your version gets measured even when another version is known. A first request waits for a maintainer.
- **Measure it yourself:** on your own server with the `muninn-measure` add-on next to `muninn-web` (greyed out
  without it).
- **With Muninn on a computer:** copies `muninn initcost -mods GUID@version,... -alone -limits -skip-known`.

The Script budget tab has the same request button for the versions of a log's modset the data lacks.
### Reporting errors to mod authors

With the mod folder (`-addons`, or the page's mod folder) Muninn puts exceptions and errors on the mods they come
from and writes, per mod, a template for its author: `mod-reports.md` next to `report.txt`, the section FOR MOD
AUTHORS in the report, `mod_reports` in findings.json and the page's Mod authors tab (with a copy button). Muninn sends
nothing, and the templates hold no player names, IDs or server addresses.

Each mod gets a state:

- **UPDATE FIRST**: the Workshop has a newer version than the server runs. Update, and look whether the error is still
  there. Only `muninn -workshop` asks the Workshop (one page per mod with errors); the page cannot.
- **CHECK FIRST**: the mod is inferred, not named by its own script: a prefab or config of the mod names a file that
  is in no mod, its script is only deeper in the stack, or the stack runs through other mods as well. Look at the
  lines in the log before you blame the mod.
- **READY TO REPORT**: the error is in the mod's own code or files.

Before you report: look whether it was reported already, on the mod's Workshop page (description and comments), the
mod's own Discord or GitHub, and the Arma Discord (#enf_showcases). A popular mod runs on many servers; the same
report from every admin helps nobody.

A file that is in no mod ("Failed to open", "Wrong GUID/name") is put on the mod whose prefab or config was loaded
right before and named it: the report says `named by <prefab> of <mod>`. Mods split over several archives
(`data.pak`, `data001.pak`, ...) are read whole.

### The Dependencies tab

With the mod folder, the page's Dependencies tab draws the modset: an arrow from each mod to every mod it needs; the
more mods need one, the bigger its dot. Mods with errors in the session take the colour of their state from the Mod
authors tab. Point at a mod to see what it needs and what needs it; the wheel zooms, dragging the background pans,
dragging a mod pins it where you drop it (double-click frees it). Game addons (the base game, DLCs) are hidden unless
you tick the box, since nearly every mod needs them.

### findings.json: asking an AI

`findings.json` is a compact summary of one session for AI assistants: a few KB even for a day-long session, so it
fits into a chat. It holds the session's time range, the start parameters, the modset with GUIDs, the frame time
figures with the ten worst intervals (with their line numbers in `console.log`), Huginn's hitches with their events
and the mods involved and the log messages around each hitch (normalized and redacted like the other messages; both lists 10 long unless you choose otherwise; `limits` in the file says how long), the
entities per addon, and a list of findings with an id, a severity (`problem`, `warning`,
`info`), a text and evidence lines. Paste it with a question such as "Which mod most likely causes the hitches,
and what should I test next?". The AI can only be as good as the data: with Huginn and `-logStats 10000` it has
much more to go on.

It also holds the log messages (`messages`): counts at start-up and while running, per mod, and the loudest message
groups with their rate per minute and the mod they come from, the errors by the file being loaded (`load_errors`),
plus the findings `script_exceptions`, `log_flood` (a message repeated 30 times a minute or more over at least
10 minutes), `load_errors`, `startup_errors` and `mods_unknown`.

It is made to be shared: it contains no raw log, paths are cut to their last folder (`…/addons`), and passwords
and addresses (`-publicAddress`, `-bindIP` and the like) are replaced by `***`. In the message texts, player names
the log reveals (from the engine's join lines) become `<player>`, IDs become `<id>`, home folders `~`, and quoted
text that does not look like code (class names, paths, resources) becomes `'…'`. Look at it before you share it
anyway; it is plain text. The text report hides passwords and addresses too, but keeps the full paths and shows the
messages as they are, player names included.

### Reading the report

| Section | What it tells you |
| --- | --- |
| SESSION | start time, timestamp format, start parameters (passwords hidden), number of addons |
| WHAT TO DO | every finding of the session, problems first, each with Muninn's first step (`advice` in findings.json): a starting point the same for every log, not a verdict; the sections below give the details, and an AI with findings.json can weigh it against them |
| REQUIREMENTS | missing or weak parameters, checked against the log content (for example "stats lines missing although `-logStats` is set") |
| MODSET | with `-addons`: each mod with version, addon ID, number of script files and the mods that require it; mods without a package in the given folder (`package: "not_in_folder"` in findings.json: only that folder lacks it, the server loaded the mod) |
| HUGINN (mod) | Huginn's frames and worst frame, long frames, its own cost, the ten worst hitch events with time, players, AI, the worst frame in the 30 s before (a high value there means the trouble started earlier), the entities at that time and what happened in the hitch frames and the 10 s before (spawns, deaths, joins, with the mods involved), and what was logged from 2 s before the hitch to Huginn's line (errors and exceptions first, up to 8 kinds, each with its time from the hitch: an exception or error right at +0.0 s is a strong lead); the mods most often involved in hitches; the events of the session; then the entities per addon, first against last count with the growth per hour (a mod whose entities keep growing is a candidate for a leak) |
| CLIENTS (Huginn, opt-in) | joins by platform; PC against consoles (FPS median, share of bad minutes); per platform its totals and its reporting players (pseudonym only): minutes, FPS median, slowest minute and second, worst frame, memory, and the stutter minutes (a frame of 100 ms or more), split by whether the server ran smoothly at the time; findings for clients that stutter on their own, stutter together with the server, run below 30 FPS, for consoles or PCs struggling much more than the other side (or both alike), or whose reports the server refused |
| STARTUP | how long the server needed until it listens for players, the script module (files, classes, static memory, compile time) and how many script files the mods ship, the engine's start-up phases of 100 ms or more, and the longest stretches without a log line; if the server did not start, the reason it logged |
| MESSAGES | warnings, errors and script exceptions at start-up (until the world is loaded; they cost no play time) and while running, per mod, the loudest message groups while running with their rate, and the most frequent errors at start-up. A message is mapped to a mod by a script path it names (for an exception: the topmost stack frame in a mod, marked "stack"), by a `$Mod:` path or by a resource file the mod ships; a script path no mod ships means the game's own code (`vanilla`); a line that starts with a tag such as `[MCF]` goes to the mod whose script files start with it (`MCF_*.c`; when a framework and its add-ons share it, the framework); an error without a file of its own goes to the file the engine was loading at the time (the context line before it, `GetResourceObject @"…"`, `Config load @"…"`), and to the mod when only one ships that file. **Errors while loading files** lists those files with the mods that ship them: an `Unknown class` in a config several mods ship is usually one mod written for an older game version |
| SERVER PERFORMANCE | from `-logStats`: the max frame time per interval (median, p95, p99, worst) is the main measure; share of intervals with a hitch; FPS next to the `-maxFPS` cap; peak load; dynamic entities and how much frame time each 1000 entities cost; memory trend; the worst intervals; **network**: per connected client the packet loss (`PktLoss` of the `-logStats` line: the % of the server's packets to that client lost or late; loss from the client to the server does not show) and round trip time, the intervals in which most clients lost packets at once (a shared cause: the host's network or the route to it) and the connections with the most loss (`C<n>` is the connection index, the next player reuses it; the log does not say who it is). the intervals in which most clients had a **lag spike** at once (a round trip of twice their own median and 100 ms more; the round trip is measured by the network layer, a server frame hitch alone does not raise it, so a shared spike is the host's network, and one together with a hitch points at an overloaded host). Losses and spikes of single connections are the players' own lines. With Huginn (0.11.10 and later) the block adds each player's connection measured every second (`net` lines): per player by pseudonym and platform the loss server to player, the seconds with 5 % or more, the round trip and its spikes, and from the opt-in client probe the loss on the player's way up; the seconds in which most players were hit at once (`netwide`), checked against Huginn's hitch times. With these lines the network findings come from Huginn (`net_widespread`, `net_players`, `net_upload_loss`), not from the coarser `-logStats` snapshots. Charts shows **Packet loss**, **Round trip time** with one line per connection (spikes many players share stand above each other; the tooltip lists the five highest) and **Clients affected at once** (the share of the clients with a lag spike or losing packets per interval). **Disconnects** (0.11.13 and later): every player connection that ended, from the engine's RPL lines, as a timeout (the server heard nothing any more), left (the client closed it) or ended by the server (kick, ban, error, with the engine's group and reason codes), each next to its connection's round trip and loss in the 3 minutes before and whether most players lagged at once then. Timeouts during shared lag point at the host's network (`disconnect_timeouts_widespread`), timeouts after lag on that connection alone at the player's line (`disconnect_timeouts_own`), timeouts without any lag before at a client crash or a cut connection (`disconnect_timeouts`). In Charts they are events (timeouts and the server's ends start switched on). Every line of a chart can be hidden and shown by clicking its name, and the chart height is chosen above the charts |
| SERVER PERFORMANCE (ServerPerformanceByCryneX) | when that mod is loaded: its FPS estimates (one every few minutes, each over a few seconds), the dynamic entities it counts, the frame time per 1000 entities, a timeline and its FPS alerts. Without `-logStats` this is the only FPS timeline; it shows a slow decline well, but no frame times or hitches |
| TIMELINE | one sparkline per measure over the session (see "Charts and events") |
| OTHER MODS' REPORTS | mods that report their own work as over budget (Kova x ATAK, for example "player-store write 35 ms, budget 20 ms": a disk write that holds the server frame), and BetterViewDistance running without a network limit. The finding `mod_over_budget` gives the count against the session's hours: below one report an hour it is info and negligible (each report is one slow frame), from one an hour on a warning |

Compare: one row per session with frame time, hitches and load, a start-up row (time, compile time, script files,
classes, static memory), the largest addons by entities (with Huginn), the
changes against the first session, the addons added or removed, and a warning when the load differs by more than 25 % or a session has fewer than 30 samples.
With ServerPerformanceByCryneX loaded, compare also lists its FPS estimates per session (median, 10th percentile,
minimum, and "at load": the median while at least 75 % of the session's peak players were on, since the FPS falls
with players), the dynamic entities, its alerts and the mods' over-budget reports; without `-logStats` the changes
against the first session are taken from them.

**Real change or noise?** Two evenings never run the same, so a p95 that is 3 ms higher may mean nothing. For each
change against the first session Muninn gives a 95 % range: it resamples both sessions in blocks of about five
minutes (busy and quiet stretches stay together) a thousand times and takes the middle 95 % of the changes. A range
that leaves out 0 (`+3.1 to +7.4 ms (real)`) is a real change; one that includes 0 is `within the noise`; a session
with fewer than 30 stats intervals (or 12 CryneX values) is too short to tell. The range does not account for
different load: when players or AI differ by more than 25 % Muninn says so. The resampling starts from a fixed
number, so the program and the page give the same ranges.

**Trend:** from three sessions on (`muninn compare <profile>/logs` takes all sessions of a folder) a TREND section
shows each measure as one character per session, `|` where the modset changed, and lists the real changes between
neighbouring sessions with the modset change before them: the quickest way to see which update or added mod made
the evenings slower.

`compare` writes `report.txt` and `findings.json` like a single session (`-o`, `-n` as there). Its `findings.json`
(`"kind": "compare"`) holds each session's figures, the changes against the first session and the real changes
between neighbours with their 95 % ranges and verdicts, the modset changes, and the findings `regression`,
`improvement`, `load_differs` and `too_short`. On the page **Save findings.json** works for the comparison too.

### Server FPS and frame time

Server FPS are not what players see. Every server frame is one step of the simulation (AI, physics, vehicles, hits)
and of the network replication; the server decides, the players' games show its results. What players feel is a
**long frame**: while it runs, actions, vehicles and AI wait for everyone, whatever FPS their own games reach. Reports
on Bohemia's tracker show it: server FPS in the teens gave delays of 1 to 2 s on actions
([T179973](https://feedback.bistudio.com/T179973)), vehicles jump on a struggling server
([T175799](https://feedback.bistudio.com/T175799), [ARGF-819](https://report.bistudio.com/issues/ARGF-819)), many AI
and bodies pull the FPS below 10 ([T177729](https://feedback.bistudio.com/T177729)).

What follows for reading the report:

- **Cap the server at 60 to 120 FPS.** Bohemia recommends `-maxFPS` in that range
  ([Server Hosting](https://community.bistudio.com/wiki/Arma_Reforger:Server_Hosting)). Above it the server only uses
  more CPU; on a shared host that CPU is missing elsewhere.
- **A drop from a high cap is no problem.** A server at `-maxFPS 360` that falls to 180 with 22 players still runs a
  frame in 5.5 ms; the drop looks large only because of the cap. Compare the FPS with 60 to 120, not with the cap.
- **Look at the longest frames, not the mean.** A server at 200 FPS on average with one frame of 500 ms holds
  everyone for half a second. Muninn therefore ranks by the max frame time per interval (p95, p99) and by the hitches
  (100 ms or more); with Huginn every hitch to the second.
- **There is no official threshold.** Hosting guides say players notice below 30 server FPS; that is a rule of
  thumb, not Bohemia's. Read the frame times together with what players report.

### Finding a heavy mod

1. Run a session with your normal modset, then one with the suspect mod removed (or half the modset; keep each mod
   together with its dependencies). Similar player and AI numbers make the comparison fair.
2. `muninn compare normal-session test-session`: look at p95/p99 and the hitch share, not at the average FPS.
3. Look at the hitch events: what were players and AI at the time, did the frame time rise slowly before (load) or
   jump out of nowhere (a single heavy action)? What happened in the hitch frames: a spawn wave, a Game Master
   composition, a join? Which mods do those prefabs come from?
4. Look at the entities per addon: a mod whose entities keep growing over hours (corpses, dropped gear, spawned
   objects never cleaned up) makes every frame slower.
5. For start-up costs: compare a start with and one without the mod (same scenario). The change in start-up time,
   script files and static memory is the mod's cost; the engine does not log it per mod.
6. Look at the messages while running: a mod that throws script exceptions or writes the same line many times a
   minute costs frame time for every line.

## Known limits

- Start-up costs per mod: `muninn initcost` needs a local dedicated server; on a rented server only by comparing
  sessions (see "Finding a heavy mod"). Its world load per mod is rough (hundreds of ms of noise); files, classes
  and static memory are exact. Tested with the Linux dedicated server only.
- Messages without a script path, `$Mod:` path, a mod's resource, a `[Tag]` that matches a mod's script names or a
  file being loaded that only one mod ships stay `unknown`. The `[Tag]` rule is the only guess by names (mods
  print the tag they name their scripts with). The game's own packages are not read, so a path no mod ships counts
  as the game's.
- The mods involved in a hitch go by prefab: a mod spawning unchanged vanilla prefabs from its scripts stays
  invisible.
- Entities per addon go by prefab, not by the script that spawned them (see above).
- Other mods' lines: only the formats of ServerPerformanceByCryneX (6.3.1), Kova x ATAK and BetterViewDistance as
  seen on 6 December 2026; a mod update that changes them is not read. CryneX's FPS values are its own estimates
  over a few seconds every few minutes: good for the trend of an evening, not for hitches.
- Huginn's memory field (`mem=`) stays empty on the normal server and on normal clients: the engine fills it only in
  the diag builds (`ArmaReforgerServerDiag`, measured 6 December 2026). The `-logStats` lines carry the memory.
- The memory of the `-logStats` lines (`Mem:`) is what the engine counts itself, not the size of the server process:
  on an idle vanilla test server 187 MB against 1.3 GB resident (Linux, 6 December 2026), on a live server 740 MB
  against 3.4 GB in the host's panel. Muninn shows it as engine memory; use it for the trend (a steady rise), not
  for sizing the machine. The BI wiki (Arma Reforger: Startup Parameters, `-logStats`) describes it as the memory
  usage "as reported internally by the server".
- Without a clean shutdown the stop line is missing (Muninn says so); the minute lines are still complete.
- Client probe: a client minute is compared with the server by the time the server logged it, so a stutter within a
  second or two of a server hitch may land in the neighbouring minute. Tested on PC (Steam under Proton) and
  PlayStation 5 (live server, 8 December 2026). Memory (`mem=`) comes from the PS5; the PC under Proton reports none,
  a native Windows client is still untested. Each report carries the client's own round trip and its loss on the way
  to the server (`rtt`, `uloss`), which the server cannot see itself.
