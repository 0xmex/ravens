package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// clientsLog: three joins, two reporting players. Player 3 stutters at 20:02 (server smooth) and 20:04 (server hitch
// minute), player 5 stays smooth but slow; one refused report.
func clientsLog() string {
	return "Log /p/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n" +
		"2026-12-06 20:00:00.000 SCRIPT       : HGN 1 start version=1.9.0\n" +
		"2026-12-06 20:00:00.000 SCRIPT       : HGN 1 config file=read hitches=1 census=1 censusMinutes=5 events=1 eventMods=1 clients=1\n" +
		"2026-12-06 20:00:10.000 SCRIPT       : HGN 1 player id=3 plat=STEAM\n" +
		"2026-12-06 20:00:20.000 SCRIPT       : HGN 1 player id=4 plat=XBOX\n" +
		"2026-12-06 20:00:30.000 SCRIPT       : HGN 1 player id=5 plat=STEAM\n" +
		"2026-12-06 20:01:00.000 SCRIPT       : HGN 1 min s=60 frames=3600 worst=20 n50=0 n100=0 hitches=0 self=0\n" +
		"2026-12-06 20:01:30.000 SCRIPT       : HGN 1 client id=3 plat=STEAM s=60 frames=3600 worst=30 n50=0 n100=0 low=55 mem=6000\n" +
		"2026-12-06 20:01:40.000 SCRIPT       : HGN 1 client id=5 plat=STEAM s=60 frames=1500 worst=60 n50=3 n100=0 low=20\n" +
		"2026-12-06 20:02:00.000 SCRIPT       : HGN 1 min s=60 frames=3600 worst=20 n50=0 n100=0 hitches=0 self=0\n" +
		"2026-12-06 20:02:30.000 SCRIPT       : HGN 1 client id=3 plat=STEAM s=60 frames=3300 worst=250 n50=4 n100=2 low=30 mem=6100\n" +
		"2026-12-06 20:02:40.000 SCRIPT       : HGN 1 client id=5 plat=STEAM s=60 frames=1560 worst=70 n50=2 n100=0 low=22 drop=1\n" +
		"2026-12-06 20:03:00.000 SCRIPT       : HGN 1 min s=60 frames=3600 worst=20 n50=0 n100=0 hitches=0 self=0\n" +
		"2026-12-06 20:03:30.000 SCRIPT       : HGN 1 client id=3 plat=STEAM s=60 frames=3200 worst=180 n50=3 n100=1 low=28\n" +
		"2026-12-06 20:03:50.000 SCRIPT       : HGN 1 hitch delay=5000 ms=300 n=1 base=16.7 players=3 ai=10 worst=18,300,18 frames=60,40,60\n" +
		"2026-12-06 20:04:00.000 SCRIPT       : HGN 1 min s=60 frames=3500 worst=300 n50=2 n100=1 hitches=1 self=0\n" +
		"2026-12-06 20:04:30.000 SCRIPT       : HGN 1 client id=3 plat=STEAM s=60 frames=3400 worst=220 n50=2 n100=1 low=31\n" +
		"2026-12-06 20:05:00.000 SCRIPT       : HGN 1 stop s=300 frames=17900 worst=300\n"
}

func TestAlias(t *testing.T) {
	for i, want := range map[int]string{0: "player A", 25: "player Z", 26: "player AA", 27: "player AB", 701: "player ZZ", 702: "player AAA"} {
		if got := alias(i); got != want {
			t.Errorf("alias(%d) = %q, want %q", i, got, want)
		}
	}
}

