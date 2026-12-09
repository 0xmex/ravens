package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ravens-arma/ravens/muninn/internal/initcost"
)

// -read with the folder alone: the folders of the starts tell the mods and the kind of measurement.
func TestReadOptions(t *testing.T) {
	mk := func(dir string, files ...string) {
		for _, f := range files {
			p := filepath.Join(dir, f)
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte(`{"game":{"scenarioId":"{A}Missions/x.conf","mods":[{"modId":"aaaa00000000000a"},{"modId":"BBBB00000000000B"}]}}`), 0o644)
		}
	}
	alone := t.TempDir()
	mk(alone, "alone-AAAA00000000000A/limits.json", "alone-BBBB00000000000B/server.json", "vanilla/server.json")
	var o initcost.Options
	if err := readOptions(alone, &o); err != nil || !o.Alone || !o.Limits || o.Whole || strings.Join(o.Mods, ",") != "AAAA00000000000A,BBBB00000000000B" {
		t.Errorf("alone: %v %+v", err, o)
	}
	whole := t.TempDir()
	mk(whole, "full-1/server.json", "vanilla/server.json")
	o = initcost.Options{}
	if err := readOptions(whole, &o); err != nil || o.Alone || !o.Whole || o.Limits || len(o.Mods) != 2 || o.Mods[0] != "AAAA00000000000A" || o.Scenario != "{A}Missions/x.conf" {
		t.Errorf("whole: %v %+v", err, o)
	}
	leftOut := t.TempDir()
	mk(leftOut, "full-1/server.json", "without-AAAA00000000000A/server.json")
	o = initcost.Options{}
	if err := readOptions(leftOut, &o); err != nil || o.Alone || o.Whole || len(o.Mods) != 2 {
		t.Errorf("left out: %v %+v", err, o)
	}
	if err := readOptions(t.TempDir(), &o); err == nil {
		t.Error("an empty folder is no measurement")
	}
}

func TestOnlyMods(t *testing.T) {
	if onlyMods("") != nil || onlyMods(" , ") != nil {
		t.Error("no -only")
	}
	m := onlyMods("6b0b5c75e278a8f2, 6B036E23C9D5EFD9")
	if len(m) != 2 || !m["6B0B5C75E278A8F2"] || !m["6B036E23C9D5EFD9"] {
		t.Errorf("only %v", m)
	}
}
