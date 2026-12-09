package logmsg

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logfile"
	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
)

const sample = `2026-12-06 20:00:00.000 SCRIPT    (W): @"Scripts/Game/UI/Backend/CareerBackend.c,787": 'RoomID' is obsolete
2026-12-06 20:00:00.100 SCRIPT    (W): @"Scripts/Game/Demo/DemoThing.c,12": Variable 'x' is not used
2026-12-06 20:00:01.000 DEFAULT   (E): Unknown class 'SCR_AvailableActionContext' at offset 1234(0x4d2)
2026-12-06 20:00:01.001 DEFAULT   (E): Unknown class 'SCR_AvailableActionContext' at offset 99(0x63)
2026-12-06 20:00:01.500 PROFILING    : Entities load took: 150.0 ms
2026-12-06 20:00:01.600  WORLD        : WORLD        : CreateEntities
2026-12-06 20:00:02.000 PROFILING    : Game::LoadEntities took: 4221.999000 ms
2026-12-06 20:00:03.000 NETWORK      : ### Creating player: PlayerId=1, Name=Some Player
2026-12-06 20:00:03.100 NETWORK      : ### Updating player: PlayerId=1, Name=Some Player, rplIdentity=0x00000000, IdentityId=0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0
2026-12-06 20:00:04.000 SCRIPT       : INFO: Faction: player Some Player (playerID = 1 | UUID = ) has joined faction #AR-Faction_US (US)
2026-12-06 20:00:05.000 WORLD        : UpdateEntities
2026-12-06 20:00:05.000  WORLD        : Frame
2026-12-06 20:00:05.000   SCRIPT    (E): Virtual Machine Exception

Reason: NULL pointer to instance. Variable 'stats'

Class:      'DEMO_Panel'
Function: 'GetValue'
Stack trace:
Scripts/Game/UI/HUD/SCR_InfoDisplayExtended.c:578 Function UpdateValues
Scripts/Game/Demo/DemoPanel.c:8 Function GetValue
2026-12-06 20:01:05.000   SCRIPT    (E): Virtual Machine Exception

Reason: NULL pointer to instance. Variable 'stats'

Class:      'DEMO_Panel'
Function: 'GetValue'
Stack trace:
Scripts/Game/UI/HUD/SCR_InfoDisplayExtended.c:578 Function UpdateValues
Scripts/Game/Demo/DemoPanel.c:8 Function GetValue
2026-12-06 20:02:00.000 DEFAULT      : FPS: 59.0, frame time (avg: 16.9 ms, min: 2.0 ms, max: 20.0 ms, mean: 16.9 ms, median: 16.8 ms), Mem: 1000 kB, Player: 1, AI: 0, AIChar: 0, Veh: 0 (0), Proj (S: 0, M: 0, G: 0 | 0), Streaming(Dynam: 900, Static: 7000, Disabled: 20 | New: 0, Del: 0, Bump: 0)
2026-12-06 20:02:00.000 SCRIPT       : HGN 1 min s=60 frames=3590 worst=20 n50=0 n100=0 hitches=0 self=0
2026-12-06 20:10:00.000 SCRIPT    (W): @"Scripts/Game/Demo/DemoThing.c,40": Variable 'y' is not used
2026-12-06 20:10:01.000 RESOURCES (E): Wrong GUID/name for resource @"{4B03F4C35C65EEE8}Art/Loading.edds" in property "m_sIcon"
2026-12-06 20:10:02.000 RESOURCES (E): Failed to load '$OtherMod:Missions/Thing.conf'
`

func collect(t *testing.T, text string, ix *modpkg.Index) Summary {
	t.Helper()
	r := logfile.NewReader(strings.NewReader(text))
	c := NewCollector()
	for {
		e, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		c.Add(e)
	}
	return c.Summarize(ix)
}

func find(s Summary, sub string) *Group {
	for _, g := range s.Groups {
		if strings.Contains(g.Key, sub) {
			return g
		}
	}
	return nil
}

