// Package report builds Muninn's reports from session logs. It reads from streams only, so the same code serves the
// command line program and the browser page (WebAssembly).
package report

import (
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/addons"
	"github.com/ravens-arma/ravens/muninn/internal/cliparams"
	"github.com/ravens-arma/ravens/muninn/internal/huginn"
	"github.com/ravens-arma/ravens/muninn/internal/logfile"
	"github.com/ravens-arma/ravens/muninn/internal/logmsg"
	"github.com/ravens-arma/ravens/muninn/internal/logstats"
	"github.com/ravens-arma/ravens/muninn/internal/modperf"
	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
	"github.com/ravens-arma/ravens/muninn/internal/nearby"
	"github.com/ravens-arma/ravens/muninn/internal/startup"
)

// Version is the Ravens version; Huginn and Muninn share one number (CHANGELOG.md).
const Version = "0.11.26"

// Input is one session log: a name for the report (path or file name) and its console.log content.
type Input struct {
	Name string
	R    io.Reader
	Mods ModSource // downloaded mod packages, nil if none were given
}

const (
	recommendedLogStats = 10000
	// bareLogStats is the interval of -logStats without a value: "logs every seconds" (BI wiki, Startup Parameters).
	bareLogStats = 1000
	worstN       = 5 // worst intervals in the text report
	// recommendedMaxFPS is the top of Bohemia's -maxFPS range for dedicated servers ("as of 0.9.8 it is heavily
	// recommended to use this startup parameter, set to a value in the 60..120 range", BI wiki, Server Hosting).
	recommendedMaxFPS = 120
	// loadTolerance is the relative difference in peak players or AI above which two sessions are not comparable
	// without care.
	loadTolerance = 0.25
)

// gameVersionRe: the game's version at start-up (INIT channel).
var gameVersionRe = regexp.MustCompile(`^Creating game instance\(.*\), version (\S+) built`)

type session struct {
	path    string // name shown in the report
	header  logfile.Header
	format  logfile.TimeFormat
	params  cliparams.Params
	hasCLI  bool
	game    string // the game's version, from "Creating game instance(...), version X built"
	samples []logstats.Sample
	addons  addons.Set
	huginn  []huginn.Line
	hgn     huginn.Summary
	lines   int

	addonsFromHuginn bool // addon list from Huginn's addon lines, not the gproj lines
	msgs             *logmsg.Collector
	start            startup.Collector
	mods             *modperf.Collector // other mods' performance lines
	near             *nearby.Collector  // log messages around Huginn's hitches
	disc             discCollector      // player connections that ended (RPL lines)
}

func read(in Input) (*session, error) {
	r := logfile.NewReader(in.R)
	s := &session{path: in.Name, addons: addons.Set{}, msgs: logmsg.NewCollector(), mods: modperf.NewCollector(),
		near: nearby.NewCollector()}
	// The engine lists the addons twice: "Available addons:" (everything in -addonsDir) and then "Loaded addons:"
	// (the modset). Seen on the test server, 6 December 2026: 243 available, 11 loaded.
	available, loaded := addons.Set{}, addons.Set{}
	inLoaded := false
	for {
		e, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		s.lines++
		s.msgs.Add(e)
		s.start.Add(e)
		s.mods.Add(e)
		s.near.Add(e)
		s.disc.Add(e)
		switch e.Channel {
		case "ENGINE":
			if !s.hasCLI && strings.HasPrefix(e.Text, cliparams.Prefix) {
				s.params = cliparams.Parse(e.Text).Redacted()
				s.hasCLI = true
			} else if a, ok := addons.Parse(e.Text); ok {
				if inLoaded {
					loaded.Add(a)
				} else {
					available.Add(a)
				}
			} else if e.Text == "Loaded addons:" {
				inLoaded = true
			} else if e.Text == "Available addons:" {
				inLoaded = false
			}
		case "INIT":
			if m := gameVersionRe.FindStringSubmatch(e.Text); m != nil && s.game == "" {
				s.game = m[1]
			}
		case "SCRIPT":
			if l, ok := huginn.Parse(e.Text); ok {
				l.LineNo = e.LineNo
				if e.HasTime {
					l.Time = e.Time
				}
				s.huginn = append(s.huginn, l)
				if l.Kind == "hitch" && e.HasTime {
					delay, _ := l.Float("delay")
					s.near.Hitch(e.LineNo, e.Time, time.Duration(delay)*time.Millisecond)
				}
			}
		case "DEFAULT":
			if sm, ok := logstats.Parse(e.Text); ok {
				sm.LineNo = e.LineNo
				if e.HasTime {
					sm.Time = e.Time
				}
				s.samples = append(s.samples, sm)
			}
		}
	}
	s.header, s.format = r.Header(), r.Format()
	s.addons = loaded
	if len(loaded) == 0 {
		s.addons = available // older engine or a log cut at the top
	}
	s.hgn = huginn.Summarize(s.huginn)
	if len(s.addons) == 0 {
		// No gproj lines (-logLevel warning, or a log cut at the top): take the modset Huginn printed.
		for _, a := range s.hgn.Addons {
			s.addons.Add(addons.Addon{Name: a.ID, GUID: a.GUID})
			s.addonsFromHuginn = true
		}
	}
	return s, nil
}

