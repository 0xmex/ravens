// Package community checks measurements of `muninn initcost -alone` and files them into the community data
// (the repo ravens-arma/ravens-data, docs/DESIGN.md "Script limits"). Its rules make the values authoritative:
//
//   - The key of a value is the game version, the mod's GUID and version, and the mods it was measured with
//     (GUID and version). Only measurements of a mod alone (with the mods it needs, against no mods) are taken.
//   - Values are appended, never changed: a game update gives new keys, the old ones stay as history.
//   - The measurement is exact (probe declarations, script files, classes, static memory), so every submission for
//     a key must give the same values: one submission is "submitted", two or more by different people with the
//     same values "confirmed", any difference "differs" (flagged, never averaged). Times depend on the machine and
//     are kept for information only.
package community

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/ravens-arma/ravens/muninn/internal/initcost"
)

// Status of an entry.
const (
	Submitted = "submitted" // one submission
	Confirmed = "confirmed" // two or more submitters, same values
	Differs   = "differs"   // submissions with different values
	Withdrawn = "withdrawn" // every submission was withdrawn by the maintainer: kept as history, counts nothing
)

// Values are the exact figures of a measurement: what the mod adds to a start without mods, or for vanilla the
// start's totals and the room under the script limits.
type Values struct {
	Files   int `json:"script_files"`
	Classes int `json:"classes"`
	Static  int `json:"static_kb"`
	Types   int `json:"functions_types"`
	Statics int `json:"static_initializers"`
}

// Submission is one measurement of a key.
type Submission struct {
	Issue    int     `json:"issue,omitempty"` // the issue it came in with
	By       string  `json:"by"`              // the submitter's GitHub login
	Measured string  `json:"measured"`        // date of the measurement
	Added    string  `json:"added"`           // date it was filed
	Platform string  `json:"platform"`        // the server's OS
	Muninn   string  `json:"muninn"`          // Muninn's version
	Values   Values  `json:"values"`
	Own      *Values `json:"own,omitempty"` // what the mod adds to the mods it needs (Muninn 0.11.3 and later)
	// Withdrawn: the maintainer's reason for taking the submission back (shown wrong later); it stays as history
	// and counts nothing.
	Withdrawn   string  `json:"withdrawn,omitempty"`
	WithdrawnOn string  `json:"withdrawn_on,omitempty"`
	CompileMs   float64 `json:"compile_ms"`    // information only: depends on the machine
	LoadMs      float64 `json:"world_load_ms"` // information only
}

// Entry is everything known for one key.
type Entry struct {
	Game    string `json:"game_version"`
	Version string `json:"mod_version,omitempty"` // the mod's; empty for vanilla
	// BuiltFor: the game version the mod version was published for, from the Workshop (muninn data built-for);
	// "unknown" when the Workshop no longer lists that version (it shows the last 10) or the mod.
	BuiltFor    string         `json:"built_for,omitempty"`
	Needs       []initcost.Dep `json:"needs,omitempty"`
	Status      string         `json:"status"`
	Values      Values         `json:"values"`        // the first submission's: the mod with the mods it needs
	Own         *Values        `json:"own,omitempty"` // the first own share submitted: what the mod adds to them
	Submissions []Submission   `json:"submissions"`
}

// File is data/mods/<GUID>.json, or data/vanilla.json with GUID "vanilla".
type File struct {
	GUID    string  `json:"guid"`
	Name    string  `json:"name"`
	Entries []Entry `json:"entries"`
}

var (
	guidRe    = regexp.MustCompile(`^[0-9A-F]{16}$`)
	gameRe    = regexp.MustCompile(`^\d+\.\d+\.\d+\.\d+$`)
	versionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]{0,31}$`)
	loginRe   = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})(?:\[bot\])?$`) // a person, or an app such as github-actions[bot]
	// pathRe finds what looks like a local path or a server address, which a measurement must not carry
	pathRe = regexp.MustCompile(`(?i)[a-z]:\\|/home/|/users/|\\users\\|/root/|\d+\.\d+\.\d+\.\d+:\d+`)
)

