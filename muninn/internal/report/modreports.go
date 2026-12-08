package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
)

// Mod reports: per mod the script exceptions and errors of the session, ready to pass on to its author, with a
// judgement whether to (decided with Ben, 7 December 2026). Muninn never sends anything: the admin copies a
// template, after checking that the server runs the mod's current version and that nobody reported it yet. Without
// that, a mod on many servers would get the same report from every admin.

// Report states of a mod.
const (
	ReportUpdate = "update_first" // a newer version is out: update, then see whether it still happens
	ReportCheck  = "check_first"  // the mod is a guess, or the stack runs through other mods: look closer first
	ReportReady  = "report"       // current version, the mod's own code
)

// maxReportItems and maxStack bound a report: the loudest messages and the first stack frames.
const (
	maxReportItems = 5
	maxStack       = 6
)

// ModReport is what one mod's author could be told.
type ModReport struct {
	ID         string // addon ID
	GUID       string
	Name       string
	Version    string // on the server
	Latest     string // on the Workshop or in the community data, "" when not checked
	LatestFrom string // "workshop" or "community data"
	Link       string
	State      string
	Why        string
	Exceptions int // while running and at start-up
	Errors     int
	Items      []ReportItem
}

// ReportItem is one kind of message of the mod.
type ReportItem struct {
	Kind      string // exception or error
	Text      string // as grouped: numbers as N, names removed
	Function  string // Class.Function of an exception
	Stack     []string
	Count     int
	Startup   int
	FirstLine int
	Via       string   // how it was put on the mod
	Others    []string // other mods the stack runs through
}