// maxFPS returns the -maxFPS cap, 0 if not set or not a number.
// isClient reports whether the log is a game client's, not a server's: its command line connects to a server
// (-client <address>) or starts the game's own executable (ArmaReforgerSteam.exe and the like, -exe on Proton). Seen
// in Ben's -maxFPS lab, 12 December 2026: Muninn took a client log for a server's and asked for -maxFPS and Huginn.
func (s *session) isClient() bool {
	if !s.hasCLI {
		return false
	}
	if _, ok := s.params.Get("client"); ok {
		return true
	}
	if exe, ok := s.params.Get("exe"); ok {
		e := strings.ToLower(exe)
		return strings.Contains(e, "armareforger") && !strings.Contains(e, "server")
	}
	return false
}

func (s *session) maxFPS() float64 {
	v, ok := s.params.Get("maxFPS")
	if !ok {
		return 0
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return 0
	}
	return f
}

// Analysis is one session, read once and evaluated, for the text report and findings.json.
type Analysis struct {
	s          *session
	sum        logstats.Summary // Worst holds up to max(worstN, opts.Intervals) samples
	findings   []Finding        // the requirement hints
	net        logstats.NetSummary
	hn         netHuginn
	opts       Options
	msgs       logmsg.Summary
	start      startup.Summary
	ix         *modpkg.Index     // the packages' files, nil without Input.Mods
	pkgs       []modpkg.Package  // read from Input.Mods, nil without
	missing    []string          // modset GUIDs without a package (only with Input.Mods)
	mods       modperf.Summary   // other mods' performance lines
	cx         logstats.Summary  // CryneX's health values as samples
	cl         clientSummary     // Huginn's client probe
	disc       []Disconnect      // player connections that ended, with their values before
	modReports []ModReport       // per mod, for its author; built on first use
	latest     map[string]string // mod GUID -> current Workshop version (muninn -workshop), nil when not checked
}

// Options set the length of the lists in findings.json. The text report does not change with them.
type Options struct {
	Intervals int `json:"worst_intervals"` // worst -logStats intervals
	Hitches   int `json:"hitches"`         // Huginn hitches, worst first
	Messages  int `json:"messages"`        // loudest message groups
}

// MaxList is the longest list Options allow, so findings.json stays small enough for a chat.
const MaxList = 100

// DefaultOptions are the list lengths used when none are given.
var DefaultOptions = Options{Intervals: 10, Hitches: 10, Messages: 10}

// Check returns an error when a list length is outside 0..MaxList (0 leaves the list out).
func (o Options) Check() error {
	if o.Intervals < 0 || o.Intervals > MaxList || o.Hitches < 0 || o.Hitches > MaxList || o.Messages < 0 || o.Messages > MaxList {
		return fmt.Errorf("list lengths must be between 0 and %d (intervals %d, hitches %d, messages %d)", MaxList,
			o.Intervals, o.Hitches, o.Messages)
	}
	return nil
}

// Analyse reads and evaluates one session with the default options.
func Analyse(in Input) (*Analysis, error) { return AnalyseWith(in, DefaultOptions) }

