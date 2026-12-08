// Package initcost measures the start-up cost of each mod of a modset on a local dedicated server (muninn
// initcost): it starts the server with the full modset (twice, the spread is the noise), once without mods, and once
// per mod without it and the mods that need it, stops each start as soon as the server is ready, and compares the
// Game script module (compile time, files, classes, static memory) and the world load.
//
// The modset comes from the admin's server config (game.mods, game.scenarioId) or a list of GUIDs. Each start runs
// with a copy of that config: other mods, hidden from the server browser (game.visible false), its own port, and
// without rcon, a2s, passwords and admins, so that it neither collides with a live server on the same machine nor
// leaves passwords in the run folders. The server downloads the mods itself into a cache folder, as a live server
// does. No -addonsDir with mods from elsewhere: on 6 December 2026 the server updated two mods into the download
// folder but loaded the others in older versions from -addonsDir, which did not compile together. What it downloaded
// during the measurement is removed at the end unless KeepMods.
//
// When the scenario comes from a mod, the starts without that mod run on FallbackScenario, compared with starts of
// the full modset on it.
package initcost

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logfile"
	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
	"github.com/ravens-arma/ravens/muninn/internal/startup"
)

// DefaultScenario is used without a config and without -scenario: vanilla Conflict Arland.
const DefaultScenario = "{C41618FD18E9D714}Missions/23_Campaign_Arland.conf"

// FallbackScenario is vanilla Game Master Everon (data007 Missions/21_GM_Eden.conf, world GM_Eden.ent). When the
// scenario comes from a mod, the starts without that mod (and the start without mods) load this one instead, and
// the full modset is started on it as well, so that they have something to compare with.
const FallbackScenario = "{59AD59368755F41A}Missions/21_GM_Eden.conf"
const fallbackName = "GM Everon"

// Options set a measurement.
type Options struct {
	Config string   // the admin's server config (JSON); else Mods and Scenario
	Mods   []string // GUIDs, used without Config
	// Versions pins mods of Mods to a version (GUID -> version, from -mods GUID@version); the server downloads that
	// version instead of the newest. Requests of the community data ask for a unit's version this way.
	Versions  map[string]string
	Scenario  string // overrides the config's scenarioId
	ServerDir string // the dedicated server's folder
	Cache     string // the server's download folder (-addonDownloadDir); mods already there are reused
	Out       string // folder for the runs and initcost.txt
	Runs      int    // starts of the full modset
	Port      int    // UDP port of the test starts
	Timeout   time.Duration
	Read      bool // evaluate the runs in Out again, start nothing
	Complete  bool // with Read: start the runs that Out does not hold yet (an older measurement, a newer Muninn)
	KeepMods  bool // keep the mods the server downloaded into Cache during this measurement
	// NoLists: a mod list is measured as one mod (with what it needs), its mods are not measured one by one. For the
	// measuring workflow, whose plan already gives every mod to exactly one group: resolving lists there measured the
	// same needed mods in several groups of one run (7 December 2026: RHS in three).
	NoLists bool
	Limits  bool // also measure the headroom of the script limits (limits.go), for the full modset and per mod
	// Alone measures each mod with only the mods it needs against the start without mods, instead of leaving it out
	// of the full modset: the value that does not depend on the modset (community data, docs/DESIGN.md).
	Alone bool
	// Whole measures only the full modset and the start without mods, not each mod's share: with Limits, the room
	// the modset leaves under the script limits (what the script budget on Muninn's page shows for this modset).
	Whole bool
	// Known, with Alone: whether the community data already holds a mod's measurement for this game version, mod
	// version and versions of the mods it needs; it returns the entry's status, "" when unknown. Such mods are not
	// measured (-skip-known).
	Known func(game, guid, version string, needs []Dep) string
	// ModDeps returns the GUIDs of every mod a mod needs, from the Workshop (nil: offline). Used when the first start
	// fails because a mod or a dependency is no longer on the Workshop ("Addon ... was not found on workshop"): the
	// mods that need it are left out and the start is tried again.
	ModDeps func(guid string) ([]string, error)
	// ModGone tells whether the Workshop has no page for a mod any more (nil: offline). When the server does not name
	// the missing mod ("assetDependenciesUnresolvable": a dependency was removed), every mod and dependency of the
	// modset is looked up.
	ModGone func(guid string) (bool, error)
}

// run is one server start.
type run struct {
	label   string
	target  string   // the mod left out on purpose ("" for vanilla and full runs)
	removed []string // GUIDs left out
	mods    []string // GUIDs loaded
	skipped string   // why the run was not made
	world   string   // another scenario than the measurement's (the vanilla start when the scenario is a mod's)
	first   bool     // the first start with the config as given, not a measurement (a mod list was resolved)
	alone   bool     // target loaded with only the mods it needs (Options.Alone), compared with the vanilla start
	base    bool     // Options.Alone: only the mods some mod needs, without it, for that mod's own share
	log     string
	start   startup.Summary
	game    startup.Module
	loadMs  float64 // Game::LoadEntities
	err     error
	lim     *limits // with Options.Limits
	game1   string  // game version ("1.9.0.42") and engine build ("193598") from the log
	engine  string
}

// vanillaGUIDs are the game's own addons: core, data and the DLCs. They lie in the server's addons folder, and the
// game loads them in every start, also without mods (Rally in 1.9.0.42), so they are part of the start without mods
// and never measured as mods. Measure adds what the server folder holds (officialAddons).
var vanillaGUIDs = map[string]bool{"58D0FB3206B6F859": true, "5614BBCCBB55ED1C": true}

var gprojGUIDRe = regexp.MustCompile(`(?m)^\s*GUID\s+"([0-9A-Fa-f]{16})"`)

// officialAddons reads the game's own addons from <server>/addons/<name>/<name>.gproj: GUID to folder name.
func officialAddons(serverDir string) map[string]string {
	out := map[string]string{}
	dirs, _ := os.ReadDir(filepath.Join(serverDir, "addons"))
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(serverDir, "addons", d.Name()))
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".gproj") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(serverDir, "addons", d.Name(), f.Name()))
			if err != nil {
				continue
			}
			if m := gprojGUIDRe.FindSubmatch(b); m != nil {
				out[strings.ToUpper(string(m[1]))] = d.Name()
			}
		}
	}
	return out
}

// dropOfficial takes the game's own addons out of the modset (and the config's mod list): the server has them, a
// start would try to download them from the Workshop and fail ("Failed to fetch addon details").
func dropOfficial(cfg map[string]any, mods []string, official map[string]string, w io.Writer) []string {
	var keep, dropped []string
	for _, g := range mods {
		if name, ok := official[g]; ok || vanillaGUIDs[g] {
			if name == "" {
				name = g
			}
			dropped = append(dropped, name)
			continue
		}
		keep = append(keep, g)
	}
	if len(dropped) == 0 {
		return mods
	}
	fmt.Fprintf(w, "not measured, part of the game (core, data, DLC; in the start without mods): %s\n", strings.Join(dropped, ", "))
	if list, ok := get(cfg, "game", "mods").([]any); ok {
		var out []any
		for _, m := range list {
			e, _ := m.(map[string]any)
			id, _ := e["modId"].(string)
			id = strings.ToUpper(strings.TrimSpace(id))
			if _, off := official[id]; off || vanillaGUIDs[id] {
				continue
			}
			out = append(out, m)
		}
		set(cfg, out, "game", "mods")
	}
	return keep
}

