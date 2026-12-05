# [Arma Reforger] Add selectable log timestamp format (-logTime)

Target: https://github.com/pelican-eggs/games-steamcmd, files `arma/arma_reforger/egg-arma-reforger.json` and
`arma/arma_reforger/egg-pterodactyl-arma-reforger.json`. Diff against upstream 0547150 (2026-11-04):
`egg-logtime.diff`.

---

# Description

Adds the variable **[Advanced] Log Timestamp Format** (`LOG_TIME`) and passes it to the server as
`-logTime {{LOG_TIME}}`, right after `-logStats`.

By default Arma Reforger writes only the time of day on each line of its log files
(`18:03:52.477 ENGINE : ...`). On servers that run for days, or past midnight, it is hard to tell which day a line
belongs to. `-logTime` changes the format of `profile/logs/*/console.log`, `script.log` and `error.log`:

| Value | Line start |
|---|---|
| `datetime` | `2026-12-05 17:47:22.605 ENGINE : ...` |
| `time` | `17:47:22.605 ENGINE : ...` (game default; Reforger does not know this value and falls back to the default without an error) |
| `none` | `ENGINE : ...` |

Tested with the Linux dedicated server (December 2026). The server's stdout, and with it the panel console, never
carries timestamps, whatever the value, so the panel view does not change.

The rules `required`, `string`, `in:datetime,time,none` make Pelican show a dropdown. Default is `datetime`, because
it only adds the date to the log files and makes them much easier to analyse. Sort order: the new variable comes
right before `[Advanced] Log FPS Interval`; the sort values after it move up by one.

Note for existing servers: Pelican keeps a copy of the startup command per server, so servers created before this
change keep their old command until it is switched to the new one in the server's Startup tab.

## Checklist for all submissions

* [x] Have you followed the guidelines in our [Contributing document](https://github.com/pelican-eggs/games-steamcmd/blob/main/CONTRIBUTING.md)?
* [x] Have you checked to ensure there aren't other open [Pull Requests](../pulls) for the same update/change?
* [x] Have you tested and reviewed your changes with confidence that everything works?
  * Tested on a Pelican panel with the Linux dedicated server: imported the egg from this branch, switched a
    server to it and restarted. console.log lines now start with the date (`2026-12-05 17:40:16.166 ...`), the
    command line logged by the server contains `-logTime datetime`, the panel console is unchanged.
* [x] Did you branch your changes and PR from that branch and not from your master branch?

* [x] You verify that the start command applied does not use a shell script
* [ ] The egg was exported from the panel
  * Not checked on purpose: the two JSON files were edited by hand to keep the diff small. An export from a
    current panel would switch the file to the `PLCN_v3` format and change many unrelated lines. I can provide
    a panel export if you prefer that.
