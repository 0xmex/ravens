package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
	"strings"
	"testing"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/cliparams"
	"github.com/ravens-arma/ravens/muninn/internal/logfile"
	"github.com/ravens-arma/ravens/muninn/internal/logstats"
)

// withStats is a summary with stats lines every 10 s, so that only the command line decides the -logStats hints.
var withStats = logstats.Summary{Count: 10, Interval: 10 * time.Second}

func filter(hs []Finding, sub string) []string {
	var out []string
	for _, h := range hs {
		if strings.Contains(h.Text, sub) {
			out = append(out, h.Text)
		}
	}
	return out
}

// texts returns the texts of the findings.
func texts(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Text)
	}
	return out
}

func TestHintsLogStats(t *testing.T) {
	tests := []struct {
		name string
		cli  string
		want string // substring of a hint, empty for no -logStats hint
	}{
		{"missing", "-server x -logTime datetime", "-logStats is missing"},
		{"off", "-server x -logStats 0 -logTime datetime", "-logStats 0 switches the stats lines off"},
		{"negative", "-server x -logStats -1 -logTime datetime", "-logStats -1 switches the stats lines off"},
		{"bare means every second", "-server x -logStats -logTime datetime", ""},
		{"text", "-server x -logStats fast -logTime datetime", `-logStats "fast" is not a number`},
		{"coarse", "-server x -logStats 60000 -logTime datetime", "-logStats 60000 gives a coarse timeline"},
		{"recommended", "-server x -logStats 10000 -logTime datetime", ""},
		{"finer", "-server x -logStats 1000 -logTime datetime", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &session{header: logfile.Header{Found: true}, format: logfile.FormatDateTime,
				params: cliparams.Parse(tc.cli), hasCLI: true}
			got := filter(hints(s, withStats), "-logStats")
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no -logStats hint, got %q", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], tc.want) {
				t.Fatalf("want one hint containing %q, got %q", tc.want, got)
			}
		})
	}
}

func TestHintsFromLogContent(t *testing.T) {
	base := func(cli string, f logfile.TimeFormat) *session {
		return &session{header: logfile.Header{Found: true}, format: f, params: cliparams.Parse(cli), hasCLI: cli != ""}
	}
	t.Run("set but no lines", func(t *testing.T) {
		hs := hints(base("-logStats 10000 -logTime datetime", logfile.FormatDateTime), logstats.Summary{})
		if len(filter(hs, "has no stats line")) != 1 {
			t.Fatalf("got %q", hs)
		}
	})
	t.Run("bare but no lines", func(t *testing.T) {
		hs := hints(base("-logStats -logTime datetime", logfile.FormatDateTime), logstats.Summary{})
		if len(filter(hs, "-logStats 1000 is set, but")) != 1 {
			t.Fatalf("got %q", hs)
		}
	})
	t.Run("coarse in the log only", func(t *testing.T) {
		// the command line says 10 s, but the lines come every 10 minutes (e.g. a host panel)
		hs := hints(base("-logStats 10000 -logTime datetime", logfile.FormatDateTime),
			logstats.Summary{Count: 6, Interval: 10 * time.Minute})
		if len(filter(hs, "stats lines come every 10m0s")) != 1 {
			t.Fatalf("got %q", hs)
		}
	})
	t.Run("coarse not twice", func(t *testing.T) {
		hs := hints(base("-logStats 600000 -logTime datetime", logfile.FormatDateTime),
			logstats.Summary{Count: 6, Interval: 10 * time.Minute})
		if n := len(filter(hs, "coarse")); n != 1 {
			t.Fatalf("want one coarse hint, got %q", hs)
		}
	})
	t.Run("date from the lines", func(t *testing.T) {
		// -logTime datetime on the command line, but the lines have no date
		hs := hints(base("-logStats 10000 -logTime datetime", logfile.FormatTime), withStats)
		if len(filter(hs, "carry no date")) != 1 {
			t.Fatalf("got %q", hs)
		}
		hs = hints(base("-logStats 10000", logfile.FormatDateTime), withStats)
		if len(filter(hs, "date")) != 0 {
			t.Fatalf("dated lines without the parameter: %q", hs)
		}
	})
	t.Run("no timestamps", func(t *testing.T) {
		hs := hints(base("-logStats 10000 -logTime none", logfile.FormatNone), withStats)
		if len(filter(hs, "no timestamps")) != 1 {
			t.Fatalf("got %q", hs)
		}
	})
	t.Run("no CLI line still checks the lines", func(t *testing.T) {
		hs := hints(base("", logfile.FormatTime), logstats.Summary{Count: 6, Interval: 10 * time.Minute})
		if len(filter(hs, "CLI Params")) != 1 || len(filter(hs, "carry no date")) != 1 || len(filter(hs, "every 10m0s")) != 1 {
			t.Fatalf("got %q", hs)
		}
	})
	t.Run("logLevel warning seen in the log", func(t *testing.T) {
		s := base("", logfile.FormatDateTime)
		s.lines = 65
		hs := hints(s, logstats.Summary{})
		if len(filter(hs, "probably ran with -logLevel warning")) != 1 || len(filter(hs, "CLI Params")) != 0 {
			t.Fatalf("got %q", hs)
		}
	})
	t.Run("logLevel", func(t *testing.T) {
		for _, lvl := range []string{"warning", "Error", "fatal"} {
			hs := hints(base("-logStats 10000 -logTime datetime -logLevel "+lvl, logfile.FormatDateTime), withStats)
			if len(filter(hs, "-logLevel "+lvl)) != 1 {
				t.Fatalf("%s: got %q", lvl, hs)
			}
		}
		hs := hints(base("-logStats 10000 -logTime datetime -logLevel normal", logfile.FormatDateTime), withStats)
		if len(filter(hs, "-logLevel")) != 0 {
			t.Fatalf("normal: got %q", hs)
		}
	})
}

