package initcost

import (
	"encoding/json"
	"os"
	"runtime"
	"time"

	"github.com/0xmex/ravens/analyser/internal/modpkg"
	"github.com/0xmex/ravens/analyser/internal/report"
)

// initcost.json: the measurement for the web page and for community data (docs/DESIGN.md, "Script limits"). It
// holds no paths, server names or config, only versions, GUIDs, mod names and numbers.

// JSONSchema is the version of initcost.json's layout.
const JSONSchema = 1

// Report is initcost.json.
type Report struct {
	Tool     string `json:"tool"`
	Version  string `json:"version"`
	Schema   int    `json:"schema"`
	Kind     string `json:"kind"` // "initcost"
	Date     string `json:"date"` // of the measurement, YYYY-MM-DD
	Game     string `json:"game_version,omitempty"`
	Engine   string `json:"engine_build,omitempty"`
	Platform string `json:"platform"` // the server's OS: linux, windows
	Scenario string `json:"scenario"`
	Fallback string `json:"fallback_scenario,omitempty"` // where the scenario's mod was measured

	Full    *Totals `json:"full,omitempty"` // the full modset (average of its starts)
	Vanilla *Totals `json:"vanilla,omitempty"`
	Noise   *Noise  `json:"noise,omitempty"`
	Lists   []Mod   `json:"mod_lists,omitempty"` // mod lists of the config, measured as their mods
	Mods    []Mod   `json:"mods"`
}

// Totals are a start's absolute figures.
type Totals struct {
	Files     int     `json:"script_files"`
	Classes   int     `json:"classes"`
	StaticKB  int     `json:"static_kb"`
	CompileMs float64 `json:"compile_ms"`
	LoadMs    float64 `json:"world_load_ms"`
	Starts    int     `json:"starts,omitempty"`
	Limits    *Limits `json:"limits,omitempty"` // free room under the script limits
}

// Limits are probe declarations: free room (Totals) or a mod's share (Mod).
type Limits struct {
	Types   int `json:"functions_types"`
	Statics int `json:"static_initializers"`
}

// Noise: differences in this range mean nothing.
type Noise struct {
	CompileMs [2]float64 `json:"compile_ms"`
	LoadMs    [2]float64 `json:"world_load_ms"`
}

// Mod is what leaving one mod out (with the mods that need it) saves.
type Mod struct {
	GUID      string   `json:"guid"`
	Name      string   `json:"name"`
	Version   string   `json:"version,omitempty"`
	With      []string `json:"with,omitempty"` // GUIDs of the mods that need it, left out with it
	Fallback  bool     `json:"on_fallback,omitempty"`
	Skipped   string   `json:"not_measured,omitempty"`
	Files     int      `json:"script_files"`
	Classes   int      `json:"classes"`
	StaticKB  int      `json:"static_kb"`
	CompileMs float64  `json:"compile_ms"`
	LoadMs    float64  `json:"world_load_ms"`
	Limits    *Limits  `json:"limits,omitempty"`
}

func writeJSON(path, scenario string, runs []*run, names map[string]string, pkgs []modpkg.Package, mods, collections []string) error {
	b, err := json.MarshalIndent(buildReport(scenario, runs, names, pkgs, collections), "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func buildReport(scenario string, runs []*run, names map[string]string, pkgs []modpkg.Package, collections []string) Report {
	rep := Report{Tool: "muninn", Version: report.Version, Schema: JSONSchema, Kind: "initcost",
		Date: time.Now().Format("2006-01-02"), Platform: runtime.GOOS, Scenario: scenario, Mods: []Mod{}}
	version := map[string]string{}
	for _, p := range pkgs {
		version[p.GUID] = p.Version
	}
	mod := func(g string) Mod { return Mod{GUID: g, Name: names[g], Version: version[g]} }
	for _, c := range collections {
		rep.Lists = append(rep.Lists, mod(c))
	}
	for _, r := range runs {
		if r.game1 != "" && rep.Game == "" {
			rep.Game, rep.Engine = r.game1, r.engine
		}
	}
	ev := evaluate(runs)
	var fullLim, vanLim *limits
	for _, r := range runs {
		if r.lim == nil || r.lim.Error != "" {
			continue
		}
		if r.label == "vanilla" {
			vanLim = r.lim
		} else if r.target == "" && fullLim == nil {
			fullLim = r.lim
		}
	}
	if v := ev.vanilla; v != nil {
		rep.Vanilla = &Totals{Files: v.game.Files, Classes: v.game.Classes, StaticKB: v.game.StaticKB,
			CompileMs: r1(v.game.CompileMs), LoadMs: r1(v.loadMs), Starts: 1, Limits: limitsOf(vanLim)}
	}
	if ev.groups != nil {
		g := ev.groups[""]
		b := g.base
		rep.Full = &Totals{Files: b.game.Files, Classes: b.game.Classes, StaticKB: b.game.StaticKB,
			CompileMs: r1(b.game.CompileMs), LoadMs: r1(b.loadMs), Starts: len(g.full), Limits: limitsOf(fullLim)}
		if g.noiseFrom != "" {
			rep.Noise = &Noise{[2]float64{r1(g.cLo), r1(g.cHi)}, [2]float64{r1(g.lLo), r1(g.lHi)}}
		}
		if ev.groups[FallbackScenario] != nil {
			rep.Fallback = FallbackScenario
		}
	}
	for _, r := range runs {
		if r.target == "" {
			continue
		}
		m := mod(r.target)
		for _, x := range r.removed {
			if x != r.target {
				m.With = append(m.With, x)
			}
		}
		m.Fallback = r.world != ""
		var g *group
		if ev.groups != nil {
			g = ev.groups[r.world]
		}
		switch {
		case r.skipped != "":
			m.Skipped = r.skipped
		case r.err != nil:
			m.Skipped = "failed: " + r.err.Error()
		case g == nil:
			m.Skipped = "the full modset did not start on the fallback scenario"
		default:
			m.Files = g.base.game.Files - r.game.Files
			m.Classes = g.base.game.Classes - r.game.Classes
			m.StaticKB = g.base.game.StaticKB - r.game.StaticKB
			m.CompileMs = r1(g.base.game.CompileMs - r.game.CompileMs - g.cDrift)
			m.LoadMs = r1(g.base.loadMs - r.loadMs - g.lDrift)
			if fullLim != nil && fullLim.Types >= 0 && fullLim.Statics >= 0 && r.lim != nil && r.lim.Error == "" {
				m.Limits = &Limits{r.lim.Types - fullLim.Types, r.lim.Statics - fullLim.Statics}
			}
		}
		rep.Mods = append(rep.Mods, m)
	}
	return rep
}

func limitsOf(l *limits) *Limits {
	if l == nil {
		return nil
	}
	return &Limits{l.Types, l.Statics}
}

func r1(x float64) float64 {
	if x < 0 {
		return -float64(int64(-x*10+0.5)) / 10
	}
	return float64(int64(x*10+0.5)) / 10
}
