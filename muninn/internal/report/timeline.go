package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/huginn"
	"github.com/ravens-arma/ravens/muninn/internal/logmsg"
	"github.com/ravens-arma/ravens/muninn/internal/nearby"

	"github.com/ravens-arma/ravens/muninn/internal/logstats"
)

// TimelineVersion is the format version of the timeline data (the charts of the web page and chart.html).
const TimelineVersion = 1

// maxPoints is the most points a series keeps; longer ones are cut into buckets that keep their lowest and
// highest value, so spikes stay visible.
const maxPoints = 3000

// Timeline is everything with a time in one session, for charts on a common time axis. Times are milliseconds of
// the server's clock as if it were UTC (the log's own clock, whatever the zone of the viewer).
type Timeline struct {
	Version int       `json:"version"`
	Muninn  string    `json:"muninn"`
	Log     string    `json:"log"`
	Server  string    `json:"server,omitempty"` // the server's name from Huginn, for the page's heading
	Start   int64     `json:"start"`
	End     int64     `json:"end"`
	Series  []TSeries `json:"series"`
	Events  []TEvent  `json:"events"`
	Charts  []TChart  `json:"charts"`
	Notes   []string  `json:"notes,omitempty"`
	Impact  *TImpact  `json:"impact,omitempty"` // the impact on players, drawn as the background of Bands' charts
}

// TImpact is the impact on players per stretch of time (see impact.go): the background of the charts in Bands.
type TImpact struct {
	Levels    []string `json:"levels"`    // the legend's words, by level
	Bands     []string `json:"bands"`     // chart IDs that get the background
	Estimated bool     `json:"estimated"` // from -logStats averages, not Huginn's frame times
	// Lines are the frame-time thresholds drawn as dashed lines in the frame chart, in ms, with their labels.
	Lines  []TLine `json:"lines"`
	Spans  []TSpan `json:"spans"`
	Weight string  `json:"weight"` // how the impact is computed, for the legend's note
}

// TLine is a labelled threshold.
type TLine struct {
	Ms    float64 `json:"ms"`
	Label string  `json:"label"`
}

// TSpan is one stretch: start and end (ms), impact in percent, level, and the values for the tooltip (World 0 and
// AI -1 when unknown).
type TSpan struct {
	S       int64   `json:"s"`
	E       int64   `json:"e"`
	Impact  float64 `json:"impact"`
	Level   int     `json:"level"`
	World   float64 `json:"world,omitempty"`
	FPS     float64 `json:"fps"`
	WorstMs float64 `json:"worst_ms"`
	AI      int     `json:"ai"`
}

// TChart is one panel: series of the same unit on one axis.
type TChart struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Unit  string `json:"unit"`
}

// TSeries is one line in a chart.
type TSeries struct {
	ID     string       `json:"id"`
	Chart  string       `json:"chart"`
	Label  string       `json:"label"`
	Source string       `json:"source"` // logStats, CryneX, Huginn, log
	Step   bool         `json:"step,omitempty"`
	Group  string       `json:"group,omitempty"` // for client lines: the platform, so the page can group and filter
	Points [][2]float64 `json:"points"`          // [time ms, value]
}

// TEvent is one thing that happened: a hitch, an alert, a minute with messages or spawns.
type TEvent struct {
	T    int64   `json:"t"`
	Kind string  `json:"kind"` // hitch, alert, budget, error, warning, exception, spawn, death, join, left, pspawn, edit, client, netwide, disc_timeout, disc_left, disc_server
	Mod  string  `json:"mod,omitempty"`
	N    int     `json:"n,omitempty"`  // count in the minute (messages, spawns, ...)
	Ms   float64 `json:"ms,omitempty"` // hitch or over-budget time
	Text string  `json:"text,omitempty"`
	Line int     `json:"line,omitempty"`
}