// AnalyseWith reads and evaluates one session.
func AnalyseWith(in Input, opts Options) (*Analysis, error) {
	if err := opts.Check(); err != nil {
		return nil, err
	}
	s, err := read(in)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", in.Name, err)
	}
	sum := logstats.Summarize(s.samples, max(worstN, opts.Intervals))
	a := &Analysis{s: s, sum: sum, findings: hints(s, sum), opts: opts}
	a.pkgs, a.missing = loadPackages(in.Mods, s)
	var ix *modpkg.Index
	if a.pkgs != nil {
		ix = modpkg.NewIndex(loadOrder(a.pkgs, s))
	}
	a.ix = ix
	a.msgs = s.msgs.Summarize(ix)
	a.start = s.start.Summary()
	a.mods = s.mods.Summary()
	a.cx = logstats.Summarize(crynexSamples(a.mods.Health), 0)
	a.cl = summarizeClients(s)
	a.net = logstats.Network(s.samples)
	a.disc = disconnects(s.disc.ends, s.samples, a.net)
	a.hn = summarizeNet(s, a.cl)
	return a, nil
}

// Run prints the report of one session.
func Run(in Input, w io.Writer) error {
	a, err := Analyse(in)
	if err != nil {
		return err
	}
	return a.Text(w)
}

// Text prints the report (report.txt).
func (a *Analysis) Text(w io.Writer) error {
	s, sum := a.s, a.sum
	path := s.path
	p := func(format string, a ...any) { fmt.Fprintf(w, format+"\n", a...) }

	p("Muninn (Ravens) - %s", path)
	p("")
	p("SESSION")
	if s.hgn.ServerName != "" {
		p("  server       %s (Huginn; not in findings.json)", s.hgn.ServerName)
	}
	if s.header.Found {
		p("  started      %s (UTC%s)", s.header.Start.Format("2006-01-02 15:04:05"), offset(s.header.Offset()))
	}
	if s.isClient() {
		p("  kind         a game client's log: the server's findings (start parameters, Huginn, frame times) are left out")
	}
	p("  log lines    %d, timestamps: %s", s.lines, s.format)
	if s.hasCLI {
		p("  command line %s", s.params)
	}
	if len(s.addons) > 0 {
		from := ""
		if s.addonsFromHuginn {
			from = " (from Huginn, the gproj lines are missing)"
		}
		if off := s.addons.OfficialNames(); len(off) > 0 {
			p("  addons       %d loaded%s: %d mods, game and DLC %s", len(s.addons), from, s.addons.Mods(), strings.Join(off, ", "))
		} else {
			p("  addons       %d loaded%s", len(s.addons), from)
		}
	}

	a.printAdvice(p)

	p("")
	p("REQUIREMENTS")
	for _, f := range a.findings {
		p("  ! %s", f.Text)
	}
	if len(a.findings) == 0 {
		p("  ok (stats every %s or finer, dated timestamps)", time.Duration(recommendedLogStats)*time.Millisecond)
	}

	a.printModset(p)
	a.printStartup(p)

	p("")
	printHuginn(p, s)
	a.printClients(p)

	a.printMessages(p)
	a.printModReports(p)

	p("")
	p("SERVER PERFORMANCE (-logStats)")
	if sum.Count == 0 {
		p("  no stats lines found")
		if len(a.mods.Health) > 0 {
			p("  the FPS estimates of %s follow below", modperf.CryneX)
		}
		a.printNetwork(p, false)
		a.printOtherMods(p)
		a.printTimeline(p)
		return nil
	}
	multiDay := !sum.First.IsZero() && sum.First.YearDay() != sum.Last.YearDay()
	if !sum.First.IsZero() {
		p("  range        %s - %s (%s), %d samples, one every %s", stamp(sum.First, multiDay), stamp(sum.Last, multiDay),
			sum.Last.Sub(sum.First).Round(time.Second), sum.Count, sum.Interval.Round(100*time.Millisecond))
	} else {
		p("  samples      %d (no timestamps)", sum.Count)
	}
	p("  frame time   max per interval: median %.1f ms, p95 %.1f ms, p99 %.1f ms, worst %.1f ms",
		sum.FrameMaxP50, sum.FrameMaxP95, sum.FrameMaxP99, sum.FrameMaxWorst)
	p("  hitches      %d of %d intervals (%.1f%%) had a frame of %.0f ms or more",
		sum.Spikes, sum.Count, pct(sum.Spikes, sum.Count), logstats.SpikeMs)
	fps := fmt.Sprintf("  FPS          min %.1f, median %.1f, mean %.1f", sum.FPSMin, sum.FPSMedian, sum.FPSMean)
	if c := s.maxFPS(); c > 0 {
		fps += fmt.Sprintf(" (cap %.0f, median at %.0f%% of it)", c, sum.FPSMedian/c*100)
	}
	p("%s", fps)
	p("  peak load    players %d, AI %d, AI characters %d, vehicles %d", sum.MaxPlayers, sum.MaxAI, sum.MaxAIChar, sum.MaxVeh)
	if sum.EntitiesMax > 0 {
		p("  entities     dynamic %d - %d", sum.EntitiesMin, sum.EntitiesMax)
	}
	if sum.Load.Valid {
		p("  entity load  %+.2f ms avg frame time per 1000 dynamic entities (r = %.2f%s)",
			sum.Load.MsPer1000, sum.Load.R, strength(sum.Load.R))
	}
	p("  memory       first %s, last %s, max %s (what the engine counts, -logStats Mem; the process uses several",
		mb(sum.MemFirstKB), mb(sum.MemLastKB), mb(sum.MemMaxKB))
	p("               times more, 1.3 GB against 187 MB on an idle vanilla test server; use it for the trend)")
	if sum.MemGrowthKBPerHour != 0 {
		p("  memory trend %+.1f MB per hour", sum.MemGrowthKBPerHour/1024)
	}
	p("  worst intervals (highest max frame time):")
	for _, sm := range sum.Worst[:min(worstN, len(sum.Worst))] {
		when := "--"
		if !sm.Time.IsZero() {
			when = stamp(sm.Time, multiDay)
		}
		p("    %s  max %7.1f ms  avg %6.1f ms  FPS %5.1f  players %d  AI %d  entities %d",
			when, sm.FrameMax, sm.FrameAvg, sm.FPS, sm.Players, sm.AI, sm.StreamDynamic)
	}
	a.printNetwork(p, multiDay)
	a.printOtherMods(p)
	a.printTimeline(p)
	return nil
}

