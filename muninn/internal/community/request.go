package community

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/workshop"
)

// Measurement requests (docs/DESIGN.md "Measurement requests on GitHub"): a unit asks in an issue of ravens-data for
// the mods of its modset. The key is GUID and version: a version not in the data yet is queued, whatever other
// versions of the mod are measured. The measuring workflow takes the queue run by run, within the rules.

// Rules are ravens-data's ci/rules.json, kept by hand and visible to everyone.
type Rules struct {
	ModsPerRun      int      `json:"mods_per_run"`      // requested mods measured in one run at most
	GBPerRun        float64  `json:"gb_per_run"`        // their download, with what they need, in GB at most
	MaxWaitRuns     int      `json:"max_wait_runs"`     // a mod that would wait longer is not queued: measure it yourself
	ModsPerRequest  int      `json:"mods_per_request"`  // lines one request may hold
	RequestsPerWeek int      `json:"requests_per_week"` // per GitHub user, maintainers excepted
	RunAt           string   `json:"run_at"`            // "HH:MM" UTC, the measuring workflow's first start of a day
	RunsPerDay      int      `json:"runs_per_day"`      // starts a day, evenly spaced from RunAt (1, 2, 3, 4, 6, …)
	Maintainers     []string `json:"maintainers"`       // GitHub logins without the weekly limit
	Notes           []string `json:"notes,omitempty"`
}

// DefaultRules apply when ci/rules.json is missing.
var DefaultRules = Rules{ModsPerRun: 60, GBPerRun: 60, MaxWaitRuns: 7, ModsPerRequest: 300, RequestsPerWeek: 2, RunAt: "04:17", RunsPerDay: 1}

// Queued is a mod version waiting to be measured.
type Queued struct {
	GUID    string `json:"guid"`
	Version string `json:"version"`
	Name    string `json:"name"`
	Bytes   int64  `json:"bytes"`            // download with what it needs (the current version's sizes: the Workshop lists no others)
	Issue   int    `json:"issue"`            // the request that asked first
	By      string `json:"by"`               // its author
	Added   string `json:"added"`            // date
	Others  []int  `json:"others,omitempty"` // later requests that asked for the same version
	// Planned: when a run took it (RFC 3339; a date in older queues). It stays out of the next runs while the measurement waits for review, and is
	// planned again after ReviewDays if the data still lacks it (the measurement failed or was dropped).
	Planned string `json:"planned,omitempty"`
}

// ReviewDays is how long a planned mod waits for its measurement to be filed before it is planned again.
const ReviewDays = 3

// Asked is one request in the log, for the weekly limit.
type Asked struct {
	By    string `json:"by"`
	Issue int    `json:"issue"`
	Date  string `json:"date"`
}

// Queue is ravens-data's ci/requests.json, written by the workflows.
type Queue struct {
	Queue []Queued `json:"queue"`
	Log   []Asked  `json:"log"`
}

// ReadRules reads ci/rules.json; DefaultRules when it does not exist. Missing fields take the defaults.
func ReadRules(path string) (Rules, error) {
	r := DefaultRules
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("%s: %w", path, err)
	}
	d := DefaultRules
	if r.ModsPerRun <= 0 {
		r.ModsPerRun = d.ModsPerRun
	}
	if r.GBPerRun <= 0 {
		r.GBPerRun = d.GBPerRun
	}
	if r.MaxWaitRuns <= 0 {
		r.MaxWaitRuns = d.MaxWaitRuns
	}
	if r.ModsPerRequest <= 0 {
		r.ModsPerRequest = d.ModsPerRequest
	}
	if r.RequestsPerWeek <= 0 {
		r.RequestsPerWeek = d.RequestsPerWeek
	}
	if _, err := time.Parse("15:04", r.RunAt); err != nil {
		r.RunAt = d.RunAt
	}
	if r.RunsPerDay <= 0 || 24*60%r.RunsPerDay != 0 {
		r.RunsPerDay = d.RunsPerDay
	}
	return r, nil
}

// ReadQueue reads ci/requests.json; empty when it does not exist.
func ReadQueue(path string) (Queue, error) {
	var q Queue
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return q, nil
	}
	if err != nil {
		return q, err
	}
	if err := json.Unmarshal(b, &q); err != nil {
		return q, fmt.Errorf("%s: %w", path, err)
	}
	return q, nil
}

