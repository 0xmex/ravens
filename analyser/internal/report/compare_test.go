package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

// noisy returns n interval max frame times around base ms, with a slow wave (busy and quiet stretches) and noise.
func noisy(n int, base float64, seed int64) []float64 {
	rng := rand.New(rand.NewSource(seed))
	out := make([]float64, n)
	for i := range out {
		wave := 4 * float64((i/40)%3)
		out[i] = base + wave + rng.Float64()*6
	}
	return out
}

func TestBootShift(t *testing.T) {
	a := noisy(600, 20, 1)
	same := bootShift(a, noisy(600, 20, 2), 30, minBootCount, p95)
	if !same.OK || same.Real() {
		t.Errorf("same distribution called real: %+v", same)
	}
	worse := bootShift(a, noisy(600, 30, 3), 30, minBootCount, p95)
	if !worse.Real() || worse.Lo <= 0 {
		t.Errorf("10 ms worse not real: %+v", worse)
	}
	short := bootShift(a, noisy(20, 30, 4), 30, minBootCount, p95)
	if short.OK || short.verdict() != "too few values to tell" {
		t.Errorf("20 values gave a range: %+v", short)
	}
	// the same input gives the same range (fixed seed): the program and the page agree
	if again := bootShift(a, noisy(600, 30, 3), 30, minBootCount, p95); again != worse {
		t.Errorf("not reproducible: %+v vs %+v", again, worse)
	}
}

// statsSession is a session with n -logStats lines every 10 s whose max frame time is around maxMs.
func statsSession(n int, maxMs float64, seed int64, mods ...string) string {
	rng := rand.New(rand.NewSource(seed))
	var b strings.Builder
	b.WriteString("Log /p/console.log started at 2026-12-06 20:00:00 (2026-12-06 19:00:00 UTC)\n")
	for _, m := range mods {
		guid := fmt.Sprintf("%016X", len(m)*1000+int(m[len(m)-1])) // hex, one per name
		fmt.Fprintf(&b, "2026-12-06 20:00:00.000 ENGINE       : gproj: '/a/%s_%s/addon.gproj' guid: '%s' (packed)\n", m, guid, guid)
	}
	t0 := time.Date(2026, 12, 6, 20, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		at := t0.Add(time.Duration(i) * 10 * time.Second).Format("2006-01-02 15:04:05")
		mx := maxMs + 4*float64((i/40)%3) + rng.Float64()*6
		fmt.Fprintf(&b, "%s.000 DEFAULT      : FPS: 60.0, frame time (avg: 16.7 ms, min: 2.5 ms, max: %.1f ms, mean: 16.7 ms, median: 16.5 ms), Mem: 178154 kB, Player: 10, AI: 40, AIChar: 0, Veh: 0 (0), Proj (S: 0, M: 0, G: 0 | 0), Streaming(Dynam: 81, Static: 6958, Disabled: 25 | New: 0, Del: 0, Bump: 16)\n", at, mx)
	}
	return b.String()
}

func TestCompareSignificance(t *testing.T) {
	ins := []Input{
		{Name: "a/console.log", R: strings.NewReader(statsSession(400, 20, 1, "ModA"))},
		{Name: "b/console.log", R: strings.NewReader(statsSession(400, 20, 2, "ModA"))},
		{Name: "c/console.log", R: strings.NewReader(statsSession(400, 32, 3, "ModA", "ModB"))},
	}
	c, err := AnalyseCompare(ins)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := c.Text(&out); err != nil {
		t.Fatal(err)
	}
	txt := out.String()
	for _, want := range []string{"(within the noise)", "(real)", "TREND (one character per session", "|",
		"#3 against #2: max p95", "modset +ModB"} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q in:\n%s", want, txt)
		}
	}
	var f CompareFindings
	var js bytes.Buffer
	if err := c.JSON(&js); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(js.Bytes(), &f); err != nil {
		t.Fatal(err)
	}
	if f.Kind != "compare" || len(f.Sessions) != 3 || len(f.Changes) != 2 || len(f.Neighbors) != 1 {
		t.Fatalf("findings: %+v", f)
	}
	if f.Changes[0].P95.Verdict != "within the noise" || f.Changes[1].P95.Verdict != "real" {
		t.Errorf("verdicts: %+v %+v", f.Changes[0].P95, f.Changes[1].P95)
	}
	ids := ""
	for _, x := range f.Findings {
		ids += x.ID + ","
	}
	if !strings.Contains(ids, "regression") || strings.Contains(ids, "improvement") {
		t.Errorf("findings ids: %s", ids)
	}
}
