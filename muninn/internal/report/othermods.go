package report

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logstats"
	"github.com/ravens-arma/ravens/muninn/internal/modperf"
)

const (
	timelineRows = 16 // most rows of the CryneX timeline
	worstAlerts  = 5  // lowest CryneX alerts in the text report
)

// crynexSamples turns CryneX's health lines into stats samples (frame time = 1000 / FPS, dynamic entities,
// players), so that the -logStats summary (FPS, interval, entity load) works on them too.
func crynexSamples(hs []modperf.Health) []logstats.Sample {
	out := make([]logstats.Sample, 0, len(hs))
	for _, h := range hs {
		s := logstats.Sample{Time: h.Time, LineNo: h.LineNo, FPS: h.FPS, FrameAvg: 1000 / h.FPS, StreamDynamic: h.Entities}
		s.Players = max(h.Players, 0)
		out = append(out, s)
	}
	return out
}

// timelineStep picks a bucket length so that the session fits into timelineRows rows.
func timelineStep(span time.Duration) time.Duration {
	for _, d := range []time.Duration{10 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour} {
		if span/d < timelineRows {
			return d
		}
	}
	return 8 * time.Hour
}

// timeRow is one row of the CryneX timeline.
type timeRow struct {
	Start    time.Time
	FPS      float64 // median of the bucket
	Entities int     // last value of the bucket
	Players  int     // highest value of the bucket, -1 if unknown
}

func crynexTimeline(hs []modperf.Health) []timeRow {
	if len(hs) < 2 || hs[0].Time.IsZero() {
		return nil
	}
	step := timelineStep(hs[len(hs)-1].Time.Sub(hs[0].Time))
	var rows []timeRow
	var fps []float64
	flush := func() {
		if len(fps) > 0 {
			sort.Float64s(fps)
			rows[len(rows)-1].FPS = logstats.Percentile(fps, 50)
			fps = nil
		}
	}
	for _, h := range hs {
		if h.Time.IsZero() {
			continue
		}
		start := h.Time.Truncate(step)
		if len(rows) == 0 || !rows[len(rows)-1].Start.Equal(start) {
			flush()
			rows = append(rows, timeRow{Start: start, Players: -1})
		}
		r := &rows[len(rows)-1]
		fps = append(fps, h.FPS)
		r.Entities = h.Entities
		r.Players = max(r.Players, h.Players)
	}
	flush()
	return rows
}

// lowestAlerts returns up to n alerts, lowest FPS first.
func lowestAlerts(as []modperf.Alert, n int) []modperf.Alert {
	s := append([]modperf.Alert(nil), as...)
	sort.SliceStable(s, func(i, j int) bool { return s[i].FPS < s[j].FPS })
	return s[:min(n, len(s))]
}

func critical(as []modperf.Alert) int {
	n := 0
	for _, a := range as {
		if a.Critical {
			n++
		}
	}
	return n
}

func alertText(a modperf.Alert, multiDay bool) string {
	when := "--"
	if !a.Time.IsZero() {
		when = clock(a.Time, multiDay)
	}
	sev := "warning"
	if a.Critical {
		sev = "critical"
	}
	t := fmt.Sprintf("%s  %-8s  FPS %5.1f (baseline %.1f)  frame %.1f ms", when, sev, a.FPS, a.BaselineFPS, a.FrameMs)
	if a.Players >= 0 {
		t += fmt.Sprintf("  players %d", a.Players)
	}
	if a.Entities >= 0 {
		t += fmt.Sprintf("  entities %d (%+d)", a.Entities, a.EntityDelta)
	}
	if a.Cause != "" {
		t += "  " + a.Cause
	}
	return t
}

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

// clock is a time to the minute (alerts and timeline rows are minutes apart).
func clock(t time.Time, withDate bool) string {
	if withDate {
		return t.Format("2006-01-02 15:04")
	}
	return t.Format("15:04")
}

