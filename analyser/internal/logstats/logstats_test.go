package logstats

import (
	"testing"
	"time"
)

const line = `FPS: 59.5, frame time (avg: 16.8 ms, min: 0.9 ms, max: 103.7 ms, mean: 16.7 ms, median: 16.6 ms), ` +
	`Mem: 179568 kB, Player: 2, AI: 6, AIChar: 3, Veh: 4 (0), Proj (S: 1, M: 2, G: 3 | 0), ` +
	`Streaming(Dynam: 93, Static: 6958, Disabled: 28 | New: 5, Del: 6, Bump: 16), ` +
	`[C0], PktLoss: 1/100, Rtt: 35 ms, [C1], PktLoss: 0/100, Rtt: 80 ms`

func TestParseFull(t *testing.T) {
	s, ok := Parse(line)
	if !ok {
		t.Fatal("not recognised")
	}
	if s.FPS != 59.5 || s.FrameAvg != 16.8 || s.FrameMin != 0.9 || s.FrameMax != 103.7 || s.FrameMean != 16.7 ||
		s.FrameMedian != 16.6 {
		t.Errorf("fps/frame: %+v", s)
	}
	if s.MemKB != 179568 || s.Players != 2 || s.AI != 6 || s.AIChar != 3 || s.Vehicles != 4 {
		t.Errorf("counters: %+v", s)
	}
	if s.ProjS != 1 || s.ProjM != 2 || s.ProjG != 3 {
		t.Errorf("proj: %+v", s)
	}
	if s.StreamDynamic != 93 || s.StreamStatic != 6958 || s.StreamDisabled != 28 || s.StreamNew != 5 ||
		s.StreamDel != 6 || s.StreamBump != 16 {
		t.Errorf("streaming: %+v", s)
	}
	if len(s.Clients) != 2 || s.Clients[0] != (Client{0, 1, 100, 35}) || s.Clients[1] != (Client{1, 0, 100, 80}) {
		t.Errorf("clients: %+v", s.Clients)
	}
}

func TestParseShortAndUnknownFields(t *testing.T) {
	// no clients, an unknown new field, no Streaming block
	s, ok := Parse(`FPS: 20.0, frame time (avg: 50.0 ms, min: 40.0 ms, max: 900.0 ms, mean: 50.0 ms, median: 49.0 ms), Mem: 100 kB, Foo: 7, Player: 0, AI: 0`)
	if !ok || s.FPS != 20 || s.FrameMax != 900 || s.MemKB != 100 || len(s.Clients) != 0 {
		t.Errorf("%v %+v", ok, s)
	}
}

func TestParseRejects(t *testing.T) {
	for _, txt := range []string{"", "CLI Params: -logStats 10000", "Game FPS: 60 reached"} {
		if _, ok := Parse(txt); ok {
			t.Errorf("accepted %q", txt)
		}
	}
}

func TestSummarize(t *testing.T) {
	t0 := time.Date(2026, 12, 5, 20, 0, 0, 0, time.UTC)
	mk := func(min int, fps, fmax float64, mem int64, players int) Sample {
		return Sample{Time: t0.Add(time.Duration(min) * time.Minute), FPS: fps, FrameMax: fmax, MemKB: mem, Players: players}
	}
	ss := []Sample{mk(0, 60, 20, 1000, 1), mk(10, 30, 200, 1500, 4), mk(20, 30, 300, 1800, 2), mk(30, 59, 25, 2500, 3)}
	sum := Summarize(ss, 2)
	if sum.Count != 4 || sum.FPSMin != 30 || sum.FPSMedian != 44.5 || sum.FPSMean != 44.75 {
		t.Errorf("fps: %+v", sum)
	}
	if sum.FrameMaxWorst != 300 || sum.MemMaxKB != 2500 || sum.MaxPlayers != 4 {
		t.Errorf("max: %+v", sum)
	}
	if sum.MemGrowthKBPerHour != 3000 {
		t.Errorf("growth %v", sum.MemGrowthKBPerHour)
	}
	if len(sum.Worst) != 2 || sum.Worst[0].FrameMax != 300 || sum.Worst[1].FrameMax != 200 {
		t.Errorf("worst: %+v", sum.Worst)
	}
	short := []Sample{mk(0, 60, 20, 1000, 1), mk(5, 30, 200, 1500, 4)} // shorter than MinTrendSpan
	if sum := Summarize(short, 5); sum.MemGrowthKBPerHour != 0 || len(sum.Worst) != 2 {
		t.Errorf("short span: %+v", sum)
	}
	if empty := Summarize(nil, 3); empty.Count != 0 {
		t.Errorf("empty: %+v", empty)
	}
}
