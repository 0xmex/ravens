# Ravens: admin guide (0.3.0)

Ravens helps you find what costs your Arma Reforger server its performance. **Huginn** is a server mod that measures
every frame and writes compact lines into `console.log`. **Muninn** is a program you run on your own computer on the
downloaded logs. Muninn also works without Huginn, on the engine's own log lines; Huginn adds the exact second of each
hitch and what was going on around it.

Ravens is in development (0.x): Huginn is not on the Workshop yet. Muninn is a single file per system on the
[releases page](https://github.com/0xmex/ravens/releases) (Windows: `muninn-<version>-windows-amd64.exe`), no
installation needed; check it against `SHA256SUMS`. The files are not code-signed, so Windows SmartScreen and macOS
Gatekeeper may warn on first start. To build it yourself, see the [README](../README.md). The easiest way needs no
download at all: **https://0xmex.github.io/ravens/** runs Muninn in the browser (see below).

## 1. Server start parameters

Muninn reads the server's start parameters from the log and checks them against what the log actually contains.
Recommended:

| Parameter | Why |
| --- | --- |
| `-logStats 10000` | One engine stats line every 10 s: FPS, frame time (avg, min, max), memory, players, AI, vehicles, dynamic entities. Each line carries the worst frame of its interval, so 10 s locates a drop six times better than 60 s. About 3 MB of log per day. |
| `-logTime datetime` | Every log line starts with date and time. Without it lines carry only the time of day, and sessions past midnight become guesswork. |
| no `-logLevel` | With `-logLevel warning` (or error, fatal) the engine drops every normal line: the command line, the addon list, the stats lines and Huginn's lines. |

Pitfalls:

- `-logStats` without a value logs every second; `-logStats 0` switches the lines off.
- Some host panels only allow 120 to 600 s for `-logStats`. Muninn still works, but locates drops only to that grid;
  Huginn's lines fill the gap.
- The command line in the log can contain passwords (`-adminPassword`, `-rconPassword`). Muninn hides them in its
  output. Do not share raw logs publicly.

## 2. Huginn on the server

Add Huginn to the server's mod list like any other mod. It runs only on the server (clients load it but do nothing)
and needs no configuration. Check after the start that `console.log` contains:

```
SCRIPT       : HGN 1 start version=0.3.0
```

Lines Huginn writes (format version `1`, read by Muninn):

| Line | When | Content |
| --- | --- | --- |
| `HGN 1 start version=...` | server start | Huginn's version |
| `HGN 1 min s=60 frames=3598 worst=124 n50=2 n100=1 hitches=1 self=0` | every minute | frames, worst frame in ms, frames of 50 and 100 ms or more, hitch events, Huginn's own time in ms; `hsup=` when hitch lines were suppressed |
| `HGN 1 hitch delay=5003 ms=312 n=2 base=16.8 players=4 ai=120 worst=... frames=...` | after a hitch | see below |
| `HGN 1 stop s=... frames=... worst=...` | clean shutdown | session totals |

**Hitch:** a frame of 100 ms or more that is also at least three times the server's normal frame time. Huginn
waits 5 s after the first hitch frame, collects further hitch frames into the same event (`n`), then writes one line
with the worst frame (`ms`), the normal frame time before it (`base`), players and active AI at the moment of the
hitch, and the worst frame and frame count of each second around it (30 s before, 5 s after). The first 30 s after
the start are skipped, because loading the world always stalls. At most one hitch line every 10 s and 60 per hour;
further events are only counted in the minute line, so the totals stay complete.

Cost: a few additions and comparisons per frame, no files, about 1500 short lines per day plus the hitch lines.
Huginn only observes; it never changes, stops or slows other mods.

**Never start a live server with `-scrDefine HGN_TEST`.** That switch compiles Huginn's test stalls, which hold
frames on purpose for testing; the log then warns `HGN test stalls are on`.

## 3. Running Muninn

Download the session's log folder from the server (`<profile>/logs/logs_<date>_<time>/`, it holds `console.log`).

**In the browser:** open https://0xmex.github.io/ravens/ and choose the `console.log`, several of them, or a logs
folder (or drop them on the page). One session gives its report, several give the comparison plus each session's
report; copy the text or save it as `report.txt`. The logs are read inside your browser and never uploaded: the
page's content security policy only allows requests to the page's own site, which you can check in the browser's
developer tools (network tab). The footer shows the version, the commit and the SHA-256 of the WebAssembly file;
it matches `muninn-<version>.wasm` in `SHA256SUMS` of the release.

**As a program** (same report, character for character):

```
muninn <session folder or console.log>
muninn compare <session> <session> [<session> ...]
muninn version
```

`compare` takes the first session as the baseline. A folder without a `console.log` (such as `<profile>/logs`)
stands for all sessions in it, in time order, so `muninn compare logs` gives a long-term view.

### Reading the report

| Section | What it tells you |
| --- | --- |
| SESSION | start time, timestamp format, start parameters (passwords hidden), number of addons |
| REQUIREMENTS | missing or weak parameters, checked against the log content (for example "stats lines missing although `-logStats` is set") |
| HUGINN (mod) | Huginn's frames and worst frame, long frames, its own cost, and the ten worst hitch events with time, players, AI and the worst frame in the 30 s before (a high value there means the trouble started earlier) |
| SERVER PERFORMANCE | from `-logStats`: the max frame time per interval (median, p95, p99, worst) is the main measure; share of intervals with a hitch; FPS next to the `-maxFPS` cap; peak load; dynamic entities and how much frame time each 1000 entities cost; memory trend; the worst intervals |

Compare: one row per session with frame time, hitches and load, the changes against the first session, the addons
added or removed, and a warning when the load differs by more than 25 % or a session has fewer than 30 samples.

### Finding a heavy mod

1. Run a session with your normal modset, then one with the suspect mod removed (or half the modset; keep each mod
   together with its dependencies). Similar player and AI numbers make the comparison fair.
2. `muninn compare normal-session test-session`: look at p95/p99 and the hitch share, not at the average FPS.
3. Look at the hitch events: what were players and AI at the time, did the frame time rise slowly before (load) or
   jump out of nowhere (a single heavy action)?

## Known limits of 0.3.0

- No report file yet: Muninn prints to the terminal (`report.txt` and `findings.json` for AI tools are planned).
- Script errors per mod, start-up costs, entities per mod at a hitch and recent events (joins, Game Master
  placements) are planned, not built.
- `ai=` counts the agents the engine reports as active; on the test server this looked like AI characters only, to be
  checked on a server with AI soldiers.
- Huginn's memory field (`mem=`) stays empty on Linux servers; the `-logStats` lines carry the memory.
- Without a clean shutdown the stop line is missing (Muninn says so); the minute lines are still complete.
