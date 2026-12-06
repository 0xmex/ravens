package logmsg

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/0xmex/ravens/analyser/internal/logfile"
	"github.com/0xmex/ravens/analyser/internal/modpkg"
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
