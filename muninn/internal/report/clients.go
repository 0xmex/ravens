package report

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/huginn"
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
	Bad       int // minutes that stuttered while the server ran smoothly, or ran below clientLowFPS
	MemMB     int // last reported, 0 if none
	Drops     int
}

// clientSummary is the client probe's part of one session.
type clientSummary struct {
	Joins    map[string]int // player lines by platform
	Rows     []clientRow    // in pseudonym order
	Plats    []clientPlat   // reporting players by platform, in platOrder
	Minutes  int
	Drops    int
	Accepted bool // huginn.json clients is not 0
}

// Platforms as Huginn names them (PlayerManager.GetPlatformKind): Steam and NONE are PC (the game shows the Windows
// icon for both, scripts/Game/Global/Functions.c:36-52), Xbox and PSN are consoles. Console hardware is the usual
// suspect when players complain, so the section splits by platform and compares PC with consoles.
var platOrder = []struct{ plat, name, group string }{
	{"STEAM", "PC (Steam)", "PC"},
	{"NONE", "PC (other)", "PC"},
	{"XBOX", "Xbox", "console"},
	{"PSN", "PlayStation", "console"},
	{"UNKNOWN", "unknown", ""},
}

// platInfo returns the display name and group (PC, console or "") of a platform.
func platInfo(plat string) (name, group string, rank int) {
	for i, x := range platOrder {
		if x.plat == plat {
			return x.name, x.group, i
		}
	}
	return plat, "", len(platOrder)
}

// clientPlat is what the reporting players of one platform (or of a group, PC or console) saw.
type clientPlat struct {
	Plat, Name, Group string
	Players           int
	Minutes           int
	FPSMedian         float64 // over all their minutes
	Stutter, Alone    int
	Slow, Bad         int
}

// sharePct is the part of the minutes that were bad, in percent.
func (c clientPlat) sharePct() float64 { return pct(c.Bad, c.Minutes) }

// platStats folds the rows that match keep.
func platStats(rows []clientRow, keep func(clientRow) bool) clientPlat {
	var c clientPlat
	var fps []float64
	for _, r := range rows {
		if !keep(r) {
			continue
		}
		c.Players++
		c.Minutes += len(r.Minutes)
		c.Stutter += r.Stutter
		c.Alone += r.Alone
		c.Slow += r.Slow
		c.Bad += r.Bad
		for _, m := range r.Minutes {
			fps = append(fps, m.FPS())
		}
	}
	if len(fps) > 0 {
		c.FPSMedian = median(fps)
	}
	return c
}

