package report

import (
	"fmt"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logstats"
)

// Packet loss and round trip time per connected client, from the -logStats lines (logstats.Network). The question it
// answers: do the players lose packets together (a cause they share: the server, its host, the network in between) or
// each on their own (their connection)?

// Thresholds of the network findings.
const (
	netWideMin      = 3  // intervals with widespread loss from which it is a finding
	netClientPct    = 10 // share of a connection's intervals with loss from which the connection is named
	netClientsShown = 5
)

// printNetwork prints the NETWORK lines of the SERVER PERFORMANCE section.
func (a *Analysis) printNetwork(p func(string, ...any), multiDay bool) {
	n := a.net
	if n.Values == 0 && !a.hn.present() && len(a.disc) == 0 {
		return
	}
	if n.Values == 0 {
		if a.hn.present() {
			p("  network      per player (Huginn):")
			a.printNetHuginn(p, multiDay)
		} else {
			p("  network      no client values (-logStats lines without clients, no Huginn)")
		}
		a.printDisconnects(p, multiDay)
		for _, f := range a.networkFindings() {
			p("  ! %s", f.Text)
		}
		return
	}
	when := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return " at " + stamp(t, multiDay)
	}
	p("  network      per connected client and interval (-logStats: PktLoss = %% of the server's packets to the client lost or late, Rtt):")
	p("    loss       in %.1f%% of %d values (%d intervals with players); p95 %.0f, worst %d of 100%s",
		n.LossyShare(), n.Values, n.Intervals, n.LossP95, n.LossWorst, when(n.LossWorstAt))
	p("    round trip median %.0f ms, p95 %.0f ms, worst %d ms", n.RttMedian, n.RttP95, n.RttWorst)
	if len(n.Wide) == 0 {
		p("    together   no interval in which most of %d or more clients lost packets at once: losses were single connections", logstats.WideMin)
	} else {
		var at []string
		for _, w := range n.Wide[:min(5, len(n.Wide))] {
			at = append(at, wideText(w, multiDay))
		}
		p("    together   %d %s in which most clients lost packets at once (%d with a server hitch): %s",
			len(n.Wide), plural(len(n.Wide), "interval", "intervals"), n.WideWithHitch(), strings.Join(at, "; "))
	}
	if len(n.RttWide) == 0 {
		p("    lag spikes no interval in which most of %d or more clients had a round trip spike at once (%.0fx their own median and +%.0f ms)",
			logstats.WideMin, logstats.RttSpikeFactor, logstats.RttSpikeMs)
	} else {
		var at []string
		for _, w := range n.RttWide[:min(5, len(n.RttWide))] {
			at = append(at, rttText(w, multiDay))
		}
		p("    lag spikes %d %s in which most clients had a round trip spike at once (%d with a server hitch): %s",
			len(n.RttWide), plural(len(n.RttWide), "interval", "intervals"), n.RttWideWithHitch(), strings.Join(at, "; "))
	}
	if cs := lossyClients(n); len(cs) > 0 {
		var parts []string
		for _, c := range cs[:min(netClientsShown, len(cs))] {
			parts = append(parts, clientText(c))
		}
		p("    most loss  %s", strings.Join(parts, "; "))
	}
	a.printNetHuginn(p, multiDay)
	a.printDisconnects(p, multiDay)
	for _, f := range a.networkFindings() {
		p("  ! %s", f.Text)
	}
}

func wideText(w logstats.WideLoss, multiDay bool) string {
	t := ""
	if !w.Time.IsZero() {
		t = stamp(w.Time, multiDay) + " "
	}
	return fmt.Sprintf("%s%d of %d clients, up to %d, server frame %.0f ms", t, w.Lossy, w.Clients, w.MaxLoss, w.FrameMax)
}

func rttText(w logstats.RttSpike, multiDay bool) string {
	t := ""
	if !w.Time.IsZero() {
		t = stamp(w.Time, multiDay) + " "
	}
	return fmt.Sprintf("%s%d of %d clients, up to %d ms, server frame %.0f ms", t, w.Spiking, w.Clients, w.MaxRtt, w.FrameMax)
}