// WriteQueue writes ci/requests.json.
func WriteQueue(path string, q Queue) error {
	if q.Queue == nil {
		q.Queue = []Queued{}
	}
	if q.Log == nil {
		q.Log = []Asked{}
	}
	b, err := json.MarshalIndent(q, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// Wanted is one line of a request: a mod and the version the unit runs ("" for the newest).
type Wanted struct {
	GUID, Version string
}

// ParseWanted reads a request's mod list: one mod per line, "GUID", "GUID version" or "GUID@version"; text after
// "#" and empty lines are ignored, and so are the fences of a code block. A line twice counts once.
func ParseWanted(text string, max int) ([]Wanted, error) {
	var out []Wanted
	seen := map[Wanted]bool{}
	for n, line := range strings.Split(text, "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(strings.ReplaceAll(line, "@", " "))
		if line == "" || strings.HasPrefix(line, "```") || line == "_No response_" {
			continue
		}
		f := strings.Fields(line)
		if !guidRe.MatchString(strings.ToUpper(f[0])) || len(f) > 2 {
			return nil, fmt.Errorf("line %d: %q is not \"GUID\" or \"GUID version\"", n+1, strings.TrimSpace(line))
		}
		w := Wanted{GUID: strings.ToUpper(f[0])}
		if len(f) == 2 {
			if !versionRe.MatchString(f[1]) {
				return nil, fmt.Errorf("line %d: %q is no version", n+1, f[1])
			}
			w.Version = f[1]
		}
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("the request lists no mods")
	}
	if len(out) > max {
		return nil, fmt.Errorf("the request lists %d mods, at most %d go into one request", len(out), max)
	}
	return out, nil
}

// Request statuses, one per mod of a request.
const (
	Added      = "added"
	Waiting    = "waiting"   // already in the queue from another request
	Measured   = "measured"  // GUID and version are in the data for the game version
	NoVersion  = "noversion" // the Workshop does not list that version
	NotFound   = "notfound"  // no such mod on the Workshop
	QueueFull  = "full"      // it would wait longer than the rules allow
	LookupFail = "failed"    // the Workshop could not be asked
)

// Answer is one mod's line of the reply.
type Answer struct {
	GUID, Version, Name, Status string
	Run                         time.Time // Added, Waiting: the run expected to measure it
	Issue                       int       // Waiting: the request that queued it first
}

// RequestInput is what Request needs besides the Workshop.
type RequestInput struct {
	Wanted []Wanted
	By     string
	Issue  int
	Game   string // the game version measurements count for (the newest in the data)
	Index  []IndexEntry
	Rules  Rules
	Now    time.Time
}

// ErrWeekly is returned when the author used up the requests of the week.
var ErrWeekly = errors.New("weekly limit")

// Request answers a request and returns the queue with its new mods. The queue is only changed when it returns no
// error. mod looks a mod up on the Workshop (workshop.Client.Mod).
func Request(mod func(guid string) (workshop.Mod, error), q Queue, in RequestInput) ([]Answer, Queue, error) {
	r := in.Rules
	if !maintainer(r, in.By) {
		n := 0
		for _, a := range q.Log {
			if strings.EqualFold(a.By, in.By) && a.Issue != in.Issue {
				if d, err := time.Parse("2006-01-02", a.Date); err == nil && in.Now.Sub(d) < 7*24*time.Hour {
					n++
				}
			}
		}
		if n >= r.RequestsPerWeek {
			return nil, q, fmt.Errorf("%w: %d requests in the last 7 days, %d allowed", ErrWeekly, n, r.RequestsPerWeek)
		}
	}
	out := Queue{Queue: append([]Queued{}, q.Queue...), Log: append([]Asked{}, q.Log...)}
	today := in.Now.UTC().Format("2006-01-02")
	var answers []Answer
	for _, w := range in.Wanted {
		a := Answer{GUID: w.GUID, Version: w.Version}
		m, err := mod(w.GUID)
		switch {
		case errors.Is(err, workshop.ErrNotFound):
			a.Status = NotFound
			answers = append(answers, a)
			continue
		case err != nil:
			a.Status = LookupFail
			answers = append(answers, a)
			continue
		}
		a.Name = m.Name
		if a.Version == "" {
			a.Version = m.Version
		}
		if a.Version != m.Version {
			if _, listed := m.Games[a.Version]; !listed {
				a.Status = NoVersion
				answers = append(answers, a)
				continue
			}
		}
		if measured(in.Index, in.Game, w.GUID, a.Version) {
			a.Status = Measured
			answers = append(answers, a)
			continue
		}
		if i := queued(out.Queue, w.GUID, a.Version); i >= 0 {
			e := &out.Queue[i]
			if e.Issue != in.Issue && !containsInt(e.Others, in.Issue) {
				e.Others = append(e.Others, in.Issue)
			}
			a.Status, a.Issue = Waiting, e.Issue
			answers = append(answers, a)
			continue
		}
		bytes := m.Size
		for _, d := range m.Deps {
			bytes += d.Size
		}
		out.Queue = append(out.Queue, Queued{GUID: w.GUID, Version: a.Version, Name: m.Name, Bytes: bytes, Issue: in.Issue, By: in.By, Added: today})
		a.Status = Added
		answers = append(answers, a)
	}
	// the runs: whatever would wait longer than the rules allow leaves the queue again
	runs := Schedule(out.Queue, r, in.Now)
	keep := out.Queue[:0]
	for i, e := range out.Queue {
		if runs[i].IsZero() {
			for j := range answers {
				if answers[j].GUID == e.GUID && answers[j].Version == e.Version && answers[j].Status == Added {
					answers[j].Status = QueueFull
				}
			}
			continue
		}
		keep = append(keep, e)
	}
	out.Queue = keep
	runs = Schedule(out.Queue, r, in.Now)
	for j := range answers {
		if answers[j].Status != Added && answers[j].Status != Waiting {
			continue
		}
		if i := queued(out.Queue, answers[j].GUID, answers[j].Version); i >= 0 {
			answers[j].Run = runs[i]
		}
	}
	added := false
	for _, a := range answers {
		added = added || a.Status == Added
	}
	if added {
		out.Log = append(out.Log, Asked{By: in.By, Issue: in.Issue, Date: today})
	}
	return answers, out, nil
}

func maintainer(r Rules, by string) bool {
	for _, m := range r.Maintainers {
		if strings.EqualFold(m, by) {
			return true
		}
	}
	return false
}

func containsInt(xs []int, x int) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// measured: the data holds GUID and version for game, counting (not withdrawn, not differing).
func measured(idx []IndexEntry, game, guid, version string) bool {
	for _, e := range idx {
		if e.GUID == guid && e.Version == version && e.Game == game && e.Status != Withdrawn && e.Status != Differs && !e.Recheck {
			return true
		}
	}
	return false
}

func queued(q []Queued, guid, version string) int {
	for i, e := range q {
		if e.GUID == guid && e.Version == version {
			return i
		}
	}
	return -1
}

// Every is the time between two runs.
func (r Rules) Every() time.Duration {
	if r.RunsPerDay <= 1 {
		return 24 * time.Hour
	}
	return 24 * time.Hour / time.Duration(r.RunsPerDay)
}

// NextRun is the first start (RunAt and every Every after it, UTC) after now.
func NextRun(r Rules, now time.Time) time.Time {
	t, _ := time.Parse("15:04", r.RunAt)
	now = now.UTC()
	run := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, time.UTC).Add(-24 * time.Hour)
	for !run.After(now) {
		run = run.Add(r.Every())
	}
	return run
}

// plannedAt: when a run took the mod. Older queues hold the date only: then that day's first run.
func plannedAt(e Queued, r Rules) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, e.Planned); err == nil {
		return t, true
	}
	d, err := time.Parse("2006-01-02", e.Planned)
	if err != nil {
		return time.Time{}, false
	}
	t, _ := time.Parse("15:04", r.RunAt)
	return d.Add(time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute), true
}

