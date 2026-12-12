# Huginn for players: "Share performance with the server"

German version: [PLAYER.de.md](PLAYER.de.md). For server admins: [ADMIN.md](ADMIN.md).

The server you play on runs **Huginn**, part of Ravens, a tool that helps admins find out why a server lags. This
page explains what Huginn records about you, what your game sends when you switch the setting on, and what each
line in the server's log means.

## Why we ask

"It lags" can have three quite different causes:

1. **The server** is overloaded (too much AI, a heavy mod, entities piling up). Everyone suffers, and only the admin
   can fix it.
2. **Your game** cannot keep up (hardware, graphics settings, a mod's scripts on your side). The server runs
   smoothly, but your picture stutters.
3. **Your connection** loses packets or has ping spikes (Wi-Fi, your provider, the route to the server).

From the server alone, an admin sees only the first cause and half of the third. When you share your game's
performance, the admin can put your minute next to the server's and tell them apart. For example: "player B
stuttered at 21:14 while the server ran at 60 FPS" points to cause 2, not to the server. A few players with the
setting on are enough to see the pattern of an evening.

## How to switch it on

1. In the game, open **Settings**, tab **Huginn**. The tab is there only when you play with Huginn loaded.
2. Switch on **Share performance with the server**. It is off by default.

What happens next:

- The setting takes effect with the next minute. You can switch it off again at any time.
- Huginn remembers your choice in `huginn_client.json` in your game's profile folder. The file holds this one setting
  and nothing else. Huginn needs the file because the game forgets a mod's settings whenever the main menu is shown
  without mods.
- After you join, your game waits 30 seconds (loading) before it measures, so the first report reaches the server
  about a minute and a half after you join.

## What your game sends (only with the setting on)

Once a minute, your game sends one short summary of that minute to the server you are playing on:

| Value | Meaning |
| --- | --- |
| seconds | how long it measured, normally 60 |
| frames | how many pictures your game drew in that time (frames ÷ seconds = your FPS) |
| longest frame | the longest single frame in milliseconds: a stutter you would notice |
| frames of 50 / 100 ms or more | how often your game stuttered slightly or clearly |
| fewest frames in one second | your worst second of the minute |
| memory | your game's memory in MB, only if the game reports it (PlayStation does; PC games under Proton do not; others not checked yet) |
| ping | your round trip to the server, average and worst, in milliseconds |
| upload loss | the share of your packets to the server that were lost or late, average and worst, in percent |

Your game sends **nothing else**:

- no name, no Steam, Xbox or PlayStation account;
- no hardware details, graphics settings, position, chat or other data.

Nothing is shown on your screen and nothing besides the setting file is written on your PC. What this costs your
game and your connection is in [Effect on your game and your connection](#effect-on-your-game-and-your-connection).

The server checks every report before it writes it down:

- at most one report per player every 50 seconds;
- only plausible values.

Reports that fail the check are not written; the server only counts them (see `drop=` below).

## Effect on your game and your connection

**Your game (CPU):**
- With Huginn loaded, your game counts its own frames all the time, whether the setting is on or off: per frame it
  reads the clock and does a few additions and comparisons.
- It creates no objects, writes no files and draws nothing.
- With the setting on, it also reads your connection's ping and loss once a second, from numbers the game keeps
  anyway (the same ones its own network statistics show).

That is far below anything you could notice in FPS: one frame of your game does thousands of times more work.

**Your connection:**
- With the setting off, Huginn sends nothing.
- With the setting on, your game sends two small messages a minute to the server: 11 numbers in all, well under a
  kilobyte a minute including the network overhead. The game itself exchanges far more than that with the server
  every second.
- The server sends nothing back for Huginn. Huginn has no messages from the server to the players and changes
  nothing that the game sends to you.

**The server you play on:**
- Huginn measures there too and reports its own cost in the log (`self=`, milliseconds per minute).
- On a test server on 12 December 2026 with two players (one PC, one PlayStation), that was 0 to 18 ms per minute,
  at most 0.03 % of the server's time.
- Huginn only observes. It never stops, changes or slows other mods.

## What the server records anyway (with or without the setting)

The server knows its own connections, so Huginn writes these lines for every player:

- **When you join:** your session player number and your platform (PC with Steam, PC without Steam, Xbox,
  PlayStation).
- **Every minute:** your connection as the server sees it, meaning ping and lost packets on the way from the server
  to you.
- **Counts without names:** joins, deaths and spawns per minute, and how many players were on when the server
  hitched.

## What the lines in the log mean

Huginn writes only lines starting with `HGN 1` into the server's normal log file (`console.log`). Here are the lines
about players, with example values.

```
HGN 1 player id=3 plat=STEAM
```
A player joined. `id` is the number the server gives each player for this session (not your account, and it can
differ next time). `plat` is the platform, as the server knows it: `STEAM` (PC with Steam), `NONE` (PC without
Steam), `XBOX`, `PSN` (PlayStation).

```
HGN 1 net id=3 s=60 rtt=21 rttmax=53 loss=0.4 lossmax=18 lossy=3 spikes=1
```
Player 3's connection in the last minute, measured by the server, every player:

| Field | Meaning |
| --- | --- |
| `s` | seconds measured |
| `rtt`, `rttmax` | average and worst round trip (ping) in ms |
| `loss`, `lossmax` | average and worst share in % of the server's packets to you that were lost or late |
| `lossy` | seconds with 5 % loss or more |
| `spikes` | seconds with a ping spike (twice your usual ping and 100 ms more) |

```
HGN 1 netwide players=8 spiking=6 lossy=2 rttmax=420 lossmax=12
```
A second in which half or more of the players had a ping spike or lost packets at the same time. No player is
named. This line points to the server's network or the route to it, not to any one player.

```
HGN 1 client id=3 plat=STEAM s=60 frames=3540 worst=48 n50=0 n100=0 low=52 rtt=24 rttmax=61 uloss=0.3 ulossmax=4
```
The summary your game sent, only with the setting on:

| Field | Meaning |
| --- | --- |
| `s` | seconds measured |
| `frames` | frames drawn (3540 in 60 s = 59 FPS) |
| `worst` | longest frame in ms |
| `n50`, `n100` | frames of 50 and 100 ms or more |
| `low` | fewest frames in one full second |
| `mem` | your game's memory in MB, only if it reports it |
| `rtt`, `rttmax` | your ping as your game sees it, average and worst, in ms |
| `uloss`, `ulossmax` | your packets to the server lost or late, average and worst, in % (the direction the server cannot see) |
| `drop` | reports refused since the last line (too early or implausible values) |

## Who sees it

- Only the admins of the server you play on. The lines are in that server's log files, which the admins keep or
  delete like any other log.
- Ravens and its developers receive nothing. Huginn sends nothing anywhere except from your game to the server you
  are playing on.
- Admins read the log with Muninn, Ravens' analyser, on the web page https://ravens-arma.github.io/ravens/ or as a program
  ([how admins run it](ADMIN.md#3-running-muninn)). On the web page, the log stays in the admin's browser and is not
  uploaded; the page itself shows how to check that.
- Muninn's report never shows your number or a name: it calls the players "player A", "player B", … in the order of
  their first report. What the admin's report says about the players' reports is described in the admin guide,
  [Client probe](ADMIN.md#client-probe-players-opt-in).

## How anonymous is it?

**What the server knows about you anyway.** When you connect, the game itself writes into the same log, without
Huginn:
- your player name;
- your account's identity ID;
- your platform account ID (for Steam players, the Steam ID, through BattlEye).

The server also knows your IP address, because you are connected to it. This happens on every Reforger server.

**What Huginn adds.** Huginn writes none of these. Its lines carry only:
- the session player number the game gave you;
- your platform;
- numbers about frames and the connection.

So Huginn collects less about you than the game already logs, and it collects it in a fixed, documented form. Its
lines alone do not tell who you are. An admin who reads the raw log can match the number to your name through the
game's own join lines; they can see who is on their server anyway. Muninn's report, the file admins usually share or
paste into an AI, has neither names nor numbers, only "player A", "player B", …

**Rejoining.** The number is the game's, not Huginn's, and Huginn keeps nothing about you between connections. If you
leave and join again, the game can give you a new number (seen on a test server on 9 December 2026: a rejoin after two
minutes got the next number). Muninn then shows you as two players. Nothing links your sessions on different days
either: the number starts again with every server start.

## What it tells the admin

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="player-chart-dark.png">
  <img src="player-chart.png" alt="Muninn's charts for an example evening with 30 players: a server dip at 20:13 to 20:19 with every player's FPS going down and a yellow to red background, and a dip of the 13 PlayStation players alone at 20:31 while the server runs smoothly">
</picture>

*An example evening (made-up data) with 30 players: 15 on PC (Steam), 13 on PlayStation, 2 on Xbox.*

- **From 20:13 the server is overloaded.** Its FPS fall from 60 to 7, and every player's FPS go down with it.
- **The background shows how much the players feel it:**
  - green: nothing;
  - yellow: slight;
  - orange: clear;
  - red and hatched: the game itself slows down, because the server's frames take longer than 100 ms.
- **At 20:31 only the PlayStation players drop for two minutes.** The server and the PC and Xbox players run smoothly
  meanwhile, and the background stays green. The cause is on the consoles' side, not the server.

Without the players' reports, the admin would see only the server's dip at 20:13. The console dip at 20:31 would stay
invisible.

What else the reports tell:

- **Your game stutters while the server runs smoothly:** the cause is on your side (hardware, settings, client-side
  mod scripts). The admin can tell you, or see that a mod hits all players of one platform.
- **Your game and the server stutter together:** the server is the cause, and the admin has to act.
- **High upload loss or ping spikes with only you:** your connection. **With many players at once:** the server's
  network.
- **PC and consoles side by side:** whether a problem hits only consoles (often their weaker hardware) or everyone.

## Switching it off

- **As a player:** switch off **Share performance with the server** in the Huginn tab. It takes effect with the next
  minute. Delete `huginn_client.json` in your profile folder if you want the setting file gone too.
- **As an admin:** `"clients": false` in `huginn.json` makes the server ignore all client reports (see
  [huginn.json](ADMIN.md#huginnjson) in the admin guide).
