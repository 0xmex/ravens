// Package huginn reads the lines that the Huginn mod prints into console.log (SCRIPT channel):
//
//	HGN 1 start version=0.5.0
//	HGN 1 addon guid=6B0B5C75E278A8F2 id=Huginn vanilla=0
//	HGN 1 min s=60 frames=3598 worst=124 n50=2 n100=1 hitches=1 self=0 [t33=120 t50=74 t100=124 world=1.000 ai=42]
//	    [hsup=2] [mem=185432] ev=spawn:12,death:3
//	HGN 1 hitch delay=5003 ms=312 n=2 base=16.8 players=4 ai=120 worst=17,18,312,... frames=60,60,41,...
//	    evh=spawn:6,edit:1 ev10=join:1 evmods=DCOAI:1
//	HGN 1 ents why=timer total=23537 vanilla=1928 noprefab=20890 unknown=57 mods=ArmaTerrainCore:658,DCOAI:3 more=0 moresum=0 s=17 maxms=1
//	HGN 1 player id=3 plat=STEAM
//	HGN 1 client id=3 plat=STEAM s=60 frames=3540 worst=48 n50=0 n100=0 low=52 [mem=6120] [drop=1]
//	HGN 1 stop s=180 frames=10790 worst=124
//
// Each line is "HGN <format version> <kind>" followed by key=value fields. Unknown kinds and keys are kept, so newer
// mod versions do not break older analysers; lines with a format version this package does not know are counted.
package huginn

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// Version is the line format version this package understands.
const Version = 1

// Line is one Huginn line.
type Line struct {
	Time    time.Time // from the log entry; zero without timestamps
	Version int
	Kind    string            // start, min, stop, ...
	Fields  map[string]string // raw values
	LineNo  int               // line in console.log, 0 if unknown
	Text    string            // the line's text as parsed
}

// Float returns a field as a number and whether it was present and valid.
func (l Line) Float(key string) (float64, bool) {
	v, ok := l.Fields[key]
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(v, 64)
	return f, err == nil
}

// Parse reads the text of a SCRIPT entry. It returns false if the text is not a Huginn line.
func Parse(text string) (Line, bool) {
	f := strings.Fields(text)
	if len(f) < 3 || f[0] != "HGN" {
		return Line{}, false
	}
	v, err := strconv.Atoi(f[1])
	if err != nil || v < 1 {
		return Line{}, false
	}
	l := Line{Version: v, Kind: f[2], Fields: map[string]string{}, Text: text}
	for _, kv := range f[3:] {
		if k, val, ok := strings.Cut(kv, "="); ok && k != "" {
			l.Fields[k] = val
		}
	}
	return l, true
}

// Summary describes the Huginn lines of one session.
type Summary struct {
	Started, Stopped bool
	ModVersion       string // from the start line
	ServerName       string // from the server line (Huginn 0.11.1): shown in report.txt and the page, never in findings.json
	Minutes          int    // number of min lines
	Seconds          int    // seconds covered by the min lines
	Frames           int
	WorstMs          float64
	WorstAt          time.Time
	N50, N100        int // frames of 50 / 100 ms or more
	SelfMs           int // Huginn's own time over all min lines
	UnknownVersion   int // lines with a format version newer than Version
	// Config holds the settings from huginn.json in effect (the config line, Huginn 0.7.0 and later): file=created|
	// read|completed|broken|unwritable, hitches, census, censusMinutes, events, eventMods, clients (1.9.0). Nil for
	// older versions.
	Config map[string]string

	Addons   []Addon  // from the addon lines, in load order
	Censuses []Census // from the ents lines, in time order

	EventTotals    map[string]int // events of the min lines (ev=) by kind; nil without ev fields
	BusiestSpawns  int            // most character spawns in one minute
	BusiestSpawnAt time.Time      // end of that minute

	MinuteList []Minute // the min lines, in time order

	Players []Player       // joins, in time order (Huginn 1.9.0 and later)
	Clients []ClientMinute // opt-in client summaries, in time order
	Net     []NetMinute    // each player's connection per minute, as the server saw it (Huginn 0.11.10 and later)
	NetWide []NetWide      // seconds in which most players had a round trip spike or lost packets at once

	Hitches    []Hitch // from the hitch lines, worst first
	Events     int     // hitch events counted by the min lines (hitches=), printed or not
	Suppressed int     // events without a line because of the hourly limit (hsup=)
}

