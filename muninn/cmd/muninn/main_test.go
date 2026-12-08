package main

import (
	"github.com/ravens-arma/ravens/muninn/internal/report"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExpand(t *testing.T) {
	logs := filepath.Join(t.TempDir(), "logs")
	for _, name := range []string{"logs_2026-12-06_20-00-00", "logs_2026-12-05_20-00-00"} {
		dir := filepath.Join(logs, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "console.log"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	paths, err := expand([]string{logs})
	if err != nil || len(paths) != 2 || !strings.Contains(paths[0], "12-05") {
		t.Fatalf("expand: %v %q", err, paths)
	}
	one := filepath.Join(logs, "logs_2026-12-05_20-00-00")
	if p, err := expand([]string{one}); err != nil || len(p) != 1 || consoleLog(one) != p[0] {
		t.Errorf("single folder: %v %q", err, p)
	}
	if _, err := expand([]string{t.TempDir()}); err == nil {
		t.Error("empty folder accepted")
	}
}

func TestParseOptions(t *testing.T) {
	o, err := parseOptions([]string{"-o", "out", "-n", "logs_x"})
	if err != nil || o.outDir != "out" || !o.noFiles || o.session != "logs_x" {
		t.Errorf("%+v %v", o, err)
	}
	if o, err := parseOptions([]string{"logs_x"}); err != nil || o.outDir != "." || o.noFiles {
		t.Errorf("defaults %+v %v", o, err)
	}
	for _, bad := range [][]string{{"-o"}, {"-x", "a"}, {"a", "b"}, {"-n"}} {
		if _, err := parseOptions(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestParseLimits(t *testing.T) {
	o, err := parseOptions([]string{"-intervals", "3", "-hitches", "0", "logs_x"})
	if err != nil || o.limits.Intervals != 3 || o.limits.Hitches != 0 {
		t.Errorf("%+v %v", o.limits, err)
	}
	if o, _ := parseOptions([]string{"logs_x"}); o.limits != report.DefaultOptions {
		t.Errorf("defaults %+v", o.limits)
	}
	for _, bad := range [][]string{{"-intervals", "x", "a"}, {"-hitches", "101", "a"}, {"-intervals", "-1", "a"}, {"a", "-hitches"}} {
		if _, err := parseOptions(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestParseAddons(t *testing.T) {
	o, err := parseOptions([]string{"-addons", "a", "-addons", "b", "-messages", "4", "logs_x"})
	if err != nil || len(o.addons) != 2 || o.addons[1] != "b" || o.limits.Messages != 4 {
		t.Errorf("%+v %v", o, err)
	}
	if _, err := parseOptions([]string{"logs_x", "-addons"}); err == nil {
		t.Error("-addons without folder accepted")
	}
}

func TestRunEventsFilters(t *testing.T) {
	log := filepath.Join(t.TempDir(), "console.log")
	txt := "Log /p/logs/console.log started at 2026-12-05 19:00:00 (2026-12-05 18:00:00 UTC)\n" +
		"2026-12-05 19:00:00.000 ENGINE       : CLI Params: -server x -logTime datetime\n" +
		"2026-12-05 20:40:00.000 SCRIPT    (W): [GAZ_ATAK][health] player-store write 27ms (budget 20ms) — disk-write hitch\n" +
		"2026-12-05 23:45:00.000 SCRIPT    (W): [GAZ_ATAK][health] player-store write 35ms (budget 20ms) — disk-write hitch\n" +
		"2026-12-06 00:30:00.000 SCRIPT    (W): [GAZ_ATAK][health] player-store write 41ms (budget 20ms) — disk-write hitch\n"
	for i := 0; i < 5; i++ {
		txt += "2026-12-05 21:10:0" + string(rune('0'+i)) + ".000 SCRIPT    (E): broken thing\n"
	}
	if err := os.WriteFile(log, []byte(txt), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		var b strings.Builder
		if err := runEvents(append(args, log), &b); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return b.String()
	}
	if out := run(); !strings.Contains(out, "3 events: budget 3") || strings.Contains(out, "broken thing") {
		t.Errorf("default kinds:\n%s", out)
	}
	if out := run("-kind", "budget", "-from", "23:00", "-to", "01:00"); !strings.Contains(out, "2 events") || strings.Contains(out, "20:40") {
		t.Errorf("across midnight:\n%s", out)
	}
	if out := run("-kind", "error", "-min", "5"); !strings.Contains(out, "1 event: error 1") || !strings.Contains(out, "broken thing") {
		t.Errorf("-min 5:\n%s", out)
	}
	if out := run("-kind", "error", "-min", "6"); !strings.Contains(out, "no events match") {
		t.Errorf("-min 6:\n%s", out)
	}
	if out := run("-kind", "budget", "-mod", "kova x atak"); !strings.Contains(out, "3 events") {
		t.Errorf("-mod:\n%s", out)
	}
	var b strings.Builder
	if err := runEvents([]string{"-kind", "nope", log}, &b); err == nil {
		t.Error("unknown kind accepted")
	}
}
