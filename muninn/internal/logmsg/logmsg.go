// Package logmsg groups the messages of a console.log (warnings, errors, script exceptions and plain lines), counts
// them at start-up and while the game runs, and maps them to mods through the script paths they name.
package logmsg

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/logfile"
	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
)

const (
	maxGroups   = 5000 // distinct messages kept; more are counted in Overflow
	maxPaths    = 6    // script paths kept per group
	exampleLen  = 300
	vmException = "Virtual Machine Exception"
)

// Group is one kind of message: same channel, level and text once numbers are taken out.
type Group struct {
	Channel   string
	Level     byte   // 'W', 'E', 'F' or 0
	Key       string // normalized text (numbers as N); for exceptions "exception: <reason> in <class>.<function>"
	Example   string // the first message as logged (shortened), may contain names: local report only
	FirstLine int
	Startup   int // count before the world was loaded
	Running   int // count after it
	FirstRun  time.Time
	LastRun   time.Time
	// Minutes counts the messages per minute of the server's clock (minutes since 1970 as if the clock were UTC),
	// start-up included; nil without timestamps.
	Minutes map[int64]int

	Exception bool
	Reason    string
	Class     string
	Function  string
	Paths     []string // script paths named in the message or its stack, first frame first
	Resources []string // resource paths named in the message ({GUID}path, '$Addon:path')
	Addons    []string // addon IDs named as file system prefix ($Addon:)
	// Loading is the file the engine was loading when the message came (from the context line right before it,
	// "GetResourceObject @...", "Config load @...", "Prefab load @..."), for messages that name no file of their own.
	Loading []string
	// LoadingBy are the mods that ship Loading[0], in load order; set by Summarize with a package index.
	LoadingBy []string
	// LoadCounts counts the messages per file being loaded ([0] start-up, [1] running); a group such as "Failed to
	// open" spans many files.
	LoadCounts map[string]*[2]int
	// Referrers are the files the engine loaded right before the file the message is about (a prefab that names a
	// model or a texture that is missing): the mod that ships the referrer put the reference in (7 December 2026:
	// "Failed to open" of Assets/Equipment/Warbalt/ArsArmaBelt.xob, named by RussianArmedForces-Core's
	// Prefabs/EMR/Uniform/Belt_TV145_EMR_base.et). LoadRefs maps a file of LoadCounts (lower case) to its referrer.
	Referrers []string
	LoadRefs  map[string]string
	Tag       string // a leading "[Tag]" of the text, as many mods mark their log lines

	Mod string // addon ID, "vanilla" or "unknown"; set by Summarize
	Via string // "path" (names the script), "stack" (a deeper stack frame), "addon" ($Addon: prefix), "resource"
	// (a file of the mod), "tag" (its [Tag] matches the mod's script names), "loading" (only that mod ships the file
	// being loaded), "referrer" (the file is in no mod; the file that names it is), "" otherwise
}

// Total is the number of messages of the group.
func (g *Group) Total() int { return g.Startup + g.Running }

// Collector reads entries in log order.
type Collector struct {
	groups   map[string]*Group
	order    []*Group
	running  bool
	boundary int // line number where the running phase starts, 0 if not seen
	runStart time.Time
	last     time.Time
	cur      *Group // exception block being read
	stage    string // "reason", "class", "function", "stack"
	excText  []string
	excLine  int
	excTime  time.Time
	excHas   bool
	Overflow int // messages of groups beyond maxGroups

	// the file named by the last engine context line ("GetResourceObject @"{GUID}path""), its line and time
	ctxFile string
	ctxLine int
	ctxTime time.Time
	// the last context file that can name other files (a prefab, config, material, layout) and when it came, and
	// the one of them that named ctxFile
	ctxContainer     string
	ctxContainerLine int
	ctxContainerTime time.Time
	ctxRef           string

	players map[string]bool // player names from the engine's player lines
	ids     map[string]bool // identity IDs
}

// NewCollector returns an empty collector.
func NewCollector() *Collector {
	return &Collector{groups: map[string]*Group{}, players: map[string]bool{}, ids: map[string]bool{}}
}

