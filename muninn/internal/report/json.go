package report

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/huginn"
	"github.com/ravens-arma/ravens/muninn/internal/logfile"
	"github.com/ravens-arma/ravens/muninn/internal/logmsg"
	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
	"github.com/ravens-arma/ravens/muninn/internal/nearby"
)

// SchemaVersion is the version of the findings.json layout; it grows only when fields change meaning or go away.
const SchemaVersion = 1

const (
	jsonAddons     = 10  // mods in entities_per_addon: Huginn's census lines name the 10 largest
	evidenceLen    = 240 // longest evidence line
	growthPerHour  = 500 // entities per hour from which a mod's growth is a finding
	growthMinSpan  = 30 * time.Minute
	loadMinR       = 0.5 // correlation from which the entity load is a finding
	hitchShareWarn = 5.0 // percent of stats intervals with a hitch
)

// Findings is the content of findings.json: compact, no raw logs, meant to be handed to an AI or pasted into a chat.
// Paths are shortened and passwords and addresses removed, so it can be shared.
type Findings struct {
	Tool        string         `json:"tool"`
	Version     string         `json:"version"`
	Schema      int            `json:"schema"`
	About       jsonAbout      `json:"about"` // what the file is and how to read it, for an AI without other context
	Session     jsonSession    `json:"session"`
	Limits      Options        `json:"limits"` // list lengths, so a reader knows the lists are cut
	Parameters  []string       `json:"parameters,omitempty"`
	Modset      []jsonAddon    `json:"modset,omitempty"`
	Performance *jsonPerf      `json:"performance,omitempty"`
	Huginn      *jsonHuginn    `json:"huginn,omitempty"`
	Clients     *jsonClients   `json:"clients,omitempty"`
	Network     *jsonNetwork   `json:"network,omitempty"`
	Startup     *jsonStartup   `json:"startup,omitempty"`
	Messages    *jsonMsgs      `json:"messages,omitempty"`
	OtherMods   *jsonOtherMods `json:"other_mods,omitempty"`
	// ModReports: per mod its exceptions and errors for its author, with whether to report (needs the mod folder)
	ModReports []jsonModReport `json:"mod_reports,omitempty"`
	Findings   []Finding       `json:"findings"`
}

type jsonSession struct {
	Log        string `json:"log"`
	Game       string `json:"game_version,omitempty"` // the game's version, as the community data keys it
	Start      string `json:"start,omitempty"`
	UTCOffset  string `json:"utc_offset,omitempty"`
	End        string `json:"end,omitempty"`
	DurationS  int    `json:"duration_s,omitempty"`
	Timestamps string `json:"timestamps"`
	LogLines   int    `json:"log_lines"`
}

type jsonAddon struct {
	Name       string   `json:"name"`
	GUID       string   `json:"guid"`
	ID         string   `json:"addon_id,omitempty"` // from the package (addon.gproj)
	Version    string   `json:"version,omitempty"`
	Official   bool     `json:"official,omitempty"`    // the game's own addon (core, data, a DLC such as Rally): no mod
	Requires   []string `json:"requires,omitempty"`    // GUIDs
	RequiredBy []string `json:"required_by,omitempty"` // names of mods in the modset
	Scripts    *int     `json:"scripts,omitempty"`
	Package    string   `json:"package,omitempty"` // "not_in_folder" when the mod folder given to Muninn had no package for it, or what was not readable
}

type jsonMsgs struct {
	ModsKnown      bool                  `json:"mods_known"` // messages mapped to mods through package script lists
	RunningMinutes float64               `json:"running_minutes,omitempty"`
	Startup        jsonCounts            `json:"startup"`
	Running        jsonCounts            `json:"running"`
	ByMod          map[string]jsonCounts `json:"by_mod,omitempty"` // running phase, warnings and up
	Loudest        []jsonMsg             `json:"loudest"`
	LoadErrors     []jsonLoadErr         `json:"load_errors,omitempty"` // errors and warnings by the file being loaded
}

type jsonCounts struct {
	Errors     int `json:"errors"`
	Warnings   int `json:"warnings"`
	Exceptions int `json:"exceptions"`
	Other      int `json:"other"`
}

