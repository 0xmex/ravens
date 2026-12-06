// Command initcost measures the start-up cost of each mod of a modset on a local dedicated server (Linux): it
// starts the server once without mods, twice with the full modset and once per mod with that mod left out (and the
// mods that need it, which cannot load without it), stops each run as soon as the server is ready, and compares
// the script module (compile time, files, classes, static memory) and the world load.
//
// A developer tool for a test machine, not part of Muninn: it starts servers. Usage (from analyser/):
//
//	go run ./cmd/initcost -mods <GUID>,<GUID>,... [-scenario <resource>] [-addons <folder>] [-runs N] [-out <folder>]
//
// With -read <folder> it starts nothing and evaluates the runs of an earlier measurement in that folder again.
//
// The default scenario is vanilla Conflict Arland, so that every subset of the modset can start; a mission mod's
// own scenario fails in the run without that mod. Do not run it next to another server on port 2001: the world
// still loads, but the start fails at replication (the script numbers stay valid, the run is marked).
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/0xmex/ravens/analyser/internal/logfile"
	"github.com/0xmex/ravens/analyser/internal/modpkg"
	"github.com/0xmex/ravens/analyser/internal/startup"
)

type options struct {
	mods     []string
	scenario string
	addons   string
	server   string
	runs     int
	out      string
	timeout  time.Duration
	read     bool // evaluate the runs in out, start nothing
}

// run is one server start.
type run struct {
	label   string
	target  string   // the mod left out on purpose ("" for vanilla and full runs)
	removed []string // GUIDs left out
	mods    []string // GUIDs loaded
	log     string
	start   startup.Summary
	game    startup.Module
	loadMs  float64 // Game::LoadEntities
	err     error
}

func main() {
	home, _ := os.UserHomeDir()
	var o options
	var mods string
	flag.StringVar(&mods, "mods", "", "comma-separated mod GUIDs of the modset (dependencies included)")
	flag.StringVar(&o.scenario, "scenario", "{C41618FD18E9D714}Missions/23_Campaign_Arland.conf", "scenario resource")
	flag.StringVar(&o.addons, "addons", filepath.Join(home, ".local/share/Steam/steamapps/compatdata/1874880/pfx/drive_c/users/steamuser/Documents/My Games/ArmaReforger/addons"), "folder with the mod packages")
	flag.StringVar(&o.server, "server", filepath.Join(home, ".local/share/Steam/steamapps/common/Arma Reforger Server"), "dedicated server folder")
	flag.IntVar(&o.runs, "runs", 2, "runs of the full modset (the spread shows the noise of the times)")
	flag.StringVar(&o.out, "out", "", "folder for the run profiles (default ../testdata/initcost/<time>)")
	flag.DurationVar(&o.timeout, "timeout", 5*time.Minute, "longest wait for one start")
	var readDir string
	flag.StringVar(&readDir, "read", "", "evaluate the runs of an earlier measurement in this folder, start nothing")
	flag.Parse()
	for _, g := range strings.Split(mods, ",") {
		if g = strings.ToUpper(strings.TrimSpace(g)); g != "" {
			o.mods = append(o.mods, g)
		}
	}
	if len(o.mods) == 0 {
		fmt.Fprintln(os.Stderr, "initcost: -mods is required")
		os.Exit(2)
	}
	if readDir != "" {
		o.out, o.read = readDir, true
	}
	if o.out == "" {
		o.out = filepath.Join("..", "testdata", "initcost", time.Now().Format("2006-01-02_15-04-05"))
	}
	if err := measure(o, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "initcost:", err)
		os.Exit(1)
	}
}

