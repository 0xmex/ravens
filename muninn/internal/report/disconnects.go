package report

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logfile"
	"github.com/ravens-arma/ravens/muninn/internal/logstats"
)

// Player connections that ended, from the engine's RPL lines. Seen in a live log (7 December 2026, 56 ends):
//
//	RPL : Server L2 live connection timeout (identity=0x00000001)
//	RPL : Server L2 recv Disconnect (identity=0x00000001, group=1, reason=9)
//	RPL : Server event Disconnected (identity=0x00000001, group=1, reason=4)
//
// What the codes mean is read from what came before them in that log, not from the engine (its enums RplError and
// RplKickCauseGroup are not in the game's scripts): reason 4 followed a "live connection timeout" all 18 times;
// reasons 9 (36) and 6 (2) followed the client's own Disconnect. Any other end is the server's (a kick, a ban, an
// error) and is shown with its raw codes.
//
// The identity's number is the -logStats connection index C<n>: in 53 of 55 ends C<n> was gone from the next stats
// line, in the other 2 the slot was taken again at once. So an end is put next to that connection's round trip and
// loss before it. No names: the BattlEye lines with player names are not read.

// Kinds of a connection end.
const (
	DiscTimeout = "timeout" // the server heard nothing from the client any more
	DiscLeft    = "left"    // the client closed the connection (leaving, or a client crash it could still report)
	DiscServer  = "server"  // the server ended it for another reason: kick, ban, error
)

var (
	discTimeoutRe = regexp.MustCompile(`^Server \S+ live connection timeout \(identity=0x([0-9A-Fa-f]+)\)`)
	discRecvRe    = regexp.MustCompile(`^Server \S+ recv Disconnect \(identity=0x([0-9A-Fa-f]+), group=(\d+), reason=(\d+)\)`)
	discEventRe   = regexp.MustCompile(`^Server event Disconnected \(identity=0x([0-9A-Fa-f]+), group=(\d+), reason=(\d+)\)`)
)

// Disconnect is one connection end.
type Disconnect struct {
	Time         time.Time // zero without timestamps
	LineNo       int
	Conn         int // -logStats connection index C<n>
	Kind         string
	Group        int
	Reason       int
	ClientReason int // the reason the client sent with its Disconnect, -1 when it sent none

	// filled from the -logStats lines before the end (Analysis.disconnects)
	Intervals int     // intervals of this connection in the window before
	RttMax    int     // its worst round trip there, ms
	RttMedian float64 // its median over the session
	LossMax   int     // its worst loss there, %
	Spiked    bool    // a round trip spike of its own there
	Wide      bool    // most clients lagged or lost packets at once in the window
}

type discPending struct {
	timeout      bool
	clientReason int
}

// discCollector reads the RPL lines.
type discCollector struct {
	pending map[int]discPending
	ends    []Disconnect
}

func (c *discCollector) Add(e logfile.Entry) {
	if !strings.HasPrefix(e.Text, "Server ") {
		return
	}
	if c.pending == nil {
		c.pending = map[int]discPending{}
	}
	id := func(h string) int {
		n, _ := strconv.ParseUint(h, 16, 32)
		return int(n)
	}
	if m := discTimeoutRe.FindStringSubmatch(e.Text); m != nil {
		p := c.pending[id(m[1])]
		p.timeout = true
		if p.clientReason == 0 {
			p.clientReason = -1
		}
		c.pending[id(m[1])] = p
		return
	}
	if m := discRecvRe.FindStringSubmatch(e.Text); m != nil {
		p := c.pending[id(m[1])]
		p.clientReason, _ = strconv.Atoi(m[3])
		c.pending[id(m[1])] = p
		return
	}
	m := discEventRe.FindStringSubmatch(e.Text)
	if m == nil {
		return
	}
	conn := id(m[1])
	d := Disconnect{LineNo: e.LineNo, Conn: conn, ClientReason: -1}
	if e.HasTime {
		d.Time = e.Time
	}
	d.Group, _ = strconv.Atoi(m[2])
	d.Reason, _ = strconv.Atoi(m[3])
	p, ok := c.pending[conn]
	delete(c.pending, conn)
	switch {
	case ok && p.timeout:
		d.Kind = DiscTimeout
	case ok && p.clientReason >= 0:
		d.Kind, d.ClientReason = DiscLeft, p.clientReason
	default:
		d.Kind = DiscServer
	}
	c.ends = append(c.ends, d)
}