// Minute is one min line.
type Minute struct {
	Time    time.Time // end of the minute (the line's time)
	Seconds float64
	Frames  int
	WorstMs float64
	N50     int
	N100    int
	// Huginn 1.9.1 and later (HasSlow false before): ms of the minute spent in frames of 33, 50 and 100 ms or more.
	HasSlow        bool
	T33, T50, T100 float64
	World          float64 // game time over wall time, 0 when not logged (first minute, older Huginn)
	AI             int     // active AI at the minute's end, -1 when not logged
	LineNo         int
}

// Hitch is one hitch event: the first hitch frame and up to a few seconds after it.
type Hitch struct {
	Time    time.Time // first hitch frame: line time minus delay; zero without timestamps
	Ms      float64   // worst frame of the event
	Frames  int       // hitch frames in the event
	BaseMs  float64   // normal frame time before the event
	Players int       // -1 when unknown
	AI      int       // active AI agents, -1 when unknown
	// Per-second values around the event, oldest first: worst frame in ms and frame count.
	SecWorst  []float64
	SecFrames []int
	// Worst frame in the seconds before the event (the seconds of the event window excluded), 0 if none.
	BeforeMs float64
	// Events (Huginn 0.5.0 and later; HasEvents false before): in the hitch frames, in the 10 s before the first
	// hitch frame, and the mods that define or modify the prefabs of the entities spawned, killed or registered in
	// the hitch frames ("vanilla" when none, "more" for entities beyond Huginn's buffer).
	LineNo    int    // line in console.log
	Text      string // the hitch line
	HasEvents bool
	During    []Count
	Before    []Count
	Mods      []Count
}

// Count is a named number: an event kind or an addon ID with its count.
type Count struct {
	Name string
	N    int
}

// Event kinds in Huginn's ev fields.
const (
	Join   = "join"   // player connected
	Left   = "left"   // player disconnected
	PSpawn = "pspawn" // player spawned
	Spawn  = "spawn"  // character spawned, AI included
	Death  = "death"  // character or vehicle destroyed
	Edit   = "edit"   // editable entity registered (Game Master placements, groups, compositions)
)

// ParseCounts reads "a:1,b:2"; "-" or "" is an empty list. Malformed items are skipped.
func ParseCounts(s string) []Count {
	if s == "" || s == "-" {
		return nil
	}
	var out []Count
	for _, p := range strings.Split(s, ",") {
		name, n, ok := strings.Cut(p, ":")
		v, err := strconv.Atoi(n)
		if !ok || name == "" || err != nil {
			continue
		}
		out = append(out, Count{name, v})
	}
	return out
}

// Get returns the count of a name, 0 if missing.
func Get(cs []Count, name string) int {
	for _, c := range cs {
		if c.Name == name {
			return c.N
		}
	}
	return 0
}

// EventSeconds is the length of the event window after the first hitch frame in the per-second lists.
const EventSeconds = 5

// ParseHitch reads a hitch line.
func ParseHitch(l Line) (Hitch, bool) {
	if l.Kind != "hitch" {
		return Hitch{}, false
	}
	ms, ok := l.Float("ms")
	if !ok {
		return Hitch{}, false
	}
	h := Hitch{Ms: ms, Frames: intField(l, "n"), Players: -1, AI: -1, LineNo: l.LineNo, Text: l.Text}
	h.BaseMs, _ = l.Float("base")
	if v, ok := l.Float("players"); ok {
		h.Players = int(v)
	}
	if v, ok := l.Float("ai"); ok {
		h.AI = int(v)
	}
	if !l.Time.IsZero() {
		delay, _ := l.Float("delay")
		h.Time = l.Time.Add(-time.Duration(delay) * time.Millisecond)
	}
	for _, v := range splitList(l.Fields["worst"]) {
		h.SecWorst = append(h.SecWorst, v)
	}
	for _, v := range splitList(l.Fields["frames"]) {
		h.SecFrames = append(h.SecFrames, int(v))
	}
	if _, ok := l.Fields["evh"]; ok {
		h.HasEvents = true
		h.During = ParseCounts(l.Fields["evh"])
		h.Before = ParseCounts(l.Fields["ev10"])
		h.Mods = ParseCounts(l.Fields["evmods"])
	}
	before := len(h.SecWorst) - EventSeconds
	for i := 0; i < before; i++ {
		if h.SecWorst[i] > h.BeforeMs {
			h.BeforeMs = h.SecWorst[i]
		}
	}
	return h, true
}