var (
	// doubled channel of some context lines: "WORLD        : WORLD        : CreateEntities"
	innerChannelRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]* *: `)
	numRe          = regexp.MustCompile(`0x[0-9A-Fa-f]+|\d+(\.\d+)?`)
	// a resource as {GUID}path: kept whole by normalize, so the numbers in a file name stay (7 December 2026:
	// Helmet_6B47_Close.et grouped as Helmet_NBN_Close.et)
	guidRe     = regexp.MustCompile(`\{[0-9A-Fa-f]{16}\}[^"'\n]*`)
	uuidRe     = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)
	atPathRe   = regexp.MustCompile(`@"((?i:scripts)/[^",]+\.c)`)
	stackRe    = regexp.MustCompile(`^((?i:scripts)/\S+\.c):\d+`)
	resourceRe = regexp.MustCompile(`\{[0-9A-Fa-f]{16}\}([^"'\s]+)`)
	addonFSRe  = regexp.MustCompile(`\$([A-Za-z0-9_]+):([^"'\s]+)`)
	playerRe   = regexp.MustCompile(`### (?:Creating|Updating) player: .*?Name=([^,]*)(?:,|$)`)
	identityRe = regexp.MustCompile(`IdentityId=([0-9a-fA-F-]{36})`)
	// an engine context line naming the file it loads: GetResourceObject, Config load, Prefab load, Entity prefab
	// load, SpawnEntityPrefab (live log, 6 December 2026)
	loadingRe = regexp.MustCompile(`^(?:GetResourceObject|Config load|Prefab load|Entity prefab load|SpawnEntityPrefab) @"\{[0-9A-Fa-f]{16}\}([^"]+)"`)
	tagRe     = regexp.MustCompile(`^\[([A-Za-z][A-Za-z0-9_]{1,31})\]`)
)

// Add takes the next entry.
func (c *Collector) Add(e logfile.Entry) {
	if e.HasTime {
		c.last = e.Time
	}
	if e.Channel == "" {
		c.continuation(e)
		return
	}
	c.closeException()

	if e.Channel == "NETWORK" {
		if m := playerRe.FindStringSubmatch(e.Text); m != nil && strings.TrimSpace(m[1]) != "" {
			c.players[strings.TrimSpace(m[1])] = true
		}
		if m := identityRe.FindStringSubmatch(e.Text); m != nil {
			c.ids[strings.ToLower(m[1])] = true
		}
	}
	if e.Level == 0 {
		if m := loadingRe.FindStringSubmatch(strings.TrimSpace(innerChannelRe.ReplaceAllString(strings.TrimSpace(e.Text), ""))); m != nil {
			if !strings.EqualFold(m[1], c.ctxFile) {
				c.ctxRef = ""
				if c.containerFor(e) && !strings.EqualFold(m[1], c.ctxContainer) {
					c.ctxRef = c.ctxContainer
				}
			}
			c.ctxFile, c.ctxLine, c.ctxTime = m[1], e.LineNo, e.Time
			if container(m[1]) {
				c.ctxContainer, c.ctxContainerLine, c.ctxContainerTime = m[1], e.LineNo, e.Time
			}
		}
	}
	if !c.running && isRunStart(e) {
		c.running = true
		c.boundary = e.LineNo
		c.runStart = e.Time
		return
	}
	if skip(e) {
		return
	}
	if e.Text == vmException {
		c.cur, c.stage, c.excText, c.excLine, c.excTime, c.excHas = nil, "", nil, e.LineNo, e.Time, e.HasTime
		c.cur = &Group{Channel: e.Channel, Level: e.Level, Exception: true}
		return
	}
	g := c.group(e.Channel, e.Level, normalize(e.Text), e.Text, e.LineNo)
	if g == nil {
		return
	}
	own := false
	for _, m := range atPathRe.FindAllStringSubmatch(e.Text, -1) {
		g.addPath(m[1])
		own = true
	}
	for _, m := range resourceRe.FindAllStringSubmatch(e.Text, -1) {
		g.Resources = addUnique(g.Resources, m[1])
		own = true
	}
	for _, m := range addonFSRe.FindAllStringSubmatch(e.Text, -1) {
		if m[1] != "ArmaReforger" && m[1] != "core" && m[1] != "profile" && m[1] != "logs" {
			g.Addons = addUnique(g.Addons, m[1])
		}
		g.Resources = addUnique(g.Resources, m[2])
		own = true
	}
	loading := ""
	if own && e.Level != 0 && !notLoading[e.Channel] && c.containerFor(e) && !hasFold(g.Resources, c.ctxContainer) {
		// a message naming a file of its own while a prefab or config loads ("Wrong GUID/name for resource @x in
		// property y"): that one named it
		g.Referrers = addUnique(g.Referrers, c.ctxContainer)
	}
	if !own && e.Level != 0 && !notLoading[e.Channel] && c.loadingFor(e) {
		loading = c.ctxFile
		g.Loading = addUnique(g.Loading, loading)
		if c.ctxRef != "" {
			g.Referrers = addUnique(g.Referrers, c.ctxRef)
			if g.LoadRefs == nil {
				g.LoadRefs = map[string]string{}
			}
			if _, ok := g.LoadRefs[strings.ToLower(loading)]; !ok {
				g.LoadRefs[strings.ToLower(loading)] = c.ctxRef
			}
		}
		// a run of messages about one file can be long: each one keeps the file open for the next
		c.ctxLine, c.ctxTime = e.LineNo, e.Time
	}
	if g.Tag == "" {
		if m := tagRe.FindStringSubmatch(strings.TrimSpace(e.Text)); m != nil {
			g.Tag = m[1]
		}
	}
	c.count(g, e.HasTime, e.Time)
	if loading != "" {
		if g.LoadCounts == nil {
			g.LoadCounts = map[string]*[2]int{}
		}
		k := strings.ToLower(loading)
		n := g.LoadCounts[k]
		if n == nil {
			n = &[2]int{}
			g.LoadCounts[k] = n
		}
		if c.running {
			n[1]++
		} else {
			n[0]++
		}
	}
}