// settingsText describes the huginn.json settings in effect.
func settingsText(h huginn.Summary) string {
	text := "all switches on"
	if off := h.Off(); len(off) > 0 {
		text = "switched off: " + strings.Join(off, ", ")
	}
	if h.Config["census"] != "0" {
		switch m := h.Config["censusMinutes"]; m {
		case "", "5":
		case "0":
			text += ", entities counted only after hitches"
		default:
			text += ", entities counted every " + m + " minutes"
		}
	}
	return text
}

// printHuginn prints the section for the Huginn mod's lines.
func printHuginn(p func(string, ...any), s *session) {
	p("HUGINN (mod)")
	if len(s.huginn) == 0 {
		p("  no Huginn lines (mod not loaded, or -logLevel hides them)")
		return
	}
	h := s.hgn
	if h.ModVersion != "" {
		p("  version      %s", h.ModVersion)
	}
	if h.Config != nil {
		p("  settings     huginn.json %s, %s", h.Config["file"], settingsText(h))
		switch h.Config["file"] {
		case "broken":
			p("  ! huginn.json could not be read, Huginn ran with the defaults")
		case "unwritable":
			p("  ! huginn.json could not be written, Huginn ran with the defaults")
		}
	}
	if h.Minutes > 0 {
		fps := 0.0
		if h.Seconds > 0 {
			fps = float64(h.Frames) / float64(h.Seconds)
		}
		at := ""
		if !h.WorstAt.IsZero() {
			at = " (minute ending " + h.WorstAt.Format("15:04:05") + ")"
		}
		p("  measured     %d minutes, %d frames, %.1f FPS on average", h.Minutes, h.Frames, fps)
		p("  worst frame  %.1f ms%s", h.WorstMs, at)
		p("  long frames  %d of 50 ms or more, %d of 100 ms or more", h.N50, h.N100)
		p("  own cost     %d ms in total for its log lines and entity counts", h.SelfMs)
	}
	if h.Events > 0 || len(h.Hitches) > 0 {
		events := h.Events
		if events < len(h.Hitches) {
			events = len(h.Hitches) // min line of the last minute missing
		}
		p("  hitches      %d events (a frame of 100 ms or 3x the normal frame time)", events)
		if h.Suppressed > 0 {
			p("  ! %d events without a detail line (limit of %d lines per hour reached)", h.Suppressed, 60)
		}
		const show = 10
		for i, x := range h.Hitches {
			if i == show {
				p("    ... %d more", len(h.Hitches)-show)
				break
			}
			when := "--"
			if !x.Time.IsZero() {
				when = x.Time.Format("15:04:05.000")
			}
			p("    %s  %6.0f ms  %d frames  normal %5.1f ms  players %s  AI soldiers %s  worst in the %ds before %s%s",
				when, x.Ms, x.Frames, x.BaseMs, count(x.Players), count(x.AI),
				max(len(x.SecWorst)-huginn.EventSeconds, 0), beforeText(x), censusNear(h.Censuses, x.Time))
			if x.HasEvents {
				p("      %s", eventsText(x))
			}
			printNear(p, s.near.By[x.LineNo])
		}
		printHitchEvents(p, h)
	}
	printEventTotals(p, h)
	printCensus(p, s)
	if !h.Stopped {
		p("  ! no stop line: the server did not shut down cleanly, or the log was copied while it ran")
	}
	if h.UnknownVersion > 0 {
		p("  ! %d lines in a newer Huginn format, update Muninn", h.UnknownVersion)
	}
}