// logText builds a hand-made console.log with the given addons and max frame times.
func logText(mods []string, maxes []float64) string {
	var b strings.Builder
	b.WriteString("Log /p/console.log started at 2026-12-05 20:00:00 (2026-12-05 19:00:00 UTC)\n")
	b.WriteString("2026-12-05 20:00:00.000 ENGINE       : CLI Params: -server x -logStats 10000 -logTime datetime -maxFPS 60\n")
	for _, m := range mods {
		fmt.Fprintf(&b, "2026-12-05 20:00:00.100 ENGINE       : gproj: '/a/%s/addon.gproj' guid: '%s' (packed)\n", m, m[strings.LastIndexByte(m, '_')+1:])
	}
	for i, mx := range maxes {
		fmt.Fprintf(&b, "2026-12-05 20:%02d:%02d.000 DEFAULT      : FPS: 59.0, frame time (avg: 16.9 ms, min: 2.0 ms, max: %.1f ms, mean: 16.9 ms, median: 16.8 ms), Mem: 1000 kB, Player: 10, AI: 50, AIChar: 40, Veh: 2 (0), Proj (S: 0, M: 0, G: 0 | 0), Streaming(Dynam: 900, Static: 7000, Disabled: 20 | New: 0, Del: 0, Bump: 0)\n",
			(i+1)*10/60, (i+1)*10%60, mx)
	}
	return b.String()
}

func TestCompare(t *testing.T) {
	ins := []Input{
		{Name: "a/console.log", R: strings.NewReader(logText([]string{"Keep_AAAA", "Heavy_BBBB"}, []float64{40, 40, 40, 300}))},
		{Name: "b/console.log", R: strings.NewReader(logText([]string{"Keep_AAAA"}, []float64{20, 20, 20, 20}))},
	}
	var out bytes.Buffer
	if err := Compare(ins, &out); err != nil {
		t.Fatal(err)
	}
	txt := out.String()
	for _, want := range []string{"compare 2 sessions", "- Heavy (BBBB)", "max p95", "(-", "fewer than 30 samples"} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q in:\n%s", want, txt)
		}
	}
}

func TestDiffers(t *testing.T) {
	if differs(20, 22) || !differs(20, 10) || differs(0, 0) {
		t.Error("differs")
	}
}

