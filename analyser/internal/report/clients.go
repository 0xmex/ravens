package report

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/0xmex/ravens/analyser/internal/huginn"
)

// Client probe (Huginn 1.9.0 and later): players who switched it on send one summary per minute; the server logs
// it. Muninn names reporting players only by pseudonym (player A, B, ... in the order of their first report) and
// compares each client minute with the server's own minutes: a client that stutters while the server runs smoothly
// has its cause on the client side.

// clientStutterMs is the frame length that makes a client minute a stutter minute, as Huginn's n100.
const clientStutterMs = 100

// clientLowFPS is the average frame rate below which a client minute counts as slow.
const clientLowFPS = 30

// clientSeries is how many reporting players get a line of their own in the charts; the rest share one.
const clientSeries = 7

// clientRow is one reporting player.
type clientRow struct {
	Alias     string
	Plat      string
	ID        int
	Minutes   []huginn.ClientMinute
	FPSMedian float64
	FPSMin    float64 // slowest minute
	Low       int     // fewest frames in one second
	WorstMs   float64
	Stutter   int // minutes with a frame of 100 ms or more
	Alone     int // of those, minutes in which the server had no such frame
	Slow      int // minutes below clientLowFPS
	MemMB     int // last reported, 0 if none
	Drops     int
}

// clientSummary is the client probe's part of one session.
type clientSummary struct {
	Joins    map[string]int // player lines by platform
	Rows     []clientRow    // in pseudonym order
	Minutes  int
	Drops    int
	Accepted bool // huginn.json clients is not 0
}

// serverMinute is one of Huginn's min lines with its time window.
type serverMinute struct {
	from, to time.Time
	n100     int
}

// alias is the pseudonym of the i-th reporting player: A ... Z, then AA, AB, ...
func alias(i int) string {
	s := ""
	for {
		s = string(rune('A'+i%26)) + s
		i = i/26 - 1
		if i < 0 {
			return "player " + s
		}
	}
}

// summarizeClients folds the player and client lines of a session.
func summarizeClients(s *session) clientSummary {
	h := s.hgn
	cs := clientSummary{Accepted: h.Config["clients"] != "0"}
	if len(h.Players) > 0 {
		cs.Joins = map[string]int{}
		for _, p := range h.Players {
			cs.Joins[p.Plat]++
		}
	}
	if len(h.Clients) == 0 {
		return cs
	}

	var server []serverMinute
	for _, l := range s.huginn {
		if l.Kind != "min" || l.Version != huginn.Version || l.Time.IsZero() {
			continue
		}
		sec, _ := l.Float("s")
		n100, _ := l.Float("n100")
		server = append(server, serverMinute{from: l.Time.Add(-time.Duration(sec) * time.Second), to: l.Time, n100: int(n100)})
	}
	within := func(t, from, to time.Time) bool { return !t.IsZero() && !t.Before(from) && !t.After(to) }
	// A server hitch counts by its exact time from Huginn's hitch line; a server minute with a frame of 100 ms or
	// more but no hitch line (hourly limit, hitches switched off, a long frame below the hitch threshold) counts
	// when it overlaps the client's minute.
	serverStutter := func(c huginn.ClientMinute) bool {
		if c.Time.IsZero() {
			return false
		}
		from, to := c.Start(), c.Time
		for _, x := range h.Hitches {
			if within(x.Time, from, to) {
				return true
			}
		}
		for _, m := range server {
			if m.n100 == 0 || !m.from.Before(to) || !from.Before(m.to) {
				continue
			}
			lined := false
			for _, x := range h.Hitches {
				if within(x.Time, m.from, m.to) {
					lined = true
					break
				}
			}
			if !lined {
				return true
			}
		}
		return false
	}

	index := map[int]int{}
	for _, c := range h.Clients {
		i, ok := index[c.ID]
		if !ok {
			i = len(cs.Rows)
			index[c.ID] = i
			cs.Rows = append(cs.Rows, clientRow{Alias: alias(i), Plat: c.Plat, ID: c.ID, FPSMin: -1, Low: -1})
		}
		r := &cs.Rows[i]
		r.Minutes = append(r.Minutes, c)
		r.Drops += c.Drop
		cs.Drops += c.Drop
		cs.Minutes++
		fps := c.FPS()
		if r.FPSMin < 0 || fps < r.FPSMin {
			r.FPSMin = fps
		}
		if r.Low < 0 || c.Low < r.Low {
			r.Low = c.Low
		}
		if c.WorstMs > r.WorstMs {
			r.WorstMs = c.WorstMs
		}
		if fps < clientLowFPS {
			r.Slow++
		}
		if c.N100 > 0 {
			r.Stutter++
			if !serverStutter(c) {
				r.Alone++
			}
		}
		if c.MemMB > 0 {
			r.MemMB = c.MemMB
		}
	}
	for i := range cs.Rows {
		r := &cs.Rows[i]
		v := make([]float64, len(r.Minutes))
		for j, c := range r.Minutes {
			v[j] = c.FPS()
		}
		r.FPSMedian = median(v)
	}
	return cs
}