// eventNames are the event kinds in report order, with their names in the report.
var eventNames = []struct{ kind, one, many string }{
	{huginn.Spawn, "character spawn", "character spawns"},
	{huginn.Edit, "editable entity registered", "editable entities registered"},
	{huginn.Death, "death", "deaths"},
	{huginn.Join, "join", "joins"},
	{huginn.Left, "leave", "leaves"},
	{huginn.PSpawn, "player spawn", "player spawns"},
}

// eventList names the counts, e.g. "6 character spawns, 1 join"; "nothing" when empty.
func eventList(cs []huginn.Count) string {
	var parts []string
	for _, e := range eventNames {
		n := huginn.Get(cs, e.kind)
		if n == 1 {
			parts = append(parts, "1 "+e.one)
		} else if n > 1 {
			parts = append(parts, fmt.Sprintf("%d %s", n, e.many))
		}
	}
	if len(parts) == 0 {
		return "nothing"
	}
	return strings.Join(parts, ", ")
}

// eventsText is the second line of a hitch: what happened in its frames and before.
func eventsText(x huginn.Hitch) string {
	t := "during: " + eventList(x.During)
	if len(x.Mods) > 0 {
		var mods []string
		for _, m := range x.Mods {
			mods = append(mods, fmt.Sprintf("%s %d", m.Name, m.N))
		}
		t += " (prefabs from " + strings.Join(mods, ", ") + ")"
	}
	return t + "; 10 s before: " + eventList(x.Before)
}

// hitchStats sums up the events of the hitch lines: hitches with event fields, those with spawns or new editable
// entities in the hitch frames, and the mods involved, most hitches first.
func hitchStats(h huginn.Summary) (with, spawning int, mods []huginn.Count) {
	tally := map[string]int{} // hitches a mod was involved in
	for _, x := range h.Hitches {
		if !x.HasEvents {
			continue
		}
		with++
		if huginn.Get(x.During, huginn.Spawn)+huginn.Get(x.During, huginn.Edit) > 0 {
			spawning++
		}
		for _, m := range x.Mods {
			if m.Name != "vanilla" && m.Name != "more" {
				tally[m.Name]++
			}
		}
	}
	for m, n := range tally {
		mods = append(mods, huginn.Count{Name: m, N: n})
	}
	sort.Slice(mods, func(i, j int) bool {
		if mods[i].N != mods[j].N {
			return mods[i].N > mods[j].N
		}
		return mods[i].Name < mods[j].Name
	})
	return with, spawning, mods
}

// spawnHeavy tells whether most hitches came with spawns (at least two hitches with event fields).
func spawnHeavy(with, spawning int) bool { return with >= 2 && spawning*2 >= with }

// printHitchEvents sums up the events of the hitch lines: the mods involved and whether hitches come with spawns.
func printHitchEvents(p func(string, ...any), h huginn.Summary) {
	with, spawning, mods := hitchStats(h)
	if with == 0 {
		return
	}
	if len(mods) > 0 {
		var parts []string
		for _, m := range mods {
			parts = append(parts, fmt.Sprintf("%s %d", m.Name, m.N))
		}
		p("  mods in hitch frames (hitches whose spawned, killed or registered entities have prefabs from the mod):")
		p("    %s", strings.Join(parts, ", "))
	}
	if spawnHeavy(with, spawning) {
		p("  ! %d of %d hitches had spawns or new editable entities in the hitch frame: look at what spawns them", spawning, with)
	}
}

