package main

import (
	"github.com/0xmex/ravens/analyser/internal/report"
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