// Measure runs (or with Read: reads) the starts and writes the result to w and to <Out>/initcost.txt.
func Measure(o Options, w io.Writer) error {
	// the server runs in its own folder: every path it gets must be absolute
	out, err := filepath.Abs(o.Out)
	if err != nil {
		return err
	}
	if o.Config != "" {
		if o.Config, err = filepath.Abs(o.Config); err != nil {
			return err
		}
	}
	cfg, mods, names, err := modset(o)
	if err != nil {
		return err
	}
	official := officialAddons(o.ServerDir)
	for g := range official {
		vanillaGUIDs[g] = true
	}
	if mods = dropOfficial(cfg, mods, official, w); len(mods) == 0 {
		return errors.New("no mods left to measure: the modset only names the game's own addons")
	}
	scenario := o.Scenario
	if scenario == "" {
		scenario, _ = get(cfg, "game", "scenarioId").(string)
	}
	if scenario == "" {
		scenario = DefaultScenario
	}
	set(cfg, scenario, "game", "scenarioId")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if o.Cache == "" {
		o.Cache = filepath.Join(out, "download")
	}
	if o.Cache, err = filepath.Abs(o.Cache); err != nil {
		return err
	}
	if !o.Read && !o.KeepMods {
		defer cleanCache(o.Cache, cacheEntries(o.Cache), w)
	}
	total := 0 // known once the first start has downloaded the packages
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)

	plan := []*run{{label: "full-1"}}
	var fullLim *limits    // the full modset's headroom, the hint for the other searches
	var vanillaLim *limits // the headroom without mods, the hint for the mods alone
	var probe *prober
	var pkgs []modpkg.Package
	var collections []string
	planned := false
	gone := map[string]string{} // mods left out because they or what they need are not on the Workshop: the reason
	var goneOrder []string
	for i := 0; i < len(plan); i++ {
		r := plan[i]
		r.mods = without(mods, r.removed)
		ro := o // how this run is made: read from Out, or started
		if o.Read && o.Complete && r.skipped == "" && r.label != "full-1" {
			if _, err := os.Stat(filepath.Join(out, r.label)); err != nil {
				ro.Read = false
			}
		}
		if r.skipped == "" {
			if ro.Read {
				if _, err := os.Stat(filepath.Join(out, r.label)); err != nil && r.label != "full-1" {
					r.skipped = "not started in this measurement"
				} else {
					r.err = readRun(filepath.Join(out, r.label), r)
				}
			} else {
				count := fmt.Sprint(i + 1)
				if total > 0 {
					count += fmt.Sprintf("/%d", total)
				}
				fmt.Fprintf(w, "start %s %s (%d mods) ... ", count, r.label, len(r.mods))
				t := time.Now()
				r.err = start(ro, cfg, filepath.Join(out, r.label), r, interrupt)
				if errors.Is(r.err, errInterrupted) {
					fmt.Fprintln(w, "interrupted, the server is stopped")
					return r.err
				}
				if r.err != nil {
					fmt.Fprintf(w, "%v\n", r.err)
				} else {
					fmt.Fprintf(w, "%s\n", time.Since(t).Round(time.Second))
				}
			}
		} else if !ro.Read {
			fmt.Fprintf(w, "skip  %d/%d %s: %s\n", i+1, total, r.label, r.skipped)
		}
		if r.label == "full-1" && r.err != nil && !ro.Read && len(goneOrder) < len(mods) {
			// mods the Workshop does not have any more: leave them and the mods that need them out, start again
			missing := findGone(newestLog(filepath.Join(out, r.label)), mods, o, w)
			if drop := unavailable(mods, missing, names, o.ModDeps); len(drop) > 0 {
				for _, g := range mods {
					if why, ok := drop[g]; ok {
						gone[g] = why
						goneOrder = append(goneOrder, g)
						fmt.Fprintf(w, "      left out: %s: %s\n", orGUID(names[g], g), why)
					}
				}
				mods = dropMods(cfg, mods, drop)
				if len(mods) == 0 {
					return errors.New("no mods left: every mod needs a mod that is not on the Workshop")
				}
				*r = run{label: "full-1"}
				i--
				continue
			}
		}
		if r.label == "full-1" && r.err != nil && (!o.Alone || errors.Is(r.err, errTimeout)) {
			for _, rest := range plan[i+1:] {
				rest.skipped = "the full modset did not start"
			}
			break // nothing to compare against
		}
		if !planned && r.label == "full-1" {
			// the full start has downloaded what was missing: now the packages tell the dependencies
			planned = true
			var owner string
			pkgs, owner = planData(out, o, mods, scenario)
			for _, p := range pkgs {
				if names[p.GUID] == "" || names[p.GUID] == p.GUID {
					names[p.GUID] = p.DisplayName()
				}
			}
			fullLabel := "full-%d"
			if flat, lists := flatten(mods, pkgs, owner); len(lists) > 0 && !o.NoLists {
				// the config names mod lists: their mods are measured one by one against the modset without
				// the lists; the first start (config as given) gives the lists' own content
				r.first = true
				mods = flat
				for _, l := range lists {
					fmt.Fprintf(w, "      %s is a mod list (no scripts, %d mods it needs): its mods are measured one by one\n",
						names[l], len(depsOf(l, pkgs)))
					collections = append(collections, l)
				}
				fullLabel = "full-flat-%d"
			}
			v := &run{label: "vanilla", removed: mods}
			if owner != "" {
				v.world = FallbackScenario // the mod's scenario cannot load without mods
			}
			plan = append(plan, v)
			from := 2
			if r.first {
				from = 1
			}
			if o.Alone {
				// each mod with the mods it needs, on the vanilla start's scenario. The mods it needs join the
				// modset even when the list does not name them (-mods in the measuring workflow): the server
				// loads them anyway, and without them here a mod counted as needing nothing, its value held
				// theirs and its own share equalled it (found 7 December 2026 in the community data)
				targets := mods
				// in a fixed order: the load order changes the values slightly (7 December 2026, RHS and
				// WCS_Armaments: 2 K static memory and 1 function/type), and the list's order varies from run to run
				mods = loadOrder(withNeeded(mods, pkgs), pkgs)
				v.removed = mods
				version := map[string]string{}
				for _, p := range pkgs {
					version[p.GUID] = p.Version
				}
				for _, g := range targets {
					keep := needs(g, mods, pkgs)
					ar := &run{label: "alone-" + g, target: g, alone: true, removed: without(mods, keep), world: v.world}
					if miss := missingPackages(g, pkgs); len(miss) > 0 {
						// without the packages the mods it needs are unknown: alone it would bring them along
						// unseen, and its value would be theirs too
						ar.skipped = "no package of " + strings.Join(miss, ", ") + " (not downloaded): what it needs is unknown"
						if r.err != nil {
							// the full start downloads the packages; when it failed (often the Workshop not
							// answering) that is the cause, and measuring again later helps
							ar.skipped += "; the full start that downloads them failed: " + r.err.Error()
						}
					}
					if o.Known != nil && r.game1 != "" && version[g] != "" {
						var ds []Dep
						for _, k := range keep {
							if k != g {
								ds = append(ds, Dep{GUID: k, Name: names[k], Version: version[k]})
							}
						}
						if st := o.Known(r.game1, g, version[g], ds); st != "" {
							ar.skipped = "already in the community data (" + st + ")"
						}
					}
					plan = append(plan, ar)
				}
				plan = append(plan, baseRuns(plan, mods, v.world)...)
			} else {
				for i := from; i <= o.Runs; i++ {
					plan = append(plan, &run{label: fmt.Sprintf(fullLabel, i)})
				}
				if owner != "" {
					// the starts without the scenario's mod load the fallback scenario: the full modset on it too
					for i := 1; i <= o.Runs; i++ {
						plan = append(plan, &run{label: fmt.Sprintf("full-gm-%d", i), world: FallbackScenario})
					}
				}
				for _, g := range mods {
					if o.Whole {
						break
					}
					nr := &run{label: "without-" + g, target: g, removed: withDependents(g, mods, pkgs)}
					for _, x := range nr.removed {
						if x == owner {
							nr.world = FallbackScenario
						}
					}
					plan = append(plan, nr)
				}
			}
			for _, g := range goneOrder {
				plan = append(plan, &run{label: "gone-" + g, target: g, alone: o.Alone, skipped: gone[g]})
			}
			total = len(plan)
		}
		if o.Limits && r.err == nil && r.skipped == "" && !r.first {
			if err := limitsFor(ro, out, r, &fullLim, &vanillaLim, &probe, interrupt, w); err != nil {
				return err
			}
		}
	}
	for _, g := range mods {
		if names[g] == "" {
			names[g] = g
		}
	}

	var text strings.Builder
	if o.Alone {
		resultAlone(&text, scenario, out, plan, names)
	} else {
		result(&text, scenario, out, plan, names, pkgs, mods, collections)
	}
	if o.Limits && !o.Alone {
		limitsTable(&text, plan, names)
	}
	io.WriteString(w, "\n"+text.String())
	if err := writeJSON(filepath.Join(out, "initcost.json"), scenario, plan, names, pkgs, mods, collections, o.Alone, o.Whole); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "initcost.txt"), []byte(text.String()), 0o644)
}