// group returns the figures of all reporting PC or console players.
func (cs clientSummary) group(g string) clientPlat {
	c := platStats(cs.Rows, func(r clientRow) bool { _, gr, _ := platInfo(r.Plat); return gr == g })
	c.Name, c.Group = g, g
	return c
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
		bad := false
		if fps < clientLowFPS {
			r.Slow++
			bad = true
		}
		if c.N100 > 0 {
			r.Stutter++
			if !serverStutter(c) {
				r.Alone++
				bad = true
			}
		}
		if bad {
			r.Bad++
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
	seen := map[string]bool{}
	for _, r := range cs.Rows {
		seen[r.Plat] = true
	}
	var plats []string
	for p := range seen {
		plats = append(plats, p)
	}
	sort.Slice(plats, func(i, j int) bool {
		_, _, a := platInfo(plats[i])
		_, _, b := platInfo(plats[j])
		if a != b {
			return a < b
		}
		return plats[i] < plats[j]
	})
	for _, p := range plats {
		c := platStats(cs.Rows, func(r clientRow) bool { return r.Plat == p })
		c.Plat = p
		c.Name, c.Group, _ = platInfo(p)
		cs.Plats = append(cs.Plats, c)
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
	pc, con := cs.group("PC"), cs.group("console")
	if pc.Minutes > 0 && con.Minutes > 0 {
		p("  PC/console   PC: %s; consoles: %s", groupText(pc), groupText(con))
	}
	for _, pl := range cs.Plats {
		p("  %-12s %d %s, %d min, FPS median %.1f, stutter %d min (%d with the server smooth), below %d FPS %d min",
			pl.Name, pl.Players, plural(pl.Players, "player", "players"), pl.Minutes, pl.FPSMedian, pl.Stutter, pl.Alone,
			clientLowFPS, pl.Slow)
		for _, r := range cs.Rows {
			if r.Plat != pl.Plat {
				continue
			}
			mem := ""
			if r.MemMB > 0 {
				mem = fmt.Sprintf("  memory %d MB", r.MemMB)
			}
			p("    %-9s %3d min  FPS median %5.1f, slowest minute %5.1f, slowest second %d  worst frame %.0f ms%s",
				r.Alias, len(r.Minutes), r.FPSMedian, r.FPSMin, r.Low, r.WorstMs, mem)
			if r.Stutter > 0 {
				p("              stutter in %d %s, %d of them while the server ran smoothly", r.Stutter,
					plural(r.Stutter, "minute", "minutes"), r.Alone)
			}
		}
	}
	for _, f := range a.clientFindings() {
		p("  ! %s", f.Text)
	}
}

// groupText is e.g. "FPS median 58.0, 3% of 120 minutes bad".
func groupText(c clientPlat) string {
	return fmt.Sprintf("FPS median %.1f, %.0f%% of %d minutes bad", c.FPSMedian, c.sharePct(), c.Minutes)
}

// Thresholds for comparing PC with consoles: enough minutes on both sides, and a clear gap.
const (
	platMinMinutes = 5  // minutes each side needs
	platBadPct     = 20 // bad share from which a side counts as struggling
)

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
	pc, con := cs.group("PC"), cs.group("console")
	if pc.Minutes >= platMinMinutes && con.Minutes >= platMinMinutes {
		ps, cv := pc.sharePct(), con.sharePct()
		evidence := fmt.Sprintf("%.0f%% of %d console minutes against %.0f%% of %d PC minutes stuttered while the "+
			"server ran smoothly or ran below %d FPS (FPS median consoles %.1f, PC %.1f)", cv, con.Minutes, ps, pc.Minutes,
			clientLowFPS, con.FPSMedian, pc.FPSMedian)
		switch {
		case cv >= platBadPct && cv >= 2*ps:
			out = append(out, Finding{ID: "consoles_struggle", Severity: "warning",
				Text: "console players struggle, PC players much less: " + evidence + "; the cause is likely the " +
					"consoles' hardware (view distance, many AI or vehicles nearby, mods with heavy client-side effects), " +
					"not the server"})
		case ps >= platBadPct && ps >= 2*cv:
			out = append(out, Finding{ID: "pc_struggle", Severity: "warning",
				Text: "PC players struggle, console players much less: " + evidence + "; look at the PC players' " +
					"settings and at mods that only run on PC"})
		case cv >= platBadPct && ps >= platBadPct:
			out = append(out, Finding{ID: "all_clients_struggle", Severity: "warning",
				Text: "PC and console players struggle alike: " + evidence + "; something in the session (mission, " +
					"mods, AI or entity count) is heavy for every client"})
		}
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
	Joins     map[string]int `json:"joins_by_platform,omitempty"`
	Accepted  bool           `json:"accepted"` // huginn.json clients
	Minutes   int            `json:"minutes"`
	Refused   int            `json:"refused,omitempty"`
	StutterMs int            `json:"stutter_frame_ms"`
	// By platform and by group (pc, console); bad minutes stuttered while the server ran smoothly or ran below 30 FPS.
	Platforms map[string]jsonClientPlat `json:"by_platform,omitempty"`
	Groups    map[string]jsonClientPlat `json:"by_group,omitempty"`
	Players   []jsonClientPlayer        `json:"players"`
}

type jsonClientPlat struct {
	Players      int     `json:"players"`
	Minutes      int     `json:"minutes"`
	FPSMedian    float64 `json:"fps_median"`
	Stutter      int     `json:"stutter_minutes"`
	ServerSmooth int     `json:"stutter_while_server_smooth"`
	Slow         int     `json:"minutes_below_30_fps"`
	BadPercent   float64 `json:"bad_minutes_percent"`
}

func jsonPlat(c clientPlat) jsonClientPlat {
	return jsonClientPlat{Players: c.Players, Minutes: c.Minutes, FPSMedian: r1(c.FPSMedian), Stutter: c.Stutter,
		ServerSmooth: c.Alone, Slow: c.Slow, BadPercent: r1(c.sharePct())}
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
	if len(cs.Plats) > 0 {
		j.Platforms = map[string]jsonClientPlat{}
		for _, pl := range cs.Plats {
			j.Platforms[pl.Plat] = jsonPlat(pl)
		}
		j.Groups = map[string]jsonClientPlat{}
		for _, g := range []string{"PC", "console"} {
			if c := cs.group(g); c.Minutes > 0 {
				j.Groups[strings.ToLower(g)] = jsonPlat(c)
			}
		}
	}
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