type jsonMsg struct {
	Channel   string   `json:"channel"`
	Level     string   `json:"level"` // E, W, X (script exception), - (plain line)
	Text      string   `json:"text"`  // numbers as N, names and IDs removed
	Mod       string   `json:"mod"`   // addon ID, vanilla or unknown
	Via       string   `json:"via,omitempty"`
	Running   int      `json:"running"`
	PerMinute float64  `json:"per_minute,omitempty"`
	Startup   int      `json:"startup"`
	Line      int      `json:"line"`
	Paths     []string `json:"paths,omitempty"`
	Loading   string   `json:"loading,omitempty"`    // the file the engine was loading when it came
	LoadingBy []string `json:"loading_by,omitempty"` // mods that ship it, in load order
}

type jsonLoadErr struct {
	File string   `json:"file"`
	By   []string `json:"by"` // mods that ship it, in load order (empty: no mod of the modset, or mods unknown)
	// NamedBy: when no mod ships it, the prefab or config loaded right before that named it, and the mods that ship that
	NamedBy   string   `json:"named_by,omitempty"`
	NamedByIn []string `json:"named_by_in,omitempty"`
	Startup   int      `json:"startup"`
	Running   int      `json:"running"`
	Example   string   `json:"example"`
	Line      int      `json:"line"`
}

type jsonPerf struct {
	Samples        int                `json:"samples"`
	IntervalS      float64            `json:"interval_s,omitempty"`
	FrameMaxMs     map[string]float64 `json:"frame_max_ms"`
	HitchShare     float64            `json:"hitch_share_percent"`
	FPSMedian      float64            `json:"fps_median"`
	MaxFPS         float64            `json:"max_fps,omitempty"`
	Peak           map[string]int     `json:"peak"`
	Entities       *jsonEntities      `json:"entities,omitempty"`
	MemMBPerHour   float64            `json:"mem_mb_per_hour,omitempty"`
	WorstIntervals []jsonInterval     `json:"worst_intervals"`
}

type jsonEntities struct {
	Min       int     `json:"min"`
	Max       int     `json:"max"`
	MsPer1000 float64 `json:"ms_per_1000,omitempty"`
	R         float64 `json:"r,omitempty"`
}

type jsonInterval struct {
	Time       string  `json:"time,omitempty"`
	Line       int     `json:"line"`
	FrameMaxMs float64 `json:"frame_max_ms"`
	FrameAvgMs float64 `json:"frame_avg_ms"`
	FPS        float64 `json:"fps"`
	Players    int     `json:"players"`
	AI         int     `json:"ai"`
	Entities   int     `json:"entities"`
}

type jsonHuginn struct {
	Version          string            `json:"version,omitempty"`
	Settings         map[string]string `json:"settings,omitempty"` // huginn.json in effect
	Minutes          int               `json:"minutes"`
	WorstMs          float64           `json:"worst_ms"`
	SelfMs           int               `json:"self_ms"`
	HitchEvents      int               `json:"hitch_events"`
	Events           map[string]int    `json:"events,omitempty"`
	Hitches          []jsonHitch       `json:"hitches,omitempty"`
	ModsInHitches    map[string]int    `json:"mods_in_hitches,omitempty"`
	EntitiesPerAddon []jsonGrowth      `json:"entities_per_addon,omitempty"`
}

type jsonHitch struct {
	Time      string         `json:"time,omitempty"`
	Ms        float64        `json:"ms"`
	Frames    int            `json:"frames"`
	BaseMs    float64        `json:"base_ms"`
	Players   *int           `json:"players,omitempty"`
	AI        *int           `json:"ai_soldiers,omitempty"`
	BeforeMs  float64        `json:"worst_before_ms"`
	During    map[string]int `json:"during,omitempty"`
	Before10s map[string]int `json:"before_10s,omitempty"`
	Mods      map[string]int `json:"mods,omitempty"`
	Entities  *int           `json:"entities_with_prefab,omitempty"`
	LogAround *jsonNear      `json:"log_around,omitempty"`
	Evidence  string         `json:"evidence"`
}

// jsonNear is what was logged from 2 s before a hitch to Huginn's line, normalized and redacted like the messages.
type jsonNear struct {
	Messages int            `json:"messages"`
	Kinds    int            `json:"kinds"`
	Lines    []jsonNearLine `json:"lines"`
}