// limitsFor measures (or with Read: reads) the script limits of one run: the first full start, the start without
// mods and every start without a mod.
func limitsFor(o Options, out string, r *run, fullLim, vanillaLim **limits, probe **prober, interrupt chan os.Signal, w io.Writer) error {
	isFull := r.target == "" && r.label != "vanilla" && r.world == "" && !r.base
	if isFull && *fullLim != nil || r.target == "" && r.label != "vanilla" && !isFull && !r.base {
		return nil // the full modset is measured once
	}
	dir := filepath.Join(out, r.label)
	if o.Read {
		r.lim = readLimits(dir)
	} else {
		if *probe == nil {
			p, err := newProber(o, out)
			if err != nil {
				return err
			}
			*probe = p
		}
		hint := limits{Types: 2000, Statics: 400}
		if *fullLim != nil {
			hint = **fullLim
		}
		if (r.alone || r.base) && *vanillaLim != nil {
			hint = **vanillaLim // a mod alone leaves about as much room as no mods
		}
		fmt.Fprintf(w, "      script limits ... ")
		t := time.Now()
		l := (*probe).measure(r.mods, hint, interrupt)
		if l.Error == errInterrupted.Error() {
			fmt.Fprintln(w, "interrupted, the server is stopped")
			return errInterrupted
		}
		r.lim = &l
		saveLimits(dir, l)
		if l.Error != "" {
			fmt.Fprintf(w, "failed: %s\n", l.Error)
		} else {
			fmt.Fprintf(w, "functions/types %d, static initializers %d (%d starts, %s)\n", l.Types, l.Statics, l.Starts,
				time.Since(t).Round(time.Second))
		}
	}
	if isFull && r.lim != nil && r.lim.Error == "" {
		*fullLim = r.lim
	}
	if r.label == "vanilla" && r.lim != nil && r.lim.Error == "" {
		*vanillaLim = r.lim
	}
	return nil
}

// modset reads the config (or builds one from Mods) and returns it with the mod GUIDs in order and their names.
func modset(o Options) (cfg map[string]any, mods []string, names map[string]string, err error) {
	names = map[string]string{}
	cfg = map[string]any{}
	if o.Config != "" {
		b, err := os.ReadFile(o.Config)
		if err != nil {
			return nil, nil, nil, err
		}
		b = []byte(strings.TrimPrefix(string(b), "\uFEFF"))
		if err := json.Unmarshal(b, &cfg); err != nil {
			return nil, nil, nil, fmt.Errorf("%s: %w", o.Config, err)
		}
		list, _ := get(cfg, "game", "mods").([]any)
		seen := map[string]bool{}
		for _, m := range list {
			e, _ := m.(map[string]any)
			id, _ := e["modId"].(string)
			if id = strings.ToUpper(strings.TrimSpace(id)); id == "" || seen[id] {
				continue // listed twice: measured once (the server loads it once)
			}
			seen[id] = true
			mods = append(mods, id)
			names[id], _ = e["name"].(string)
		}
		if len(mods) == 0 {
			return nil, nil, nil, fmt.Errorf("%s: no mods in game.mods", o.Config)
		}
		return cfg, mods, names, nil
	}
	if len(o.Mods) == 0 {
		return nil, nil, nil, errors.New("give a server config (-config) or the mods (-mods)")
	}
	var list []any
	for _, g := range o.Mods {
		mods = append(mods, g)
		e := map[string]any{"modId": g}
		if v := o.Versions[g]; v != "" {
			e["version"] = v
		}
		list = append(list, e)
	}
	set(cfg, list, "game", "mods")
	return cfg, mods, names, nil
}

// packages reads the packages of the mods and of everything they need, from the given folders.
func packages(dirs []string, mods []string) []modpkg.Package {
	return closure(modpkg.Dirs(dirs).Packages, mods)
}

// closure asks read for the packages of mods, then for those of their dependencies, until nothing new is needed.
// Every GUID is asked once; a missing package stays missing.
func closure(read func([]string) []modpkg.Package, mods []string) []modpkg.Package {
	asked := map[string]bool{}
	var out []modpkg.Package
	var want []string
	for _, g := range mods {
		if !asked[g] {
			asked[g] = true
			want = append(want, g)
		}
	}
	for len(want) > 0 {
		got := read(want)
		want = nil
		out = append(out, got...)
		for _, p := range got {
			for _, d := range p.Deps {
				g := strings.ToUpper(d.GUID)
				if !asked[g] && !vanillaGUIDs[g] {
					asked[g] = true
					want = append(want, g)
				}
			}
		}
	}
	return out
}

