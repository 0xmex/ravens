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
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Sample is one stats line.
type Sample struct {
	Time   time.Time // from the log entry; zero if the log has no timestamps
	LineNo int       // line in console.log, 0 if unknown
	FPS    float64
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

// SpikeMs is the max frame time from which an interval counts as a hitch interval. A frame of 100 ms or more is a
// visible stutter for players even when the average FPS looks fine.
const SpikeMs = 100.0

// MinTrendSpan is the shortest time span for which a memory growth rate is reported.
const MinTrendSpan = 10 * time.Minute

// MinLoadSamples is the smallest number of samples for a load relation.
const MinLoadSamples = 10

// MinEntitySpread is the smallest difference between the lowest and highest dynamic entity count for a load
// relation. Below it the slope only scales noise (a 2 min test session with 327-336 entities gave -177 ms per 1000).
const MinEntitySpread = 1000

// Summary describes a series of samples.
type Summary struct {
	Count       int
	First, Last time.Time
	// Interval is the median time between two stats lines as seen in the log; 0 without timestamps.
	Interval          time.Duration
	FPSMin, FPSMedian float64
	FPSMean           float64
	// Max frame time per interval, in ms: the worst value and percentiles over all intervals.
	FrameMaxWorst                         float64
	FrameMaxP50, FrameMaxP95, FrameMaxP99 float64
	// Spikes is the number of intervals whose max frame time reached SpikeMs.
	Spikes             int
	MemFirstKB         int64
	MemLastKB          int64
	MemMaxKB           int64
	MemGrowthKBPerHour float64 // (last - first) / duration; 0 if the span is shorter than MinTrendSpan
	MaxPlayers, MaxAI  int
	MaxAIChar, MaxVeh  int
	// Dynamic entities (Streaming Dynam) seen over the session.
	EntitiesMin, EntitiesMax int
	Load                     Load
	Worst                    []Sample // highest max frame time first, ties by lower FPS
}

// Load relates the average frame time to the number of dynamic entities (least squares over all samples).
type Load struct {
	Valid bool
	// MsPer1000 is the change of the average frame time in ms per 1000 additional dynamic entities.
	MsPer1000 float64
	// R is the correlation coefficient (-1..1); values near 0 mean the entity count does not explain the frame time.
	R float64
}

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
	sum.EntitiesMin, sum.EntitiesMax = first.StreamDynamic, first.StreamDynamic

	fps := make([]float64, len(samples))
	fmax := make([]float64, len(samples))
	total := 0.0
	sum.FPSMin = samples[0].FPS
	for i, s := range samples {
		fps[i], fmax[i] = s.FPS, s.FrameMax
		total += s.FPS
		sum.FPSMin = min(sum.FPSMin, s.FPS)
		sum.FrameMaxWorst = max(sum.FrameMaxWorst, s.FrameMax)
		if s.FrameMax >= SpikeMs {
			sum.Spikes++
		}
		sum.MemMaxKB = max(sum.MemMaxKB, s.MemKB)
		sum.MaxPlayers = max(sum.MaxPlayers, s.Players)
		sum.MaxAI = max(sum.MaxAI, s.AI)
		sum.MaxAIChar = max(sum.MaxAIChar, s.AIChar)
		sum.MaxVeh = max(sum.MaxVeh, s.Vehicles)
		sum.EntitiesMin = min(sum.EntitiesMin, s.StreamDynamic)
		sum.EntitiesMax = max(sum.EntitiesMax, s.StreamDynamic)
	}
	sum.FPSMean = total / float64(len(samples))
	sort.Float64s(fps)
	sum.FPSMedian = Percentile(fps, 50)
	sort.Float64s(fmax)
	sum.FrameMaxP50, sum.FrameMaxP95, sum.FrameMaxP99 = Percentile(fmax, 50), Percentile(fmax, 95), Percentile(fmax, 99)
	sum.Interval = interval(samples)
	sum.Load = load(samples)

	if span := last.Time.Sub(first.Time); span >= MinTrendSpan {
		sum.MemGrowthKBPerHour = float64(last.MemKB-first.MemKB) / span.Hours()
	}

	worst := make([]Sample, len(samples))
	copy(worst, samples)
	sort.SliceStable(worst, func(i, j int) bool {
		if worst[i].FrameMax != worst[j].FrameMax {
			return worst[i].FrameMax > worst[j].FrameMax
		}
		return worst[i].FPS < worst[j].FPS
	})
	sum.Worst = worst[:min(worstN, len(worst))]
	return sum
}

// Percentile returns the p-th percentile (0..100) of sorted values, interpolating between neighbours.
func Percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	pos := p / 100 * float64(n-1)
	lo := int(pos)
	if lo >= n-1 {
		return sorted[n-1]
	}
	return sorted[lo] + (sorted[lo+1]-sorted[lo])*(pos-float64(lo))
}

// interval returns the median gap between consecutive timestamped samples.
func interval(samples []Sample) time.Duration {
	var gaps []float64
	for i := 1; i < len(samples); i++ {
		a, b := samples[i-1].Time, samples[i].Time
		if a.IsZero() || b.IsZero() {
			continue
		}
		if d := b.Sub(a); d > 0 {
			gaps = append(gaps, float64(d))
		}
	}
	if len(gaps) == 0 {
		return 0
	}
	sort.Float64s(gaps)
	return time.Duration(Percentile(gaps, 50))
}

// load fits avg frame time = a + b * entities.
func load(samples []Sample) Load {
	if len(samples) < MinLoadSamples {
		return Load{}
	}
	lo, hi := samples[0].StreamDynamic, samples[0].StreamDynamic
	for _, s := range samples {
		lo, hi = min(lo, s.StreamDynamic), max(hi, s.StreamDynamic)
	}
	if hi-lo < MinEntitySpread {
		return Load{}
	}
	var n, sx, sy, sxx, syy, sxy float64
	for _, s := range samples {
		x, y := float64(s.StreamDynamic), s.FrameAvg
		n++
		sx += x
		sy += y
		sxx += x * x
		syy += y * y
		sxy += x * y
	}
	vx := n*sxx - sx*sx
	vy := n*syy - sy*sy
	if vx <= 0 || vy <= 0 {
		return Load{}
	}
	cov := n*sxy - sx*sy
	return Load{Valid: true, MsPer1000: cov / vx * 1000, R: cov / math.Sqrt(vx*vy)}
}
