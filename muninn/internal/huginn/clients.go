package huginn

import "time"

// Player is one join as Huginn logs it (Huginn 1.9.0 and later):
//
//	HGN 1 player id=3 plat=STEAM
//
// The ID is the session's player number, not an identity. Platforms: STEAM, XBOX, PSN, NONE, UNKNOWN.
type Player struct {
	Time   time.Time
	ID     int
	Plat   string
	LineNo int
}

// ClientMinute is one summary a player's game sent (opt-in client probe), checked and logged by the server:
//
//	HGN 1 client id=3 plat=STEAM s=60 frames=3540 worst=48 n50=0 n100=0 low=52 [mem=6120] [drop=1]
//	  [rtt=24 rttmax=61 uloss=0.3 ulossmax=4]
//
// The rtt and uloss fields (Huginn 0.11.10 and later) are the client's own connection: round trip in ms, and the
// share in % of its packets to the server that were lost or late (the direction the server's net line cannot see).
// Time is when the server logged it, the end of the client's minute.
type ClientMinute struct {
	Time    time.Time
	ID      int
	Plat    string
	Seconds int
	Frames  int
	WorstMs float64
	N50     int // frames of 50 ms or more
	N100    int // frames of 100 ms or more
	Low     int // fewest frames in one full second
	MemMB   int // 0 when the client reported none
	Drop    int // reports of this player the server refused since the previous line
	HasNet  bool
	RttMs   float64
	RttMax  float64
	ULoss   float64 // % of the client's packets to the server lost or late, mean over the minute
	ULossMx float64
	LineNo  int
}

// FPS is the client's average frame rate in the minute.
func (c ClientMinute) FPS() float64 {
	if c.Seconds <= 0 {
		return 0
	}
	return float64(c.Frames) / float64(c.Seconds)
}

// Start is the start of the client's minute, measured back from the server's line.
func (c ClientMinute) Start() time.Time {
	if c.Time.IsZero() {
		return c.Time
	}
	return c.Time.Add(-time.Duration(c.Seconds) * time.Second)
}

// ParsePlayer reads a player line.
func ParsePlayer(l Line) (Player, bool) {
	if l.Kind != "player" {
		return Player{}, false
	}
	if _, ok := l.Fields["id"]; !ok {
		return Player{}, false
	}
	p := Player{Time: l.Time, ID: intField(l, "id"), Plat: l.Fields["plat"], LineNo: l.LineNo}
	if p.Plat == "" {
		p.Plat = "UNKNOWN"
	}
	return p, true
}

// ParseClient reads a client line.
func ParseClient(l Line) (ClientMinute, bool) {
	if l.Kind != "client" {
		return ClientMinute{}, false
	}
	for _, k := range []string{"id", "s", "frames", "worst"} {
		if _, ok := l.Float(k); !ok {
			return ClientMinute{}, false
		}
	}
	c := ClientMinute{
		Time: l.Time, ID: intField(l, "id"), Plat: l.Fields["plat"], Seconds: intField(l, "s"),
		Frames: intField(l, "frames"), N50: intField(l, "n50"), N100: intField(l, "n100"), Low: intField(l, "low"),
		MemMB: intField(l, "mem"), Drop: intField(l, "drop"), LineNo: l.LineNo,
	}
	c.WorstMs, _ = l.Float("worst")
	if r, ok := l.Float("rtt"); ok {
		c.HasNet, c.RttMs = true, r
		c.RttMax, _ = l.Float("rttmax")
		c.ULoss, _ = l.Float("uloss")
		c.ULossMx, _ = l.Float("ulossmax")
	}
	if c.Plat == "" {
		c.Plat = "UNKNOWN"
	}
	return c, true
}

// NetMinute is one player's connection over a minute, as the server saw it (HGN_NetMonitor):
//
//	HGN 1 net id=3 s=60 rtt=21 rttmax=53 loss=0.4 lossmax=18 lossy=3 spikes=1 [wsup=2]
//
// Loss is the share in % of the server's packets to that player that were lost or late (calibrated 7 December 2026,
// docs/DESIGN.md "Network calibration"); lossy are the seconds with 5 % or more, spikes the seconds with a round trip
// of twice the player's own baseline and 100 ms more. wsup counts netwide seconds Huginn did not log (rate limit).
type NetMinute struct {
	Time    time.Time
	ID      int
	Seconds int
	RttMs   float64
	RttMax  float64
	Loss    float64
	LossMax float64
	Lossy   int
	Spikes  int
	WideSup int
	LineNo  int
}

// NetWide is a second in which at least half of 3 or more players had a round trip spike or lost 5 % or more:
//
//	HGN 1 netwide players=8 spiking=6 lossy=2 rttmax=420 lossmax=12
type NetWide struct {
	Time    time.Time
	Players int
	Spiking int
	Lossy   int
	RttMax  float64
	LossMax float64
	LineNo  int
}

// ParseNet reads a net line.
func ParseNet(l Line) (NetMinute, bool) {
	if l.Kind != "net" {
		return NetMinute{}, false
	}
	for _, k := range []string{"id", "s", "rtt", "loss"} {
		if _, ok := l.Float(k); !ok {
			return NetMinute{}, false
		}
	}
	n := NetMinute{Time: l.Time, ID: intField(l, "id"), Seconds: intField(l, "s"), Lossy: intField(l, "lossy"),
		Spikes: intField(l, "spikes"), WideSup: intField(l, "wsup"), LineNo: l.LineNo}
	n.RttMs, _ = l.Float("rtt")
	n.RttMax, _ = l.Float("rttmax")
	n.Loss, _ = l.Float("loss")
	n.LossMax, _ = l.Float("lossmax")
	return n, true
}

// ParseNetWide reads a netwide line.
func ParseNetWide(l Line) (NetWide, bool) {
	if l.Kind != "netwide" {
		return NetWide{}, false
	}
	if _, ok := l.Float("players"); !ok {
		return NetWide{}, false
	}
	w := NetWide{Time: l.Time, Players: intField(l, "players"), Spiking: intField(l, "spiking"), Lossy: intField(l, "lossy"),
		LineNo: l.LineNo}
	w.RttMax, _ = l.Float("rttmax")
	w.LossMax, _ = l.Float("lossmax")
	return w, true
}
