package community

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/workshop"
)

func TestParseWanted(t *testing.T) {
	got, err := ParseWanted("```\n595f2bf2f44836fb 1.2.3  # RHS\n\n5D0551624969C92E\n6AB2CBB89A69F94B@0.9\n5D0551624969C92E\n```\n_No response_", 10)
	if err != nil {
		t.Fatal(err)
	}
	want := []Wanted{{"595F2BF2F44836FB", "1.2.3"}, {"5D0551624969C92E", ""}, {"6AB2CBB89A69F94B", "0.9"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v", got)
	}
	for _, bad := range []string{"not a guid", "595F2BF2F44836FB 1.0 extra", "595F2BF2F44836FB <script>", "", "# only a comment"} {
		if _, err := ParseWanted(bad, 10); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := ParseWanted("595F2BF2F44836FB\n5D0551624969C92E", 1); err == nil {
		t.Error("over the limit accepted")
	}
}

// workshopOf fakes the Workshop: mods by GUID, current version first in versions.
func workshopOf(mods map[string]workshop.Mod) func(string) (workshop.Mod, error) {
	return func(g string) (workshop.Mod, error) {
		if g == "FA11FA11FA11FA11" {
			return workshop.Mod{}, errors.New("timeout")
		}
		m, ok := mods[g]
		if !ok {
			return workshop.Mod{}, workshop.ErrNotFound
		}
		return m, nil
	}
}

const (
	gA = "AAAA00000000000A"
	gB = "BBBB00000000000B"
	gC = "CCCC00000000000C"
)

var testMods = map[string]workshop.Mod{
	gA: {GUID: gA, Name: "Alpha", Version: "2.0", Size: 1 << 30, Games: map[string]string{"2.0": "1.6", "1.0": "1.5"}},
	gB: {GUID: gB, Name: "Bravo", Version: "1.1", Size: 2 << 30, Deps: []workshop.Dep{{GUID: gC, Size: 1 << 30}}},
	gC: {GUID: gC, Name: "Charlie", Version: "3.0", Size: 1 << 30},
}

func TestRequest(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	idx := []IndexEntry{
		{GUID: gA, Version: "2.0", Game: "1.6", Status: Confirmed}, // current version measured
		{GUID: gC, Version: "3.0", Game: "1.5", Status: Confirmed}, // only for an older game
	}
	rules := DefaultRules
	in := RequestInput{
		Wanted: []Wanted{{gA, ""}, {gA, "1.0"}, {gA, "0.1"}, {gB, ""}, {gC, ""}, {"DDDD00000000000D", ""}, {"FA11FA11FA11FA11", ""}},
		By:     "unit1", Issue: 7, Game: "1.6", Index: idx, Rules: rules, Now: now,
	}
	answers, q, err := Request(workshopOf(testMods), Queue{}, in)
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]string{}
	for _, a := range answers {
		status[a.GUID+"@"+a.Version] = a.Status
	}
	want := map[string]string{
		gA + "@2.0":         Measured, // GUID and version known: "already measured"
		gA + "@1.0":         Added,    // another version of a known mod: queued (key is GUID and version)
		gA + "@0.1":         NoVersion,
		gB + "@1.1":         Added,
		gC + "@3.0":         Added, // measured for another game only
		"DDDD00000000000D@": NotFound,
		"FA11FA11FA11FA11@": LookupFail,
	}
	for k, v := range want {
		if status[k] != v {
			t.Errorf("%s: %q, want %q", k, status[k], v)
		}
	}
	if len(q.Queue) != 3 || q.Queue[1].Bytes != 3<<30 || q.Queue[0].Issue != 7 || len(q.Log) != 1 {
		t.Fatalf("queue %+v", q)
	}
	next := time.Date(2026, 12, 9, 4, 17, 0, 0, time.UTC)
	for _, a := range answers {
		if a.Status == Added && !a.Run.Equal(next) {
			t.Errorf("%s run %v", a.GUID, a.Run)
		}
	}

	// a second unit asks for a queued version: waiting, linked to the first request, nothing new queued
	answers, q2, err := Request(workshopOf(testMods), q, RequestInput{Wanted: []Wanted{{gB, ""}}, By: "unit2", Issue: 8, Game: "1.6", Rules: rules, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if answers[0].Status != Waiting || answers[0].Issue != 7 || len(q2.Queue) != 3 || fmt.Sprint(q2.Queue[1].Others) != "[8]" || len(q2.Log) != 1 {
		t.Errorf("waiting: %+v / %+v", answers[0], q2)
	}

	// the weekly limit counts requests that queued something; maintainers have none
	rules.RequestsPerWeek = 1
	if _, _, err := Request(workshopOf(testMods), q, RequestInput{Wanted: []Wanted{{gC, ""}}, By: "unit1", Issue: 9, Game: "1.6", Rules: rules, Now: now}); !errors.Is(err, ErrWeekly) {
		t.Errorf("weekly limit: %v", err)
	}
	rules.Maintainers = []string{"Unit1"}
	if _, _, err := Request(workshopOf(testMods), q, RequestInput{Wanted: []Wanted{{gC, ""}}, By: "unit1", Issue: 9, Game: "1.6", Rules: rules, Now: now}); err != nil {
		t.Errorf("maintainer: %v", err)
	}
	if _, _, err := Request(workshopOf(testMods), q, RequestInput{Wanted: []Wanted{{gC, ""}}, By: "unit1", Issue: 9, Game: "1.6", Rules: rules, Now: now.Add(8 * 24 * time.Hour)}); err != nil {
		t.Errorf("a week later: %v", err)
	}
}

// TestScheduleAndFull: runs are packed by count and download size; what would wait too long is not queued.
func TestScheduleAndFull(t *testing.T) {
	now := time.Date(2026, 12, 8, 5, 0, 0, 0, time.UTC)
	r := Rules{ModsPerRun: 2, GBPerRun: 3, MaxWaitRuns: 2, ModsPerRequest: 10, RequestsPerWeek: 5, RunAt: "04:17"}
	q := []Queued{{GUID: "1", Bytes: 1 << 30}, {GUID: "2", Bytes: 1 << 30}, {GUID: "3", Bytes: 2 << 30}, {GUID: "4", Bytes: 2 << 30}, {GUID: "5"}}
	runs := Schedule(q, r, now)
	d1 := time.Date(2026, 12, 9, 4, 17, 0, 0, time.UTC)
	d2 := d1.Add(24 * time.Hour)
	want := []time.Time{d1, d1, d2, {}, {}} // 3 fits by count but not with 4 by size (2+2 > 3), run 3 is beyond the wait
	for i := range want {
		if !runs[i].Equal(want[i]) {
			t.Errorf("mod %d: %v, want %v", i+1, runs[i], want[i])
		}
	}

	mods := map[string]workshop.Mod{}
	var wanted []Wanted
	for i := 0; i < 6; i++ {
		g := fmt.Sprintf("%016X", i+1)
		mods[g] = workshop.Mod{GUID: g, Name: "M" + g[15:], Version: "1"}
		wanted = append(wanted, Wanted{GUID: g})
	}
	answers, nq, err := Request(workshopOf(mods), Queue{}, RequestInput{Wanted: wanted, By: "u", Issue: 1, Game: "1.6", Rules: r, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	full := 0
	for _, a := range answers {
		if a.Status == QueueFull {
			full++
		}
	}
	if len(nq.Queue) != 4 || full != 2 {
		t.Errorf("queue %d, full %d", len(nq.Queue), full)
	}
	reply := Reply(answers, r)
	if !strings.Contains(reply, "not queued") || !strings.Contains(reply, "Measure the mods marked") || !strings.Contains(reply, "2026-12-10 04:17 UTC") {
		t.Errorf("reply:\n%s", reply)
	}
}

// TestDue: the run takes the first run's mods; what the data holds by now leaves the queue.
func TestDue(t *testing.T) {
	r := Rules{ModsPerRun: 2, GBPerRun: 100, MaxWaitRuns: 5, RunAt: "04:17"}
	q := Queue{Queue: []Queued{{GUID: gA, Version: "1.0"}, {GUID: gB, Version: "1.1"}, {GUID: gC, Version: "3.0"}, {GUID: gA, Version: "2.0"}}}
	idx := []IndexEntry{{GUID: gB, Version: "1.1", Game: "1.6", Status: Submitted}}
	at := time.Date(2026, 12, 9, 4, 20, 0, 0, time.UTC) // the run started a few minutes ago
	due, rest := Due(q, r, idx, "1.6", at)
	if len(due) != 2 || due[0].GUID != gA || due[1].GUID != gC || len(rest.Queue) != 3 || rest.Queue[0].Planned != "2026-12-09T04:20:00Z" || rest.Queue[2].Planned != "" {
		t.Fatalf("due %v, queue %+v", due, rest.Queue)
	}
	groups := RequestGroups(due)
	if len(groups) != 1 || groups[0].Mods != gA+"@1.0,"+gC+"@3.0" || groups[0].ID != "r1" {
		t.Errorf("groups %+v", groups)
	}

	// the next day: the planned ones wait for review, the next one is due
	due, rest2 := Due(rest, r, idx, "1.6", at.Add(24*time.Hour))
	if len(due) != 1 || due[0].Version != "2.0" {
		t.Errorf("next day due %v", due)
	}
	// after ReviewDays the measurement never came: planned again
	due, _ = Due(rest2, r, idx, "1.6", at.Add(ReviewDays*24*time.Hour))
	if len(due) != 2 || due[0].Version != "1.0" {
		t.Errorf("replanned %v", due)
	}
}

// Four runs a day: every 6 hours from RunAt; the queue spreads over them, and an old queue's date still counts.
func TestRunsPerDay(t *testing.T) {
	r := Rules{ModsPerRun: 1, GBPerRun: 100, MaxWaitRuns: 8, RunAt: "04:17", RunsPerDay: 4}
	for now, want := range map[string]string{
		"2026-12-09T01:00:00Z": "2026-12-09T04:17:00Z",
		"2026-12-09T04:17:00Z": "2026-12-09T10:17:00Z",
		"2026-12-09T21:00:00Z": "2026-12-09T22:17:00Z",
		"2026-12-09T23:00:00Z": "2026-12-10T04:17:00Z",
	} {
		at, _ := time.Parse(time.RFC3339, now)
		if got := NextRun(r, at).Format(time.RFC3339); got != want {
			t.Errorf("next run after %s: %s, want %s", now, got, want)
		}
	}
	at := time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC)
	runs := Schedule([]Queued{{GUID: gA, Version: "1"}, {GUID: gB, Version: "1"}, {GUID: gC, Version: "1"}}, r, at)
	if runs[1].Sub(runs[0]) != 6*time.Hour || runs[2].Format("15:04") != "16:17" {
		t.Errorf("runs %v", runs)
	}
	if p, ok := plannedAt(Queued{Planned: "2026-12-09"}, r); !ok || p.Format(time.RFC3339) != "2026-12-09T04:17:00Z" {
		t.Errorf("an old queue's date: %v", p)
	}
	if r := DefaultRules; r.Every() != 24*time.Hour {
		t.Errorf("default every %v", r.Every())
	}
}
