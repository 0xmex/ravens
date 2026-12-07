package logstats

import (
	"sort"
	"time"
)

// The -logStats line ends with one block per connected client:
//
//	[C3], PktLoss: 2/100, Rtt: 31 ms
//
// C<n> is the connection's index (reused when a player leaves). Calibrated on the test server on 7 December 2026 with
// tc netem (tools/netcal.sh, docs/DESIGN.md "Network calibration"):
//   - PktLoss is the percentage of the packets the server sent to that client that were lost (the second value is
//     always 100): 1, 5 and 20 % loss server -> client gave a mean of 0.6, 4.0 and 18.9; loss client -> server does
//     not show at all. Late or reordered packets count as lost too (jitter 50 +/- 40 ms, no loss: mean 2.9, up to 17).
//   - Rtt is the full round trip in whole ms (50 ms one way: 50, 50 ms each way: 100), measured by the network layer:
//     a 400 ms server frame did not raise it at all.

// WideShare is the share of clients that must lose packets in one interval for a widespread loss.
const WideShare = 0.5

// WideMin is the fewest clients an interval needs to count as widespread: one or two players losing packets at the
// same time is not yet a pattern.
const WideMin = 3

// A round trip spike: a client's round trip of at least RttSpikeFactor times its own session median and at least
// RttSpikeMs above it. Relative to each client, so a far player with a steady 150 ms is no spike, a jump from 20 to
// 400 ms is.
const (
	RttSpikeFactor = 2.0
	RttSpikeMs     = 100.0
)

// RttSpike is one interval in which most clients had a round trip spike at once.
type RttSpike struct {
	Time     time.Time
	Spiking  int
	Clients  int
	MaxRtt   int
	FrameMax float64
}

// IsRttSpike tells whether rtt is a spike against the client's median.
func IsRttSpike(rtt int, median float64) bool {
	r := float64(rtt)
	return r >= RttSpikeFactor*median && r >= median+RttSpikeMs
}

// NetSummary sums up the clients' packet loss and round trip times over a session.
type NetSummary struct {
	Intervals   int // stats lines with at least one client
	Values      int // client values (one per client and interval)
	Lossy       int // values with a loss
	LossP95     float64
	LossWorst   int
	LossWorstAt time.Time
	RttMedian   float64
	RttP95      float64
	RttWorst    int
	// Wide are the intervals in which at least WideMin clients were connected and at least WideShare of them lost
	// packets: a cause the clients share (the server, its host or the network in between), not one connection.
	Wide []WideLoss
	// RttWide are the intervals in which at least WideMin clients were connected and at least WideShare of them had a
	// round trip spike at once (IsRttSpike).
	RttWide []RttSpike
	// RttMedians is each connection's median round trip over the session.
	RttMedians map[int]float64
	// Clients are the connections with the most intervals with loss, at least 30 intervals each, most first.
	Clients []NetClient
}

// WideLoss is one interval with widespread loss.
type WideLoss struct {
	Time     time.Time
	Lossy    int
	Clients  int
	MaxLoss  int
	FrameMax float64 // the server's worst frame in that interval
}

// NetClient is one connection index over the session.
type NetClient struct {
	ID        int
	Intervals int
	Lossy     int
	MaxLoss   int
	RttMedian float64
}

// Network sums up the client blocks of the samples.
func Network(samples []Sample) NetSummary {
	var n NetSummary
	var loss, rtt []float64
	per := map[int]*NetClient{}
	rtts := map[int][]float64{}
	for _, s := range samples {
		if len(s.Clients) == 0 {
			continue
		}
		n.Intervals++
		lossy, worst := 0, 0
		for _, c := range s.Clients {
			n.Values++
			loss = append(loss, float64(c.PktLoss))
			rtt = append(rtt, float64(c.RttMs))
			pc := per[c.ID]
			if pc == nil {
				pc = &NetClient{ID: c.ID}
				per[c.ID] = pc
			}
			pc.Intervals++
			rtts[c.ID] = append(rtts[c.ID], float64(c.RttMs))
			if c.PktLoss > 0 {
				n.Lossy++
				lossy++
				pc.Lossy++
				pc.MaxLoss = max(pc.MaxLoss, c.PktLoss)
				worst = max(worst, c.PktLoss)
			}
			if c.PktLoss > n.LossWorst {
				n.LossWorst, n.LossWorstAt = c.PktLoss, s.Time
			}
			n.RttWorst = max(n.RttWorst, c.RttMs)
		}
		if len(s.Clients) >= WideMin && float64(lossy) >= WideShare*float64(len(s.Clients)) {
			n.Wide = append(n.Wide, WideLoss{Time: s.Time, Lossy: lossy, Clients: len(s.Clients), MaxLoss: worst, FrameMax: s.FrameMax})
		}
	}
	if n.Values == 0 {
		return n
	}
	n.RttMedians = map[int]float64{}
	for id, r := range rtts {
		c := append([]float64(nil), r...)
		sort.Float64s(c)
		n.RttMedians[id] = Percentile(c, 50)
	}
	for _, s := range samples {
		if len(s.Clients) < WideMin {
			continue
		}
		k, worst := 0, 0
		for _, c := range s.Clients {
			if IsRttSpike(c.RttMs, n.RttMedians[c.ID]) {
				k++
				worst = max(worst, c.RttMs)
			}
		}
		if float64(k) >= WideShare*float64(len(s.Clients)) {
			n.RttWide = append(n.RttWide, RttSpike{Time: s.Time, Spiking: k, Clients: len(s.Clients), MaxRtt: worst, FrameMax: s.FrameMax})
		}
	}
	sort.Float64s(loss)
	sort.Float64s(rtt)
	n.LossP95 = Percentile(loss, 95)
	n.RttMedian = Percentile(rtt, 50)
	n.RttP95 = Percentile(rtt, 95)
	for id, c := range per {
		if c.Intervals < 30 || c.Lossy == 0 {
			continue
		}
		c.RttMedian = n.RttMedians[id]
		n.Clients = append(n.Clients, *c)
	}
	sort.Slice(n.Clients, func(i, j int) bool {
		a, b := n.Clients[i], n.Clients[j]
		ra, rb := float64(a.Lossy)/float64(a.Intervals), float64(b.Lossy)/float64(b.Intervals)
		if ra != rb {
			return ra > rb
		}
		return a.ID < b.ID
	})
	return n
}

// LossyShare is the percentage of client values with a loss.
func (n NetSummary) LossyShare() float64 {
	if n.Values == 0 {
		return 0
	}
	return 100 * float64(n.Lossy) / float64(n.Values)
}

// WideWithHitch counts the widespread intervals in which the server also had a hitch (SpikeMs).
func (n NetSummary) WideWithHitch() int {
	k := 0
	for _, w := range n.Wide {
		if w.FrameMax >= SpikeMs {
			k++
		}
	}
	return k
}

// RttWideWithHitch counts the shared round trip spikes in which the server also had a hitch (SpikeMs). A frame hitch
// alone does not raise the round trip (calibrated): both at once point at the host as a whole (CPU or network
// overloaded), not at the game's frame.
func (n NetSummary) RttWideWithHitch() int {
	k := 0
	for _, w := range n.RttWide {
		if w.FrameMax >= SpikeMs {
			k++
		}
	}
	return k
}
