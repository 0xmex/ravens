// Package modperf reads the performance lines that other mods write into console.log. They are a second source
// when the server runs without -logStats, and some mods report their own slow work.
//
// Formats, taken from the mods' scripts (6 December 2026):
//
//   - ServerPerformanceByCryneX 6.3.1 (Scripts/Game/Performance/CRXSP_Diagnostics.c:97-102), every heartbeat:
//     "[SERVER PERF] Heartbeat: ACTIVE | scans=N | players=N | trackedLoot=N | lootDeleted=N", then
//     "[SERVER PERF] Health: lastFPS~F | baselineFPS~F | alerts=N | dynamicEntities=N".
//     lastFPS is frames over wall-clock time over one sample window of a few seconds
//     (CRXSP_ServerHealthMonitor.c:96-108), not the engine's own FPS counter.
//   - Its alerts (CRXSP_ServerHealthMonitor.c:219-251), three lines:
//     "[SERVER PERF HEALTH] WARNING|CRITICAL | Alert #N | estimatedFPS~F | baselineFPS~F | frameMs=F",
//     "[SERVER PERF HEALTH] baselineRatio=F | players=N | dynamicEntities=N | entityDelta=N | vehicles=N",
//     "[SERVER PERF HEALTH] trackedLoot=N | cause=X | evidence=text".
//   - Kova x ATAK (several files, e.g. GAZ_PlayerStoreComponent.c:320), when its own work is over budget:
//     "[GAZ_ATAK][health] player-store write 27ms (budget 20ms) — disk-write hitch on the server frame".
//   - BetterViewDistance, without a network limit (first live log, 5 December 2026):
//     "... unlimited BVD character holds after possession (no BVD visibility/network limit declared). ...".
package modperf

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logfile"
)

// Mod names as the report shows them.
const (
	CryneX = "ServerPerformanceByCryneX"
	ATAK   = "Kova x ATAK"
	BVD    = "BetterViewDistance"
)

// Health is one CryneX health line.
type Health struct {
	Time        time.Time // zero without timestamps
	LineNo      int
	FPS         float64 // lastFPS: estimate over one sample window
	BaselineFPS float64
	Alerts      int
	Entities    int // dynamic entities from CryneX's last world scan
	Players     int // from the heartbeat line before it, -1 if missing
}

// Alert is one CryneX alert.
type Alert struct {
	Time        time.Time
	LineNo      int
	Critical    bool
	FPS         float64
	BaselineFPS float64
	FrameMs     float64
	Players     int
	Entities    int
	EntityDelta int
	Vehicles    int
	Cause       string
}

// Budget is one kind of work a mod reports as over its budget.
type Budget struct {
	Mod      string
	What     string  // e.g. "player-store write"
	Count    int     //
	MaxMs    float64 // 0 if the line has no time (bytes, job counts)
	BudgetMs float64
	First    int      // line of the first report
	Example  string   // the first report's text
	Reports  []Report // each report, up to maxReports
}

// Report is one over-budget line.
type Report struct {
	Time   time.Time // zero without timestamps
	LineNo int
	Ms     float64 // 0 if the line has no time
}

// maxReports is the most reports kept per kind of work (for the timeline); Count goes on.
const maxReports = 2000

// Summary is what a log held.
type Summary struct {
	Health  []Health
	Alerts  []Alert
	Budgets []Budget // in order of their first report
	// BVDUnlimited counts BetterViewDistance's warnings that no network limit is configured; BVDLine is the first.
	BVDUnlimited int
	BVDLine      int
}

// Collector gathers the lines of one log.
type Collector struct {
	sum       Summary
	players   int // from the last heartbeat, -1 if none since the last health line
	alertTail int // continuation lines still expected for the last alert
	budgets   map[string]int
}

// NewCollector returns an empty collector.
func NewCollector() *Collector { return &Collector{players: -1, budgets: map[string]int{}} }

var (
	atakRe   = regexp.MustCompile(`^\[GAZ_ATAK\]\[health\] (.+)$`)
	atakMsRe = regexp.MustCompile(`(\d+(?:\.\d+)?)ms\b.*?\(budget (\d+(?:\.\d+)?)ms\)`)
	firstNum = regexp.MustCompile(`\d`)
)

