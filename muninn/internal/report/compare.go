package report

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/addons"
	"github.com/ravens-arma/ravens/muninn/internal/logmsg"
	"github.com/ravens-arma/ravens/muninn/internal/logstats"
	"github.com/ravens-arma/ravens/muninn/internal/modperf"
	"github.com/ravens-arma/ravens/muninn/internal/startup"
)

// compRow is one session of a comparison.
type compRow struct {
	s     *session
	sum   logstats.Summary
	mods  modperf.Summary  // other mods' lines
	cx    logstats.Summary // CryneX's values as samples
	start startup.Summary
	msgs  logmsg.Summary
}

// Comparison is two or more sessions read for comparing, the first one the baseline.
type Comparison struct {
	rows []compRow
}

// AnalyseCompare reads the sessions one after the other.
func AnalyseCompare(ins []Input) (*Comparison, error) {
	c := &Comparison{}
	for _, in := range ins {
		s, err := read(in)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", in.Name, err)
		}
		m := s.mods.Summary()
		c.rows = append(c.rows, compRow{s: s, sum: logstats.Summarize(s.samples, 0), mods: m,
			cx: logstats.Summarize(crynexSamples(m.Health), 0), start: s.start.Summary(), msgs: s.msgs.Summarize(nil)})
	}
	return c, nil
}

// Compare prints one row per session and the changes against the first one, the baseline.
func Compare(ins []Input, w io.Writer) error {
	c, err := AnalyseCompare(ins)
	if err != nil {
		return err
	}
	return c.Text(w)
}

// Significance: how sure a change between two sessions is. The stats intervals of one evening are not independent
// (a busy hour gives many slow intervals in a row), so a plain test would call almost every change real. Muninn
// resamples whole blocks of about five minutes (moving block bootstrap) and takes the middle 95 % of the changes of
// the resampled sessions: when that range does not include 0, the change is called real. The random numbers start
// from a fixed seed, so the program and the web page give the same ranges.
const (
	bootRounds   = 1000
	bootSeed     = 1
	bootBlock    = 5 * time.Minute
	minBootCount = 30 // stats intervals on each side, else "too few"
	minBootBlock = 4  // blocks on each side
	cxBlock      = 3  // CryneX values (one every few minutes) per block
	minCXCount   = 12
)

// shift is the change of a measure from a baseline to a session with its 95 % range.
type shift struct {
	A, B   float64 // the measure in the baseline and the session
	Lo, Hi float64 // 95 % range of B - A
	OK     bool    // enough data for a range
}

// Real reports whether the range leaves out 0.
func (s shift) Real() bool { return s.OK && (s.Lo > 0 || s.Hi < 0) }

// verdict says what a shift means.
func (s shift) verdict() string {
	switch {
	case !s.OK:
		return "too few values to tell"
	case s.Real():
		return "real"
	}
	return "within the noise"
}

// bootShift resamples a and b in blocks and returns the change of stat.
func bootShift(a, b []float64, block int, minN int, stat func([]float64) float64) shift {
	sh := shift{A: stat(a), B: stat(b)}
	block = max(block, 1)
	if len(a) < minN || len(b) < minN || len(a) < block*minBootBlock || len(b) < block*minBootBlock {
		return sh
	}
	rng := rand.New(rand.NewSource(bootSeed))
	diffs := make([]float64, bootRounds)
	ra, rb := make([]float64, len(a)), make([]float64, len(b))
	for i := range diffs {
		resample(rng, a, ra, block)
		resample(rng, b, rb, block)
		diffs[i] = stat(rb) - stat(ra)
	}
	sort.Float64s(diffs)
	sh.Lo, sh.Hi = diffs[bootRounds*25/1000], diffs[bootRounds*975/1000-1]
	sh.OK = true
	return sh
}

// resample fills out with blocks of x starting at random places (wrapping around at the end).
func resample(rng *rand.Rand, x, out []float64, block int) {
	n := len(x)
	for i := 0; i < n; {
		s := rng.Intn(n)
		for j := 0; j < block && i < n; j++ {
			out[i] = x[(s+j)%n]
			i++
		}
	}
}

func p95(x []float64) float64 {
	s := append([]float64(nil), x...)
	sort.Float64s(s)
	return logstats.Percentile(s, 95)
}

