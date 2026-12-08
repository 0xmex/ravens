package startup

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logfile"
)

func collect(t *testing.T, text string) Summary {
	t.Helper()
	var c Collector
	r := logfile.NewReader(strings.NewReader(text))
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
	return c.Summary()
}

const startLog = `2026-12-06 20:00:00.000 ENGINE       : Initializing engine
2026-12-06 20:00:00.500  SCRIPT       : Module: Game; loaded 6189x files; 13475x classes; used 35255K of static memory; defines: "X"; CRC32: 1
2026-12-06 20:00:00.600 PROFILING    : Compiling Game scripts took: 1360.541000 ms
2026-12-06 20:00:30.600 RESOURCES    : Loading mod data
2026-12-06 20:00:31.000 PROFILING    : Entities load took: 443.996000 ms
2026-12-06 20:00:33.000    PROFILING    : Wait for preloading data took: 397.171000 ms
2026-12-06 20:00:34.000   PROFILING    : CreateEntities took: 3350.513000 ms
2026-12-06 20:00:34.000  PROFILING    : CreateEntities took: 3350.522000 ms
2026-12-06 20:00:34.010 PROFILING    : Game::LoadEntities took: 3363.853000 ms
2026-12-06 20:00:34.500 NETWORK      : Starting RPL server, listening on address 0.0.0.0:2001, fastValidation=false
2026-12-06 20:10:00.000 PROFILING    : Settings changed took: 0.196000 ms
`

