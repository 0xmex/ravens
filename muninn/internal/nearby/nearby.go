// Package nearby keeps the log messages written shortly before and during a Huginn hitch: what the engine and the
// mods logged in the seconds around a long frame. A hitch line comes a few seconds after the hitch (Huginn waits
// for the seconds after it), so the messages are taken from a buffer of the most recent ones when the line is read.
package nearby

import (
	"sort"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logfile"
	"github.com/ravens-arma/ravens/muninn/internal/logmsg"
)

const (
	// Before is how long before the first hitch frame messages count.
	Before = 2 * time.Second
	// bufSize is how many recent messages are kept; a flood beyond it in the window is reported as cut.
	bufSize = 1000
	// MaxGroups is how many message kinds are kept per hitch, loudest first.
	MaxGroups = 8
)

// Line is one kind of message near a hitch: the same channel, level and text once numbers are taken out.
type Line struct {
	OffsetMs int64 // first one, relative to the first hitch frame (negative: before it)
	Count    int
	Channel  string
	Level    byte
	Text     string // the first one, an exception with its reason
	LineNo   int
}

// Near is what was logged around one hitch.
type Near struct {
	Lines []Line // in order of their first line, at most MaxGroups (the loudest)
	Total int    // messages in the window
	Kinds int    // message kinds in the window
	Cut   bool   // the window held more messages than the buffer: the earliest are missing
}

type entry struct {
	t      time.Time
	e      logfile.Entry
	reason string // for an exception: its "Reason:" line
}

// Collector buffers recent messages; Hitch takes the ones around a hitch.
type Collector struct {
	buf  []entry
	next int
	full bool
	last int          // index of the last message, -1 before the first
	By   map[int]Near // by the hitch line's line number
}

// NewCollector returns an empty collector.
func NewCollector() *Collector {
	return &Collector{buf: make([]entry, bufSize), last: -1, By: map[int]Near{}}
}

// Add takes one log entry.
func (c *Collector) Add(e logfile.Entry) {
	if c == nil {
		return
	}
	if e.Channel == "" {
		// the reason of a script exception follows on a line of its own
		if c.last >= 0 && c.buf[c.last].e.Text == logmsg.VMException && c.buf[c.last].reason == "" {
			if r, ok := strings.CutPrefix(strings.TrimSpace(e.Text), "Reason:"); ok {
				c.buf[c.last].reason = strings.TrimSpace(r)
			}
		}
		return
	}
	if !e.HasTime || !logmsg.IsMessage(e) {
		return
	}
	c.buf[c.next] = entry{t: e.Time, e: e}
	c.last = c.next
	c.next = (c.next + 1) % bufSize
	if c.next == 0 {
		c.full = true
	}
}

// Hitch takes the messages from Before ahead of the first hitch frame (the hitch line's time minus its delay) up to
// the hitch line, and keeps them under the hitch line's number.
func (c *Collector) Hitch(lineNo int, lineTime time.Time, delay time.Duration) {
	if c == nil || lineTime.IsZero() {
		return
	}
	first := lineTime.Add(-delay)
	from := first.Add(-Before)
	n := c.next
	if c.full {
		n = bufSize
	}
	var near Near
	groups := map[string]*Line{}
	var order []*Line
	oldest := true
	for i := 0; i < n; i++ {
		x := c.buf[(c.next-n+i+bufSize)%bufSize] // oldest first
		if x.t.Before(from) {
			oldest = false
			continue
		}
		if x.t.After(lineTime) {
			continue
		}
		near.Total++
		text := x.e.Text
		if x.reason != "" {
			text += ": " + x.reason
		}
		key := x.e.Channel + "\x00" + string(x.e.Level) + "\x00" + logmsg.Normalize(text)
		g := groups[key]
		if g == nil {
			g = &Line{OffsetMs: x.t.Sub(first).Milliseconds(), Channel: x.e.Channel, Level: x.e.Level, Text: text, LineNo: x.e.LineNo}
			groups[key] = g
			order = append(order, g)
		}
		g.Count++
	}
	if near.Total == 0 {
		return
	}
	// the buffer was full and its oldest message is still inside the window: earlier ones are lost
	near.Cut = c.full && oldest
	near.Kinds = len(order)
	keep := append([]*Line(nil), order...)
	sort.SliceStable(keep, func(i, j int) bool { return Rank(*keep[i]) > Rank(*keep[j]) })
	if len(keep) > MaxGroups {
		keep = keep[:MaxGroups]
	}
	sort.SliceStable(keep, func(i, j int) bool { return keep[i].LineNo < keep[j].LineNo })
	for _, g := range keep {
		near.Lines = append(near.Lines, *g)
	}
	c.By[lineNo] = near
}

// Rank orders message kinds for keeping: exceptions and errors before warnings before the rest, then by count.
func Rank(l Line) int {
	w := 0
	switch {
	case strings.HasPrefix(l.Text, logmsg.VMException):
		w = 3
	case l.Level == 'E' || l.Level == 'F':
		w = 2
	case l.Level == 'W':
		w = 1
	}
	return w*1_000_000 + min(l.Count, 999_999)
}
