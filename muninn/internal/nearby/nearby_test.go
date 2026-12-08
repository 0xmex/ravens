package nearby

import (
	"strings"
	"testing"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logfile"
)

func entries(t *testing.T, txt string) []logfile.Entry {
	t.Helper()
	r := logfile.NewReader(strings.NewReader(txt))
	var out []logfile.Entry
	for {
		e, err := r.Next()
		if err != nil {
			return out
		}
		out = append(out, e)
	}
}

func TestHitch(t *testing.T) {
	txt := "Log /p/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n" +
		"2026-12-06 20:01:20.000 SCRIPT    (W): too early\n" +
		"2026-12-06 20:01:23.500 SCRIPT       : [MyMod] spawning wave 3\n" +
		"2026-12-06 20:01:24.900 SCRIPT    (E): Failed to open 12\n" +
		"2026-12-06 20:01:25.000 SCRIPT    (E): Failed to open 13\n" +
		"2026-12-06 20:01:25.000 WORLD        : UpdateEntities\n" +
		"2026-12-06 20:01:25.100 SCRIPT    (E): Virtual Machine Exception\n" +
		"Reason: NULL pointer to instance\n" +
		"2026-12-06 20:01:25.100 DEFAULT      : FPS: 60.0, frame time (avg: 16.7 ms)\n" +
		"2026-12-06 20:01:30.000 SCRIPT       : HGN 1 hitch delay=5000 ms=300\n" +
		"2026-12-06 20:01:31.000 SCRIPT    (E): after the line\n"
	c := NewCollector()
	for _, e := range entries(t, txt) {
		c.Add(e)
		if strings.HasPrefix(e.Text, "HGN 1 hitch") {
			c.Hitch(e.LineNo, e.Time, 5*time.Second)
		}
	}
	if len(c.By) != 1 {
		t.Fatalf("hitches: %v", c.By)
	}
	for _, n := range c.By {
		if n.Total != 4 || n.Kinds != 3 || n.Cut {
			t.Errorf("near: %+v", n)
		}
		got := ""
		for _, l := range n.Lines {
			got += l.Text + "|"
		}
		if got != "[MyMod] spawning wave 3|Failed to open 12|Virtual Machine Exception: NULL pointer to instance|" {
			t.Errorf("lines: %s", got)
		}
		if n.Lines[0].OffsetMs != -1500 || n.Lines[1].Count != 2 {
			t.Errorf("offset/count: %+v", n.Lines)
		}
	}
}

func TestFloodCut(t *testing.T) {
	var b strings.Builder
	b.WriteString("Log /p/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n")
	for i := 0; i < bufSize+50; i++ {
		b.WriteString("2026-12-06 20:01:24.000 SCRIPT    (E): flood\n")
	}
	c := NewCollector()
	es := entries(t, b.String())
	for _, e := range es {
		c.Add(e)
	}
	// in the log's zone (UTC+1 by its header), not the machine's: CI runs in UTC
	at := es[0].Time.Add(6 * time.Second)
	c.Hitch(1, at, 5*time.Second)
	if n := c.By[1]; !n.Cut || n.Total != bufSize || len(n.Lines) != 1 {
		t.Errorf("flood: %+v", n)
	}
}
