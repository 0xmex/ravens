package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/community"
	"github.com/ravens-arma/ravens/muninn/internal/initcost"
	"github.com/ravens-arma/ravens/muninn/internal/workshop"
)

const initcostUsage = `usage: muninn initcost -config <server config.json> [options]
       muninn initcost -mods <GUID>,<GUID>,... [options]
       muninn initcost -local <Workbench project folder> [options]
Starts the local dedicated server once per mod and measures what each mod costs at start-up.
`

// runInitcost parses the initcost arguments and measures.
func runInitcost(args []string, w io.Writer) error {
	fs := flag.NewFlagSet("initcost", flag.ContinueOnError)
	fs.SetOutput(w)
	var o initcost.Options
	var mods, readDir, local, only string
	var submit, noSubmit, skipKnown, skipConfirmed bool
	fs.StringVar(&o.Config, "config", "", "the server config (JSON) with the modset in game.mods and the scenario in game.scenarioId")
	fs.StringVar(&mods, "mods", "", "comma-separated mod GUIDs, instead of -config; GUID@version measures that version instead of the newest")
	fs.StringVar(&o.Scenario, "scenario", "", "scenario resource, overrides the config (default without config: Conflict Arland)")
	fs.StringVar(&o.ServerDir, "server", defaultServerDir(), "the dedicated server's folder")
	fs.StringVar(&o.Cache, "cache", "", "the server's download folder (-addonDownloadDir), mods already there are reused (default <out>/download)")
	fs.StringVar(&o.Out, "o", "", "folder for the starts and initcost.txt (default initcost_<date>_<time>)")
	fs.IntVar(&o.Runs, "runs", 2, "starts of the full modset; their spread shows the noise of the times")
	fs.IntVar(&o.Port, "port", 2301, "UDP port of the test starts (not the live server's)")
	fs.DurationVar(&o.Timeout, "timeout", 10*time.Minute, "longest wait for one start (the first one may download mods)")
	fs.BoolVar(&o.Limits, "limits", false, "also measure how much room the modset leaves under the two script limits all scripts share, and each mod's share (about 1 minute per start of the measurement)")
	fs.BoolVar(&o.Alone, "alone", false, "measure each mod with only the mods it needs against a start without mods, instead of leaving it out of the full modset (the value for community data; -runs is not used)")
	fs.BoolVar(&o.Whole, "whole", false, "measure only the full modset and the start without mods, not each mod's share: with -limits the room the modset leaves (for the script budget on Muninn's page; -runs 1 saves a start)")
	fs.BoolVar(&o.NoLists, "no-lists", false, "measure a mod list (a mod without scripts that only pulls in other mods) as one mod instead of measuring its mods one by one")
	fs.BoolVar(&o.KeepMods, "keep-mods", false, "keep the mods the server downloaded during the measurement (they are removed at the end; mods already in -cache always stay)")
	fs.BoolVar(&submit, "submit", false, "with -alone -limits: submit the measurement to the community data without asking (opens the form in the browser)")
	fs.BoolVar(&skipKnown, "skip-known", false, "with -alone: do not measure mods the community data already holds for this game version, mod version and versions of the mods they need (downloads its public index)")
	fs.BoolVar(&skipConfirmed, "skip-confirmed", false, "with -alone: like -skip-known, but measure the mods with only one measurement so far, to confirm them")
	fs.BoolVar(&noSubmit, "no-submit", false, "with -alone: do not ask whether to submit the measurement")
	fs.StringVar(&only, "only", "", "with -alone: submit only these mods of the measurement (comma-separated GUIDs), e.g. not your own unpublished ones")
	fs.StringVar(&local, "local", "", "estimate the cost of a mod in the making from its unpacked Workbench project (the folder with addon.gproj), with the Workshop mods it needs, against no mods; prints the result only, nothing is saved or submitted")
	fs.StringVar(&readDir, "read", "", "evaluate the starts of an earlier measurement in this folder, start nothing")
	fs.BoolVar(&o.Complete, "complete", false, "with -read: start the runs the folder does not hold yet (new kinds of runs of a newer Muninn, or the runs an interrupted measurement did not reach)")
	fs.Usage = func() {
		io.WriteString(w, initcostUsage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		fs.Usage()
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	for _, g := range strings.Split(mods, ",") {
		g, v, pinned := strings.Cut(strings.TrimSpace(g), "@")
		if g = strings.ToUpper(strings.TrimSpace(g)); g == "" {
			continue
		}
		o.Mods = append(o.Mods, g)
		if v = strings.TrimSpace(v); pinned && v != "" {
			if o.Versions == nil {
				o.Versions = map[string]string{}
			}
			o.Versions[g] = v
		}
	}
	if local != "" {
		if o.Config != "" || len(o.Mods) > 0 || readDir != "" || o.Alone || o.Whole {
			return errors.New("-local takes no -config, -mods, -read, -alone or -whole")
		}
		exe := "ArmaReforgerServer"
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		if _, err := os.Stat(filepath.Join(o.ServerDir, exe)); err != nil {
			return fmt.Errorf("no dedicated server in %s (install \"Arma Reforger Server\" from Steam's tools, or give -server)", o.ServerDir)
		}
		return initcost.MeasureLocal(o, local, w)
	}
	if o.Whole && o.Alone {
		return errors.New("-whole and -alone exclude each other")
	}
	if o.Config == "" && len(o.Mods) == 0 && readDir != "" {
		// -read alone: the folder tells the mods and the kind of measurement
		if err := readOptions(readDir, &o); err != nil {
			return err
		}
	}
	if o.Config == "" && len(o.Mods) == 0 {
		fs.Usage()
		return errors.New("give -config or -mods")
	}
	if readDir != "" {
		o.Out, o.Read = readDir, true
	}
	if o.Out == "" {
		o.Out = "initcost_" + time.Now().Format("2006-01-02_15-04-05")
	}
	if o.Complete && !o.Read {
		return errors.New("-complete needs -read <folder>")
	}
	if !o.Read || o.Complete {
		exe := "ArmaReforgerServer"
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		if _, err := os.Stat(filepath.Join(o.ServerDir, exe)); err != nil {
			return fmt.Errorf("no dedicated server in %s (install \"Arma Reforger Server\" from Steam's tools, or give -server)", o.ServerDir)
		}
	}
	if skipKnown && skipConfirmed {
		return errors.New("give -skip-known or -skip-confirmed, not both")
	}
	if (skipKnown || skipConfirmed) && o.Alone && (!o.Read || o.Complete) {
		if idx, err := fetchIndex(); err != nil {
			fmt.Fprintf(w, "community data not available (%v): measuring every mod\n", err)
		} else {
			what := "known mods are skipped"
			if skipConfirmed {
				what = "confirmed mods are skipped, the others measured to confirm them"
			}
			fmt.Fprintf(w, "community data: %d measurements, %s\n", len(idx), what)
			o.Known = community.Known(idx, skipConfirmed)
		}
	}
	ws := workshop.New()
	o.ModDeps = func(guid string) ([]string, error) {
		m, err := ws.Mod(guid)
		if err != nil {
			return nil, err
		}
		var out []string
		for _, d := range m.Deps {
			out = append(out, d.GUID)
		}
		return out, nil
	}
	o.ModGone = func(guid string) (bool, error) {
		_, err := ws.Mod(guid)
		if errors.Is(err, workshop.ErrNotFound) {
			return true, nil
		}
		return false, err
	}
	if err := initcost.Measure(o, w); err != nil {
		return err
	}
	if o.Alone && !noSubmit {
		return offerSubmit(filepath.Join(o.Out, "initcost.json"), submit, onlyMods(only), os.Stdin, w)
	}
	return nil
}

// onlyMods: the GUIDs of -only, upper case; nil when not given.
func onlyMods(list string) map[string]bool {
	var m map[string]bool
	for _, g := range strings.Split(list, ",") {
		if g = strings.ToUpper(strings.TrimSpace(g)); g != "" {
			if m == nil {
				m = map[string]bool{}
			}
			m[g] = true
		}
	}
	return m
}

// readOptions takes what -read needs from the folder of an earlier measurement when -mods and -config are not
// given: the mods and the kind of measurement. alone-<GUID> folders make an -alone measurement of those mods;
// otherwise the mods are those of full-1's server config, without-<GUID> folders mean the default kind and their
// absence -whole. A limits.json in any start means -limits.
func readOptions(dir string, o *initcost.Options) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var alone []string
	without, full := false, false
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		switch {
		case strings.HasPrefix(name, "alone-"):
			alone = append(alone, strings.ToUpper(strings.TrimPrefix(name, "alone-")))
		case strings.HasPrefix(name, "without-"):
			without = true
		case name == "full-1":
			full = true
		}
		if _, err := os.Stat(filepath.Join(dir, name, "limits.json")); err == nil {
			o.Limits = true
		}
	}
	switch {
	case len(alone) > 0:
		o.Alone, o.Mods = true, alone
	case full:
		raw, err := os.ReadFile(filepath.Join(dir, "full-1", "server.json"))
		if err != nil {
			return err
		}
		var cfg struct {
			Game struct {
				Scenario string `json:"scenarioId"`
				Mods     []struct {
					ID string `json:"modId"`
				} `json:"mods"`
			} `json:"game"`
		}
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return fmt.Errorf("%s: %w", filepath.Join(dir, "full-1", "server.json"), err)
		}
		for _, m := range cfg.Game.Mods {
			o.Mods = append(o.Mods, strings.ToUpper(m.ID))
		}
		if o.Scenario == "" {
			o.Scenario = cfg.Game.Scenario
		}
		o.Whole = !without
	default:
		return fmt.Errorf("%s holds no measurement (no alone-<GUID> or full-1 folder): give -mods or -config", dir)
	}
	return nil
}

