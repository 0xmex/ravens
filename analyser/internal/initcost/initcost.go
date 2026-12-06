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
// folder but loaded the others in older versions from -addonsDir, which did not compile together.
package initcost

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/0xmex/ravens/analyser/internal/logfile"
	"github.com/0xmex/ravens/analyser/internal/modpkg"
	"github.com/0xmex/ravens/analyser/internal/startup"
)

// DefaultScenario is used without a config and without -scenario: vanilla Conflict Arland.
const DefaultScenario = "{C41618FD18E9D714}Missions/23_Campaign_Arland.conf"

// Options set a measurement.
type Options struct {
	Config    string   // the admin's server config (JSON); else Mods and Scenario
	Mods      []string // GUIDs, used without Config
	Scenario  string   // overrides the config's scenarioId
	ServerDir string   // the dedicated server's folder
	Cache     string   // the server's download folder (-addonDownloadDir); mods already there are reused
	Out       string   // folder for the runs and initcost.txt
	Runs      int      // starts of the full modset
	Port      int      // UDP port of the test starts
	Timeout   time.Duration
	Read      bool // evaluate the runs in Out again, start nothing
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
	log     string
	start   startup.Summary
	game    startup.Module
	loadMs  float64 // Game::LoadEntities
	err     error
}

var vanillaGUIDs = map[string]bool{"58D0FB3206B6F859": true, "5614BBCCBB55ED1C": true}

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
	total := 1 + o.Runs + len(mods) // vanilla, full starts, one per mod
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)

	plan := []*run{{label: "full-1"}}
	var pkgs []modpkg.Package
	var collections []string
	planned := false
	for i := 0; i < len(plan); i++ {
		r := plan[i]
		r.mods = without(mods, r.removed)
		if r.skipped == "" {
			if o.Read {
				r.err = readRun(filepath.Join(out, r.label), r)
			} else {
				fmt.Fprintf(w, "start %d/%d %s (%d mods) ... ", i+1, total, r.label, len(r.mods))
				t := time.Now()
				r.err = start(o, cfg, filepath.Join(out, r.label), r, interrupt)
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
		} else if !o.Read {
			fmt.Fprintf(w, "skip  %d/%d %s: %s\n", i+1, total, r.label, r.skipped)
		}
		if r.label == "full-1" && r.err != nil {
			for _, rest := range plan[i+1:] {
				rest.skipped = "the full modset did not start"
			}
			break // nothing to compare against
		}
		if !planned && r.label == "full-1" {
			// the full start has downloaded what was missing: now the packages tell the dependencies
			planned = true
			pkgs = packages([]string{filepath.Join(o.Cache, "addons")}, mods)
			for _, p := range pkgs {
				if names[p.GUID] == "" || names[p.GUID] == p.GUID {
					names[p.GUID] = p.DisplayName()
				}
			}
			fullLabel := "full-%d"
			owner := scenarioOwner(scenario, pkgs)
			if flat, lists := flatten(mods, pkgs, owner); len(lists) > 0 {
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
				v.world = DefaultScenario // the mod's scenario cannot load without mods
			}
			plan = append(plan, v)
			from := 2
			if r.first {
				from = 1
			}
			for i := from; i <= o.Runs; i++ {
				plan = append(plan, &run{label: fmt.Sprintf(fullLabel, i)})
			}
			for _, g := range mods {
				nr := &run{label: "without-" + g, target: g, removed: withDependents(g, mods, pkgs)}
				for _, x := range nr.removed {
					if x == owner {
						nr.skipped = "the scenario comes from " + names[owner] + " (measure it with -scenario and a vanilla scenario)"
					}
				}
				plan = append(plan, nr)
			}
			total = len(plan)
		}
	}
	for _, g := range mods {
		if names[g] == "" {
			names[g] = g
		}
	}

	var text strings.Builder
	result(&text, scenario, out, plan, names, pkgs, mods, collections)
	io.WriteString(w, "\n"+text.String())
	return os.WriteFile(filepath.Join(out, "initcost.txt"), []byte(text.String()), 0o644)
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
		list = append(list, map[string]any{"modId": g})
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
		if n, ok := g["name"].(string); ok {
			g["name"] = "[initcost] " + n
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
	for done := false; !done && time.Now().Before(deadline); {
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
	}
	stop(cmd, exited)
	if logPath == "" {
		return errors.New("no console.log")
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

// readRun reads the newest log of an earlier run.
func readRun(profile string, r *run) error {
	r.log = newestLog(profile)
	if r.log == "" {
		return errors.New("no console.log")
	}
	return read(r)
}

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

func result(w io.Writer, scenario, out string, runs []*run, names map[string]string, pkgs []modpkg.Package, mods, collections []string) {
	p := func(format string, a ...any) { fmt.Fprintf(w, format+"\n", a...) }
	var full []run
	var vanilla *run
	for _, r := range runs {
		if r.err != nil || r.skipped != "" || r.first {
			continue
		}
		switch {
		case r.label == "vanilla":
			vanilla = r
		case strings.HasPrefix(r.label, "full-"):
			full = append(full, *r)
		}
	}
	p("INIT COST PER MOD (muninn initcost)")
	p("  scenario      %s", scenario)
	p("  runs          %s", out)
	for _, c := range collections {
		p("  mod list      %s: measured as the mods it needs, one by one", names[c])
	}
	if len(full) == 0 {
		for _, r := range runs {
			if r.label == "full-1" && r.err != nil {
				p("  ! nothing to compare, the full modset %v", r.err)
				p("    log: %s", r.log)
			}
		}
		return
	}
	base := average(full)
	p("  full modset   %d mods, compile %.0f ms, %d script files, %d classes, %d K static memory, world load %.0f ms",
		len(mods), base.game.CompileMs, base.game.Files, base.game.Classes, base.game.StaticKB, base.loadMs)
	if len(full) > 1 {
		lo, hi := spread(full, func(r run) float64 { return r.game.CompileMs })
		llo, lhi := spread(full, func(r run) float64 { return r.loadMs })
		p("  noise         %d starts of the full modset: compile %.0f to %.0f ms, world load %.0f to %.0f ms (smaller differences mean nothing)",
			len(full), lo, hi, llo, lhi)
	}
	for _, r := range runs {
		if r.first && r.err == nil && len(collections) > 0 {
			var ns []string
			for _, c := range collections {
				ns = append(ns, names[c])
			}
			p("  mod lists     own content of %s: %s", strings.Join(ns, ", "), cost(*r, base))
		}
	}
	if vanilla != nil {
		if vanilla.world != "" {
			p("  all mods      %s (without mods on %s: the world load is not comparable)", scriptCost(base, *vanilla), vanilla.world)
		} else {
			p("  all mods      %s", cost(base, *vanilla))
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
		switch {
		case r.skipped != "":
			lines = append(lines, line{fmt.Sprintf("  %-52s not measured: %s", label, r.skipped), -2})
		case r.err != nil:
			lines = append(lines, line{fmt.Sprintf("  %-52s failed: %v", label, r.err), -1})
		default:
			lines = append(lines, line{fmt.Sprintf("  %-52s %s", label, cost(base, *r)), base.game.StaticKB - r.game.StaticKB})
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