func clientText(c logstats.NetClient) string {
	return fmt.Sprintf("C%d loss in %.0f%% of %d intervals (up to %d), round trip %.0f ms", c.ID,
		pct(c.Lossy, c.Intervals), c.Intervals, c.MaxLoss, c.RttMedian)
}

// lossyClients are the connections with loss in at least netClientPct of their intervals.
func lossyClients(n logstats.NetSummary) []logstats.NetClient {
	var out []logstats.NetClient
	for _, c := range n.Clients {
		if pct(c.Lossy, c.Intervals) >= netClientPct {
			out = append(out, c)
		}
	}
	return out
}

// networkFindings judges the packet loss: from Huginn's per-second values when the log has them, else from -logStats.
func (a *Analysis) networkFindings() []Finding {
	if a.hn.present() {
		return append(a.netHuginnFindings(), a.disconnectFindings()...)
	}
	n := a.net
	if n.Values == 0 {
		return a.disconnectFindings()
	}
	var out []Finding
	if len(n.Wide) >= netWideMin {
		var ev []string
		for _, w := range n.Wide[:min(5, len(n.Wide))] {
			ev = append(ev, wideText(w, false))
		}
		text := fmt.Sprintf("%d intervals in which most connected clients lost packets (or got them late) at the same time: a "+
			"cause they share, the host's network or the route to it, not one player's connection", len(n.Wide))
		if h := n.WideWithHitch(); h > 0 {
			text += fmt.Sprintf("; %d of them came with a server hitch (a frame of %.0f ms or more): the host as a whole may "+
				"have been overloaded", h, logstats.SpikeMs)
		}
		out = append(out, Finding{ID: "packet_loss_widespread", Severity: "warning", Text: text, Evidence: ev})
	}
	if len(n.RttWide) >= netWideMin {
		var ev []string
		for _, w := range n.RttWide[:min(5, len(n.RttWide))] {
			ev = append(ev, rttText(w, false))
		}
		text := fmt.Sprintf("%d intervals in which most connected clients had a round trip spike at the same time: a cause "+
			"they share, the host's network or the route to it (a server frame hitch alone does not raise the round trip)",
			len(n.RttWide))
		if h := n.RttWideWithHitch(); h > 0 {
			text += fmt.Sprintf("; %d of them came with a server hitch (a frame of %.0f ms or more): the host as a whole may "+
				"have been overloaded (CPU or network)", h, logstats.SpikeMs)
		}
		out = append(out, Finding{ID: "lag_spikes_widespread", Severity: "warning", Text: text, Evidence: ev})
	}
	if cs := lossyClients(n); len(cs) > 0 && len(n.Wide) < netWideMin {
		var ev []string
		for _, c := range cs[:min(netClientsShown, len(cs))] {
			ev = append(ev, clientText(c))
		}
		out = append(out, Finding{ID: "packet_loss_clients", Severity: "info", Evidence: ev,
			Text: fmt.Sprintf("%d %s lost packets in %d%% or more of their intervals while the clients rarely lost packets "+
				"together: the cause is on those connections (Wi-Fi, the route, distance), not the server",
				len(cs), plural(len(cs), "connection", "connections"), netClientPct)})
	}
	return append(out, a.disconnectFindings()...)
}