// waiting: a run took the mod less than ReviewDays ago; its measurement waits for review.
func waiting(e Queued, now time.Time) bool {
	t, ok := plannedAt(e, DefaultRules)
	return ok && now.Sub(t) < ReviewDays*24*time.Hour
}

// Schedule gives each queued mod, in queue order, the run expected to measure it: runs take ModsPerRun mods and
// GBPerRun of downloads at most, RunsPerDay runs a day. A mod that would wait longer than MaxWaitRuns gets the zero time;
// one a run took already (waiting for review) gets the date of that run.
func Schedule(q []Queued, r Rules, now time.Time) []time.Time {
	out := make([]time.Time, len(q))
	first := NextRun(r, now)
	run, n, gb := 0, 0, 0.0
	for i, e := range q {
		if waiting(e, now) {
			out[i], _ = plannedAt(e, r)
			continue
		}
		size := float64(e.Bytes) / (1 << 30)
		if n > 0 && (n >= r.ModsPerRun || gb+size > r.GBPerRun) {
			run, n, gb = run+1, 0, 0
		}
		if run >= r.MaxWaitRuns {
			continue
		}
		n++
		gb += size
		out[i] = first.Add(time.Duration(run) * r.Every())
	}
	return out
}

// Due is what the measuring workflow takes from the queue in the run at now: the mods Schedule puts into the
// first run. They are marked planned in the returned queue; mods the data holds by now leave it.
func Due(q Queue, r Rules, idx []IndexEntry, game string, now time.Time) ([]Queued, Queue) {
	keep := []Queued{}
	for _, e := range q.Queue {
		if !measured(idx, game, e.GUID, e.Version) {
			if e.Planned != "" && !waiting(e, now) {
				e.Planned = "" // its review time is over at this run: planned again
			}
			keep = append(keep, e)
		}
	}
	q.Queue = keep
	// the run starting now counts as the next one: plan an hour back
	at := now.Add(-time.Hour)
	runs := Schedule(q.Queue, r, at)
	first := NextRun(r, at)
	var due []Queued
	for i := range q.Queue {
		if e := &q.Queue[i]; !waiting(*e, now) && runs[i].Equal(first) {
			e.Planned = now.UTC().Truncate(time.Minute).Format(time.RFC3339)
			due = append(due, *e)
		}
	}
	return due, q
}

