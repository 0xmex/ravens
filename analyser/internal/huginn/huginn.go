// Package huginn reads the lines that the Huginn mod prints into console.log (SCRIPT channel):
//
//	HGN 1 start version=0.1.0
//	HGN 1 min s=60 frames=3598 worst=124.3 n50=2 n100=1 mem=185432 self=0
//	HGN 1 stop s=180 frames=10790 worst=124.3
//
// Each line is "HGN <format version> <kind>" followed by key=value fields. Unknown kinds and keys are kept, so newer
// mod versions do not break older analysers; lines with a format version this package does not know are counted.
package huginn

import (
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
	l := Line{Version: v, Kind: f[2], Fields: map[string]string{}}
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
	Minutes          int    // number of min lines
	Seconds          int    // seconds covered by the min lines
	Frames           int
	WorstMs          float64
	WorstAt          time.Time
	N50, N100        int // frames of 50 / 100 ms or more
	SelfMs           int // Huginn's own time over all min lines
	UnknownVersion   int // lines with a format version newer than Version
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
		case "min":
			s.Minutes++
			s.Seconds += intField(l, "s")
			s.Frames += intField(l, "frames")
			s.N50 += intField(l, "n50")
			s.N100 += intField(l, "n100")
			s.SelfMs += intField(l, "self")
			if w, ok := l.Float("worst"); ok && w > s.WorstMs {
				s.WorstMs, s.WorstAt = w, l.Time
			}
		}
	}
	return s
}

func intField(l Line, key string) int {
	f, _ := l.Float(key)
	return int(f)
}