// containerExt are the kinds of file that name other files: prefabs, configs, materials, layouts, particle effects.
var containerExt = map[string]bool{".et": true, ".conf": true, ".ct": true, ".emat": true, ".layout": true, ".ptc": true,
	".ent": true, ".styles": true, ".imageset": true}

func container(file string) bool {
	if i := strings.LastIndexByte(file, '.'); i >= 0 {
		return containerExt[strings.ToLower(file[i:])]
	}
	return false
}

// containerFor tells whether the last container file loaded shortly before e (as loadingFor).
func (c *Collector) containerFor(e logfile.Entry) bool {
	if c.ctxContainer == "" || e.LineNo-c.ctxContainerLine > 40 {
		return false
	}
	return !e.HasTime || c.ctxContainerTime.IsZero() || e.Time.Sub(c.ctxContainerTime) <= time.Second
}

// hasFold tells whether list holds s, case ignored.
func hasFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

// notLoading are channels whose messages are not about the file being loaded (script, input, network).
var notLoading = map[string]bool{"SCRIPT": true, "INPUT": true, "RPL": true, "NETWORK": true, "BACKEND": true,
	"PLATFORM": true, "GUI": true, "PROFILING": true, "INIT": true, "ENGINE": true, "AI": true}

// loadingFor tells whether the last context line's file belongs to the message e: it came shortly before (at most
// 40 lines and, with timestamps, a second after it or after the previous message about the file). The context lines are only in the log with some log levels.
func (c *Collector) loadingFor(e logfile.Entry) bool {
	if c.ctxFile == "" || e.LineNo-c.ctxLine > 40 {
		return false
	}
	if e.HasTime && !c.ctxTime.IsZero() && e.Time.Sub(c.ctxTime) > time.Second {
		return false
	}
	return true
}