// Bounds of plausible values (a mod alone against no mods).
const (
	maxFiles   = 20000
	maxClasses = 100000
	maxStatic  = 2000000 // K
	minShare   = -5000   // a mod can free room by replacing vanilla scripts
)

// Check returns what is wrong with a measurement; nil when it can be filed.
func Check(r *initcost.Report) []string {
	var bad []string
	f := func(format string, a ...any) { bad = append(bad, fmt.Sprintf(format, a...)) }
	if r.Tool != "muninn" || r.Kind != "initcost" {
		f("not an initcost.json of muninn initcost")
		return bad
	}
	if r.Schema != initcost.JSONSchema {
		f("schema %d, this Muninn files schema %d", r.Schema, initcost.JSONSchema)
	}
	if r.Mode != "alone" {
		f("measured without -alone: only mods measured alone are comparable (muninn initcost -alone -limits)")
	}
	if !gameRe.MatchString(r.Game) {
		f("game version %q missing or malformed", r.Game)
	}
	if v := r.Vanilla; v == nil || v.Limits == nil || v.Limits.Types < 0 || v.Limits.Statics < 0 {
		f("no measurement of the script limits without mods (measure with -limits)")
	}
	if raw, err := json.Marshal(r); err == nil && pathRe.Match(raw) {
		f("the measurement contains something like a local path or a server address")
	}
	seen := map[string]bool{}
	measured := 0
	for _, m := range r.Mods {
		name := m.Name
		if name == "" {
			name = m.GUID
		}
		if !guidRe.MatchString(m.GUID) {
			f("mod GUID %q malformed", m.GUID)
			continue
		}
		if seen[m.GUID] {
			f("%s listed twice", name)
		}
		seen[m.GUID] = true
		if m.Skipped != "" {
			continue
		}
		measured++
		if !plainText(m.Name, 120) {
			f("%s: name missing, too long or with control characters", m.GUID)
		}
		if !versionRe.MatchString(m.Version) {
			f("%s: version %q missing or malformed (the mod's package was not found)", name, m.Version)
		}
		for _, d := range m.Needs {
			if !guidRe.MatchString(d.GUID) || !versionRe.MatchString(d.Version) || !plainText(d.Name, 120) {
				f("%s: needed mod %q (%q) malformed or without version", name, d.GUID, d.Version)
			}
		}
		if m.Limits == nil {
			f("%s: script limits not measured", name)
			continue
		}
		if m.Files < 0 || m.Files > maxFiles || m.Classes < 0 || m.Classes > maxClasses || m.StaticKB < -maxStatic || m.StaticKB > maxStatic {
			f("%s: implausible script figures (files %d, classes %d, static %d K)", name, m.Files, m.Classes, m.StaticKB)
		}
		if v := r.Vanilla; v != nil && v.Limits != nil {
			if m.Limits.Types < minShare || m.Limits.Types > v.Limits.Types || m.Limits.Statics < minShare || m.Limits.Statics > v.Limits.Statics {
				f("%s: share of the script limits (%d, %d) outside what is possible", name, m.Limits.Types, m.Limits.Statics)
			}
		}
		if o := m.Own; o != nil {
			if o.Files < 0 || o.Files > maxFiles || o.Classes < 0 || o.Classes > maxClasses || o.StaticKB < -maxStatic || o.StaticKB > maxStatic {
				f("%s: implausible own script figures (files %d, classes %d, static %d K)", name, o.Files, o.Classes, o.StaticKB)
			}
			if v := r.Vanilla; v != nil && v.Limits != nil && o.Limits != nil &&
				(o.Limits.Types < minShare || o.Limits.Types > v.Limits.Types || o.Limits.Statics < minShare || o.Limits.Statics > v.Limits.Statics) {
				f("%s: own share of the script limits (%d, %d) outside what is possible", name, o.Limits.Types, o.Limits.Statics)
			}
			if len(m.Needs) == 0 && o.Limits != nil && m.Limits != nil && *o.Limits != *m.Limits {
				f("%s: needs no other mod, but its own share differs from its share", name)
			}
		}
	}
	if measured == 0 {
		f("no mod was measured")
	}
	return bad
}