// printEventTotals prints the events of the session from the minute lines.
func printEventTotals(p func(string, ...any), h huginn.Summary) {
	if h.EventTotals == nil {
		return
	}
	var cs []huginn.Count
	for k, n := range h.EventTotals {
		cs = append(cs, huginn.Count{Name: k, N: n})
	}
	p("  events       %s", eventList(cs))
	if h.BusiestSpawns > 0 {
		at := ""
		if !h.BusiestSpawnAt.IsZero() {
			at = " (minute ending " + h.BusiestSpawnAt.Format("15:04:05") + ")"
		}
		p("               most character spawns in one minute: %d%s", h.BusiestSpawns, at)
	}
}

// censusNearLimit is how far a census pass may be from a hitch to be shown with it (a pass takes about 20 s and
// starts after the 5 s event window).
const censusNearLimit = 2 * time.Minute

// censusNear names the entities of the census pass closest to a hitch.
func censusNear(cs []huginn.Census, t time.Time) string {
	i := huginn.Nearest(cs, t, censusNearLimit)
	if i < 0 {
		return ""
	}
	c := cs[i]
	return fmt.Sprintf("  entities %d (mods %d)", c.WithPrefab(), c.ModsSum())
}

// printCensus prints the entities per addon from Huginn's census passes: first against last pass and the growth.
func printCensus(p func(string, ...any), s *session) {
	cs := s.hgn.Censuses
	if len(cs) == 0 {
		return
	}
	first, last := cs[0], cs[len(cs)-1]
	maxMs := 0
	for _, c := range cs {
		maxMs = max(maxMs, c.MaxMs)
	}
	passes := "census passes"
	if len(cs) == 1 {
		passes = "census pass"
	}
	p("  entities     %d %s, dynamic entities by the addon that defines their prefab (a hint, not proof;", len(cs), passes)
	p("               entities a mod spawns from vanilla prefabs count as vanilla), worst census frame %d ms", maxMs)
	p("               %d placed without prefab, not counted below", last.NoPrefab)

	hours := 0.0
	if !first.Time.IsZero() && !last.Time.IsZero() {
		hours = last.Time.Sub(first.Time).Hours()
	}
	growth := hours >= 1.0/6 // per hour only over 10 minutes or more
	when := func(c huginn.Census) string {
		if c.Time.IsZero() {
			return "--"
		}
		return c.Time.Format("15:04")
	}
	perHour := func(a, b int, known bool) string {
		if !growth || !known {
			return ""
		}
		return fmt.Sprintf(" %+10.0f", float64(b-a)/hours)
	}
	names := map[string]string{} // addon ID -> GUID
	for _, a := range s.hgn.Addons {
		names[a.ID] = a.GUID
	}
	label := func(id string) string {
		if g := names[id]; g != "" {
			return id + " (" + g + ")"
		}
		return id
	}
	width := len("prefab of unknown addon")
	for _, m := range last.Mods {
		width = max(width, len(label(m.ID)))
	}
	head := fmt.Sprintf("    %-*s %8s %8s", width, "addon", "first", "last")
	if growth {
		head += fmt.Sprintf(" %10s", "per hour")
	}
	if len(cs) == 1 {
		p("%s   (%s)", head, when(last))
	} else {
		p("%s   (%s and %s)", head, when(first), when(last))
	}
	row := func(name string, a, b int, aKnown bool) {
		fa := "-"
		if aKnown {
			fa = strconv.Itoa(a)
		}
		p("    %-*s %8s %8d%s", width, name, fa, b, perHour(a, b, aKnown))
	}
	row("with prefab, all addons", first.WithPrefab(), last.WithPrefab(), true)
	row("vanilla", first.Vanilla, last.Vanilla, true)
	for _, m := range last.Mods {
		a, known := first.Count(m.ID)
		if !known && first.More == 0 {
			known = true // not listed in the first pass and nothing left out: it had none
		}
		row(label(m.ID), a, m.Count, known)
	}
	if last.More > 0 {
		p("    %d more mods with %d entities", last.More, last.MoreSum)
	}
	if last.Unknown > 0 {
		p("    %-*s %8s %8d", width, "prefab of unknown addon", "", last.Unknown)
	}
}

