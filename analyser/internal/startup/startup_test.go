package startup

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/0xmex/ravens/analyser/internal/logfile"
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
