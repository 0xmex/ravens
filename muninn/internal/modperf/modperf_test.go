package modperf

import (
	"strings"
	"testing"

	"github.com/ravens-arma/ravens/muninn/internal/logfile"
)

func collect(t *testing.T, log string) Summary {
	t.Helper()
	r := logfile.NewReader(strings.NewReader(log))
	c := NewCollector()
	for {
		e, err := r.Next()
		if err != nil {
			break
		}
		c.Add(e)
	}
	return c.Summary()
}

func TestCryneX(t *testing.T) {
	s := collect(t, `2026-12-05 19:00:00.000 SCRIPT       : [SERVER PERF] Heartbeat: ACTIVE | scans=0 | players=0 | trackedLoot=0 | lootDeleted=0
2026-12-05 19:00:00.000 SCRIPT       : [SERVER PERF] Health: lastFPS~0 | baselineFPS~0 | alerts=0 | dynamicEntities=0
2026-12-05 19:05:00.000 SCRIPT       : [SERVER PERF] Heartbeat: ACTIVE | scans=5 | players=27 | trackedLoot=12 | lootDeleted=3
2026-12-05 19:05:00.000 SCRIPT       : [SERVER PERF] Health: lastFPS~198.413 | baselineFPS~201.2 | alerts=0 | dynamicEntities=19034
2026-12-05 19:10:00.000 SCRIPT       : [SERVER PERF] Health: lastFPS~180.5 | baselineFPS~200 | alerts=1 | dynamicEntities=20100
2026-12-05 19:07:12.000 SCRIPT    (W): [SERVER PERF HEALTH] ==================================================
2026-12-05 19:07:12.000 SCRIPT    (W): [SERVER PERF HEALTH] WARNING | Alert #1 | estimatedFPS~88.5 | baselineFPS~200.1 | frameMs=11.3
2026-12-05 19:07:12.000 SCRIPT    (W): [SERVER PERF HEALTH] baselineRatio=0.44 | players=28 | dynamicEntities=20500 | entityDelta=1500 | vehicles=40
2026-12-05 19:07:12.000 SCRIPT    (W): [SERVER PERF HEALTH] trackedLoot=12 | cause=ENTITY_LOAD_SPIKE | evidence=Dynamic entity count increased sharply since previous CRXSP world scan
2026-12-05 19:08:00.000 SCRIPT    (E): [SERVER PERF HEALTH] CRITICAL | Alert #2 | estimatedFPS~30 | baselineFPS~199 | frameMs=33.3
`)
	if len(s.Health) != 2 {
		t.Fatalf("health: %+v", s.Health)
	}
	h := s.Health[0]
	if h.FPS != 198.413 || h.BaselineFPS != 201.2 || h.Entities != 19034 || h.Players != 27 || h.LineNo != 4 || h.Time.Minute() != 5 {
		t.Errorf("first health: %+v", h)
	}
	if s.Health[1].Players != -1 || s.Health[1].Alerts != 1 {
		t.Errorf("second health (no heartbeat before it): %+v", s.Health[1])
	}
	if len(s.Alerts) != 2 {
		t.Fatalf("alerts: %+v", s.Alerts)
	}
	a := s.Alerts[0]
	if a.Critical || a.FPS != 88.5 || a.FrameMs != 11.3 || a.Players != 28 || a.Entities != 20500 || a.EntityDelta != 1500 ||
		a.Vehicles != 40 || a.Cause != "ENTITY_LOAD_SPIKE" {
		t.Errorf("first alert: %+v", a)
	}
	if b := s.Alerts[1]; !b.Critical || b.FPS != 30 || b.Players != -1 || b.Cause != "" {
		t.Errorf("second alert (without its continuation lines): %+v", b)
	}
}

func TestBudgetsAndBVD(t *testing.T) {
	s := collect(t, `10:00:00.000 SCRIPT    (W): [GAZ_ATAK][health] player-store write 27ms (budget 20ms) — disk-write hitch on the server frame
10:00:05.000 SCRIPT    (W): [GAZ_ATAK][health] player-store write 41ms (budget 20ms) — disk-write hitch on the server frame
10:00:06.000 SCRIPT    (W): [GAZ_ATAK][health] BFT position sweep took 9ms serving 120 tracked units (budget 4ms) - BFT is over budget
10:00:07.000 SCRIPT    (W): [GAZ_ATAK][health] JIP marker bundle 70000B to pid=3 (advisory 65536B) — marker population outsized
10:00:08.000 SCRIPT    (W): [BVD] unlimited BVD character holds after possession (no BVD visibility/network limit declared). Configure it.
10:00:09.000 SCRIPT    (W): [BVD] unlimited BVD character holds after possession (no BVD visibility/network limit declared). Configure it.
`)
	if len(s.Budgets) != 3 {
		t.Fatalf("budgets: %+v", s.Budgets)
	}
	if b := s.Budgets[0]; b.Mod != ATAK || b.What != "player-store write" || b.Count != 2 || b.MaxMs != 41 || b.BudgetMs != 20 || b.First != 1 {
		t.Errorf("store: %+v", b)
	}
	if b := s.Budgets[1]; b.What != "BFT position sweep" || b.MaxMs != 9 || b.BudgetMs != 4 {
		t.Errorf("BFT: %+v", b)
	}
	if b := s.Budgets[2]; b.What != "JIP marker bundle" || b.MaxMs != 0 || b.Count != 1 {
		t.Errorf("JIP: %+v", b)
	}
	if s.BVDUnlimited != 2 || s.BVDLine != 5 {
		t.Errorf("BVD: %d at %d", s.BVDUnlimited, s.BVDLine)
	}
}