func budgetText(b modperf.Budget) string {
	t := fmt.Sprintf("%s: %s, %s", b.Mod, b.What, times(b.Count))
	if b.MaxMs > 0 {
		t += fmt.Sprintf(", up to %.0f ms (its budget %.0f ms)", b.MaxMs, b.BudgetMs)
	}
	return t
}

// printOtherMods prints what other mods measured and reported.
func (a *Analysis) printOtherMods(p func(string, ...any)) {
	m, cx := a.mods, a.cx
	multiDay := !cx.First.IsZero() && cx.First.YearDay() != cx.Last.YearDay()
	if len(m.Health) > 0 || len(m.Alerts) > 0 {
		p("")
		p("SERVER PERFORMANCE (%s)", modperf.CryneX)
		if cx.Count > 0 {
			if !cx.First.IsZero() {
				p("  range        %s - %s (%s), %d values, one every %s", clock(cx.First, multiDay), clock(cx.Last, multiDay),
					cx.Last.Sub(cx.First).Round(time.Second), cx.Count, cx.Interval.Round(time.Second))
			} else {
				p("  values       %d (no timestamps)", cx.Count)
			}
			fps := fmt.Sprintf("  FPS          min %.1f, median %.1f, mean %.1f", cx.FPSMin, cx.FPSMedian, cx.FPSMean)
			if c := a.s.maxFPS(); c > 0 {
				fps += fmt.Sprintf(" (cap %.0f)", c)
			}
			p("%s", fps)
			p("               each value is the mod's estimate over a few seconds, not a frame time; frame times and")
			p("               hitches need -logStats")
			if cx.MaxPlayers > 0 {
				p("  peak load    players %d", cx.MaxPlayers)
			}
			hs := m.Health
			p("  entities     dynamic %d - %d (first %d, last %d)", cx.EntitiesMin, cx.EntitiesMax, hs[0].Entities, hs[len(hs)-1].Entities)
			if cx.Load.Valid {
				p("  entity load  %+.2f ms frame time (1000 / FPS) per 1000 dynamic entities (r = %.2f%s)",
					cx.Load.MsPer1000, cx.Load.R, strength(cx.Load.R))
			}
			if rows := crynexTimeline(hs); len(rows) > 1 {
				p("  timeline     (per %.0f min: median FPS, dynamic entities at the end, most players)", timelineStep(cx.Last.Sub(cx.First)).Minutes())
				for _, r := range rows {
					pl := "--"
					if r.Players >= 0 {
						pl = fmt.Sprint(r.Players)
					}
					p("    %s  FPS %6.1f  entities %6d  players %s", clock(r.Start, multiDay), r.FPS, r.Entities, pl)
				}
			}
		}
		if len(m.Alerts) > 0 {
			p("  alerts       %d (%d critical), lowest FPS first:", len(m.Alerts), critical(m.Alerts))
			for _, al := range lowestAlerts(m.Alerts, worstAlerts) {
				p("    %s", alertText(al, multiDay))
			}
		}
	}
	if len(m.Budgets) > 0 || m.BVDUnlimited > 0 {
		p("")
		p("OTHER MODS' REPORTS")
		for _, b := range m.Budgets {
			p("  over budget  %s (first at line %d)", budgetText(b), b.First)
		}
		if m.BVDUnlimited > 0 {
			p("  ! %s runs without a network limit for its character holds (%s, first at line %d)", modperf.BVD,
				times(m.BVDUnlimited), m.BVDLine)
		}
	}
}

// jsonOtherMods is the other mods' measurements in findings.json.
type jsonOtherMods struct {
	CryneX     *jsonCryneX  `json:"server_performance_by_crynex,omitempty"`
	OverBudget []jsonBudget `json:"over_budget,omitempty"`
	BVDNoLimit int          `json:"bvd_unlimited_warnings,omitempty"`
}

