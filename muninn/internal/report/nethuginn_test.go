package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// netLog: four players over ten minutes. Player 4 (Xbox) loses packets in many seconds, player 3 reports loss on
// its way up (client probe), four seconds in which most players spiked at once, one of them next to a hitch.
func netLog() string {
	var b strings.Builder
	b.WriteString("Log /p/console.log started at 2026-12-07 20:00:00 (2026-12-07 19:00:00 UTC)\n" +
		"2026-12-07 20:00:00.000 SCRIPT       : HGN 1 start version=0.11.10\n" +
		"2026-12-07 20:00:00.000 SCRIPT       : HGN 1 config file=read hitches=1 census=1 censusMinutes=5 events=1 eventMods=1 clients=1 net=1\n" +
		"2026-12-07 20:00:05.000 SCRIPT       : HGN 1 player id=3 plat=STEAM\n" +
		"2026-12-07 20:00:06.000 SCRIPT       : HGN 1 player id=4 plat=XBOX\n" +
		"2026-12-07 20:00:07.000 SCRIPT       : HGN 1 player id=5 plat=PSN\n" +
		"2026-12-07 20:00:08.000 SCRIPT       : HGN 1 player id=6 plat=STEAM\n")
	for m := 1; m <= 10; m++ {
		ts := "2026-12-07 20:" + pad2(m) + ":00.000 SCRIPT       : HGN 1 "
		b.WriteString(ts + "min s=60 frames=3600 worst=20 n50=0 n100=0 hitches=0 self=0\n")
		b.WriteString(ts + "net id=3 s=60 rtt=25 rttmax=40 loss=0.1 lossmax=3 lossy=0 spikes=0\n")
		b.WriteString(ts + "net id=4 s=60 rtt=60 rttmax=300 loss=2.5 lossmax=20 lossy=12 spikes=1\n")
		b.WriteString(ts + "net id=5 s=60 rtt=80 rttmax=90 loss=0 lossmax=0 lossy=0 spikes=0\n")
		b.WriteString(ts + "net id=6 s=60 rtt=30 rttmax=35 loss=0 lossmax=0 lossy=0 spikes=0\n")
		b.WriteString("2026-12-07 20:" + pad2(m) + ":10.000 SCRIPT       : HGN 1 client id=3 plat=STEAM s=60 frames=3600 worst=20 n50=0 n100=0 low=58 rtt=26 rttmax=41 uloss=2.0 ulossmax=9\n")
	}
	b.WriteString("2026-12-07 20:05:20.000 SCRIPT       : HGN 1 hitch delay=1000 ms=300 n=1 base=16.7 players=4 ai=10 worst=18,300,18 frames=60,40,60\n")
	for _, t := range []string{"20:05:20", "20:06:30", "20:07:40"} {
		b.WriteString("2026-12-07 " + t + ".000 SCRIPT       : HGN 1 netwide players=4 spiking=3 lossy=1 rttmax=420 lossmax=12\n")
	}
	b.WriteString("2026-12-07 20:10:30.000 SCRIPT       : HGN 1 stop s=630 frames=37800 worst=300\n")
	return b.String()
}

func pad2(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return "1" + string(rune('0'+n-10))
}

func TestNetHuginn(t *testing.T) {
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(netLog())})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := a.Text(&out); err != nil {
		t.Fatal(err)
	}
	txt := out.String()
	for _, want := range []string{
		"4 players measured every second (2400 player seconds)",
		"3 seconds in which most players spiked or lost packets together (1 within 2 s of a server hitch",
		"player B (Xbox): loss 2.5% (20% of 600 s with 5% or more, up to 20%)",
		"player A (PC (Steam)): loss 0.1%",
		"on the way up 2.0% (up to 9%, its game reported 10 minutes)",
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("report misses %q", want)
		}
	}
	ids := map[string]bool{}
	for _, f := range a.allFindings(newRedactor(a.msgs)) {
		ids[f.ID] = true
		if strings.HasPrefix(f.ID, "net_") && f.Advice == "" {
			t.Errorf("%s has no advice", f.ID)
		}
	}
	for _, id := range []string{"net_widespread", "net_players", "net_upload_loss"} {
		if !ids[id] {
			t.Errorf("finding %s missing: %v", id, ids)
		}
	}
	var j bytes.Buffer
	if err := a.JSON(&j); err != nil {
		t.Fatal(err)
	}
	var f struct {
		Network struct {
			Huginn struct {
				Players []struct {
					Player    string  `json:"player"`
					Platform  string  `json:"platform"`
					LossyPct  float64 `json:"lossy_seconds_pct"`
					UpLossPct float64 `json:"up_loss_pct"`
				} `json:"players"`
				AtOnceHitch int `json:"at_once_near_server_hitch"`
			} `json:"huginn"`
		} `json:"network"`
	}
	if err := json.Unmarshal(j.Bytes(), &f); err != nil {
		t.Fatal(err)
	}
	h := f.Network.Huginn
	if len(h.Players) != 4 || h.Players[0].Player != "player B" || h.Players[0].Platform != "XBOX" || h.Players[0].LossyPct != 20 ||
		h.AtOnceHitch != 1 {
		t.Errorf("json: %+v", h)
	}
	if strings.Contains(j.String(), `"id":4`) || strings.Contains(j.String(), "id=4") {
		t.Error("player IDs leak into findings.json")
	}
}
