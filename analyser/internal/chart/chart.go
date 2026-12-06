// Package chart writes chart.html: the timeline charts of the web page as one file that opens offline in any
// browser (muninn -chart). The chart code (chart.js, chart.css) is the same the web page uses; tools/build-web.sh
// copies it into the site.
package chart

import (
	_ "embed"
	"encoding/json"
	"html/template"
	"io"
	"strings"

	"github.com/0xmex/ravens/analyser/internal/report"
)

//go:embed chart.js
var script string

//go:embed chart.css
var style string

// The page loads nothing: the content security policy allows only its own inline script and style.
var page = template.Must(template.New("chart").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'">
<title>Muninn charts – {{.Log}}</title>
<style>
body { margin: 0 auto; max-width: 96rem; padding: 1rem 1.25rem 3rem; font: 14px/1.5 "Inter", "Segoe UI", "SF Pro Text", -apple-system, "Helvetica Neue", "Noto Sans", Roboto, Cantarell, "Ubuntu", "Liberation Sans", "DejaVu Sans", Arial, sans-serif; }
@media (prefers-color-scheme: dark) { body { background: #0b0b0b; color: #efefef; } }
h1 { font-size: 1.3rem; margin: 0 0 .25rem; }
.meta { color: #888; margin: 0 0 .75rem; }
{{.Style}}
</style>
</head>
<body>
<h1>Muninn charts</h1>
<p class="meta">{{.Log}} · Muninn {{.Version}} · times are the server's clock</p>
<div id="chart"></div>
<script type="application/json" id="timeline">{{.Data}}</script>
<script>
{{.Script}}
RavensChart.render(document.getElementById("chart"), JSON.parse(document.getElementById("timeline").textContent));
</script>
</body>
</html>
`))

// Write writes chart.html for one analysed session.
func Write(w io.Writer, a *report.Analysis) error {
	tl := a.Timeline()
	b, err := json.Marshal(tl)
	if err != nil {
		return err
	}
	log := "console.log"
	if tl != nil {
		log = tl.Log
	}
	// JSON inside <script>: "</" must not end the element.
	data := strings.ReplaceAll(string(b), "</", `<\/`)
	return page.Execute(w, map[string]any{
		"Log":     log,
		"Version": report.Version,
		"Style":   template.CSS(style),
		"Script":  template.JS(script),
		"Data":    template.JS(data),
	})
}
