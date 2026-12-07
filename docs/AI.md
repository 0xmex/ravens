# Reading Muninn's findings.json (for AI assistants)

You were given a `findings.json` written by Muninn (Ravens), an analyser for Arma Reforger dedicated server logs.
This page explains its fields and how to reason about them. The admin guide ([ADMIN.md](ADMIN.md)) has the
details; you do not need the design notes.

## What the data is

- **One session** of a dedicated server, from its `console.log`. `muninn compare` writes a variant with
  `"kind": "compare"` for two or more sessions (see the end of this page).
- **Sources**, in decreasing precision:
  - **Huginn** (`huginn`): a server mod that measures every frame and logs each hitch to the second, with players,
    AI soldiers, events (spawns, deaths, joins, Game Master placements) and the mods whose entities were involved.
    Absent when the server does not run it (finding `no_huginn`).
  - **-logStats** (`performance`): the engine's own sample every N seconds (`interval_s`): FPS, the worst and the
    average frame of the interval, players, AI, vehicles, dynamic entities, memory.
  - **Messages** (`messages`): warnings, errors and script exceptions, normalized (numbers become `N`) and mapped to
    mods where possible.
  - **Other mods' lines** (`other_mods`): performance mods such as ServerPerformanceByCryneX, which estimate FPS on
    their own.
- **Privacy**: no raw logs. Player names, identity IDs, IP addresses, passwords and the server name are removed;
  paths are shortened. The file is meant to be shared.

## How to reason

1. Start with `findings`: `problem` (costs performance or breaks something now), `warning` (worth checking),
   `info` (context). Each has `evidence`: log line numbers or values. Cite them. Most have `advice`: Muninn's first
   step for that finding, the same for every log. Use it as a starting point and refine it with the rest of the data
   (which mod, when, how often); say when the data points elsewhere.
2. Separate what is measured from what is inferred. A mod near a hitch, in `log_around` or in `mods_in_hitches`, is a
   **lead**. To confirm it, the admin starts the server with and without the mod and runs `muninn compare`.
3. Check the load before blaming a mod: more players, AI or entities explain slower frames on their own
   (`performance.peak`, `entities.ms_per_1000`).
4. Say what the data cannot tell. Without Huginn: no exact hitch seconds and no events. With
   `messages.mods_known` false: messages are not mapped to mods; the admin can give Muninn the mod folder. Without
   `-logStats`: no FPS timeline.
5. Lists are cut to the lengths in `limits`. A missing entry is not proof of absence.
6. Weigh each finding by how often it happened over the session (`session.duration_s`): a few slow frames in many
   hours are negligible. Do not suggest settings a mod is not known to have; say "check its documentation" instead.

## Server FPS and frame time

Server FPS are not what players see. Each server frame is one step of the simulation (AI, physics, vehicles, hits)
and of the network replication; the server is the authority, the players' games show its results. What players feel
is a **long frame**: while it runs, actions, vehicles and AI wait for everyone, whatever FPS their own games have.
Tracker reports show the effects: server FPS in the teens gave 1 to 2 s delays on actions (T179973), vehicles jump on
a struggling server (T175799, ARGF-819).

- Bohemia recommends capping the server with `-maxFPS` at **60 to 120** (BI wiki, Server Hosting). FPS above that are
  spare capacity, not smoother play. A server capped at 360 that drops to 180 under load is fine; the drop looks
  large only because of the cap. Findings `max_fps_above_recommended` and `max_fps_missing` say when the cap is off.
- Judge the server by `performance.frame_max_ms` (p95, p99) and the hitches (`hitch_share_percent`, `huginn.hitches`),
  not by the mean or median FPS: a server at 200 FPS on average with one 500 ms frame stalls everyone for half a
  second.
- There is no official threshold at which players notice a slow server. Hosting guides name 30 FPS; that is a rule
  of thumb, not Bohemia's. Muninn counts a frame of 100 ms or more as a hitch.

## Fields