// continuation handles lines without a channel: the body of an exception block, or text that belongs to the
// previous message.
func (c *Collector) continuation(e logfile.Entry) {
	if c.cur == nil {
		return
	}
	t := strings.TrimSpace(e.Text)
	if t == "" {
		return
	}
	switch {
	case strings.HasPrefix(t, "Reason:"):
		c.cur.Reason = strings.TrimSpace(strings.TrimPrefix(t, "Reason:"))
	case strings.HasPrefix(t, "Class:"):
		c.cur.Class = strings.Trim(strings.TrimSpace(strings.TrimPrefix(t, "Class:")), "'")
	case strings.HasPrefix(t, "Function:"):
		c.cur.Function = strings.Trim(strings.TrimSpace(strings.TrimPrefix(t, "Function:")), "'")
	case t == "Stack trace:":
		c.stage = "stack"
	default:
		if m := stackRe.FindStringSubmatch(t); m != nil {
			c.cur.addPath(m[1])
		}
	}
	if len(c.excText) < 12 {
		c.excText = append(c.excText, t)
	}
}

// closeException files a finished exception block.
func (c *Collector) closeException() {
	x := c.cur
	if x == nil {
		return
	}
	c.cur = nil
	reason := normalize(x.Reason)
	key := "exception: " + reason
	if x.Class != "" || x.Function != "" {
		key += " in " + x.Class + "." + x.Function
	}
	example := vmException
	if len(c.excText) > 0 {
		example += ": " + strings.Join(c.excText, " | ")
	}
	g := c.group(x.Channel, x.Level, key, example, c.excLine)
	if g == nil {
		return
	}
	if !g.Exception {
		g.Exception, g.Reason, g.Class, g.Function = true, x.Reason, x.Class, x.Function
	}
	for _, p := range x.Paths {
		g.addPath(p)
	}
	c.count(g, c.excHas, c.excTime)
}

// Finish closes an open exception block at the end of the log.
func (c *Collector) Finish() { c.closeException() }

func (c *Collector) group(channel string, level byte, key, example string, line int) *Group {
	k := channel + "\x00" + string(level) + "\x00" + key
	g := c.groups[k]
	if g == nil {
		if len(c.order) >= maxGroups {
			c.Overflow++
			return nil
		}
		if r := []rune(example); len(r) > exampleLen {
			example = string(r[:exampleLen-1]) + "…"
		}
		g = &Group{Channel: channel, Level: level, Key: key, Example: example, FirstLine: line}
		c.groups[k] = g
		c.order = append(c.order, g)
	}
	return g
}

func (c *Collector) count(g *Group, hasTime bool, t time.Time) {
	if hasTime {
		if g.Minutes == nil {
			g.Minutes = map[int64]int{}
		}
		g.Minutes[clockMinute(t)]++
	}
	if !c.running {
		g.Startup++
		return
	}
	g.Running++
	if hasTime {
		if g.FirstRun.IsZero() {
			g.FirstRun = t
		}
		g.LastRun = t
	}
}

func addUnique(list []string, s string) []string {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return list
		}
	}
	if len(list) < maxPaths {
		list = append(list, s)
	}
	return list
}

func (g *Group) addPath(p string) {
	for _, q := range g.Paths {
		if strings.EqualFold(p, q) {
			return
		}
	}
	if len(g.Paths) < maxPaths {
		g.Paths = append(g.Paths, p)
	}
}

// isRunStart tells whether the entry starts the running phase: the world is loaded, else the first -logStats line,
// else Huginn's start line.
func isRunStart(e logfile.Entry) bool {
	switch e.Channel {
	case "PROFILING":
		// The world is loaded: "Game::LoadEntities took: N ms" (test logs, 6 December 2026: it follows a smaller
		// "Entities load took" of the first world part and comes right before the RPL server starts).
		return strings.HasPrefix(e.Text, "Game::LoadEntities took")
	case "DEFAULT":
		return strings.HasPrefix(e.Text, "FPS: ")
	case "SCRIPT":
		return strings.HasPrefix(e.Text, "HGN 1 start")
	}
	return false
}