type jsonNearLine struct {
	OffsetS float64 `json:"offset_s"` // from the first hitch frame
	Count   int     `json:"count"`
	Level   string  `json:"level"`
	Text    string  `json:"text"`
	Line    int     `json:"line"`
}

// nearInJSON is how many message kinds a hitch lists in findings.json.
const nearInJSON = 5

type jsonGrowth struct {
	Addon   string   `json:"addon"`
	GUID    string   `json:"guid,omitempty"`
	First   *int     `json:"first,omitempty"`
	Last    int      `json:"last"`
	PerHour *float64 `json:"per_hour,omitempty"`
}

// JSON writes findings.json.
func (a *Analysis) JSON(w io.Writer) error {
	b, err := json.MarshalIndent(a.Findings(), "", " ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", b)
	return err
}

// Findings builds the content of findings.json.
func (a *Analysis) Findings() Findings {
	s, sum := a.s, a.sum
	f := Findings{Tool: "muninn", Version: Version, Schema: SchemaVersion, About: about(false), Limits: a.opts}

	f.Session = jsonSession{Log: shortName(s.path), Game: s.game, Timestamps: s.format.String(), LogLines: s.lines}
	if s.header.Found {
		f.Session.Start = s.header.Start.Format(time.RFC3339)
		f.Session.UTCOffset = offset(s.header.Offset())
	}
	if !sum.Last.IsZero() && s.format == logfile.FormatDateTime {
		f.Session.End = sum.Last.Format(time.RFC3339)
		if s.header.Found {
			f.Session.DurationS = int(sum.Last.Sub(s.header.Start).Seconds())
		}
	}

	if s.hasCLI {
		for _, p := range s.params.Shareable() {
			f.Parameters = append(f.Parameters, "-"+p.Name)
			if p.Value != "" {
				f.Parameters = append(f.Parameters, p.Value)
			}
		}
	}
	pkgByGUID := map[string]modpkg.Package{}
	for _, p := range a.pkgs {
		pkgByGUID[p.GUID] = p
	}
	missing := map[string]bool{}
	for _, g := range a.missing {
		missing[g] = true
	}
	req := requiredBy(a.pkgs)
	for _, ad := range s.addons {
		j := jsonAddon{Name: ad.Name, GUID: ad.GUID, Official: ad.Official}
		if p, ok := pkgByGUID[ad.GUID]; ok {
			n := len(p.Scripts)
			j.ID, j.Version, j.Scripts, j.Package = p.ID, p.Version, &n, p.Problem
			for _, d := range p.Deps {
				j.Requires = append(j.Requires, d.GUID)
			}
		} else if missing[ad.GUID] {
			j.Package = "not_in_folder"
		}
		j.RequiredBy = req[ad.GUID]
		sort.Strings(j.RequiredBy)
		f.Modset = append(f.Modset, j)
	}
	sort.Slice(f.Modset, func(i, j int) bool {
		return strings.ToLower(f.Modset[i].Name) < strings.ToLower(f.Modset[j].Name)
	})

	if sum.Count > 0 {
		f.Performance = a.jsonPerformance()
	}
	if len(s.huginn) > 0 {
		f.Huginn = a.jsonHuginn()
	}

	red := newRedactor(a.msgs)
	f.Startup = a.jsonStartup(red)
	if len(a.msgs.Groups) > 0 {
		f.Messages = a.jsonMessages(red)
	}
	f.OtherMods = a.jsonOtherMods()
	f.ModReports = a.jsonModReports()
	f.Clients = a.jsonClients()
	f.Network = a.jsonNetwork()
	f.Findings = a.allFindings(red)
	return f
}

// allFindings is every finding of the session, in the order of findings.json, each with its advice.
func (a *Analysis) allFindings(red *redactor) []Finding {
	s := a.s
	out := append([]Finding{}, a.findings...)
	out = append(out, a.moreFindings()...)
	out = append(out, a.startupFindings(red)...)
	out = append(out, a.messageFindings(red)...)
	out = append(out, a.otherModFindings()...)
	out = append(out, a.clientFindings()...)
	out = append(out, a.networkFindings()...)
	for i := range out {
		if out[i].Evidence == nil && strings.HasPrefix(out[i].ID, "log") && s.hasCLI {
			out[i].Evidence = []string{"command line: " + short(s.params.Shareable().String())}
		}
		if out[i].Advice == "" {
			out[i].Advice = advice[out[i].ID]
		}
	}
	return out
}