type jsonCryneX struct {
	Values     int                `json:"values"`
	IntervalS  float64            `json:"interval_s,omitempty"`
	FPS        map[string]float64 `json:"fps,omitempty"` // the mod's estimate over a few seconds per value
	PlayersMax int                `json:"players_max,omitempty"`
	Entities   map[string]int     `json:"dynamic_entities,omitempty"`
	EntityLoad *jsonLoad          `json:"entity_load,omitempty"`
	Timeline   []jsonTimeRow      `json:"timeline,omitempty"`
	Alerts     int                `json:"alerts"`
	Critical   int                `json:"alerts_critical"`
	Lowest     []jsonAlert        `json:"lowest_alerts,omitempty"`
}

type jsonLoad struct {
	MsPer1000 float64 `json:"ms_per_1000"`
	R         float64 `json:"r"`
}

type jsonTimeRow struct {
	Time     string  `json:"time"`
	FPS      float64 `json:"fps_median"`
	Entities int     `json:"dynamic_entities"`
	Players  *int    `json:"players_max,omitempty"`
}

type jsonAlert struct {
	Time     string  `json:"time,omitempty"`
	Line     int     `json:"line"`
	Critical bool    `json:"critical,omitempty"`
	FPS      float64 `json:"fps"`
	Baseline float64 `json:"baseline_fps"`
	FrameMs  float64 `json:"frame_ms"`
	Players  *int    `json:"players,omitempty"`
	Entities *int    `json:"dynamic_entities,omitempty"`
	Cause    string  `json:"cause,omitempty"`
}

type jsonBudget struct {
	Mod      string  `json:"mod"`
	What     string  `json:"what"`
	Count    int     `json:"count"`
	MaxMs    float64 `json:"max_ms,omitempty"`
	BudgetMs float64 `json:"budget_ms,omitempty"`
	Line     int     `json:"first_line"`
}

func intPtr(n int) *int {
	if n < 0 {
		return nil
	}
	return &n
}

func (a *Analysis) jsonOtherMods() *jsonOtherMods {
	m, cx := a.mods, a.cx
	if len(m.Health) == 0 && len(m.Alerts) == 0 && len(m.Budgets) == 0 && m.BVDUnlimited == 0 {
		return nil
	}
	j := &jsonOtherMods{BVDNoLimit: m.BVDUnlimited}
	if len(m.Health) > 0 || len(m.Alerts) > 0 {
		c := &jsonCryneX{Values: cx.Count, Alerts: len(m.Alerts), Critical: critical(m.Alerts)}
		if cx.Count > 0 {
			hs := m.Health
			c.IntervalS = r1(cx.Interval.Seconds())
			c.FPS = map[string]float64{"min": r1(cx.FPSMin), "median": r1(cx.FPSMedian), "mean": r1(cx.FPSMean)}
			c.PlayersMax = cx.MaxPlayers
			c.Entities = map[string]int{"first": hs[0].Entities, "last": hs[len(hs)-1].Entities, "min": cx.EntitiesMin, "max": cx.EntitiesMax}
			if cx.Load.Valid {
				c.EntityLoad = &jsonLoad{r2(cx.Load.MsPer1000), r2(cx.Load.R)}
			}
			for _, r := range crynexTimeline(hs) {
				c.Timeline = append(c.Timeline, jsonTimeRow{Time: a.jsonTime(r.Start), FPS: r1(r.FPS), Entities: r.Entities, Players: intPtr(r.Players)})
			}
		}
		for _, al := range lowestAlerts(m.Alerts, a.opts.Intervals) {
			c.Lowest = append(c.Lowest, jsonAlert{Time: a.jsonTime(al.Time), Line: al.LineNo, Critical: al.Critical,
				FPS: r1(al.FPS), Baseline: r1(al.BaselineFPS), FrameMs: r1(al.FrameMs), Players: intPtr(al.Players),
				Entities: intPtr(al.Entities), Cause: al.Cause})
		}
		j.CryneX = c
	}
	for _, b := range m.Budgets {
		j.OverBudget = append(j.OverBudget, jsonBudget{b.Mod, b.What, b.Count, b.MaxMs, b.BudgetMs, b.First})
	}
	return j
}