| Field | Meaning |
| --- | --- |
| `about` | this guide in short, plus links to this page for the same Muninn version |
| `session` | log name, start and end, UTC offset, timestamp format, line count |
| `parameters` | the server's command line, passwords and paths removed |
| `modset` | the mods in load order, sorted by name here: GUID, addon ID, version, `requires`, `required_by`, number of scripts; `package: "not_in_folder"` means the mod folder given to Muninn had no package for it (it says nothing about the server, which loaded the mod); `official: true` marks the game's own addons (core, data, DLCs such as Rally), which are no mods |
| `performance.frame_max_ms` | the worst frame per `-logStats` interval, as p50/p95/p99/max over the session. 16.7 ms is 60 FPS; 100 ms or more is a visible stutter |
| `performance.hitch_share_percent` | share of intervals with a frame of 100 ms or more |
| `performance.fps_median`, `max_fps` | server FPS and its `-maxFPS` cap. An idle server sits at the cap, so a median well below it means load, not a problem by itself: 120 FPS is 8.3 ms a frame (see "Server FPS and frame time") |
| `performance.peak` | the most players, AI agents, AI characters (soldiers) and vehicles at once |
| `performance.entities` | dynamic entities, min and max; `ms_per_1000` is how much the average frame grows per 1000 entities (linear fit, `r` its correlation; from 0.5 it is a finding) |
| `performance.mem_mb_per_hour` | memory trend of `-logStats` Mem, which counts only what the engine tracks: use the trend, not the value |
| `performance.worst_intervals` | the intervals with the worst frame, with time, line and load |
| `huginn.hitches` | each hitch: `ms` worst frame, `frames` hitch frames, `base_ms` normal frame time before it, `players`, `ai_soldiers`, `worst_before_ms`, events `during` and `before_10s`, `mods` (entities' mods in the hitch frame), `log_around` (what was logged around it) |
| `huginn.mods_in_hitches` | how often each mod's entities were in a hitch frame |
| `huginn.entities_per_addon` | the entity count per mod over time (first, last, per hour) |
| `huginn.self_ms` | Huginn's own cost over the session |
| `clients` | opt-in reports of players' games (pseudonyms only): FPS, stutter minutes, platform |
| `network` | from `-logStats`, per connected client and interval: packet loss (`PktLoss`: the % of the server's packets to that client lost or late; loss from the client to the server does not show), round trip time (measured by the network layer: a server frame hitch alone does not raise it); intervals in which most clients lost packets together, or had a round trip spike together (`lag_spikes`, with how many came with a server hitch); the connections with the most loss; `network.huginn` with Huginn: each player (pseudonym as in `clients`, platform) measured every second, `loss_pct` server to player, `up_loss_pct` player to server (opt-in client probe), and the seconds in which most players were hit at once. Prefer `network.huginn` when present: finer and per player |
| `startup` | start-up time, script modules (files, classes, static memory, compile time), slow phases, errors at start-up |
| `messages.startup` / `running` | counts before and after the world was loaded; start-up errors cost no play time |
| `messages.by_mod` | warnings and up while running, per mod |
| `messages.loudest` | the most frequent message kinds while running: `mod` and `via` (see below), rate `per_minute`, an example `line` |
| `messages.load_errors` | errors while the engine loaded a file, with the mods that ship that file (`by`, in load order). One of them is usually written for another game version or misses a dependency; `by` empty means no mod of the modset ships it (a game file, or a missing mod) |
| `other_mods` | other mods' performance reports and alerts |

### How messages are mapped to mods (`via`)

| `via` | Meaning | Confidence |
| --- | --- | --- |
| `path` | the message names a script that a mod ships | high |
| `stack` | a deeper frame of the script stack is a mod's | high |
| `addon` | a `$Addon:` path | high |
| `resource` | a resource that the mod ships | high |
| `loading` | the engine was loading a file that only this mod ships | high |
| `tag` | the line starts with `[Tag]` and the mod's scripts are named `Tag*.c` | medium: a guess by names |

`unknown` means not mapped, **not** "the game". `vanilla` means a script path that no mod of the modset ships.

## Findings by id

| id | What it says | Usual next step |
| --- | --- | --- |
| `logstats_off`, `logstats_missing`, `logstats_no_lines`, `logstats_invalid`, `logstats_coarse`, `stats_interval_coarse` | `-logStats` is missing, off or too coarse | start with `-logStats 10000` |
| `log_level_quiet`, `log_level_hides_all` | `-logLevel` hides the normal lines | leave `-logLevel` out |
| `timestamps_none`, `timestamps_no_date`, `no_header`, `no_command_line` | the log lacks times, dates or the header | start with `-logTime datetime` |
| `no_huginn` | Huginn is not loaded | add Huginn for exact hitch times |
| `max_fps_missing` | the server runs without `-maxFPS` and takes all the CPU it gets | `-maxFPS 60` (Bohemia: 60 to 120) |
| `max_fps_above_recommended` | `-maxFPS` above 120: FPS above that are spare capacity | `-maxFPS` 60 to 120; read FPS drops from the high cap with that in mind |
| `hitch_share` | many intervals had a 100 ms frame | look at `huginn.hitches` or `worst_intervals` for what happened then |
| `hitches_with_spawns` | hitches came with spawns or Game Master placements | AI spawn waves; check the mods named |
| `entity_load`, `entity_growth` | frame time follows the entity count; a mod's entities keep growing | cleanup (bodies, wrecks, dropped items), the growing mod's settings |
| `script_exceptions` | script exceptions while running | the mod in `messages.by_mod`; exceptions repeat on every call |
| `log_flood` | one message 30 times a minute or more for 10 minutes | the mod's debug logging; logging costs time too |
| `load_errors` | errors while loading files | update or remove the outdated mod among `by` |
| `startup_errors`, `slow_startup`, `startup_failed` | errors and slow phases at start-up, or a failed start | start-up only, no play time lost (unless it failed) |
| `script_limit_crash`, `init_budget_exceeded` | the modset hit an engine script limit | `muninn initcost -limits`; the community data shows what each mod takes |
| `mods_unknown` | errors could not be mapped to mods | give Muninn the mod folder (`-addons`) |
| `fps_from_other_mod`, `other_mod_alerts`, `bvd_no_network_limit` | from other mods' lines | see the text; other mods' FPS values are estimates |
| `mod_over_budget` | a mod measured its own work as over its own budget; the text gives the count, the session hours and the rate. Below one an hour it is `info` ("rare ... negligible"), from one an hour on `warning` | rare: nothing to do; frequent or 100 ms and more: report to the mod's author with the line |
| `packet_loss_widespread` | in 3 or more `-logStats` intervals at least half of 3 or more clients lost packets at once (`network.widespread_intervals`) | a shared cause: the host's network, or a server hitch at that time (`server_frame_max_ms`) |
| `lag_spikes_widespread` | in 3 or more intervals at least half of 3 or more clients had a round trip spike at once (2x their own median and +100 ms; `network.lag_spike_intervals`) | the host's network or the route to it; a server frame hitch alone does not raise the round trip, so spikes together with hitches point at an overloaded host |
| `net_widespread` | Huginn: 3 or more seconds in which at least half of 3 or more players spiked or lost packets at once (`network.huginn.at_once`) | the host's network or the route; `at_once_near_server_hitch` > 0 points at an overloaded host |
| `net_players` | Huginn: players who lost packets in 10 % of their seconds or had 30 spikes an hour while the others did not (`network.huginn.players`) | those players' connections, not the server |
| `net_upload_loss` | Huginn client probe (opt-in): players whose game lost 1 % or more of its packets to the server (`up_loss_pct`) | that player's way up (Wi-Fi, busy upload, provider) |
| `packet_loss_clients` | single connections lost packets often while the others did not (`network.connections_most_loss`) | those players' connections, not the server; `C<n>` is a connection index the next player reuses, no identity |
| `client_lag`, `client_low_fps`, `server_lag_seen_by_clients`, `consoles_struggle`, `pc_struggle`, `all_clients_struggle`, `client_reports_refused` | players' games: lag on their side, on the server's, or by platform | see the text |

An id not listed here: read its text, it stands on its own.

## Comparisons (`"kind": "compare"`)

`sessions` lists each session with its load and frame figures; `changes_against_first` compares each with the first
(modset added and removed, frame percentiles, FPS); `changes_between_neighbours` from three sessions on. Findings
`load_differs` and `too_short` say when a comparison is weak. A mod change explains a difference only when the
load (players, AI) was similar.

## Suggested answer

Where the server loses performance, which mods are most likely involved (ranked by evidence, with line numbers),
what is certain and what is a guess, and the next tests the admin should run.
