package report

import (
	"fmt"
	"strings"
	"testing"
)

func TestImpactWeighted(t *testing.T) {
	tests := []struct {
		name             string
		t33, t50, t100   float64
		ms, want         float64
		wantLevel, world float64
	}{
		{"smooth", 0, 0, 0, 60000, 0, ImpactNone, 1},
		{"28 FPS all minute", 60000, 0, 0, 60000, 0.25, ImpactSlight, 1},
		{"15 FPS all minute", 60000, 60000, 0, 60000, 0.6, ImpactClear, 1},
		{"overload", 60000, 60000, 60000, 60000, 1, ImpactSlow, 0.77},
		{"one 400 ms spike", 400, 400, 400, 60000, 400.0 / 60000, ImpactNone, 0.995},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := impactWeighted(tc.t33, tc.t50, tc.t100, tc.ms)
			if d := got - tc.want; d > 1e-9 || d < -1e-9 {
				t.Errorf("impact %v, want %v", got, tc.want)
			}
			if l := impactLevel(got, tc.world); l != int(tc.wantLevel) {
				t.Errorf("level %d, want %v", l, tc.wantLevel)
			}
		})
	}
}

// huginnMinutes builds a log with Huginn minute lines; slow marks the minutes in frames of 130 ms (world 0.77).
func huginnMinutes(withFields bool, slow ...int) string {
	txt := "2026-12-12 11:00:00.000 ENGINE       : CLI Params: -server x -logStats 10000 -logTime datetime -maxFPS 60\n" +
		"2026-12-12 11:00:00.100 SCRIPT       : HGN 1 start version=1.9.1\n"
	isSlow := map[int]bool{}
	for _, m := range slow {
		isSlow[m] = true
	}
	for m := 1; m <= 5; m++ {
		line := fmt.Sprintf("2026-12-12 11:%02d:00.000 SCRIPT       : HGN 1 min s=60 frames=3600 worst=20 n50=0 n100=0 hitches=0 self=1", m)
		fields := " t33=0 t50=0 t100=0 world=1.000 ai=40"
		if isSlow[m] {
			line = fmt.Sprintf("2026-12-12 11:%02d:00.000 SCRIPT       : HGN 1 min s=60 frames=460 worst=135 n50=460 n100=460 hitches=1 self=1", m)
			fields = " t33=60000 t50=60000 t100=60000 world=0.770 ai=130"
		}
		if withFields {
			line += fields
		}
		txt += line + "\n"
	}
	return txt
}

func TestImpactFindings(t *testing.T) {
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(huginnMinutes(true, 3))})
	if err != nil {
		t.Fatal(err)
	}
	got := texts(a.impactFindings())
	if len(got) != 2 {
		t.Fatalf("want game_slowed and player_impact, got %q", got)
	}
	for _, want := range []string{"slower than real time for 1 minute", "lowest game speed 77% in the minute to 11:03",
		"7.7 FPS against -maxFPS 60: the server was below its cap"} {
		if !strings.Contains(got[0], want) {
			t.Errorf("missing %q in %q", want, got[0])
		}
	}
	tl := a.Timeline()
	if tl.Impact == nil || len(tl.Impact.Spans) != 5 || tl.Impact.Estimated {
		t.Fatalf("impact %+v", tl.Impact)
	}
	if sp := tl.Impact.Spans[2]; sp.Level != ImpactSlow || sp.World != 0.77 || sp.AI != 130 || sp.Impact != 100 {
		t.Errorf("slow minute %+v", sp)
	}
	if sp := tl.Impact.Spans[0]; sp.Level != ImpactNone || sp.Impact != 0 {
		t.Errorf("smooth minute %+v", sp)
	}

	// older Huginn without the fields and no -logStats: no impact, no findings
	a, err = Analyse(Input{Name: "console.log", R: strings.NewReader(huginnMinutes(false, 3))})
	if err != nil {
		t.Fatal(err)
	}
	if f := a.impactFindings(); len(f) != 0 {
		t.Errorf("without fields: %q", texts(f))
	}
}

func TestImpactEstimated(t *testing.T) {
	txt := "2026-12-12 11:00:00.000 ENGINE       : CLI Params: -server x -logStats 10000 -logTime datetime -maxFPS 60\n"
	for i := 0; i < 8; i++ {
		avg := 16.7
		if i >= 4 {
			avg = 130
		}
		txt += fmt.Sprintf("2026-12-12 11:00:%02d.000 DEFAULT      : FPS: %.1f, frame time (avg: %.1f ms, min: 2.0 ms, max: %.1f ms, mean: %.1f ms, median: %.1f ms), Mem: 1000 kB, Player: 1, AI: 5, AIChar: 4, Veh: 0 (0), Proj (S: 0, M: 0, G: 0 | 0), Streaming(Dynam: 90, Static: 7000, Disabled: 2 | New: 0, Del: 0, Bump: 0)\n",
			10*i, 1000/avg, avg, avg+5, avg, avg)
	}
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(txt)})
	if err != nil {
		t.Fatal(err)
	}
	sps := a.impactSpans()
	if len(sps) != 7 || !sps[0].Estimated {
		t.Fatalf("spans %+v", sps)
	}
	if sps[0].Level != ImpactNone || sps[6].Level != ImpactSlow {
		t.Errorf("levels %d and %d", sps[0].Level, sps[6].Level)
	}
	got := texts(a.impactFindings())
	if len(got) == 0 || !strings.Contains(got[0], "estimated from the -logStats averages") {
		t.Errorf("findings %q", got)
	}
}

func TestClientLog(t *testing.T) {
	txt := "2026-12-12 02:17:11.000 ENGINE       : CLI Params: -exe ArmaReforgerSteam.exe -addonsDir Z:/x/addons -addons 6B0B5C75E278A8F2 -client 10.13.24.50:2005\n"
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(txt)})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, f := range a.Findings().Findings {
		ids = append(ids, f.ID)
	}
	all := strings.Join(ids, " ")
	if !strings.Contains(all, "client_log") {
		t.Errorf("no client_log in %s", all)
	}
	for _, not := range []string{"max_fps_missing", "logstats_missing", "no_huginn"} {
		if strings.Contains(all, not) {
			t.Errorf("%s in a client log: %s", not, all)
		}
	}
	// a server stays a server
	for _, cli := range []string{"-server x -logStats 10000", "-exe ArmaReforgerServer -server x"} {
		a, _ := Analyse(Input{Name: "console.log", R: strings.NewReader("2026-12-12 02:17:11.000 ENGINE       : CLI Params: " + cli + "\n")})
		if a.s.isClient() {
			t.Errorf("%q taken for a client", cli)
		}
	}
}