func TestRunHuginnSection(t *testing.T) {
	txt := "Log /p/console.log started at 2026-12-05 20:00:00 (2026-12-05 19:00:00 UTC)\n" +
		"2026-12-05 20:00:00.000 SCRIPT       : HGN 1 start version=0.1.0\n" +
		"2026-12-05 20:01:00.000 SCRIPT       : HGN 1 min s=60 frames=3600 worst=20.5 n50=0 n100=0 mem=1 self=0\n" +
		"2026-12-05 20:01:25.000 SCRIPT    (E): Failed to open 3\n" +
		"2026-12-05 20:01:25.050 SCRIPT    (E): Failed to open 4\n" +
		"2026-12-05 20:01:30.200 SCRIPT       : HGN 1 hitch delay=5100 ms=212 n=1 base=16.7 players=3 ai=-1 worst=18,90,17,212,17,18,17,18 frames=60,59,60,52,60,60,60,60\n" +
		"2026-12-05 20:02:00.000 SCRIPT       : HGN 1 min s=60 frames=3540 worst=212.4 n50=4 n100=1 hitches=1 self=1\n"
	var out bytes.Buffer
	if err := Run(Input{Name: "console.log", R: strings.NewReader(txt)}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"version      0.1.0", "2 minutes, 7140 frames, 59.5 FPS", "212.4 ms (minute ending 20:02:00)",
		"4 of 50 ms or more, 1 of 100 ms", "no stop line",
		"hitches      1 events", "20:01:25.100     212 ms  1 frames  normal  16.7 ms  players 3  AI soldiers ?  worst in the 3s before 90 ms",
		"logged from 2s before to Huginn's line: 2 messages", "  -0.1 s  SCRIPT (E): Failed to open 3 (2x)  (line 4)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

// censusLog is a session with Huginn's modset (no gproj lines), two census passes 30 minutes apart and a hitch.
func censusLog() string {
	return "Log /p/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n" +
		"2026-12-06 20:00:00.000 SCRIPT       : HGN 1 start version=0.4.0\n" +
		"2026-12-06 20:00:00.000 SCRIPT       : HGN 1 addon guid=58D0FB3206B6F859 id=ArmaReforger vanilla=1\n" +
		"2026-12-06 20:00:00.000 SCRIPT       : HGN 1 addon guid=AAAA000000000001 id=ModA vanilla=0\n" +
		"2026-12-06 20:00:00.000 SCRIPT       : HGN 1 addon guid=BBBB000000000002 id=ModB vanilla=0\n" +
		"2026-12-06 20:01:00.000 SCRIPT       : HGN 1 ents why=timer total=3000 vanilla=700 noprefab=2000 unknown=0 mods=ModA:300 more=0 moresum=0 s=17 maxms=1\n" +
		"2026-12-06 20:31:00.000 SCRIPT       : HGN 1 ents why=timer total=4100 vanilla=1200 noprefab=2000 unknown=3 mods=ModA:800,ModB:97 more=0 moresum=0 s=18 maxms=2\n" +
		"2026-12-06 20:31:40.000 SCRIPT       : HGN 1 hitch delay=5000 ms=300 n=1 base=16.7 players=2 ai=10 worst=18,300,18,18,18,18 frames=60,40,60,60,60,60\n" +
		"2026-12-06 20:32:00.000 SCRIPT       : HGN 1 stop s=1920 frames=115000 worst=300\n"
}

func TestRunCensus(t *testing.T) {
	var out bytes.Buffer
	if err := Run(Input{Name: "console.log", R: strings.NewReader(censusLog())}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"3 loaded (from Huginn, the gproj lines are missing)",
		"2 census passes", "worst census frame 2 ms", "2000 placed without prefab",
		"(20:01 and 20:31)",
		"with prefab, all addons     1000     2100      +2200",
		"vanilla                      700     1200      +1000",
		"ModA (AAAA000000000001)      300      800      +1000",
		"ModB (BBBB000000000002)        0       97       +194",
		"prefab of unknown addon                 3",
		"worst in the 1s before 18 ms  entities 2100 (mods 897)",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

func TestCompareCensus(t *testing.T) {
	ins := []Input{
		{Name: "a/console.log", R: strings.NewReader(censusLog())},
		{Name: "b/console.log", R: strings.NewReader(logText([]string{"Keep_AAAA"}, []float64{20, 20}))},
	}
	var out bytes.Buffer
	if err := Compare(ins, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ENTITIES PER ADDON", "#1   2100: vanilla 1200, ModA 800, ModB 97", "#2   no census lines"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

func TestLoadedAddonsOnly(t *testing.T) {
	txt := "Log /p/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n" +
		"2026-12-06 20:00:00.000 ENGINE       : Available addons:\n" +
		"2026-12-06 20:00:00.000  ENGINE       : gproj: '/a/Used_AAAA/addon.gproj' guid: 'AAAA' (packed)\n" +
		"2026-12-06 20:00:00.000  ENGINE       : gproj: '/a/Leftover_BBBB/addon.gproj' guid: 'BBBB' (packed)\n" +
		"2026-12-06 20:00:00.100 ENGINE       : GameProject load\n" +
		"2026-12-06 20:00:00.100  ENGINE       : Loaded addons:\n" +
		"2026-12-06 20:00:00.100   ENGINE       : gproj: '/a/Used_AAAA/addon.gproj' guid: 'AAAA'\n"
	s, err := read(Input{Name: "console.log", R: strings.NewReader(txt)})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.addons) != 1 || s.addons["AAAA"].Name != "Used" {
		t.Errorf("addons %+v", s.addons)
	}
	s, _ = read(Input{Name: "console.log", R: strings.NewReader(strings.Split(txt, "2026-12-06 20:00:00.100")[0])})
	if len(s.addons) != 2 {
		t.Errorf("without the loaded block, want the available ones: %+v", s.addons)
	}
}

func TestRunEvents(t *testing.T) {
	txt := "Log /p/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n" +
		"2026-12-06 20:00:00.000 SCRIPT       : HGN 1 start version=0.5.0\n" +
		"2026-12-06 20:01:00.000 SCRIPT       : HGN 1 min s=60 frames=3600 worst=20 n50=0 n100=0 hitches=0 self=0 ev=spawn:12,join:1\n" +
		"2026-12-06 20:01:30.000 SCRIPT       : HGN 1 hitch delay=5000 ms=300 n=1 base=16.7 players=1 ai=6 worst=18,300,18,18,18,18 frames=60,40,60,60,60,60 evh=spawn:6,edit:1 ev10=join:1 evmods=DCOAI:1,SilencePVEMod:6\n" +
		"2026-12-06 20:01:50.000 SCRIPT       : HGN 1 hitch delay=5000 ms=200 n=1 base=16.7 players=1 ai=6 worst=18,200,18,18,18,18 frames=60,40,60,60,60,60 evh=edit:2 ev10=- evmods=DCOAI:2\n" +
		"2026-12-06 20:02:00.000 SCRIPT       : HGN 1 min s=60 frames=3500 worst=300 n50=2 n100=2 hitches=2 self=1 ev=spawn:30,death:4\n"
	var out bytes.Buffer
	if err := Run(Input{Name: "console.log", R: strings.NewReader(txt)}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"during: 6 character spawns, 1 editable entity registered (prefabs from DCOAI 1, SilencePVEMod 6); 10 s before: 1 join",
		"during: 2 editable entities registered (prefabs from DCOAI 2); 10 s before: nothing",
		"DCOAI 2, SilencePVEMod 1",
		"! 2 of 2 hitches had spawns",
		"events       42 character spawns, 4 deaths, 1 join",
		"most character spawns in one minute: 30 (minute ending 20:02:00)",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

func TestFindingsJSON(t *testing.T) {
	txt := "Log /home/someone/profile/logs/logs_2026-12-06_20-00-00/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n" +
		"2026-12-06 20:00:00.000 ENGINE       : CLI Params: -server x -logStats 60000 -logTime datetime -profile /home/someone/profile -publicAddress 1.2.3.4 -rconPassword secret\n" +
		"2026-12-06 20:00:00.100  ENGINE       : Loaded addons:\n" +
		"2026-12-06 20:00:00.100   ENGINE       : gproj: '/a/ModA_AAAA000000000001/addon.gproj' guid: 'AAAA000000000001'\n"
	for i := 0; i < 12; i++ {
		txt += fmt.Sprintf("2026-12-06 20:%02d:00.000 DEFAULT      : FPS: 59.0, frame time (avg: 16.9 ms, min: 2.0 ms, max: %d.0 ms, mean: 16.9 ms, median: 16.8 ms), Mem: 1000 kB, Player: 3, AI: 50, AIChar: 40, Veh: 2 (0), Proj (S: 0, M: 0, G: 0 | 0), Streaming(Dynam: 900, Static: 7000, Disabled: 20 | New: 0, Del: 0, Bump: 0)\n", i+1, 20+i*30)
	}
	txt += censusLog()[strings.Index(censusLog(), "\n")+1:] // Huginn lines without the header
	a, err := Analyse(Input{Name: "/home/someone/profile/logs/logs_2026-12-06_20-00-00/console.log", R: strings.NewReader(txt)})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := a.JSON(&out); err != nil {
		t.Fatal(err)
	}
	raw := out.String()
	for _, secret := range []string{"someone", "1.2.3.4", "secret"} {
		if strings.Contains(raw, secret) {
			t.Errorf("findings.json contains %q:\n%s", secret, raw)
		}
	}
	var f Findings
	if err := json.Unmarshal(out.Bytes(), &f); err != nil {
		t.Fatal(err)
	}
	if f.Tool != "muninn" || f.Schema != SchemaVersion || f.Version != Version {
		t.Errorf("head %+v", f)
	}
	if f.Session.Log != "logs_2026-12-06_20-00-00/console.log" || f.Session.Start != "2026-12-06T20:00:00+01:00" || f.Session.Timestamps != "datetime" {
		t.Errorf("session %+v", f.Session)
	}
	if strings.Join(f.Parameters, " ") != "-server x -logStats 60000 -logTime datetime -profile …/profile -publicAddress *** -rconPassword ***" {
		t.Errorf("parameters %q", f.Parameters)
	}
	if len(f.Modset) != 1 || f.Modset[0].Name != "ModA" || f.Modset[0].GUID != "AAAA000000000001" {
		t.Errorf("modset %+v", f.Modset)
	}
	p := f.Performance
	if p == nil || p.Samples != 12 || len(p.WorstIntervals) != DefaultOptions.Intervals || p.WorstIntervals[0].FrameMaxMs != 350 || p.WorstIntervals[0].Line == 0 {
		t.Fatalf("performance %+v", p)
	}
	h := f.Huginn
	if h == nil || len(h.Hitches) != 1 || h.Hitches[0].Entities == nil || *h.Hitches[0].Entities != 2100 ||
		!strings.HasPrefix(h.Hitches[0].Evidence, "line ") || len(h.EntitiesPerAddon) != 3 || h.EntitiesPerAddon[1].Addon != "ModA" ||
		h.EntitiesPerAddon[1].PerHour == nil || *h.EntitiesPerAddon[1].PerHour != 1000 {
		t.Fatalf("huginn %+v", h)
	}
	ids := map[string]bool{}
	for _, x := range f.Findings {
		ids[x.ID] = true
	}
	for _, id := range []string{"logstats_coarse", "hitch_share", "entity_growth"} {
		if !ids[id] {
			t.Errorf("finding %s missing in %+v", id, f.Findings)
		}
	}
	if ids["no_huginn"] {
		t.Error("no_huginn with Huginn lines")
	}
}

func TestFindingsOptions(t *testing.T) {
	txt := logText([]string{"Keep_AAAA"}, []float64{40, 300, 50, 60, 70})
	a, err := AnalyseWith(Input{Name: "console.log", R: strings.NewReader(txt)}, Options{Intervals: 2, Hitches: 0})
	if err != nil {
		t.Fatal(err)
	}
	f := a.Findings()
	if len(f.Performance.WorstIntervals) != 2 || f.Performance.WorstIntervals[0].FrameMaxMs != 300 || f.Limits.Intervals != 2 {
		t.Errorf("intervals %+v limits %+v", f.Performance.WorstIntervals, f.Limits)
	}
	d, err := Analyse(Input{Name: "console.log", R: strings.NewReader(txt)})
	if err != nil {
		t.Fatal(err)
	}
	var text, want bytes.Buffer
	a.Text(&text)
	d.Text(&want)
	if text.String() != want.String() {
		t.Errorf("options changed the text report:\n%s\nwant:\n%s", text.String(), want.String())
	}
	for _, bad := range []Options{{Intervals: -1}, {Hitches: MaxList + 1}} {
		if _, err := AnalyseWith(Input{Name: "console.log", R: strings.NewReader(txt)}, bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

// fakeMods is a ModSource with fixed packages.
type fakeMods []modpkg.Package

func (f fakeMods) Packages(guids []string) []modpkg.Package {
	var out []modpkg.Package
	for _, p := range f {
		for _, g := range guids {
			if p.GUID == g {
				out = append(out, p)
			}
		}
	}
	return out
}

func messagesLog() string {
	txt := "Log /home/someone/profile/logs/logs_2026-12-06_20-00-00/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n" +
		"2026-12-06 20:00:00.000 ENGINE       : CLI Params: -server x -logStats 10000 -logTime datetime\n" +
		"2026-12-06 20:00:00.100  ENGINE       : Loaded addons:\n" +
		"2026-12-06 20:00:00.100   ENGINE       : gproj: '/a/DemoMod_AAAA000000000001/addon.gproj' guid: 'AAAA000000000001'\n" +
		"2026-12-06 20:00:00.100   ENGINE       : gproj: '/a/Gone_BBBB000000000002/addon.gproj' guid: 'BBBB000000000002'\n" +
		"2026-12-06 20:00:01.000 DEFAULT   (E): Unknown class 'SCR_Thing' at offset 12(0xc)\n" +
		"2026-12-06 20:00:02.000 PROFILING    : Game::LoadEntities took: 4200.0 ms\n" +
		"2026-12-06 20:00:03.000 NETWORK      : ### Creating player: PlayerId=1, Name=Jane Doe\n" +
		"2026-12-06 20:00:03.100 NETWORK      : ### Updating player: PlayerId=1, Name=Jane Doe, rplIdentity=0x0, IdentityId=0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0\n"
	for i := 0; i < 700; i++ {
		t := 4 + i
		txt += fmt.Sprintf("2026-12-06 20:%02d:%02d.000 SCRIPT    (E): Virtual Machine Exception\n\nReason: NULL pointer to instance. Variable 'stats'\n\nClass:      'DEMO_Panel'\nFunction: 'GetValue'\nStack trace:\nScripts/Game/Demo/DemoPanel.c:8 Function GetValue\n", t/60, t%60)
		txt += fmt.Sprintf("2026-12-06 20:%02d:%02d.500 SCRIPT       : INFO: player Jane Doe (playerID = 1 | UUID = 0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0) said 'hello' to 'Bob'\n", t/60, t%60)
	}
	return txt
}

func TestMessages(t *testing.T) {
	mods := fakeMods{{GUID: "AAAA000000000001", ID: "DemoMod", Name: "Demo Mod", Version: "1.2.3",
		Deps: []modpkg.Dep{{GUID: "58D0FB3206B6F859"}}, Files: []string{"scripts/Game/Demo/DemoPanel.c"}, Scripts: []string{"scripts/Game/Demo/DemoPanel.c"}}}
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(messagesLog()), Mods: mods})
	if err != nil {
		t.Fatal(err)
	}
	var text bytes.Buffer
	a.Text(&text)
	out := text.String()
	for _, want := range []string{
		"MODSET (from the mod packages)",
		"Demo Mod                         1.2.3      AAAA000000000001  1 scripts",
		"! no package found for 1 mods of the modset: BBBB000000000002",
		"MESSAGES (start-up: before the world was loaded)",
		"start-up     errors 1, warnings 0, exceptions 0",
		"DemoMod                      errors 0, warnings 0, exceptions 700",
		"loudest while running:",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("text report misses %q:\n%s", want, out)
		}
	}
	var js bytes.Buffer
	a.JSON(&js)
	raw := js.String()
	for _, secret := range []string{"Jane", "0f1e2d3c", "someone", "'hello'", "'Bob'"} {
		if strings.Contains(raw, secret) {
			t.Errorf("findings.json contains %q", secret)
		}
	}
	var f Findings
	if err := json.Unmarshal(js.Bytes(), &f); err != nil {
		t.Fatal(err)
	}
	m := f.Messages
	if m == nil || !m.ModsKnown || m.Running.Exceptions != 700 || len(m.Loudest) != 4 || m.Loudest[0].Mod != "DemoMod" ||
		m.Loudest[0].Level != "X" || m.Loudest[0].Via != "path" {
		t.Fatalf("messages %+v", m)
	}
	if !strings.Contains(m.Loudest[1].Text, "player <player> (playerID = N | UUID = <id>) said '…' to '…'") {
		t.Errorf("redacted text %q", m.Loudest[1].Text)
	}
	if !strings.Contains(m.Loudest[0].Text, "Variable 'stats'") && !strings.Contains(m.Loudest[0].Text, "Variable '…'") {
		t.Errorf("exception text %q", m.Loudest[0].Text)
	}
	ids := map[string]bool{}
	for _, x := range f.Findings {
		ids[x.ID] = true
	}
	for _, id := range []string{"script_exceptions", "log_flood", "startup_errors"} {
		if !ids[id] {
			t.Errorf("finding %s missing: %+v", id, f.Findings)
		}
	}
	if f.Modset[0].Version != "1.2.3" || f.Modset[1].Package != "not_in_folder" {
		t.Errorf("modset %+v", f.Modset)
	}
}

func TestHuginnSettings(t *testing.T) {
	txt := censusLog() + "2026-12-06 21:00:00.000 SCRIPT       : HGN 1 config file=broken hitches=1 census=1 censusMinutes=0 events=0 eventMods=1\n"
	var out bytes.Buffer
	if err := Run(Input{Name: "console.log", R: strings.NewReader(txt)}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"settings     huginn.json broken, switched off: events, entities counted only after hitches",
		"! huginn.json could not be read, Huginn ran with the defaults",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q:\n%s", want, out.String())
		}
	}
}

func TestStartupSection(t *testing.T) {
	txt := "2026-12-06 20:00:00.000 ENGINE       : CLI Params: -server x -logStats 10000 -logTime datetime\n" +
		"2026-12-06 20:00:01.000  SCRIPT       : Module: Game; loaded 6189x files; 13475x classes; used 35255K of static memory; defines: \"X\"\n" +
		"2026-12-06 20:00:01.500 PROFILING    : Compiling Game scripts took: 1360.5 ms\n" +
		"2026-12-06 20:03:00.000 PROFILING    : Game::LoadEntities took: 3363.9 ms\n" +
		"2026-12-06 20:03:00.100 NETWORK      : Starting RPL server, listening on address 0.0.0.0:2001, fastValidation=false\n"
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(txt)})
	if err != nil {
		t.Fatal(err)
	}
	var out, js bytes.Buffer
	if err := a.Text(&out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"ready after  180 s (20:00:00 to 20:03:00, line 5)",
		"Game: 6189 files, 13475 classes, 35255 K static memory, compiled in 1360 ms",
		"   1360.5 ms  Compiling Game scripts (line 3)",
		"     178 s  after line 3: Compiling Game scripts took: 1360.5 ms",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q:\n%s", want, out.String())
		}
	}
	if err := a.JSON(&js); err != nil {
		t.Fatal(err)
	}
	var f Findings
	if err := json.Unmarshal(js.Bytes(), &f); err != nil {
		t.Fatal(err)
	}
	if f.Startup == nil || f.Startup.ReadySeconds != 180.1 || len(f.Startup.Phases) != 2 || f.Startup.Phases[0].Name != "Game::LoadEntities" {
		t.Errorf("startup %+v", f.Startup)
	}
	found := false
	for _, x := range f.Findings {
		found = found || x.ID == "slow_startup"
	}
	if !found {
		t.Errorf("no slow_startup in %+v", f.Findings)
	}
}

func TestCompareStartup(t *testing.T) {
	log := func(files, kb int, ready string) string {
		return "2026-12-06 20:00:00.000 ENGINE       : CLI Params: -server x -logStats 10000 -logTime datetime\n" +
			fmt.Sprintf("2026-12-06 20:00:01.000  SCRIPT       : Module: Game; loaded %dx files; 100x classes; used %dK of static memory; defines: \"X\"\n", files, kb) +
			"2026-12-06 20:00:01.500 PROFILING    : Compiling Game scripts took: 1000.0 ms\n" +
			"2026-12-06 20:00:" + ready + " NETWORK      : Starting RPL server, listening on address 0.0.0.0:2001, fastValidation=false\n"
	}
	var out bytes.Buffer
	err := Compare([]Input{
		{Name: "a", R: strings.NewReader(log(6000, 30000, "06.000"))},
		{Name: "b", R: strings.NewReader(log(6405, 34000, "09.500"))},
	}, &out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"  #1         6.0        1000          6000        100     30000",
		"start-up +3.5 s, compile +0 ms, script files +405, classes +0, static memory +4000 K",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "different scenarios") {
		t.Error("same scenario reported as different")
	}
}

// otherModsLog is a session without -logStats: CryneX health lines every 5 min over 2 h with the entities rising
// and the FPS falling, one alert, Kova x ATAK over budget, BetterViewDistance without a network limit.
func otherModsLog() string {
	txt := "Log /p/logs/console.log started at 2026-12-05 19:00:00 (2026-12-05 18:00:00 UTC)\n" +
		"2026-12-05 19:00:00.000 ENGINE       : CLI Params: -server x -logTime datetime -maxFPS 360\n"
	for i := 0; i <= 24; i++ {
		at := time.Date(2026, 12, 5, 19, 0, 0, 0, time.UTC).Add(time.Duration(i) * 5 * time.Minute).Format("2006-01-02 15:04:05")
		ents := 19000 + i*800
		fps := 1000 / (5 + 0.3*float64(ents)/1000)
		txt += fmt.Sprintf("%s.000 SCRIPT       : [SERVER PERF] Heartbeat: ACTIVE | scans=%d | players=%d | trackedLoot=1 | lootDeleted=0\n", at, i, 20+i%8)
		txt += fmt.Sprintf("%s.000 SCRIPT       : [SERVER PERF] Health: lastFPS~%.3f | baselineFPS~200 | alerts=0 | dynamicEntities=%d\n", at, fps, ents)
	}
	txt += "2026-12-05 20:31:00.000 SCRIPT    (W): [SERVER PERF HEALTH] WARNING | Alert #1 | estimatedFPS~45.5 | baselineFPS~190 | frameMs=22\n" +
		"2026-12-05 20:31:00.000 SCRIPT    (W): [SERVER PERF HEALTH] baselineRatio=0.24 | players=28 | dynamicEntities=31000 | entityDelta=2500 | vehicles=40\n" +
		"2026-12-05 20:31:00.000 SCRIPT    (W): [SERVER PERF HEALTH] trackedLoot=3 | cause=ENTITY_LOAD_SPIKE | evidence=Dynamic entity count increased sharply\n" +
		"2026-12-05 20:40:00.000 SCRIPT    (W): [GAZ_ATAK][health] player-store write 27ms (budget 20ms) — disk-write hitch on the server frame\n" +
		"2026-12-05 20:45:00.000 SCRIPT    (W): [GAZ_ATAK][health] player-store write 35ms (budget 20ms) — disk-write hitch on the server frame\n" +
		"2026-12-05 20:50:00.000 SCRIPT    (W): [BVD] unlimited BVD character holds after possession (no BVD visibility/network limit declared). Configure it.\n"
	return txt
}

func TestOtherMods(t *testing.T) {
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(otherModsLog())})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := a.Text(&out); err != nil {
		t.Fatal(err)
	}
	txt := out.String()
	for _, want := range []string{
		"-logStats is missing: only ServerPerformanceByCryneX's FPS estimates",
		"the FPS estimates of ServerPerformanceByCryneX follow below",
		"SERVER PERFORMANCE (ServerPerformanceByCryneX)",
		"range        19:00 - 21:00 (2h0m0s), 25 values, one every 5m0s",
		"(cap 360)",
		"peak load    players 27",
		"entities     dynamic 19000 - 38200 (first 19000, last 38200)",
		"entity load  +0.30 ms frame time (1000 / FPS) per 1000 dynamic entities (r = 1.00",
		"timeline     (per 10 min",
		"    19:00  FPS  ",
		"alerts       1 (0 critical)",
		"20:31  warning   FPS  45.5 (baseline 190.0)  frame 22.0 ms  players 28  entities 31000 (+2500)  ENTITY_LOAD_SPIKE",
		"OTHER MODS' REPORTS",
		"over budget  Kova x ATAK: player-store write, 2 times, up to 35 ms (its budget 20 ms)",
		"! BetterViewDistance runs without a network limit for its character holds (once",
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("report misses %q:\n%s", want, txt)
		}
	}
	var j bytes.Buffer
	if err := a.JSON(&j); err != nil {
		t.Fatal(err)
	}
	var f Findings
	if err := json.Unmarshal(j.Bytes(), &f); err != nil {
		t.Fatal(err)
	}
	o := f.OtherMods
	if o == nil || o.CryneX == nil || o.CryneX.Values != 25 || o.CryneX.EntityLoad == nil || o.CryneX.EntityLoad.MsPer1000 != 0.3 ||
		len(o.CryneX.Timeline) != 13 || o.CryneX.Alerts != 1 || len(o.OverBudget) != 1 || o.BVDNoLimit != 1 {
		t.Errorf("other_mods: %s", j.String())
	}
	ids := map[string]bool{}
	for _, x := range f.Findings {
		ids[x.ID] = true
	}
	for _, id := range []string{"logstats_missing", "fps_from_other_mod", "entity_load", "other_mod_alerts", "mod_over_budget", "bvd_no_network_limit"} {
		if !ids[id] {
			t.Errorf("finding %s missing: %v", id, ids)
		}
	}
}

