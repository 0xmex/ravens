package community

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ravens-arma/ravens/muninn/internal/initcost"
)

func measurement() *initcost.Report {
	return &initcost.Report{Tool: "muninn", Version: "0.11.0", Schema: initcost.JSONSchema, Kind: "initcost", Mode: "alone",
		Date: "2026-12-06", Game: "1.9.0.42", Engine: "193598", Platform: "linux", Scenario: "{C41618FD18E9D714}Missions/23_Campaign_Arland.conf",
		Vanilla: &initcost.Totals{Files: 3000, Classes: 6000, StaticKB: 25900, CompileMs: 4000, LoadMs: 9000,
			Limits: &initcost.Limits{Types: 4557, Statics: 774}},
		Mods: []initcost.Mod{
			{GUID: "AAAA00000000000A", Name: "Top Mod", Version: "2.1", Files: 30, Classes: 60, StaticKB: 100, CompileMs: 200,
				Needs:  []initcost.Dep{{GUID: "CCCC00000000000C", Name: "Core", Version: "1.0"}},
				Limits: &initcost.Limits{Types: 157, Statics: 4},
				Own:    &initcost.Share{Files: 10, Classes: 20, StaticKB: 40, Limits: &initcost.Limits{Types: 57, Statics: 1}}},
			{GUID: "BBBB00000000000B", Name: "Broken", Version: "1", Skipped: "failed: did not start"},
		}}
}

func TestCheck(t *testing.T) {
	if bad := Check(measurement()); bad != nil {
		t.Fatalf("good measurement rejected: %v", bad)
	}
	cases := map[string]func(r *initcost.Report){
		"without -alone":           func(r *initcost.Report) { r.Mode = "" },
		"game version":             func(r *initcost.Report) { r.Game = "" },
		"without mods":             func(r *initcost.Report) { r.Vanilla.Limits = nil },
		"local path":               func(r *initcost.Report) { r.Scenario = `C:\Users\someone\x.conf` },
		"version":                  func(r *initcost.Report) { r.Mods[0].Version = "" },
		"script limits not":        func(r *initcost.Report) { r.Mods[0].Limits = nil },
		"implausible script":       func(r *initcost.Report) { r.Mods[0].Files = -1 },
		"outside what is possible": func(r *initcost.Report) { r.Mods[0].Limits.Types = 5000 },
		"GUID":                     func(r *initcost.Report) { r.Mods[0].GUID = "nope" },
		"listed twice":             func(r *initcost.Report) { r.Mods[1].GUID = r.Mods[0].GUID },
		"control characters":       func(r *initcost.Report) { r.Mods[0].Name = "a\nb" },
		"needed mod":               func(r *initcost.Report) { r.Mods[0].Needs[0].Version = "" },
		"no mod was measured":      func(r *initcost.Report) { r.Mods = r.Mods[1:] },
		"own script figures":       func(r *initcost.Report) { r.Mods[0].Own.Files = -1 },
		"own share of the script":  func(r *initcost.Report) { r.Mods[0].Own.Limits.Types = 5000 },
		"needs no other mod":       func(r *initcost.Report) { r.Mods[0].Needs = nil },
	}
	for want, change := range cases {
		r := measurement()
		change(r)
		bad := strings.Join(Check(r), "; ")
		if !strings.Contains(bad, want) {
			t.Errorf("%s: got %q", want, bad)
		}
	}
}

