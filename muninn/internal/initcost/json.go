package initcost

import (
	"encoding/json"
	"os"
	"runtime"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
	"github.com/ravens-arma/ravens/muninn/internal/report"
)

// initcost.json: the measurement for the web page and for community data (docs/DESIGN.md, "Script limits"). It
// holds no paths, server names or config, only versions, GUIDs, mod names and numbers.

// JSONSchema is the version of initcost.json's layout.
const JSONSchema = 1

// Report is initcost.json.
type Report struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Schema  int    `json:"schema"`
	Kind    string `json:"kind"` // "initcost"
	// Mode "alone": each mod with what it needs against no mods; "whole": only the full modset and the start without
	// mods; left out: each mod left out of the full modset
	Mode     string `json:"mode,omitempty"`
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
	// Modset: the mods of the full start (mod lists replaced by their mods, the game's own addons left out), so a
	// log's modset can be matched with this measurement; not with Mode "alone"
	Modset []Mod `json:"modset,omitempty"`
	Mods   []Mod `json:"mods"`
}

// Dep is a mod loaded with the measured one.
type Dep struct {
	GUID    string `json:"guid"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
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
	// StaticsBlocked (free room only): the functions/types limit ran out before the static initializers did, so
	// Statics is a lower bound (limits.StaticsBlocked)
	StaticsBlocked bool `json:"statics_blocked,omitempty"`
	// StaticsInt, VanillaInt: Statics was measured with int probes (StaticsInt of VanillaInt free) and converted,
	// because the usual probes ran into the functions/types limit (limits.StaticsInt)
	StaticsInt int `json:"statics_int,omitempty"`
	VanillaInt int `json:"vanilla_statics_int,omitempty"`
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
	With      []string `json:"with,omitempty"`  // GUIDs of the mods that need it, left out with it
	Needs     []Dep    `json:"needs,omitempty"` // mode alone: the mods it was loaded with, with their versions
	Fallback  bool     `json:"on_fallback,omitempty"`
	Skipped   string   `json:"not_measured,omitempty"`
	Files     int      `json:"script_files"`
	Classes   int      `json:"classes"`
	StaticKB  int      `json:"static_kb"`
	CompileMs float64  `json:"compile_ms"`
	LoadMs    float64  `json:"world_load_ms"`
	Limits    *Limits  `json:"limits,omitempty"`
	// Own, mode alone: what the mod adds to the mods it needs (the values above are the mod with them against no
	// mods). Equal to them for a mod that needs nothing; nil when the start with only its needs is missing.
	Own *Share `json:"own,omitempty"`
}

// Share is a mod's own share: the start with it and its needs against the start with only its needs.
type Share struct {
	Files    int     `json:"script_files"`
	Classes  int     `json:"classes"`
	StaticKB int     `json:"static_kb"`
	Limits   *Limits `json:"limits,omitempty"`
}

func writeJSON(path, scenario string, runs []*run, names map[string]string, pkgs []modpkg.Package, mods, collections []string, alone, whole bool) error {
	rep := buildReport(scenario, runs, names, pkgs, collections)
	if !alone {
		version := map[string]string{}
		for _, p := range pkgs {
			version[p.GUID] = p.Version
		}
		// the mod lists are loaded too (and appear in a log's modset), with the mods they replaced
		for _, g := range append(append([]string{}, mods...), collections...) {
			rep.Modset = append(rep.Modset, Mod{GUID: g, Name: names[g], Version: version[g]})
		}
	}
	if whole {
		rep.Mode = "whole"
	}
	if alone {
		rep = buildAlone(rep, runs, names, pkgs)
	}
	b, err := json.MarshalIndent(rep, "", " ")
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
				m.Limits = &Limits{Types: r.lim.Types - fullLim.Types, Statics: r.lim.Statics - fullLim.Statics}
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
	return &Limits{Types: l.Types, Statics: l.Statics, StaticsBlocked: l.StaticsBlocked, StaticsInt: l.StaticsInt, VanillaInt: l.VanillaInt}
}

func r1(x float64) float64 {
	if x < 0 {
		return -float64(int64(-x*10+0.5)) / 10
	}
	return float64(int64(x*10+0.5)) / 10
}

// buildAlone fills the report of a measurement with Options.Alone: Mods are the mods alone against no mods.
func buildAlone(rep Report, runs []*run, names map[string]string, pkgs []modpkg.Package) Report {
	rep.Mode, rep.Mods, rep.Noise = "alone", []Mod{}, nil
	version := map[string]string{}
	for _, p := range pkgs {
		version[p.GUID] = p.Version
	}
	v := evaluate(runs).vanilla
	for _, r := range runs {
		if !r.alone {
			continue
		}
		m := Mod{GUID: r.target, Name: names[r.target], Version: version[r.target], Fallback: r.world != ""}
		for _, g := range r.mods {
			if g != r.target {
				m.Needs = append(m.Needs, Dep{GUID: g, Name: names[g], Version: version[g]})
			}
		}
		switch {
		case r.skipped != "":
			m.Skipped = r.skipped
		case r.err != nil:
			m.Skipped = "failed: " + r.err.Error()
		case v == nil:
			m.Skipped = "the start without mods failed"
		default:
			m.Files = r.game.Files - v.game.Files
			m.Classes = r.game.Classes - v.game.Classes
			m.StaticKB = r.game.StaticKB - v.game.StaticKB
			m.CompileMs = r1(r.game.CompileMs - v.game.CompileMs)
			m.LoadMs = r1(r.loadMs - v.loadMs)
			m.Limits = aloneShare(r, v)
			m.Own = ownShare(r, v, runs)
		}
		rep.Mods = append(rep.Mods, m)
	}
	return rep
}
