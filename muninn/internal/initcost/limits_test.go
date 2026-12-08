package initcost

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/ravens-arma/ravens/muninn/internal/startup"
)

func TestSearch(t *testing.T) {
	for _, c := range []struct{ limit, hint, max, want int }{
		{4557, 2000, 16384, 4557}, {4557, 6000, 16384, 4557}, {4557, 4557, 16384, 4557}, {0, 300, 4096, 0},
		{-1, 300, 4096, -1}, {5000, 0, 4096, 4096}, {774, 778, 4096, 774}, {2867, 4557, 16384, 2867},
	} {
		calls := 0
		got, n, err := search(func(n int) (bool, error) { calls++; return n <= c.limit, nil }, c.hint, c.max)
		if err != nil || got != c.want || n != calls {
			t.Errorf("limit %d hint %d: got %d (%d calls), want %d", c.limit, c.hint, got, n, c.want)
		}
		if calls > 30 {
			t.Errorf("limit %d hint %d: %d calls", c.limit, c.hint, calls)
		}
	}
}

func TestProbeFilesMatchProject(t *testing.T) {
	for _, name := range []string{"addon.gproj", "resourceDatabase.rdb"} {
		want, err := os.ReadFile("../../../RavensProbe/" + name)
		if err != nil {
			t.Skip("RavensProbe project not found:", err)
		}
		got, _ := probeFiles.ReadFile("probe/" + name)
		if !bytes.Equal(got, want) {
			t.Errorf("probe/%s differs from RavensProbe/%s: copy it again after Workbench changed it", name, name)
		}
	}
	gproj, _ := probeFiles.ReadFile("probe/addon.gproj")
	if !strings.Contains(string(gproj), probeGUID) {
		t.Errorf("addon.gproj lacks %s", probeGUID)
	}
}

func TestProbeScript(t *testing.T) {
	if s := probeScript(limitTypes, 2); !strings.Contains(s, "class RVN_P1\n{\n\tref array<ref RVN_P1> m;\n}\n") ||
		strings.Count(s, "{") != strings.Count(s, "}") {
		t.Errorf("types:\n%s", s)
	}
	if s := probeScript(limitStatics, 2); !strings.Contains(s, "\tstatic ref array<int> A1 = {1};\n") {
		t.Errorf("statics:\n%s", s)
	}
}

func TestProbeLog(t *testing.T) {
	loaded := "2026-12-06 17:58:35.391  ENGINE       : Loaded addons:\n" +
		"2026-12-06 17:58:35.391   ENGINE       : gproj: './addons/core/core.gproj' guid: '5614BBCCBB55ED1C'\n" +
		"2026-12-06 17:58:35.391   ENGINE       : gproj: '/x/RavensProbe/addon.gproj' guid: '6B0D0E38E04B6D22'\n" +
		"2026-12-06 17:58:35.400 RESOURCES    : next\n"
	if m := notLoaded(loaded, []string{"6B0D0E38E04B6D22", "6AF93E5B96F3017E"}); len(m) != 1 || m[0] != "6AF93E5B96F3017E" {
		t.Errorf("missing %v", m)
	}
	for text, want := range map[string]string{
		loaded: "",
		loaded + "2026-12-06 17:58:36.416  SCRIPT       : Module: Game; loaded 5728x files":      "ok",
		loaded + "2026-12-06 17:58:36.416  SCRIPT    (E): Can't compile \"Game\" script module!": "fail",
		loaded + "Function: '#InitGlobals'\n":                                                    "fail",
	} {
		if got := probeOutcome(text); got != want {
			t.Errorf("outcome %q, want %q", got, want)
		}
	}
}

func TestLimitsTable(t *testing.T) {
	runs := []*run{
		{label: "full-1", lim: &limits{Types: 2867, Statics: 778}},
		{label: "vanilla", lim: &limits{Types: 4557, Statics: 774}},
		{label: "without-A", target: "A", removed: []string{"A", "B"}, lim: &limits{Types: 4400, Statics: 774}},
		{label: "without-C", target: "C", removed: []string{"C"}, lim: &limits{Types: 2900, Statics: 790}},
		{label: "without-D", target: "D", removed: []string{"D"}, lim: &limits{Error: "boom"}},
	}
	var b strings.Builder
	limitsTable(&b, runs, map[string]string{"A": "DCO AI", "C": "Small", "D": "Broken"})
	out := b.String()
	for _, want := range []string{
		"free with all mods: 2867 of 4557 that vanilla leaves (the mods take +1690 (37%))",
		"free with all mods: 778 of 774 that vanilla leaves (the mods take -4 (-1%))",
		"DCO AI (+ 1 that need it)", "+1533 (34%)", "+12 (2%)",
		"Broken                                               not measured",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Index(out, "DCO AI") > strings.Index(out, "Small") {
		t.Errorf("not sorted by share:\n%s", out)
	}
}

func TestBuildReport(t *testing.T) {
	game := func(files, classes, kb int, c, l float64) run {
		return run{game: startupModule(files, classes, kb, c), loadMs: l, game1: "1.9.0.42", engine: "193598"}
	}
	f1, f2 := game(6238, 13586, 35474, 1300, 5200), game(6238, 13586, 35474, 1310, 5190)
	v := game(5779, 11215, 26091, 925, 4945)
	a := game(5833, 11334, 26601, 960, 5000)
	runs := []*run{
		{label: "full-1", game: f1.game, loadMs: f1.loadMs, game1: f1.game1, engine: f1.engine, lim: &limits{Types: 2867, Statics: 778}},
		{label: "vanilla", game: v.game, loadMs: v.loadMs, lim: &limits{Types: 4557, Statics: 774}},
		{label: "full-2", game: f2.game, loadMs: f2.loadMs},
		{label: "without-A", target: "A", removed: []string{"A", "B"}, game: a.game, loadMs: a.loadMs, lim: &limits{Types: 2946, Statics: 778}},
		{label: "without-C", target: "C", skipped: "the scenario comes from it"},
	}
	r := buildReport("{X}Missions/x.conf", runs, map[string]string{"A": "Remix", "B": "Kunar", "C": "Map"}, nil, nil)
	if r.Game != "1.9.0.42" || r.Engine != "193598" || r.Full == nil || r.Full.Limits.Types != 2867 ||
		r.Vanilla.Limits.Types != 4557 || len(r.Mods) != 2 {
		t.Fatalf("%+v", r)
	}
	m := r.Mods[0]
	if m.Name != "Remix" || len(m.With) != 1 || m.With[0] != "B" || m.Files != 405 || m.Limits == nil || m.Limits.Types != 79 {
		t.Errorf("mod %+v", m)
	}
	if r.Mods[1].Skipped == "" || r.Mods[1].Limits != nil {
		t.Errorf("skipped mod %+v", r.Mods[1])
	}
}

func startupModule(files, classes, kb int, compile float64) startup.Module {
	return startup.Module{Name: "Game", Files: files, Classes: classes, StaticKB: kb, CompileMs: compile}
}

func TestFailKind(t *testing.T) {
	for text, want := range map[string]string{
		"SCRIPT    (E): Too many instructions per function\nSCRIPT    (E): Can't compile \"Game\" script module!": "statics",
		"Reason: Unknown\nFunction: '#InitGlobals'\nApplication crashed!":                                         "types",
		"Unable to initialize the game":                                         "",
		"ENGINE    (E): Application crashed! Generated memory dump: /tmp/x.dmp": "types",
	} {
		if got := failKind(text); got != want {
			t.Errorf("failKind(%q) = %q, want %q", text, got, want)
		}
	}
}