// flatten replaces the mod lists of the modset by the mods they need: a mod list is a listed package without
// scripts that needs at least minListDeps mods (a clan's "modlist" mod; it may override prefabs and configs) and
// does not hold the scenario. It returns the mods to measure, the listed ones first and then everything they need,
// and the lists it resolved; no lists: mods unchanged.
func flatten(mods []string, pkgs []modpkg.Package, scenarioOwner string) (flat, lists []string) {
	byGUID := map[string]modpkg.Package{}
	for _, p := range pkgs {
		byGUID[p.GUID] = p
	}
	isList := map[string]bool{}
	for _, g := range mods {
		if p, ok := byGUID[g]; ok && g != scenarioOwner && len(p.Scripts) == 0 && len(depsOf(g, pkgs)) >= minListDeps {
			isList[g] = true
			lists = append(lists, g)
		}
	}
	if len(lists) == 0 {
		return mods, nil
	}
	seen := map[string]bool{}
	add := func(g string) {
		if !seen[g] && !isList[g] && !vanillaGUIDs[g] {
			seen[g] = true
			flat = append(flat, g)
		}
	}
	for _, g := range mods {
		add(g)
	}
	for _, p := range pkgs {
		add(p.GUID)
	}
	return flat, lists
}

const minListDeps = 5

// depsOf returns the GUIDs a package needs directly.
func depsOf(g string, pkgs []modpkg.Package) []string {
	for _, p := range pkgs {
		if p.GUID == g {
			var out []string
			for _, d := range p.Deps {
				if u := strings.ToUpper(d.GUID); !vanillaGUIDs[u] {
					out = append(out, u)
				}
			}
			return out
		}
	}
	return nil
}

// scenarioOwner returns the mod whose package holds the scenario file, "" for a vanilla scenario.
func scenarioOwner(scenario string, pkgs []modpkg.Package) string {
	path := scenario
	if i := strings.IndexByte(path, '}'); i >= 0 {
		path = path[i+1:]
	}
	if o := modpkg.NewIndex(pkgs).Owners(path); len(o) > 0 {
		for _, p := range pkgs {
			if p.ID == o[0] {
				return p.GUID
			}
		}
	}
	return ""
}

// needs returns g and every mod it needs, directly or through others, in the modset's order (mods it needs that are
// not in the modset are loaded by the server on its own).
// withNeeded returns mods followed by every mod they need (from the packages) that mods does not list.
func withNeeded(mods []string, pkgs []modpkg.Package) []string {
	out := append([]string(nil), mods...)
	have := map[string]bool{}
	for _, g := range mods {
		have[g] = true
	}
	for i := 0; i < len(out); i++ {
		for _, d := range depsOf(out[i], pkgs) {
			if !have[d] {
				have[d] = true
				out = append(out, d)
			}
		}
	}
	return out
}

// loadOrder sorts mods into one fixed order: every mod after the mods it needs, otherwise by GUID. A modset's
// values depend a little on the order the server loads it in (two mods that need each other's nothing, RHS and
// WCS_Armaments: 2 K static memory and 1 function/type apart, 7 December 2026); a fixed order makes the same
// modset measure the same in every run, whatever order a list gives.
func loadOrder(mods []string, pkgs []modpkg.Package) []string {
	in := map[string]bool{}
	for _, g := range mods {
		in[g] = true
	}
	rest := append([]string(nil), mods...)
	sort.Strings(rest)
	placed := map[string]bool{}
	var out []string
	for len(rest) > 0 {
		next := -1
		for i, g := range rest {
			ready := true
			for _, d := range depsOf(g, pkgs) {
				if in[d] && !placed[d] {
					ready = false
					break
				}
			}
			if ready {
				next = i
				break
			}
		}
		if next < 0 {
			next = 0 // a cycle: the packages contradict each other, take the lowest GUID
		}
		placed[rest[next]] = true
		out = append(out, rest[next])
		rest = append(rest[:next], rest[next+1:]...)
	}
	return out
}

func needs(g string, mods []string, pkgs []modpkg.Package) []string {
	keep := map[string]bool{g: true}
	todo := []string{g}
	for len(todo) > 0 {
		x := todo[0]
		todo = todo[1:]
		for _, d := range depsOf(x, pkgs) {
			if !keep[d] {
				keep[d] = true
				todo = append(todo, d)
			}
		}
	}
	var out []string
	for _, m := range mods {
		if keep[m] {
			out = append(out, m)
		}
	}
	return out
}

// withDependents returns g and every mod of the modset that needs it, directly or through others.
func withDependents(g string, mods []string, pkgs []modpkg.Package) []string {
	gone := map[string]bool{g: true}
	for changed := true; changed; {
		changed = false
		for _, p := range pkgs {
			if gone[p.GUID] {
				continue
			}
			for _, d := range p.Deps {
				if gone[strings.ToUpper(d.GUID)] {
					gone[p.GUID], changed = true, true
					break
				}
			}
		}
	}
	var out []string
	for _, m := range mods {
		if gone[m] {
			out = append(out, m)
		}
	}
	return out
}

func without(mods, removed []string) []string {
	drop := map[string]bool{}
	for _, r := range removed {
		drop[r] = true
	}
	var out []string
	for _, m := range mods {
		if !drop[m] {
			out = append(out, m)
		}
	}
	return out
}

// runConfig is the admin's config for one start: only r.mods, hidden, on the test port, without rcon, a2s,
// passwords and admins.
func runConfig(cfg map[string]any, r *run, port int) ([]byte, error) {
	b, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	var c map[string]any
	json.Unmarshal(b, &c) // a deep copy
	if r.world != "" {
		set(c, r.world, "game", "scenarioId")
	}
	// the config's entries (with their versions) where it has them, plain entries for the mods of a resolved list
	entries := map[string]any{}
	if all, ok := get(c, "game", "mods").([]any); ok {
		for _, m := range all {
			e, _ := m.(map[string]any)
			id, _ := e["modId"].(string)
			if id = strings.ToUpper(strings.TrimSpace(id)); entries[id] == nil {
				entries[id] = m
			}
		}
	}
	var list []any
	for _, g := range r.mods {
		if e, ok := entries[g]; ok {
			list = append(list, e)
		} else {
			list = append(list, map[string]any{"modId": g})
		}
	}
	if list == nil {
		list = []any{}
	}
	set(c, list, "game", "mods")
	set(c, false, "game", "visible")
	set(c, float64(port), "bindPort")
	set(c, float64(port), "publicPort")
	delete(c, "rcon")
	delete(c, "a2s")
	if g, ok := c["game"].(map[string]any); ok {
		delete(g, "password")
		delete(g, "passwordAdmin")
		delete(g, "admins")
		if n, ok := g["name"].(string); ok && n != "" {
			g["name"] = "[initcost] " + n
		} else {
			g["name"] = "[initcost]" // the server requires a name
		}
	}
	return json.MarshalIndent(c, "", "  ")
}

func get(m map[string]any, keys ...string) any {
	var v any = m
	for _, k := range keys {
		mm, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = mm[k]
	}
	return v
}

func set(m map[string]any, value any, keys ...string) {
	for _, k := range keys[:len(keys)-1] {
		next, ok := m[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[k] = next
		}
		m = next
	}
	m[keys[len(keys)-1]] = value
}

// start starts the server for r, waits until it is ready or failed, stops it and reads the log.
var errInterrupted = errors.New("interrupted")

