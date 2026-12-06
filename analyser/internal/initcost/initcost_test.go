package initcost

import (
	"os"
	"strings"
	"testing"

	"github.com/0xmex/ravens/analyser/internal/modpkg"
)

func TestWithDependents(t *testing.T) {
	pkgs := []modpkg.Package{
		{GUID: "CORE"},
		{GUID: "MID", Deps: []modpkg.Dep{{GUID: "core"}}},
		{GUID: "TOP", Deps: []modpkg.Dep{{GUID: "MID"}}},
		{GUID: "OTHER"},
	}
	mods := []string{"CORE", "MID", "TOP", "OTHER"}
	for g, want := range map[string]string{"CORE": "CORE,MID,TOP", "MID": "MID,TOP", "TOP": "TOP", "OTHER": "OTHER"} {
		if got := strings.Join(withDependents(g, mods, pkgs), ","); got != want {
			t.Errorf("%s: %s, want %s", g, got, want)
		}
	}
	if got := strings.Join(without(mods, []string{"MID", "TOP"}), ","); got != "CORE,OTHER" {
		t.Errorf("without: %s", got)
	}
}

func TestRunConfig(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/server.json"
	os.WriteFile(path, []byte("\uFEFF"+`{"bindPort": 2001, "rcon": {"password": "secret"}, "a2s": {"port": 17777},
		"game": {"name": "My Server", "passwordAdmin": "admin123", "admins": ["7656"], "visible": true,
		"scenarioId": "{67760B769C2D1E5F}Missions/Thing.conf",
		"gameProperties": {"missionHeader": {"m_sSPPlayerFaction": "US"}},
		"mods": [{"modId": "aaaa", "name": "A", "version": "1.0"}, {"modId": "BBBB", "name": "B"}, {"modId": "aaaa", "name": "A again"}]}}`), 0o644)
	cfg, mods, names, err := modset(Options{Config: path})
	if err != nil || strings.Join(mods, ",") != "AAAA,BBBB" || names["BBBB"] != "B" {
		t.Fatalf("%v %v %v", mods, names, err)
	}
	b, err := runConfig(cfg, &run{mods: []string{"BBBB"}}, 2301)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, bad := range []string{"secret", "admin123", "7656", "17777", `"AAAA"`, `"aaaa"`, "2001"} {
		if strings.Contains(s, bad) {
			t.Errorf("run config contains %s:\n%s", bad, s)
		}
	}
	for _, want := range []string{`"modId": "BBBB"`, `"visible": false`, `"bindPort": 2301`, `"publicPort": 2301`,
		`"name": "[initcost] My Server"`, `"m_sSPPlayerFaction": "US"`} {
		if !strings.Contains(s, want) {
			t.Errorf("run config misses %s:\n%s", want, s)
		}
	}
	// the admin's config is not changed
	if get(cfg, "game", "visible") != true {
		t.Error("original config changed")
	}
}

func TestScenarioOwner(t *testing.T) {
	pkgs := []modpkg.Package{{GUID: "AAAA", ID: "ModA", Files: []string{"Missions/Thing.conf"}}, {GUID: "BBBB", ID: "ModB"}}
	if o := scenarioOwner("{67760B769C2D1E5F}Missions/Thing.conf", pkgs); o != "AAAA" {
		t.Errorf("owner %q", o)
	}
	if o := scenarioOwner(DefaultScenario, pkgs); o != "" {
		t.Errorf("vanilla owner %q", o)
	}
}
