package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
	"github.com/ravens-arma/ravens/muninn/internal/report"
)

const eventsUsage = `usage: muninn events [-kind <kinds>] [-mod <name>] [-min N] [-from HH:MM] [-to HH:MM] [-addons <folder>]
                     <session log folder | console.log>
Lists the session's events with their times, like the event table under the charts. Kinds:
  hitch      Huginn hitch            alert   CryneX FPS alert      budget  a mod over its own budget
  exception  script exceptions       error   errors                warning warnings
  spawn, death, edit, pspawn, join, left   Huginn's counts per minute
Messages and Huginn's counts are one event per minute (and per mod), with the count.
`

// eventKinds are the kinds in the order of the list; the first four are the default, as on the page.
var eventKinds = []string{"hitch", "alert", "budget", "exception", "error", "warning", "spawn", "death", "edit", "pspawn", "join", "left", "client"}

// runEvents parses the events arguments and prints the list.
func runEvents(args []string, w io.Writer) error {
	fs := flag.NewFlagSet("events", flag.ContinueOnError)
	fs.SetOutput(w)
	kinds := fs.String("kind", "hitch,alert,budget,exception", "comma-separated kinds, or all")
	mod := fs.String("mod", "", "only events of this mod (as named in the list; vanilla and unknown work too)")
	minN := fs.Int("min", 0, "per-minute counts: only minutes with at least this many (spawn spam: -kind spawn -min 50)")
	from := fs.String("from", "", "only from this time of the server's clock (HH:MM)")
	to := fs.String("to", "", "only until this time of the server's clock (HH:MM); past midnight works (-from 23:00 -to 01:00)")
	var addons multi
	fs.Var(&addons, "addons", "folder with the mod packages, maps messages to mods (like muninn -addons); repeatable")
	fs.Usage = func() {
		io.WriteString(w, eventsUsage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return fmt.Errorf("give one session")
	}
	want := map[string]bool{}
	for _, k := range strings.Split(*kinds, ",") {
		k = strings.TrimSpace(strings.ToLower(k))
		switch {
		case k == "all":
			for _, x := range eventKinds {
				want[x] = true
			}
		case k == "":
		case contains(eventKinds, k):
			want[k] = true
		default:
			return fmt.Errorf("unknown kind %q (kinds: %s)", k, strings.Join(eventKinds, ", "))
		}
	}
	lo, hasFrom, err := clockOf(*from)
	if err != nil {
		return err
	}
	hi, hasTo, err := clockOf(*to)
	if err != nil {
		return err
	}

	path := consoleLog(fs.Arg(0))
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	in := report.Input{Name: path, R: f}
	if len(addons) > 0 {
		in.Mods = modpkg.Dirs(addons)
	}
	a, err := report.Analyse(in)
	if err != nil {
		return err
	}
	tl := a.Timeline()
	if tl == nil {
		return fmt.Errorf("%s: no timestamps or nothing with a time, no events", path)
	}
	multiDay := tl.End-tl.Start > 86400000 || time.UnixMilli(tl.Start).UTC().YearDay() != time.UnixMilli(tl.End).UTC().YearDay()
	var list []report.TEvent
	perKind := map[string]int{}
	for _, e := range tl.Events {
		if !want[e.Kind] || (*mod != "" && !strings.EqualFold(e.Mod, *mod)) || (e.N > 0 && e.N < *minN) {
			continue
		}
		t := time.UnixMilli(e.T).UTC()
		m := t.Hour()*60 + t.Minute()
		switch {
		case hasFrom && hasTo && lo <= hi && (m < lo || m > hi):
			continue
		case hasFrom && hasTo && lo > hi && m < lo && m > hi: // across midnight
			continue
		case hasFrom && !hasTo && m < lo, hasTo && !hasFrom && m > hi:
			continue
		}
		list = append(list, e)
		perKind[e.Kind]++
	}
	var parts []string
	for _, k := range eventKinds {
		if perKind[k] > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", k, perKind[k]))
		}
	}
	fmt.Fprintf(w, "Muninn (Ravens) - events of %s (server clock)\n", path)
	if len(list) == 0 {
		fmt.Fprintln(w, "  no events match")
		return nil
	}
	noun := "events"
	if len(list) == 1 {
		noun = "event"
	}
	fmt.Fprintf(w, "  %d %s: %s\n\n", len(list), noun, strings.Join(parts, ", "))
	sort.SliceStable(list, func(i, j int) bool { return list[i].T < list[j].T })
	format := "15:04:05"
	if multiDay {
		format = "2006-01-02 15:04:05"
	}
	fmt.Fprintf(w, "  %-*s  %-9s  %-24s %6s %7s  %-8s %s\n", len(format), "time", "kind", "mod", "count", "ms", "line", "message or details")
	for _, e := range list {
		n, ms := "", ""
		if e.N > 0 {
			n = fmt.Sprint(e.N)
		}
		if e.Ms > 0 {
			ms = fmt.Sprintf("%.0f", e.Ms)
		}
		fmt.Fprintf(w, "  %s  %-9s  %-24s %6s %7s  %-8d %s\n", time.UnixMilli(e.T).UTC().Format(format), e.Kind,
			cut(e.Mod, 24), n, ms, e.Line, cut(strings.Join(strings.Fields(e.Text), " "), 110))
	}
	return nil
}

// multi collects a repeatable flag.
type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// clockOf reads HH:MM as minutes of the day.
func clockOf(s string) (int, bool, error) {
	if s == "" {
		return 0, false, nil
	}
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, false, fmt.Errorf("time %q: use HH:MM", s)
	}
	return t.Hour()*60 + t.Minute(), true, nil
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
