package huginn

import (
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	l, ok := Parse("HGN 1 min s=60 frames=3598 worst=124.3 n50=2 n100=1 mem=185432 self=0 future=x")
	if !ok || l.Version != 1 || l.Kind != "min" || l.Fields["frames"] != "3598" || l.Fields["future"] != "x" {
		t.Fatalf("%v %+v", ok, l)
	}
	if w, ok := l.Float("worst"); !ok || w != 124.3 {
		t.Errorf("worst %v %v", w, ok)
	}
	if _, ok := l.Float("missing"); ok {
		t.Error("missing key reported as present")
	}
	for _, txt := range []string{"", "HGN", "HGN 1", "HGN x min", "HGN 0 min", "HUGINN 1 min", "[HGN] 1 min"} {
		if _, ok := Parse(txt); ok {
			t.Errorf("accepted %q", txt)
		}
	}
}

func TestSummarize(t *testing.T) {
	t0 := time.Date(2026, 12, 5, 20, 0, 0, 0, time.UTC)
	mk := func(min int, text string) Line {
		l, ok := Parse(text)
		if !ok {
			t.Fatalf("parse %q", text)
		}
		l.Time = t0.Add(time.Duration(min) * time.Minute)
		return l
	}
	s := Summarize([]Line{
		mk(0, "HGN 1 start version=0.1.0"),
		mk(1, "HGN 1 min s=60 frames=3600 worst=20.5 n50=0 n100=0 mem=1 self=0"),
		mk(2, "HGN 1 min s=60 frames=3500 worst=310.0 n50=3 n100=2 mem=1 self=1"),
		mk(3, "HGN 2 min s=60 frames=1 worst=999"),
		mk(3, "HGN 1 stop s=120 frames=7100 worst=310.0"),
	})
	if !s.Started || !s.Stopped || s.ModVersion != "0.1.0" {
		t.Errorf("start/stop %+v", s)
	}
	if s.Minutes != 2 || s.Seconds != 120 || s.Frames != 7100 || s.N50 != 3 || s.N100 != 2 || s.SelfMs != 1 {
		t.Errorf("counts %+v", s)
	}
	if s.WorstMs != 310 || !s.WorstAt.Equal(t0.Add(2*time.Minute)) || s.UnknownVersion != 1 {
		t.Errorf("worst/unknown %+v", s)
	}
}

func TestParseHitch(t *testing.T) {
	l, ok := Parse("HGN 1 hitch delay=5003 ms=312 n=2 base=16.8 players=4 ai=120 worst=17,40,18,312,18,17,18,17 frames=60,60,60,41,60,60,60,60")
	if !ok {
		t.Fatal("parse")
	}
	l.Time = time.Date(2026, 12, 5, 20, 0, 10, 0, time.UTC)
	h, ok := ParseHitch(l)
	if !ok {
		t.Fatal("ParseHitch")
	}
	if !h.Time.Equal(time.Date(2026, 12, 5, 20, 0, 4, 997e6, time.UTC)) {
		t.Errorf("time %v", h.Time)
	}
	if h.Ms != 312 || h.Frames != 2 || h.BaseMs != 16.8 || h.Players != 4 || h.AI != 120 {
		t.Errorf("fields %+v", h)
	}
	if len(h.SecWorst) != 8 || len(h.SecFrames) != 8 || h.SecFrames[3] != 41 {
		t.Errorf("lists %+v", h)
	}
	// the last EventSeconds values are the event window, so 312 does not count as before
	if h.BeforeMs != 40 {
		t.Errorf("before %v", h.BeforeMs)
	}

	l, _ = Parse("HGN 1 hitch ms=150 n=1")
	h, ok = ParseHitch(l)
	if !ok || !h.Time.IsZero() || h.Players != -1 || h.AI != -1 || h.BeforeMs != 0 {
		t.Errorf("minimal %+v", h)
	}
	if _, ok := ParseHitch(Line{Kind: "min"}); ok {
		t.Error("accepted a min line")
	}
}

func TestSummarizeHitches(t *testing.T) {
	var lines []Line
	for _, txt := range []string{
		"HGN 1 hitch delay=5000 ms=150 n=1 worst=1,2,3,4,5,6",
		"HGN 1 hitch delay=5000 ms=400 n=3 worst=1,2,3,4,5,6",
		"HGN 1 min s=60 frames=3500 worst=400 n50=4 n100=4 hitches=3 self=0 hsup=1",
		"HGN 1 hitch ms=x",
	} {
		l, _ := Parse(txt)
		lines = append(lines, l)
	}
	s := Summarize(lines)
	if len(s.Hitches) != 2 || s.Hitches[0].Ms != 400 || s.Events != 3 || s.Suppressed != 1 {
		t.Errorf("%+v", s)
	}
}