var timelineCharts = []TChart{
	{"fps", "Server FPS", "FPS"},
	{"clients", "Client FPS (Huginn, opt-in)", "FPS"},
	{"frame", "Frame time", "ms"},
	{"players", "Players", "players"},
	{"ai", "AI and vehicles", "count"},
	{"entities", "Dynamic entities", "entities"},
	{"events", "Events per minute (Huginn)", "per minute"},
	{"messages", "Log messages per minute", "per minute"},
	{"memory", "Engine memory (-logStats Mem, not the process size)", "MB"},
	{"loss", "Packet loss per client (-logStats, server to client, lost or late)", "%"},
	{"rtt", "Round trip time, one line per connection (-logStats)", "ms"},
	{"together", "Clients affected at once (-logStats)", "% of clients"},
}

// wall turns a log time into milliseconds of the server's clock.
func wall(t time.Time) int64 {
	y, mo, d := t.Date()
	h, mi, s := t.Clock()
	return time.Date(y, mo, d, h, mi, s, t.Nanosecond(), time.UTC).UnixMilli()
}

// Timeline builds the timeline of the session; nil if the log has no timestamps.
func (a *Analysis) Timeline() *Timeline {
	s := a.s
	tl := &Timeline{Version: TimelineVersion, Muninn: Version, Log: shortName(s.path), Server: s.hgn.ServerName}
	add := func(id, chart, label, source string, step bool, pts [][2]float64) {
		if len(pts) > 0 {
			tl.Series = append(tl.Series, TSeries{ID: id, Chart: chart, Label: label, Source: source, Step: step, Points: thin(pts)})
		}
	}

	// -logStats
	var fps, fmax, favg, pl, ai, aic, veh, ent, mem [][2]float64
	for _, sm := range s.samples {
		if sm.Time.IsZero() {
			continue
		}
		t := float64(wall(sm.Time))
		fps = append(fps, [2]float64{t, sm.FPS})
		fmax = append(fmax, [2]float64{t, sm.FrameMax})
		favg = append(favg, [2]float64{t, sm.FrameAvg})
		pl = append(pl, [2]float64{t, float64(sm.Players)})
		ai = append(ai, [2]float64{t, float64(sm.AI)})
		aic = append(aic, [2]float64{t, float64(sm.AIChar)})
		veh = append(veh, [2]float64{t, float64(sm.Vehicles)})
		ent = append(ent, [2]float64{t, float64(sm.StreamDynamic)})
		if sm.MemKB > 0 {
			mem = append(mem, [2]float64{t, float64(sm.MemKB) / 1024})
		}
	}
	add("fps", "fps", "FPS (-logStats)", "logStats", false, fps)
	add("frame_max", "frame", "max frame per interval", "logStats", false, fmax)
	add("frame_avg", "frame", "average frame", "logStats", false, favg)
	add("players", "players", "players (-logStats)", "logStats", true, pl)
	add("ai", "ai", "AI agents", "logStats", false, ai)
	add("ai_char", "ai", "AI characters", "logStats", false, aic)
	add("vehicles", "ai", "vehicles", "logStats", false, veh)
	add("entities", "entities", "dynamic entities (-logStats)", "logStats", false, ent)
	add("memory", "memory", "memory", "logStats", false, mem)

	// network: per interval the worst and the mean loss of the connected clients, and how many lost packets; the
	// median and worst round trip
	var lworst, lmean, lclients, rspike [][2]float64
	conn := map[int][][2]float64{}
	var order []int
	for _, sm := range s.samples {
		if sm.Time.IsZero() || len(sm.Clients) == 0 {
			continue
		}
		t := float64(wall(sm.Time))
		worst, sum, lossy, spiking := 0, 0, 0, 0
		for _, c := range sm.Clients {
			if _, ok := conn[c.ID]; !ok {
				order = append(order, c.ID)
			}
			conn[c.ID] = append(conn[c.ID], [2]float64{t, float64(c.RttMs)})
			if logstats.IsRttSpike(c.RttMs, a.net.RttMedians[c.ID]) {
				spiking++
			}
			worst = max(worst, c.PktLoss)
			sum += c.PktLoss
			if c.PktLoss > 0 {
				lossy++
			}
		}
		lworst = append(lworst, [2]float64{t, float64(worst)})
		lmean = append(lmean, [2]float64{t, float64(sum) / float64(len(sm.Clients))})
		lclients = append(lclients, [2]float64{t, 100 * float64(lossy) / float64(len(sm.Clients))})
		rspike = append(rspike, [2]float64{t, 100 * float64(spiking) / float64(len(sm.Clients))})
	}
	if a.net.Lossy > 0 {
		add("loss_worst", "loss", "worst client", "logStats", false, lworst)
		add("loss_mean", "loss", "mean over the clients", "logStats", false, lmean)
	}
	// every connection its own line: spikes many players share stand above each other. C<n> is the engine's
	// connection index, reused by the next player; no identity.
	sort.Ints(order)
	for _, id := range order {
		add(fmt.Sprintf("rtt_c%d", id), "rtt", fmt.Sprintf("C%d", id), "logStats", false, conn[id])
	}
	if len(order) > 0 {
		add("together_lag", "together", fmt.Sprintf("round trip spike (%.0fx own median, +%.0f ms)", logstats.RttSpikeFactor, logstats.RttSpikeMs), "logStats", false, rspike)
		if a.net.Lossy > 0 {
			add("together_loss", "together", "losing packets", "logStats", false, lclients)
		}
	}

	// player connections that ended: a timeout most of all is what the network charts above explain
	for _, d := range a.disc {
		if !d.Time.IsZero() {
			bare := d
			bare.Time = time.Time{} // the chart shows the time itself
			tl.Events = append(tl.Events, TEvent{T: wall(d.Time), Kind: "disc_" + d.Kind, Text: discText(bare, false), Line: d.LineNo})
		}
	}

	// ServerPerformanceByCryneX
	var cfps, cent, cpl [][2]float64
	for _, h := range a.mods.Health {
		if h.Time.IsZero() {
			continue
		}
		t := float64(wall(h.Time))
		cfps = append(cfps, [2]float64{t, h.FPS})
		cent = append(cent, [2]float64{t, float64(h.Entities)})
		if h.Players >= 0 {
			cpl = append(cpl, [2]float64{t, float64(h.Players)})
		}
	}
	add("cx_fps", "fps", "FPS (CryneX estimate)", "CryneX", false, cfps)
	add("cx_players", "players", "players (CryneX)", "CryneX", true, cpl)
	add("cx_entities", "entities", "dynamic entities (CryneX)", "CryneX", false, cent)
	for _, al := range a.mods.Alerts {
		if !al.Time.IsZero() {
			kind := "warning"
			if al.Critical {
				kind = "critical"
			}
			tl.Events = append(tl.Events, TEvent{T: wall(al.Time), Kind: "alert", Mod: "ServerPerformanceByCryneX",
				Ms: r1(al.FrameMs), Text: fmt.Sprintf("%s: FPS %.1f (baseline %.1f), cause %s", kind, al.FPS, al.BaselineFPS, al.Cause), Line: al.LineNo})
		}
	}
	for _, b := range a.mods.Budgets {
		for _, r := range b.Reports {
			if !r.Time.IsZero() {
				tl.Events = append(tl.Events, TEvent{T: wall(r.Time), Kind: "budget", Mod: b.Mod, Ms: r.Ms,
					Text: fmt.Sprintf("%s over budget (%.0f ms)", b.What, b.BudgetMs), Line: r.LineNo})
			}
		}
	}

	// Huginn
	var hfps, hworst [][2]float64
	evs := map[string][][2]float64{}
	for _, l := range s.huginn {
		if l.Kind != "min" || l.Time.IsZero() {
			continue
		}
		t := float64(wall(l.Time))
		sec, _ := strconv.Atoi(l.Fields["s"])
		frames, _ := strconv.Atoi(l.Fields["frames"])
		if sec > 0 {
			hfps = append(hfps, [2]float64{t, float64(frames) / float64(sec)})
		}
		if w, err := strconv.ParseFloat(l.Fields["worst"], 64); err == nil {
			hworst = append(hworst, [2]float64{t, w})
		}
		counts := huginn.ParseCounts(l.Fields["ev"])
		for _, k := range []string{huginn.Spawn, huginn.Death, huginn.Join, huginn.Left, huginn.PSpawn, huginn.Edit} {
			n := huginn.Get(counts, k)
			evs[k] = append(evs[k], [2]float64{t, float64(n)})
			if n > 0 {
				tl.Events = append(tl.Events, TEvent{T: wall(l.Time), Kind: k, N: n, Line: l.LineNo})
			}
		}
	}
	add("hgn_fps", "fps", "FPS (Huginn, per minute)", "Huginn", false, hfps)
	add("hgn_worst", "frame", "worst frame per minute (Huginn)", "Huginn", false, hworst)
	for _, k := range []string{huginn.Spawn, huginn.Death, huginn.Join, huginn.Left, huginn.PSpawn, huginn.Edit} {
		if _, ok := l0(evs[k]); ok {
			add("ev_"+k, "events", eventLabel[k], "Huginn", false, evs[k])
		}
	}
	var census [][2]float64
	for _, c := range s.hgn.Censuses {
		if !c.Time.IsZero() {
			census = append(census, [2]float64{float64(wall(c.Time)), float64(c.Total)})
		}
	}
	add("hgn_entities", "entities", "dynamic entities (Huginn census)", "Huginn", false, census)
	for _, x := range s.hgn.Hitches {
		if x.Time.IsZero() {
			continue
		}
		e := TEvent{T: wall(x.Time), Kind: "hitch", Ms: x.Ms, Line: x.LineNo, Text: eventsText(x) + nearText(a.s.near.By[x.LineNo])}
		if len(x.Mods) > 0 {
			e.Mod = x.Mods[0].Name
		}
		tl.Events = append(tl.Events, e)
	}

	a.impactTimeline(tl)

	// log messages per minute, and one event per minute, level and mod
	a.messageTimeline(tl)
	a.clientTimeline(tl)
	for _, w := range a.hn.Wide {
		if w.Time.IsZero() {
			continue
		}
		tl.Events = append(tl.Events, TEvent{T: wall(w.Time), Kind: "netwide", N: w.Spiking + w.Lossy, Line: w.LineNo,
			Text: netWideText(w, false)})
	}

	sort.SliceStable(tl.Events, func(i, j int) bool { return tl.Events[i].T < tl.Events[j].T })
	span := func(t int64) {
		if tl.Start == 0 || t < tl.Start {
			tl.Start = t
		}
		tl.End = max(tl.End, t)
	}
	for _, sr := range tl.Series {
		span(int64(sr.Points[0][0]))
		span(int64(sr.Points[len(sr.Points)-1][0]))
	}
	for _, e := range tl.Events {
		span(e.T)
	}
	if len(tl.Series) == 0 && len(tl.Events) == 0 {
		return nil
	}
	used := map[string]bool{}
	for _, sr := range tl.Series {
		used[sr.Chart] = true
	}
	for _, c := range timelineCharts {
		if used[c.ID] {
			tl.Charts = append(tl.Charts, c)
		}
	}
	if len(s.samples) == 0 {
		tl.Notes = append(tl.Notes, "no -logStats lines: no frame times; FPS only from other sources if present")
	}
	return tl
}