func TestGroups(t *testing.T) {
	ix := modpkg.NewIndex([]modpkg.Package{
		{ID: "DemoMod", Files: []string{"scripts/Game/Demo/DemoThing.c", "scripts/Game/Demo/DemoPanel.c", "Art/Loading.edds"}},
		{ID: "OtherMod", Files: []string{"Missions/Other.conf"}},
	})
	s := collect(t, sample, ix)

	if s.Boundary != 7 {
		t.Errorf("boundary %d, want line 7", s.Boundary)
	}
	u := find(s, "Unknown class 'SCR_AvailableActionContext' at offset N(N)")
	if u == nil || u.Startup != 2 || u.Running != 0 || u.Mod != "unknown" {
		t.Errorf("unknown class group %+v", u)
	}
	x := find(s, "exception: NULL pointer to instance. Variable 'stats' in DEMO_Panel.GetValue")
	if x == nil || x.Running != 2 || !x.Exception || x.Mod != "DemoMod" || x.Via != "stack" || len(x.Paths) != 2 {
		t.Fatalf("exception group %+v", x)
	}
	if !strings.Contains(x.Example, "Reason: NULL pointer") {
		t.Errorf("example %q", x.Example)
	}
	w := find(s, "Variable 'x' is not used")
	if w == nil || w.Mod != "DemoMod" || w.Via != "path" || w.Startup != 1 {
		t.Errorf("warning group %+v", w)
	}
	v := find(s, "'RoomID' is obsolete")
	if v == nil || v.Mod != "vanilla" {
		t.Errorf("vanilla group %+v", v)
	}
	for _, g := range s.Groups {
		if g.Key == "UpdateEntities" || g.Key == "Frame" || strings.Contains(g.Key, "CreateEntities") || strings.HasPrefix(g.Key, "FPS:") || strings.HasPrefix(g.Key, "HGN ") {
			t.Errorf("context, stats or Huginn line counted: %q", g.Key)
		}
	}
	if s.Running.Exceptions != 2 || s.Startup.Errors != 2 || s.Startup.Warnings != 2 || s.Running.Warnings != 1 || s.Running.Errors != 2 {
		t.Errorf("counts startup %+v running %+v", s.Startup, s.Running)
	}
	if pm := s.PerMod["DemoMod"]; pm.Exceptions != 2 || pm.Warnings != 1 {
		t.Errorf("per mod %+v", s.PerMod)
	}
	if len(s.Players) != 1 || s.Players[0] != "Some Player" || len(s.IdentityIDs) != 1 {
		t.Errorf("players %q ids %q", s.Players, s.IdentityIDs)
	}
	if r := find(s, "Art/Loading.edds"); r == nil || r.Mod != "DemoMod" || r.Via != "resource" {
		t.Errorf("resource group %+v", r)
	}
	if r := find(s, "$OtherMod:"); r == nil || r.Mod != "OtherMod" || r.Via != "addon" {
		t.Errorf("addon prefix group %+v", r)
	}
	if s.RunningFor != 10*time.Minute {
		t.Errorf("running for %v", s.RunningFor)
	}
	if s.Groups[0] != x {
		t.Errorf("first group %q, want the exception (most messages while running)", s.Groups[0].Key)
	}
}

func TestWithoutIndex(t *testing.T) {
	s := collect(t, sample, nil)
	if s.ModsKnown {
		t.Error("ModsKnown without packages")
	}
	for _, g := range s.Groups {
		if g.Mod != "unknown" {
			t.Errorf("%q attributed to %q without packages", g.Key, g.Mod)
		}
	}
}