func TestCompareCryneX(t *testing.T) {
	ins := []Input{
		{Name: "a/console.log", R: strings.NewReader(otherModsLog())},
		{Name: "b/console.log", R: strings.NewReader(strings.ReplaceAll(otherModsLog(), "lastFPS~", "lastFPS~1"))}, // 1xx FPS
		{Name: "c/console.log", R: strings.NewReader(logText([]string{"Keep_AAAA"}, []float64{20, 20, 20, 20}))},
	}
	var out bytes.Buffer
	if err := Compare(ins, &out); err != nil {
		t.Fatal(err)
	}
	txt := out.String()
	for _, want := range []string{
		"FPS ESTIMATES (ServerPerformanceByCryneX",
		"  #1        25     73.6",
		"  #3   no ServerPerformanceByCryneX values",
		"  #2  FPS (ServerPerformanceByCryneX) median 73.6 -> 173.6 (+136%), p10 ",
		", at load ",
		"entities max 38200 -> 38200",
		"  #3  no stats lines on one side, frame times not comparable",
		"fewer than 30 ServerPerformanceByCryneX values",
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q in:\n%s", want, txt)
		}
	}
}

func TestTimeline(t *testing.T) {
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(otherModsLog())})
	if err != nil {
		t.Fatal(err)
	}
	tl := a.Timeline()
	if tl == nil {
		t.Fatal("no timeline")
	}
	ids := map[string]int{}
	for _, s := range tl.Series {
		ids[s.ID] = len(s.Points)
	}
	if ids["cx_fps"] != 25 || ids["cx_entities"] != 25 || ids["cx_players"] != 25 || ids["msg_warning"] == 0 {
		t.Errorf("series: %v", ids)
	}
	// 19:00 server clock, whatever the zone
	if tl.Start != time.Date(2026, 12, 5, 19, 0, 0, 0, time.UTC).UnixMilli() || tl.End != time.Date(2026, 12, 5, 21, 0, 0, 0, time.UTC).UnixMilli() {
		t.Errorf("range %d - %d", tl.Start, tl.End)
	}
	kinds := map[string]int{}
	for _, e := range tl.Events {
		kinds[e.Kind]++
	}
	if kinds["alert"] != 1 || kinds["budget"] != 2 || kinds["warning"] == 0 {
		t.Errorf("events: %v", kinds)
	}
	charts := ""
	for _, c := range tl.Charts {
		charts += c.ID + ","
	}
	if charts != "fps,players,entities,messages," {
		t.Errorf("charts: %s", charts)
	}
}