var eventLabel = map[string]string{
	huginn.Spawn: "characters spawned", huginn.Death: "deaths", huginn.Join: "joins", huginn.Left: "leaves",
	huginn.PSpawn: "player spawns", huginn.Edit: "editable entities",
}

// l0 reports whether any point is above 0.
func l0(pts [][2]float64) (float64, bool) {
	for _, p := range pts {
		if p[1] > 0 {
			return p[1], true
		}
	}
	return 0, false
}

// messageTimeline adds the per-minute message series and events.
func (a *Analysis) messageTimeline(tl *Timeline) {
	type key struct {
		min  int64
		kind string
		mod  string
	}
	perKind := map[string]map[int64]int{}
	ev := map[key]int{}
	top := map[key]*logmsg.Group{}
	topN := map[key]int{}
	for _, g := range a.msgs.Groups {
		kind := ""
		switch {
		case g.Exception:
			kind = "exception"
		case g.Level == 'E' || g.Level == 'F':
			kind = "error"
		case g.Level == 'W':
			kind = "warning"
		default:
			continue
		}
		if perKind[kind] == nil {
			perKind[kind] = map[int64]int{}
		}
		for m, n := range g.Minutes {
			perKind[kind][m] += n
			k := key{m, kind, g.Mod}
			ev[k] += n
			if n > topN[k] {
				top[k], topN[k] = g, n
			}
		}
	}
	labels := map[string]string{"error": "errors", "warning": "warnings", "exception": "script exceptions"}
	for _, kind := range []string{"error", "warning", "exception"} {
		m := perKind[kind]
		if len(m) == 0 {
			continue
		}
		mins := make([]int64, 0, len(m))
		for k := range m {
			mins = append(mins, k)
		}
		sort.Slice(mins, func(i, j int) bool { return mins[i] < mins[j] })
		// minutes without messages are 0, so the line drops between bursts
		var pts [][2]float64
		for i, mi := range mins {
			if i > 0 && mi-mins[i-1] > 1 {
				pts = append(pts, [2]float64{float64(wallMin(mins[i-1] + 1)), 0})
				if mi-mins[i-1] > 2 {
					pts = append(pts, [2]float64{float64(wallMin(mi - 1)), 0})
				}
			}
			pts = append(pts, [2]float64{float64(wallMin(mi)), float64(m[mi])})
		}
		tl.Series = append(tl.Series, TSeries{ID: "msg_" + kind, Chart: "messages", Label: labels[kind], Source: "log", Points: thin(pts)})
	}
	for k, n := range ev {
		g := top[k]
		tl.Events = append(tl.Events, TEvent{T: wallMin(k.min), Kind: k.kind, Mod: k.mod, N: n, Text: g.Example, Line: g.FirstLine})
	}
}

