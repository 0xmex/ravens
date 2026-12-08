Players say it lags, the server FPS looks fine, and nobody knows why? Or a modset that worked yesterday crashes in `#InitGlobals` today? Ravens makes that easier for every admin, first server or tenth.

## Muninn, the analyser
Drop your server's `console.log` on the page: frame times, hitches and what happened around them, errors per mod, charts, session comparisons. Runs in your browser, nothing is uploaded.
<https://ravens-arma.github.io/ravens/>

**findings.json** is the whole session as compact data for an AI: hand it over and ask "which mod is the problem, and what do I test next?". AI.md explains every field to it: <https://github.com/ravens-arma/ravens/blob/main/docs/AI.md>

## Script limits and ravens-data
All scripts of a server share two engine limits nobody publishes. Muninn measures exactly what each mod takes, and how much room your modset has left; the results are shared, CC0:
```bash
muninn initcost -config config.json -alone -limits -skip-known
```
<https://ravens-arma.github.io/ravens-data/>
Every measurement you submit helps everyone.

## Huginn, the server mod
Logs each hitch to the second with players, AI, events and the mods involved. Players can opt in (options, tab Huginn) to send their FPS once a minute, no names: server lag vs. client lag, PC and consoles side by side.
**Waiting for BI to fix their upload issues**

## We play nice with others
Huginn only observes, it never changes other mods. Muninn also reads what other mods log: ServerPerformance by CryneX, Bifrost View Distance, Kova x ATAK.

## By the community, for the community
Open source (MIT). Feedback, ideas, bug reports and pull requests are very welcome.
- Code: <https://github.com/ravens-arma/ravens>
- Admin guide: <https://github.com/ravens-arma/ravens/blob/main/docs/ADMIN.md>
- Data: <https://github.com/ravens-arma/ravens-data>

Tested on Linux, Windows feedback welcome!
