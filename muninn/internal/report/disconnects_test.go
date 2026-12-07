package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// discLog: four connections C0-C3 over ten minutes, stats every 10 s. From 20:04:00 to 20:05:30 most of them spike
// at once; C0 and C1 time out in that time, C3 times out at 20:08 after a spike of its own, C2 leaves at 20:09:30 (reason 9)
// and identity 4 is ended by the server (group 2).
func discLog() string {
	var b strings.Builder
	b.WriteString("Log /p/console.log started at 2026-12-07 20:00:00 (2026-12-07 19:00:00 UTC)\n")
	gone := map[int]int{} // connection -> second from which it is gone
	gone[0], gone[1], gone[2], gone[3] = 4*60+20, 5*60+5, 9*60+30, 8*60
	for sec := 0; sec <= 600; sec += 10 {
		ts := fmt.Sprintf("2026-12-07 20:%02d:%02d.000", sec/60, sec%60)
		line := ts + " DEFAULT      : FPS: 60.0, frame time (avg: 16.7 ms, min: 2.5 ms, max: 20.0 ms, mean: 16.7 ms, median: 16.5 ms), " +
			"Mem: 178154 kB, Player: 4, AI: 0, AIChar: 0, Veh: 0 (0), Proj (S: 0, M: 0, G: 0 | 0), " +
			"Streaming(Dynam: 81, Static: 6958, Disabled: 25 | New: 0, Del: 0, Bump: 16)"
		for c := 0; c < 4; c++ {
			if sec >= gone[c] {
				continue
			}
			rtt := 20
			if sec >= 4*60 && sec <= 5*60+30 {
				rtt = 400 // everyone at once
			}
			if c == 3 && sec >= 7*60+30 {
				rtt = 500 // C3 alone
			}
			line += fmt.Sprintf(", [C%d], PktLoss: 0/100, Rtt: %d ms", c, rtt)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("2026-12-07 20:04:20.500 RPL          : Server L2 live connection timeout (identity=0x00000000)\n" +
		"2026-12-07 20:04:20.510 WORLD        : UpdateEntities\n" +
		"2026-12-07 20:04:20.510  RPL          : Server event Disconnected (identity=0x00000000, group=1, reason=4)\n" +
		"2026-12-07 20:05:05.000 RPL          : Server L2 live connection timeout (identity=0x00000001)\n" +
		"2026-12-07 20:05:05.010 RPL          : Server event Disconnected (identity=0x00000001, group=1, reason=4)\n" +
		"2026-12-07 20:08:00.000 RPL          : Server L2 live connection timeout (identity=0x00000003)\n" +
		"2026-12-07 20:08:00.010 RPL          : Server event Disconnected (identity=0x00000003, group=1, reason=4)\n" +
		"2026-12-07 20:09:00.000 RPL          : Server event Disconnected (identity=0x00000004, group=2, reason=3)\n" +
		"2026-12-07 20:09:30.000 RPL          : Server L2 recv Disconnect (identity=0x00000002, group=1, reason=9)\n" +
		"2026-12-07 20:09:30.010 RPL          : Server event Disconnected (identity=0x00000002, group=1, reason=9)\n")
	return b.String()
}

func TestDisconnects(t *testing.T) {
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(discLog())})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.disc) != 5 {
		t.Fatalf("ends: %+v", a.disc)
	}
	want := []struct {
		conn       int
		kind       string
		wide, own  bool
		clientReas int
	}{{0, DiscTimeout, true, true, -1}, {1, DiscTimeout, true, true, -1}, {3, DiscTimeout, false, true, -1},
		{4, DiscServer, false, false, -1}, {2, DiscLeft, false, false, 9}}
	for i, w := range want {
		d := a.disc[i]
		if d.Conn != w.conn || d.Kind != w.kind || d.Wide != w.wide || d.Spiked != w.own || d.ClientReason != w.clientReas {
			t.Errorf("end %d: %+v, want %+v", i, d, w)
		}
	}
	if d := a.disc[2]; d.RttMax != 500 || d.RttMedian != 20 || d.Intervals == 0 {
		t.Errorf("C3's values before: %+v", d)
	}

	var txt bytes.Buffer
	if err := a.Text(&txt); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"disconnects 5: 3 timed out (2 while most players lagged at once", "C3 timed out (group 1, reason 4)",
		"ended by the server (group 2, reason 3)"} {
		if !strings.Contains(txt.String(), s) {
			t.Errorf("report lacks %q:\n%s", s, txt.String())
		}
	}
	if strings.Contains(txt.String(), "C2 left") {
		t.Error("leaves are counted, not listed")
	}

	var js bytes.Buffer
	if err := a.JSON(&js); err != nil {
		t.Fatal(err)
	}
	var f struct {
		Findings []Finding `json:"findings"`
		Network  struct {
			Disconnects jsonDisconnects `json:"disconnects"`
		} `json:"network"`
	}
	if err := json.Unmarshal(js.Bytes(), &f); err != nil {
		t.Fatal(err)
	}
	d := f.Network.Disconnects
	if d.Total != 5 || d.Timeouts != 3 || d.Left != 1 || d.Server != 1 || len(d.Ends) != 5 ||
		d.Ends[4].ClientReason == nil || *d.Ends[4].ClientReason != 9 || !d.Ends[0].Widespread {
		t.Errorf("json: %+v", d)
	}
	ids := map[string]bool{}
	for _, x := range f.Findings {
		ids[x.ID] = true
		if strings.HasPrefix(x.ID, "disconnect") && x.Advice == "" {
			t.Errorf("%s has no advice", x.ID)
		}
	}
	if !ids["disconnect_timeouts_widespread"] || !ids["disconnects_by_server"] {
		t.Errorf("findings: %v", ids)
	}

	tl := a.Timeline()
	kinds := map[string]int{}
	for _, e := range tl.Events {
		kinds[e.Kind]++
	}
	if kinds["disc_timeout"] != 3 || kinds["disc_left"] != 1 || kinds["disc_server"] != 1 {
		t.Errorf("timeline events: %v", kinds)
	}
}
