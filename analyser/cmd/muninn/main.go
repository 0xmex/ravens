// Command muninn (part of Ravens) analyses the logs of an Arma Reforger server session.
//
// Usage:
//
//	muninn <session log folder | console.log>
//	muninn compare <session> <session> [<session> ...]
//	muninn version
//
// compare takes two or more sessions (log folders or console.log files) in the given order, the first one is the
// baseline. A folder without a console.log (such as <profile>/logs) stands for all session folders in it, sorted by
// name, which for logs_<date>_<time> folders is the order in time.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/0xmex/ravens/analyser/internal/addons"
	"github.com/0xmex/ravens/analyser/internal/cliparams"
	"github.com/0xmex/ravens/analyser/internal/huginn"
	"github.com/0xmex/ravens/analyser/internal/logfile"
	"github.com/0xmex/ravens/analyser/internal/logstats"
)

const (
	recommendedLogStats = 10000
	// bareLogStats is the interval of -logStats without a value: "logs every seconds" (BI wiki, Startup Parameters).
	bareLogStats = 1000
	worstN       = 5
	// loadTolerance is the relative difference in peak players or AI above which two sessions are not comparable
	// without care.
	loadTolerance = 0.25
)

// version is the Ravens version; Huginn and Muninn share one number (CHANGELOG.md).
const version = "0.2.0"

const usage = `usage: muninn <session log folder | console.log>
       muninn compare <session> <session> [<session> ...]
       muninn version`

func main() {
	args := os.Args[1:]
	var err error
	switch {
	case len(args) == 1 && (args[0] == "version" || args[0] == "-version" || args[0] == "--version"):
		fmt.Println("muninn (Ravens)", version)
		return
	case len(args) >= 1 && args[0] == "compare":
		var paths []string
		paths, err = expand(args[1:])
		if err == nil && len(paths) < 2 {
			err = fmt.Errorf("compare needs at least two sessions, found %d", len(paths))
		}
		if err == nil {
			err = compare(paths, os.Stdout)
		}
	case len(args) == 1:
		err = run(consoleLog(args[0]), os.Stdout)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "muninn:", err)
		os.Exit(1)
	}
}

// consoleLog turns a session folder into the path of its console.log.
func consoleLog(path string) string {
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		return filepath.Join(path, "console.log")
	}
	return path
}

// expand resolves the compare arguments into console.log paths.
func expand(args []string) ([]string, error) {
	var out []string
	for _, a := range args {
		fi, err := os.Stat(a)
		if err != nil {
			return nil, err
		}
		if !fi.IsDir() {
			out = append(out, a)
			continue
		}
		if _, err := os.Stat(filepath.Join(a, "console.log")); err == nil {
			out = append(out, filepath.Join(a, "console.log"))
			continue
		}
		subs, err := filepath.Glob(filepath.Join(a, "*", "console.log"))
		if err != nil {
			return nil, err
		}
		if len(subs) == 0 {
			return nil, fmt.Errorf("%s: no console.log in it or in its subfolders", a)
		}
		sort.Strings(subs)
		out = append(out, subs...)
	}
	return out, nil
}

type session struct {
	path    string
	header  logfile.Header
	format  logfile.TimeFormat
	params  cliparams.Params
	hasCLI  bool
	samples []logstats.Sample
	addons  addons.Set
	huginn  []huginn.Line
	lines   int
}

func read(path string) (*session, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := logfile.NewReader(f)
	s := &session{path: path, addons: addons.Set{}}
	for {
		e, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		s.lines++
		switch e.Channel {
		case "ENGINE":
			if !s.hasCLI && strings.HasPrefix(e.Text, cliparams.Prefix) {
				s.params = cliparams.Parse(e.Text).Redacted()
				s.hasCLI = true
			} else if a, ok := addons.Parse(e.Text); ok {
				s.addons.Add(a)
			}
		case "SCRIPT":
			if l, ok := huginn.Parse(e.Text); ok {
				if e.HasTime {
					l.Time = e.Time
				}
				s.huginn = append(s.huginn, l)
			}
		case "DEFAULT":
			if sm, ok := logstats.Parse(e.Text); ok {
				if e.HasTime {
					sm.Time = e.Time
				}
				s.samples = append(s.samples, sm)
			}
		}
	}
	s.header, s.format = r.Header(), r.Format()
	return s, nil
}

// maxFPS returns the -maxFPS cap, 0 if not set or not a number.
func (s *session) maxFPS() float64 {
	v, ok := s.params.Get("maxFPS")
	if !ok {
		return 0
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return 0
	}
	return f
}

