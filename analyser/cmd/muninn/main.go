// Command muninn (part of Ravens) analyses the logs of an Arma Reforger server session.
//
// Usage: muninn <session log folder | console.log>
//
// Milestone 1, step 1: reads console.log, the server command line and the -logStats lines and prints a summary.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/0xmex/ravens/analyser/internal/cliparams"
	"github.com/0xmex/ravens/analyser/internal/logfile"
	"github.com/0xmex/ravens/analyser/internal/logstats"
)

const (
	recommendedLogStats = 10000
	worstN              = 5
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: muninn <session log folder | console.log>")
		os.Exit(2)
	}
	path := os.Args[1]
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		path = filepath.Join(path, "console.log")
	}
	if err := run(path, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "muninn:", err)
		os.Exit(1)
	}
}

type session struct {
	header  logfile.Header
	format  logfile.TimeFormat
	params  cliparams.Params
	hasCLI  bool
	samples []logstats.Sample
	lines   int
}

func read(path string) (*session, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := logfile.NewReader(f)
	s := &session{}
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
			if !s.hasCLI && len(e.Text) >= len(cliparams.Prefix) && e.Text[:len(cliparams.Prefix)] == cliparams.Prefix {
				s.params = cliparams.Parse(e.Text).Redacted()
				s.hasCLI = true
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

func run(path string, w io.Writer) error {
	s, err := read(path)
	if err != nil {
		return err
	}
	p := func(format string, a ...any) { fmt.Fprintf(w, format+"\n", a...) }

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

	p("")
	p("REQUIREMENTS")
	for _, h := range hints(s) {
		p("  ! %s", h)
	}
	if len(hints(s)) == 0 {
		p("  ok (-logStats %d or lower, -logTime datetime)", recommendedLogStats)
	}

	p("")
	p("SERVER FPS (-logStats)")
	sum := logstats.Summarize(s.samples, worstN)
	if sum.Count == 0 {
		p("  no stats lines found")
		return nil
	}
	multiDay := !sum.First.IsZero() && sum.First.YearDay() != sum.Last.YearDay()
	if !sum.First.IsZero() {
		p("  range        %s - %s (%s), %d samples", stamp(sum.First, multiDay), stamp(sum.Last, multiDay),
			sum.Last.Sub(sum.First).Round(time.Second), sum.Count)
	} else {
		p("  samples      %d (no timestamps)", sum.Count)
	}
	p("  FPS          min %.1f, median %.1f, mean %.1f", sum.FPSMin, sum.FPSMedian, sum.FPSMean)
	p("  frame time   worst max %.1f ms", sum.FrameMaxWorst)
	p("  peak load    players %d, AI %d", sum.MaxPlayers, sum.MaxAI)
	p("  memory       first %s, last %s, max %s", mb(sum.MemFirstKB), mb(sum.MemLastKB), mb(sum.MemMaxKB))
	if sum.MemGrowthKBPerHour != 0 {
		p("  memory trend %+.1f MB per hour", sum.MemGrowthKBPerHour/1024)
	}
	p("  worst intervals (lowest FPS, then highest max frame time):")
	for _, sm := range sum.Worst {
		when := "--"
		if !sm.Time.IsZero() {
			when = stamp(sm.Time, multiDay)
		}
		p("    %s  FPS %5.1f  frame avg %6.1f / max %7.1f ms  players %d  AI %d",
			when, sm.FPS, sm.FrameAvg, sm.FrameMax, sm.Players, sm.AI)
	}
	return nil
}

// hints lists missing or weak start parameters for the analysis.
func hints(s *session) []string {
	var out []string
	if !s.header.Found {
		out = append(out, "no log header found, the date and UTC offset are unknown")
	}
	if !s.hasCLI {
		out = append(out, "no 'CLI Params' line found, start parameters unknown")
		return out
	}
	if v, ok := s.params.Get("logStats"); !ok {
		out = append(out, fmt.Sprintf("-logStats is missing, no FPS timeline (recommended: -logStats %d)", recommendedLogStats))
	} else if n, err := strconv.Atoi(v); err != nil {
		out = append(out, fmt.Sprintf("-logStats %q is not a number of milliseconds (recommended: -logStats %d)", v, recommendedLogStats))
	} else if n <= 0 {
		// Seen on a live server on 5 December 2026: -logStats 0 wrote no stats line in six hours.
		out = append(out, fmt.Sprintf("-logStats %d switches the stats lines off, no FPS timeline (recommended: -logStats %d)", n, recommendedLogStats))
	} else if n > recommendedLogStats {
		out = append(out, fmt.Sprintf("-logStats %d gives a coarse timeline (recommended: -logStats %d)", n, recommendedLogStats))
	}
	if v, _ := s.params.Get("logTime"); v != "datetime" {
		out = append(out, "-logTime datetime is missing, log lines carry no date (recommended: -logTime datetime)")
	}
	return out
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