func (a *Analysis) jsonPerformance() *jsonPerf {
	s, sum := a.s, a.sum
	p := &jsonPerf{
		Samples:    sum.Count,
		IntervalS:  r1(sum.Interval.Seconds()),
		FrameMaxMs: map[string]float64{"p50": r1(sum.FrameMaxP50), "p95": r1(sum.FrameMaxP95), "p99": r1(sum.FrameMaxP99), "worst": r1(sum.FrameMaxWorst)},
		HitchShare: r1(pct(sum.Spikes, sum.Count)),
		FPSMedian:  r1(sum.FPSMedian),
		MaxFPS:     s.maxFPS(),
		Peak:       map[string]int{"players": sum.MaxPlayers, "ai": sum.MaxAI, "ai_characters": sum.MaxAIChar, "vehicles": sum.MaxVeh},
	}
	if sum.EntitiesMax > 0 {
		p.Entities = &jsonEntities{Min: sum.EntitiesMin, Max: sum.EntitiesMax}
		if sum.Load.Valid {
			p.Entities.MsPer1000, p.Entities.R = r2(sum.Load.MsPer1000), r2(sum.Load.R)
		}
	}
	p.MemMBPerHour = r1(sum.MemGrowthKBPerHour / 1024)
	p.WorstIntervals = []jsonInterval{}
	for _, sm := range sum.Worst[:min(a.opts.Intervals, len(sum.Worst))] {
		p.WorstIntervals = append(p.WorstIntervals, jsonInterval{
			Time: a.jsonTime(sm.Time), Line: sm.LineNo, FrameMaxMs: r1(sm.FrameMax), FrameAvgMs: r1(sm.FrameAvg),
			FPS: r1(sm.FPS), Players: sm.Players, AI: sm.AI, Entities: sm.StreamDynamic,
		})
	}
	return p
}

func (a *Analysis) jsonHuginn() *jsonHuginn {
	red := newRedactor(a.msgs)
	h := a.s.hgn
	j := &jsonHuginn{Version: h.ModVersion, Settings: h.Config, Minutes: h.Minutes, WorstMs: r1(h.WorstMs), SelfMs: h.SelfMs,
		HitchEvents: max(h.Events, len(h.Hitches)), Events: h.EventTotals}
	for i, x := range h.Hitches {
		if i == a.opts.Hitches {
			break
		}
		jh := jsonHitch{Time: a.jsonTime(x.Time), Ms: x.Ms, Frames: x.Frames, BaseMs: x.BaseMs, BeforeMs: x.BeforeMs,
			Evidence: fmt.Sprintf("line %d: %s", x.LineNo, short(x.Text))}
		if x.Players >= 0 {
			jh.Players = &h.Hitches[i].Players
		}
		if x.AI >= 0 {
			jh.AI = &h.Hitches[i].AI
		}
		if x.HasEvents {
			jh.During, jh.Before10s, jh.Mods = countMap(x.During), countMap(x.Before), countMap(x.Mods)
		}
		if c := huginn.Nearest(h.Censuses, x.Time, censusNearLimit); c >= 0 {
			n := h.Censuses[c].WithPrefab()
			jh.Entities = &n
		}
		if n := a.s.near.By[x.LineNo]; n.Total > 0 {
			jn := &jsonNear{Messages: n.Total, Kinds: n.Kinds}
			for _, l := range nearForJSON(n.Lines) {
				jn.Lines = append(jn.Lines, jsonNearLine{OffsetS: r1(float64(l.OffsetMs) / 1000), Count: l.Count,
					Level: nearLevel(l.Level), Text: red.text(shorten(logmsg.Normalize(l.Text), evidenceLen)), Line: l.LineNo})
			}
			jh.LogAround = jn
		}
		j.Hitches = append(j.Hitches, jh)
	}
	if _, _, mods := hitchStats(h); len(mods) > 0 {
		j.ModsInHitches = countMap(mods)
	}
	j.EntitiesPerAddon = a.growth()
	return j
}

