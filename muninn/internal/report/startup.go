package report

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ravens-arma/ravens/muninn/internal/startup"
)

const (
	startupMinPhaseMs = 100 // phases shown in the report
	slowStartupS      = 120 // finding slow_startup from this start-up time on
	jsonStartupPhases = 10  // longest phases in findings.json
	maxPhaseDepth     = 4   // indentation steps shown
)

// printStartup prints the section on the server's start-up.
func (a *Analysis) printStartup(p func(string, ...any)) {
	st := a.start
	if st.ReadyLine == 0 && st.Failed == "" && len(st.Phases) == 0 && len(st.Modules) == 0 {
		return
	}
	p("")
	p("STARTUP (until the server listens)")
	if sec := st.Seconds(); sec > 0 {
		p("  ready after  %s (%s to %s, line %d)", fmtSeconds(sec), st.Start.Format("15:04:05"), st.Ready.Format("15:04:05"), st.ReadyLine)
	}
	if st.Failed != "" {
		p("  ! the server did not start: %s", st.Failed)
	}
	if st.InitOverflow > 0 {
		p("  ! script init budget: the static initializers of all scripts (vanilla and mods share one budget) did not fit;")
		p("    %d %s over, from line %d; the files these errors name only came last in compile order, they are not", st.InitOverflow,
			plural(st.InitOverflow, "initializer", "initializers"), st.InitOverflowLine)
		p("    the cause: remove a script-heavy mod or add one that frees vanilla's share (see docs/ADMIN.md)")
	}
	if st.InitGlobals > 0 {
		p("  ! script limit: the scripts compiled, but the engine crashed setting them up (#InitGlobals, line %d);", st.InitGlobals)
		p("    the modset has more distinct called functions and generic types than the engine holds, a limit vanilla and")
		p("    mods share; the file the stack trace names is not the cause (see docs/ADMIN.md)")
	}
	for i, m := range st.Modules {
		label := "scripts     "
		if i > 0 {
			label = "            "
		}
		line := fmt.Sprintf("  %s %s: %d files, %d classes, %d K static memory", label, m.Name, m.Files, m.Classes, m.StaticKB)
		if m.CompileMs > 0 {
			line += fmt.Sprintf(", compiled in %.0f ms", m.CompileMs)
		}
		p("%s", line)
	}
	if t := a.modScripts(); t != "" {
		p("               %s", t)
	}
	shown := false
	for _, ph := range st.Phases {
		if ph.Ms < startupMinPhaseMs {
			continue
		}
		if !shown {
			p("  phases       %d ms or more as the engine logs them (nested ones indented, they end before the phase they belong to)", startupMinPhaseMs)
			shown = true
		}
		p("    %s%9.1f ms  %s (line %d)", strings.Repeat("  ", min(ph.Depth, maxPhaseDepth)), ph.Ms, ph.Name, ph.Line)
	}
	if len(st.Gaps) > 0 {
		p("  silences     the longest stretches without a log line (the engine busy with something it does not log)")
		for _, g := range st.Gaps {
			p("    %8s  after line %d: %s", fmtSeconds(g.Dur.Seconds()), g.AfterLine, shorten(g.After, 120))
		}
	}
}

// modScripts says how many of the script files the mods ship (needs the packages).
func (a *Analysis) modScripts() string {
	if len(a.pkgs) == 0 {
		return ""
	}
	type ms struct {
		name string
		n    int
	}
	var list []ms
	total := 0
	for _, p := range a.pkgs {
		if n := len(p.Scripts); n > 0 {
			list = append(list, ms{p.DisplayName(), n})
			total += n
		}
	}
	if total == 0 {
		return "the mods ship no script files"
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].n > list[j].n })
	var parts []string
	for i, m := range list {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("%d more mods", len(list)-3))
			break
		}
		parts = append(parts, fmt.Sprintf("%s %d", m.name, m.n))
	}
	return fmt.Sprintf("the mods ship %d script files: %s", total, strings.Join(parts, ", "))
}

func fmtSeconds(s float64) string {
	if s >= 100 {
		return fmt.Sprintf("%.0f s", s)
	}
	return fmt.Sprintf("%.1f s", s)
}

type jsonStartup struct {
	ReadySeconds float64       `json:"ready_seconds,omitempty"`
	Failed       string        `json:"failed,omitempty"`
	InitOverflow int           `json:"init_budget_overflow,omitempty"`
	InitGlobals  int           `json:"init_globals_crash_line,omitempty"`
	Modules      []jsonModule  `json:"script_modules,omitempty"`
	ModScripts   int           `json:"mod_script_files,omitempty"`
	Phases       []jsonPhase   `json:"longest_phases,omitempty"`
	Silences     []jsonSilence `json:"silences,omitempty"`
}

type jsonModule struct {
	Name      string  `json:"name"`
	Files     int     `json:"files"`
	Classes   int     `json:"classes"`
	StaticKB  int     `json:"static_kb"`
	CompileMs float64 `json:"compile_ms,omitempty"`
}

