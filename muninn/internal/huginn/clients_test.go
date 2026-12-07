package huginn

import "testing"

func TestParseClientLines(t *testing.T) {
	pl, _ := Parse("HGN 1 player id=3 plat=XBOX")
	cl, _ := Parse("HGN 1 client id=3 plat=XBOX s=60 frames=3000 worst=120.5 n50=3 n100=1 low=31 mem=7000 drop=2")
	bad, _ := Parse("HGN 1 client id=3 plat=XBOX frames=3000")
	s := Summarize([]Line{pl, cl, bad})
	if len(s.Players) != 1 || s.Players[0].ID != 3 || s.Players[0].Plat != "XBOX" {
		t.Errorf("players: %+v", s.Players)
	}
	if len(s.Clients) != 1 {
		t.Fatalf("clients: %+v", s.Clients)
	}
	c := s.Clients[0]
	if c.Seconds != 60 || c.Frames != 3000 || c.WorstMs != 120.5 || c.N50 != 3 || c.N100 != 1 || c.Low != 31 ||
		c.MemMB != 7000 || c.Drop != 2 || c.FPS() != 50 {
		t.Errorf("client: %+v", c)
	}
	if p, ok := ParsePlayer(Line{Kind: "player", Fields: map[string]string{"id": "4"}}); !ok || p.Plat != "UNKNOWN" {
		t.Errorf("player without platform: %+v %v", p, ok)
	}
}

func TestParseNetLines(t *testing.T) {
	var ls []Line
	for _, s := range []string{
		"HGN 1 net id=3 s=60 rtt=21 rttmax=53 loss=0.4 lossmax=18 lossy=3 spikes=1 wsup=2",
		"HGN 1 net id=4 s=60",
		"HGN 1 netwide players=8 spiking=6 lossy=2 rttmax=420 lossmax=12",
		"HGN 1 client id=3 plat=STEAM s=60 frames=3540 worst=48 n50=0 n100=0 low=52 rtt=24 rttmax=61 uloss=0.3 ulossmax=4",
	} {
		l, ok := Parse(s)
		if !ok {
			t.Fatalf("parse %q", s)
		}
		ls = append(ls, l)
	}
	s := Summarize(ls)
	if len(s.Net) != 1 {
		t.Fatalf("net: %+v", s.Net)
	}
	n := s.Net[0]
	if n.ID != 3 || n.Seconds != 60 || n.RttMs != 21 || n.RttMax != 53 || n.Loss != 0.4 || n.LossMax != 18 || n.Lossy != 3 ||
		n.Spikes != 1 || n.WideSup != 2 {
		t.Errorf("net: %+v", n)
	}
	if len(s.NetWide) != 1 || s.NetWide[0].Players != 8 || s.NetWide[0].Spiking != 6 || s.NetWide[0].RttMax != 420 {
		t.Errorf("netwide: %+v", s.NetWide)
	}
	if c := s.Clients[0]; !c.HasNet || c.RttMs != 24 || c.RttMax != 61 || c.ULoss != 0.3 || c.ULossMx != 4 {
		t.Errorf("client net: %+v", c)
	}
}
