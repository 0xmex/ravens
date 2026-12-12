package report

import (
	"fmt"
	"math"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logstats"
)

// Impact on players: how much of the server's time went into frames long enough for players to notice, per minute
// (Ben, 12 December 2026). Shown as the background of the time charts (server FPS, frame time, client FPS).
//
// From Huginn 1.9.1's minute line (t33, t50, t100: ms of the minute in frames of 33, 50, 100 ms or more; world: game
// time over wall time). A frame of 100 ms or more counts fully: one frame advances the world by 100 ms at most, so
// from there the game slows down (Ben's -maxFPS lab, 12 December 2026: world/wall 0.7 at 6.9 FPS, ping doubled, AI
// updates a quarter). Below, the weights are provisional: in the lab 28 FPS (frames up to 79 ms) made little
// difference for the player. They live here, not in Huginn, so they can change without a Workshop release.
//
// Without those fields (older Huginn, no Huginn) the impact is estimated from the -logStats intervals, as if every
// frame of an interval took the interval's average.
const (
	impactW33 = 0.25 // weight of time in frames of 33 to 50 ms
	impactW50 = 0.6  // 50 to 100 ms
	// 100 ms and more: 1

	// slowWorld is the game speed below which a minute counts as slowed down (a little below 1 for rounding and the
	// first frame of a minute).
	slowWorld = 0.98
)

// Impact levels, as the charts' legend names them.
const (
	ImpactNone   = 0 // players notice nothing
	ImpactSlight = 1
	ImpactClear  = 2
	ImpactSlow   = 3 // the game runs slower than real time
)

// ImpactLevelNames are the legend's words, indexed by level.
var ImpactLevelNames = []string{"players notice nothing", "slight", "clear", "game slows down"}

// impactSpan is the impact over one stretch of time (a Huginn minute, or a -logStats interval when estimated).
type impactSpan struct {
	Start, End time.Time
	Impact     float64 // 0..1
	World      float64 // game speed, 0 when unknown
	Level      int
	Estimated  bool    // from -logStats averages, not from Huginn's frame times
	FPS        float64 // average over the span
	WorstMs    float64
	AI         int // active AI at the end, -1 when unknown
}

// impactWeighted returns the weighted share of ms in long frames.
func impactWeighted(t33, t50, t100, ms float64) float64 {
	if ms <= 0 {
		return 0
	}
	w := impactW33*math.Max(0, t33-t50) + impactW50*math.Max(0, t50-t100) + t100
	return math.Min(1, w/ms)
}

// impactLevel puts an impact and a game speed (0: unknown) into a level.
func impactLevel(impact, world float64) int {
	switch {
	case (world > 0 && world < slowWorld) || impact >= 0.9:
		return ImpactSlow
	case impact >= 0.4:
		return ImpactClear
	case impact >= 0.1:
		return ImpactSlight
	}
	return ImpactNone
}

// impactSpans returns the impact over the session: from Huginn's minutes when they carry the frame times, else
// estimated from -logStats. Nil when neither has timestamps.
func (a *Analysis) impactSpans() []impactSpan {
	var out []impactSpan
	for _, m := range a.s.hgn.MinuteList {
		if !m.HasSlow || m.Time.IsZero() || m.Seconds <= 0 {
			continue
		}
		ms := m.Seconds * 1000
		sp := impactSpan{Start: m.Time.Add(-time.Duration(ms) * time.Millisecond), End: m.Time,
			Impact: impactWeighted(m.T33, m.T50, m.T100, ms), World: m.World, WorstMs: m.WorstMs, AI: m.AI,
			FPS: float64(m.Frames) / m.Seconds}
		sp.Level = impactLevel(sp.Impact, sp.World)
		out = append(out, sp)
	}
	if len(out) > 0 {
		return out
	}
	return estimateImpact(a.s.samples)
}

// estimateImpact estimates the impact from -logStats intervals: every frame of an interval taken as the interval's
// average frame time. The game speed follows from it: frames over 100 ms advance the world by 100 ms each.
func estimateImpact(samples []logstats.Sample) []impactSpan {
	var out []impactSpan
	var prev time.Time
	for _, sm := range samples {
		if sm.Time.IsZero() {
			continue
		}
		if prev.IsZero() || !sm.Time.After(prev) {
			prev = sm.Time
			continue
		}
		avg := sm.FrameAvg
		if avg <= 0 && sm.FPS > 0 {
			avg = 1000 / sm.FPS
		}
		var impact, world float64
		switch {
		case avg >= 100:
			impact, world = 1, 100/avg
		case avg >= 50:
			impact = impactW50
		case avg >= 33:
			impact = impactW33
		}
		sp := impactSpan{Start: prev, End: sm.Time, Impact: impact, World: world, Estimated: true, FPS: sm.FPS,
			WorstMs: sm.FrameMax, AI: -1}
		sp.Level = impactLevel(impact, world)
		out = append(out, sp)
		prev = sm.Time
	}
	return out
}