func TestTimelineSection(t *testing.T) {
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(otherModsLog())})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := a.Text(&out); err != nil {
		t.Fatal(err)
	}
	txt := out.String()
	i := strings.Index(txt, "TIMELINE (one character = 2m0s")
	if i < 0 {
		t.Fatalf("no TIMELINE section:\n%s", txt)
	}
	sec := txt[i:]
	for _, want := range []string{"FPS (lowest)", "players", "entities", "(CryneX)", "19:00", "21:00"} {
		if !strings.Contains(sec, want) {
			t.Errorf("TIMELINE lacks %q:\n%s", want, sec)
		}
	}
	// entities grow all the time: the row starts low and ends at the top
	for _, line := range strings.Split(sec, "\n") {
		if strings.HasPrefix(line, "  entities") && !strings.Contains(line, "█  19000 - 38200") {
			t.Errorf("entities row: %q", line)
		}
	}
}

func TestThin(t *testing.T) {
	var pts [][2]float64
	for i := 0; i < 10000; i++ {
		v := 10.0
		if i == 5001 {
			v = 500 // a spike must survive
		}
		pts = append(pts, [2]float64{float64(i), v})
	}
	out := thin(pts)
	if len(out) > maxPoints {
		t.Errorf("%d points", len(out))
	}
	spike := false
	for i, p := range out {
		spike = spike || p[1] == 500
		if i > 0 && p[0] <= out[i-1][0] {
			t.Fatalf("not in time order at %d", i)
		}
	}
	if !spike {
		t.Error("spike lost")
	}
}