func median(x []float64) float64 {
	s := append([]float64(nil), x...)
	sort.Float64s(s)
	return logstats.Percentile(s, 50)
}

// hitchShare is the percentage of intervals with a frame of logstats.SpikeMs or more.
func hitchShare(x []float64) float64 {
	if len(x) == 0 {
		return 0
	}
	n := 0
	for _, v := range x {
		if v >= logstats.SpikeMs {
			n++
		}
	}
	return float64(n) / float64(len(x)) * 100
}

// frameMax lists the max frame time of each stats interval.
func frameMax(ss []logstats.Sample) []float64 {
	out := make([]float64, len(ss))
	for i, s := range ss {
		out[i] = s.FrameMax
	}
	return out
}

// fpsValues lists the FPS of the samples.
func fpsValues(ss []logstats.Sample) []float64 {
	out := make([]float64, len(ss))
	for i, s := range ss {
		out[i] = s.FPS
	}
	return out
}

// statsBlock is the number of stats intervals in about five minutes.
func statsBlock(a, b logstats.Summary) int {
	iv := max(a.Interval, b.Interval)
	if iv <= 0 {
		iv = time.Duration(recommendedLogStats) * time.Millisecond
	}
	return max(int(bootBlock/iv), 1)
}

// rowShifts are the changes of one session against another: from the stats lines when both have them, else from
// CryneX's FPS values.
type rowShifts struct {
	P95, Hitch shift // max frame time per interval (ms), share of hitch intervals (%)
	CXFPS      shift // CryneX FPS median, only without stats lines on one side
	stats, cx  bool
}

func shifts(a, b compRow) rowShifts {
	var r rowShifts
	if a.sum.Count > 0 && b.sum.Count > 0 {
		fa, fb := frameMax(a.s.samples), frameMax(b.s.samples)
		block := statsBlock(a.sum, b.sum)
		r.P95 = bootShift(fa, fb, block, minBootCount, p95)
		r.Hitch = bootShift(fa, fb, block, minBootCount, hitchShare)
		r.stats = true
		return r
	}
	ca, cb := crynexSamples(a.mods.Health), crynexSamples(b.mods.Health)
	if len(ca) > 0 && len(cb) > 0 {
		r.CXFPS = bootShift(fpsValues(ca), fpsValues(cb), cxBlock, minCXCount, median)
		r.cx = true
	}
	return r
}

// rangeText is a 95 % range with its verdict, e.g. "+3.1 to +7.4 ms (real)".
func rangeText(s shift, unit string) string {
	if !s.OK {
		return s.verdict()
	}
	return fmt.Sprintf("%+.1f to %+.1f%s (%s)", s.Lo, s.Hi, unit, s.verdict())
}

// errorsPerHour is the running phase's error and exception rate.
func errorsPerHour(m logmsg.Summary) (float64, bool) {
	if m.RunningFor < 10*time.Minute {
		return 0, false
	}
	return float64(m.Running.Errors+m.Running.Exceptions) / m.RunningFor.Hours(), true
}

