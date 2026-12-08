package report

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logmsg"
	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
)

// ModSource gives the downloaded packages of the mods in a modset (muninn -addons, or the page's mod folder).
type ModSource interface {
	// Packages returns the packages of the given GUIDs that it has; packages it cannot read fully carry a Problem.
	Packages(guids []string) []modpkg.Package
}

const (
	textLoudest     = 10  // loudest message groups in the text report
	textStartup     = 5   // start-up error groups in the text report
	exampleTextLen  = 160 // example length in the text report
	textLoadFiles   = 5   // files with load errors in the text report
	floodPerMinute  = 30.0
	floodMinRunning = 10 * time.Minute
	floodMinCount   = 300
)

// loadPackages asks the source for the modset's packages.
// loadOrder returns the packages in the modset's load order, so that a file several mods ship goes to the one
// loaded last (it overrides the others).
func loadOrder(pkgs []modpkg.Package, s *session) []modpkg.Package {
	pos := map[string]int{}
	for _, a := range s.addons {
		pos[a.GUID] = a.Order
	}
	out := append([]modpkg.Package(nil), pkgs...)
	sort.SliceStable(out, func(i, j int) bool { return pos[out[i].GUID] < pos[out[j].GUID] })
	return out
}

func loadPackages(src ModSource, s *session) (pkgs []modpkg.Package, missing []string) {
	if src == nil {
		return nil, nil
	}
	var guids []string
	for _, a := range s.addons {
		if !vanillaGUID(a.GUID) && !a.Official {
			guids = append(guids, a.GUID)
		}
	}
	sort.Strings(guids)
	pkgs = src.Packages(guids)
	have := map[string]bool{}
	for _, p := range pkgs {
		have[p.GUID] = true
	}
	for _, g := range guids {
		if !have[g] {
			missing = append(missing, g)
		}
	}
	sort.Slice(pkgs, func(i, j int) bool {
		return strings.ToLower(pkgs[i].DisplayName()) < strings.ToLower(pkgs[j].DisplayName())
	})
	return pkgs, missing
}

// vanillaGUID tells the game's own addons (core, data) apart; they are no Workshop packages.
func vanillaGUID(g string) bool {
	return g == "5614BBCCBB55ED1C" || g == "58D0FB3206B6F859"
}

// requiredBy lists, per GUID, the mods of the modset that depend on it.
func requiredBy(pkgs []modpkg.Package) map[string][]string {
	out := map[string][]string{}
	for _, p := range pkgs {
		for _, d := range p.Deps {
			out[d.GUID] = append(out[d.GUID], p.DisplayName())
		}
	}
	return out
}

