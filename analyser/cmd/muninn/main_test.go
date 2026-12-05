package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xmex/ravens/analyser/internal/cliparams"
	"github.com/0xmex/ravens/analyser/internal/logfile"
	"github.com/0xmex/ravens/analyser/internal/logstats"
)

// withStats is a summary with stats lines every 10 s, so that only the command line decides the -logStats hints.
var withStats = logstats.Summary{Count: 10, Interval: 10 * time.Second}

func filter(hs []string, sub string) []string {
	var out []string
	for _, h := range hs {
		if strings.Contains(h, sub) {
			out = append(out, h)
		}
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

// writeLog writes a hand-made console.log into dir/name and returns its folder.
func writeLog(t *testing.T, dir, name string, mods []string, maxes []float64) string {
	t.Helper()
	folder := filepath.Join(dir, name)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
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
	if err := os.WriteFile(filepath.Join(folder, "console.log"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return folder
}

func TestCompare(t *testing.T) {
	dir := t.TempDir()
	logs := filepath.Join(dir, "logs")
	writeLog(t, logs, "logs_2026-12-05_20-00-00", []string{"Keep_AAAA", "Heavy_BBBB"}, []float64{40, 40, 40, 300})
	writeLog(t, logs, "logs_2026-12-06_20-00-00", []string{"Keep_AAAA"}, []float64{20, 20, 20, 20})

	paths, err := expand([]string{logs})
	if err != nil || len(paths) != 2 || !strings.Contains(paths[0], "12-05") {
		t.Fatalf("expand: %v %q", err, paths)
	}
	var out bytes.Buffer
	if err := compare(paths, &out); err != nil {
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
	dir := t.TempDir()
	log := filepath.Join(dir, "console.log")
	txt := "Log /p/console.log started at 2026-12-05 20:00:00 (2026-12-05 19:00:00 UTC)\n" +
		"2026-12-05 20:00:00.000 SCRIPT       : HGN 1 start version=0.1.0\n" +
		"2026-12-05 20:01:00.000 SCRIPT       : HGN 1 min s=60 frames=3600 worst=20.5 n50=0 n100=0 mem=1 self=0\n" +
		"2026-12-05 20:01:30.200 SCRIPT       : HGN 1 hitch delay=5100 ms=212 n=1 base=16.7 players=3 ai=-1 worst=18,90,17,212,17,18,17,18 frames=60,59,60,52,60,60,60,60\n" +
		"2026-12-05 20:02:00.000 SCRIPT       : HGN 1 min s=60 frames=3540 worst=212.4 n50=4 n100=1 hitches=1 self=1\n"
	if err := os.WriteFile(log, []byte(txt), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(log, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"version      0.1.0", "2 minutes, 7140 frames, 59.5 FPS", "212.4 ms (minute ending 20:02:00)",
		"4 of 50 ms or more, 1 of 100 ms", "no stop line",
		"hitches      1 events", "20:01:25.100     212 ms  1 frames  normal  16.7 ms  players 3  AI ?  worst in the 3s before 90 ms"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}
