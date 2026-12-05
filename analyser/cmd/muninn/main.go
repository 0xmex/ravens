// Command muninn (part of Ravens) analyses the logs of an Arma Reforger server session.
//
// Usage:
//
//	muninn <session log folder | console.log>
//	muninn compare <session> <session> [<session> ...]
//	muninn version
//
// compare takes two or more sessions (log folders or console.log files) in the given order, the first one is the
// baseline. A folder without a console.log (such as <profile>/logs) stands for all session folders in it, sorted by
// name, which for logs_<date>_<time> folders is the order in time.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/0xmex/ravens/analyser/internal/report"
)

const usage = `usage: muninn <session log folder | console.log>
       muninn compare <session> <session> [<session> ...]
       muninn version`

func main() {
	args := os.Args[1:]
	var err error
	switch {
	case len(args) == 1 && (args[0] == "version" || args[0] == "-version" || args[0] == "--version"):
		fmt.Println("muninn (Ravens)", report.Version)
		return
	case len(args) >= 1 && args[0] == "compare":
		var paths []string
		paths, err = expand(args[1:])
		if err == nil && len(paths) < 2 {
			err = fmt.Errorf("compare needs at least two sessions, found %d", len(paths))
		}
		if err == nil {
			err = compare(paths)
		}
	case len(args) == 1:
		err = run(consoleLog(args[0]))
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

// run prints the report of one console.log.
func run(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return report.Run(report.Input{Name: path, R: f}, os.Stdout)
}

// compare opens all logs (they are read one after the other) and prints the comparison.
func compare(paths []string) error {
	var ins []report.Input
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		ins = append(ins, report.Input{Name: p, R: f})
	}
	return report.Compare(ins, os.Stdout)
}
