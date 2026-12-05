# Ravens

Performance analytics for Arma Reforger servers: find out what costs server performance, when, and which mod is
likely behind it. Named after Odin's ravens:

| Part | What it does |
| --- | --- |
| **Huginn** (thought) | Server mod. Measures every server frame and writes compact lines into `console.log`: one summary per minute and one line per hitch, with players, active AI and the seconds before it. Only observes, writes no files, costs a few operations per frame. |
| **Muninn** (memory) | Offline analyser, one program per platform. Reads a session's `console.log` (engine `-logStats` lines, start parameters, loaded addons, Huginn's lines) and prints a report; `muninn compare` compares sessions, for A/B tests of a mod or long-term trends. |

Muninn works without Huginn, on the engine's own log lines. Huginn adds what the engine log cannot say: the exact
second of a hitch and what happened around it.

> **Status:** in development (0.x). Muninn downloads for Windows, Linux and macOS are on the
> [releases page](https://github.com/0xmex/ravens/releases); Huginn is not on the Workshop yet. The
> design lives in [docs/DESIGN.md](docs/DESIGN.md), the admin guide in [docs/ADMIN.md](docs/ADMIN.md).

## Quick start

1. Start the server with `-logStats 10000 -logTime datetime` and without `-logLevel` (details in the admin guide).
2. Optional: add Huginn to the server's mod list.
3. After the session, download the session's log folder (`<profile>/logs/logs_<date>_<time>/`) and run:

```
muninn path/to/logs_2026-12-05_17-47-22
muninn compare path/to/session-a path/to/session-b
```

## Build Muninn

Go 1.24, standard library only:

```
cd analyser
go test ./...
go build -o muninn ./cmd/muninn
GOOS=windows GOARCH=amd64 go build -o muninn.exe ./cmd/muninn
```

## Repository

| Folder | Content |
| --- | --- |
| `Huginn/` | The Workbench project of the mod (Enforce Script, prefix `HGN_`) |
| `analyser/` | Muninn (Go) |
| `docs/` | Design and admin guide |
| `tools/` | Test server script |
| `contrib/` | Contributions to other projects (Pelican egg `-logTime` option) |

Changes per version: [CHANGELOG.md](CHANGELOG.md) (German: [CHANGELOG.de.md](CHANGELOG.de.md)).

## License

MIT, see [LICENSE](LICENSE). Arma Reforger and Enfusion are the property of Bohemia Interactive a.s.; this project is
not affiliated with or endorsed by Bohemia Interactive.