// Text prints the comparison.
func (c *Comparison) Text(w io.Writer) error {
	p := func(format string, a ...any) { fmt.Fprintf(w, format+"\n", a...) }
	rows := c.rows

	p("Muninn (Ravens) - compare %d sessions, baseline is #1", len(rows))
	p("")
	p("SESSIONS")
	for i, r := range rows {
		start := "start unknown"
		if r.s.header.Found {
			start = r.s.header.Start.Format("2006-01-02 15:04")
		}
		dur, values := "--", fmt.Sprintf("%d samples", r.sum.Count)
		if !r.sum.First.IsZero() {
			dur = r.sum.Last.Sub(r.sum.First).Round(time.Minute).String()
		} else if r.sum.Count == 0 && r.cx.Count > 0 {
			values = fmt.Sprintf("0 samples, %d %s values", r.cx.Count, modperf.CryneX)
			if !r.cx.First.IsZero() {
				dur = r.cx.Last.Sub(r.cx.First).Round(time.Minute).String()
			}
		}
		p("  #%d  %s  %s, %s, %d addons  %s", i+1, start, dur, values, len(r.s.addons), r.s.path)
	}

	p("")
	p("FRAME TIME AND LOAD")
	p("  %-4s %9s %9s %9s %9s %8s %8s %7s %6s %9s %12s %11s",
		"", "max p50", "max p95", "max p99", "worst", "hitch %", "FPS med", "players", "AI", "entities", "ms/1000 ent", "MB/hour")
	for i, r := range rows {
		m := r.sum
		if m.Count == 0 {
			p("  #%-3d no stats lines", i+1)
			continue
		}
		load := "--"
		if m.Load.Valid {
			load = fmt.Sprintf("%+.2f", m.Load.MsPer1000)
		}
		p("  #%-3d %9.1f %9.1f %9.1f %9.1f %8.1f %8.1f %7d %6d %9d %12s %+11.1f",
			i+1, m.FrameMaxP50, m.FrameMaxP95, m.FrameMaxP99, m.FrameMaxWorst, pct(m.Spikes, m.Count), m.FPSMedian,
			m.MaxPlayers, m.MaxAI, m.EntitiesMax, load, m.MemGrowthKBPerHour/1024)
	}

	anyCX := false
	mods, cxs := make([]modperf.Summary, len(rows)), make([]logstats.Summary, len(rows))
	for i, r := range rows {
		mods[i], cxs[i] = r.mods, r.cx
		anyCX = anyCX || r.cx.Count > 0
	}
	if anyCX {
		printCompareCryneX(p, mods, cxs)
	}

	anyStart := false
	for _, r := range rows {
		anyStart = anyStart || r.start.ReadyLine > 0 || r.start.Failed != ""
	}
	if anyStart {
		p("")
		p("STARTUP (Game script module; a mod's start-up cost is the change when it is added or removed)")
		p("  %-4s %9s %11s %13s %10s %9s", "", "ready s", "compile ms", "script files", "classes", "static K")
		for i, r := range rows {
			st := r.start
			if st.Failed != "" {
				p("  #%-3d did not start: %s", i+1, shorten(st.Failed, 100))
				continue
			}
			m, _ := gameModule(st)
			p("  #%-3d %9s %11.0f %13d %10d %9d", i+1, secondsOrDash(st.Seconds()), m.CompileMs, m.Files, m.Classes, m.StaticKB)
		}
	}

	census := false
	for _, r := range rows {
		census = census || len(r.s.hgn.Censuses) > 0
	}
	if census {
		p("")
		p("ENTITIES PER ADDON (last Huginn census, with prefab)")
		for i, r := range rows {
			cs := r.s.hgn.Censuses
			if len(cs) == 0 {
				p("  #%-3d no census lines", i+1)
				continue
			}
			c := cs[len(cs)-1]
			line := fmt.Sprintf("  #%-3d %d: vanilla %d", i+1, c.WithPrefab(), c.Vanilla)
			for j, m := range c.Mods {
				if j == 3 {
					break
				}
				line += fmt.Sprintf(", %s %d", m.ID, m.Count)
			}
			if rest := c.ModsSum() - topSum(c.Mods, 3); rest > 0 {
				line += fmt.Sprintf(", other mods %d", rest)
			}
			p("%s", line)
		}
	}

	base := rows[0]
	p("")
	p("CHANGES AGAINST #1 (95 %% range of the change from resampling the sessions in blocks of about 5 minutes;")
	p("                   a range that leaves out 0 is a real change, one that includes it is within the noise)")
	for i, r := range rows[1:] {
		n := i + 2
		sh := shifts(base, r)
		cxLines := cryneXChange(base.mods, r.mods, base.cx, r.cx)
		if (base.sum.Count == 0 || r.sum.Count == 0) && len(cxLines) > 0 {
			p("  #%d  %s", n, cxLines[0])
			for _, l := range cxLines[1:] {
				p("       %s", l)
			}
			if sh.cx {
				p("       FPS median (%s) %s", modperf.CryneX, rangeText(sh.CXFPS, ""))
			}
		} else if base.sum.Count == 0 || r.sum.Count == 0 {
			p("  #%d  no stats lines on one side, frame times not comparable", n)
		} else {
			p("  #%d  max p95 %s, max p99 %s, hitch share %+.1f points", n,
				change(base.sum.FrameMaxP95, r.sum.FrameMaxP95), change(base.sum.FrameMaxP99, r.sum.FrameMaxP99),
				pct(r.sum.Spikes, r.sum.Count)-pct(base.sum.Spikes, base.sum.Count))
			p("       max p95 %s; hitch share %s", rangeText(sh.P95, " ms"), rangeText(sh.Hitch, " points"))
			if differs(base.sum.MaxPlayers, r.sum.MaxPlayers) || differs(base.sum.MaxAI, r.sum.MaxAI) {
				p("       ! load differs (players %d vs %d, AI %d vs %d), compare with care",
					base.sum.MaxPlayers, r.sum.MaxPlayers, base.sum.MaxAI, r.sum.MaxAI)
			}
			if r.sum.Count < 30 || base.sum.Count < 30 {
				p("       ! fewer than 30 samples on one side, the percentiles are rough")
			}
		}
		if t := startupChange(base.start, r.start); t != "" {
			p("       start-up %s", t)
			wa, _ := base.s.params.Get("server")
			wb, _ := r.s.params.Get("server")
			if wa != wb && base.s.hasCLI && r.s.hasCLI {
				p("       ! different scenarios (-server), the start-up times include loading the world")
			}
		}
		if len(base.s.addons) == 0 || len(r.s.addons) == 0 {
			p("       addon list missing on one side, modsets not comparable")
			continue
		}
		added, removed := addons.Diff(base.s.addons, r.s.addons)
		for _, a := range added {
			p("       + %s (%s)", a.Name, a.GUID)
		}
		for _, a := range removed {
			p("       - %s (%s)", a.Name, a.GUID)
		}
		if len(added)+len(removed) == 0 {
			p("       same addons")
		}
	}
	c.printTrend(p)
	return nil
}