func TestLoadingAndTags(t *testing.T) {
	log := `2026-12-06 20:00:00.000 PROFILING    : Game::LoadEntities took: 10.0 ms
2026-12-06 20:00:01.000                     RESOURCES    : GetResourceObject @"{80CC0413DDBDFCB9}Configs/ControlHints/AvailableActions.conf"
2026-12-06 20:00:01.000                      DEFAULT      : Config load @"{80CC0413DDBDFCB9}Configs/ControlHints/AvailableActions.conf"
2026-12-06 20:00:01.000                       DEFAULT   (E): Unknown class 'SCR_AvailableActionContext' at offset 351(0x15f)
` + strings.Repeat("2026-12-06 20:00:01.000                       DEFAULT   (E): Unknown class 'SCR_AvailableActionContext' at offset 612(0x264)\n", 45) +
		`2026-12-06 20:00:01.000 INPUT     (E): InputManager: unknown key ''
2026-12-06 20:00:02.000 RESOURCES    : GetResourceObject @"{4DB50A34EA3488F8}Assets/Jacket/Fliska.xob"
2026-12-06 20:00:02.000 RESOURCES (E): Failed to open
2026-12-06 20:00:02.000 RESOURCES    : GetResourceObject @"{69333C4BF3D461DB}Prefabs/Ochki/Chehol.et"
2026-12-06 20:00:02.000 RESOURCES (E): Failed to open
2026-12-06 20:00:09.000 WEAPON    (W): Weapon attachment already set !!!
2026-12-06 20:00:10.000 SCRIPT       : [MCF] editor target: no MCF_Task_BoardComponent anywhere on ''
2026-12-06 20:00:11.000 SCRIPT       : [Lone] hello
`
	ix := modpkg.NewIndex([]modpkg.Package{
		{ID: "MCF_Core", GUID: "C000000000000001", Files: []string{"Configs/ControlHints/AvailableActions.conf", "scripts/Game/MCF_Map.c"},
			Scripts: []string{"scripts/Game/MCF_Map.c"}},
		{ID: "MCF_Intel", GUID: "C000000000000002", Deps: []modpkg.Dep{{GUID: "C000000000000001"}},
			Files: []string{"scripts/Game/MCF_Intel_Source.c"}, Scripts: []string{"scripts/Game/MCF_Intel_Source.c"}},
		{ID: "Other", GUID: "C000000000000003", Files: []string{"Configs/ControlHints/AvailableActions.conf"}},
	})
	s := collect(t, log, ix)

	u := find(s, "SCR_AvailableActionContext")
	if u == nil || u.Running != 46 || u.LoadCounts["configs/controlhints/availableactions.conf"][1] != 46 {
		t.Fatalf("a run of 46 errors after one context line: %+v", u)
	}
	if u.Mod != "unknown" || len(u.LoadingBy) != 2 {
		t.Errorf("two mods ship the file: mod %q by %q", u.Mod, u.LoadingBy)
	}
	if in := find(s, "InputManager"); in == nil || len(in.Loading) != 0 {
		t.Errorf("INPUT message tied to a file: %+v", in)
	}
	f := find(s, "Failed to open")
	if f == nil || len(f.LoadCounts) != 2 || f.LoadCounts["assets/jacket/fliska.xob"][1] != 1 {
		t.Errorf("Failed to open per file: %+v", f)
	}
	if w := find(s, "Weapon attachment"); w == nil || len(w.Loading) != 0 {
		t.Errorf("message seconds after the context line tied to it: %+v", w)
	}
	if m := find(s, "[MCF] editor target"); m == nil || m.Tag != "MCF" || m.Mod != "MCF_Core" || m.Via != "tag" {
		t.Errorf("tag of two related mods goes to their base: %+v", m)
	}
	if l := find(s, "[Lone]"); l == nil || l.Mod != "unknown" {
		t.Errorf("tag without a mod: %+v", l)
	}
}

