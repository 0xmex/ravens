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