// trendRows are the measures of the TREND section: a value per session and whether the session has it.
var trendRows = []struct {
	label string
	value func(r compRow) (float64, bool)
}{
	{"max p95 ms", func(r compRow) (float64, bool) { return r.sum.FrameMaxP95, r.sum.Count > 0 }},
	{"hitch %", func(r compRow) (float64, bool) { return pct(r.sum.Spikes, r.sum.Count), r.sum.Count > 0 }},
	{"FPS median", func(r compRow) (float64, bool) { return r.sum.FPSMedian, r.sum.Count > 0 }},
	{"FPS (CryneX)", func(r compRow) (float64, bool) { return r.cx.FPSMedian, r.cx.Count > 0 }},
	{"players peak", func(r compRow) (float64, bool) {
		if r.sum.Count > 0 {
			return float64(r.sum.MaxPlayers), true
		}
		return float64(r.cx.MaxPlayers), r.cx.Count > 0
	}},
	{"AI peak", func(r compRow) (float64, bool) { return float64(r.sum.MaxAI), r.sum.Count > 0 }},
	{"entities peak", func(r compRow) (float64, bool) {
		if r.sum.Count > 0 {
			return float64(r.sum.EntitiesMax), true
		}
		return float64(r.cx.EntitiesMax), r.cx.Count > 0
	}},
	{"errors/hour", func(r compRow) (float64, bool) { return errorsPerHour(r.msgs) }},
	{"clients", func(r compRow) (float64, bool) {
		n := len(summarizeClients(r.s).Rows)
		return float64(n), n > 0
	}},
	{"client FPS", func(r compRow) (float64, bool) {
		var v []float64
		for _, c := range r.s.hgn.Clients {
			v = append(v, c.FPS())
		}
		return median(v), len(v) > 0
	}},
	{"PC client FPS", func(r compRow) (float64, bool) {
		c := summarizeClients(r.s).group("PC")
		return c.FPSMedian, c.Minutes > 0
	}},
	{"console FPS", func(r compRow) (float64, bool) {
		c := summarizeClients(r.s).group("console")
		return c.FPSMedian, c.Minutes > 0
	}},
}

// maxTrend is the number of sessions the TREND section shows: the last ones.
const maxTrend = 60

