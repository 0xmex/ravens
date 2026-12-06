package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/0xmex/ravens/analyser/internal/initcost"
)

const initcostUsage = `usage: muninn initcost -config <server config.json> [options]
       muninn initcost -mods <GUID>,<GUID>,... [options]
Starts the local dedicated server once per mod and measures what each mod costs at start-up.
`

// runInitcost parses the initcost arguments and measures.
func runInitcost(args []string, w io.Writer) error {
	fs := flag.NewFlagSet("initcost", flag.ContinueOnError)
	fs.SetOutput(w)
	var o initcost.Options
	var mods, readDir string
	fs.StringVar(&o.Config, "config", "", "the server config (JSON) with the modset in game.mods and the scenario in game.scenarioId")
	fs.StringVar(&mods, "mods", "", "comma-separated mod GUIDs, instead of -config")
	fs.StringVar(&o.Scenario, "scenario", "", "scenario resource, overrides the config (default without config: Conflict Arland)")
	fs.StringVar(&o.ServerDir, "server", defaultServerDir(), "the dedicated server's folder")
	fs.StringVar(&o.Cache, "cache", "", "the server's download folder (-addonDownloadDir), mods already there are reused (default <out>/download)")
	fs.StringVar(&o.Out, "o", "", "folder for the starts and initcost.txt (default initcost_<date>_<time>)")
	fs.IntVar(&o.Runs, "runs", 2, "starts of the full modset; their spread shows the noise of the times")
	fs.IntVar(&o.Port, "port", 2301, "UDP port of the test starts (not the live server's)")
	fs.DurationVar(&o.Timeout, "timeout", 10*time.Minute, "longest wait for one start (the first one may download mods)")
	fs.BoolVar(&o.Limits, "limits", false, "also measure how much room the modset leaves under the two script limits all scripts share, and each mod's share (about 1 minute per start of the measurement)")
	fs.BoolVar(&o.KeepMods, "keep-mods", false, "keep the mods the server downloaded during the measurement (they are removed at the end; mods already in -cache always stay)")
	fs.StringVar(&readDir, "read", "", "evaluate the starts of an earlier measurement in this folder, start nothing")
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
		if g = strings.ToUpper(strings.TrimSpace(g)); g != "" {
			o.Mods = append(o.Mods, g)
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
	if !o.Read {
		exe := "ArmaReforgerServer"
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		if _, err := os.Stat(filepath.Join(o.ServerDir, exe)); err != nil {
			return fmt.Errorf("no dedicated server in %s (install \"Arma Reforger Server\" from Steam's tools, or give -server)", o.ServerDir)
		}
	}
	return initcost.Measure(o, w)
}

func defaultServerDir() string {
	if runtime.GOOS == "windows" {
		return `C:\Program Files (x86)\Steam\steamapps\common\Arma Reforger Server`
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local/share/Steam/steamapps/common/Arma Reforger Server")
}