func plainText(s string, max int) bool {
	if s == "" || len(s) > max {
		return false
	}
	for _, c := range s {
		if unicode.IsControl(c) {
			return false
		}
	}
	return true
}

// Result says what Add did with one mod.
type Result struct {
	GUID, Name, Version string
	Status              string // the entry's status after the submission
	New                 bool   // first submission for this key
	Repeat              bool   // the same issue was filed before: nothing changed
	Diff                string // with Differs: how the values differ from the first submission
}

// Add files a checked measurement into the data folder dir (data/mods/<GUID>.json, data/vanilla.json,
// data/index.json). issue and by name the submission; today is the filing date.
func Add(dir string, r *initcost.Report, issue int, by, today string) ([]Result, error) {
	if bad := Check(r); len(bad) > 0 {
		return nil, errors.New(strings.Join(bad, "; "))
	}
	if !loginRe.MatchString(by) {
		return nil, fmt.Errorf("submitter %q malformed", by)
	}
	sub := func(v Values, compile, load float64) Submission {
		return Submission{Issue: issue, By: by, Measured: r.Date, Added: today, Platform: r.Platform, Muninn: r.Version,
			Values: v, CompileMs: compile, LoadMs: load}
	}
	var out []Result
	v := r.Vanilla
	vv := Values{v.Files, v.Classes, v.StaticKB, v.Limits.Types, v.Limits.Statics}
	res, err := file(filepath.Join(dir, "vanilla.json"), "vanilla", "Arma Reforger (no mods)",
		Entry{Game: r.Game}, sub(vv, v.CompileMs, v.LoadMs))
	if err != nil {
		return nil, err
	}
	out = append(out, res)
	for _, m := range r.Mods {
		if m.Skipped != "" {
			continue
		}
		needs := append([]initcost.Dep{}, m.Needs...)
		sort.Slice(needs, func(i, j int) bool { return needs[i].GUID < needs[j].GUID })
		mv := Values{m.Files, m.Classes, m.StaticKB, m.Limits.Types, m.Limits.Statics}
		s := sub(mv, m.CompileMs, m.LoadMs)
		if o := m.Own; o != nil && o.Limits != nil {
			s.Own = &Values{o.Files, o.Classes, o.StaticKB, o.Limits.Types, o.Limits.Statics}
		}
		res, err := file(filepath.Join(dir, "mods", m.GUID+".json"), m.GUID, m.Name,
			Entry{Game: r.Game, Version: m.Version, Needs: needs}, s)
		if err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	return out, Index(dir)
}

// file adds one submission to the entry with key's key in the file at path.
func file(path, guid, name string, key Entry, s Submission) (Result, error) {
	var f File
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &f); err != nil {
			return Result{}, fmt.Errorf("%s: %w", path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Result{}, err
	}
	f.GUID, f.Name = guid, name // the latest name the mod goes by
	res := Result{GUID: guid, Name: name, Version: key.Version}
	var e *Entry
	for i := range f.Entries {
		if sameKey(f.Entries[i], key) {
			e = &f.Entries[i]
		}
	}
	if e == nil {
		key.Values = s.Values
		f.Entries = append(f.Entries, key)
		e = &f.Entries[len(f.Entries)-1]
		res.New = true
	}
	for _, old := range e.Submissions {
		if s.Issue != 0 && old.Issue == s.Issue && old.By == s.By {
			res.Repeat = true
		}
	}
	if !res.Repeat {
		e.Submissions = append(e.Submissions, s)
	}
	settle(e) // older submissions carry no own share: the first one that does sets it
	res.Status = e.Status
	if e.Status == Differs && s.Values != e.Values {
		res.Diff = diff(e.Values, s.Values)
	} else if e.Status == Differs && s.Own != nil && e.Own != nil && *s.Own != *e.Own {
		res.Diff = "own share: " + diff(*e.Own, *s.Own)
	}
	b, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return res, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return res, err
	}
	return res, os.WriteFile(path, append(b, '\n'), 0o644)
}