// growth lists the entities per addon from the first and last census pass, vanilla first, then the mods by their
// last count.
func (a *Analysis) growth() []jsonGrowth {
	cs := a.s.hgn.Censuses
	if len(cs) == 0 {
		return nil
	}
	first, last := cs[0], cs[len(cs)-1]
	hours := 0.0
	if !first.Time.IsZero() && !last.Time.IsZero() {
		hours = last.Time.Sub(first.Time).Hours()
	}
	guids := map[string]string{}
	for _, ad := range a.s.hgn.Addons {
		guids[ad.ID] = ad.GUID
	}
	row := func(name string, f int, fKnown bool, l int) jsonGrowth {
		g := jsonGrowth{Addon: name, GUID: guids[name], Last: l}
		if fKnown && len(cs) > 1 {
			g.First = &f
			if hours >= 1.0/6 {
				ph := math.Round(float64(l-f) / hours)
				g.PerHour = &ph
			}
		}
		return g
	}
	out := []jsonGrowth{row("vanilla", first.Vanilla, true, last.Vanilla)}
	for i, m := range last.Mods {
		if i == jsonAddons {
			break
		}
		f, known := first.Count(m.ID)
		if !known && first.More == 0 {
			known = true
		}
		out = append(out, row(m.ID, f, known, m.Count))
	}
	return out
}

// moreFindings derives findings from the measurements: hitch share, entity load, hitches with spawns, growing mods.
func (a *Analysis) moreFindings() []Finding {
	s, sum := a.s, a.sum
	var out []Finding
	if len(s.huginn) == 0 && !s.isClient() {
		out = append(out, Finding{ID: "no_huginn", Severity: "info",
			Text: "Huginn is not loaded: no exact hitch times, no events or entities per mod (only -logStats)"})
	}
	out = append(out, a.impactFindings()...)
	if sum.Count > 0 && pct(sum.Spikes, sum.Count) >= hitchShareWarn {
		out = append(out, Finding{ID: "hitch_share", Severity: "warning",
			Text: fmt.Sprintf("%.1f%% of the stats intervals had a frame of %.0f ms or more", pct(sum.Spikes, sum.Count), 100.0)})
	}
	if sum.Load.Valid && sum.Load.R >= loadMinR {
		out = append(out, Finding{ID: "entity_load", Severity: "info",
			Text: fmt.Sprintf("the average frame time rises by %.2f ms per 1000 dynamic entities (r = %.2f), entities went from %d to %d",
				sum.Load.MsPer1000, sum.Load.R, sum.EntitiesMin, sum.EntitiesMax)})
	}
	h := s.hgn
	if with, spawning, mods := hitchStats(h); spawnHeavy(with, spawning) {
		f := Finding{ID: "hitches_with_spawns", Severity: "warning",
			Text: fmt.Sprintf("%d of %d hitches had spawns or new editable entities in the hitch frame", spawning, with)}
		if len(mods) > 0 {
			var parts []string
			for _, m := range mods {
				parts = append(parts, fmt.Sprintf("%s (%d)", m.Name, m.N))
			}
			f.Text += "; prefabs from " + strings.Join(parts, ", ")
		}
		for _, x := range h.Hitches {
			if len(f.Evidence) == 3 {
				break
			}
			if huginn.Get(x.During, huginn.Spawn)+huginn.Get(x.During, huginn.Edit) > 0 {
				f.Evidence = append(f.Evidence, fmt.Sprintf("line %d: %s", x.LineNo, short(x.Text)))
			}
		}
		out = append(out, f)
	}
	if cs := h.Censuses; len(cs) > 1 && !cs[0].Time.IsZero() && !cs[len(cs)-1].Time.IsZero() {
		first, last := cs[0], cs[len(cs)-1]
		if span := last.Time.Sub(first.Time); span >= growthMinSpan {
			for _, m := range last.Mods {
				f, _ := first.Count(m.ID)
				ph := float64(m.Count-f) / span.Hours()
				if ph >= growthPerHour {
					out = append(out, Finding{ID: "entity_growth", Severity: "warning",
						Text: fmt.Sprintf("entities with prefabs from %s grew from %d to %d (%+.0f per hour)", m.ID, f, m.Count, ph)})
				}
			}
		}
	}
	return out
}

