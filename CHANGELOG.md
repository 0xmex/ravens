# Changelog

All notable changes to Ravens are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
Versions: `<Reforger minor>.<feature>.<patch>` from the first public release on, `0.x.y` during development.
Huginn (mod) and Muninn (analyser) share one version number and are released together.
German version: [CHANGELOG.de.md](CHANGELOG.de.md).

## [Unreleased]

### Added
- Muninn downloads for Windows, Linux and macOS (amd64, arm64) with SHA256 checksums on the GitHub releases page,
  from 0.2.0 on.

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