// otherModFindings are the findings from other mods' lines.
func (a *Analysis) otherModFindings() []Finding {
	m, cx := a.mods, a.cx
	var out []Finding
	if a.sum.Count == 0 && cx.Count > 0 {
		out = append(out, Finding{ID: "fps_from_other_mod", Severity: "info",
			Text: fmt.Sprintf("without -logStats lines the FPS comes from %s's estimates: %d values, median %.1f, min %.1f",
				modperf.CryneX, cx.Count, cx.FPSMedian, cx.FPSMin)})
		if cx.Load.Valid && cx.Load.R >= loadMinR {
			out = append(out, Finding{ID: "entity_load", Severity: "info",
				Text: fmt.Sprintf("the frame time (1000 / FPS of %s) rises by %.2f ms per 1000 dynamic entities (r = %.2f), entities went from %d to %d",
					modperf.CryneX, cx.Load.MsPer1000, cx.Load.R, cx.EntitiesMin, cx.EntitiesMax)})
		}
	}
	if len(m.Alerts) > 0 {
		f := Finding{ID: "other_mod_alerts", Severity: "warning",
			Text: fmt.Sprintf("%s raised %d FPS alerts (%d critical)", modperf.CryneX, len(m.Alerts), critical(m.Alerts))}
		for _, al := range lowestAlerts(m.Alerts, 3) {
			f.Evidence = append(f.Evidence, fmt.Sprintf("line %d: %s", al.LineNo, strings.Join(strings.Fields(alertText(al, true)), " ")))
		}
		out = append(out, f)
	}
	hours := a.sessionHours()
	for _, b := range m.Budgets {
		f := Finding{ID: "mod_over_budget", Severity: "warning",
			Text:     "the mod reports its own work as over budget: " + budgetText(b),
			Evidence: []string{fmt.Sprintf("line %d: %s", b.First, short(b.Example))}}
		if hours > 0 {
			// Weight (Ben, 7 December 2026): an AI read "2 times in 15 h" as a cause of noticeable hitches and invented
			// settings to change. Rare reports are context, frequent ones are worth checking.
			rate := float64(b.Count) / hours
			if rate < overBudgetPerHour {
				f.Severity = "info"
				f.Text += fmt.Sprintf(" in %.1f h of session: rare, each one a single slow frame, negligible", hours)
			} else {
				f.Text += fmt.Sprintf(" in %.1f h of session, %.1f per hour", hours, rate)
			}
		}
		out = append(out, f)
	}
	if m.BVDUnlimited > 0 {
		out = append(out, Finding{ID: "bvd_no_network_limit", Severity: "warning",
			Text: fmt.Sprintf("%s runs without a network limit, so its character holds are not bounded on the server (%s); the mod points to its server config for a limit",
				modperf.BVD, times(m.BVDUnlimited)),
			Evidence: []string{fmt.Sprintf("line %d", m.BVDLine)}})
	}
	return out
}

// overBudgetPerHour is the rate of a mod's over-budget reports from which they are a warning; below it they are
// rare single slow frames (info).
const overBudgetPerHour = 1.0

// sessionHours is the length of the session in hours from the -logStats lines, else from CryneX's values; 0 when
// the log has no timestamps.
func (a *Analysis) sessionHours() float64 {
	if !a.sum.First.IsZero() && a.sum.Last.After(a.sum.First) {
		return a.sum.Last.Sub(a.sum.First).Hours()
	}
	if !a.cx.First.IsZero() && a.cx.Last.After(a.cx.First) {
		return a.cx.Last.Sub(a.cx.First).Hours()
	}
	return 0
}

// peakShare is the share of the session's peak player count from which a CryneX value counts as "at load".
const peakShare = 0.75

// cxFigures are CryneX figures for compare: the 10th percentile of the FPS and the median FPS while at least
// peakShare of the session's peak players were on (FPS falls with players, so evenings compare at their busy time).
type cxFigures struct {
	P10, AtLoad float64
	AtLoadN     int
	Alerts      int
	OverBudget  int // over-budget reports of all mods
}