func TestClientsSection(t *testing.T) {
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(clientsLog())})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := a.Text(&out); err != nil {
		t.Fatal(err)
	}
	txt := out.String()
	for _, want := range []string{
		"CLIENTS (Huginn, opt-in)",
		"joins        3 joins: 2 STEAM, 1 XBOX",
		"reporting    2 players, 6 minutes",
		"PC (Steam)   2 players, 6 min, FPS median 54.2, stutter 3 min (2 with the server smooth), below 30 FPS 2 min",
		"    player A    4 min  FPS median  55.8, slowest minute  53.3, slowest second 28  worst frame 250 ms  memory 6100 MB",
		"stutter in 3 minutes, 2 of them while the server ran smoothly",
		"    player B    2 min  FPS median  25.5",
		"the server refused 1 client report (",
		"clients stuttered while the server ran smoothly (player A 2 of 4 minutes)",
		"clients below 30 FPS most of the time (player B 26 FPS)",
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q in:\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "id=") || strings.Contains(txt, "player 3") || strings.Contains(txt, "player 5") {
		t.Errorf("player IDs leak into the report:\n%s", txt)
	}

	var f Findings
	var buf bytes.Buffer
	if err := a.JSON(&buf); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(buf.Bytes(), &f); err != nil {
		t.Fatal(err)
	}
	if f.Clients == nil || len(f.Clients.Players) != 2 || f.Clients.Players[0].ServerSmooth != 2 || f.Clients.Refused != 1 ||
		f.Clients.Joins["STEAM"] != 2 {
		t.Errorf("clients block: %+v", f.Clients)
	}
	ids := map[string]bool{}
	for _, x := range f.Findings {
		ids[x.ID] = true
	}
	for _, id := range []string{"client_lag", "client_low_fps", "client_reports_refused"} {
		if !ids[id] {
			t.Errorf("finding %s missing: %v", id, ids)
		}
	}

	tl := a.Timeline()
	series := map[string]int{}
	for _, s := range tl.Series {
		series[s.ID] = len(s.Points)
	}
	if series["client_A"] != 4 || series["client_B"] != 2 {
		t.Errorf("series: %v", series)
	}
	n := 0
	for _, e := range tl.Events {
		if e.Kind == "client" {
			n++
		}
	}
	if n != 3 {
		t.Errorf("%d client events, want 3", n)
	}
}

func TestClientsOff(t *testing.T) {
	log := "Log /p/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n" +
		"2026-12-06 20:00:00.000 SCRIPT       : HGN 1 start version=1.9.0\n" +
		"2026-12-06 20:00:00.000 SCRIPT       : HGN 1 config file=read hitches=1 census=1 censusMinutes=5 events=1 eventMods=1 clients=0\n" +
		"2026-12-06 20:00:10.000 SCRIPT       : HGN 1 player id=3 plat=PSN\n"
	var out bytes.Buffer
	if err := Run(Input{Name: "console.log", R: strings.NewReader(log)}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"switched off: clients", "joins        1 join: 1 PSN", "the server ignores client reports"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

// consoleLog: two PC players smooth, two Xbox players slow and stuttering while the server runs smoothly.
func consoleLog() string {
	var b strings.Builder
	b.WriteString("Log /p/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n")
	b.WriteString("2026-12-06 20:00:00.000 SCRIPT       : HGN 1 start version=1.9.0\n")
	for m := 1; m <= 6; m++ {
		ts := fmt.Sprintf("2026-12-06 20:%02d", m)
		b.WriteString(ts + ":00.000 SCRIPT       : HGN 1 min s=60 frames=3600 worst=20 n50=0 n100=0 hitches=0 self=0\n")
		b.WriteString(ts + ":10.000 SCRIPT       : HGN 1 client id=1 plat=STEAM s=60 frames=5400 worst=30 n50=0 n100=0 low=80\n")
		b.WriteString(ts + ":20.000 SCRIPT       : HGN 1 client id=2 plat=STEAM s=60 frames=4200 worst=40 n50=0 n100=0 low=60\n")
		b.WriteString(ts + ":30.000 SCRIPT       : HGN 1 client id=3 plat=XBOX s=60 frames=1500 worst=180 n50=6 n100=2 low=12\n")
		b.WriteString(ts + ":40.000 SCRIPT       : HGN 1 client id=4 plat=XBOX s=60 frames=1700 worst=90 n50=3 n100=0 low=18\n")
	}
	return b.String()
}

func TestClientsByPlatform(t *testing.T) {
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(consoleLog())})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := a.Text(&out); err != nil {
		t.Fatal(err)
	}
	txt := out.String()
	for _, want := range []string{
		"PC/console   PC: FPS median 80.0, 0% of 12 minutes bad; consoles: FPS median 26.7, 100% of 12 minutes bad",
		"PC (Steam)   2 players, 12 min",
		"Xbox         2 players, 12 min, FPS median 26.7, stutter 6 min (6 with the server smooth), below 30 FPS 12 min",
		"console players struggle, PC players much less: 100% of 12 console minutes against 0% of 12 PC minutes",
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q in:\n%s", want, txt)
		}
	}
	if strings.Index(txt, "PC (Steam)") > strings.Index(txt, "Xbox  ") {
		t.Errorf("PC should come before the consoles:\n%s", txt)
	}
	f := a.Findings()
	if f.Clients.Groups["console"].BadPercent != 100 || f.Clients.Groups["pc"].BadPercent != 0 ||
		f.Clients.Platforms["XBOX"].Players != 2 {
		t.Errorf("groups %+v platforms %+v", f.Clients.Groups, f.Clients.Platforms)
	}
}
