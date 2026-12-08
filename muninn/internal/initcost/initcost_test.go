package initcost

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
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

func TestFlatten(t *testing.T) {
	var deps []modpkg.Dep
	for _, g := range []string{"D1", "D2", "D3", "D4", "D5", "58D0FB3206B6F859"} {
		deps = append(deps, modpkg.Dep{GUID: g})
	}
	pkgs := []modpkg.Package{
		{GUID: "LIST", Deps: deps},
		{GUID: "OWN", Scripts: []string{"scripts/a.c"}, Deps: []modpkg.Dep{{GUID: "D6"}}},
		{GUID: "D1"}, {GUID: "D2"}, {GUID: "D3"}, {GUID: "D4"}, {GUID: "D5"}, {GUID: "D6"},
	}
	flat, lists := flatten([]string{"LIST", "OWN"}, pkgs, "")
	if strings.Join(lists, ",") != "LIST" || strings.Join(flat, ",") != "OWN,D1,D2,D3,D4,D5,D6" {
		t.Errorf("flat %v lists %v", flat, lists)
	}
	if flat, lists := flatten([]string{"OWN"}, pkgs, ""); lists != nil || strings.Join(flat, ",") != "OWN" {
		t.Errorf("no list: %v %v", flat, lists)
	}
	if _, lists := flatten([]string{"LIST", "OWN"}, pkgs, "LIST"); lists != nil {
		t.Errorf("the scenario's mod resolved as a list")
	}
	cfg := map[string]any{"game": map[string]any{"mods": []any{map[string]any{"modId": "OWN", "version": "1.2"}}}}
	b, _ := runConfig(cfg, &run{mods: []string{"OWN", "D1"}}, 2301)
	if !strings.Contains(string(b), `"version": "1.2"`) || !strings.Contains(string(b), `"modId": "D1"`) {
		t.Errorf("run config %s", b)
	}
}

func TestClosure(t *testing.T) {
	all := map[string]modpkg.Package{
		"A": {GUID: "A", Deps: []modpkg.Dep{{GUID: "b"}, {GUID: "58D0FB3206B6F859"}}},
		"B": {GUID: "B", Deps: []modpkg.Dep{{GUID: "C"}, {GUID: "A"}}},
		"C": {GUID: "C"},
	}
	calls := 0
	read := func(guids []string) []modpkg.Package {
		calls++
		var out []modpkg.Package
		for _, g := range guids {
			if p, ok := all[g]; ok {
				out = append(out, p)
			}
		}
		return out
	}
	var got []string
	for _, p := range closure(read, []string{"A", "A"}) {
		got = append(got, p.GUID)
	}
	if strings.Join(got, ",") != "A,B,C" || calls != 3 {
		t.Errorf("closure %v in %d reads", got, calls)
	}
}

func TestNewGroup(t *testing.T) {
	mk := func(files int, compile, load float64) run {
		r := run{loadMs: load}
		r.game.Files, r.game.Classes, r.game.CompileMs = files, files, compile
		return r
	}
	full := []run{mk(100, 1000, 7000), mk(100, 1010, 7400)} // base: compile 1005, load 7200
	var mods []*run
	// six mods without scripts: compiled about 25 ms and loaded the world about 300 ms faster (drift)
	for _, d := range []float64{-20, -10, 0, 0, 10, 20} {
		r := mk(100, 980+d, 6900+d*2)
		mods = append(mods, &r)
	}
	heavy := mk(60, 900, 6800) // 40 files, 105 ms compile (80 after drift), 400 ms world load (100 after drift)
	mods = append(mods, &heavy)
	g := newGroup(full, mods, nil)
	if g.cDrift != 25 || g.lDrift != 300 {
		t.Errorf("drift: compile %v, world load %v; want 25, 300", g.cDrift, g.lDrift)
	}
	if !g.ownNoise || !strings.HasPrefix(g.noiseFrom, "6 mods without scripts") || g.cLo >= 0 || g.cHi <= 0 || g.cHi > 20 {
		t.Errorf("noise %q %v..%v", g.noiseFrom, g.cLo, g.cHi)
	}
	if got := g.cost(heavy); got != "compile +80 ms, files +40, classes +40, static +0 K, world load +100 ms" {
		t.Errorf("cost: %s", got)
	}
	// the fallback scenario's group with too few mods without scripts borrows the main group's noise
	few := mk(100, 990, 7200)
	alt := newGroup(full, []*run{&few, &heavy}, g)
	if alt.cDrift != 0 || alt.lDrift != 0 || alt.ownNoise || alt.cHi != g.cHi || !strings.HasPrefix(alt.noiseFrom, "the main scenario's") {
		t.Errorf("borrowed noise: %+v", alt)
	}
	// nothing to borrow: the full starts give the noise
	alt = newGroup(full, []*run{&heavy}, nil)
	if alt.lDrift != 0 || !strings.HasPrefix(alt.noiseFrom, "2 starts") || alt.cHi != 10 || alt.lHi != 400 {
		t.Errorf("small group: %+v", alt)
	}
}