func run(path string, w io.Writer) error {
	s, err := read(path)
	if err != nil {
		return err
	}
	p := func(format string, a ...any) { fmt.Fprintf(w, format+"\n", a...) }
	sum := logstats.Summarize(s.samples, worstN)

	p("Muninn (Ravens) - %s", path)
	p("")
	p("SESSION")
	if s.header.Found {
		p("  started      %s (UTC%s)", s.header.Start.Format("2006-01-02 15:04:05"), offset(s.header.Offset()))
	}
	p("  log lines    %d, timestamps: %s", s.lines, s.format)
	if s.hasCLI {
		p("  command line %s", s.params)
	}
	if len(s.addons) > 0 {
		p("  addons       %d loaded", len(s.addons))
	}

	p("")
	p("REQUIREMENTS")
	hs := hints(s, sum)
	for _, h := range hs {
		p("  ! %s", h)
	}
	if len(hs) == 0 {
		p("  ok (stats every %s or finer, dated timestamps)", time.Duration(recommendedLogStats)*time.Millisecond)
	}

	p("")
	printHuginn(p, s)

	p("")
	p("SERVER PERFORMANCE (-logStats)")
	if sum.Count == 0 {
		p("  no stats lines found")
		return nil
	}
	multiDay := !sum.First.IsZero() && sum.First.YearDay() != sum.Last.YearDay()
	if !sum.First.IsZero() {
		p("  range        %s - %s (%s), %d samples, one every %s", stamp(sum.First, multiDay), stamp(sum.Last, multiDay),
			sum.Last.Sub(sum.First).Round(time.Second), sum.Count, sum.Interval.Round(100*time.Millisecond))
	} else {
		p("  samples      %d (no timestamps)", sum.Count)
	}
	p("  frame time   max per interval: median %.1f ms, p95 %.1f ms, p99 %.1f ms, worst %.1f ms",
		sum.FrameMaxP50, sum.FrameMaxP95, sum.FrameMaxP99, sum.FrameMaxWorst)
	p("  hitches      %d of %d intervals (%.1f%%) had a frame of %.0f ms or more",
		sum.Spikes, sum.Count, pct(sum.Spikes, sum.Count), logstats.SpikeMs)
	fps := fmt.Sprintf("  FPS          min %.1f, median %.1f, mean %.1f", sum.FPSMin, sum.FPSMedian, sum.FPSMean)
	if c := s.maxFPS(); c > 0 {
		fps += fmt.Sprintf(" (cap %.0f, median at %.0f%% of it)", c, sum.FPSMedian/c*100)
	}
	p("%s", fps)
	p("  peak load    players %d, AI %d, AI characters %d, vehicles %d", sum.MaxPlayers, sum.MaxAI, sum.MaxAIChar, sum.MaxVeh)
	if sum.EntitiesMax > 0 {
		p("  entities     dynamic %d - %d", sum.EntitiesMin, sum.EntitiesMax)
	}
	if sum.Load.Valid {
		p("  entity load  %+.2f ms avg frame time per 1000 dynamic entities (r = %.2f%s)",
			sum.Load.MsPer1000, sum.Load.R, strength(sum.Load.R))
	}
	p("  memory       first %s, last %s, max %s", mb(sum.MemFirstKB), mb(sum.MemLastKB), mb(sum.MemMaxKB))
	if sum.MemGrowthKBPerHour != 0 {
		p("  memory trend %+.1f MB per hour", sum.MemGrowthKBPerHour/1024)
	}
	p("  worst intervals (highest max frame time):")
	for _, sm := range sum.Worst {
		when := "--"
		if !sm.Time.IsZero() {
			when = stamp(sm.Time, multiDay)
		}
		p("    %s  max %7.1f ms  avg %6.1f ms  FPS %5.1f  players %d  AI %d  entities %d",
			when, sm.FrameMax, sm.FrameAvg, sm.FPS, sm.Players, sm.AI, sm.StreamDynamic)
	}
	return nil
}