// RequestGroups splits the due requests into measuring groups like Watch's (GroupBytes, GroupMods), with the
// versions pinned: GUID@version for muninn initcost -mods. IDs start with "r".
func RequestGroups(due []Queued) []Group {
	var out []Group
	var cur *Group
	var mods []string
	flush := func() {
		if cur != nil {
			cur.Mods = strings.Join(mods, ",")
			out = append(out, *cur)
		}
		cur, mods = nil, nil
	}
	for _, e := range due {
		if cur != nil && (cur.Bytes+e.Bytes > GroupBytes || len(mods) >= GroupMods) {
			flush()
		}
		if cur == nil {
			cur = &Group{ID: fmt.Sprintf("r%d", len(out)+1)}
		}
		cur.Bytes += e.Bytes
		for _, n := range append([]int{e.Issue}, e.Others...) {
			if !containsInt(cur.Issues, n) {
				cur.Issues = append(cur.Issues, n)
			}
		}
		mods = append(mods, e.GUID+"@"+e.Version)
		cur.Names = append(cur.Names, e.Name+" "+e.Version)
	}
	flush()
	return out
}

// runTime is a run's start in UTC, linked to a page that shows it in the reader's own time zone (GitHub has no
// markup for a time that each reader sees in their zone).
func runTime(t time.Time) string {
	t = t.UTC()
	return fmt.Sprintf("[%s](https://www.timeanddate.com/worldclock/fixedtime.html?iso=%s)", t.Format("2006-01-02 15:04 UTC"), t.Format("20060102T1504"))
}

// Reply is the answer to a request as Markdown: one line per mod, then what to do when mods did not fit.
func Reply(answers []Answer, r Rules) string {
	var b strings.Builder
	b.WriteString("| Mod | Version | Status |\n|---|---|---|\n")
	full := false
	sort.SliceStable(answers, func(i, j int) bool { return order(answers[i].Status) < order(answers[j].Status) })
	for _, a := range answers {
		mod := fmt.Sprintf("%s (`%s`)", strings.ReplaceAll(a.Name, "|", "/"), a.GUID)
		if a.Name == "" {
			mod = "`" + a.GUID + "`"
		}
		var st string
		switch a.Status {
		case Added:
			st = "added, measured in the run of about " + runTime(a.Run)
		case Waiting:
			st = fmt.Sprintf("already in the queue (#%d), measured in the run of about %s", a.Issue, runTime(a.Run))
		case Measured:
			st = fmt.Sprintf("already measured: [results](https://github.com/%s/blob/main/data/mods/%s.json)", Repo, a.GUID)
		case NoVersion:
			st = "this version is not on the Workshop's version list (it shows the last 10 versions)"
		case NotFound:
			st = "not on the Workshop"
		case QueueFull:
			st = "not queued: the queue is too long"
			full = true
		case LookupFail:
			st = "the Workshop could not be asked, please try again later"
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", mod, a.Version, st)
	}
	if full {
		fmt.Fprintf(&b, "\nThe queue holds at most %d runs. Measure the mods marked \"not queued\" yourself and submit the result: "+
			"`muninn initcost -mods <GUID@version,...> -alone -limits`, or the muninn-measure add-on of muninn-web. "+
			"[How to](https://github.com/ravens-arma/ravens/blob/main/docs/ADMIN.md).\n", r.MaxWaitRuns)
	}
	b.WriteString("\nRequests measure each mod with what it needs, alone. The room of a whole modset is added up from these " +
		"shares on Muninn's page, an estimate; for the exact figure measure the modset yourself (`muninn initcost -whole -limits`).\n")
	return b.String()
}

func order(status string) int {
	return strings.Index("added waiting measured full noversion notfound failed", status)
}