func TestAddStatus(t *testing.T) {
	dir := t.TempDir()
	res, err := Add(dir, measurement(), 1, "alice", "2026-12-07")
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].GUID != "vanilla" || !res[1].New || res[1].Status != Submitted {
		t.Fatalf("first: %+v", res)
	}
	// the same issue again changes nothing
	if res, _ = Add(dir, measurement(), 1, "alice", "2026-12-07"); !res[1].Repeat || res[1].Status != Submitted {
		t.Errorf("repeat: %+v", res)
	}
	// the same person again does not confirm
	if res, _ = Add(dir, measurement(), 2, "alice", "2026-12-08"); res[1].Status != Submitted {
		t.Errorf("same submitter: %+v", res)
	}
	if res, _ = Add(dir, measurement(), 3, "Bob", "2026-12-08"); res[1].Status != Confirmed || res[0].Status != Confirmed {
		t.Errorf("second submitter: %+v", res)
	}
	// another dependency version is another key
	r := measurement()
	r.Mods[0].Needs[0].Version = "1.1"
	if res, _ = Add(dir, r, 4, "carol", "2026-12-08"); !res[1].New {
		t.Errorf("new key: %+v", res)
	}
	// a different value for a known key is flagged, not averaged
	r = measurement()
	r.Mods[0].Limits.Types = 158
	if res, _ = Add(dir, r, 5, "dave", "2026-12-09"); res[1].Status != Differs || res[1].Diff != "functions/types 158 instead of 157" {
		t.Errorf("differs: %+v", res)
	}
	var f File
	b, _ := os.ReadFile(filepath.Join(dir, "mods", "AAAA00000000000A.json"))
	json.Unmarshal(b, &f)
	if len(f.Entries) != 2 || len(f.Entries[0].Submissions) != 4 || f.Entries[0].Values.Types != 157 || f.Entries[0].Status != Differs {
		t.Errorf("file %+v", f)
	}
	var idx []IndexEntry
	b, _ = os.ReadFile(filepath.Join(dir, "index.json"))
	json.Unmarshal(b, &idx)
	if len(idx) != 3 || idx[0].GUID != "vanilla" || idx[1].Name != "Top Mod" || idx[1].Submissions != 4 {
		t.Errorf("index %+v", idx)
	}
	if _, err := os.Stat(filepath.Join(dir, "mods", "BBBB00000000000B.json")); err == nil {
		t.Error("a mod that was not measured was filed")
	}
	if _, err := Add(dir, measurement(), 6, "bad login!", "2026-12-09"); err == nil {
		t.Error("malformed login accepted")
	}
	c := Comment(res)
	if !strings.Contains(c, "| Top Mod | 2.1 | differs: functions/types 158 instead of 157 |") {
		t.Errorf("comment:\n%s", c)
	}
}

func TestExtract(t *testing.T) {
	raw, _ := json.Marshal(measurement())
	for name, body := range map[string]string{
		"encoded": "### Measurement\n\n```" + Fence + "\n" + Encode(raw) + "\n```\n\n### Notes\n\nnone",
		"json":    "### Measurement\n\n```json\n" + string(raw) + "\n```\n",
		"plain":   "\n" + string(raw) + "\n",
	} {
		r, err := Extract(body)
		if err != nil || r.Game != "1.9.0.42" || len(r.Mods) != 2 {
			t.Errorf("%s: %v %+v", name, err, r)
		}
	}
	for _, body := range []string{"no data here", "```" + Fence + "\n!!!\n```", "```" + Fence + "\naGVsbG8=\n```"} {
		if _, err := Extract(body); err == nil {
			t.Errorf("accepted %q", body)
		}
	}
}