// printTrend prints, from three sessions on, one sparkline per measure over the sessions with the modset changes,
// and the real changes between neighbouring sessions.
func (c *Comparison) printTrend(p func(string, ...any)) {
	rows := c.rows
	if len(rows) < 3 {
		return
	}
	first := max(len(rows)-maxTrend, 0)
	rows = rows[first:]
	changed := make([]bool, len(rows)) // modset differs from the session before
	for i := 1; i < len(rows); i++ {
		a, b := rows[i-1].s.addons, rows[i].s.addons
		if len(a) > 0 && len(b) > 0 {
			added, removed := addons.Diff(a, b)
			changed[i] = len(added)+len(removed) > 0
		}
	}
	p("")
	p("TREND (one character per session from #%d on, the scale from 0 to the highest value; | before a session: modset changed)", first+1)
	for _, tr := range trendRows {
		vals := make([]float64, len(rows))
		has := make([]bool, len(rows))
		hi, lo, any := 0.0, math.Inf(1), false
		for i, r := range rows {
			vals[i], has[i] = tr.value(r)
			if has[i] {
				hi, lo, any = math.Max(hi, vals[i]), math.Min(lo, vals[i]), true
			}
		}
		if !any {
			continue
		}
		var b strings.Builder
		for i := range rows {
			if changed[i] {
				b.WriteRune('|')
			}
			if !has[i] {
				b.WriteRune(' ')
				continue
			}
			k := 0
			if hi > 0 {
				k = int(math.Round(vals[i] / hi * float64(len(sparkBars)-1)))
			}
			b.WriteRune(sparkBars[min(max(k, 0), len(sparkBars)-1)])
		}
		p("  %-14s %s  %s - %s", tr.label, b.String(), num(lo), num(hi))
	}
	var steps []string
	for i := 1; i < len(rows); i++ {
		a, b := rows[i-1], rows[i]
		sh := shifts(a, b)
		var parts []string
		if sh.P95.Real() {
			parts = append(parts, fmt.Sprintf("max p95 %s, range %s", change(sh.P95.A, sh.P95.B), rangeText(sh.P95, " ms")))
		}
		if sh.Hitch.Real() {
			parts = append(parts, fmt.Sprintf("hitch share %.1f -> %.1f %%", sh.Hitch.A, sh.Hitch.B))
		}
		if sh.CXFPS.Real() {
			parts = append(parts, fmt.Sprintf("FPS median (%s) %.0f -> %.0f", modperf.CryneX, sh.CXFPS.A, sh.CXFPS.B))
		}
		if len(parts) == 0 {
			continue
		}
		if changed[i] {
			added, removed := addons.Diff(a.s.addons, b.s.addons)
			parts = append(parts, "modset "+diffText(added, removed))
		}
		steps = append(steps, fmt.Sprintf("    #%d against #%d: %s", first+i+1, first+i, strings.Join(parts, "; ")))
	}
	if len(steps) == 0 {
		p("  real changes between neighbouring sessions: none")
		return
	}
	p("  real changes between neighbouring sessions:")
	for _, s := range steps {
		p("%s", s)
	}
}

// diffText names added and removed addons, e.g. "+ModA, -ModB".
func diffText(added, removed []addons.Addon) string {
	var parts []string
	for _, a := range added {
		parts = append(parts, "+"+a.Name)
	}
	for _, a := range removed {
		parts = append(parts, "-"+a.Name)
	}
	if len(parts) > 6 {
		parts = append(parts[:6], fmt.Sprintf("and %d more", len(parts)-6))
	}
	return strings.Join(parts, ", ")
}

// CompareFindings is findings.json of a comparison.
type CompareFindings struct {
	Tool      string          `json:"tool"`
	Version   string          `json:"version"`
	Schema    int             `json:"schema"`
	Kind      string          `json:"kind"` // "compare"
	About     jsonAbout       `json:"about"`
	Sessions  []jsonCmpSess   `json:"sessions"`
	Changes   []jsonCmpChange `json:"changes_against_first"`
	Neighbors []jsonCmpChange `json:"changes_between_neighbours,omitempty"` // real ones only, from three sessions on
	Findings  []Finding       `json:"findings"`
}

