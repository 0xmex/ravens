# Workshop material for Huginn

| File | Use |
| --- | --- |
| `thumbnail.png` | Workbench project thumbnail (Project Settings), 512x512, raven only |
| `thumbnail.png` | Workbench project thumbnail (Project Settings), 512x512, raven only |
| `preview.png` | Workshop preview image (thumbnail), 1920x1080, under the 2 MB limit |
| `features.png` | screenshot: what Huginn does |
| `muninn-charts.png` | screenshot: Muninn's charts on a real 15 h session (149 mods, no Huginn; numbers only) |
| `muninn-report.png` | screenshot: excerpts of the report of that session (performance, errors while loading files) |
| `Huginn.en.txt`, `Huginn.de.txt` | title, summary (max. 1024 characters) and description |

The two drawn images come from `src/*.html` (raven in `src/raven.svg`, font JetBrains Mono from
`analyser/internal/chart/`). Render them again with:

```
cd docs/workshop/src
for f in preview features; do
  brave --headless=new --hide-scrollbars --allow-file-access-from-files --window-size=1920,1080 \
    --screenshot=../$f.png "file://$PWD/$f.html"
done
```

`thumbnail.html` the same way with `--window-size=512,512`; `report.html` holds the report excerpt (rebuilt by hand
from a report.txt: check it for player names first).