func TestParseCensus(t *testing.T) {
	l, _ := Parse("HGN 1 ents why=hitch total=3000 vanilla=700 noprefab=2000 unknown=5 mods=ModA:200,ModB:90,bad,ModC:x more=2 moresum=5 s=17 maxms=2")
	c, ok := ParseCensus(l)
	if !ok || c.Why != "hitch" || c.Total != 3000 || c.Vanilla != 700 || c.NoPrefab != 2000 || c.Unknown != 5 ||
		c.More != 2 || c.MoreSum != 5 || c.Seconds != 17 || c.MaxMs != 2 {
		t.Fatalf("census %+v", c)
	}
	if len(c.Mods) != 2 || c.Mods[0] != (ModCount{"ModA", 200}) || c.Mods[1] != (ModCount{"ModB", 90}) {
		t.Errorf("mods %+v", c.Mods)
	}
	if c.WithPrefab() != 1000 || c.ModsSum() != 295 {
		t.Errorf("with prefab %d, mods %d", c.WithPrefab(), c.ModsSum())
	}
	if n, ok := c.Count("ModB"); !ok || n != 90 {
		t.Errorf("count ModB %d %v", n, ok)
	}
	if _, ok := c.Count("ModX"); ok {
		t.Error("count ModX")
	}
	l, _ = Parse("HGN 1 ents why=timer total=10 mods=")
	if c, ok := ParseCensus(l); !ok || len(c.Mods) != 0 {
		t.Errorf("empty mods %+v %v", c, ok)
	}
	l, _ = Parse("HGN 1 ents why=timer")
	if _, ok := ParseCensus(l); ok {
		t.Error("census without total")
	}
}

func TestParseAddon(t *testing.T) {
	l, _ := Parse("HGN 1 addon guid=6b0b5c75e278a8f2 id=Huginn vanilla=0")
	a, ok := ParseAddon(l)
	if !ok || a != (Addon{GUID: "6B0B5C75E278A8F2", ID: "Huginn"}) {
		t.Errorf("addon %+v %v", a, ok)
	}
	l, _ = Parse("HGN 1 addon guid=58D0FB3206B6F859 id=ArmaReforger vanilla=1")
	if a, _ := ParseAddon(l); !a.Vanilla {
		t.Error("vanilla")
	}
	l, _ = Parse("HGN 1 addon id=x")
	if _, ok := ParseAddon(l); ok {
		t.Error("addon without guid")
	}
}

func TestNearest(t *testing.T) {
	at := func(s int) time.Time { return time.Date(2026, 12, 6, 0, 0, s, 0, time.UTC) }
	cs := []Census{{Time: at(10)}, {}, {Time: at(50)}}
	if i := Nearest(cs, at(35), time.Minute); i != 2 {
		t.Errorf("nearest %d", i)
	}
	if i := Nearest(cs, at(12), time.Second); i != -1 {
		t.Errorf("beyond limit %d", i)
	}
	if i := Nearest(cs, time.Time{}, time.Hour); i != -1 {
		t.Errorf("no time %d", i)
	}
}

func TestHitchEvents(t *testing.T) {
	l, _ := Parse("HGN 1 hitch delay=5000 ms=300 n=1 base=16.7 players=1 ai=6 worst=18 frames=60 evh=spawn:6,edit:1 ev10=- evmods=DCOAI:1,vanilla:6,bad")
	h, _ := ParseHitch(l)
	if !h.HasEvents || Get(h.During, Spawn) != 6 || Get(h.During, Edit) != 1 || len(h.Before) != 0 {
		t.Errorf("events %+v", h)
	}
	if len(h.Mods) != 2 || h.Mods[0] != (Count{"DCOAI", 1}) || h.Mods[1] != (Count{"vanilla", 6}) {
		t.Errorf("mods %+v", h.Mods)
	}
	l, _ = Parse("HGN 1 hitch delay=5000 ms=300 n=1 base=16.7 players=1 ai=6 worst=18 frames=60")
	if h, _ := ParseHitch(l); h.HasEvents {
		t.Error("0.4.0 line has no events")
	}
}

func TestSummarizeEvents(t *testing.T) {
	var lines []Line
	for _, s := range []string{
		"HGN 1 min s=60 frames=3600 worst=20 n50=0 n100=0 hitches=0 self=0 ev=spawn:12,join:1",
		"HGN 1 min s=60 frames=3600 worst=20 n50=0 n100=0 hitches=0 self=0 ev=-",
		"HGN 1 min s=60 frames=3600 worst=20 n50=0 n100=0 hitches=0 self=0 ev=spawn:30,death:4",
	} {
		l, _ := Parse(s)
		lines = append(lines, l)
	}
	s := Summarize(lines)
	if s.EventTotals[Spawn] != 42 || s.EventTotals[Join] != 1 || s.EventTotals[Death] != 4 || s.BusiestSpawns != 30 {
		t.Errorf("totals %+v busiest %d", s.EventTotals, s.BusiestSpawns)
	}
	l, _ := Parse("HGN 1 min s=60 frames=3600 worst=20")
	if s := Summarize([]Line{l}); s.EventTotals != nil {
		t.Error("no ev field, no totals")
	}
}

func TestConfig(t *testing.T) {
	l, ok := Parse("HGN 1 config file=completed hitches=1 census=0 censusMinutes=5 events=1 eventMods=0")
	if !ok {
		t.Fatal("config line not parsed")
	}
	s := Summarize([]Line{l})
	if s.Config["file"] != "completed" || strings.Join(s.Off(), ",") != "census,eventMods" {
		t.Errorf("config %v off %v", s.Config, s.Off())
	}
	if (Summary{}).Off() != nil {
		t.Error("Off without config line")
	}
}

func TestServerName(t *testing.T) {
	for in, want := range map[string]string{
		`HGN 1 server name="My Server"`:                 "My Server",
		`HGN 1 server name="[DE] Fsch 'Jg' | PvE #1  "`: "[DE] Fsch 'Jg' | PvE #1",
		`HGN 1 server name=""`:                          "",
		`HGN 1 server`:                                  "",
	} {
		if got := ServerName(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
	l, _ := Parse(`HGN 1 server name="My Server"`)
	if s := Summarize([]Line{l}); s.ServerName != "My Server" {
		t.Errorf("summary %q", s.ServerName)
	}
}