// A file in no mod is put on the mod whose prefab named it: the last prefab or config loaded before (7 December
// 2026, ArsArmaBelt.xob named by RussianArmedForces-Core's belt prefab), not a file loaded next to it.
func TestReferrer(t *testing.T) {
	log := `2026-12-06 20:00:00.000 PROFILING    : Game::LoadEntities took: 10.0 ms
2026-12-06 20:00:01.000    RESOURCES    : GetResourceObject @"{F8F09F654F2C1124}Prefabs/EMR/Belt_EMR.et"
2026-12-06 20:00:01.000     WORLD        : Entity prefab load @"{F8F09F654F2C1124}Prefabs/EMR/Belt_EMR.et"
2026-12-06 20:00:01.000    RESOURCES    : GetResourceObject @"{1111111111111111}Assets/EMR/Belt_EMR.xob"
2026-12-06 20:00:01.000      RESOURCES (E): Wrong GUID/name for resource @"{FEEDE4CB369CA3D3}Assets/Warbalt/ArsArmaBelt.xob" in property "PreviewModel"
2026-12-06 20:00:01.000    RESOURCES    : GetResourceObject @"{FEEDE4CB369CA3D3}Assets/Warbalt/ArsArmaBelt.xob"
2026-12-06 20:00:01.000     RESOURCES (E): Failed to open
2026-12-06 20:00:05.000    RESOURCES    : GetResourceObject @"{4DB50A34EA3488F8}Assets/Jacket/Fliska.xob"
2026-12-06 20:00:05.000     RESOURCES (E): Failed to open
`
	ix := modpkg.NewIndex([]modpkg.Package{
		{ID: "RussianForces", GUID: "C000000000000001", Files: []string{"Prefabs/EMR/Belt_EMR.et", "Assets/EMR/Belt_EMR.xob"}},
	})
	s := collect(t, log, ix)
	f := find(s, "Failed to open")
	if f == nil {
		t.Fatal("no group")
	}
	if got := f.LoadRefs["assets/warbalt/arsarmabelt.xob"]; got != "Prefabs/EMR/Belt_EMR.et" {
		t.Errorf("referrer of the missing model: %q (not the model loaded next to it)", got)
	}
	if got := f.LoadRefs["assets/jacket/fliska.xob"]; got != "" {
		t.Errorf("a file loaded 4 s after any prefab has no referrer: %q", got)
	}
	if f.Mod != "RussianForces" || f.Via != "referrer" {
		t.Errorf("Failed to open: mod %q via %q", f.Mod, f.Via)
	}
	w := find(s, "Wrong GUID/name")
	if w == nil || w.Mod != "RussianForces" || w.Via != "referrer" {
		t.Errorf("Wrong GUID/name: %+v", w)
	}
}

// A prefab that several mods change names a missing file: none of them is blamed, any could hold the reference
// (7 December 2026, Character_USSR_BaseLoadout.et in 4 mods). Numbers in a resource path stay.
func TestReferrerShared(t *testing.T) {
	log := `2026-12-06 20:00:00.000 PROFILING    : Game::LoadEntities took: 10.0 ms
2026-12-06 20:00:01.000     WORLD        : Entity prefab load @"{3ECA3A935BC069B9}Prefabs/Characters/BaseLoadout.et"
2026-12-06 20:00:01.000      RESOURCES (E): Wrong GUID/name for resource @"{719F264A65BF217A}Prefabs/Ratnik/Helmet_6B47_Close.et" in property "Prefab"
`
	ix := modpkg.NewIndex([]modpkg.Package{
		{ID: "A", GUID: "C000000000000001", Files: []string{"Prefabs/Characters/BaseLoadout.et"}},
		{ID: "B", GUID: "C000000000000002", Files: []string{"Prefabs/Characters/BaseLoadout.et"}},
	})
	s := collect(t, log, ix)
	w := find(s, "Wrong GUID/name")
	if w == nil || w.Mod != "unknown" {
		t.Errorf("shared referrer blamed: %+v", w)
	}
	if !strings.Contains(w.Key, "Helmet_6B47_Close.et") {
		t.Errorf("numbers in the path normalized: %q", w.Key)
	}
}

// A packed mod has no string table source (.st): the engine says so for each one at every start, which is no error
// of the mod (9 December 2026, 37 on a live server, Huginn's among them). Other wrong GUIDs stay.
func TestStringTableSourceSkipped(t *testing.T) {
	log := `2026-12-09 00:09:20.000 RESOURCES (E): Wrong GUID/name for resource @"{6B52600F5E1C75EF}Language/hgn_localization.st" in property "StringTableSource"
2026-12-09 00:09:21.000 RESOURCES (E): Wrong GUID/name for resource @"{6A58ADD30913F600}Configs/Systems/RallySystems.conf" in property "SystemsConfig"
`
	s := collect(t, log, nil)
	if find(s, "hgn_localization.st") != nil {
		t.Error("the string table source of a packed mod is reported")
	}
	if find(s, "RallySystems.conf") == nil {
		t.Error("another wrong GUID is gone too")
	}
}