func (a *Analysis) jsonMessages(red *redactor) *jsonMsgs {
	m := a.msgs
	counts := func(c logmsg.Counts) jsonCounts { return jsonCounts{c.Errors, c.Warnings, c.Exceptions, c.Other} }
	j := &jsonMsgs{ModsKnown: m.ModsKnown, RunningMinutes: r1(m.RunningFor.Minutes()), Startup: counts(m.Startup),
		Running: counts(m.Running), Loudest: []jsonMsg{}}
	if len(m.PerMod) > 0 {
		j.ByMod = map[string]jsonCounts{}
		for k, c := range m.PerMod {
			j.ByMod[k] = counts(c)
		}
	}
	for _, g := range m.Groups {
		if len(j.Loudest) == a.opts.Messages || g.Running == 0 {
			break
		}
		jm := jsonMsg{Channel: g.Channel, Level: levelText(g), Text: red.text(shorten(g.Key, evidenceLen)), Mod: g.Mod,
			Via: g.Via, Running: g.Running, PerMinute: r1(m.PerMinute(g.Running)), Startup: g.Startup, Line: g.FirstLine}
		for _, p := range g.Paths {
			jm.Paths = append(jm.Paths, red.text(p))
		}
		if len(g.Loading) > 0 {
			jm.Loading, jm.LoadingBy = red.text(g.Loading[0]), g.LoadingBy
		}
		j.Loudest = append(j.Loudest, jm)
	}
	for i, l := range loadErrors(m, a.ix) {
		if i == a.opts.Messages {
			break
		}
		e := jsonLoadErr{File: red.text(l.File), By: append([]string{}, l.By...),
			Startup: l.Startup, Running: l.Running, Example: red.text(shorten(l.Example.Key, evidenceLen)),
			Line: l.Example.FirstLine}
		if len(l.RefBy) > 0 {
			e.NamedBy, e.NamedByIn = red.text(l.Ref), l.RefBy
		}
		j.LoadErrors = append(j.LoadErrors, e)
	}
	return j
}

// jsonTime formats a log time: with date and offset when the log has dates, the clock time otherwise.
func (a *Analysis) jsonTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	if a.s.format == logfile.FormatDateTime || a.s.header.Found {
		return t.Format(time.RFC3339)
	}
	return t.Format("15:04:05")
}

func countMap(cs []huginn.Count) map[string]int {
	if len(cs) == 0 {
		return nil
	}
	m := map[string]int{}
	for _, c := range cs {
		m[c.Name] = c.N
	}
	return m
}

// shortName keeps the last two elements of a log path (session folder and file), without user folders.
func shortName(p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	dir, file := path.Split(p)
	if d := path.Base(strings.TrimSuffix(dir, "/")); d != "." && d != "/" && d != "" {
		return d + "/" + file
	}
	return file
}

// short cuts a line to evidenceLen characters.
func short(s string) string {
	if r := []rune(s); len(r) > evidenceLen {
		return string(r[:evidenceLen-1]) + "…"
	}
	return s
}

func r1(x float64) float64 { return math.Round(x*10) / 10 }
func r2(x float64) float64 { return math.Round(x*100) / 100 }

// nearForJSON keeps the first nearInJSON kinds in the order nearby ranked them: errors and exceptions first.
func nearForJSON(ls []nearby.Line) []nearby.Line {
	if len(ls) <= nearInJSON {
		return ls
	}
	keep := append([]nearby.Line(nil), ls...)
	sort.SliceStable(keep, func(i, j int) bool { return nearby.Rank(keep[i]) > nearby.Rank(keep[j]) })
	keep = keep[:nearInJSON]
	sort.SliceStable(keep, func(i, j int) bool { return keep[i].LineNo < keep[j].LineNo })
	return keep
}

func nearLevel(l byte) string {
	switch l {
	case 'E', 'F':
		return "error"
	case 'W':
		return "warning"
	}
	return "info"
}