// skip leaves out lines that are no messages of their own: the -logStats lines and Huginn's lines (read by other
// packages), and the engine's context lines (normal level, a bare name such as "UpdateEntities" or
// "rpl::Pip::ProcessNetToGame" that only says where in the frame the next message was logged).
func skip(e logfile.Entry) bool {
	// a packed mod ships only the runtime string tables (.conf), not their source (.st) its addon.gproj names: the
	// engine reports that for every such mod at each start (37 on a server with 145 mods), and the texts still work
	if e.Channel == "RESOURCES" && strings.HasSuffix(e.Text, `.st" in property "StringTableSource"`) {
		return true
	}
	if e.Level == 0 {
		if e.Channel == "DEFAULT" && strings.HasPrefix(e.Text, "FPS: ") {
			return true
		}
		if e.Channel == "SCRIPT" && strings.HasPrefix(e.Text, "HGN ") {
			return true
		}
		// the first context line of a block is not indented (WORLD : UpdateEntities), the next ones are
		if !strings.ContainsAny(innerChannelRe.ReplaceAllString(strings.TrimSpace(e.Text), ""), " ") {
			return true
		}
	}
	return false
}

// normalize replaces UUIDs (identity IDs) by <id> and numbers and hex values by N, keeping resource GUIDs.
func normalize(s string) string {
	s = uuidRe.ReplaceAllString(s, "<id>")
	guids := guidRe.FindAllString(s, -1)
	s = guidRe.ReplaceAllString(s, "\x01")
	s = numRe.ReplaceAllString(s, "N")
	for _, g := range guids {
		s = strings.Replace(s, "\x01", g, 1)
	}
	return s
}

// Summary is the result.
type Summary struct {
	Groups        []*Group // all groups, most messages while running first
	Boundary      int      // line where the running phase starts, 0 if never
	RunningFor    time.Duration
	Startup       Counts
	Running       Counts
	Overflow      int
	ModsKnown     bool              // a package index with script files was given
	PerMod        map[string]Counts // running phase, by Group.Mod
	Players       []string          // player names seen in the engine's player lines (for redaction)
	IdentityIDs   []string
	ExceptionsRun int
}

// Counts are message counts by level.
type Counts struct {
	Errors, Warnings, Exceptions, Other int
}

// All is the sum.
func (c Counts) All() int { return c.Errors + c.Warnings + c.Exceptions + c.Other }

func (c *Counts) add(g *Group, n int) {
	switch {
	case g.Exception:
		c.Exceptions += n
	case g.Level == 'E' || g.Level == 'F':
		c.Errors += n
	case g.Level == 'W':
		c.Warnings += n
	default:
		c.Other += n
	}
}

// Summarize maps the groups to mods (ix may be nil) and sums them up.
func (c *Collector) Summarize(ix *modpkg.Index) Summary {
	c.Finish()
	s := Summary{Boundary: c.boundary, Overflow: c.Overflow, ModsKnown: !ix.Empty(), PerMod: map[string]Counts{}}
	if c.running && !c.runStart.IsZero() && c.last.After(c.runStart) {
		s.RunningFor = c.last.Sub(c.runStart)
	}
	for _, g := range c.order {
		g.Mod, g.Via = attribute(g, ix)
		if len(g.Loading) > 0 {
			g.LoadingBy = ix.Owners(g.Loading[0])
		}
		s.Startup.add(g, g.Startup)
		s.Running.add(g, g.Running)
		if g.Running > 0 && (g.Level != 0 || g.Exception) {
			pm := s.PerMod[g.Mod]
			pm.add(g, g.Running)
			s.PerMod[g.Mod] = pm
		}
		if g.Exception {
			s.ExceptionsRun += g.Running
		}
	}
	s.Groups = append(s.Groups, c.order...)
	sort.SliceStable(s.Groups, func(i, j int) bool {
		a, b := s.Groups[i], s.Groups[j]
		if a.Running != b.Running {
			return a.Running > b.Running
		}
		return a.Total() > b.Total()
	})
	for n := range c.players {
		s.Players = append(s.Players, n)
	}
	for id := range c.ids {
		s.IdentityIDs = append(s.IdentityIDs, id)
	}
	sort.Strings(s.Players)
	sort.Strings(s.IdentityIDs)
	return s
}