func sameKey(a, b Entry) bool {
	if a.Game != b.Game || a.Version != b.Version || len(a.Needs) != len(b.Needs) {
		return false
	}
	for i := range a.Needs {
		if a.Needs[i].GUID != b.Needs[i].GUID || a.Needs[i].Version != b.Needs[i].Version {
			return false
		}
	}
	return true
}

// settle sets an entry's values and status from the submissions that are not withdrawn: the values are the first
// one's, the own share the first that has one.
func settle(e *Entry) {
	var first *Submission
	e.Own = nil
	for i := range e.Submissions {
		s := &e.Submissions[i]
		if !counts(e, s) {
			continue
		}
		if first == nil {
			first = s
			e.Values = s.Values
		}
		if e.Own == nil && s.Own != nil {
			e.Own = s.Own
		}
	}
	if first == nil {
		e.Status = Withdrawn
		return
	}
	e.Status = status(e)
}

func status(e *Entry) string {
	by := map[string]bool{}
	for i := range e.Submissions {
		s := &e.Submissions[i]
		if !counts(e, s) {
			continue
		}
		if s.Values != e.Values || s.Own != nil && e.Own != nil && *s.Own != *e.Own {
			return Differs
		}
		by[strings.ToLower(s.By)] = true
	}
	if len(by) >= 2 {
		return Confirmed
	}
	return Submitted
}

func diff(a, b Values) string {
	var d []string
	add := func(name string, x, y int) {
		if x != y {
			d = append(d, fmt.Sprintf("%s %d instead of %d", name, y, x))
		}
	}
	add("script files", a.Files, b.Files)
	add("classes", a.Classes, b.Classes)
	add("static K", a.Static, b.Static)
	add("functions/types", a.Types, b.Types)
	add("static initializers", a.Statics, b.Statics)
	return strings.Join(d, ", ")
}

// IndexEntry is one line of data/index.json: a key with its status and values, for the page.
type IndexEntry struct {
	GUID        string         `json:"guid"`
	Name        string         `json:"name"`
	Game        string         `json:"game_version"`
	Version     string         `json:"mod_version,omitempty"`
	BuiltFor    string         `json:"built_for,omitempty"`
	Needs       []initcost.Dep `json:"needs,omitempty"`
	Status      string         `json:"status"`
	Submissions int            `json:"submissions"`
	Values      Values         `json:"values"`
	Own         *Values        `json:"own,omitempty"`
	CI          bool           `json:"ci,omitempty"` // a submission that counts came from the measuring workflow (a [bot] login)
	// Recheck: measured only before Muninn fixed the load order of needed mods (LoadOrderFixed): measured again
	Recheck bool `json:"recheck,omitempty"`
}

// LoadOrderFixed is the first Muninn that loads a mod's dependencies in a fixed order (0.11.12). Before it, a mod
// that needs two or more others could be measured with a different load order, and its values could be off (as
// Bundeswehr Equipment's were).
const LoadOrderFixed = "0.11.12"

// orderMatters: the entry needs two or more mods, so the load order of a measurement can change its values.
func orderMatters(e *Entry) bool { return len(e.Needs) >= 2 }

// counts: the submission counts for the entry's values and status. Withdrawn ones never count; with two or more
// needed mods, one from before LoadOrderFixed stops counting once a later Muninn measured the entry (superseded).
func counts(e *Entry, s *Submission) bool {
	if s.Withdrawn != "" {
		return false
	}
	if !orderMatters(e) || !versionLess(s.Muninn, LoadOrderFixed) {
		return true
	}
	return Recheck(e) // counts only while nothing newer measured the entry
}

// Recheck: the entry needs two or more mods and no submission that counts came from LoadOrderFixed or later, so
// its values may come from another load order; requests and the daily run measure it again.
func Recheck(e *Entry) bool {
	if !orderMatters(e) {
		return false
	}
	live := false
	for _, s := range e.Submissions {
		if s.Withdrawn == "" {
			if !versionLess(s.Muninn, LoadOrderFixed) {
				return false
			}
			live = true
		}
	}
	return live
}

// fromCI: one of the entry's submissions that count came from an app (the measuring workflow), not a person.
func fromCI(e Entry) bool {
	for i := range e.Submissions {
		if s := &e.Submissions[i]; counts(&e, s) && strings.HasSuffix(s.By, "[bot]") {
			return true
		}
	}
	return false
}