func crynexFigures(m modperf.Summary, cx logstats.Summary) cxFigures {
	var f cxFigures
	f.Alerts = len(m.Alerts)
	for _, b := range m.Budgets {
		f.OverBudget += b.Count
	}
	var all, busy []float64
	for _, h := range m.Health {
		all = append(all, h.FPS)
		if cx.MaxPlayers > 0 && float64(h.Players) >= peakShare*float64(cx.MaxPlayers) {
			busy = append(busy, h.FPS)
		}
	}
	sort.Float64s(all)
	sort.Float64s(busy)
	f.P10 = logstats.Percentile(all, 10)
	f.AtLoad, f.AtLoadN = logstats.Percentile(busy, 50), len(busy)
	return f
}

// fpsChange is like change, for FPS (higher is better, no unit).
func fpsChange(a, b float64) string {
	if a == 0 {
		return fmt.Sprintf("%.1f -> %.1f", a, b)
	}
	return fmt.Sprintf("%.1f -> %.1f (%+.0f%%)", a, b, (b-a)/a*100)
}

// printCompareCryneX prints the CryneX table of compare; rows without CryneX values get a dash line.
func printCompareCryneX(p func(string, ...any), mods []modperf.Summary, cxs []logstats.Summary) {
	p("")
	p("FPS ESTIMATES (%s: FPS over a few seconds, one value every few minutes)", modperf.CryneX)
	p("  %-4s %7s %8s %8s %8s %8s %7s %9s %12s %7s %12s", "", "values", "FPS med", "FPS p10", "FPS min",
		"at load", "players", "entities", "ms/1000 ent", "alerts", "over budget")
	for i, cx := range cxs {
		if cx.Count == 0 {
			p("  #%-3d no %s values", i+1, modperf.CryneX)
			continue
		}
		f := crynexFigures(mods[i], cx)
		load := "--"
		if cx.Load.Valid {
			load = fmt.Sprintf("%+.2f", cx.Load.MsPer1000)
		}
		atLoad := "--"
		if f.AtLoadN > 0 {
			atLoad = fmt.Sprintf("%.1f", f.AtLoad)
		}
		p("  #%-3d %7d %8.1f %8.1f %8.1f %8s %7d %9d %12s %7d %12d", i+1, cx.Count, cx.FPSMedian, f.P10, cx.FPSMin,
			atLoad, cx.MaxPlayers, cx.EntitiesMax, load, f.Alerts, f.OverBudget)
	}
	p("  at load: median FPS while at least %.0f%% of the session's peak players were on", peakShare*100)
}

// cryneXChange describes the change of the CryneX figures against the baseline, "" if one side has none.
func cryneXChange(baseM, m modperf.Summary, base, cx logstats.Summary) []string {
	if base.Count == 0 || cx.Count == 0 {
		return nil
	}
	fb, f := crynexFigures(baseM, base), crynexFigures(m, cx)
	out := []string{fmt.Sprintf("FPS (%s) median %s, p10 %s", modperf.CryneX, fpsChange(base.FPSMedian, cx.FPSMedian), fpsChange(fb.P10, f.P10))}
	if fb.AtLoadN > 0 && f.AtLoadN > 0 {
		out[0] += ", at load " + fpsChange(fb.AtLoad, f.AtLoad)
	}
	out = append(out, fmt.Sprintf("entities max %d -> %d", base.EntitiesMax, cx.EntitiesMax))
	if differs(base.MaxPlayers, cx.MaxPlayers) {
		out = append(out, fmt.Sprintf("! load differs (players %d vs %d), compare with care", base.MaxPlayers, cx.MaxPlayers))
	}
	if base.Count < 30 || cx.Count < 30 {
		out = append(out, fmt.Sprintf("! fewer than 30 %s values on one side, the figures are rough", modperf.CryneX))
	}
	return out
}
