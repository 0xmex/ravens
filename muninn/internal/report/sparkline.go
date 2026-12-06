package report

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// sparkWidth is the number of characters of a timeline row: each one covers the session's length / sparkWidth.
const sparkWidth = 60

var sparkBars = []rune("▁▂▃▄▅▆▇█")

// sparkRow is one row of the TIMELINE section.
type sparkRow struct {
	label string
	worst string // "min" when low values are the bad ones (FPS), else "max"
	ids   []string
}

// sparkRows lists the rows in order; a row takes the first of its series the timeline has.
var sparkRows = []sparkRow{
	{"FPS (lowest)", "min", []string{"fps", "hgn_fps", "cx_fps"}},
	{"max frame ms", "max", []string{"frame_max", "hgn_worst"}},
	{"players", "max", []string{"players", "cx_players"}},
	{"AI agents", "max", []string{"ai"}},
	{"entities", "max", []string{"entities", "hgn_entities", "cx_entities"}},
	{"spawns/min", "max", []string{"ev_spawn"}},
	{"deaths/min", "max", []string{"ev_death"}},
	{"errors/min", "max", []string{"msg_error"}},
	{"warnings/min", "max", []string{"msg_warning"}},
	{"exceptions/min", "max", []string{"msg_exception"}},
}

var sparkSource = map[string]string{"logStats": "-logStats", "CryneX": "CryneX", "Huginn": "Huginn", "log": "log"}

// printTimeline prints the session as one sparkline per measure on a common time axis.
func (a *Analysis) printTimeline(p func(string, ...any)) {
	tl := a.Timeline()
	if tl == nil || tl.End-tl.Start < 10*60000 {
		return
	}
	byID := map[string]TSeries{}
	for _, s := range tl.Series {
		byID[s.ID] = s
	}
	span := float64(tl.End - tl.Start)
	step := time.Duration(span/sparkWidth) * time.Millisecond
	p("")
	p("TIMELINE (one character = %s; the lowest FPS and the highest of the rest in that time; server clock)", step.Round(time.Second))
	for _, row := range sparkRows {
		var s TSeries
		found := false
		for _, id := range row.ids {
			if x, ok := byID[id]; ok {
				s, found = x, true
				break
			}
		}
		if !found {
			continue
		}
		buckets := make([]float64, sparkWidth)
		seen := make([]bool, sparkWidth)
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, pt := range s.Points {
			i := int((pt[0] - float64(tl.Start)) / span * sparkWidth)
			i = min(max(i, 0), sparkWidth-1)
			v := pt[1]
			if !seen[i] || (row.worst == "min" && v < buckets[i]) || (row.worst == "max" && v > buckets[i]) {
				buckets[i] = v
			}
			seen[i] = true
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
		if hi <= 0 && row.worst == "max" {
			continue // a minute count that stayed at 0
		}
		// A lone burst would flatten the rest of the row, as in the charts: above four times the 90th percentile of
		// the characters the scale stops, and those characters show ↑.
		top := hi
		var vals []float64
		for i, v := range buckets {
			if seen[i] {
				vals = append(vals, v)
			}
		}
		sort.Float64s(vals)
		cut := ""
		if p90 := vals[(len(vals)-1)*9/10]; row.worst == "max" && p90 > 0 && hi > 4*p90 {
			top = p90 * 1.5
			cut = fmt.Sprintf(", ↑ above %s", num(top))
		}
		var b strings.Builder
		for i := range buckets {
			if !seen[i] {
				b.WriteRune(' ')
				continue
			}
			if buckets[i] > top {
				b.WriteRune('↑')
				continue
			}
			// the scale starts at 0, so a line that hardly moves stays low and flat
			k := 0
			if top > 0 {
				k = int(math.Round(buckets[i] / top * float64(len(sparkBars)-1)))
			}
			b.WriteRune(sparkBars[min(max(k, 0), len(sparkBars)-1)])
		}
		p("  %-15s %s  %s - %s (%s%s)", row.label, b.String(), num(lo), num(hi), sparkSource[s.Source], cut)
	}
	start, end := time.UnixMilli(tl.Start).UTC(), time.UnixMilli(tl.End).UTC()
	axis := []rune(strings.Repeat(" ", sparkWidth))
	mid := start.Add(end.Sub(start) / 2)
	left, middle, right := start.Format("15:04"), mid.Format("15:04"), end.Format("15:04")
	copy(axis, []rune(left))
	copy(axis[sparkWidth/2-len(middle)/2:], []rune(middle))
	copy(axis[sparkWidth-len(right):], []rune(right))
	p("  %-15s %s", "", string(axis))
	if a.s.hgn.Hitches != nil || len(a.mods.Alerts) > 0 {
		p("  hitches and alerts: see HUGINN and the other sections; all events with times: muninn events, or the charts")
	}
}

// num formats a value for the timeline: whole numbers from 100 on.
func num(v float64) string {
	if math.Abs(v) >= 100 || v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}