// count prints a context number, "?" when Huginn could not read it.
func count(n int) string {
	if n < 0 {
		return "?"
	}
	return strconv.Itoa(n)
}

// beforeText says whether the seconds before a hitch showed long frames already.
func beforeText(x huginn.Hitch) string {
	if len(x.SecWorst) <= huginn.EventSeconds {
		return "unknown"
	}
	return fmt.Sprintf("%.0f ms", x.BeforeMs)
}

// Finding is one result for findings.json; the requirement hints are findings too.
type Finding struct {
	ID       string   `json:"id"`
	Severity string   `json:"severity"` // problem, warning or info
	Text     string   `json:"text"`
	Evidence []string `json:"evidence,omitempty"`
	// Advice is what to do or check next, from Muninn's table per finding (advice.go): a first step, not a verdict.
	Advice string `json:"advice,omitempty"`
}

// hints lists missing or weak start parameters and checks them against what the log actually contains.
func hints(s *session, sum logstats.Summary) []Finding {
	var out []Finding
	add := func(id, severity, text string) { out = append(out, Finding{ID: id, Severity: severity, Text: text}) }
	if !s.header.Found {
		add("no_header", "info", "no log header found, the date and UTC offset are unknown")
	}
	// Timestamps: the lines themselves tell the format, whatever the command line says.
	switch s.format {
	case logfile.FormatTime:
		add("timestamps_no_date", "warning", "log lines carry no date, sessions past midnight are counted by clock rollover (recommended: -logTime datetime)")
	case logfile.FormatNone:
		add("timestamps_none", "warning", "log lines carry no timestamps, only counts are possible (recommended: -logTime datetime)")
	}

	if !s.hasCLI {
		if len(s.addons) == 0 && sum.Count == 0 && s.lines > 0 {
			// Seen on the test server on 5 December 2026: with -logLevel warning the engine drops every normal line,
			// the command line, the addon list and the stats lines included. Only warnings, errors and a few
			// context lines remain.
			add("log_level_hides_all", "problem", "the log has no command line, addon list or stats lines: the server probably ran with -logLevel warning or higher, which hides them (recommended: leave -logLevel out)")
		} else {
			add("no_command_line", "info", "no 'CLI Params' line found, start parameters unknown")
		}
	}
	if s.isClient() {
		// a client has no -logStats, -maxFPS or Huginn lines of its own: say what the log is and stop here
		add("client_log", "info", "this is a game client's log (it connects with -client), not a server's: Muninn shows its messages, script exceptions and mods; the server's findings are left out")
		return out
	}
	statsMs, statsSet := 0, false
	coarseHint := false
	if s.hasCLI {
		v, ok := s.params.Get("logStats")
		switch n, err := strconv.Atoi(v); {
		case !ok && len(s.mods.Summary().Health) > 0:
			add("logstats_missing", "warning", fmt.Sprintf("-logStats is missing: only %s's FPS estimates, no frame times or hitches (recommended: -logStats %d)", modperf.CryneX, recommendedLogStats))
		case !ok:
			add("logstats_missing", "problem", fmt.Sprintf("-logStats is missing, no FPS timeline (recommended: -logStats %d)", recommendedLogStats))
		case v == "":
			statsMs, statsSet = bareLogStats, true
		case err != nil:
			add("logstats_invalid", "problem", fmt.Sprintf("-logStats %q is not a number of milliseconds (recommended: -logStats %d)", v, recommendedLogStats))
		case n <= 0:
			// Seen on a live server on 5 December 2026: -logStats 0 wrote no stats line in six hours.
			add("logstats_off", "problem", fmt.Sprintf("-logStats %d switches the stats lines off, no FPS timeline (recommended: -logStats %d)", n, recommendedLogStats))
		default:
			statsMs, statsSet = n, true
			if n > recommendedLogStats {
				add("logstats_coarse", "warning", fmt.Sprintf("-logStats %d gives a coarse timeline (recommended: -logStats %d)", n, recommendedLogStats))
				coarseHint = true
			}
		}
		_, capSet := s.params.Get("maxFPS")
		switch c := s.maxFPS(); {
		case !capSet:
			add("max_fps_missing", "warning", "-maxFPS is missing: the server runs uncapped and takes all the CPU it gets (Bohemia recommends -maxFPS 60 to 120)")
		case c > recommendedMaxFPS:
			add("max_fps_above_recommended", "info", fmt.Sprintf("-maxFPS %.0f is above Bohemia's recommended 60 to %d: the FPS above that are spare capacity, not smoother play; a drop from %.0f that stays at %d or more is no problem", c, recommendedMaxFPS, c, recommendedMaxFPS))
		}
		if lvl, ok := s.params.Get("logLevel"); ok && quietLevel(lvl) {
			add("log_level_quiet", "problem", fmt.Sprintf("-logLevel %s hides normal log lines, the stats lines included (recommended: leave -logLevel out)", lvl))
		}
	}

	// What the log contains.
	if statsSet && sum.Count == 0 {
		add("logstats_no_lines", "problem", fmt.Sprintf("-logStats %d is set, but the log has no stats line", statsMs))
	}
	if !coarseHint && sum.Interval > time.Duration(recommendedLogStats)*time.Millisecond*3/2 {
		add("stats_interval_coarse", "warning", fmt.Sprintf("stats lines come every %s, a coarse timeline (recommended: -logStats %d)",
			sum.Interval.Round(time.Second), recommendedLogStats))
	}
	return out
}

