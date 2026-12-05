// Package logstats parses the stats lines that the server writes with the -logStats <ms> start parameter:
//
//	DEFAULT      : FPS: 60.0, frame time (avg: 16.7 ms, min: 1.5 ms, max: 53.1 ms, mean: 16.7 ms, median: 16.7 ms),
//	  Mem: 179568 kB, Player: 1, AI: 6, AIChar: 0, Veh: 0 (0), Proj (S: 0, M: 0, G: 0 | 0),
//	  Streaming(Dynam: 93, Static: 6958, Disabled: 28 | New: 0, Del: 0, Bump: 16), [C0], PktLoss: 0/100, Rtt: 0 ms
//
// (one line in the log). The client blocks at the end appear once per connected client. Fields are read one by one,
// so new or missing fields in other game versions do not break the parser. The frame time values cover the
// interval since the previous stats line.
package logstats

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Sample is one stats line.
type Sample struct {
	Time time.Time // from the log entry; zero if the log has no timestamps
	FPS  float64
	// Frame time in milliseconds over the interval.
	FrameAvg, FrameMin, FrameMax, FrameMean, FrameMedian float64
	MemKB                                                int64
	Players, AI, AIChar, Vehicles                        int
	ProjS, ProjM, ProjG                                  int // projectile counters as named in the log
	StreamDynamic, StreamStatic, StreamDisabled          int
	StreamNew, StreamDel, StreamBump                     int
	Clients                                              []Client
}

// Client is one "[C<n>], PktLoss: a/b, Rtt: n ms" block.
type Client struct {
	ID       int
	PktLoss  int // lost packets out of PktTotal
	PktTotal int
	RttMs    int
}

var (
	fpsRe    = regexp.MustCompile(`(?:^|\s)FPS: ([0-9.]+)`)
	frameRe  = regexp.MustCompile(`frame time \(([^)]*)\)`)
	fieldRe  = regexp.MustCompile(`([A-Za-z]+): (-?[0-9.]+)`)
	clientRe = regexp.MustCompile(`\[C(\d+)\], PktLoss: (\d+)/(\d+), Rtt: (\d+) ms`)
	projRe   = regexp.MustCompile(`Proj \(([^)]*)\)`)
	streamRe = regexp.MustCompile(`Streaming\(([^)]*)\)`)
)

// Parse reads the text of a log entry (after the channel). It returns false if the text is not a stats line.
func Parse(text string) (Sample, bool) {
	var s Sample
	m := fpsRe.FindStringSubmatch(text)
	if m == nil || !strings.Contains(text, "frame time (") {
		return s, false
	}
	s.FPS = atof(m[1])

	// Grouped fields first, then cut them out so that names like "min" or "S" cannot collide with top-level ones.
	rest := text
	if g := frameRe.FindStringSubmatch(rest); g != nil {
		f := fields(g[1])
		s.FrameAvg, s.FrameMin, s.FrameMax = f["avg"], f["min"], f["max"]
		s.FrameMean, s.FrameMedian = f["mean"], f["median"]
		rest = strings.Replace(rest, g[0], "", 1)
	}
	if g := projRe.FindStringSubmatch(rest); g != nil {
		f := fields(g[1])
		s.ProjS, s.ProjM, s.ProjG = int(f["S"]), int(f["M"]), int(f["G"])
		rest = strings.Replace(rest, g[0], "", 1)
	}
	if g := streamRe.FindStringSubmatch(rest); g != nil {
		f := fields(g[1])
		s.StreamDynamic, s.StreamStatic, s.StreamDisabled = int(f["Dynam"]), int(f["Static"]), int(f["Disabled"])
		s.StreamNew, s.StreamDel, s.StreamBump = int(f["New"]), int(f["Del"]), int(f["Bump"])
		rest = strings.Replace(rest, g[0], "", 1)
	}
	for _, c := range clientRe.FindAllStringSubmatch(rest, -1) {
		s.Clients = append(s.Clients, Client{ID: atoi(c[1]), PktLoss: atoi(c[2]), PktTotal: atoi(c[3]), RttMs: atoi(c[4])})
	}
	rest = clientRe.ReplaceAllString(rest, "")

	f := fields(rest)
	s.MemKB = int64(f["Mem"])
	s.Players, s.AI, s.AIChar, s.Vehicles = int(f["Player"]), int(f["AI"]), int(f["AIChar"]), int(f["Veh"])
	return s, true
}

func fields(s string) map[string]float64 {
	out := map[string]float64{}
	for _, m := range fieldRe.FindAllStringSubmatch(s, -1) {
		if _, dup := out[m[1]]; !dup {
			out[m[1]] = atof(m[2])
		}
	}
	return out
}

func atof(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// Summary describes a series of samples.
type Summary struct {
	Count              int
	First, Last        time.Time
	FPSMin, FPSMedian  float64
	FPSMean            float64
	FrameMaxWorst      float64 // highest max frame time of any interval, ms
	MemFirstKB         int64
	MemLastKB          int64
	MemMaxKB           int64
	MemGrowthKBPerHour float64 // (last - first) / duration; 0 if the span is shorter than MinTrendSpan
	MaxPlayers, MaxAI  int
	Worst              []Sample // lowest FPS first, ties by higher max frame time
}

// MinTrendSpan is the shortest time span for which a memory growth rate is reported.
const MinTrendSpan = 10 * time.Minute

// Summarize computes a summary. worstN is the number of worst samples to keep.
func Summarize(samples []Sample, worstN int) Summary {
	var sum Summary
	sum.Count = len(samples)
	if sum.Count == 0 {
		return sum
	}
	first, last := samples[0], samples[len(samples)-1]
	sum.First, sum.Last = first.Time, last.Time
	sum.MemFirstKB, sum.MemLastKB = first.MemKB, last.MemKB

	fps := make([]float64, len(samples))
	total := 0.0
	sum.FPSMin = samples[0].FPS
	for i, s := range samples {
		fps[i] = s.FPS
		total += s.FPS
		sum.FPSMin = min(sum.FPSMin, s.FPS)
		sum.FrameMaxWorst = max(sum.FrameMaxWorst, s.FrameMax)
		sum.MemMaxKB = max(sum.MemMaxKB, s.MemKB)
		sum.MaxPlayers = max(sum.MaxPlayers, s.Players)
		sum.MaxAI = max(sum.MaxAI, s.AI)
	}
	sum.FPSMean = total / float64(len(samples))
	sort.Float64s(fps)
	if n := len(fps); n%2 == 1 {
		sum.FPSMedian = fps[n/2]
	} else {
		sum.FPSMedian = (fps[n/2-1] + fps[n/2]) / 2
	}

	if span := last.Time.Sub(first.Time); span >= MinTrendSpan {
		sum.MemGrowthKBPerHour = float64(last.MemKB-first.MemKB) / span.Hours()
	}

	worst := make([]Sample, len(samples))
	copy(worst, samples)
	sort.SliceStable(worst, func(i, j int) bool {
		if worst[i].FPS != worst[j].FPS {
			return worst[i].FPS < worst[j].FPS
		}
		return worst[i].FrameMax > worst[j].FrameMax
	})
	sum.Worst = worst[:min(worstN, len(worst))]
	return sum
}