func TestSubmitURL(t *testing.T) {
	r := measurement()
	raw, _ := json.Marshal(r)
	link, ok := SubmitURL(r, raw)
	if !ok || !strings.HasPrefix(link, "https://github.com/ravens-arma/ravens-data/issues/new?") || !strings.Contains(link, "template=submit.yml") {
		t.Fatalf("%v %s", ok, link)
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Extract(u.Query().Get("measurement"))
	if err != nil || back.Mods[0].Limits.Types != 157 {
		t.Errorf("round trip: %v %+v", err, back)
	}
	if !strings.Contains(u.Query().Get("summary"), "- Top Mod 2.1: functions/types 157") {
		t.Errorf("summary %q", u.Query().Get("summary"))
	}
	for i := 0; i < 400; i++ { // a modset too large for a link
		m := r.Mods[0]
		m.GUID = fmt.Sprintf("%016X", i)
		m.Name = fmt.Sprintf("Mod with a long name number %d %x", i, i*7919)
		r.Mods = append(r.Mods, m)
	}
	raw, _ = json.Marshal(r)
	if link, ok = SubmitURL(r, raw); ok || strings.Contains(link, "measurement=") || len(link) > maxURL {
		t.Errorf("large modset in the link: %d characters", len(link))
	}
}

func TestKnown(t *testing.T) {
	dir := t.TempDir()
	if _, err := Add(dir, measurement(), 1, "alice", "2026-12-07"); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(filepath.Join(dir, "index.json"))
	defer f.Close()
	idx, err := ReadIndex(f)
	if err != nil {
		t.Fatal(err)
	}
	known := Known(idx, false)
	core := []initcost.Dep{{GUID: "CCCC00000000000C", Name: "Core", Version: "1.0"}}
	if st := known("1.9.0.42", "AAAA00000000000A", "2.1", core); st != Submitted {
		t.Errorf("known mod: %q", st)
	}
	for name, st := range map[string]string{
		"other game":    known("1.9.1.10", "AAAA00000000000A", "2.1", core),
		"other version": known("1.9.0.42", "AAAA00000000000A", "2.2", core),
		"other needs":   known("1.9.0.42", "AAAA00000000000A", "2.1", nil),
		"other mod":     known("1.9.0.42", "BBBB00000000000B", "1", nil),
	} {
		if st != "" {
			t.Errorf("%s: %q", name, st)
		}
	}
}

func TestAddOwn(t *testing.T) {
	dir := t.TempDir()
	old := measurement()
	old.Mods[0].Own = nil // Muninn 0.11.2 and older
	if _, err := Add(dir, old, 1, "alice", "2026-12-07"); err != nil {
		t.Fatal(err)
	}
	res, err := Add(dir, measurement(), 2, "bob", "2026-12-08")
	if err != nil {
		t.Fatal(err)
	}
	if res[1].Status != Confirmed {
		t.Errorf("an older submission without own share and a newer one with it: %+v", res[1])
	}
	f, _ := os.Open(filepath.Join(dir, "index.json"))
	defer f.Close()
	idx, _ := ReadIndex(f)
	if len(idx) != 2 || idx[1].Own == nil || idx[1].Own.Types != 57 || idx[1].Values.Types != 157 {
		t.Fatalf("index: %+v", idx)
	}
	other := measurement()
	other.Mods[0].Own.Limits.Types = 58
	if res, _ := Add(dir, other, 3, "carol", "2026-12-09"); res[1].Status != Differs || !strings.Contains(res[1].Diff, "own share") {
		t.Errorf("differing own share: %+v", res[1])
	}
}

func TestKnownConfirmed(t *testing.T) {
	core := []initcost.Dep{{GUID: "CCCC00000000000C", Name: "Core", Version: "1.0"}}
	own := &Values{}
	idx := []IndexEntry{
		{GUID: "AAAA00000000000A", Game: "1.9.0.42", Version: "1", Needs: core, Status: Submitted, Own: own},
		{GUID: "BBBB00000000000B", Game: "1.9.0.42", Version: "1", Needs: core, Status: Confirmed, Own: own},
		{GUID: "DDDD00000000000D", Game: "1.9.0.42", Version: "1", Needs: core, Status: Confirmed},
		{GUID: "EEEE00000000000E", Game: "1.9.0.42", Version: "1", Status: Submitted},
	}
	for _, c := range []struct {
		guid          string
		needs         []initcost.Dep
		known, confir string
	}{
		{"AAAA00000000000A", core, Submitted, ""},
		{"BBBB00000000000B", core, Confirmed, Confirmed},
		{"DDDD00000000000D", core, "", ""}, // no own share yet: measured again
		{"EEEE00000000000E", nil, Submitted, ""},
	} {
		if st := Known(idx, false)("1.9.0.42", c.guid, "1", c.needs); st != c.known {
			t.Errorf("%s -skip-known: %q", c.guid, st)
		}
		if st := Known(idx, true)("1.9.0.42", c.guid, "1", c.needs); st != c.confir {
			t.Errorf("%s -skip-confirmed: %q", c.guid, st)
		}
	}
}

func TestWithdrawMod(t *testing.T) {
	dir := t.TempDir()
	if _, err := Add(dir, measurement(), 1, "alice", "2026-12-07"); err != nil {
		t.Fatal(err)
	}
	m := measurement()
	guid := m.Mods[0].GUID
	if _, err := Withdraw(dir, 1, "zz", "bad order", "2026-12-09"); err == nil {
		t.Error("a mod that is no GUID should fail")
	}
	if _, err := Withdraw(dir, 1, "BBBB00000000000B", "bad order", "2026-12-09"); err == nil {
		t.Error("a mod the issue did not measure should fail")
	}
	res, err := Withdraw(dir, 1, strings.ToLower(guid), "measured in a random load order", "2026-12-09")
	if err != nil || len(res) != 1 || res[0].GUID != guid || res[0].Status != Withdrawn {
		t.Fatalf("withdraw %s: %v %+v", guid, err, res)
	}
	// the issue's other submissions (the start without mods) stay
	b, _ := os.ReadFile(filepath.Join(dir, "vanilla.json"))
	if strings.Contains(string(b), "withdrawn") {
		t.Error("vanilla was withdrawn too")
	}
}

func TestWithdraw(t *testing.T) {
	dir := t.TempDir()
	if _, err := Add(dir, measurement(), 1, "alice", "2026-12-07"); err != nil {
		t.Fatal(err)
	}
	other := measurement()
	other.Mods[0].Limits.Types = 160 // wrong, say by a Muninn bug
	if res, err := Add(dir, other, 2, "github-actions[bot]", "2026-12-08"); err != nil || res[1].Status != Differs {
		t.Fatalf("bot submission: %v %+v", err, res)
	}
	res, err := Withdraw(dir, 2, "", "measured with a Muninn bug (#9)", "2026-12-09")
	if err != nil || len(res) != 2 || res[1].Status != Submitted {
		t.Fatalf("withdraw #2: %v %+v", err, res)
	}
	if _, err := Withdraw(dir, 2, "", "again", "2026-12-09"); err == nil {
		t.Error("withdrawing twice should fail")
	}
	if _, err := Withdraw(dir, 1, "", "", "2026-12-09"); err == nil {
		t.Error("withdrawing without a reason should fail")
	}
	// all of a key's submissions withdrawn: status withdrawn, measured again by -skip-known
	if _, err := Withdraw(dir, 1, "", "wrong game version", "2026-12-09"); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(filepath.Join(dir, "index.json"))
	defer f.Close()
	idx, _ := ReadIndex(f)
	for _, e := range idx {
		if e.Status != Withdrawn {
			t.Errorf("%s: %s", e.GUID, e.Status)
		}
	}
	core := []initcost.Dep{{GUID: "CCCC00000000000C", Name: "Core", Version: "1.0"}}
	if st := Known(idx, false)("1.9.0.42", "AAAA00000000000A", "2.1", core); st != "" {
		t.Errorf("withdrawn entry skipped: %q", st)
	}
	// a new submission revives the key with its own values
	if res, err := Add(dir, other, 3, "bob", "2026-12-10"); err != nil || res[1].Status != Submitted {
		t.Fatalf("after withdrawal: %v %+v", err, res)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "mods", "AAAA00000000000A.json"))
	var mf File
	json.Unmarshal(b, &mf)
	if e := mf.Entries[0]; e.Values.Types != 160 || len(e.Submissions) != 3 || e.Submissions[0].Withdrawn == "" {
		t.Errorf("entry %+v", e)
	}
}