// discWindow is how far before an end the connection's values are looked at.
const discWindow = 3 * time.Minute

// disconnects puts each end next to its connection's values before it.
func disconnects(ends []Disconnect, samples []logstats.Sample, n logstats.NetSummary) []Disconnect {
	out := append([]Disconnect(nil), ends...)
	for i := range out {
		d := &out[i]
		if d.Time.IsZero() {
			continue
		}
		d.RttMedian = n.RttMedians[d.Conn]
		from := d.Time.Add(-discWindow)
		// the samples are in log order: find the last one before the end
		j := sort.Search(len(samples), func(k int) bool { return samples[k].Time.After(d.Time) })
		for k := j - 1; k >= 0 && !samples[k].Time.Before(from); k-- {
			for _, c := range samples[k].Clients {
				if c.ID != d.Conn {
					continue
				}
				d.Intervals++
				d.RttMax = max(d.RttMax, c.RttMs)
				if c.PktTotal > 0 {
					d.LossMax = max(d.LossMax, 100*c.PktLoss/c.PktTotal)
				}
				if d.RttMedian > 0 && logstats.IsRttSpike(c.RttMs, d.RttMedian) {
					d.Spiked = true
				}
			}
		}
		until := d.Time.Add(30 * time.Second)
		in := func(t time.Time) bool { return !t.Before(from) && !t.After(until) }
		for _, w := range n.RttWide {
			d.Wide = d.Wide || in(w.Time)
		}
		for _, w := range n.Wide {
			d.Wide = d.Wide || in(w.Time)
		}
	}
	return out
}

// discLabel names a kind for people.
func discLabel(kind string) string {
	switch kind {
	case DiscTimeout:
		return "timed out"
	case DiscLeft:
		return "left (client closed)"
	}
	return "ended by the server"
}

// discText is one end in a line, for report.txt and the chart's tooltip.
func discText(d Disconnect, multiDay bool) string {
	var b strings.Builder
	if !d.Time.IsZero() {
		b.WriteString(stamp(d.Time, multiDay) + " ")
	}
	fmt.Fprintf(&b, "C%d %s (group %d, reason %d", d.Conn, discLabel(d.Kind), d.Group, d.Reason)
	if d.ClientReason >= 0 {
		fmt.Fprintf(&b, ", client reason %d", d.ClientReason)
	}
	b.WriteString(")")
	if d.Intervals > 0 {
		fmt.Fprintf(&b, "; before: round trip up to %d ms (its median %.0f), loss up to %d%%", d.RttMax, d.RttMedian, d.LossMax)
		if d.Spiked {
			b.WriteString(", own lag spike")
		}
	}
	if d.Wide {
		b.WriteString("; most players lagged or lost packets at once")
	}
	return b.String()
}

// discCounts counts the ends by kind.
func discCounts(ds []Disconnect) (timeout, left, server int) {
	for _, d := range ds {
		switch d.Kind {
		case DiscTimeout:
			timeout++
		case DiscLeft:
			left++
		default:
			server++
		}
	}
	return
}

// Thresholds of the disconnect findings.
const (
	discTimeoutsMin = 3  // timeouts from which they are a finding
	discShownRows   = 30 // ends listed in report.txt
)

// printDisconnects prints the disconnect lines of the network part.
func (a *Analysis) printDisconnects(p func(string, ...any), multiDay bool) {
	ds := a.disc
	if len(ds) == 0 {
		return
	}
	to, left, srv := discCounts(ds)
	wide, own := 0, 0
	for _, d := range ds {
		if d.Kind == DiscTimeout && d.Wide {
			wide++
		} else if d.Kind == DiscTimeout && (d.Spiked || d.LossMax >= 5) {
			own++
		}
	}
	p("    disconnects %d: %d timed out (%d while most players lagged at once, %d after trouble on their own connection), "+
		"%d left, %d ended by the server", len(ds), to, wide, own, left, srv)
	p("               (connection C<n> as in the round trip chart; values from %s before the end; codes from the RPL lines)", discWindow)
	var shown []Disconnect
	for _, d := range ds {
		if d.Kind != DiscLeft {
			shown = append(shown, d)
		}
	}
	for _, d := range shown[:min(discShownRows, len(shown))] {
		p("      %s", discText(d, multiDay))
	}
	if len(shown) > discShownRows {
		p("      and %d more (all in findings.json)", len(shown)-discShownRows)
	}
}