// quietLevel reports whether a -logLevel value drops normal lines.
func quietLevel(v string) bool {
	switch strings.ToLower(v) {
	case "warning", "error", "fatal":
		return true
	}
	return false
}

// topSum adds the first n counts.
func topSum(ms []huginn.ModCount, n int) int {
	sum := 0
	for i, m := range ms {
		if i == n {
			break
		}
		sum += m.Count
	}
	return sum
}

// change formats the relative change from a to b.
func change(a, b float64) string {
	if a == 0 {
		return fmt.Sprintf("%.1f -> %.1f ms", a, b)
	}
	return fmt.Sprintf("%.1f -> %.1f ms (%+.0f%%)", a, b, (b-a)/a*100)
}

// differs reports whether two peak counts differ by more than loadTolerance.
func differs(a, b int) bool {
	hi := max(a, b)
	if hi == 0 {
		return false
	}
	return float64(hi-min(a, b))/float64(hi) > loadTolerance
}

func strength(r float64) string {
	switch a := max(r, -r); {
	case a >= 0.7:
		return ", strong"
	case a >= 0.4:
		return ", moderate"
	}
	return ", weak: the entity count explains little"
}

func pct(n, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(n) / float64(total) * 100
}

func stamp(t time.Time, withDate bool) string {
	if withDate {
		return t.Format("2006-01-02 15:04:05.000")
	}
	return t.Format("15:04:05.000")
}

func offset(d time.Duration) string {
	sign := "+"
	if d < 0 {
		sign, d = "-", -d
	}
	return fmt.Sprintf("%s%02d:%02d", sign, int(d.Hours()), int(d.Minutes())%60)
}

func mb(kb int64) string { return fmt.Sprintf("%.1f MB", float64(kb)/1024) }

// printNear prints the log messages around one hitch, a line each, with the time from the first hitch frame.
func printNear(p func(string, ...any), n nearby.Near) {
	if n.Total == 0 {
		return
	}
	more := ""
	if n.Kinds > len(n.Lines) {
		more = fmt.Sprintf(", the %d loudest kinds", len(n.Lines))
	}
	if n.Cut {
		more += ", the earliest are missing (flood)"
	}
	noun := "messages"
	if n.Total == 1 {
		noun = "message"
	}
	p("      logged from %s before to Huginn's line: %d %s%s", nearby.Before, n.Total, noun, more)
	for _, l := range n.Lines {
		times := ""
		if l.Count > 1 {
			times = fmt.Sprintf(" (%dx)", l.Count)
		}
		off := math.Round(float64(l.OffsetMs)/100) / 10
		if off == 0 {
			off = 0 // no "-0.0"
		}
		p("        %+6.1f s  %s%s%s  (line %d)", off, levelTag(l.Channel, l.Level), cutText(l.Text, 120), times, l.LineNo)
	}
}

// levelTag is the channel and level as the log writes them, e.g. "SCRIPT (E): ".
func levelTag(channel string, level byte) string {
	if level == 0 {
		return channel + ": "
	}
	return fmt.Sprintf("%s (%c): ", channel, level)
}

// cutText shortens s to n characters.
func cutText(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