func TestSummary(t *testing.T) {
	r := measurement()
	r.Mods = append(r.Mods, initcost.Mod{GUID: "DDDD00000000000D", Name: "Map", Version: "1.0", Limits: &initcost.Limits{},
		Own: &initcost.Share{Limits: &initcost.Limits{}}})
	s := Summary(r)
	for _, want := range []string{
		"- Top Mod 2.1: functions/types 157, static initializers 4, 30 files, 100 K (with the mods it needs; its own share: functions/types 57, static initializers 1, 10 files)",
		"- Map 1.0: no scripts\n",
		"Not measured (1), left out by Muninn:\n- Broken (BBBB00000000000B): failed: did not start\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("summary lacks %q:\n%s", want, s)
		}
	}
}

func TestRecheckLoadOrder(t *testing.T) {
	needs := []initcost.Dep{{GUID: "AAAA00000000000A", Version: "1"}, {GUID: "BBBB00000000000B", Version: "1"}}
	good, bad := Values{Files: 10, Static: 5104}, Values{Files: 10, Static: 5101}
	old := func(by string, v Values) Submission { return Submission{By: by, Muninn: "0.11.9", Values: v} }
	e := Entry{Needs: needs, Submissions: []Submission{old("alice", bad), old("bob", bad)}}
	settle(&e)
	if !Recheck(&e) || e.Status != Confirmed || e.Values != bad {
		t.Fatalf("only old submissions: recheck %v, %s %+v", Recheck(&e), e.Status, e.Values)
	}
	// a measurement with the fixed load order supersedes the old ones: no "differs", its values count
	e.Submissions = append(e.Submissions, Submission{By: "github-actions[bot]", Muninn: LoadOrderFixed, Values: good})
	settle(&e)
	if Recheck(&e) || e.Status != Submitted || e.Values != good {
		t.Fatalf("after a new measurement: recheck %v, %s %+v", Recheck(&e), e.Status, e.Values)
	}
	// with one needed mod the order cannot change anything: old submissions keep counting
	one := Entry{Needs: needs[:1], Submissions: []Submission{old("alice", bad), {By: "bob", Muninn: "0.11.22", Values: good}}}
	settle(&one)
	if Recheck(&one) || one.Status != Differs {
		t.Fatalf("one needed mod: recheck %v, %s", Recheck(&one), one.Status)
	}
	// Known lets a recheck entry be measured again
	idx := []IndexEntry{{GUID: "CCCC00000000000C", Game: "1.9.0.42", Version: "3", Needs: needs, Status: Confirmed, Own: &good, Recheck: true}}
	if k := Known(idx, false)("1.9.0.42", "CCCC00000000000C", "3", needs); k != "" {
		t.Errorf("a recheck entry counts as known: %q", k)
	}
	if measured(idx, "1.9.0.42", "CCCC00000000000C", "3") {
		t.Error("a request answers a recheck entry as already measured")
	}
	idx[0].Recheck = false
	if !measured(idx, "1.9.0.42", "CCCC00000000000C", "3") {
		t.Error("a checked entry is not measured for requests")
	}
	if k := Known(idx, false)("1.9.0.42", "CCCC00000000000C", "3", needs); k != Confirmed {
		t.Errorf("a checked entry: %q", k)
	}
}