func start(o Options, cfg map[string]any, profile string, r *run, interrupt chan os.Signal) error {
	if err := os.MkdirAll(profile, 0o755); err != nil {
		return err
	}
	b, err := runConfig(cfg, r, o.Port)
	if err != nil {
		return err
	}
	cfgPath := filepath.Join(profile, "server.json")
	if err := os.WriteFile(cfgPath, b, 0o644); err != nil {
		return err
	}
	args := []string{"-config", cfgPath, "-profile", profile, "-maxFPS", "60", "-logTime", "datetime",
		"-bindPort", fmt.Sprint(o.Port), "-addonDownloadDir", o.Cache}
	exe := "./ArmaReforgerServer"
	if runtime.GOOS == "windows" {
		exe = filepath.Join(o.ServerDir, "ArmaReforgerServer.exe")
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = o.ServerDir
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()

	deadline := time.Now().Add(o.Timeout)
	var logPath string
	downloads := 0 // "Addon Download started" lines seen: while the server downloads mods, the deadline moves on
	done := false
	for !done && time.Now().Before(deadline) {
		select {
		case <-exited:
			done = true
			continue
		case <-interrupt:
			stop(cmd, exited)
			return errInterrupted
		case <-time.After(time.Second):
		}
		if logPath == "" {
			logPath = newestLog(profile)
			if logPath == "" {
				continue
			}
		}
		b, _ := os.ReadFile(logPath)
		t := string(b)
		done = strings.Contains(t, "Starting RPL server") || strings.Contains(t, "Unable to initialize the game")
		if n := strings.Count(t, "Addon Download started"); n > downloads {
			downloads = n
			deadline = time.Now().Add(o.Timeout) // a new download: the server is still working
		}
	}
	timedOut := !done
	stop(cmd, exited)
	if logPath == "" {
		return errors.New("no console.log")
	}
	if timedOut {
		r.log = logPath
		return fmt.Errorf("%w after %s without progress (raise -timeout)", errTimeout, o.Timeout)
	}
	r.log = logPath
	return read(r)
}

func newestLog(profile string) string {
	m, _ := filepath.Glob(filepath.Join(profile, "logs", "*", "console.log"))
	if len(m) == 0 {
		return ""
	}
	sort.Strings(m)
	return m[len(m)-1]
}

// stop ends the server: Ctrl+C (a clean shutdown) where there are signals, else it is killed (the log up to the
// ready line is all that is needed).
func stop(cmd *exec.Cmd, exited chan struct{}) {
	select {
	case <-exited:
		return
	default:
	}
	if runtime.GOOS == "windows" || cmd.Process.Signal(os.Interrupt) != nil {
		cmd.Process.Kill()
		<-exited
		return
	}
	select {
	case <-exited:
	case <-time.After(30 * time.Second):
		cmd.Process.Kill()
		<-exited
	}
}

// errTimeout: a start gave no result in time; with -alone the packages may be incomplete, so nothing is measured.
var errTimeout = errors.New("no result")

// readRun reads the newest log of an earlier run.
func readRun(profile string, r *run) error {
	r.log = newestLog(profile)
	if r.log == "" {
		return errors.New("no console.log")
	}
	return read(r)
}

var (
	gameVerRe   = regexp.MustCompile(`^Creating game instance\(.*\), version (\S+) built`)
	engineVerRe = regexp.MustCompile(`^Initializing engine, version (\S+)`)
)

func read(r *run) error {
	f, err := os.Open(r.log)
	if err != nil {
		return err
	}
	defer f.Close()
	var c startup.Collector
	lr := logfile.NewReader(f)
	for {
		e, err := lr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		c.Add(e)
		if m := gameVerRe.FindStringSubmatch(e.Text); m != nil {
			r.game1 = m[1]
		}
		if m := engineVerRe.FindStringSubmatch(e.Text); m != nil {
			r.engine = m[1]
		}
	}
	r.start = c.Summary()
	for _, m := range r.start.Modules {
		if m.Name == "Game" {
			r.game = m
		}
	}
	for _, p := range r.start.Phases {
		if p.Name == "Game::LoadEntities" {
			r.loadMs = p.Ms
		}
	}
	if r.start.Failed != "" {
		// after a failed load the server loads the game without mods again: its numbers are not this modset's
		return fmt.Errorf("did not start: %s", r.start.Failed)
	}
	if r.game.Files == 0 {
		return errors.New("no Game script module in the log")
	}
	return nil
}

// planData is what the plan needs from the mod packages: the packages (dependencies, scripts) and the mod that
// holds the scenario. A measurement saves it in <out>/packages.json, because the downloaded mods are removed at the
// end; -read takes it from there (older measurements: from the download folder).
func planData(out string, o Options, mods []string, scenario string) ([]modpkg.Package, string) {
	var saved struct {
		ScenarioOwner string
		Packages      []modpkg.Package
	}
	path := filepath.Join(out, "packages.json")
	if o.Read {
		if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &saved) == nil {
			return saved.Packages, saved.ScenarioOwner
		}
	}
	pkgs := packages([]string{filepath.Join(o.Cache, "addons")}, mods)
	owner := scenarioOwner(scenario, pkgs)
	if !o.Read {
		saved.ScenarioOwner = owner
		for _, p := range pkgs {
			p.Files = nil // only the scenario's owner needs them, and that is already found
			saved.Packages = append(saved.Packages, p)
		}
		if b, err := json.MarshalIndent(saved, "", " "); err == nil {
			os.WriteFile(path, b, 0o644)
		}
	}
	return pkgs, owner
}

// cacheEntries returns the mod folders already in the download folder, nil if the folder does not exist.
func cacheEntries(cache string) map[string]bool {
	if _, err := os.Stat(cache); err != nil {
		return nil
	}
	have := map[string]bool{}
	es, _ := os.ReadDir(filepath.Join(cache, "addons"))
	for _, e := range es {
		have[e.Name()] = true
	}
	return have
}

// cleanCache removes what the server downloaded during the measurement: the whole folder if it did not exist
// before, else only the mod folders that are new in its addons folder. Mods that were there stay.
func cleanCache(cache string, before map[string]bool, w io.Writer) {
	if before == nil {
		size := dirSize(cache)
		if err := os.RemoveAll(cache); err != nil {
			fmt.Fprintf(w, "! could not remove the downloaded mods: %v\n", err)
			return
		}
		if size > 0 {
			fmt.Fprintf(w, "removed the downloaded mods (%s, %s); -keep-mods keeps them\n", cache, sizeText(size))
		}
		return
	}
	es, _ := os.ReadDir(filepath.Join(cache, "addons"))
	var n int
	var size int64
	for _, e := range es {
		if before[e.Name()] {
			continue
		}
		dir := filepath.Join(cache, "addons", e.Name())
		size += dirSize(dir)
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(w, "! could not remove %s: %v\n", dir, err)
			continue
		}
		n++
	}
	if n > 0 {
		fmt.Fprintf(w, "removed %d mods downloaded during the measurement from %s (%s); the %d that were there stay; -keep-mods keeps all\n",
			n, cache, sizeText(size), len(before))
	}
}

func dirSize(dir string) int64 {
	var size int64
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				size += fi.Size()
			}
		}
		return nil
	})
	return size
}

func sizeText(b int64) string {
	if b >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	}
	return fmt.Sprintf("%d MB", b>>20)
}

