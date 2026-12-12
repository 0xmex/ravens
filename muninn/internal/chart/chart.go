// Package chart writes chart.html: the timeline charts of the web page as one file that opens offline in any
// browser (muninn -chart). The chart code (chart.js, chart.css) is the same the web page uses; tools/build-web.sh
// copies it into the site.
package chart

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"io"
	"strings"

	"github.com/ravens-arma/ravens/muninn/internal/report"
)

//go:embed chart.js
var script string

//go:embed chart.css
var style string

// The font goes in as data: chart.html loads nothing. JetBrains Mono, SIL Open Font License 1.1
// (OFL-JetBrainsMono.txt), cut to the characters the charts use.
//
//go:embed JetBrainsMono-Regular.woff2
var fontRegular []byte

//go:embed JetBrainsMono-Bold.woff2
var fontBold []byte

// fontFaces declares the embedded font for chart.html.
func fontFaces() string {
	face := func(weight string, b []byte) string {
		return `@font-face { font-family: "JetBrains Mono"; font-style: normal; font-weight: ` + weight +
			`; src: url("data:font/woff2;base64,` + base64.StdEncoding.EncodeToString(b) + `") format("woff2"); }` + "\n"
	}
	return "/* JetBrains Mono: Copyright 2020 The JetBrains Mono Project Authors, SIL Open Font License 1.1 */\n" +
		face("100 500", fontRegular) + face("600 900", fontBold)
}

// The page loads nothing: the content security policy allows only its own inline script and style.
var page = template.Must(template.New("chart").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; font-src data:; base-uri 'none'; form-action 'none'">
<title>Muninn charts – {{.Log}}</title>
<style>
body { margin: 0 auto; max-width: 96rem; padding: 1rem 1.25rem 3rem; font: 14px/1.5 "JetBrains Mono", ui-monospace, "Cascadia Mono", "SF Mono", Menlo, Consolas, "DejaVu Sans Mono", monospace; }
@media (prefers-color-scheme: dark) { body { background: #0b0b0b; color: #efefef; } }
h1 { font-size: 1.3rem; margin: 0 0 .25rem; }
.meta { color: #888; margin: 0 0 .75rem; }
{{.Fonts}}
{{.Style}}
</style>
</head>
<body>
<h1>Muninn charts{{if .Server}} – {{.Server}}{{end}}</h1>
<p class="meta">{{.Log}} · Muninn {{.Version}} · times are the server's clock</p>
<div id="chart"></div>
<script type="application/json" id="timeline">{{.Data}}</script>
<script>
{{.Script}}
RavensChart.render(document.getElementById("chart"), JSON.parse(document.getElementById("timeline").textContent), {colors: {{.Colors}}});
</script>
</body>
</html>
`))

// Write writes chart.html for one analysed session, with the default impact colours.
func Write(w io.Writer, a *report.Analysis) error { return WriteColors(w, a, "") }

// WriteColors writes chart.html with the impact colours: "rg" (red to green, the default) or "cb" (colour-blind
// safe). The reader can still switch them on the page.
func WriteColors(w io.Writer, a *report.Analysis, colors string) error {
	if colors != "cb" {
		colors = "rg"
	}
	tl := a.Timeline()
	b, err := json.Marshal(tl)
	if err != nil {
		return err
	}
	log, server := "console.log", ""
	if tl != nil {
		log, server = tl.Log, tl.Server
	}
	// JSON inside <script>: "</" must not end the element.
	data := strings.ReplaceAll(string(b), "</", `<\/`)
	return page.Execute(w, map[string]any{
		"Log":     log,
		"Server":  server,
		"Version": report.Version,
		"Fonts":   template.CSS(fontFaces()),
		"Style":   template.CSS(style),
		"Script":  template.JS(script),
		"Data":    template.JS(data),
		"Colors":  colors,
	})
}