// wallMin turns a minute of logmsg (minutes of the server's clock) into milliseconds.
func wallMin(m int64) int64 { return m * 60000 }

// thin keeps at most maxPoints points: per bucket the lowest and the highest value, in time order.
func thin(pts [][2]float64) [][2]float64 {
	if len(pts) <= maxPoints {
		return pts
	}
	per := (len(pts) + maxPoints/2 - 1) / (maxPoints / 2)
	out := make([][2]float64, 0, maxPoints)
	for i := 0; i < len(pts); i += per {
		b := pts[i:min(i+per, len(pts))]
		lo, hi := 0, 0
		for j, p := range b {
			if p[1] < b[lo][1] {
				lo = j
			}
			if p[1] > b[hi][1] {
				hi = j
			}
		}
		if lo == hi {
			out = append(out, b[lo])
		} else if lo < hi {
			out = append(out, b[lo], b[hi])
		} else {
			out = append(out, b[hi], b[lo])
		}
	}
	return out
}

// TimelineJSON writes the timeline as JSON; "null" without one.
func (a *Analysis) TimelineJSON(w io.Writer) error {
	b, err := json.Marshal(a.Timeline())
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}

// nearText sums up the messages around a hitch for the event table: their number and the first-ranked one.
func nearText(n nearby.Near) string {
	if n.Total == 0 {
		return ""
	}
	best := n.Lines[0]
	for _, l := range n.Lines[1:] {
		if nearby.Rank(l) > nearby.Rank(best) {
			best = l
		}
	}
	return fmt.Sprintf(" · %d log messages around it, e.g. %s%s", n.Total, levelTag(best.Channel, best.Level), cutText(best.Text, 160))
}