// group holds the starts on one scenario: the full modset's average and how much the starts without one mod
// differ from it when nothing real changes.
type group struct {
	base      run
	full      []run
	cDrift    float64 // compile: median difference of the mods without scripts, subtracted from each
	lDrift    float64 // world load: median difference of all starts without one mod, subtracted from each
	noiseFrom string
	ownNoise  bool    // the noise comes from this group's mods without scripts
	cLo, cHi  float64 // compile difference (after drift) that means nothing
	lLo, lHi  float64 // world load difference (after drift) that means nothing
}

// minSamples is the least number of starts that the noise and the world load drift are taken from; minDrift the
// least number of mods without scripts that the compile drift is taken from.
const (
	minSamples = 5
	minDrift   = 3
)

// newGroup works out the base, drift and noise of the starts on one scenario.
//
// Drift: the starts without one mod are often faster or slower than the full starts as a whole (disk cache, CPU
// clock). For the compile time the mods without scripts show it, since they change nothing in the script module:
// their median is the offset. For the world load every mod can change something, so the median over all starts
// is taken, which assumes the typical mod adds no measurable world load.
//
// Noise: the 10th to 90th percentile of the mods without scripts after the drift. A group with too few of them
// (the scenario mod's group on the fallback scenario) borrows the main group's noise, since the noise is the
// machine's; without that, the spread of the full starts.
func newGroup(full []run, mods []*run, main *group) *group {
	g := &group{full: full, base: average(full)}
	var loads, cs, ls []float64
	for _, r := range mods {
		loads = append(loads, g.base.loadMs-r.loadMs)
	}
	if len(loads) >= minSamples {
		g.lDrift = percentile(loads, 50)
	}
	for _, r := range mods {
		if r.game.Files == g.base.game.Files && r.game.Classes == g.base.game.Classes {
			cs = append(cs, g.base.game.CompileMs-r.game.CompileMs)
			ls = append(ls, g.base.loadMs-r.loadMs-g.lDrift)
		}
	}
	if len(cs) >= minDrift {
		g.cDrift = percentile(cs, 50)
		for i := range cs {
			cs[i] -= g.cDrift
		}
	}
	switch {
	case len(cs) >= minSamples:
		g.noiseFrom, g.ownNoise = fmt.Sprintf("%d mods without scripts", len(cs)), true
		g.cLo, g.cHi = percentile(cs, 10), percentile(cs, 90)
		g.lLo, g.lHi = percentile(ls, 10), percentile(ls, 90)
	case main != nil && main.ownNoise:
		g.noiseFrom = "the main scenario's " + main.noiseFrom
		g.cLo, g.cHi, g.lLo, g.lHi = main.cLo, main.cHi, main.lLo, main.lHi
	case len(full) > 1:
		g.noiseFrom = fmt.Sprintf("%d starts of the full modset", len(full))
		lo, hi := spread(full, func(r run) float64 { return r.game.CompileMs })
		g.cLo, g.cHi = lo-hi, hi-lo
		lo, hi = spread(full, func(r run) float64 { return r.loadMs })
		g.lLo, g.lHi = lo-hi, hi-lo
	}
	return g
}

// cost is what the full modset has more than run r, compile time and world load without the drift.
func (g *group) cost(r run) string {
	return fmt.Sprintf("compile %+.0f ms, files %+d, classes %+d, static %+d K, world load %+.0f ms",
		g.base.game.CompileMs-r.game.CompileMs-g.cDrift, g.base.game.Files-r.game.Files, g.base.game.Classes-r.game.Classes,
		g.base.game.StaticKB-r.game.StaticKB, g.base.loadMs-r.loadMs-g.lDrift)
}

func (g *group) describe(p func(string, ...any), name string) {
	p("  full modset   %s%d script files, %d classes, %d K static memory, compile %.0f ms, world load %.0f ms (%d starts)",
		name, g.base.game.Files, g.base.game.Classes, g.base.game.StaticKB, g.base.game.CompileMs, g.base.loadMs, len(g.full))
	if g.noiseFrom != "" {
		p("  noise         %sfrom %s: compile %+.0f to %+.0f ms, world load %+.0f to %+.0f ms (smaller differences mean nothing)",
			name, g.noiseFrom, g.cLo, g.cHi, g.lLo, g.lHi)
	}
	faster := func(d float64) string {
		if d > 0 {
			return "faster"
		}
		return "slower"
	}
	var drift []string
	if g.cDrift != 0 {
		drift = append(drift, fmt.Sprintf("compiled %.0f ms %s", abs(g.cDrift), faster(g.cDrift)))
	}
	if g.lDrift != 0 {
		drift = append(drift, fmt.Sprintf("loaded the world %.0f ms %s", abs(g.lDrift), faster(g.lDrift)))
	}
	if len(drift) > 0 {
		p("  drift         %sthe starts without one mod %s than the full starts (median);", name, strings.Join(drift, " and "))
		p("                that is subtracted from each row below")
	}
}

// evaluation is what the starts give: the full modset's group per scenario ("" the measurement's, else the
// fallback) and the start without mods.
type evaluation struct {
	groups  map[string]*group // nil when the full modset did not start
	vanilla *run
}

func evaluate(runs []*run) evaluation {
	full := map[string][]run{}
	measured := map[string][]*run{}
	var e evaluation
	for _, r := range runs {
		if r.err != nil || r.skipped != "" || r.first {
			continue
		}
		switch {
		case r.label == "vanilla":
			e.vanilla = r
		case r.alone:
		case r.target != "":
			measured[r.world] = append(measured[r.world], r)
		case strings.HasPrefix(r.label, "full-"):
			full[r.world] = append(full[r.world], *r)
		}
	}
	if len(full[""]) == 0 {
		return e
	}
	main := newGroup(full[""], measured[""], nil)
	e.groups = map[string]*group{"": main}
	for world, fs := range full {
		if world != "" {
			e.groups[world] = newGroup(fs, measured[world], main)
		}
	}
	return e
}