func TestPercentile(t *testing.T) {
	xs := []float64{5, 1, 3, 2, 4}
	if percentile(xs, 50) != 3 || percentile(xs, 0) != 1 || percentile(xs, 100) != 5 || percentile(xs, 25) != 2 {
		t.Error("percentile")
	}
	if xs[0] != 5 {
		t.Error("percentile sorted its input")
	}
}

func TestCleanCache(t *testing.T) {
	var out strings.Builder
	// a folder the measurement made: removed as a whole
	dir := t.TempDir() + "/download"
	before := cacheEntries(dir)
	os.MkdirAll(dir+"/addons/New_1", 0o755)
	os.WriteFile(dir+"/addons/New_1/data.pak", []byte("x"), 0o644)
	cleanCache(dir, before, &out)
	if _, err := os.Stat(dir); err == nil {
		t.Error("new download folder not removed")
	}
	// a folder given with -cache: only the new mods go
	dir = t.TempDir()
	os.MkdirAll(dir+"/addons/Old_1", 0o755)
	before = cacheEntries(dir)
	os.MkdirAll(dir+"/addons/New_2", 0o755)
	cleanCache(dir, before, &out)
	if _, err := os.Stat(dir + "/addons/Old_1"); err != nil {
		t.Error("a mod that was there was removed")
	}
	if _, err := os.Stat(dir + "/addons/New_2"); err == nil {
		t.Error("a downloaded mod was kept")
	}
	if !strings.Contains(out.String(), "removed 1 mods") {
		t.Errorf("output: %s", out.String())
	}
}