// Add reads one log entry.
func (c *Collector) Add(e logfile.Entry) {
	t := strings.TrimSpace(e.Text)
	if !strings.HasPrefix(t, "[") && !strings.Contains(t, "BVD") {
		return
	}
	var at time.Time
	if e.HasTime {
		at = e.Time
	}
	switch {
	case strings.HasPrefix(t, "[SERVER PERF] Heartbeat:"):
		if v, ok := fields(t)["players"]; ok {
			c.players = atoi(v)
		}
	case strings.HasPrefix(t, "[SERVER PERF] Health:"):
		f := fields(t)
		h := Health{Time: at, LineNo: e.LineNo, FPS: atof(f["lastFPS"]), BaselineFPS: atof(f["baselineFPS"]),
			Alerts: atoi(f["alerts"]), Entities: atoi(f["dynamicEntities"]), Players: c.players}
		c.players = -1
		if h.FPS > 0 { // 0 until the monitor has its first sample
			c.sum.Health = append(c.sum.Health, h)
		}
	case strings.HasPrefix(t, "[SERVER PERF HEALTH] WARNING |"), strings.HasPrefix(t, "[SERVER PERF HEALTH] CRITICAL |"):
		f := fields(t)
		c.sum.Alerts = append(c.sum.Alerts, Alert{Time: at, LineNo: e.LineNo,
			Critical: strings.HasPrefix(t, "[SERVER PERF HEALTH] CRITICAL"),
			FPS:      atof(f["estimatedFPS"]), BaselineFPS: atof(f["baselineFPS"]), FrameMs: atof(f["frameMs"]),
			Players: -1, Entities: -1})
		c.alertTail = 2
	case c.alertTail > 0 && strings.HasPrefix(t, "[SERVER PERF HEALTH] baselineRatio="):
		a := &c.sum.Alerts[len(c.sum.Alerts)-1]
		f := fields(t)
		a.Players, a.Entities = atoi(f["players"]), atoi(f["dynamicEntities"])
		a.EntityDelta, a.Vehicles = atoi(f["entityDelta"]), atoi(f["vehicles"])
		c.alertTail--
	case c.alertTail > 0 && strings.HasPrefix(t, "[SERVER PERF HEALTH] trackedLoot="):
		c.sum.Alerts[len(c.sum.Alerts)-1].Cause = fields(t)["cause"]
		c.alertTail = 0
	case strings.HasPrefix(t, "[GAZ_ATAK][health] "):
		c.budget(ATAK, atakRe.FindStringSubmatch(t)[1], e.LineNo, at)
	case strings.Contains(t, "unlimited BVD character holds"):
		if c.sum.BVDUnlimited == 0 {
			c.sum.BVDLine = e.LineNo
		}
		c.sum.BVDUnlimited++
	}
}

// budget records one over-budget report: what is the text before the first number.
func (c *Collector) budget(mod, text string, line int, at time.Time) {
	what := text
	if loc := firstNum.FindStringIndex(text); loc != nil {
		what = text[:loc[0]]
	}
	what = strings.TrimSuffix(strings.TrimSpace(what), " took")
	key := mod + "\x00" + what
	i, ok := c.budgets[key]
	if !ok {
		i = len(c.sum.Budgets)
		c.budgets[key] = i
		c.sum.Budgets = append(c.sum.Budgets, Budget{Mod: mod, What: what, First: line, Example: text})
	}
	b := &c.sum.Budgets[i]
	b.Count++
	r := Report{Time: at, LineNo: line}
	if m := atakMsRe.FindStringSubmatch(text); m != nil {
		r.Ms = atof(m[1])
		b.MaxMs = max(b.MaxMs, r.Ms)
		b.BudgetMs = atof(m[2])
	}
	if len(b.Reports) < maxReports {
		b.Reports = append(b.Reports, r)
	}
}

// Summary returns what was read.
func (c *Collector) Summary() Summary {
	if c == nil {
		return Summary{}
	}
	return c.sum
}

// fields reads "a=1 | b~2.5 | c=x" (the first part may be a label without a value).
func fields(text string) map[string]string {
	if i := strings.Index(text, "] "); i >= 0 {
		text = text[i+2:]
	}
	if i := strings.Index(text, ": "); i >= 0 && !strings.ContainsAny(text[:i], "=~|") {
		text = text[i+2:] // "Health: lastFPS~..."
	}
	f := map[string]string{}
	for _, part := range strings.Split(text, " | ") {
		if i := strings.IndexAny(part, "=~"); i > 0 {
			f[strings.TrimSpace(part[:i])] = strings.TrimSpace(part[i+1:])
		}
	}
	return f
}

func atof(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}

func atoi(s string) int {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return v
}
