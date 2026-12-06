// Command muninn (part of Ravens) analyses the logs of an Arma Reforger server session.
//
// Usage:
//
//	muninn [-addons <folder>]... [-o <folder>] [-n] [-chart] [-intervals N] [-hitches N] [-messages N] <session log folder | console.log>
//	muninn compare [-o <folder>] [-n] <session> <session> [<session> ...]
//	muninn events [-kind <kinds>] [-mod <name>] [-min N] [-from HH:MM] [-to HH:MM] <session>
//	muninn initcost -config <server config.json> | -mods <GUID>,... [options]
//	muninn version
//
// A single session is printed and written to report.txt (the same text) and findings.json (compact, for AI tools)
// in the current folder, or in the folder given with -o; -n writes no files. Existing files are overwritten.
// -intervals, -hitches and -messages set how many worst intervals, hitches and message kinds findings.json lists
// (default 10, 0 to 100); the printed report and report.txt do not change. -chart also writes chart.html: the
// session's charts on one time axis with event filters, one file that opens offline in any browser (with -n it is
// the only file written).
//
// -addons names a folder with the mod packages: the server's addons folder or the game's Workshop download folder
// (one subfolder <Name>_<GUID> per mod). Muninn then lists each mod's version and dependencies and maps log messages
// to mods by the script files in the packages. Only the modset's packages are read, and of data.pak only its file
// list. Can be given more than once.
//
// compare takes two or more sessions (log folders or console.log files) in the given order, the first one is the
// baseline. A folder without a console.log (such as <profile>/logs) stands for all session folders in it, sorted by
// name, which for logs_<date>_<time> folders is the order in time. It also writes report.txt and findings.json
// (kind "compare"), like a single session; -o and -n as there.
//
// events lists the session's events with their times (hitches, alerts, over-budget reports, and per minute log
// messages and Huginn's counts), filtered by kind, mod, count per minute and time of day; see events.go.
//
// initcost starts the local dedicated server once per mod of a modset and measures what each mod costs at start-up
// (the only command that starts anything; see internal/initcost).
//
// data checks a measurement of initcost -alone and files it into the community data (internal/community).
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/0xmex/ravens/analyser/internal/chart"
	"github.com/0xmex/ravens/analyser/internal/modpkg"
	"github.com/0xmex/ravens/analyser/internal/report"
)

const usage = `usage: muninn [-addons <folder>]... [-o <folder>] [-n] [-chart] [-intervals N] [-hitches N] [-messages N]
              <session log folder | console.log>
       muninn compare [-o <folder>] [-n] <session> <session> [<session> ...]
       muninn events [-kind <kinds>] [-mod <name>] [-min N] [-from HH:MM] [-to HH:MM] <session>
       muninn initcost -config <server config.json> | -mods <GUID>,... [options]
       muninn data check|add|index ...   (community data, see muninn data)
       muninn version`

func main() {
	args := os.Args[1:]
	var err error
	switch {
	case len(args) == 1 && (args[0] == "version" || args[0] == "-version" || args[0] == "--version"):
		fmt.Println("muninn (Ravens)", report.Version)
		return
	case len(args) >= 1 && args[0] == "compare":
		var o compareOptions
		o, err = parseCompare(args[1:])
		var paths []string
		if err == nil {
			paths, err = expand(o.sessions)
		}
		if err == nil && len(paths) < 2 {
			err = fmt.Errorf("compare needs at least two sessions, found %d", len(paths))
		}
		if err == nil {
			err = compare(paths, o)
		}
	case len(args) >= 1 && args[0] == "initcost":
		err = runInitcost(args[1:], os.Stdout)
	case len(args) >= 1 && args[0] == "events":
		err = runEvents(args[1:], os.Stdout)
	case len(args) >= 1 && args[0] == "data":
		if err = runData(args[1:], os.Stdout); errors.Is(err, errRejected) {
			os.Exit(3)
		}
	case len(args) >= 1 && args[0] != "compare":
		var o options
		o, err = parseOptions(args)
		if err != nil {
			fmt.Fprintln(os.Stderr, "muninn:", err)
			fmt.Fprintln(os.Stderr, usage)
			os.Exit(2)
		}
		err = run(consoleLog(o.session), o)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "muninn:", err)
		os.Exit(1)
	}
}

// consoleLog turns a session folder into the path of its console.log.
func consoleLog(path string) string {
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		return filepath.Join(path, "console.log")
	}
	return path
}