func TestRunConfigWithoutConfig(t *testing.T) {
	cfg, _, _, err := modset(Options{Mods: []string{"AAAA"}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := runConfig(cfg, &run{mods: []string{"AAAA"}}, 2301)
	if !strings.Contains(string(b), `"name": "[initcost]"`) {
		t.Errorf("no server name:\n%s", b)
	}
}

// TestRunConfigPinnedVersion: -mods GUID@version gives the server that version, the others stay unpinned.
func TestRunConfigPinnedVersion(t *testing.T) {
	cfg, _, _, err := modset(Options{Mods: []string{"AAAA", "BBBB"}, Versions: map[string]string{"AAAA": "1.2.3"}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := runConfig(cfg, &run{mods: []string{"AAAA", "BBBB"}}, 2301)
	var c struct {
		Game struct {
			Mods []map[string]string `json:"mods"`
		} `json:"game"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Game.Mods) != 2 || c.Game.Mods[0]["version"] != "1.2.3" || c.Game.Mods[1]["version"] != "" {
		t.Errorf("mods %v", c.Game.Mods)
	}
}

func TestAlone(t *testing.T) {
	pkgs := []modpkg.Package{
		{GUID: "CORE", Version: "1.0"},
		{GUID: "TOP", Version: "2.1", Deps: []modpkg.Dep{{GUID: "core"}, {GUID: "58D0FB3206B6F859"}}},
		{GUID: "OTHER", Version: "3"},
	}
	mods := []string{"CORE", "TOP", "OTHER"}
	if got := strings.Join(needs("TOP", mods, pkgs), ","); got != "CORE,TOP" {
		t.Errorf("needs TOP: %s", got)
	}
	if got := strings.Join(needs("CORE", mods, pkgs), ","); got != "CORE" {
		t.Errorf("needs CORE: %s", got)
	}
	// -mods naming only TOP (the measuring workflow): CORE joins the modset, so TOP still needs it
	if all := withNeeded([]string{"TOP"}, pkgs); strings.Join(all, ",") != "TOP,CORE" {
		t.Errorf("withNeeded: %v", all)
	} else if got := strings.Join(needs("TOP", all, pkgs), ","); got != "TOP,CORE" {
		t.Errorf("needs TOP from -mods TOP: %s", got)
	}
	// one load order whatever the list's: needed mods first, otherwise by GUID
	for _, l := range [][]string{{"TOP", "OTHER", "CORE"}, {"OTHER", "CORE", "TOP"}, {"CORE", "TOP", "OTHER"}} {
		if got := strings.Join(loadOrder(l, pkgs), ","); got != "CORE,OTHER,TOP" {
			t.Errorf("loadOrder %v: %s", l, got)
		}
	}
	names := map[string]string{"CORE": "Core", "TOP": "Top", "OTHER": "Other"}
	van := &run{label: "vanilla", removed: mods, game: startupModule(100, 200, 1000, 500), loadMs: 3000,
		lim: &limits{Types: 4557, Statics: 774}}
	top := &run{label: "alone-TOP", target: "TOP", alone: true, mods: []string{"CORE", "TOP"},
		game: startupModule(130, 260, 1100, 700), loadMs: 3100, lim: &limits{Types: 4400, Statics: 770}}
	bad := &run{label: "alone-OTHER", target: "OTHER", alone: true, mods: []string{"OTHER"}, skipped: "not started"}
	runs := []*run{{label: "full-1", game: startupModule(150, 300, 1200, 900), loadMs: 3500}, van, top, bad}

	rep := buildAlone(buildReport("{X}Missions/A.conf", runs, names, pkgs, nil), runs, names, pkgs)
	if rep.Mode != "alone" || len(rep.Mods) != 2 {
		t.Fatalf("%+v", rep)
	}
	m := rep.Mods[0]
	if m.GUID != "TOP" || m.Version != "2.1" || m.Files != 30 || m.Classes != 60 || m.StaticKB != 100 ||
		m.CompileMs != 200 || m.LoadMs != 100 || m.Limits == nil || *m.Limits != (Limits{Types: 157, Statics: 4}) {
		t.Errorf("TOP %+v %+v", m, m.Limits)
	}
	if len(m.Needs) != 1 || m.Needs[0] != (Dep{"CORE", "Core", "1.0"}) {
		t.Errorf("needs %+v", m.Needs)
	}
	if rep.Mods[1].Skipped != "not started" {
		t.Errorf("OTHER %+v", rep.Mods[1])
	}
	var text strings.Builder
	resultAlone(&text, "{X}Missions/A.conf", "out", runs, names)
	for _, want := range []string{"INIT COST PER MOD, EACH ALONE", "Top (+ Core)", "files +30, classes +60, static +100 K",
		"limits: functions/types 157, static initializers 4", "Other", "not measured: not started"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("text misses %q:\n%s", want, text.String())
		}
	}
}

func TestOwnShare(t *testing.T) {
	// A and B need CORE; C needs A and CORE; D needs CORE and E, which nothing planned measures together
	pkgs := []modpkg.Package{
		{GUID: "CORE"}, {GUID: "E"},
		{GUID: "A", Deps: []modpkg.Dep{{GUID: "CORE"}}},
		{GUID: "B", Deps: []modpkg.Dep{{GUID: "CORE"}}},
		{GUID: "C", Deps: []modpkg.Dep{{GUID: "A"}}},
		{GUID: "D", Deps: []modpkg.Dep{{GUID: "CORE"}, {GUID: "E"}}},
	}
	mods := []string{"CORE", "E", "A", "B", "C", "D"}
	var plan []*run
	for _, g := range mods {
		plan = append(plan, &run{label: "alone-" + g, target: g, alone: true, removed: without(mods, needs(g, mods, pkgs))})
	}
	extra := baseRuns(plan, mods, "")
	if len(extra) != 1 || setKey(without(mods, extra[0].removed)) != "CORE,E" || !extra[0].base {
		t.Fatalf("base runs: %+v", extra)
	}
	plan[1].skipped = "known" // E known: CORE,E is still needed for D, and only once
	if again := baseRuns(plan, mods, ""); len(again) != 1 || again[0].label != extra[0].label {
		t.Errorf("base runs with E known: %+v", again)
	}

	mk := func(gs []string, files, types int) *run {
		return &run{mods: gs, game: startupModule(files, files*2, files*10, 0), lim: &limits{Types: 4557 - types, Statics: 774}}
	}
	van := mk(nil, 100, 0)
	core := mk([]string{"CORE"}, 150, 400)
	core.alone, core.target = true, "CORE"
	a := mk([]string{"CORE", "A"}, 170, 450)
	a.alone, a.target = true, "A"
	c := mk([]string{"CORE", "A", "C"}, 175, 470)
	c.alone, c.target = true, "C"
	b := mk([]string{"CORE", "B"}, 160, 430)
	b.alone, b.target = true, "B"
	runs := []*run{van, core, a, c, b}
	for _, x := range []struct {
		r           *run
		files, typs int
	}{{core, 50, 400}, {a, 20, 50}, {c, 5, 20}, {b, 10, 30}} {
		own := ownShare(x.r, van, runs)
		if own == nil || own.Files != x.files || own.Limits == nil || own.Limits.Types != x.typs {
			t.Errorf("%s own %+v", x.r.target, own)
		}
	}
	d := mk([]string{"CORE", "E", "D"}, 200, 500)
	d.alone, d.target = true, "D"
	if own := ownShare(d, van, append(runs, d)); own != nil {
		t.Errorf("D without its base start: %+v", own)
	}
}

func TestOfficialAddons(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "addons", "rally"), 0o755); err != nil {
		t.Fatal(err)
	}
	gp := "GameProject {\n ID \"RallyDLC\"\n GUID \"6566A2D70498DA6B\"\n Dependencies {\n  \"58D0FB3206B6F859\"\n }\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "addons", "rally", "RallyDLC.gproj"), []byte(gp), 0o644); err != nil {
		t.Fatal(err)
	}
	off := officialAddons(dir)
	if off["6566A2D70498DA6B"] != "rally" || len(off) != 1 {
		t.Fatalf("official %v", off)
	}
	cfg := map[string]any{"game": map[string]any{"mods": []any{
		map[string]any{"modId": "6566A2D70498DA6B"}, map[string]any{"modId": "AAAA00000000000A"}, map[string]any{"modId": "58D0FB3206B6F859"}}}}
	var out strings.Builder
	mods := dropOfficial(cfg, []string{"6566A2D70498DA6B", "AAAA00000000000A", "58D0FB3206B6F859"}, off, &out)
	if len(mods) != 1 || mods[0] != "AAAA00000000000A" {
		t.Errorf("mods %v", mods)
	}
	if l := get(cfg, "game", "mods").([]any); len(l) != 1 {
		t.Errorf("config mods %v", l)
	}
	if !strings.Contains(out.String(), "rally") {
		t.Errorf("note %q", out.String())
	}
}

func TestUnavailable(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "console.log")
	os.WriteFile(log, []byte("BACKEND   (E): Addon 6446DDF41914A293 - Addon was not found on workshop.\n"+
		"BACKEND   (E): Failed to fetch addon details from workshop API! Repeat later or try different mods.\n"), 0o644)
	missing := notOnWorkshop(log)
	if !missing["6446DDF41914A293"] || len(missing) != 1 {
		t.Fatalf("missing %v", missing)
	}
	deps := func(g string) ([]string, error) {
		return map[string][]string{"654B2E111FCED38A": {"6446DDF41914A293", "5F1EE615E7AE3106"}}[g], nil
	}
	got := unavailable([]string{"654B2E111FCED38A", "5F1EE615E7AE3106", "6446DDF41914A293"}, missing,
		map[string]string{"6446DDF41914A293": "CIE Marder 1A3"}, deps)
	if len(got) != 2 || !strings.Contains(got["654B2E111FCED38A"], "CIE Marder 1A3") || got["6446DDF41914A293"] == "" {
		t.Errorf("unavailable %v", got)
	}
	cfg := map[string]any{"game": map[string]any{"mods": []any{map[string]any{"modId": "654B2E111FCED38A"}, map[string]any{"modId": "5F1EE615E7AE3106"}}}}
	if m := dropMods(cfg, []string{"654B2E111FCED38A", "5F1EE615E7AE3106"}, got); len(m) != 1 || len(get(cfg, "game", "mods").([]any)) != 1 {
		t.Errorf("dropMods %v %v", m, cfg)
	}
}

func TestMissingPackages(t *testing.T) {
	pkgs := []modpkg.Package{{GUID: "A", Deps: []modpkg.Dep{{GUID: "B"}, {GUID: "58D0FB3206B6F859"}}}}
	if m := missingPackages("A", pkgs); len(m) != 1 || m[0] != "B" {
		t.Errorf("missing %v", m)
	}
	if m := missingPackages("C", pkgs); len(m) != 1 || m[0] != "C" {
		t.Errorf("missing %v", m)
	}
}