func measure(o options, w io.Writer) error {
	out, err := filepath.Abs(o.out)
	if err != nil {
		return err
	}
	pkgs := modpkg.Dirs{o.addons}.Packages(o.mods)
	names := map[string]string{}
	for _, p := range pkgs {
		names[p.GUID] = p.DisplayName()
	}
	for _, g := range o.mods {
		if names[g] == "" {
			fmt.Fprintf(w, "! no package for %s in %s: its dependencies are unknown\n", g, o.addons)
			names[g] = g
		}
	}

	plan := []run{{label: "vanilla", removed: o.mods}}
	for i := 0; i < o.runs; i++ {
		plan = append(plan, run{label: fmt.Sprintf("full-%d", i+1)})
	}
	for _, g := range o.mods {
		plan = append(plan, run{label: "without-" + g, target: g, removed: withDependents(g, o.mods, pkgs)})
	}
	for i := range plan {
		r := &plan[i]
		r.mods = without(o.mods, r.removed)
		if o.read {
			r.err = readRun(filepath.Join(out, r.label), r)
			continue
		}
		fmt.Fprintf(w, "run %d/%d %s (%d mods) ... ", i+1, len(plan), r.label, len(r.mods))
		start := time.Now()
		r.err = start1(o, filepath.Join(out, r.label), r)
		if r.err != nil {
			fmt.Fprintf(w, "%v\n", r.err)
			continue
		}
		fmt.Fprintf(w, "%s\n", time.Since(start).Round(time.Second))
	}
	fmt.Fprintln(w)
	printResult(w, o, out, plan, names)
	return nil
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

// start1 starts the server with r.mods, waits until it is ready or failed, stops it and reads the log.
func start1(o options, profile string, r *run) error {
	if err := os.MkdirAll(profile, 0o755); err != nil {
		return err
	}
	args := []string{"-server", o.scenario, "-profile", profile, "-maxFPS", "60", "-logTime", "datetime"}
	if len(r.mods) > 0 {
		args = append(args, "-addonsDir", o.addons, "-addons", strings.Join(r.mods, ","))
	}
	cmd := exec.Command("./ArmaReforgerServer", args...)
	cmd.Dir = o.server
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	deadline := time.Now().Add(o.timeout)
	var logPath string
	finished := false
	for !finished && time.Now().Before(deadline) {
		select {
		case <-exited:
			finished = true
			continue
		case <-time.After(time.Second):
		}
		if logPath == "" {
			m, _ := filepath.Glob(filepath.Join(profile, "logs", "*", "console.log"))
			if len(m) == 0 {
				continue
			}
			sort.Strings(m)
			logPath = m[len(m)-1]
		}
		b, _ := os.ReadFile(logPath)
		t := string(b)
		finished = strings.Contains(t, "Starting RPL server") || strings.Contains(t, "Unable to initialize the game")
	}
	stop(cmd, exited)
	if logPath == "" {
		return errors.New("no console.log")
	}
	r.log = logPath
	return read(r)
}

// readRun reads the newest log of an earlier run.
func readRun(profile string, r *run) error {
	m, _ := filepath.Glob(filepath.Join(profile, "logs", "*", "console.log"))
	if len(m) == 0 {
		return errors.New("no console.log")
	}
	sort.Strings(m)
	r.log = m[len(m)-1]
	return read(r)
}

func stop(cmd *exec.Cmd, exited chan error) {
	if cmd.ProcessState != nil {
		return
	}
	cmd.Process.Signal(syscall.SIGINT)
	select {
	case <-exited:
	case <-time.After(30 * time.Second):
		cmd.Process.Kill()
		<-exited
	}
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
	if r.game.Files == 0 {
		return fmt.Errorf("no Game script module in the log (%s)", r.start.Failed)
	}
	return nil
}

func printResult(w io.Writer, o options, out string, runs []run, names map[string]string) {
	p := func(format string, a ...any) { fmt.Fprintf(w, format+"\n", a...) }
	var full []run
	var vanilla *run
	for i := range runs {
		r := &runs[i]
		if r.err != nil {
			continue
		}
		switch {
		case r.label == "vanilla":
			vanilla = r
		case strings.HasPrefix(r.label, "full-"):
			full = append(full, *r)
		}
	}
	if len(full) == 0 {
		p("no run of the full modset succeeded")
		return
	}
	base := average(full)
	p("INIT COST PER MOD (scenario %s; runs in %s)", o.scenario, out)
	p("  full modset   compile %.0f ms, %d script files, %d classes, %d K static memory, world load %.0f ms",
		base.game.CompileMs, base.game.Files, base.game.Classes, base.game.StaticKB, base.loadMs)
	if len(full) > 1 {
		lo, hi := spread(full, func(r run) float64 { return r.game.CompileMs })
		llo, lhi := spread(full, func(r run) float64 { return r.loadMs })
		p("  noise         %d runs of the full modset: compile %.0f to %.0f ms, world load %.0f to %.0f ms (smaller differences mean nothing)",
			len(full), lo, hi, llo, lhi)
	}
	if vanilla != nil {
		p("  all mods      %s", cost(base, *vanilla))
	}
	p("")
	p("  left out (with the mods that need it)                cost of what was left out")
	type line struct {
		text   string
		static int
	}
	var lines []line
	for _, r := range runs {
		if !strings.HasPrefix(r.label, "without-") {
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
		if r.err != nil {
			lines = append(lines, line{fmt.Sprintf("  %-52s failed: %v", label, r.err), -1})
			continue
		}
		note := ""
		if r.start.Failed != "" {
			note = "  (start failed after loading: " + shorten(r.start.Failed, 60) + ")"
		}
		lines = append(lines, line{fmt.Sprintf("  %-52s %s%s", label, cost(base, r), note), base.game.StaticKB - r.game.StaticKB})
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].static > lines[j].static })
	for _, l := range lines {
		p("%s", l.text)
	}
	p("")
	p("  Static memory, files and classes are exact; compile time and world load vary between runs (see noise).")
	p("  A mod that others need is measured together with them; its own share is that row minus theirs.")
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