// printHuginn prints the section for the Huginn mod's lines.
func printHuginn(p func(string, ...any), s *session) {
	p("HUGINN (mod)")
	if len(s.huginn) == 0 {
		p("  no Huginn lines (mod not loaded, or -logLevel hides them)")
		return
	}
	h := huginn.Summarize(s.huginn)
	if h.ModVersion != "" {
		p("  version      %s", h.ModVersion)
	}
	if h.Minutes > 0 {
		fps := 0.0
		if h.Seconds > 0 {
			fps = float64(h.Frames) / float64(h.Seconds)
		}
		at := ""
		if !h.WorstAt.IsZero() {
			at = " (minute ending " + h.WorstAt.Format("15:04:05") + ")"
		}
		p("  measured     %d minutes, %d frames, %.1f FPS on average", h.Minutes, h.Frames, fps)
		p("  worst frame  %.1f ms%s", h.WorstMs, at)
		p("  long frames  %d of 50 ms or more, %d of 100 ms or more", h.N50, h.N100)
		p("  own cost     %d ms in total for its log lines", h.SelfMs)
	}
	if h.Events > 0 || len(h.Hitches) > 0 {
		events := h.Events
		if events < len(h.Hitches) {
			events = len(h.Hitches) // min line of the last minute missing
		}
		p("  hitches      %d events (a frame of 100 ms or 3x the normal frame time)", events)
		if h.Suppressed > 0 {
			p("  ! %d events without a detail line (limit of %d lines per hour reached)", h.Suppressed, 60)
		}
		const show = 10
		for i, x := range h.Hitches {
			if i == show {
				p("    ... %d more", len(h.Hitches)-show)
				break
			}
			when := "--"
			if !x.Time.IsZero() {
				when = x.Time.Format("15:04:05.000")
			}
			p("    %s  %6.0f ms  %d frames  normal %5.1f ms  players %s  AI %s  worst in the %ds before %s",
				when, x.Ms, x.Frames, x.BaseMs, count(x.Players), count(x.AI),
				max(len(x.SecWorst)-huginn.EventSeconds, 0), beforeText(x))
		}
	}
	if !h.Stopped {
		p("  ! no stop line: the server did not shut down cleanly, or the log was copied while it ran")
	}
	if h.UnknownVersion > 0 {
		p("  ! %d lines in a newer Huginn format, update Muninn", h.UnknownVersion)
	}
}

// count prints a context number, "?" when Huginn could not read it.
func count(n int) string {
	if n < 0 {
		return "?"
	}
	return strconv.Itoa(n)
}

// beforeText says whether the seconds before a hitch showed long frames already.
func beforeText(x huginn.Hitch) string {
	if len(x.SecWorst) <= huginn.EventSeconds {
		return "unknown"
	}
	return fmt.Sprintf("%.0f ms", x.BeforeMs)
}

// hints lists missing or weak start parameters and checks them against what the log actually contains.
func hints(s *session, sum logstats.Summary) []string {
	var out []string
	if !s.header.Found {
		out = append(out, "no log header found, the date and UTC offset are unknown")
	}
	// Timestamps: the lines themselves tell the format, whatever the command line says.
	switch s.format {
	case logfile.FormatTime:
		out = append(out, "log lines carry no date, sessions past midnight are counted by clock rollover (recommended: -logTime datetime)")
	case logfile.FormatNone:
		out = append(out, "log lines carry no timestamps, only counts are possible (recommended: -logTime datetime)")
	}

	if !s.hasCLI {
		if len(s.addons) == 0 && sum.Count == 0 && s.lines > 0 {
			// Seen on the test server on 5 December 2026: with -logLevel warning the engine drops every normal line,
			// the command line, the addon list and the stats lines included. Only warnings, errors and a few
			// context lines remain.
			out = append(out, "the log has no command line, addon list or stats lines: the server probably ran with -logLevel warning or higher, which hides them (recommended: leave -logLevel out)")
		} else {
			out = append(out, "no 'CLI Params' line found, start parameters unknown")
		}
	}
	statsMs, statsSet := 0, false
	coarseHint := false
	if s.hasCLI {
		v, ok := s.params.Get("logStats")
		switch n, err := strconv.Atoi(v); {
		case !ok:
			out = append(out, fmt.Sprintf("-logStats is missing, no FPS timeline (recommended: -logStats %d)", recommendedLogStats))
		case v == "":
			statsMs, statsSet = bareLogStats, true
		case err != nil:
			out = append(out, fmt.Sprintf("-logStats %q is not a number of milliseconds (recommended: -logStats %d)", v, recommendedLogStats))
		case n <= 0:
			// Seen on a live server on 5 December 2026: -logStats 0 wrote no stats line in six hours.
			out = append(out, fmt.Sprintf("-logStats %d switches the stats lines off, no FPS timeline (recommended: -logStats %d)", n, recommendedLogStats))
		default:
			statsMs, statsSet = n, true
			if n > recommendedLogStats {
				out = append(out, fmt.Sprintf("-logStats %d gives a coarse timeline (recommended: -logStats %d)", n, recommendedLogStats))
				coarseHint = true
			}
		}
		if lvl, ok := s.params.Get("logLevel"); ok && quietLevel(lvl) {
			out = append(out, fmt.Sprintf("-logLevel %s hides normal log lines, the stats lines included (recommended: leave -logLevel out)", lvl))
		}
	}

	// What the log contains.
	if statsSet && sum.Count == 0 {
		out = append(out, fmt.Sprintf("-logStats %d is set, but the log has no stats line", statsMs))
	}
	if !coarseHint && sum.Interval > time.Duration(recommendedLogStats)*time.Millisecond*3/2 {
		out = append(out, fmt.Sprintf("stats lines come every %s, a coarse timeline (recommended: -logStats %d)",
			sum.Interval.Round(time.Second), recommendedLogStats))
	}
	return out
}

