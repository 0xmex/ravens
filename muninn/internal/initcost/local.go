package initcost

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
)

// MeasureLocal estimates what a mod still in the making costs at start-up (muninn initcost -local): its unpacked
// Workbench project, with the Workshop mods it needs, against a start without mods, as -alone does for a Workshop
// mod. Every start is a probe start in command line mode (-addonsDir, -addons), because a server config cannot be
// combined with -addonsDir mods; the probe starts of -limits run the same way. The mods it needs are downloaded first
// by a start with a server config.
//
// It prints the result and writes nothing to keep: the values are an estimate of the published package, not a
// measurement of it, and are never community data.
//
// Expected to equal a measurement of the published package: script files, classes, static memory and the share of
// the script limits follow from the scripts alone. What can differ: scripts the project's resourceDatabase.rdb does
// not know yet are not compiled (the server compiles only folders the database lists, see probeFiles), and the
// packed upload may leave files out.
func MeasureLocal(o Options, project string, w io.Writer) error {
	project, err := filepath.Abs(project)
	if err != nil {
		return err
	}
	pkg, ok := modpkg.LoadDir(project)
	if !ok {
		return fmt.Errorf("%s: no Workbench project (no .gproj) or it cannot be read", project)
	}
	if pkg.Problem != "" {
		return fmt.Errorf("%s: %s", project, pkg.Problem)
	}
	if _, err := os.Stat(filepath.Join(project, "resourceDatabase.rdb")); err != nil {
		return fmt.Errorf("%s: no resourceDatabase.rdb: open the project in Workbench once, the server compiles only the script folders it lists", project)
	}
	out, err := os.MkdirTemp("", "muninn-local-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(out)
	if o.Cache == "" {
		o.Cache = filepath.Join(out, "download")
	}
	if o.Cache, err = filepath.Abs(o.Cache); err != nil {
		return err
	}
	if !o.KeepMods {
		defer cleanCache(o.Cache, cacheEntries(o.Cache), w)
	}
	for g := range officialAddons(o.ServerDir) {
		vanillaGUIDs[g] = true
	}
	var direct []string
	for _, d := range pkg.Deps {
		if g := strings.ToUpper(d.GUID); !vanillaGUIDs[g] {
			direct = append(direct, g)
		}
	}
	fmt.Fprintf(w, "local mod: %s (%s), project %s\n", pkg.DisplayName(), pkg.GUID, project)

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)

	// the Workshop mods it needs: downloaded by a start with a config, then read from the packages
	var needs []string
	if len(direct) > 0 {
		fmt.Fprintf(w, "download  %d mods it names, with what they need ... ", len(direct))
		r := &run{label: "download", mods: direct}
		cfg := map[string]any{}
		set(cfg, DefaultScenario, "game", "scenarioId")
		if err := start(o, cfg, filepath.Join(out, "download-start"), r, interrupt); err != nil {
			fmt.Fprintln(w, "failed")
			if errors.Is(err, errInterrupted) {
				return err
			}
			return fmt.Errorf("downloading what the mod needs: %w", err)
		}
		fmt.Fprintln(w, "done")
		pkgs := packages([]string{filepath.Join(o.Cache, "addons")}, direct)
		have := map[string]bool{}
		for _, p := range pkgs {
			have[p.GUID] = true
			needs = append(needs, p.GUID)
		}
		var miss []string
		for _, p := range pkgs {
			for _, d := range p.Deps {
				if g := strings.ToUpper(d.GUID); !have[g] && !vanillaGUIDs[g] {
					miss = append(miss, g)
				}
			}
		}
		for _, g := range direct {
			if !have[g] {
				miss = append(miss, g)
			}
		}
		if len(miss) > 0 {
			return fmt.Errorf("not downloaded: %s (not on the Workshop any more, or the Workshop did not answer: try again later)", strings.Join(miss, ", "))
		}
	}

	// the project is offered to the server through a folder of its own, so that nothing else next to it (another
	// copy of a mod it needs, a RavensProbe) is loaded with it
	dir := filepath.Join(out, "local")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	addonsDir := dir
	if err := os.Symlink(project, filepath.Join(dir, filepath.Base(project))); err != nil {
		// Windows without the right to create links: the project's own folder, with whatever lies next to it
		addonsDir = filepath.Dir(project)
		fmt.Fprintf(w, "note: loading the project from %s, other projects there with the same GUIDs would interfere\n", addonsDir)
	}
	p, err := newProber(o, out)
	if err != nil {
		return err
	}
	p.addons = filepath.Join(o.Cache, "addons") + "," + addonsDir

	type step struct {
		label string
		mods  []string
		res   localResult
	}
	steps := []*step{{label: "without mods"}}
	if len(needs) > 0 {
		steps = append(steps, &step{label: "only what it needs", mods: needs})
	}
	steps = append(steps, &step{label: "with the mod", mods: append(append([]string(nil), needs...), pkg.GUID)})
	hint := limits{Types: 4000, Statics: 700}
	for _, s := range steps {
		t := time.Now()
		fmt.Fprintf(w, "start     %s (%d mods) ... ", s.label, len(s.mods))
		ok, err := p.fits(s.mods, limitTypes, 0, interrupt)
		if err != nil {
			fmt.Fprintln(w, "failed")
			return err
		}
		if !ok {
			fmt.Fprintln(w, "failed")
			return fmt.Errorf("%s: the server did not start: %s", s.label, startFailure(p.last))
		}
		if s.res, err = gameCounts(p.last); err != nil {
			return fmt.Errorf("%s: %w", s.label, err)
		}
		l := p.measure(s.mods, hint, interrupt)
		if l.Error != "" {
			fmt.Fprintln(w, "failed")
			return fmt.Errorf("%s, script limits: %s", s.label, l.Error)
		}
		s.res.lim = l
		hint = l
		fmt.Fprintf(w, "%s\n", time.Since(t).Round(time.Second))
	}
	van, with := steps[0].res, steps[len(steps)-1].res
	printLocal(w, pkg, len(needs), van, with, steps[len(steps)-2].res, len(needs) > 0)
	return nil
}