func TestStartup(t *testing.T) {
	s := collect(t, startLog)
	if s.Seconds() != 34.5 || s.ReadyLine != 10 || s.Failed != "" {
		t.Errorf("ready %v line %d failed %q", s.Seconds(), s.ReadyLine, s.Failed)
	}
	if len(s.Modules) != 1 || s.Modules[0] != (Module{"Game", 6189, 13475, 35255, 1360.541}) {
		t.Errorf("modules %+v", s.Modules)
	}
	var names []string
	for _, p := range s.Phases {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "Compiling Game scripts,Entities load,Wait for preloading data,CreateEntities,Game::LoadEntities" {
		t.Errorf("phases %v", names)
	}
	if p := s.Phases[3]; p.Depth != 1 || p.Line != 8 {
		t.Errorf("outer CreateEntities %+v", p)
	}
	if len(s.Gaps) != 2 || s.Gaps[0].Dur != 30*time.Second || s.Gaps[0].AfterLine != 3 || s.Gaps[1].AfterLine != 5 {
		t.Errorf("gaps %+v", s.Gaps)
	}
}

func TestStartupFailed(t *testing.T) {
	s := collect(t, `2026-12-06 20:00:00.000 ENGINE       : Initializing engine
2026-12-06 20:00:05.000 PROFILING    : Game::LoadEntities took: 4233.521000 ms
2026-12-06 20:00:05.100 NETWORK   (E): Unable to start replication (world 'x')
2026-12-06 20:00:05.200 ENGINE    (E): Unable to initialize the game
`)
	if s.ReadyLine != 0 || s.Seconds() != 0 || s.Failed != "Unable to start replication (world 'x'); Unable to initialize the game" {
		t.Errorf("%+v", s)
	}
}

func TestStartupWithoutRPL(t *testing.T) {
	s := collect(t, `2026-12-06 20:00:00.000 ENGINE       : Initializing engine
2026-12-06 20:00:05.000 PROFILING    : Game::LoadEntities took: 4233.521000 ms
`)
	if s.Seconds() != 5 || s.ReadyLine != 2 {
		t.Errorf("%+v", s)
	}
}

func TestStartupReload(t *testing.T) {
	s := collect(t, `2026-12-06 20:00:00.000  SCRIPT       : Module: GameLib; loaded 512x files; 664x classes; used 700K of static memory; defines: "X"
2026-12-06 20:00:00.100  SCRIPT       : Module: Game; loaded 5728x files; 11099x classes; used 25846K of static memory; defines: "X"
2026-12-06 20:00:00.200 PROFILING    : Compiling Game scripts took: 900.0 ms
2026-12-06 20:00:08.000 ENGINE       : Game destroyed.
2026-12-06 20:00:08.100  SCRIPT       : Module: GameLib; loaded 512x files; 664x classes; used 700K of static memory; defines: "X"
2026-12-06 20:00:09.000  SCRIPT       : Module: Game; loaded 6184x files; 13471x classes; used 35218K of static memory; defines: "X"
2026-12-06 20:00:09.100 PROFILING    : Compiling Game scripts took: 1300.0 ms
2026-12-06 20:00:12.000 NETWORK      : Starting RPL server, listening on address 0.0.0.0:2001, fastValidation=false
`)
	if len(s.Modules) != 2 || s.Modules[1].Files != 6184 || len(s.Phases) != 1 || s.Phases[0].Ms != 1300 || s.Seconds() != 12 {
		t.Errorf("%+v", s)
	}
}

func TestStartupCompileError(t *testing.T) {
	s := collect(t, `2026-12-06 20:00:00.000  SCRIPT    (E): @"Scripts/Game/X/Zones.c,562": Overloaded function 'SpawnOneWave' not compatible
2026-12-06 20:00:00.100  SCRIPT    (E): Can't compile "Game" script module!
2026-12-06 20:00:00.200 ENGINE    (E): Cannot create game!
2026-12-06 20:00:00.300 ENGINE    (E): Addon loading failed {A,B}
2026-12-06 20:00:01.000 ENGINE    (E): Unable to initialize the game
`)
	want := `@"Scripts/Game/X/Zones.c,562": Overloaded function 'SpawnOneWave' not compatible (Can't compile "Game" script module!); Unable to initialize the game`
	if s.Failed != want {
		t.Errorf("failed %q", s.Failed)
	}
}

func TestStartupInitBudget(t *testing.T) {
	s := collect(t, `2026-12-06 20:00:00.000  SCRIPT    (E): @"Scripts/Game/Mod/Big.c,10": Too many instructions per function
2026-12-06 20:00:00.000  SCRIPT    (E): @"Scripts/Game/Mod/Big.c,10": Incompatible parameter 'A1'
2026-12-06 20:00:00.000  SCRIPT    (E): @"Scripts/Game/UI/Menu/SCR_FeedbackDialogUI.c,44": Too many instructions per function
2026-12-06 20:00:00.000  SCRIPT    (E): @"Scripts/Game/UI/Menu/SCR_FeedbackDialogUI.c,44": Incompatible parameter 'X'
2026-12-06 20:00:00.100  SCRIPT    (E): Can't compile "Game" script module!
2026-12-06 20:00:01.000 ENGINE    (E): Unable to initialize the game
`)
	want := `script init budget exceeded, 2 static initializers did not fit (Can't compile "Game" script module!); Unable to initialize the game`
	if s.Failed != want || s.InitOverflow != 2 || s.InitOverflowLine != 1 {
		t.Errorf("failed %q, overflow %d at line %d", s.Failed, s.InitOverflow, s.InitOverflowLine)
	}
}

func TestStartupInitGlobalsCrash(t *testing.T) {
	s := collect(t, `2026-12-06 20:00:00.000  SCRIPT    (W): @"Scripts/Game/X.c,1": 'Y' is obsolete
2026-12-06 20:00:00.100  SCRIPT    (E): Virtual Machine Exception

Reason: NULL pointer to instance

Function: '#InitGlobals'
Stack trace:
Scripts/Game/Mod/Probe.c:1864 Function #InitGlobals
2026-12-06 20:00:00.200  ENGINE    (E): Application crashed! Generated memory dump: /tmp/x.dmp
`)
	want := "script limit for functions and generic types exceeded, exception in #InitGlobals (NULL pointer to instance); Application crashed!"
	if s.Failed != want || s.InitGlobals != 2 {
		t.Errorf("failed %q, line %d", s.Failed, s.InitGlobals)
	}
}

func TestStartupCrash(t *testing.T) {
	s := collect(t, "2026-12-06 20:00:00.200  ENGINE    (E): Application crashed! Generated memory dump: /tmp/x.dmp\n")
	if s.Failed != "Application crashed!" || s.InitGlobals != 0 {
		t.Errorf("failed %q", s.Failed)
	}
}
