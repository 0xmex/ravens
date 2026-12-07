package logstats

import (
	"testing"
	"time"
)

func TestNetwork(t *testing.T) {
	t0 := time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)
	cl := func(loss ...int) []Client {
		var out []Client
		for i, l := range loss {
			out = append(out, Client{ID: i, PktLoss: l, PktTotal: 100, RttMs: 20 + 10*i})
		}
		return out
	}
	var ss []Sample
	for i := 0; i < 40; i++ {
		c := cl(0, 0, 0, 0)
		if i%4 == 0 {
			c[3].PktLoss = 5 // client 3 loses packets in every fourth interval: its connection
		}
		ss = append(ss, Sample{Time: t0.Add(time.Duration(i) * 10 * time.Second), FrameMax: 20, Clients: c})
	}
	ss = append(ss, Sample{Time: t0.Add(500 * time.Second), FrameMax: 180, Clients: cl(12, 9, 0, 30)}) // 3 of 4 at once
	ss = append(ss, Sample{Time: t0.Add(510 * time.Second), FrameMax: 20, Clients: cl(3, 3)})          // 2 clients: too few
	ss = append(ss, Sample{Time: t0.Add(520 * time.Second), FrameMax: 20})                             // no clients

	n := Network(ss)
	if n.Intervals != 42 || n.Values != 40*4+4+2 {
		t.Fatalf("intervals %d values %d", n.Intervals, n.Values)
	}
	if len(n.Wide) != 1 || n.Wide[0].Lossy != 3 || n.Wide[0].MaxLoss != 30 || n.WideWithHitch() != 1 {
		t.Errorf("wide %+v", n.Wide)
	}
	if n.LossWorst != 30 || !n.LossWorstAt.Equal(t0.Add(500*time.Second)) {
		t.Errorf("worst %d at %v", n.LossWorst, n.LossWorstAt)
	}
	if len(n.Clients) == 0 || n.Clients[0].ID != 3 || n.Clients[0].Lossy != 11 || n.Clients[0].MaxLoss != 30 {
		t.Errorf("clients %+v", n.Clients)
	}
	if n.RttMedian != 30 || n.RttWorst != 50 {
		t.Errorf("rtt median %v worst %d", n.RttMedian, n.RttWorst)
	}
	// round trips: all four jump together once (with a server hitch), client 0 alone once
	var rs []Sample
	for i := 0; i < 20; i++ {
		c := cl(0, 0, 0, 0)
		switch i {
		case 5:
			for j := range c {
				c[j].RttMs += 300
			}
		case 9:
			c[0].RttMs = 500
		}
		rs = append(rs, Sample{Time: t0.Add(time.Duration(i) * 10 * time.Second), FrameMax: map[bool]float64{true: 400, false: 20}[i == 5], Clients: c})
	}
	r := Network(rs)
	if len(r.RttWide) != 1 || r.RttWide[0].Spiking != 4 || r.RttWideWithHitch() != 1 || r.RttWide[0].MaxRtt != 350 {
		t.Errorf("rtt wide %+v", r.RttWide)
	}
	if IsRttSpike(150, 120) || !IsRttSpike(400, 20) || IsRttSpike(60, 20) {
		t.Error("IsRttSpike")
	}
	if e := Network(nil); e.Values != 0 || e.LossyShare() != 0 {
		t.Errorf("empty %+v", e)
	}
}