type jsonCmpSess struct {
	N           int       `json:"n"`
	Log         string    `json:"log"`
	Start       string    `json:"start,omitempty"`
	DurationMin int       `json:"duration_min,omitempty"`
	Addons      int       `json:"addons"`
	Samples     int       `json:"stats_samples"`
	Frame       *jsonCmpF `json:"frame,omitempty"`
	CryneX      *jsonCmpX `json:"crynex,omitempty"`
	ReadyS      float64   `json:"startup_ready_s,omitempty"`
	ErrorsHour  *float64  `json:"errors_per_hour,omitempty"`
	Hitches     *int      `json:"huginn_hitches,omitempty"`
}

type jsonCmpF struct {
	MaxP50       float64 `json:"max_p50_ms"`
	MaxP95       float64 `json:"max_p95_ms"`
	MaxP99       float64 `json:"max_p99_ms"`
	Worst        float64 `json:"worst_ms"`
	HitchPct     float64 `json:"hitch_pct"`
	FPSMedian    float64 `json:"fps_median"`
	PeakPlayers  int     `json:"peak_players"`
	PeakAI       int     `json:"peak_ai"`
	PeakEntities int     `json:"peak_entities"`
}

type jsonCmpX struct {
	Values      int     `json:"values"`
	FPSMedian   float64 `json:"fps_median"`
	PeakPlayers int     `json:"peak_players"`
	Entities    int     `json:"peak_entities"`
	Alerts      int     `json:"alerts"`
}

type jsonCmpChange struct {
	From     int          `json:"from"`
	To       int          `json:"to"`
	P95      *jsonShift   `json:"max_p95_ms,omitempty"`
	Hitch    *jsonShift   `json:"hitch_pct,omitempty"`
	CXFPS    *jsonShift   `json:"crynex_fps_median,omitempty"`
	Added    []jsonCmpMod `json:"added,omitempty"`
	Removed  []jsonCmpMod `json:"removed,omitempty"`
	LoadDiff bool         `json:"load_differs,omitempty"`
	Startup  string       `json:"startup,omitempty"`
}

type jsonShift struct {
	From    float64 `json:"from"`
	To      float64 `json:"to"`
	Lo      float64 `json:"range95_low,omitempty"`
	Hi      float64 `json:"range95_high,omitempty"`
	Verdict string  `json:"verdict"` // real, within the noise, too few values to tell
}

type jsonCmpMod struct {
	Name string `json:"name"`
	GUID string `json:"guid"`
}

func jShift(s shift) *jsonShift {
	j := &jsonShift{From: r1(s.A), To: r1(s.B), Verdict: s.verdict()}
	if s.OK {
		j.Lo, j.Hi = r1(s.Lo), r1(s.Hi)
	}
	return j
}

// change between two rows for findings.json.
func cmpChange(from, to int, a, b compRow) jsonCmpChange {
	ch := jsonCmpChange{From: from, To: to}
	sh := shifts(a, b)
	if sh.stats {
		ch.P95, ch.Hitch = jShift(sh.P95), jShift(sh.Hitch)
		ch.LoadDiff = differs(a.sum.MaxPlayers, b.sum.MaxPlayers) || differs(a.sum.MaxAI, b.sum.MaxAI)
	}
	if sh.cx {
		ch.CXFPS = jShift(sh.CXFPS)
	}
	if len(a.s.addons) > 0 && len(b.s.addons) > 0 {
		added, removed := addons.Diff(a.s.addons, b.s.addons)
		for _, x := range added {
			ch.Added = append(ch.Added, jsonCmpMod{x.Name, x.GUID})
		}
		for _, x := range removed {
			ch.Removed = append(ch.Removed, jsonCmpMod{x.Name, x.GUID})
		}
	}
	ch.Startup = startupChange(a.start, b.start)
	return ch
}

