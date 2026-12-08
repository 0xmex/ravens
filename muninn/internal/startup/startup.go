// Package startup reads what a server's start-up cost from its log: the time until the server listens, the engine's
// PROFILING phases, the script modules (files, classes, static memory) and the longest silent stretches.
//
// The engine names no mod in these lines; costs per mod come from comparing sessions (muninn compare) or from
// start-ups with single mods left out.
package startup

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logfile"
)

// Phase is one "<name> took: N ms" line.
type Phase struct {
	Name  string
	Ms    float64
	Depth int // indentation in the log: nested phases have a larger depth than the phase they belong to
	Line  int
}

// Module is a script module line: "Module: Game; loaded 6189x files; 13475x classes; used 35255K of static memory".
type Module struct {
	Name      string
	Files     int
	Classes   int
	StaticKB  int
	CompileMs float64 // from "Compiling <Name> scripts took", 0 if missing
}

// Gap is a stretch without any log line.
type Gap struct {
	Dur       time.Duration
	AfterLine int    // the last line before the gap
	After     string // its text
}

// Summary is the start-up of one session.
type Summary struct {
	Start, Ready time.Time // first timestamp; the RPL server listening (else the world loaded)
	ReadyLine    int       // 0: the server never got ready (see Failed) or the log has no timestamps
	Failed       string    // "Unable to initialize the game" and the like, with the reason before it
	Phases       []Phase   // in log order, duplicates of nested repeats removed
	Modules      []Module
	Gaps         []Gap // the longest silent stretches before Ready, longest first, at most maxGaps
	// InitOverflow counts the "Too many instructions per function" errors: the script init budget ran out (one
	// generated init function holds the static initializers of the whole module, vanilla and mods). Each is one
	// initializer that did not fit, in compile order: the files they name are not the mods that filled the budget.
	InitOverflow     int
	InitOverflowLine int // the first of them
	// InitGlobals is the line of a script exception in '#InitGlobals' during start-up (0: none): the module compiled
	// but has more distinct called functions and generic types than the engine's tables hold (BI ARGF-881); the server
	// crashes. InitGlobalsReason is its "Reason:" line.
	InitGlobals       int
	InitGlobalsReason string
}

// Seconds is the start-up time, 0 if unknown.
func (s Summary) Seconds() float64 {
	if s.ReadyLine == 0 || s.Start.IsZero() {
		return 0
	}
	return s.Ready.Sub(s.Start).Seconds()
}

const (
	maxGaps = 5
	minGap  = 2 * time.Second
)

// initOverflowMsg ends a script error when the module's static initializers exceed the init function's limit
// (BI Feedback Tracker T200535; test server 6 December 2026).
const initOverflowMsg = "Too many instructions per function"

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

var (
	tookRe   = regexp.MustCompile(`^(.+?) took: ([0-9.]+) ms$`)
	innerRe  = regexp.MustCompile(`^[A-Z][A-Z0-9_]* *: `) // doubled channel of context lines: "WORLD        : Frame"
	moduleRe = regexp.MustCompile(`^Module: (\w+); loaded (\d+)x files; (\d+)x classes; used (\d+)K of static memory`)
)

// Collector reads the entries of one log in order.
type Collector struct {
	s        Summary
	done     bool
	prevTime time.Time
	prev     logfile.Entry
	lastErr  string
	compile  string         // the first script error of a failed compile ("Can't compile ... script module")
	loaded   *logfile.Entry // "Game::LoadEntities took", the fallback for Ready
	vme      int            // line of the last "Virtual Machine Exception", for its continuation lines
	vmeWhy   string
}