func TestInitBudgetExceeded(t *testing.T) {
	log := "Log /p/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n" +
		"2026-12-06 20:00:00.000  SCRIPT    (E): @\"Scripts/Game/Mod/Big.c,10\": Too many instructions per function\n" +
		"2026-12-06 20:00:00.000  SCRIPT    (E): @\"Scripts/Game/UI/Menu/SCR_FeedbackDialogUI.c,44\": Too many instructions per function\n" +
		"2026-12-06 20:00:00.100  SCRIPT    (E): Can't compile \"Game\" script module!\n" +
		"2026-12-06 20:00:01.000 ENGINE    (E): Unable to initialize the game\n"
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(log)})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := a.Text(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "script init budget exceeded, 2 static initializers did not fit") ||
		strings.Contains(out.String(), "SCR_FeedbackDialogUI.c,44\": Too many instructions per function (Can't") {
		t.Errorf("report:\n%s", out.String())
	}
	found := false
	for _, f := range a.Findings().Findings {
		found = found || f.ID == "init_budget_exceeded"
	}
	if !found {
		t.Error("finding init_budget_exceeded missing")
	}
}

func TestInitGlobalsCrash(t *testing.T) {
	log := "Log /p/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n" +
		"2026-12-06 20:00:00.100  SCRIPT    (E): Virtual Machine Exception\n\nReason: NULL pointer to instance\n\n" +
		"Function: '#InitGlobals'\nStack trace:\nScripts/Game/Mod/Probe.c:1864 Function #InitGlobals\n" +
		"2026-12-06 20:00:00.200  ENGINE    (E): Application crashed! Generated memory dump: /tmp/x.dmp\n"
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(log)})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := a.Text(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "the server did not start: script limit for functions and generic types exceeded") {
		t.Errorf("report:\n%s", out.String())
	}
	found := false
	for _, f := range a.Findings().Findings {
		found = found || f.ID == "script_limit_crash"
	}
	if !found {
		t.Error("finding script_limit_crash missing")
	}
}