// Findings builds findings.json of the comparison.
func (c *Comparison) Findings() CompareFindings {
	f := CompareFindings{Tool: "muninn", Version: Version, Schema: SchemaVersion, Kind: "compare", About: about(true)}
	for i, r := range c.rows {
		js := jsonCmpSess{N: i + 1, Log: shortName(r.s.path), Addons: len(r.s.addons), Samples: r.sum.Count}
		if r.s.header.Found {
			js.Start = r.s.header.Start.Format(time.RFC3339)
		}
		if !r.sum.First.IsZero() {
			js.DurationMin = int(r.sum.Last.Sub(r.sum.First).Minutes())
		} else if !r.cx.First.IsZero() {
			js.DurationMin = int(r.cx.Last.Sub(r.cx.First).Minutes())
		}
		if m := r.sum; m.Count > 0 {
			js.Frame = &jsonCmpF{r1(m.FrameMaxP50), r1(m.FrameMaxP95), r1(m.FrameMaxP99), r1(m.FrameMaxWorst),
				r1(pct(m.Spikes, m.Count)), r1(m.FPSMedian), m.MaxPlayers, m.MaxAI, m.EntitiesMax}
		}
		if r.cx.Count > 0 {
			js.CryneX = &jsonCmpX{r.cx.Count, r1(r.cx.FPSMedian), r.cx.MaxPlayers, r.cx.EntitiesMax, len(r.mods.Alerts)}
		}
		if s := r.start.Seconds(); s > 0 {
			js.ReadyS = r1(s)
		}
		if e, ok := errorsPerHour(r.msgs); ok {
			v := r1(e)
			js.ErrorsHour = &v
		}
		if r.s.hgn.Minutes > 0 {
			n := max(r.s.hgn.Events, len(r.s.hgn.Hitches))
			js.Hitches = &n
		}
		f.Sessions = append(f.Sessions, js)
	}
	base := c.rows[0]
	for i, r := range c.rows[1:] {
		ch := cmpChange(1, i+2, base, r)
		f.Changes = append(f.Changes, ch)
		f.Findings = append(f.Findings, changeFindings(ch)...)
	}
	if len(c.rows) >= 3 {
		for i := 1; i < len(c.rows); i++ {
			ch := cmpChange(i, i+1, c.rows[i-1], c.rows[i])
			if (ch.P95 != nil && ch.P95.Verdict == "real") || (ch.Hitch != nil && ch.Hitch.Verdict == "real") ||
				(ch.CXFPS != nil && ch.CXFPS.Verdict == "real") {
				f.Neighbors = append(f.Neighbors, ch)
			}
		}
	}
	if f.Findings == nil {
		f.Findings = []Finding{}
	}
	return f
}

// changeFindings turns a change against the baseline into findings: real regressions and improvements, unequal load.
func changeFindings(ch jsonCmpChange) []Finding {
	var out []Finding
	tag := fmt.Sprintf("#%d against #%d", ch.To, ch.From)
	mods := ""
	if len(ch.Added)+len(ch.Removed) > 0 {
		var a, r []addons.Addon
		for _, x := range ch.Added {
			a = append(a, addons.Addon{Name: x.Name, GUID: x.GUID})
		}
		for _, x := range ch.Removed {
			r = append(r, addons.Addon{Name: x.Name, GUID: x.GUID})
		}
		mods = "; modset " + diffText(a, r)
	}
	add := func(s *jsonShift, what, unit string, worseUp bool) {
		if s == nil || s.Verdict != "real" {
			return
		}
		worse := (s.To > s.From) == worseUp
		id, sev, word := "improvement", "info", "better"
		if worse {
			id, sev, word = "regression", "warning", "worse"
		}
		out = append(out, Finding{ID: id, Severity: sev,
			Text: fmt.Sprintf("%s: %s %s, %g -> %g%s (95 %% range of the change %+g to %+g%s)%s", tag, what, word,
				s.From, s.To, unit, s.Lo, s.Hi, unit, mods)})
	}
	add(ch.P95, "max frame time p95", " ms", true)
	add(ch.Hitch, "hitch share", " %", true)
	add(ch.CXFPS, "FPS median (CryneX)", "", false)
	if ch.LoadDiff {
		out = append(out, Finding{ID: "load_differs", Severity: "info",
			Text: tag + ": peak players or AI differ by more than 25 %, so frame times are not directly comparable"})
	}
	for _, s := range []*jsonShift{ch.P95, ch.CXFPS} {
		if s != nil && s.Verdict == "too few values to tell" {
			out = append(out, Finding{ID: "too_short", Severity: "info",
				Text: tag + ": a session is too short for a reliable comparison (fewer than 30 stats intervals or 12 CryneX values)"})
			break
		}
	}
	return out
}

// JSON writes findings.json of the comparison.
func (c *Comparison) JSON(w io.Writer) error {
	b, err := json.MarshalIndent(c.Findings(), "", " ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", b)
	return err
}