// Add reads one entry.
func (c *Collector) Add(e logfile.Entry) {
	if c.done {
		return
	}
	if e.HasTime {
		if c.s.Start.IsZero() {
			c.s.Start = e.Time
		}
		if !c.prevTime.IsZero() {
			if d := e.Time.Sub(c.prevTime); d >= minGap {
				c.addGap(Gap{Dur: d, AfterLine: c.prev.LineNo, After: innerRe.ReplaceAllString(strings.TrimSpace(c.prev.Text), "")})
			}
		}
		c.prevTime = e.Time
	}
	c.prev = e
	text := strings.TrimSpace(e.Text)
	if e.Channel == "" {
		c.continuation(text)
		return
	}
	c.vme = 0
	switch {
	case strings.HasPrefix(text, "Virtual Machine Exception"):
		c.vme, c.vmeWhy = e.LineNo, ""
		return
	case strings.HasPrefix(text, "Application crashed"):
		crash := strings.SplitN(text, "!", 2)[0] + "!"
		switch {
		case c.s.InitGlobals > 0:
			c.s.Failed = fmt.Sprintf("script limit for functions and generic types exceeded, exception in #InitGlobals (%s); %s",
				c.s.InitGlobalsReason, crash)
		case c.lastErr != "":
			c.s.Failed = c.lastErr + "; " + crash
		default:
			c.s.Failed = crash
		}
		c.done = true
		return
	case e.Channel == "NETWORK" && strings.HasPrefix(text, "Starting RPL server"):
		c.ready(e)
		return
	case e.Level == 'E' || e.Level == 'F':
		if strings.HasSuffix(text, initOverflowMsg) {
			if c.s.InitOverflow == 0 {
				c.s.InitOverflowLine = e.LineNo
			}
			c.s.InitOverflow++
		}
		if strings.HasPrefix(text, "Can't compile") && c.compile == "" {
			reason := c.lastErr
			if c.s.InitOverflow > 0 {
				// the last error names whatever came last in compile order, not the cause
				reason = fmt.Sprintf("script init budget exceeded, %d static %s did not fit", c.s.InitOverflow,
					plural(c.s.InitOverflow, "initializer", "initializers"))
			}
			c.compile = reason + " (" + strings.SplitN(text, "\n", 2)[0] + ")"
		}
		if strings.HasPrefix(text, "Unable to initialize the game") {
			c.s.Failed = text
			switch {
			case c.compile != "":
				c.s.Failed = c.compile + "; " + text
			case c.lastErr != "":
				c.s.Failed = c.lastErr + "; " + text
			}
			c.done = true
			return
		}
		c.lastErr = text
	}
	if m := moduleRe.FindStringSubmatch(text); m != nil {
		if m[1] == "GameLib" && len(c.s.Modules) > 0 {
			// the game is built again: a server started with a config first loads without mods, checks and
			// downloads them, then destroys the game and loads it with the mods (6 December 2026); only the last
			// load counts
			c.s.Modules, c.s.Phases = nil, nil
		}
		c.s.Modules = append(c.s.Modules, Module{Name: m[1], Files: atoi(m[2]), Classes: atoi(m[3]), StaticKB: atoi(m[4])})
		return
	}
	if e.Channel != "PROFILING" {
		return
	}
	m := tookRe.FindStringSubmatch(text)
	if m == nil {
		return
	}
	ms, _ := strconv.ParseFloat(m[2], 64)
	p := Phase{Name: m[1], Ms: ms, Depth: e.Depth, Line: e.LineNo}
	// the engine closes some phases twice, nested and outer, with the same name: keep the outer one
	if n := len(c.s.Phases); n > 0 && c.s.Phases[n-1].Name == p.Name && c.s.Phases[n-1].Line >= p.Line-2 {
		c.s.Phases[n-1] = p
	} else {
		c.s.Phases = append(c.s.Phases, p)
	}
	for i := range c.s.Modules {
		if p.Name == "Compiling "+c.s.Modules[i].Name+" scripts" {
			c.s.Modules[i].CompileMs = ms
		}
	}
	if p.Name == "Game::LoadEntities" {
		cp := e
		c.loaded = &cp
	}
}

// continuation reads the indented lines after an exception ("Reason:", "Function:").
func (c *Collector) continuation(t string) {
	if c.vme == 0 {
		return
	}
	switch {
	case strings.HasPrefix(t, "Reason:"):
		c.vmeWhy = strings.TrimSpace(strings.TrimPrefix(t, "Reason:"))
	case strings.HasPrefix(t, "Function:") && strings.Contains(t, "'#InitGlobals'") && c.s.InitGlobals == 0:
		c.s.InitGlobals, c.s.InitGlobalsReason = c.vme, c.vmeWhy
	}
}

func (c *Collector) ready(e logfile.Entry) {
	c.s.Ready, c.s.ReadyLine = e.Time, e.LineNo
	if !e.HasTime {
		c.s.ReadyLine = 0
	}
	c.done = true
}

func (c *Collector) addGap(g Gap) {
	gs := append(c.s.Gaps, g)
	for i := len(gs) - 1; i > 0 && gs[i].Dur > gs[i-1].Dur; i-- {
		gs[i], gs[i-1] = gs[i-1], gs[i]
	}
	if len(gs) > maxGaps {
		gs = gs[:maxGaps]
	}
	c.s.Gaps = gs
}

// Summary returns what was read. Without an RPL server line (a log cut short, or a client) the world loaded counts
// as ready.
func (c *Collector) Summary() Summary {
	s := c.s
	if s.ReadyLine == 0 && s.Failed == "" && c.loaded != nil && c.loaded.HasTime {
		s.Ready, s.ReadyLine = c.loaded.Time, c.loaded.LineNo
	}
	if s.ReadyLine == 0 {
		s.Gaps = nil // the stretches of a failed or unfinished start-up are not comparable
	} else {
		var gs []Gap
		for _, g := range s.Gaps {
			if g.AfterLine < s.ReadyLine {
				gs = append(gs, g)
			}
		}
		s.Gaps = gs
	}
	return s
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