func TestLoadErrors(t *testing.T) {
	txt := "Log /p/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n" +
		"2026-12-06 20:00:00.000 ENGINE       : CLI Params: -server x -logStats 10000 -logTime datetime\n" +
		"2026-12-06 20:00:00.100  ENGINE       : Loaded addons:\n" +
		"2026-12-06 20:00:00.100   ENGINE       : gproj: '/a/A_AAAA000000000001/addon.gproj' guid: 'AAAA000000000001'\n" +
		"2026-12-06 20:00:00.100   ENGINE       : gproj: '/a/B_BBBB000000000002/addon.gproj' guid: 'BBBB000000000002'\n" +
		"2026-12-06 20:00:02.000 PROFILING    : Game::LoadEntities took: 4200.0 ms\n" +
		"2026-12-06 20:05:00.000  RESOURCES    : GetResourceObject @\"{80CC0413DDBDFCB9}Configs/ControlHints/AvailableActions.conf\"\n" +
		"2026-12-06 20:05:00.000   DEFAULT   (E): Unknown class 'SCR_AvailableActionContext' at offset 351(0x15f)\n" +
		"2026-12-06 20:05:00.000   DEFAULT   (E): Unknown class 'SCR_AvailableActionContext' at offset 612(0x264)\n" +
		"2026-12-06 20:06:00.000 SCRIPT       : [AMod] spawning\n"
	mods := fakeMods{
		{GUID: "AAAA000000000001", ID: "AMod", Files: []string{"Configs/ControlHints/AvailableActions.conf", "scripts/Game/AMod_Spawner.c"},
			Scripts: []string{"scripts/Game/AMod_Spawner.c"}},
		{GUID: "BBBB000000000002", ID: "BMod", Files: []string{"Configs/ControlHints/AvailableActions.conf"}},
	}
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(txt), Mods: mods})
	if err != nil {
		t.Fatal(err)
	}
	var text bytes.Buffer
	a.Text(&text)
	for _, want := range []string{
		"errors while loading files (the file the engine was loading; the mods that ship it, in load order):",
		"         2  Configs/ControlHints/AvailableActions.conf",
		"shipped by 2 mods: AMod, BMod (the error is in one of them)",
		"AMod           [AMod] spawning",
	} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("text report misses %q:\n%s", want, text.String())
		}
	}
	f := a.Findings()
	if le := f.Messages.LoadErrors; len(le) != 1 || le[0].Running != 2 || len(le[0].By) != 2 {
		t.Errorf("load_errors %+v", le)
	}
	found := false
	for _, x := range f.Findings {
		if x.ID == "load_errors" && x.Severity == "warning" && strings.Contains(x.Text, "AvailableActions.conf (2, shipped by 2 mods") {
			found = true
		}
	}
	if !found {
		t.Errorf("load_errors finding missing: %+v", f.Findings)
	}
}