// ModReports builds the reports from the messages; only mods with exceptions or errors, most first. Needs the
// packages (the mod folder): without them no message is put on a mod.
func (a *Analysis) ModReports() []ModReport {
	if a.ix == nil {
		return nil
	}
	red := newRedactor(a.msgs)
	byID := map[string]*ModReport{}
	pkgOf := map[string]modpkg.Package{}
	for _, p := range a.pkgs {
		pkgOf[p.ID] = p
	}
	get := func(id string) *ModReport {
		if r := byID[id]; r != nil {
			return r
		}
		p := pkgOf[id]
		r := &ModReport{ID: id, GUID: p.GUID, Name: p.Name, Version: p.Version}
		if r.Name == "" {
			r.Name = id
		}
		if p.GUID != "" {
			r.Link = "https://reforger.armaplatform.com/workshop/" + p.GUID
		}
		byID[id] = r
		return r
	}
	for _, g := range a.msgs.Groups {
		if g.Mod == "" || g.Mod == "vanilla" || g.Mod == "unknown" {
			continue
		}
		if !g.Exception && g.Level != 'E' && g.Level != 'F' {
			continue
		}
		if len(g.LoadCounts) > 0 && len(g.Resources) == 0 && len(g.Paths) == 0 {
			// one text for many files ("Failed to open"): split by file below
			continue
		}
		r := get(g.Mod)
		it := ReportItem{Kind: "error", Text: red.text(shorten(g.Key, 400)), Count: g.Total(), Startup: g.Startup,
			FirstLine: g.FirstLine, Via: g.Via}
		if g.Exception {
			it.Kind = "exception"
			r.Exceptions += g.Total()
			if g.Function != "" {
				it.Function = strings.TrimPrefix(g.Class+"."+g.Function, ".")
			}
		} else {
			r.Errors += g.Total()
		}
		for i, p := range g.Paths {
			if i < maxStack {
				it.Stack = append(it.Stack, red.text(p))
			}
			for _, o := range a.ix.Owners(p) {
				if o != g.Mod && !contains(it.Others, o) {
					it.Others = append(it.Others, o)
				}
			}
		}
		r.Items = append(r.Items, it)
	}
	// errors per file being loaded: on the one mod that ships the file, or, when none does, the one whose prefab
	// named it; files of several mods stay out (the report could not say which one)
	for _, l := range loadErrors(a.msgs, a.ix) {
		if l.Example == nil || (l.Example.Level != 'E' && l.Example.Level != 'F') {
			continue
		}
		id, via := "", ""
		switch {
		case len(l.By) == 1:
			id, via = l.By[0], "loading"
		case len(l.By) == 0 && len(l.RefBy) == 1:
			id, via = l.RefBy[0], "referrer"
		default:
			continue
		}
		r := get(id)
		text := red.text(shorten(l.Example.Key, 200)) + ": " + red.text(l.File)
		if via == "referrer" {
			text += " (named by " + red.text(l.Ref) + ")"
		}
		r.Errors += l.Count()
		r.Items = append(r.Items, ReportItem{Kind: "error", Text: text, Count: l.Count(), Startup: l.Startup,
			FirstLine: l.Example.FirstLine, Via: via})
	}
	var out []ModReport
	for _, r := range byID {
		sort.SliceStable(r.Items, func(i, j int) bool {
			if (r.Items[i].Kind == "exception") != (r.Items[j].Kind == "exception") {
				return r.Items[i].Kind == "exception"
			}
			return r.Items[i].Count > r.Items[j].Count
		})
		if len(r.Items) > maxReportItems {
			r.Items = r.Items[:maxReportItems]
		}
		r.judge()
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].Exceptions+out[i].Errors, out[j].Exceptions+out[j].Errors
		if a != b {
			return a > b
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// SetLatest records the current versions (mod GUID -> version) and where they come from, and judges again.
func SetLatest(rs []ModReport, latest map[string]string, from string) {
	for i := range rs {
		if v := latest[rs[i].GUID]; v != "" {
			rs[i].Latest, rs[i].LatestFrom = v, from
		}
		rs[i].judge()
	}
}

// judge sets the state: a newer version first, then a guessed mod or a stack through other mods, else ready.
func (r *ModReport) judge() {
	if r.Latest != "" && r.Version != "" && versionNewer(r.Latest, r.Version) {
		r.State = ReportUpdate
		r.Why = fmt.Sprintf("the server runs %s, version %s is out (%s): update and see whether it still happens", r.Version, r.Latest, r.LatestFrom)
		return
	}
	var guessed, others []string
	sure := false
	for _, it := range r.Items {
		switch it.Via {
		case "path", "resource", "addon", "loading":
			sure = true
		default:
			guessed = append(guessed, it.Via)
		}
		for _, o := range it.Others {
			if !contains(others, o) {
				others = append(others, o)
			}
		}
	}
	switch {
	case !sure:
		r.State = ReportCheck
		var how []string
		for _, v := range uniq(guessed) {
			how = append(how, viaText[v])
		}
		r.Why = "the mod is inferred (" + strings.Join(uniq(how), "; ") + "): check that it is the mod's"
	case len(others) > 0:
		r.State = ReportCheck
		r.Why = "the stack runs through other mods too (" + strings.Join(others, ", ") + "): the cause can be one of them"
	default:
		r.State = ReportReady
		r.Why = "in the mod's own code"
		if r.Latest == "" {
			r.Why += "; compare the version with the Workshop page first"
		}
	}
}

// viaText explains how an inferred mod was found.
var viaText = map[string]string{
	"referrer": "a prefab or config of the mod names a file that is in no mod",
	"stack":    "its script is only deeper in the stack",
	"tag":      "the [Tag] of the line matches its script names",
	"":         "not sure",
}

func uniq(list []string) []string {
	var out []string
	for _, s := range list {
		if s != "" && !contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// versionNewer tells whether version a is newer than b (dot-separated, numbers compared as numbers).
func versionNewer(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(pa), len(pb)); i++ {
		var x, y string
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		var nx, ny int
		_, ex := fmt.Sscanf(x, "%d", &nx)
		_, ey := fmt.Sscanf(y, "%d", &ny)
		if ex == nil && ey == nil {
			if nx != ny {
				return nx > ny
			}
			continue
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// stateLabel names a state for people.
func stateLabel(s string) string {
	switch s {
	case ReportUpdate:
		return "UPDATE FIRST"
	case ReportCheck:
		return "CHECK FIRST"
	}
	return "READY TO REPORT"
}

// ReportsMarkdown is every report as one Markdown file (mod-reports.md, and the page's Mod authors tab): per mod
// the state and a template to copy.
func ReportsMarkdown(rs []ModReport, game, muninn string) string {
	var b strings.Builder
	b.WriteString("# Reports for mod authors\n\n")
	b.WriteString("Muninn sends nothing. Before you pass one of these on:\n\n")
	b.WriteString(BeforeReporting)
	b.WriteString("\n")
	for _, r := range rs {
		fmt.Fprintf(&b, "## %s %s: %s\n\n%s.\n\n", r.Name, r.Version, stateLabel(r.State), upperFirst(r.Why))
		b.WriteString("```text\n" + ReportText(r, game, muninn) + "```\n\n")
	}
	return b.String()
}

// BeforeReporting is the checklist before a report, shown with every set of templates.
const BeforeReporting = "1. Update the mod if the Workshop has a newer version, and check whether the error is still there.\n" +
	"2. Look whether it was reported already: the mod's Workshop page (description and comments), the mod's own Discord " +
	"or GitHub issues (often linked in the description), and the Arma Discord (#enf_showcases, where many mods have a " +
	"thread). If it was, add what is new there instead of a new report.\n" +
	"3. Report it where the author asks for reports, once, with the text below.\n"

// ReportText is the template for one mod: what happened, where, how often, with the game and mod versions. No
// player names, IDs or server addresses.
func ReportText(r ModReport, game, muninn string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Hi, our dedicated server logs errors from %s", r.Name)
	if r.Version != "" {
		fmt.Fprintf(&b, " (version %s)", r.Version)
	}
	if game != "" {
		fmt.Fprintf(&b, " on game version %s", game)
	}
	b.WriteString(":\n\n")
	for _, it := range r.Items {
		when := "while running"
		if it.Startup == it.Count {
			when = "at start-up"
		} else if it.Startup > 0 {
			when = fmt.Sprintf("%d at start-up, the rest while running", it.Startup)
		}
		fmt.Fprintf(&b, "- %s, %d times (%s):\n    %s\n", it.Kind, it.Count, when, it.Text)
		if it.Function != "" && !strings.Contains(it.Text, it.Function) {
			fmt.Fprintf(&b, "    in %s\n", it.Function)
		}
		for _, s := range it.Stack {
			fmt.Fprintf(&b, "    at %s\n", s)
		}
		if len(it.Others) > 0 {
			fmt.Fprintf(&b, "    (the stack also runs through %s)\n", strings.Join(it.Others, ", "))
		}
	}
	fmt.Fprintf(&b, "\nThe modset has more mods; I can send the full list or the log lines if that helps.\n"+
		"(Summary made with Muninn %s, github.com/ravens-arma/ravens.)\n", muninn)
	return b.String()
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// printModReports prints the FOR MOD AUTHORS section of report.txt: one line per mod, the templates are elsewhere.
func (a *Analysis) printModReports(p func(string, ...any)) {
	rs := a.reports()
	if len(rs) == 0 {
		return
	}
	p("")
	p("FOR MOD AUTHORS (templates: mod-reports.md, or the page's Mod authors tab; nothing is sent)")
	for _, r := range rs {
		p("  %-15s %s %s: %d exceptions, %d errors; %s", stateLabel(r.State), r.Name, r.Version, r.Exceptions, r.Errors, r.Why)
		if r.Link != "" {
			p("                  %s", r.Link)
		}
	}
	p("  before reporting: update to the newest version, and look whether it was reported already (the Workshop page,")
	p("  the mod's Discord or GitHub, the Arma Discord #enf_showcases)")
}

// reports are the mod reports, with the current versions when the caller set them.
func (a *Analysis) reports() []ModReport {
	if a.modReports == nil {
		a.modReports = a.ModReports()
		if a.latest != nil {
			SetLatest(a.modReports, a.latest, "workshop")
		}
	}
	return a.modReports
}

// SetLatestVersions gives the analysis the mods' current Workshop versions (muninn -workshop).
func (a *Analysis) SetLatestVersions(latest map[string]string) {
	a.latest = latest
	a.modReports = nil
}

// Reports are the mod reports of the session (for mod-reports.md and the page).
func (a *Analysis) Reports() []ModReport { return a.reports() }

type jsonModReport struct {
	Mod        string           `json:"mod"` // addon ID
	GUID       string           `json:"guid,omitempty"`
	Name       string           `json:"name"`
	Version    string           `json:"version,omitempty"`
	Latest     string           `json:"latest,omitempty"`
	LatestFrom string           `json:"latest_from,omitempty"`
	Link       string           `json:"link,omitempty"`
	State      string           `json:"state"` // update_first, check_first, report
	Why        string           `json:"why"`
	Exceptions int              `json:"exceptions"`
	Errors     int              `json:"errors"`
	Items      []jsonReportItem `json:"items"`
}

type jsonReportItem struct {
	Kind     string   `json:"kind"`
	Text     string   `json:"text"`
	Function string   `json:"function,omitempty"`
	Stack    []string `json:"stack,omitempty"`
	Count    int      `json:"count"`
	Startup  int      `json:"startup,omitempty"`
	Line     int      `json:"line"`
	Via      string   `json:"via,omitempty"`
	Others   []string `json:"others_in_stack,omitempty"`
}

func (a *Analysis) jsonModReports() []jsonModReport {
	var out []jsonModReport
	for _, r := range a.reports() {
		j := jsonModReport{Mod: r.ID, GUID: r.GUID, Name: r.Name, Version: r.Version, Latest: r.Latest, LatestFrom: r.LatestFrom,
			Link: r.Link, State: r.State, Why: r.Why, Exceptions: r.Exceptions, Errors: r.Errors}
		for _, it := range r.Items {
			j.Items = append(j.Items, jsonReportItem{Kind: it.Kind, Text: it.Text, Function: it.Function, Stack: it.Stack,
				Count: it.Count, Startup: it.Startup, Line: it.FirstLine, Via: it.Via, Others: it.Others})
		}
		out = append(out, j)
	}
	return out
}

// ModReportsMarkdown is mod-reports.md of the session, "" when no mod has exceptions or errors.
func (a *Analysis) ModReportsMarkdown() string {
	rs := a.reports()
	if len(rs) == 0 {
		return ""
	}
	return ReportsMarkdown(rs, a.s.game, Version)
}

// ModReportsJSON writes the reports for the page's Mod authors tab: per mod the state, why, the link and the
// template, and the checklist; "null" when the session has none. Not part of findings.json (the templates repeat it).
func (a *Analysis) ModReportsJSON(w io.Writer) error {
	type page struct {
		Name     string `json:"name"`
		GUID     string `json:"guid,omitempty"`
		Version  string `json:"version,omitempty"`
		Latest   string `json:"latest,omitempty"`
		Link     string `json:"link,omitempty"`
		State    string `json:"state"`
		Label    string `json:"label"`
		Why      string `json:"why"`
		Count    string `json:"count"`
		Template string `json:"template"`
	}
	rs := a.reports()
	if len(rs) == 0 {
		_, err := io.WriteString(w, "null")
		return err
	}
	out := struct {
		Before string `json:"before"`
		Mods   []page `json:"mods"`
	}{Before: BeforeReporting}
	for _, r := range rs {
		out.Mods = append(out.Mods, page{Name: r.Name, GUID: r.GUID, Version: r.Version, Latest: r.Latest, Link: r.Link, State: r.State,
			Label: stateLabel(r.State), Why: upperFirst(r.Why) + ".", Count: fmt.Sprintf("%d exceptions, %d errors", r.Exceptions, r.Errors),
			Template: ReportText(r, a.s.game, Version)})
	}
	return json.NewEncoder(w).Encode(out)
}