// Index rewrites data/index.json from the files: vanilla first, then the mods by name.
func Index(dir string) error {
	var files []File
	paths, _ := filepath.Glob(filepath.Join(dir, "mods", "*.json"))
	paths = append([]string{filepath.Join(dir, "vanilla.json")}, paths...)
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		var f File
		if err := json.Unmarshal(b, &f); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		files = append(files, f)
	}
	sort.SliceStable(files, func(i, j int) bool {
		if (files[i].GUID == "vanilla") != (files[j].GUID == "vanilla") {
			return files[i].GUID == "vanilla"
		}
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})
	idx := []IndexEntry{}
	for _, f := range files {
		for _, e := range f.Entries {
			idx = append(idx, IndexEntry{GUID: f.GUID, Name: f.Name, Game: e.Game, Version: e.Version, BuiltFor: e.BuiltFor, Needs: e.Needs,
				Status: e.Status, Submissions: len(e.Submissions), Values: e.Values, Own: e.Own, CI: fromCI(e), Recheck: Recheck(&e)})
		}
	}
	b, err := json.MarshalIndent(idx, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "index.json"), append(b, '\n'), 0o644)
}

// Fence is the info string of the code block that carries an encoded measurement in an issue.
const Fence = "ravens-initcost"

// Encode packs a measurement for an issue: gzip, then base64.
func Encode(raw []byte) string {
	var buf bytes.Buffer
	z, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	z.Write(raw)
	z.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// maxRaw caps an unpacked measurement (a modset of a few hundred mods is well below).
const maxRaw = 4 << 20

// Extract finds the measurement in an issue body: an encoded ```ravens-initcost block, a ```json block, or the
// body itself when it is JSON.
func Extract(body string) (*initcost.Report, error) {
	raw, err := extractRaw(body)
	if err != nil {
		return nil, err
	}
	var r initcost.Report
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("the measurement is not valid JSON: %w", err)
	}
	return &r, nil
}

func extractRaw(body string) ([]byte, error) {
	if s, ok := block(body, Fence); ok {
		packed, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
		if err != nil {
			return nil, fmt.Errorf("the %s block is not base64: %w", Fence, err)
		}
		z, err := gzip.NewReader(bytes.NewReader(packed))
		if err != nil {
			return nil, fmt.Errorf("the %s block is not gzip: %w", Fence, err)
		}
		raw, err := io.ReadAll(io.LimitReader(z, maxRaw+1))
		if err != nil {
			return nil, err
		}
		if len(raw) > maxRaw {
			return nil, errors.New("the measurement is too large")
		}
		return raw, nil
	}
	if s, ok := block(body, "json"); ok {
		return []byte(s), nil
	}
	if t := strings.TrimSpace(body); strings.HasPrefix(t, "{") {
		return []byte(t), nil
	}
	return nil, errors.New("no measurement found: paste initcost.json into the form, or submit it from muninn initcost")
}

// block returns the content of the first fenced code block with the info string lang.
func block(body, lang string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) != "```"+lang {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "```" {
				return strings.Join(lines[i+1:j], "\n"), true
			}
		}
	}
	return "", false
}