func splitList(s string) []float64 {
	if s == "" {
		return nil
	}
	var out []float64
	for _, p := range strings.Split(s, ",") {
		f, err := strconv.ParseFloat(p, 64)
		if err != nil {
			return nil
		}
		out = append(out, f)
	}
	return out
}

// Summarize folds the lines of one session.
func Summarize(lines []Line) Summary {
	var s Summary
	for _, l := range lines {
		if l.Version != Version {
			s.UnknownVersion++
			continue
		}
		switch l.Kind {
		case "start":
			s.Started = true
			s.ModVersion = l.Fields["version"]
		case "stop":
			s.Stopped = true
		case "server":
			s.ServerName = ServerName(l.Text)
		case "config":
			s.Config = l.Fields
		case "min":
			s.MinuteList = append(s.MinuteList, ParseMinute(l))
			s.Minutes++
			s.Seconds += intField(l, "s")
			s.Frames += intField(l, "frames")
			s.N50 += intField(l, "n50")
			s.N100 += intField(l, "n100")
			s.SelfMs += intField(l, "self")
			s.Events += intField(l, "hitches")
			s.Suppressed += intField(l, "hsup")
			if w, ok := l.Float("worst"); ok && w > s.WorstMs {
				s.WorstMs, s.WorstAt = w, l.Time
			}
			if ev, ok := l.Fields["ev"]; ok {
				if s.EventTotals == nil {
					s.EventTotals = map[string]int{}
				}
				cs := ParseCounts(ev)
				for _, c := range cs {
					s.EventTotals[c.Name] += c.N
				}
				if n := Get(cs, Spawn); n > s.BusiestSpawns {
					s.BusiestSpawns, s.BusiestSpawnAt = n, l.Time
				}
			}
		case "hitch":
			if h, ok := ParseHitch(l); ok {
				s.Hitches = append(s.Hitches, h)
			}
		case "addon":
			if a, ok := ParseAddon(l); ok {
				s.Addons = append(s.Addons, a)
			}
		case "ents":
			if c, ok := ParseCensus(l); ok {
				s.Censuses = append(s.Censuses, c)
			}
		case "player":
			if p, ok := ParsePlayer(l); ok {
				s.Players = append(s.Players, p)
			}
		case "client":
			if c, ok := ParseClient(l); ok {
				s.Clients = append(s.Clients, c)
			}
		case "net":
			if n, ok := ParseNet(l); ok {
				s.Net = append(s.Net, n)
			}
		case "netwide":
			if w, ok := ParseNetWide(l); ok {
				s.NetWide = append(s.NetWide, w)
			}
		}
	}
	sort.SliceStable(s.Hitches, func(i, j int) bool { return s.Hitches[i].Ms > s.Hitches[j].Ms })
	return s
}

// ParseMinute reads a min line.
func ParseMinute(l Line) Minute {
	m := Minute{Time: l.Time, Frames: intField(l, "frames"), N50: intField(l, "n50"), N100: intField(l, "n100"),
		AI: -1, LineNo: l.LineNo}
	m.Seconds, _ = l.Float("s")
	m.WorstMs, _ = l.Float("worst")
	t33, ok33 := l.Float("t33")
	t50, ok50 := l.Float("t50")
	t100, ok100 := l.Float("t100")
	if ok33 && ok50 && ok100 {
		m.HasSlow, m.T33, m.T50, m.T100 = true, t33, t50, t100
	}
	if w, ok := l.Float("world"); ok && w >= 0 {
		m.World = w
	}
	if a, ok := l.Float("ai"); ok && a >= 0 {
		m.AI = int(a)
	}
	return m
}

func intField(l Line, key string) int {
	f, _ := l.Float(key)
	return int(f)
}