// printModset prints the packages read with -addons.
func (a *Analysis) printModset(p func(string, ...any)) {
	if a.pkgs == nil && a.missing == nil {
		return
	}
	p("")
	p("MODSET (from the mod packages)")
	req := requiredBy(a.pkgs)
	scripts := 0
	for _, m := range a.pkgs {
		scripts += len(m.Scripts)
		line := fmt.Sprintf("  %-32s %-10s %s  %d scripts", m.DisplayName(), orDash(m.Version), m.GUID, len(m.Scripts))
		if r := req[m.GUID]; len(r) > 0 {
			sort.Strings(r)
			line += "  required by " + strings.Join(r, ", ")
		}
		p("%s", line)
		if m.Problem != "" {
			p("    ! %s", m.Problem)
		}
	}
	p("  %d packages, %d script files", len(a.pkgs), scripts)
	if len(a.missing) > 0 {
		p("  ! no package found for %d mods of the modset: %s", len(a.missing), strings.Join(a.missing, ", "))
	}
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// printMessages prints the warnings, errors and the loudest messages.
func (a *Analysis) printMessages(p func(string, ...any)) {
	m := a.msgs
	p("")
	p("MESSAGES (start-up: before the world was loaded)")
	if len(m.Groups) == 0 {
		p("  none")
		return
	}
	p("  start-up     errors %d, warnings %d, exceptions %d", m.Startup.Errors, m.Startup.Warnings, m.Startup.Exceptions)
	run := fmt.Sprintf("  running      errors %d, warnings %d, exceptions %d, other lines %d", m.Running.Errors,
		m.Running.Warnings, m.Running.Exceptions, m.Running.Other)
	if m.RunningFor >= time.Minute {
		run += fmt.Sprintf(" in %s (%.1f lines per minute)", m.RunningFor.Round(time.Second), m.PerMinute(m.Running.All()))
	}
	p("%s", run)
	if m.Boundary == 0 {
		p("  ! no world load seen: all messages count as start-up")
	}
	if len(m.PerMod) > 0 {
		p("  warnings, errors and exceptions while running, by mod:")
		for _, mod := range sortedMods(m.PerMod) {
			c := m.PerMod[mod]
			p("    %-28s errors %d, warnings %d, exceptions %d", mod, c.Errors, c.Warnings, c.Exceptions)
		}
	}
	if !m.ModsKnown && m.Running.Errors+m.Running.Warnings+m.Running.Exceptions > 0 {
		p("  ! mods unknown: run muninn -addons <mod folder> to map messages to mods by their script paths")
	}
	loud := 0
	for _, g := range m.Groups {
		if g.Running > 0 {
			loud++
		}
	}
	if loud > 0 {
		p("  loudest while running:")
		for i, g := range m.Groups {
			if i == textLoudest || g.Running == 0 {
				break
			}
			p("    %6d %s %s %-9s %-14s %s (line %d)", g.Running, rate(m, g.Running), levelText(g), g.Channel,
				modText(g), shorten(g.Example, exampleTextLen), g.FirstLine)
		}
	}
	var startup []*logmsg.Group
	for _, g := range m.Groups {
		if g.Startup > 0 && (g.Level == 'E' || g.Level == 'F' || g.Exception) {
			startup = append(startup, g)
		}
	}
	sort.SliceStable(startup, func(i, j int) bool { return startup[i].Startup > startup[j].Startup })
	if len(startup) > 0 {
		p("  most frequent errors at start-up:")
		for i, g := range startup {
			if i == textStartup {
				break
			}
			p("    %6d %s %-9s %-14s %s (line %d)", g.Startup, levelText(g), g.Channel, modText(g),
				shorten(g.Example, exampleTextLen), g.FirstLine)
		}
	}
	if le := loadErrors(m, a.ix); len(le) > 0 {
		p("  errors while loading files (the file the engine was loading; the mods that ship it, in load order):")
		for i, l := range le {
			if i == textLoadFiles {
				p("    ... %d more files", len(le)-textLoadFiles)
				break
			}
			p("    %6d  %s", l.Count(), l.File)
			p("            %s", l.byText(m.ModsKnown))
			p("            e.g. %s %-9s %s (line %d)", levelText(l.Example), l.Example.Channel,
				shorten(l.Example.Example, exampleTextLen-20), l.Example.FirstLine)
		}
	}
	if m.Overflow > 0 {
		p("  ! %d messages beyond %d distinct kinds not listed", m.Overflow, 5000)
	}
}

// loadError sums the errors and warnings that came while the engine loaded one file.
type loadError struct {
	File             string
	By               []string // mods that ship it, in load order; empty: none (the game's file or missing)
	Ref              string   // the prefab or config loaded right before that named it, "" when unknown
	RefBy            []string // mods that ship Ref
	Startup, Running int
	Example          *logmsg.Group // the group with the most messages for this file
	exampleN         int
}

func (l loadError) Count() int { return l.Startup + l.Running }

func (l loadError) byText(modsKnown bool) string {
	switch {
	case !modsKnown:
		return "shipped by: unknown (give the mod folder: muninn -addons, or the page's mod folder)"
	case len(l.By) == 0 && len(l.RefBy) == 1:
		return fmt.Sprintf("in no mod of the modset (missing or a wrong path), named by %s of %s", l.Ref, l.RefBy[0])
	case len(l.By) == 0 && len(l.RefBy) > 1:
		return fmt.Sprintf("in no mod of the modset (missing or a wrong path), named by %s, which %d mods change: %s (the reference is in one of them)",
			l.Ref, len(l.RefBy), strings.Join(l.RefBy, ", "))
	case len(l.By) == 0:
		return "shipped by no mod of the modset: a game file, or the mod is missing from the mod folder"
	case len(l.By) == 1:
		return "shipped by " + l.By[0]
	case len(l.By) > 6:
		return fmt.Sprintf("shipped by %d mods: %s, ... (the error is in one of them)", len(l.By), strings.Join(l.By[:6], ", "))
	}
	return fmt.Sprintf("shipped by %d mods: %s (the error is in one of them)", len(l.By), strings.Join(l.By, ", "))
}

// loadErrors groups the errors and warnings by the file being loaded, most messages first.
func loadErrors(m logmsg.Summary, ix ownerIndex) []loadError {
	byFile := map[string]*loadError{}
	var order []*loadError
	for _, g := range m.Groups {
		if g.Exception || g.Level == 0 {
			continue
		}
		for k, n := range g.LoadCounts {
			l := byFile[k]
			if l == nil {
				l = &loadError{File: fileName(g, k), Ref: g.LoadRefs[k]}
				if ix != nil {
					l.By = ix.Owners(l.File)
					if len(l.By) == 0 && l.Ref != "" && logmsg.Missing(g.Key) {
						l.RefBy = ix.Owners(l.Ref)
					}
				}
				byFile[k] = l
				order = append(order, l)
			}
			l.Startup += n[0]
			l.Running += n[1]
			if l.Example == nil || n[0]+n[1] > l.exampleN {
				l.Example, l.exampleN = g, n[0]+n[1]
			}
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		if order[i].Count() != order[j].Count() {
			return order[i].Count() > order[j].Count()
		}
		return order[i].File < order[j].File
	})
	out := make([]loadError, len(order))
	for i, l := range order {
		out[i] = *l
	}
	return out
}

// ownerIndex is the part of the package index loadErrors needs.
type ownerIndex interface{ Owners(path string) []string }

// fileName returns the file name as logged (the counts are keyed in lower case).
func fileName(g *logmsg.Group, key string) string {
	for _, f := range g.Loading {
		if strings.ToLower(f) == key {
			return f
		}
	}
	return key
}

func sortedMods(pm map[string]logmsg.Counts) []string {
	var mods []string
	for k := range pm {
		mods = append(mods, k)
	}
	sort.Slice(mods, func(i, j int) bool {
		a, b := pm[mods[i]].All(), pm[mods[j]].All()
		if a != b {
			return a > b
		}
		return mods[i] < mods[j]
	})
	return mods
}

func rate(m logmsg.Summary, n int) string {
	if r := m.PerMinute(n); r > 0 {
		return fmt.Sprintf("%7.1f/min", r)
	}
	return "        --"
}

func levelText(g *logmsg.Group) string {
	switch {
	case g.Exception:
		return "X"
	case g.Level != 0:
		return string(g.Level)
	}
	return "-"
}

func modText(g *logmsg.Group) string {
	if g.Via == "stack" {
		return g.Mod + "*"
	}
	return g.Mod
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// messageFindings derives findings from the messages.
func (a *Analysis) messageFindings(red *redactor) []Finding {
	m := a.msgs
	var out []Finding
	if m.ExceptionsRun > 0 {
		f := Finding{ID: "script_exceptions", Severity: "warning",
			Text: fmt.Sprintf("%d script exceptions while running", m.ExceptionsRun)}
		var parts []string
		for _, g := range m.Groups {
			if !g.Exception || g.Running == 0 {
				continue
			}
			if len(parts) < 3 {
				parts = append(parts, fmt.Sprintf("%s (%d, %s)", red.text(g.Key), g.Running, modText(g)))
				f.Evidence = append(f.Evidence, fmt.Sprintf("line %d: %s", g.FirstLine, red.text(shorten(g.Key, evidenceLen))))
			}
		}
		f.Text += ": " + strings.Join(parts, "; ")
		out = append(out, f)
	}
	if m.RunningFor >= floodMinRunning {
		n := 0
		for _, g := range m.Groups {
			if g.Running < floodMinCount || m.PerMinute(g.Running) < floodPerMinute {
				continue
			}
			if n == 3 {
				break
			}
			n++
			out = append(out, Finding{ID: "log_flood", Severity: "warning",
				Text: fmt.Sprintf("%s logs %.0f lines per minute (%d while running, %s): %s", modOrChannel(g),
					m.PerMinute(g.Running), g.Running, g.Channel, red.text(shorten(g.Key, 120))),
				Evidence: []string{fmt.Sprintf("line %d", g.FirstLine)}})
		}
	}
	if e := m.Startup.Errors + m.Startup.Exceptions; e > 0 {
		var parts []string
		for _, g := range m.Groups {
			if g.Startup > 0 && (g.Level == 'E' || g.Level == 'F' || g.Exception) && len(parts) < 3 {
				parts = append(parts, fmt.Sprintf("%s (%d)", red.text(shorten(g.Key, 100)), g.Startup))
			}
		}
		out = append(out, Finding{ID: "startup_errors", Severity: "info",
			Text: fmt.Sprintf("%d errors at start-up, e.g. %s", e, strings.Join(parts, "; "))})
	}
	if le := loadErrors(m, a.ix); len(le) > 0 {
		sev, running := "info", 0
		var parts, ev []string
		for i, l := range le {
			running += l.Running
			if i < 3 {
				parts = append(parts, fmt.Sprintf("%s (%d, %s): %s", red.text(l.File), l.Count(), l.byText(m.ModsKnown),
					red.text(shorten(l.Example.Key, 100))))
				ev = append(ev, fmt.Sprintf("line %d", l.Example.FirstLine))
			}
		}
		if running > 0 {
			sev = "warning"
		}
		out = append(out, Finding{ID: "load_errors", Severity: sev, Evidence: ev,
			Text: fmt.Sprintf("errors while loading %d files (%d while running), usually a mod written for an older game version or a missing dependency: %s",
				len(le), running, strings.Join(parts, "; "))})
	}
	if !m.ModsKnown && m.Running.Errors+m.Running.Warnings+m.Running.Exceptions > 0 {
		out = append(out, Finding{ID: "mods_unknown", Severity: "info",
			Text: "messages are not mapped to mods: run muninn with -addons <mod folder> (or pick the mod folder on the page)"})
	}
	return out
}

func modOrChannel(g *logmsg.Group) string {
	if g.Mod != "unknown" {
		return g.Mod
	}
	return "a message"
}

// redactor removes what could identify players or the admin from texts meant to be shared: player names and
// identity IDs seen in the engine's player lines, any UUID, user folders in paths, and quoted strings that do not
// look like code (identifiers with "_", "." or "/", camelCase names, resource paths).
type redactor struct {
	names []string
}

var (
	uuidRe     = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)
	homeRe     = regexp.MustCompile(`(?i)(/home/|/Users/|[A-Z]:\\Users\\)[^/\\\s'"]+`)
	quotedRe   = regexp.MustCompile(`'([^']*)'`)
	codeLikeRe = regexp.MustCompile(`^[A-Za-z_#{][A-Za-z0-9_./:#{}-]*$`)
	camelRe    = regexp.MustCompile(`[a-z][A-Z]`)
	letterRe   = regexp.MustCompile(`\pL`)
)

func newRedactor(m logmsg.Summary) *redactor {
	r := &redactor{}
	for _, n := range m.Players {
		if len(strings.TrimSpace(n)) >= 2 {
			r.names = append(r.names, n)
		}
	}
	// longest first, so "Ben Smith" goes before "Ben"
	sort.Slice(r.names, func(i, j int) bool { return len(r.names[i]) > len(r.names[j]) })
	return r
}

func (r *redactor) text(s string) string {
	for _, n := range r.names {
		s = strings.ReplaceAll(s, n, "<player>")
	}
	s = uuidRe.ReplaceAllString(s, "<id>")
	s = homeRe.ReplaceAllString(s, "~")
	s = quotedRe.ReplaceAllStringFunc(s, func(q string) string {
		in := q[1 : len(q)-1]
		if in == "" || in == "<player>" || in == "<id>" || !letterRe.MatchString(in) {
			// no letters, no name: '<<', '==' (7 December 2026, merge conflict markers in a prefab)
			return q
		}
		if codeLikeRe.MatchString(in) && (strings.ContainsAny(in, "_./:#{") || camelRe.MatchString(in)) {
			return q
		}
		return "'…'"
	})
	return s
}