// quietLevel reports whether a -logLevel value drops normal lines.
func quietLevel(v string) bool {
	switch strings.ToLower(v) {
	case "warning", "error", "fatal":
		return true
	}
	return false
}

// compare prints one row per session and the changes against the first one.
func compare(paths []string, w io.Writer) error {
	p := func(format string, a ...any) { fmt.Fprintf(w, format+"\n", a...) }
	type row struct {
		s   *session
		sum logstats.Summary
	}
	var rows []row
	for _, path := range paths {
		s, err := read(path)
		if err != nil {
			return err
		}
		rows = append(rows, row{s, logstats.Summarize(s.samples, 0)})
	}

	p("Muninn (Ravens) - compare %d sessions, baseline is #1", len(rows))
	p("")
	p("SESSIONS")
	for i, r := range rows {
		start := "start unknown"
		if r.s.header.Found {
			start = r.s.header.Start.Format("2006-01-02 15:04")
		}
		dur := "--"
		if !r.sum.First.IsZero() {
			dur = r.sum.Last.Sub(r.sum.First).Round(time.Minute).String()
		}
		p("  #%d  %s  %s, %d samples, %d addons  %s", i+1, start, dur, r.sum.Count, len(r.s.addons), r.s.path)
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

	base := rows[0]
	p("")
	p("CHANGES AGAINST #1")
	for i, r := range rows[1:] {
		n := i + 2
		if base.sum.Count == 0 || r.sum.Count == 0 {
			p("  #%d  no stats lines on one side, frame times not comparable", n)
		} else {
			p("  #%d  max p95 %s, max p99 %s, hitch share %+.1f points", n,
				change(base.sum.FrameMaxP95, r.sum.FrameMaxP95), change(base.sum.FrameMaxP99, r.sum.FrameMaxP99),
				pct(r.sum.Spikes, r.sum.Count)-pct(base.sum.Spikes, base.sum.Count))
			if differs(base.sum.MaxPlayers, r.sum.MaxPlayers) || differs(base.sum.MaxAI, r.sum.MaxAI) {
				p("       ! load differs (players %d vs %d, AI %d vs %d), compare with care",
					base.sum.MaxPlayers, r.sum.MaxPlayers, base.sum.MaxAI, r.sum.MaxAI)
			}
			if r.sum.Count < 30 || base.sum.Count < 30 {
				p("       ! fewer than 30 samples on one side, the percentiles are rough")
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
	return nil
}

// change formats the relative change from a to b.
func change(a, b float64) string {
	if a == 0 {
		return fmt.Sprintf("%.1f -> %.1f ms", a, b)
	}
	return fmt.Sprintf("%.1f -> %.1f ms (%+.0f%%)", a, b, (b-a)/a*100)
}

// differs reports whether two peak counts differ by more than loadTolerance.
func differs(a, b int) bool {
	hi := max(a, b)
	if hi == 0 {
		return false
	}
	return float64(hi-min(a, b))/float64(hi) > loadTolerance
}

func strength(r float64) string {
	switch a := max(r, -r); {
	case a >= 0.7:
		return ", strong"
	case a >= 0.4:
		return ", moderate"
	}
	return ", weak: the entity count explains little"
}

func pct(n, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(n) / float64(total) * 100
}

func stamp(t time.Time, withDate bool) string {
	if withDate {
		return t.Format("2006-01-02 15:04:05.000")
	}
	return t.Format("15:04:05.000")
}

func offset(d time.Duration) string {
	sign := "+"
	if d < 0 {
		sign, d = "-", -d
	}
	return fmt.Sprintf("%s%02d:%02d", sign, int(d.Hours()), int(d.Minutes())%60)
}

func mb(kb int64) string { return fmt.Sprintf("%.1f MB", float64(kb)/1024) }