func result(w io.Writer, scenario, out string, runs []*run, names map[string]string, pkgs []modpkg.Package, mods, collections []string) {
	p := func(format string, a ...any) { fmt.Fprintf(w, format+"\n", a...) }
	ev := evaluate(runs)
	vanilla := ev.vanilla
	p("INIT COST PER MOD (muninn initcost)")
	p("  scenario      %s", scenario)
	p("  runs          %s", out)
	for _, c := range collections {
		p("  mod list      %s: measured as the mods it needs, one by one", names[c])
	}
	if ev.groups == nil {
		for _, r := range runs {
			if r.label == "full-1" && r.err != nil {
				p("  ! nothing to compare, the full modset %v", r.err)
				p("    log: %s", r.log)
			}
		}
		return
	}
	groups := ev.groups
	main := groups[""]
	p("  mods          %d", len(mods))
	main.describe(p, "")
	if alt := groups[FallbackScenario]; alt != nil {
		p("  fallback      the scenario's mod and the mods it needs are measured on %s (%s), against the full modset",
			fallbackName, FallbackScenario)
		p("                on it: their script costs compare with the others, their world load only among them")
		alt.describe(p, fallbackName+": ")
	}
	for _, r := range runs {
		if r.first && r.err == nil && len(collections) > 0 {
			var ns []string
			for _, c := range collections {
				ns = append(ns, names[c])
			}
			p("  mod lists     own content of %s: %s", strings.Join(ns, ", "), cost(*r, main.base))
		}
	}
	if vanilla != nil {
		switch g := groups[vanilla.world]; {
		case g != nil && vanilla.world != "":
			p("  all mods      %s (on %s)", cost(g.base, *vanilla), fallbackName)
		case g != nil:
			p("  all mods      %s", cost(g.base, *vanilla))
		default:
			p("  all mods      %s (without mods on another scenario: the world load is not comparable)", scriptCost(main.base, *vanilla))
		}
	}
	if missing := len(mods) - countIn(pkgs, mods); missing > 0 {
		p("  ! no package found for %d mods: their dependencies are unknown, they are measured alone", missing)
	}
	p("")
	p("  left out (with the mods that need it)                cost of what was left out")
	type line struct {
		text   string
		static int
	}
	var lines []line
	for _, r := range runs {
		if r.target == "" {
			continue
		}
		label := names[r.target]
		var others []string
		for _, g := range r.removed {
			if g != r.target {
				others = append(others, names[g])
			}
		}
		if len(others) > 0 {
			label += " (+ " + strings.Join(others, ", ") + ")"
		}
		g := groups[r.world]
		switch {
		case r.skipped != "":
			lines = append(lines, line{fmt.Sprintf("  %-52s not measured: %s", label, r.skipped), -2})
		case r.err != nil:
			lines = append(lines, line{fmt.Sprintf("  %-52s failed: %v", label, r.err), -1})
		case g == nil:
			lines = append(lines, line{fmt.Sprintf("  %-52s not measured: the full modset did not start on %s", label, fallbackName), -1})
		default:
			text := fmt.Sprintf("  %-52s %s", label, g.cost(*r))
			if r.world != "" {
				text += " [" + fallbackName + "]"
			}
			lines = append(lines, line{text, g.base.game.StaticKB - r.game.StaticKB})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].static > lines[j].static })
	for _, l := range lines {
		p("%s", l.text)
	}
	p("")
	p("  Static memory, files and classes are exact on any machine; compile time and world load depend on the CPU")
	p("  and vary between starts (see noise). These are start-up costs only: what a mod costs while players are on")
	p("  the server shows in the session logs (Huginn, muninn compare). A mod that others need is measured together")
	p("  with them; its own share is that row minus theirs.")
}

func countIn(pkgs []modpkg.Package, mods []string) int {
	in := map[string]bool{}
	for _, p := range pkgs {
		in[p.GUID] = true
	}
	n := 0
	for _, m := range mods {
		if in[m] {
			n++
		}
	}
	return n
}

// scriptCost is cost without the world load.
func scriptCost(full, r run) string {
	return fmt.Sprintf("compile %+.0f ms, files %+d, classes %+d, static %+d K",
		full.game.CompileMs-r.game.CompileMs, full.game.Files-r.game.Files, full.game.Classes-r.game.Classes,
		full.game.StaticKB-r.game.StaticKB)
}

// cost is what the full modset has more than run r.
func cost(full, r run) string {
	return fmt.Sprintf("compile %+.0f ms, files %+d, classes %+d, static %+d K, world load %+.0f ms",
		full.game.CompileMs-r.game.CompileMs, full.game.Files-r.game.Files, full.game.Classes-r.game.Classes,
		full.game.StaticKB-r.game.StaticKB, full.loadMs-r.loadMs)
}

func average(rs []run) run {
	a := rs[0]
	var c, l float64
	for _, r := range rs {
		c += r.game.CompileMs
		l += r.loadMs
	}
	a.game.CompileMs = c / float64(len(rs))
	a.loadMs = l / float64(len(rs))
	return a
}