// localResult is one start of MeasureLocal: the Game script module and the room under the limits.
type localResult struct {
	files, classes, staticKB int
	lim                      limits
}

var gameModuleRe = regexp.MustCompile(`Module: Game; loaded (\d+)x files; (\d+)x classes; used (\d+)K of static memory`)

// gameCounts reads the Game script module line of a start's log.
func gameCounts(log string) (localResult, error) {
	m := gameModuleRe.FindStringSubmatch(log)
	if m == nil {
		return localResult{}, errors.New("no Game script module in the log")
	}
	var r localResult
	r.files, _ = strconv.Atoi(m[1])
	r.classes, _ = strconv.Atoi(m[2])
	r.staticKB, _ = strconv.Atoi(m[3])
	return r, nil
}

var scriptErrRe = regexp.MustCompile(`SCRIPT\s+\(E\): (.*)`)

// startFailure names the first script error of a failed start, else a generic reason.
func startFailure(log string) string {
	if m := scriptErrRe.FindStringSubmatch(log); m != nil {
		return strings.TrimSpace(m[1])
	}
	return "see the server's console.log (no script error in it)"
}

// printLocal prints MeasureLocal's result: the mod with what it needs against no mods, and its own share against
// only what it needs, with the note that it is an estimate.
func printLocal(w io.Writer, pkg modpkg.Package, needs int, van, with, base localResult, hasNeeds bool) {
	p := func(format string, a ...any) { fmt.Fprintf(w, format+"\n", a...) }
	row := func(label string, a, b localResult) {
		p("  %-26s %8d %8d %9d %16d %20d", label, a.files-b.files, a.classes-b.classes, a.staticKB-b.staticKB,
			b.lim.Types-a.lim.Types, b.lim.Statics-a.lim.Statics)
	}
	p("")
	p("ESTIMATE for %s (%s), from the unpacked project", pkg.DisplayName(), pkg.GUID)
	p("  %-26s %8s %8s %9s %16s %20s", "", "files", "classes", "static K", "functions/types", "static initializers")
	if hasNeeds {
		row(fmt.Sprintf("with the %d mods it needs", needs), with, van)
		row("its own share", with, base)
	} else {
		row("the mod (needs no mods)", with, van)
	}
	p("  room left with it: %d of %d functions/types, %d of %d static initializers", with.lim.Types, van.lim.Types,
		with.lim.Statics, van.lim.Statics)
	p("")
	p("These values are an estimate: they come from the project as it is now, not from the published package. They")
	p("should equal a measurement of the package after the upload, but can differ: scripts in folders the project's")
	p("resourceDatabase.rdb does not list yet are not compiled here (open the project in Workbench to update it), and")
	p("the packed upload can leave files out. They are not community data and are not submitted.")
}