type jsonNetwork struct {
	Intervals int                `json:"intervals"` // -logStats intervals with at least one client
	Values    int                `json:"values"`    // one per client and interval
	LossyPct  float64            `json:"lossy_pct"` // values with a loss
	LossP95   float64            `json:"loss_p95"`  // % of the server's packets to the client lost or late
	LossWorst int                `json:"loss_worst"`
	RttMs     map[string]float64 `json:"rtt_ms"`
	// Widespread: intervals in which at least half of 3 or more clients lost packets at once
	Widespread int            `json:"widespread"`
	WithHitch  int            `json:"widespread_with_server_hitch"`
	Wide       []jsonWideLoss `json:"widespread_intervals,omitempty"`
	// LagSpikes: intervals in which at least half of 3 or more clients had a round trip spike at once (2x their own
	// median and +100 ms)
	LagSpikes    int          `json:"lag_spikes"`
	LagWithHitch int          `json:"lag_spikes_with_server_hitch"`
	LagIntervals []jsonRttSpk `json:"lag_spike_intervals,omitempty"`
	Clients      []jsonNetCl  `json:"connections_most_loss,omitempty"` // connection index C<n>, reused by the next player
	// Huginn: each player's connection every second (net and netwide lines) and its way up (client probe)
	Huginn *jsonNetHuginn `json:"huginn,omitempty"`
	// Disconnects: the player connections that ended, each with its connection's values before the end
	Disconnects *jsonDisconnects `json:"disconnects,omitempty"`
}

type jsonWideLoss struct {
	Time       string  `json:"time,omitempty"`
	Lossy      int     `json:"lossy"`
	Clients    int     `json:"clients"`
	MaxLoss    int     `json:"max_loss"`
	FrameMaxMs float64 `json:"server_frame_max_ms"`
}

type jsonRttSpk struct {
	Time       string  `json:"time,omitempty"`
	Spiking    int     `json:"spiking"`
	Clients    int     `json:"clients"`
	MaxRttMs   int     `json:"max_rtt_ms"`
	FrameMaxMs float64 `json:"server_frame_max_ms"`
}

type jsonNetCl struct {
	ID        string  `json:"connection"`
	Intervals int     `json:"intervals"`
	LossyPct  float64 `json:"lossy_pct"`
	MaxLoss   int     `json:"max_loss"`
	RttP50    float64 `json:"rtt_p50_ms"`
}

func (a *Analysis) jsonNetwork() *jsonNetwork {
	n := a.net
	if n.Values == 0 {
		h, d := a.jsonNetHuginn(), a.jsonDisconnects()
		if h != nil || d != nil {
			return &jsonNetwork{Huginn: h, Disconnects: d, RttMs: map[string]float64{}}
		}
		return nil
	}
	j := &jsonNetwork{Intervals: n.Intervals, Values: n.Values, LossyPct: r1(n.LossyShare()), LossP95: r1(n.LossP95),
		LossWorst: n.LossWorst, RttMs: map[string]float64{"p50": r1(n.RttMedian), "p95": r1(n.RttP95), "worst": float64(n.RttWorst)},
		Widespread: len(n.Wide), WithHitch: n.WideWithHitch(), LagSpikes: len(n.RttWide), LagWithHitch: n.RttWideWithHitch()}
	for _, w := range n.RttWide[:min(10, len(n.RttWide))] {
		t := ""
		if !w.Time.IsZero() {
			t = w.Time.Format("2006-01-02 15:04:05")
		}
		j.LagIntervals = append(j.LagIntervals, jsonRttSpk{Time: t, Spiking: w.Spiking, Clients: w.Clients, MaxRttMs: w.MaxRtt, FrameMaxMs: r1(w.FrameMax)})
	}
	for _, w := range n.Wide[:min(10, len(n.Wide))] {
		t := ""
		if !w.Time.IsZero() {
			t = w.Time.Format("2006-01-02 15:04:05")
		}
		j.Wide = append(j.Wide, jsonWideLoss{Time: t, Lossy: w.Lossy, Clients: w.Clients, MaxLoss: w.MaxLoss, FrameMaxMs: r1(w.FrameMax)})
	}
	for _, c := range n.Clients[:min(netClientsShown, len(n.Clients))] {
		j.Clients = append(j.Clients, jsonNetCl{ID: fmt.Sprintf("C%d", c.ID), Intervals: c.Intervals,
			LossyPct: r1(pct(c.Lossy, c.Intervals)), MaxLoss: c.MaxLoss, RttP50: r1(c.RttMedian)})
	}
	j.Huginn = a.jsonNetHuginn()
	j.Disconnects = a.jsonDisconnects()
	return j
}