// attribute names the mod a group comes from, in this order: the first script path a mod ships; an addon named as
// file system prefix ($Addon:); a resource file a mod ships; a leading [Tag] that only one mod's script names start
// with (or that all of them depend on); the file being loaded when only one mod ships it. Script paths that no mod ships make it "vanilla" (the code
// that logged it is the game's); everything else is "unknown". Needs the package index.
func attribute(g *Group, ix *modpkg.Index) (mod, via string) {
	if ix.Empty() {
		return "unknown", ""
	}
	for i, p := range g.Paths {
		if o := ix.Owners(p); len(o) > 0 {
			via = "path"
			if g.Exception && i > 0 {
				via = "stack"
			}
			return o[len(o)-1], via
		}
	}
	for _, a := range g.Addons {
		if ix.HasAddon(a) {
			return a, "addon"
		}
	}
	for _, r := range g.Resources {
		if o := ix.Owners(r); len(o) > 0 {
			return o[len(o)-1], "resource"
		}
	}
	if len(g.Paths) == 0 && g.Tag != "" {
		o := tagOwners(ix, g.Tag)
		if len(o) == 1 {
			return o[0], "tag"
		}
		if b := ix.Base(o); b != "" {
			return b, "tag"
		}
	}
	if len(g.Paths) == 0 && len(g.Loading) > 0 {
		if o := ix.Owners(g.Loading[0]); len(o) == 1 {
			return o[0], "loading"
		}
	}
	// the file is in no mod (missing, or a wrong path): the mod whose file names it
	if len(g.Paths) == 0 && Missing(g.Key) && noOwner(ix, g.Loading) && noOwner(ix, g.Resources) {
		// only when one mod ships it: overrides of a prefab or config stack up in load order, so with several
		// (7 December 2026: Character_USSR_BaseLoadout.et in 4 mods) any of them can hold the reference
		for _, r := range g.Referrers {
			if o := ix.Owners(r); len(o) == 1 {
				return o[0], "referrer"
			}
		}
	}
	if len(g.Paths) > 0 {
		return "vanilla", ""
	}
	return "unknown", ""
}

// missingRe matches the messages about a file that is not there or not under that name.
var missingRe = regexp.MustCompile(`(?i)failed to open|wrong guid/name|not found|can't open|cannot open|unable to (open|load)`)

// Missing tells whether a message is about a missing file: only then the file that named it is to blame (an error
// in the content of a game file, "Unknown keyword ... Emote_HoldSign.conf", is not the fault of who loads it).
func Missing(text string) bool { return missingRe.MatchString(text) }

// noOwner tells whether no mod ships any of the files.
func noOwner(ix *modpkg.Index, files []string) bool {
	for _, f := range files {
		if len(ix.Owners(f)) > 0 {
			return false
		}
	}
	return true
}

// tagOwners finds the mods whose script files start with the tag ("MCF" for MCF_*.c); a tag with "_" that matches
// none (WCS_LoadoutEditor) is tried with its first part (WCS).
func tagOwners(ix *modpkg.Index, tag string) []string {
	if o := ix.ScriptPrefixOwners(tag); len(o) > 0 {
		return o
	}
	if i := strings.Index(tag, "_"); i > 0 {
		return ix.ScriptPrefixOwners(tag[:i])
	}
	return nil
}

// PerMinute is the rate of the group while running, 0 when the running time is unknown or under a minute.
func (s Summary) PerMinute(n int) float64 {
	if s.RunningFor < time.Minute {
		return 0
	}
	return float64(n) / s.RunningFor.Minutes()
}

// clockMinute is the minute of t's clock reading, counted from 1970 as if the clock were UTC.
func clockMinute(t time.Time) int64 {
	y, mo, d := t.Date()
	h, mi, _ := t.Clock()
	return time.Date(y, mo, d, h, mi, 0, 0, time.UTC).Unix() / 60
}

// IsMessage reports whether an entry is a message of its own: it has a channel and is no -logStats line, Huginn
// line or engine context line.
func IsMessage(e logfile.Entry) bool { return e.Channel != "" && !skip(e) }

// Normalize is the grouping key of a message text: numbers and hex values become N, UUIDs <id>.
func Normalize(s string) string { return normalize(s) }

// VMException is the text of the first line of a script exception block.
const VMException = vmException
