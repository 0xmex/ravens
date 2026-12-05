package huginn

import (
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