func TestServerNameNotInFindings(t *testing.T) {
	txt := messagesLog() + "2026-12-06 20:20:00.000 SCRIPT       : HGN 1 start version=0.11.1\n" +
		"2026-12-06 20:21:00.000 SCRIPT       : HGN 1 server name=\"Secret Squad PvE\"\n"
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(txt)})
	if err != nil {
		t.Fatal(err)
	}
	var text, js bytes.Buffer
	a.Text(&text)
	a.JSON(&js)
	if !strings.Contains(text.String(), "  server       Secret Squad PvE (Huginn; not in findings.json)") {
		t.Errorf("report misses the server:\n%s", text.String()[:400])
	}
	if strings.Contains(js.String(), "Secret Squad") {
		t.Error("findings.json contains the server name")
	}
	if tl := a.Timeline(); tl == nil || tl.Server != "Secret Squad PvE" {
		t.Errorf("timeline %+v", tl)
	}
}

func TestAboutFirst(t *testing.T) {
	a := about(false)
	if a.What == "" || len(a.Read) == 0 || len(a.Terms) == 0 || a.Prompt == "" {
		t.Fatalf("about incomplete: %+v", a)
	}
	for _, d := range a.Docs {
		if !strings.Contains(d, "/v"+Version+"/docs/") {
			t.Errorf("doc link not pinned to this version: %s", d)
		}
	}
	if c := about(true); c.What == a.What || len(c.Read) != len(a.Read)+1 {
		t.Errorf("compare about not adapted")
	}
	b, _ := json.Marshal(Findings{About: a})
	if !strings.HasPrefix(string(b), `{"tool":"","version":"","schema":0,"about":`) {
		t.Errorf("about is not right after the header: %.80s", b)
	}
}

func TestGameVersion(t *testing.T) {
	log := "2026-12-06 05:00:29.005 INIT         : Creating game instance(ArmaReforgerScripted), version 1.9.0.42 built 2026-11-12 19:48:40 UTC.\n"
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(log)})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := a.JSON(&out); err != nil {
		t.Fatal(err)
	}
	var f Findings
	if err := json.Unmarshal(out.Bytes(), &f); err != nil {
		t.Fatal(err)
	}
	if f.Session.Game != "1.9.0.42" {
		t.Errorf("game version %q", f.Session.Game)
	}
}

func TestHintsMaxFPS(t *testing.T) {
	tests := []struct {
		name, cli, want string // want: the finding id, empty for none
	}{
		{"missing", "-server x -logStats 10000 -logTime datetime", "max_fps_missing"},
		{"above", "-server x -logStats 10000 -logTime datetime -maxFPS 360", "max_fps_above_recommended"},
		{"top of the range", "-server x -logStats 10000 -logTime datetime -maxFPS 120", ""},
		{"recommended", "-server x -logStats 10000 -logTime datetime -maxFPS 60", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &session{header: logfile.Header{Found: true}, format: logfile.FormatDateTime,
				params: cliparams.Parse(tc.cli), hasCLI: true}
			var got []string
			for _, f := range hints(s, withStats) {
				if strings.HasPrefix(f.ID, "max_fps") {
					got = append(got, f.ID)
				}
			}
			if (tc.want == "" && len(got) != 0) || (tc.want != "" && (len(got) != 1 || got[0] != tc.want)) {
				t.Fatalf("want %q, got %q", tc.want, got)
			}
			for _, f := range hints(s, withStats) {
				if strings.HasPrefix(f.ID, "max_fps") && advice[f.ID] == "" {
					t.Errorf("%s has no advice", f.ID)
				}
			}
		})
	}
}

// TestOverBudgetWeight: reports below one an hour are info and called negligible, more are a warning with the rate.
func TestOverBudgetWeight(t *testing.T) {
	rare := strings.Replace(otherModsLog(), "2026-12-05 20:45:00.000 SCRIPT    (W): [GAZ_ATAK]", "2026-12-05 20:45:00.000 SCRIPT    (W): [OTHER]", 1)
	for _, tc := range []struct {
		name, log, sev, text string
	}{
		{"rare", rare, "info", "20 ms) in 2.0 h of session: rare"},
		{"frequent", otherModsLog(), "warning", "in 2.0 h of session, 1.0 per hour"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(tc.log)})
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, f := range a.otherModFindings() {
				if f.ID != "mod_over_budget" {
					continue
				}
				n++
				if f.Severity != tc.sev || !strings.Contains(f.Text, tc.text) {
					t.Errorf("got %s %q", f.Severity, f.Text)
				}
			}
			if n != 1 {
				t.Fatalf("%d over-budget findings", n)
			}
		})
	}
}