// Comment is the reply to the submitter: what was filed, with each mod's status.
func Comment(res []Result) string {
	var b strings.Builder
	b.WriteString("Thank you, the measurement is filed.\n\n| Mod | Version | Status |\n| --- | --- | --- |\n")
	for _, r := range res {
		st := r.Status
		switch {
		case r.Repeat:
			st += " (already filed from this issue)"
		case r.New:
			st += " (first measurement)"
		case r.Status == Differs && r.Diff != "":
			st += ": " + r.Diff
		}
		v := r.Version
		if v == "" {
			v = "-"
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", strings.ReplaceAll(r.Name, "|", "/"), v, st)
	}
	b.WriteString("\n*submitted*: one measurement; *confirmed*: two or more people measured the same values; " +
		"*differs*: measurements disagree (shown separately, never averaged); *withdrawn*: taken back by the maintainer.\n")
	return b.String()
}

// Problems is the reply when a submission cannot be filed.
func Problems(bad []string) string {
	var b strings.Builder
	b.WriteString("The measurement could not be filed:\n\n")
	for _, x := range bad {
		fmt.Fprintf(&b, "- %s\n", x)
	}
	b.WriteString("\nMeasure with `muninn initcost -alone -limits` and submit again (edit this issue or open a new one).\n")
	return b.String()
}

// Repo is the community data's GitHub repo; Form its issue form for measurements.
const (
	Repo = "ravens-arma/ravens-data"
	Form = "submit.yml"
)

// maxURL is the longest form link Muninn opens; longer measurements are pasted by hand.
const maxURL = 8000

// SubmitURL is the link to the issue form, filled with the measurement raw (initcost.json). With ok false the
// measurement did not fit into a link: the link opens the empty form, and Body is what to paste into it.
func SubmitURL(r *initcost.Report, raw []byte) (link string, ok bool) {
	q := url.Values{}
	q.Set("template", Form)
	q.Set("title", fmt.Sprintf("Measurement: %d mods, game %s", measuredCount(r), r.Game))
	q.Set("summary", Summary(r))
	base := "https://github.com/" + Repo + "/issues/new?"
	full := url.Values{}
	for k, v := range q {
		full[k] = v
	}
	full.Set("measurement", Body(raw))
	if l := base + full.Encode(); len(l) <= maxURL {
		return l, true
	}
	if l := base + q.Encode(); len(l) <= maxURL {
		return l, false
	}
	q.Del("summary") // the form shows the measurement's summary after filing anyway
	return base + q.Encode(), false
}

// Body is the measurement as it goes into the form: an encoded code block.
func Body(raw []byte) string {
	enc := Encode(raw)
	var b strings.Builder
	b.WriteString("```" + Fence + "\n")
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\n```")
	return b.String()
}

// Summary lists what a measurement holds, readable, for the form: every measured mod, then every mod Muninn left
// out, with the reason, so a reviewer sees what the measurement does not cover.
func Summary(r *initcost.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Game %s, %s server, Muninn %s, measured %s\n", r.Game, r.Platform, r.Version, r.Date)
	if v := r.Vanilla; v != nil && v.Limits != nil {
		fmt.Fprintf(&b, "Without mods: room for %d functions/types, %d static initializers\n", v.Limits.Types, v.Limits.Statics)
	}
	var left []string
	for _, m := range r.Mods {
		name := m.Name
		if name == "" {
			name = m.GUID
		}
		if m.Skipped != "" || m.Limits == nil {
			why := m.Skipped
			if why == "" {
				why = "script limits not measured"
			}
			if name != m.GUID {
				name += " (" + m.GUID + ")"
			}
			left = append(left, fmt.Sprintf("- %s: %s\n", name, why))
			continue
		}
		fmt.Fprintf(&b, "- %s %s: ", name, m.Version)
		if m.Files == 0 && m.Classes == 0 && m.StaticKB == 0 && m.Limits.Types == 0 && m.Limits.Statics == 0 {
			b.WriteString("no scripts\n")
			continue
		}
		fmt.Fprintf(&b, "functions/types %d, static initializers %d, %d files, %d K", m.Limits.Types, m.Limits.Statics,
			m.Files, m.StaticKB)
		if o := m.Own; len(m.Needs) > 0 && o != nil && o.Limits != nil {
			fmt.Fprintf(&b, " (with the mods it needs; its own share: functions/types %d, static initializers %d, %d files)",
				o.Limits.Types, o.Limits.Statics, o.Files)
		}
		b.WriteString("\n")
	}
	if len(left) > 0 {
		fmt.Fprintf(&b, "\nNot measured (%d), left out by Muninn:\n", len(left))
		for _, l := range left {
			b.WriteString(l)
		}
	}
	return b.String()
}

func measuredCount(r *initcost.Report) int {
	n := 0
	for _, m := range r.Mods {
		if m.Skipped == "" {
			n++
		}
	}
	return n
}

// IndexURL is the community data's index, as GitHub Pages serves it.
const IndexURL = "https://ravens-arma.github.io/ravens-data/data/index.json"

// ReadIndex reads data/index.json.
func ReadIndex(r io.Reader) ([]IndexEntry, error) {
	var idx []IndexEntry
	if err := json.NewDecoder(io.LimitReader(r, 64<<20)).Decode(&idx); err != nil {
		return nil, fmt.Errorf("community data index: %w", err)
	}
	return idx, nil
}

// Known returns a lookup for initcost.Options.Known: the status of the entry with the same key, "" when it is to be
// measured: there is none, its measurements differ (another one helps there), it lacks the own share of a mod that
// needs others (submitted with Muninn 0.11.2 or older), or with onlyConfirmed it is not confirmed yet.
func Known(idx []IndexEntry, onlyConfirmed bool) func(game, guid, version string, needs []initcost.Dep) string {
	return func(game, guid, version string, needs []initcost.Dep) string {
		key := Entry{Game: game, Version: version, Needs: append([]initcost.Dep{}, needs...)}
		sort.Slice(key.Needs, func(i, j int) bool { return key.Needs[i].GUID < key.Needs[j].GUID })
		for _, e := range idx {
			if e.GUID != guid || !sameKey(Entry{Game: e.Game, Version: e.Version, Needs: e.Needs}, key) {
				continue
			}
			if e.Status == Differs || e.Status == Withdrawn || e.Recheck || e.Own == nil && len(e.Needs) > 0 || onlyConfirmed && e.Status != Confirmed {
				return ""
			}
			return e.Status
		}
		return ""
	}
}

// Withdraw marks every submission that came with issue as withdrawn, with the maintainer's reason, and rewrites
// the entries and the index. A withdrawn submission stays in the history and counts nothing. With mod (a GUID),
// only that mod's submissions from the issue are withdrawn and the issue's other mods stay (a value one run got
// wrong, as Bundeswehr Equipment before Muninn 0.11.12 fixed the load order).
func Withdraw(dir string, issue int, mod, reason, today string) ([]Result, error) {
	if issue <= 0 {
		return nil, errors.New("give the issue the measurement came with")
	}
	mod = strings.ToUpper(strings.TrimSpace(mod))
	if mod != "" && !guidRe.MatchString(mod) {
		return nil, fmt.Errorf("%q is no mod GUID (16 hex digits)", mod)
	}
	if reason = strings.TrimSpace(reason); !plainText(reason, 300) {
		return nil, errors.New("give a reason (one line, at most 300 characters)")
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "mods", "*.json"))
	paths = append([]string{filepath.Join(dir, "vanilla.json")}, paths...)
	var out []Result
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		}
		var f File
		if err := json.Unmarshal(b, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		if mod != "" && f.GUID != mod {
			continue
		}
		changed := false
		for i := range f.Entries {
			e := &f.Entries[i]
			hit := false
			for j := range e.Submissions {
				if s := &e.Submissions[j]; s.Issue == issue && s.Withdrawn == "" {
					s.Withdrawn, s.WithdrawnOn, hit = reason, today, true
				}
			}
			if hit {
				settle(e)
				changed = true
				out = append(out, Result{GUID: f.GUID, Name: f.Name, Version: e.Version, Status: e.Status})
			}
		}
		if !changed {
			continue
		}
		b, err = json.MarshalIndent(f, "", " ")
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(p, append(b, '\n'), 0o644); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		if mod != "" {
			return nil, fmt.Errorf("no submission of %s from issue #%d (or it is withdrawn already)", mod, issue)
		}
		return nil, fmt.Errorf("no submission from issue #%d (or all of them are withdrawn already)", issue)
	}
	return out, Index(dir)
}

// WithdrawComment is the reply on the issue whose submissions were withdrawn.
func WithdrawComment(res []Result, reason string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The measurements from this issue are withdrawn: %s\n\nThey stay in the history and count nothing.\n\n| Mod | Version | Status now |\n| --- | --- | --- |\n", reason)
	for _, r := range res {
		v := r.Version
		if v == "" {
			v = "-"
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", strings.ReplaceAll(r.Name, "|", "/"), v, r.Status)
	}
	return b.String()
}