// expand resolves the compare arguments into console.log paths.
func expand(args []string) ([]string, error) {
	var out []string
	for _, a := range args {
		fi, err := os.Stat(a)
		if err != nil {
			return nil, err
		}
		if !fi.IsDir() {
			out = append(out, a)
			continue
		}
		if _, err := os.Stat(filepath.Join(a, "console.log")); err == nil {
			out = append(out, filepath.Join(a, "console.log"))
			continue
		}
		subs, err := filepath.Glob(filepath.Join(a, "*", "console.log"))
		if err != nil {
			return nil, err
		}
		if len(subs) == 0 {
			return nil, fmt.Errorf("%s: no console.log in it or in its subfolders", a)
		}
		sort.Strings(subs)
		out = append(out, subs...)
	}
	return out, nil
}

// options of a single-session run.
type options struct {
	session string
	outDir  string // where report.txt and findings.json go
	noFiles bool
	chart   bool // write chart.html
	limits  report.Options
	addons  []string // folders with mod packages (-addons)
}

// parseOptions reads the options of a single-session run and the session.
func parseOptions(args []string) (options, error) {
	o := options{outDir: ".", limits: report.DefaultOptions}
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-o":
			if i+1 >= len(args) {
				return o, fmt.Errorf("-o needs a folder")
			}
			i++
			o.outDir = args[i]
		case a == "-n":
			o.noFiles = true
		case a == "-chart":
			o.chart = true
		case a == "-addons":
			if i+1 >= len(args) {
				return o, fmt.Errorf("-addons needs a folder")
			}
			i++
			o.addons = append(o.addons, args[i])
		case a == "-intervals" || a == "-hitches" || a == "-messages":
			if i+1 >= len(args) {
				return o, fmt.Errorf("%s needs a number", a)
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return o, fmt.Errorf("%s needs a number, not %q", a, args[i])
			}
			switch a {
			case "-intervals":
				o.limits.Intervals = n
			case "-hitches":
				o.limits.Hitches = n
			default:
				o.limits.Messages = n
			}
		case strings.HasPrefix(a, "-") && a != "-":
			return o, fmt.Errorf("unknown option %s", a)
		case o.session != "":
			return o, fmt.Errorf("one session only (use muninn compare for several)")
		default:
			o.session = a
		}
	}
	if o.session == "" {
		return o, fmt.Errorf("no session given")
	}
	return o, o.limits.Check()
}

// run prints the report of one console.log and writes report.txt and findings.json.
func run(path string, o options) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	in := report.Input{Name: path, R: f}
	if len(o.addons) > 0 {
		in.Mods = modpkg.Dirs(o.addons)
	}
	a, err := report.AnalyseWith(in, o.limits)
	if err != nil {
		return err
	}
	if err := a.Text(os.Stdout); err != nil {
		return err
	}
	if o.noFiles && !o.chart {
		return nil
	}
	if err := os.MkdirAll(o.outDir, 0o755); err != nil {
		return err
	}
	if o.chart {
		html := filepath.Join(o.outDir, "chart.html")
		if err := writeFile(html, func(w io.Writer) error { return chart.Write(w, a) }); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "muninn: wrote %s (open it in a browser)\n", html)
		if o.noFiles {
			return nil
		}
	}
	txt := filepath.Join(o.outDir, "report.txt")
	js := filepath.Join(o.outDir, "findings.json")
	if err := writeFile(txt, a.Text); err != nil {
		return err
	}
	if err := writeFile(js, a.JSON); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "muninn: wrote %s and %s\n", txt, js)
	return nil
}

// writeFile creates path and fills it with fn.
func writeFile(path string, fn func(io.Writer) error) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := fn(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// compareOptions are the options of muninn compare.
type compareOptions struct {
	sessions []string
	outDir   string
	noFiles  bool
}

func parseCompare(args []string) (compareOptions, error) {
	o := compareOptions{outDir: "."}
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-o":
			if i+1 >= len(args) {
				return o, fmt.Errorf("-o needs a folder")
			}
			i++
			o.outDir = args[i]
		case a == "-n":
			o.noFiles = true
		case strings.HasPrefix(a, "-") && a != "-":
			return o, fmt.Errorf("unknown option %s", a)
		default:
			o.sessions = append(o.sessions, a)
		}
	}
	return o, nil
}

// compare opens all logs (they are read one after the other), prints the comparison and writes report.txt and
// findings.json.
func compare(paths []string, o compareOptions) error {
	var ins []report.Input
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		ins = append(ins, report.Input{Name: p, R: f})
	}
	c, err := report.AnalyseCompare(ins)
	if err != nil {
		return err
	}
	if err := c.Text(os.Stdout); err != nil {
		return err
	}
	if o.noFiles {
		return nil
	}
	if err := os.MkdirAll(o.outDir, 0o755); err != nil {
		return err
	}
	txt := filepath.Join(o.outDir, "report.txt")
	js := filepath.Join(o.outDir, "findings.json")
	if err := writeFile(txt, c.Text); err != nil {
		return err
	}
	if err := writeFile(js, c.JSON); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "muninn: wrote %s and %s\n", txt, js)
	return nil
}
