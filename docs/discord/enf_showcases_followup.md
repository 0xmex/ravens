**Getting started in 3 minutes**
1. Start your server with `-logStats 10000 -logTime datetime` (FPS timeline every 10 s, dates in the log).
2. Optional: add Huginn to the modset for exact hitch times, events and the mods involved.
3. After a session, drop the log folder on <https://ravens-arma.github.io/ravens/>. Download `report.txt` and `findings.json`.
4. Changed a mod? Run the next session, then compare both on the page: same load, different modset, what changed?

**Your modset hits a script limit?**
Muninn recognizes both limit crashes in the log. `muninn initcost -limits` then measures the room left and each mod's share, and the table on <https://ravens-arma.github.io/ravens-data/> shows what a mod costs before you add it. A GitHub Action keeps popular mods (ACE, RHS, GRS, BWMod, ...) measured after each update; every run is reviewed before it is filed.

**Privacy**
Muninn removes player names, IDs, IP addresses and passwords from everything it writes and shortens paths; findings.json is meant to be shared. Huginn's client data carries no names, and admins can switch it off.
