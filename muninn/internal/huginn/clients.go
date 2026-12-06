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
//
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
	if c.Plat == "" {
		c.Plat = "UNKNOWN"
	}
	return c, true
}