// percentile of xs (linear between neighbours); xs is not changed.
func percentile(xs []float64, q float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	pos := q / 100 * float64(len(s)-1)
	i := int(pos)
	if i+1 >= len(s) {
		return s[len(s)-1]
	}
	return s[i] + (pos-float64(i))*(s[i+1]-s[i])
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func spread(rs []run, f func(run) float64) (lo, hi float64) {
	lo, hi = f(rs[0]), f(rs[0])
	for _, r := range rs[1:] {
		lo, hi = min(lo, f(r)), max(hi, f(r))
	}
	return lo, hi
}

func shorten(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// resultAlone writes the measurement of the mods alone: each mod with the mods it needs against no mods.
func resultAlone(w io.Writer, scenario, out string, runs []*run, names map[string]string) {
	p := func(format string, a ...any) { fmt.Fprintf(w, format+"\n", a...) }
	ev := evaluate(runs)
	v := ev.vanilla
	p("INIT COST PER MOD, EACH ALONE (muninn initcost -alone)")
	p("  scenario      %s", scenario)
	p("  runs          %s", out)
	for _, r := range runs {
		if r.label == "full-1" && r.err != nil {
			p("  ! the full modset did not start (%v): measured anyway, each mod alone", r.err)
		}
	}
	if v == nil {
		p("  ! nothing to compare, the start without mods failed")
		return
	}
	if v.world != "" {
		p("  scenario      the scenario is a mod's: every start of this measurement loads %s (%s)", fallbackName, FallbackScenario)
	}
	p("  without mods  %d script files, %d classes, %d K static memory, compile %.0f ms, world load %.0f ms",
		v.game.Files, v.game.Classes, v.game.StaticKB, v.game.CompileMs, v.loadMs)
	if v.lim != nil && v.lim.Error == "" {
		p("                room under the script limits: functions/types %d, static initializers %d", v.lim.Types, v.lim.Statics)
	}
	p("")
	p("  mod (with the mods it needs)                         cost against no mods")
	type line struct {
		text   string
		static int
	}
	var lines []line
	for _, r := range runs {
		if !r.alone {
			continue
		}
		label := names[r.target]
		var others []string
		for _, g := range r.mods {
			if g != r.target {
				others = append(others, names[g])
			}
		}
		if len(others) > 0 {
			label += " (+ " + strings.Join(others, ", ") + ")"
		}
		switch {
		case r.skipped != "":
			lines = append(lines, line{fmt.Sprintf("  %-52s not measured: %s", label, r.skipped), -2})
		case r.err != nil:
			lines = append(lines, line{fmt.Sprintf("  %-52s failed: %v", label, r.err), -1})
		default:
			text := "  " + fmt.Sprintf("%-52s %s", label, cost(*r, *v))
			if s := aloneShare(r, v); s != nil {
				text += fmt.Sprintf(", limits: functions/types %d, static initializers %d", s.Types, s.Statics)
			}
			if len(r.mods) > 1 {
				switch own := ownShare(r, v, runs); {
				case own == nil:
					text += "; own share not measured (the start with only the mods it needs is missing)"
				case own.Limits != nil:
					text += fmt.Sprintf("; own share: %d script files, %d K static memory, functions/types %d, static initializers %d",
						own.Files, own.StaticKB, own.Limits.Types, own.Limits.Statics)
				default:
					text += fmt.Sprintf("; own share: %d script files, %d K static memory", own.Files, own.StaticKB)
				}
			}
			lines = append(lines, line{text, r.game.StaticKB - v.game.StaticKB})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].static > lines[j].static })
	for _, l := range lines {
		p("%s", l.text)
	}
	p("")
	p("  Each row is the mod with the mods it needs against a start without mods; its own share is what it adds to")
	p("  the mods it needs (the start with them against the start with only them). Files, classes, static memory and")
	p("  the limits are exact and do not depend on the machine or the rest of the modset; compile time and world load")
	p("  depend on the CPU and are given for information. Next to other mods a mod can cost less (shared code, mods")
	p("  that replace the same vanilla scripts): measure the modset without -alone for that.")
}

// aloneShare is what a mod alone takes of the room under the script limits, nil when not measured.
func aloneShare(r, v *run) *Limits {
	if r.lim == nil || r.lim.Error != "" || v.lim == nil || v.lim.Error != "" || r.lim.Types < 0 || r.lim.Statics < 0 {
		return nil
	}
	return &Limits{Types: v.lim.Types - r.lim.Types, Statics: v.lim.Statics - r.lim.Statics}
}

// setKey identifies a set of mods, in any order.
func setKey(gs []string) string {
	s := append([]string{}, gs...)
	sort.Strings(s)
	return strings.Join(s, ",")
}

// baseRuns plans, for -alone, the starts a mod's own share needs: the mods it needs without it. Most of them are
// already planned (a mod that needs one other mod: that mod's own start), so only the missing sets are added, each
// once (docs/DESIGN.md, "own share").
func baseRuns(plan []*run, mods []string, world string) []*run {
	have := map[string]bool{}
	for _, r := range plan {
		if r.alone && r.skipped == "" {
			have[setKey(without(mods, r.removed))] = true
		}
	}
	var out []*run
	for _, r := range plan {
		if !r.alone || r.skipped != "" {
			continue
		}
		var base []string
		for _, g := range without(mods, r.removed) {
			if g != r.target {
				base = append(base, g)
			}
		}
		k := setKey(base)
		if len(base) == 0 || have[k] {
			continue
		}
		have[k] = true
		sum := sha1.Sum([]byte(k))
		out = append(out, &run{label: "needs-" + hex.EncodeToString(sum[:6]), base: true, removed: without(mods, base),
			world: world})
	}
	return out
}

// baseOf is the measured start with exactly the mods r needs, without r's mod: nil when there is none.
func baseOf(r *run, runs []*run) *run {
	var base []string
	for _, g := range r.mods {
		if g != r.target {
			base = append(base, g)
		}
	}
	if len(base) == 0 {
		return nil
	}
	k := setKey(base)
	for _, b := range runs {
		if (b.alone || b.base) && b != r && b.err == nil && b.skipped == "" && setKey(b.mods) == k {
			return b
		}
	}
	return nil
}

// ownShare is what r's mod adds to the mods it needs: r against the start with only those (or against no mods when
// it needs none). nil when that start is missing or failed.
func ownShare(r, v *run, runs []*run) *Share {
	b := v
	if len(r.mods) > 1 {
		b = baseOf(r, runs)
	}
	if b == nil || r.err != nil || r.skipped != "" {
		return nil
	}
	s := &Share{Files: r.game.Files - b.game.Files, Classes: r.game.Classes - b.game.Classes,
		StaticKB: r.game.StaticKB - b.game.StaticKB}
	if r.lim != nil && r.lim.Error == "" && b.lim != nil && b.lim.Error == "" && r.lim.Types >= 0 && r.lim.Statics >= 0 {
		s.Limits = &Limits{Types: b.lim.Types - r.lim.Types, Statics: b.lim.Statics - r.lim.Statics}
	}
	return s
}

var notOnWorkshopRe = regexp.MustCompile(`Addon ([0-9A-Fa-f]{16}) - Addon was not found on workshop`)

// notOnWorkshop reads the GUIDs a start could not download from its log.
func notOnWorkshop(log string) map[string]bool {
	out := map[string]bool{}
	b, err := os.ReadFile(log)
	if err != nil {
		return out
	}
	for _, m := range notOnWorkshopRe.FindAllStringSubmatch(string(b), -1) {
		out[strings.ToUpper(m[1])] = true
	}
	return out
}

// unavailable returns the mods of the modset that are missing on the Workshop or need a mod that is, with the reason.
// Without deps (offline) only the missing mods themselves are found.
func unavailable(mods []string, missing map[string]bool, names map[string]string, deps func(string) ([]string, error)) map[string]string {
	out := map[string]string{}
	if len(missing) == 0 {
		return out
	}
	var list []string
	for g := range missing {
		list = append(list, g)
	}
	sort.Strings(list)
	for _, g := range mods {
		if missing[g] {
			out[g] = "not on the Workshop any more (removed or hidden)"
			continue
		}
		if deps == nil {
			continue
		}
		ds, err := deps(g)
		if err != nil {
			continue
		}
		for _, d := range ds {
			if missing[strings.ToUpper(d)] {
				out[g] = "needs " + orGUID(names[strings.ToUpper(d)], strings.ToUpper(d)) + ", which is not on the Workshop any more"
				break
			}
		}
	}
	return out
}

// dropMods takes mods out of the modset and the config's mod list.
func dropMods(cfg map[string]any, mods []string, drop map[string]string) []string {
	var keep []string
	for _, g := range mods {
		if _, ok := drop[g]; !ok {
			keep = append(keep, g)
		}
	}
	if list, ok := get(cfg, "game", "mods").([]any); ok {
		var out []any
		for _, m := range list {
			e, _ := m.(map[string]any)
			id, _ := e["modId"].(string)
			if _, ok := drop[strings.ToUpper(strings.TrimSpace(id))]; !ok {
				out = append(out, m)
			}
		}
		set(cfg, out, "game", "mods")
	}
	return keep
}

// missingPackages lists g and the mods it needs, transitively, that have no package.
func missingPackages(g string, pkgs []modpkg.Package) []string {
	have := map[string]bool{}
	for _, p := range pkgs {
		have[p.GUID] = true
	}
	seen := map[string]bool{}
	var out []string
	todo := []string{g}
	for len(todo) > 0 {
		x := todo[0]
		todo = todo[1:]
		if seen[x] || vanillaGUIDs[x] {
			continue
		}
		seen[x] = true
		if !have[x] {
			out = append(out, x)
			continue
		}
		todo = append(todo, depsOf(x, pkgs)...)
	}
	sort.Strings(out)
	return out
}

func orGUID(name, guid string) string {
	if name == "" {
		return guid
	}
	return name + " (" + guid + ")"
}

// findGone returns the mods a failed start could not download: those its log names, or, when it names none but
// failed to fetch the mods' details, the mods and dependencies the Workshop has no page for (one lookup each).
func findGone(log string, mods []string, o Options, w io.Writer) map[string]bool {
	missing := notOnWorkshop(log)
	if len(missing) > 0 || o.ModDeps == nil || o.ModGone == nil {
		return missing
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "Failed to fetch addon details") {
		return missing
	}
	seen := map[string]bool{}
	var all []string
	add := func(g string) {
		g = strings.ToUpper(g)
		if !seen[g] && !vanillaGUIDs[g] {
			seen[g] = true
			all = append(all, g)
		}
	}
	for _, g := range mods {
		add(g)
		ds, _ := o.ModDeps(g)
		for _, d := range ds {
			add(d)
		}
	}
	fmt.Fprintf(w, "      the Workshop could not resolve the mods: looking up %d mods and dependencies ...\n", len(all))
	for _, g := range all {
		if gone, err := o.ModGone(g); err == nil && gone {
			missing[g] = true
		}
	}
	return missing
}