type jsonPhase struct {
	Name  string  `json:"name"`
	Ms    float64 `json:"ms"`
	Depth int     `json:"depth"`
	Line  int     `json:"line"`
}

type jsonSilence struct {
	Seconds   float64 `json:"seconds"`
	AfterLine int     `json:"after_line"`
	After     string  `json:"after"`
}

func (a *Analysis) jsonStartup(red *redactor) *jsonStartup {
	st := a.start
	if st.ReadyLine == 0 && st.Failed == "" && len(st.Phases) == 0 && len(st.Modules) == 0 {
		return nil
	}
	j := &jsonStartup{ReadySeconds: r1(st.Seconds()), Failed: red.text(st.Failed), InitOverflow: st.InitOverflow,
		InitGlobals: st.InitGlobals}
	for _, m := range st.Modules {
		j.Modules = append(j.Modules, jsonModule{m.Name, m.Files, m.Classes, m.StaticKB, r1(m.CompileMs)})
	}
	for _, p := range a.pkgs {
		j.ModScripts += len(p.Scripts)
	}
	for _, p := range longestPhases(st.Phases, jsonStartupPhases) {
		j.Phases = append(j.Phases, jsonPhase{p.Name, r1(p.Ms), p.Depth, p.Line})
	}
	for _, g := range st.Gaps {
		j.Silences = append(j.Silences, jsonSilence{r1(g.Dur.Seconds()), g.AfterLine, red.text(shorten(g.After, evidenceLen))})
	}
	return j
}

// longestPhases returns the n longest phases, longest first.
func longestPhases(phases []startup.Phase, n int) []startup.Phase {
	ps := append([]startup.Phase(nil), phases...)
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].Ms > ps[j].Ms })
	if len(ps) > n {
		ps = ps[:n]
	}
	return ps
}

func (a *Analysis) startupFindings(red *redactor) []Finding {
	st := a.start
	var out []Finding
	if st.Failed != "" {
		out = append(out, Finding{ID: "startup_failed", Severity: "problem",
			Text: "the server did not start: " + red.text(st.Failed)})
	}
	if st.InitOverflow > 0 {
		out = append(out, Finding{ID: "init_budget_exceeded", Severity: "problem",
			Text: fmt.Sprintf("the script init budget is exceeded: %d static %s of the modset did not fit into the one init "+
				"function all scripts share; the files the errors name only came last in compile order and are not the cause",
				st.InitOverflow, plural(st.InitOverflow, "initializer", "initializers")),
			Evidence: []string{fmt.Sprintf("line %d: Too many instructions per function", st.InitOverflowLine)}})
	}
	if st.InitGlobals > 0 {
		out = append(out, Finding{ID: "script_limit_crash", Severity: "problem",
			Text: "the server crashed setting up the scripts (#InitGlobals): the modset has more distinct called functions " +
				"and generic types than the engine holds, a limit vanilla and all mods share; the file in the stack trace " +
				"is not the cause",
			Evidence: []string{fmt.Sprintf("line %d: Virtual Machine Exception in '#InitGlobals' (%s)", st.InitGlobals,
				red.text(st.InitGlobalsReason))}})
	}
	if sec := st.Seconds(); sec >= slowStartupS {
		f := Finding{ID: "slow_startup", Severity: "info",
			Text: fmt.Sprintf("the server needed %s to start", fmtSeconds(sec))}
		for _, p := range longestPhases(st.Phases, 3) {
			f.Evidence = append(f.Evidence, fmt.Sprintf("line %d: %s took %.0f ms", p.Line, p.Name, p.Ms))
		}
		if len(st.Gaps) > 0 {
			g := st.Gaps[0]
			f.Evidence = append(f.Evidence, fmt.Sprintf("line %d: %s without a log line after it", g.AfterLine, fmtSeconds(g.Dur.Seconds())))
		}
		out = append(out, f)
	}
	return out
}

// gameModule returns the Game script module, the one that holds the mods' scripts.
func gameModule(st startup.Summary) (startup.Module, bool) {
	for _, m := range st.Modules {
		if m.Name == "Game" {
			return m, true
		}
	}
	return startup.Module{}, false
}

func secondsOrDash(s float64) string {
	if s == 0 {
		return "--"
	}
	return fmt.Sprintf("%.1f", s)
}

// startupChange describes the start-up of b against a, "" when neither is known.
func startupChange(a, b startup.Summary) string {
	var parts []string
	if a.Seconds() > 0 && b.Seconds() > 0 {
		parts = append(parts, fmt.Sprintf("%+.1f s", b.Seconds()-a.Seconds()))
	}
	ma, okA := gameModule(a)
	mb, okB := gameModule(b)
	if okA && okB {
		parts = append(parts, fmt.Sprintf("compile %+.0f ms, script files %+d, classes %+d, static memory %+d K",
			mb.CompileMs-ma.CompileMs, mb.Files-ma.Files, mb.Classes-ma.Classes, mb.StaticKB-ma.StaticKB))
	}
	return strings.Join(parts, ", ")
}