// offerSubmit asks whether to submit the measurement to the community data (or does with yes), and opens the
// filled issue form in the browser. Nothing is sent by Muninn itself: the admin submits the form.
func offerSubmit(path string, yes bool, only map[string]bool, in *os.File, w io.Writer) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var r initcost.Report
	if err := json.Unmarshal(raw, &r); err != nil {
		return err
	}
	if only != nil {
		var keep []initcost.Mod
		for _, m := range r.Mods {
			if only[strings.ToUpper(m.GUID)] {
				keep = append(keep, m)
			}
		}
		if len(keep) == 0 {
			return errors.New("-only names none of the measured mods")
		}
		fmt.Fprintf(w, "\nSubmitting %d of the %d measured mods (-only).\n", len(keep), len(r.Mods))
		r.Mods = keep
		if raw, err = json.MarshalIndent(&r, "", " "); err != nil {
			return err
		}
	}
	if bad := community.Check(&r); len(bad) > 0 {
		fmt.Fprintf(w, "\nNot for the community data: %s\n", strings.Join(bad, "; "))
		return nil
	}
	if !yes {
		if fi, err := in.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
			fmt.Fprintf(w, "\nTo share this measurement with the community data (github.com/%s), run again with -read %s -submit\n",
				community.Repo, filepath.Dir(path))
			return nil
		}
		fmt.Fprintf(w, "\nSubmit this measurement to the community data (github.com/%s)?\n", community.Repo)
		fmt.Fprintf(w, "It holds only mod GUIDs, names, versions, the game version and the numbers above; you submit it\n")
		fmt.Fprintf(w, "yourself in the browser, under your GitHub account. [y/N] ")
		var answer string
		if _, err := fmt.Fscanln(in, &answer); err != nil && answer == "" {
			fmt.Fprintln(w)
		}
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" && a != "j" && a != "ja" {
			return nil
		}
	}
	link, whole := community.SubmitURL(&r, raw)
	urlFile := filepath.Join(filepath.Dir(path), "submit-link.txt")
	os.WriteFile(urlFile, []byte(link+"\n"), 0o644)
	if !whole {
		paste := filepath.Join(filepath.Dir(path), "submit-paste.txt")
		if err := os.WriteFile(paste, []byte(community.Body(raw)+"\n"), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(w, "The measurement is too large for a link: paste the content of %s into the form's Measurement field.\n", paste)
	}
	if err := openBrowser(link); err != nil {
		fmt.Fprintf(w, "Could not open the browser (%v): open the link in %s\n", err, urlFile)
		return nil
	}
	fmt.Fprintf(w, "The form is open in your browser: check it and press Submit new issue (the link is also in %s).\n", urlFile)
	return nil
}

func openBrowser(link string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", link).Start()
	case "darwin":
		return exec.Command("open", link).Start()
	}
	return exec.Command("xdg-open", link).Start()
}

func defaultServerDir() string {
	if runtime.GOOS == "windows" {
		return `C:\Program Files (x86)\Steam\steamapps\common\Arma Reforger Server`
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local/share/Steam/steamapps/common/Arma Reforger Server")
}

// fetchIndex downloads the community data's public index (no data is sent).
func fetchIndex() ([]community.IndexEntry, error) {
	c := &http.Client{Timeout: 30 * time.Second}
	resp, err := c.Get(community.IndexURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", community.IndexURL, resp.Status)
	}
	return community.ReadIndex(resp.Body)
}
