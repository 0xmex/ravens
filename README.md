# Ravens

Performance analytics for Arma Reforger servers: find out what costs server performance, when, and which mod is
likely behind it. Named after Odin's ravens:

| Part | What it does |
| --- | --- |
| **Huginn** (thought) | Server mod. Measures every server frame and writes compact lines into `console.log`: one summary per minute and one line per hitch, with players, active AI soldiers and the seconds before it. Only observes, writes no files, costs a few operations per frame. |
| **Muninn** (memory) | Offline analyser, one program per platform. Reads a session's `console.log` (engine `-logStats` lines, start parameters, loaded addons, Huginn's lines), prints a report and writes `report.txt` and `findings.json` (for AI tools); `muninn compare` compares sessions, for A/B tests of a mod or long-term trends. |

Muninn works without Huginn, on the engine's own log lines. Huginn adds what the engine log cannot say: the exact
second of a hitch and what happened around it.

> **Status:** Huginn is on the Workshop as
> [Huginn - Ravens Server Monitor](https://reforger.armaplatform.com/workshop/6B0B5C75E278A8F2). Use Muninn in the
> browser at **https://ravens-arma.github.io/ravens/** (your logs stay in the browser) or download it for Windows,
> Linux and macOS from the [releases page](https://github.com/ravens-arma/ravens/releases). The design lives in
> [docs/DESIGN.md](docs/DESIGN.md), the admin guide in [docs/ADMIN.md](docs/ADMIN.md).

## For players

On a server with Huginn, players can switch on **Share performance with the server** (game settings, tab Huginn).
Their game then sends its FPS, frame times, ping and packet loss once a minute, so the admins can tell server lag from
lag on the player's side or connection. No name, nothing else, off by default, and it costs the game a few additions
per frame and well under a kilobyte a minute.

The guide for players explains why admins ask, exactly what is sent, what it costs, how anonymous it is, and what
every line in the log means: [docs/PLAYER.md](docs/PLAYER.md), auf Deutsch [docs/PLAYER.de.md](docs/PLAYER.de.md),
also on the web page: https://ravens-arma.github.io/ravens/players.html

**Community data:** what each mod costs under the script limits, measured by admins with
`muninn initcost -alone -limits` and shared through [ravens-data](https://github.com/ravens-arma/ravens-data) (table:
https://ravens-arma.github.io/ravens-data/).

## Quick start

1. Start the server with `-logStats 10000 -logTime datetime` and without `-logLevel` (details in the admin guide).
2. Optional: add Huginn to the server's mod list.
3. After the session, download the session's log folder (`<profile>/logs/logs_<date>_<time>/`) and open it on
   https://ravens-arma.github.io/ravens/, or run:

```
muninn path/to/logs_2026-12-05_17-47-22     # also writes report.txt and findings.json
muninn compare path/to/session-a path/to/session-b
```

## Build Muninn

Go 1.24, standard library only:

```
cd muninn
go test ./...
go build -o muninn ./cmd/muninn
GOOS=windows GOARCH=amd64 go build -o muninn.exe ./cmd/muninn
```

The web page: `tools/build-web.sh` builds it into `dist/site` (serve it with `python3 -m http.server` there);
`tools/web-parity.sh` checks that the WebAssembly build prints exactly what the program prints. A tag `v<version>`
makes GitHub build the release and deploy the page (`.github/workflows/release.yml`).

## Repository

| Folder | Content |
| --- | --- |
| `Huginn/` | The Workbench project of the mod (Enforce Script, prefix `HGN_`) |
| `muninn/` | Muninn (Go): `cmd/muninn` the program, `cmd/muninn-web` the WebAssembly build, `internal/report` the shared report |
| `web/` | The web page around the WebAssembly build |
| `docs/` | Design and admin guide |
| `tools/` | Test server, web build and parity check |
| `contrib/` | Contributions to other projects (Pelican egg `-logTime` option) |

Changes per version: [CHANGELOG.md](CHANGELOG.md) (German: [CHANGELOG.de.md](CHANGELOG.de.md)).

## License

MIT, see [LICENSE](LICENSE). Arma Reforger and Enfusion are the property of Bohemia Interactive a.s.; this project is
not affiliated with or endorsed by Bohemia Interactive.