// impactTimeline adds the impact spans to the timeline.
func (a *Analysis) impactTimeline(tl *Timeline) {
	sps := a.impactSpans()
	if len(sps) == 0 {
		return
	}
	ti := &TImpact{Levels: ImpactLevelNames, Bands: []string{"fps", "frame", "clients"}, Estimated: sps[0].Estimated,
		Lines:  []TLine{{33, "33 ms (30 FPS)"}, {50, "50 ms"}, {100, "100 ms: game slows down"}},
		Weight: "share of the time in frames of 33 ms or more (weights 0.25, 0.6 and 1 from 33, 50 and 100 ms; provisional below 100 ms)"}
	if ti.Estimated {
		ti.Weight = "estimated from the -logStats averages (no frame times from Huginn 1.9.1)"
	}
	for _, sp := range sps {
		ti.Spans = append(ti.Spans, TSpan{S: wall(sp.Start), E: wall(sp.End), Impact: r1(100 * sp.Impact),
			Level: sp.Level, World: math.Round(sp.World*1000) / 1000, FPS: r1(sp.FPS), WorstMs: r1(sp.WorstMs), AI: sp.AI})
	}
	tl.Impact = ti
}

// impactFindings says how long the game ran slower than real time (game_slowed) and how long players were likely to
// notice the server (player_impact), each with the deepest dip against the -maxFPS cap: under load the server is
// below its cap, so the cap plays no part there (Ben's -maxFPS lab, 12 December 2026).
func (a *Analysis) impactFindings() []Finding {
	sps := a.impactSpans()
	if len(sps) == 0 {
		return nil
	}
	var slow, clear time.Duration
	var slowN int
	lowest := -1 // span with the lowest game speed
	deepest := 0 // span with the lowest FPS
	for i, sp := range sps {
		d := sp.End.Sub(sp.Start)
		switch sp.Level {
		case ImpactSlow:
			slow += d
			slowN++
			if sp.World > 0 && (lowest < 0 || sp.World < sps[lowest].World) {
				lowest = i
			}
		case ImpactClear:
			clear += d
		}
		if sp.FPS > 0 && (sps[deepest].FPS <= 0 || sp.FPS < sps[deepest].FPS) {
			deepest = i
		}
	}
	est := ""
	if sps[0].Estimated {
		est = " (estimated from the -logStats averages; Huginn 1.9.1 measures it)"
	}
	capText := func(sp impactSpan) string {
		t := fmt.Sprintf("%.1f FPS", sp.FPS)
		if c := a.s.maxFPS(); c > 0 && sp.FPS > 0 && sp.FPS < c*0.9 {
			t += fmt.Sprintf(" against -maxFPS %.0f: the server was below its cap, the cap played no part there, the load did", c)
		}
		return t
	}
	var out []Finding
	if slowN > 0 {
		f := Finding{ID: "game_slowed", Severity: "problem",
			Text: fmt.Sprintf("the game ran slower than real time for %s: frames of 100 ms or more advance the world by 100 ms only, so AI, vehicles and timers fell behind%s", minutes(slow), est)}
		if lowest >= 0 {
			sp := sps[lowest]
			f.Text += fmt.Sprintf("; lowest game speed %.0f%% in the minute to %s, at %s", 100*sp.World, sp.End.Format("15:04"), capText(sp))
		}
		out = append(out, f)
	}
	if clear > 0 || slowN > 0 {
		sp := sps[deepest]
		out = append(out, Finding{ID: "player_impact", Severity: "warning",
			Text: fmt.Sprintf("players were likely to notice the server for %s (impact clear or worse%s); deepest dip in the minute to %s: %s",
				minutes(clear+slow), est, sp.End.Format("15:04"), capText(sp))})
	}
	return out
}

// minutes formats a duration as minutes ("1 minute", "12 minutes", "40 seconds").
func minutes(d time.Duration) string {
	switch m := int(math.Round(d.Minutes())); {
	case d < time.Minute:
		return fmt.Sprintf("%.0f seconds", d.Seconds())
	case m == 1:
		return "1 minute"
	default:
		return fmt.Sprintf("%d minutes", m)
	}
}
