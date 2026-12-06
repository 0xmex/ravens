# Ravens: performance analytics for Reforger servers (preview)

Players say it lags, the server FPS looks fine, and nobody knows why? Or a modset that worked yesterday crashes in `#InitGlobals` today? Ravens makes that easier for every admin, first server or tenth.

## Muninn, the analyser
Drop your server's `console.log` on the page: frame times, hitches and what happened around them, errors per mod, charts, session comparisons. Runs in your browser, nothing is uploaded.
<https://0xmex.github.io/ravens/>

**findings.json** is the whole session as compact data for an AI: hand it over and ask "which mod is the problem, and what do I test next?". It explains itself, and [AI.md](<https://github.com/0xmex/ravens/blob/main/docs/AI.md>) tells the AI every field.

## Script limits and ravens-data
All scripts of a server share two engine limits nobody publishes. Muninn measures exactly what each mod takes; the results are shared, CC0:
```bash
muninn initcost -config config.json -alone -limits -skip-known
```
<https://0xmex.github.io/ravens-data/>
Throw your config at it and submit your numbers: every measurement helps everyone.

## Huginn, the server mod
Measures every frame and logs each hitch to the second with players, AI, events and the mods involved. Players can opt in (game options, tab Huginn) to send their own FPS once a minute, no names: tell server lag from client lag, PC and consoles side by side. On the Workshop once uploads reopen.

## We play nice with others
Huginn only observes, it never changes other mods. Muninn also reads what other mods log: ServerPerformance by CryneX, BetterViewDistance, Kova x ATAK.

## By the community, for the community
Open source (MIT). Feedback, ideas, bug reports and pull requests are very welcome.
- Code: <https://github.com/0xmex/ravens>
- Admin guide: <https://github.com/0xmex/ravens/blob/main/docs/ADMIN.md>
- Data: <https://github.com/0xmex/ravens-data>

Tested on Linux, Windows feedback welcome!