// Addon is one loaded addon as the game reports it: GUID and addon ID (the name the engine uses for it).
type Addon struct {
	GUID, ID string
	Vanilla  bool
}

// ParseAddon reads an addon line.
func ParseAddon(l Line) (Addon, bool) {
	if l.Kind != "addon" || l.Fields["guid"] == "" || l.Fields["id"] == "" {
		return Addon{}, false
	}
	return Addon{GUID: strings.ToUpper(l.Fields["guid"]), ID: l.Fields["id"], Vanilla: l.Fields["vanilla"] == "1"}, true
}

// Census is one pass of the entity census: dynamic entities in the world by the addon that defines their prefab.
// Entities a mod spawns from vanilla prefabs count as vanilla.
type Census struct {
	Time     time.Time // end of the pass; zero without timestamps
	Why      string    // timer or hitch
	Total    int       // all dynamic entities, NoPrefab included
	Vanilla  int
	NoPrefab int // placed in the world without prefab; stays the same during a session
	Unknown  int // prefab without a known addon
	Mods     []ModCount
	More     int // mods left out of Mods
	MoreSum  int // their entities
	Seconds  int // duration of the pass
	MaxMs    int // the census' most expensive frame
}

// ModCount is the number of entities of one addon.
type ModCount struct {
	ID    string
	Count int
}

// WithPrefab is the number of entities that have a prefab, the part that changes during a session.
func (c Census) WithPrefab() int { return c.Total - c.NoPrefab }

// ModsSum is the number of entities from mods, those left out of Mods included.
func (c Census) ModsSum() int {
	n := c.MoreSum
	for _, m := range c.Mods {
		n += m.Count
	}
	return n
}

// Count returns the entities of one addon and whether it was listed.
func (c Census) Count(id string) (int, bool) {
	for _, m := range c.Mods {
		if m.ID == id {
			return m.Count, true
		}
	}
	return 0, false
}

// ParseCensus reads an ents line.
func ParseCensus(l Line) (Census, bool) {
	if l.Kind != "ents" {
		return Census{}, false
	}
	if _, ok := l.Fields["total"]; !ok {
		return Census{}, false
	}
	c := Census{
		Time: l.Time, Why: l.Fields["why"], Total: intField(l, "total"), Vanilla: intField(l, "vanilla"),
		NoPrefab: intField(l, "noprefab"), Unknown: intField(l, "unknown"), More: intField(l, "more"),
		MoreSum: intField(l, "moresum"), Seconds: intField(l, "s"), MaxMs: intField(l, "maxms"),
	}
	if v := l.Fields["mods"]; v != "" {
		for _, p := range strings.Split(v, ",") {
			id, n, ok := strings.Cut(p, ":")
			cnt, err := strconv.Atoi(n)
			if !ok || id == "" || err != nil {
				continue
			}
			c.Mods = append(c.Mods, ModCount{ID: id, Count: cnt})
		}
	}
	return c, true
}

// Nearest returns the index of the census pass closest in time to t, -1 if there is none within limit.
func Nearest(cs []Census, t time.Time, limit time.Duration) int {
	best := -1
	var bestD time.Duration
	if t.IsZero() {
		return -1
	}
	for i, c := range cs {
		if c.Time.IsZero() {
			continue
		}
		d := c.Time.Sub(t)
		if d < 0 {
			d = -d
		}
		if d <= limit && (best < 0 || d < bestD) {
			best, bestD = i, d
		}
	}
	return best
}

// Off lists the switches of huginn.json that are off ("census", ...), nil when all are on or no config line was seen.
func (s Summary) Off() []string {
	var off []string
	for _, k := range []string{"hitches", "census", "events", "eventMods", "clients"} {
		if s.Config[k] == "0" {
			off = append(off, k)
		}
	}
	return off
}

// ServerName returns the name of a server line (HGN 1 server name="..."): the text between the first quote after
// name= and the last quote, since the name may hold spaces (Huginn replaces quotes inside it).
func ServerName(text string) string {
	i := strings.Index(text, `name="`)
	j := strings.LastIndexByte(text, '"')
	if i < 0 || j < i+6 {
		return ""
	}
	return strings.TrimSpace(text[i+6 : j])
}