// joinsText is e.g. "12 joins: 9 STEAM, 2 XBOX, 1 PSN".
func joinsText(j map[string]int) string {
	type kv struct {
		k string
		n int
	}
	var all []kv
	total := 0
	for k, n := range j {
		all = append(all, kv{k, n})
		total += n
	}
	sort.Slice(all, func(a, b int) bool {
		if all[a].n != all[b].n {
			return all[a].n > all[b].n
		}
		return all[a].k < all[b].k
	})
	parts := make([]string, len(all))
	for i, x := range all {
		parts[i] = fmt.Sprintf("%d %s", x.n, x.k)
	}
	return fmt.Sprintf("%d %s: %s", total, plural(total, "join", "joins"), strings.Join(parts, ", "))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// printClients prints the CLIENTS section; nothing for sessions without player or client lines.
func (a *Analysis) printClients(p func(string, ...any)) {
	cs := a.cl
	if cs.Joins == nil && len(cs.Rows) == 0 {
		return
	}
	p("")
	p("CLIENTS (Huginn, opt-in)")
	if cs.Joins != nil {
		p("  joins        %s", joinsText(cs.Joins))
	}
	if !cs.Accepted {
		p("  ! the server ignores client reports (huginn.json clients=0)")
	}
	if len(cs.Rows) == 0 {
		if cs.Accepted {
			p("  reporting    nobody (players switch it on in Options > Huginn)")
		}
		return
	}
	p("  reporting    %d %s, %d %s; a stutter minute has a frame of %d ms or more",
		len(cs.Rows), plural(len(cs.Rows), "player", "players"), cs.Minutes, plural(cs.Minutes, "minute", "minutes"),
		clientStutterMs)
	for _, r := range cs.Rows {
		mem := ""
		if r.MemMB > 0 {
			mem = fmt.Sprintf("  memory %d MB", r.MemMB)
		}
		p("    %-9s %-6s %3d min  FPS median %5.1f, slowest minute %5.1f, slowest second %d  worst frame %.0f ms%s",
			r.Alias, r.Plat, len(r.Minutes), r.FPSMedian, r.FPSMin, r.Low, r.WorstMs, mem)
		if r.Stutter > 0 {
			p("              stutter in %d %s, %d of them while the server ran smoothly", r.Stutter,
				plural(r.Stutter, "minute", "minutes"), r.Alone)
		}
	}
	for _, f := range a.clientFindings() {
		p("  ! %s", f.Text)
	}
}

// clientFindings judges the client minutes.
func (a *Analysis) clientFindings() []Finding {
	cs := a.cl
	var out []Finding
	var alone, both []string
	nBoth := 0
	for _, r := range cs.Rows {
		if r.Alone >= 2 {
			alone = append(alone, fmt.Sprintf("%s %d of %d minutes", r.Alias, r.Alone, len(r.Minutes)))
		}
		if b := r.Stutter - r.Alone; b > 0 {
			both = append(both, fmt.Sprintf("%s %d", r.Alias, b))
			nBoth += b
		}
	}
	if len(alone) > 0 {
		out = append(out, Finding{ID: "client_lag", Severity: "warning",
			Text: "clients stuttered while the server ran smoothly (" + strings.Join(alone, ", ") +
				"): the cause is on those clients (hardware, graphics settings, client-side scripts of mods), not the server"})
	}
	if nBoth >= 2 {
		out = append(out, Finding{ID: "server_lag_seen_by_clients", Severity: "info",
			Text: fmt.Sprintf("%d client stutter minutes fell together with a server hitch (%s): the same event, for example a "+
				"spawn wave, likely hit server and clients", nBoth, strings.Join(both, ", "))})
	}
	var slow []string
	for _, r := range cs.Rows {
		if r.FPSMedian < clientLowFPS {
			slow = append(slow, fmt.Sprintf("%s %.0f FPS", r.Alias, r.FPSMedian))
		}
	}
	if len(slow) > 0 {
		out = append(out, Finding{ID: "client_low_fps", Severity: "info",
			Text: "clients below " + fmt.Sprint(clientLowFPS) + " FPS most of the time (" + strings.Join(slow, ", ") +
				"); compare with the other clients before blaming the server"})
	}
	if cs.Drops > 0 {
		out = append(out, Finding{ID: "client_reports_refused", Severity: "warning",
			Text: fmt.Sprintf("the server refused %d client %s (sent too early or values out of range): a client "+
				"with a different Huginn version, or a modified one", cs.Drops, plural(cs.Drops, "report", "reports"))})
	}
	return out
}

// jsonClients is the client probe in findings.json; players only by pseudonym.
type jsonClients struct {
	Joins     map[string]int     `json:"joins_by_platform,omitempty"`
	Accepted  bool               `json:"accepted"` // huginn.json clients
	Minutes   int                `json:"minutes"`
	Refused   int                `json:"refused,omitempty"`
	StutterMs int                `json:"stutter_frame_ms"`
	Players   []jsonClientPlayer `json:"players"`
}

type jsonClientPlayer struct {
	Alias        string  `json:"alias"`
	Platform     string  `json:"platform"`
	Minutes      int     `json:"minutes"`
	FPSMedian    float64 `json:"fps_median"`
	FPSSlowest   float64 `json:"fps_slowest_minute"`
	LowestSecond int     `json:"fewest_frames_in_a_second"`
	WorstMs      float64 `json:"worst_frame_ms"`
	Stutter      int     `json:"stutter_minutes"`
	ServerSmooth int     `json:"stutter_while_server_smooth"`
	MemMB        int     `json:"memory_mb,omitempty"`
}

func (a *Analysis) jsonClients() *jsonClients {
	cs := a.cl
	if cs.Joins == nil && len(cs.Rows) == 0 {
		return nil
	}
	j := &jsonClients{Joins: cs.Joins, Accepted: cs.Accepted, Minutes: cs.Minutes, Refused: cs.Drops,
		StutterMs: clientStutterMs, Players: []jsonClientPlayer{}}
	for _, r := range cs.Rows {
		j.Players = append(j.Players, jsonClientPlayer{Alias: r.Alias, Platform: r.Plat, Minutes: len(r.Minutes),
			FPSMedian: r1(r.FPSMedian), FPSSlowest: r1(r.FPSMin), LowestSecond: r.Low, WorstMs: r1(r.WorstMs),
			Stutter: r.Stutter, ServerSmooth: r.Alone, MemMB: r.MemMB})
	}
	return j
}

// clientTimeline adds the Client FPS chart and the stutter minutes as events.
func (a *Analysis) clientTimeline(tl *Timeline) {
	cs := a.cl
	if len(cs.Rows) == 0 {
		return
	}
	// The first clientSeries players (A to G, the order of their first report) get a line of their own, so a
	// colour always means the same player; the rest share one with their slowest value per minute.
	other := map[int64]float64{}
	for i, r := range cs.Rows {
		var pts [][2]float64
		for _, c := range r.Minutes {
			if c.Time.IsZero() {
				continue
			}
			t := wall(c.Time)
			if i >= clientSeries {
				m := t / 60000 * 60000
				if v, ok := other[m]; !ok || c.FPS() < v {
					other[m] = c.FPS()
				}
				continue
			}
			pts = append(pts, [2]float64{float64(t), c.FPS()})
		}
		if len(pts) > 0 {
			tl.Series = append(tl.Series, TSeries{ID: "client_" + strings.TrimPrefix(r.Alias, "player "), Chart: "clients",
				Label: r.Alias + " (" + r.Plat + ")", Source: "Huginn", Points: thin(pts)})
		}
	}
	if len(other) > 0 {
		var pts [][2]float64
		for t, v := range other {
			pts = append(pts, [2]float64{float64(t), v})
		}
		sort.Slice(pts, func(x, y int) bool { return pts[x][0] < pts[y][0] })
		tl.Series = append(tl.Series, TSeries{ID: "client_other", Chart: "clients", Label: "other clients (slowest)",
			Source: "Huginn", Points: thin(pts)})
	}
	for _, r := range cs.Rows {
		for _, c := range r.Minutes {
			if c.Time.IsZero() || c.N100 == 0 {
				continue
			}
			tl.Events = append(tl.Events, TEvent{T: wall(c.Time), Kind: "client", N: c.N100, Ms: c.WorstMs, Line: c.LineNo,
				Text: fmt.Sprintf("%s (%s): %d %s of %d ms or more in the minute, worst %.0f ms, %.1f FPS", r.Alias, r.Plat,
					c.N100, plural(c.N100, "frame", "frames"), clientStutterMs, c.WorstMs, c.FPS())})
		}
	}
}