// disconnectFindings judges the timeouts and the server's ends.
func (a *Analysis) disconnectFindings() []Finding {
	ds := a.disc
	to, _, srv := discCounts(ds)
	var out []Finding
	if to >= discTimeoutsMin {
		var wide, own []string
		for _, d := range ds {
			if d.Kind != DiscTimeout {
				continue
			}
			if d.Wide {
				wide = append(wide, discText(d, false))
			} else if d.Spiked || d.LossMax >= 5 {
				own = append(own, discText(d, false))
			}
		}
		switch {
		case 2*len(wide) >= to:
			out = append(out, Finding{ID: "disconnect_timeouts_widespread", Severity: "warning", Evidence: wide[:min(5, len(wide))],
				Text: fmt.Sprintf("%d of %d connection timeouts came while most players lagged or lost packets at once: the host's "+
					"network or the route to it dropped them, not the players' connections", len(wide), to)})
		case 2*len(own) >= to:
			out = append(out, Finding{ID: "disconnect_timeouts_own", Severity: "info", Evidence: own[:min(5, len(own))],
				Text: fmt.Sprintf("%d of %d connection timeouts came after lag spikes or loss on that connection alone: the players' "+
					"connections, not the server", len(own), to)})
		default:
			var ev []string
			for _, d := range ds {
				if d.Kind == DiscTimeout && len(ev) < 5 {
					ev = append(ev, discText(d, false))
				}
			}
			out = append(out, Finding{ID: "disconnect_timeouts", Severity: "info", Evidence: ev,
				Text: fmt.Sprintf("%d connections timed out without a lag spike or loss before (a client crash or a cut "+
					"connection: the server only notices that the client stopped answering)", to)})
		}
	}
	if srv > 0 {
		var ev []string
		for _, d := range ds {
			if d.Kind == DiscServer && len(ev) < 5 {
				ev = append(ev, discText(d, false))
			}
		}
		out = append(out, Finding{ID: "disconnects_by_server", Severity: "info", Evidence: ev,
			Text: fmt.Sprintf("the server ended %d %s itself (a kick, a ban or an error; the codes are the engine's)", srv,
				plural(srv, "connection", "connections"))})
	}
	return out
}

type jsonDisconnects struct {
	Total    int `json:"total"`
	Timeouts int `json:"timeouts"`
	Left     int `json:"left"`
	Server   int `json:"by_server"`
	// WindowS: the seconds before each end its connection's values are taken from
	WindowS int        `json:"window_s"`
	Ends    []jsonDisc `json:"ends"` // every end, up to MaxList
}

type jsonDisc struct {
	Time         string  `json:"time,omitempty"`
	Connection   string  `json:"connection"` // C<n>, the -logStats connection index
	Kind         string  `json:"kind"`       // timeout, left, server
	Group        int     `json:"group"`
	Reason       int     `json:"reason"`
	ClientReason *int    `json:"client_reason,omitempty"`
	RttMaxMs     int     `json:"rtt_max_before_ms,omitempty"`
	RttMedianMs  float64 `json:"rtt_median_ms,omitempty"`
	LossMax      int     `json:"loss_max_before,omitempty"`
	OwnSpike     bool    `json:"own_lag_spike_before,omitempty"`
	Widespread   bool    `json:"during_widespread_lag,omitempty"`
	Line         int     `json:"line"`
}

func (a *Analysis) jsonDisconnects() *jsonDisconnects {
	if len(a.disc) == 0 {
		return nil
	}
	to, left, srv := discCounts(a.disc)
	j := &jsonDisconnects{Total: len(a.disc), Timeouts: to, Left: left, Server: srv, WindowS: int(discWindow.Seconds())}
	for _, d := range a.disc[:min(MaxList, len(a.disc))] {
		e := jsonDisc{Connection: fmt.Sprintf("C%d", d.Conn), Kind: d.Kind, Group: d.Group, Reason: d.Reason,
			RttMaxMs: d.RttMax, RttMedianMs: r1(d.RttMedian), LossMax: d.LossMax, OwnSpike: d.Spiked, Widespread: d.Wide, Line: d.LineNo}
		if !d.Time.IsZero() {
			e.Time = d.Time.Format("2006-01-02 15:04:05")
		}
		if d.ClientReason >= 0 {
			cr := d.ClientReason
			e.ClientReason = &cr
		}
		j.Ends = append(j.Ends, e)
	}
	return j
}
