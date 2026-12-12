# Workshop material for Huginn

| File | Use |
| --- | --- |
| `thumbnail.png` | Workbench project thumbnail (Project Settings), 512x512, raven only |
| `preview.png` | Workshop preview image (thumbnail), 1920x1080, under the 2 MB limit |
| `features.png` | what Huginn (on the server) and Muninn (in the browser) do, two columns |
| `script-budget.png` | screenshot: the Script budget tab on a real 146-mod log (`src/budget.html`, cut from the page) |
| `muninn-charts.png` | screenshot: the Charts tab on a real 12 h session (146 mods, no Huginn; numbers only; `src/charts.html`) |
| `muninn-report.png` | screenshot: excerpts of the report of that session (performance, errors while loading files) |
| `Huginn.en.txt`, `Huginn.de.txt` | title, summary (max. 200 characters in the publish dialog) and description |
| `changenote.txt` | changenote of the latest Workshop upload (version line, tagged lines, full changelog last) |

The two drawn images come from `src/*.html` (raven in `src/raven.svg`, font JetBrains Mono from
`muninn/internal/chart/`). Render them again with:

```
cd docs/workshop/src
for f in preview features; do
  brave --headless=new --hide-scrollbars --allow-file-access-from-files --window-size=1920,1080 \
    --screenshot=../$f.png "file://$PWD/$f.html"
done
```

`thumbnail.html` the same way with `--window-size=512,512`; `report.html` holds the report excerpt (rebuilt by hand
from a report.txt: check it for player names first).

`budget.html` and `charts.html` frame cut-outs of the page (`src/budget-shot.png`, `src/charts-shot.png`), taken with
headless Brave from https://ravens-arma.github.io/ravens/ with a real log picked (it stays in the browser); the cut-outs
show mod names and numbers only, check for player names before replacing them.
