package report

import (
	"bytes"
	"strings"
	"testing"
)

func TestModReports(t *testing.T) {
	mods := fakeMods{{GUID: "AAAA000000000001", ID: "DemoMod", Name: "Demo Mod", Version: "1.2.3",
		Files: []string{"scripts/Game/Demo/DemoPanel.c"}, Scripts: []string{"scripts/Game/Demo/DemoPanel.c"}}}
	a, err := Analyse(Input{Name: "console.log", R: strings.NewReader(messagesLog()), Mods: mods})
	if err != nil {
		t.Fatal(err)
	}
	rs := a.Reports()
	if len(rs) != 1 || rs[0].ID != "DemoMod" || rs[0].Exceptions != 700 || rs[0].State != ReportReady {
		t.Fatalf("reports: %+v", rs)
	}
	if it := rs[0].Items[0]; it.Function != "DEMO_Panel.GetValue" || len(it.Stack) != 1 || it.Count != 700 {
		t.Errorf("item: %+v", it)
	}
	txt := ReportText(rs[0], "1.9.0.42", Version)
	for _, s := range []string{"Demo Mod (version 1.2.3) on game version 1.9.0.42", "exception, 700 times",
		"at Scripts/Game/Demo/DemoPanel.c"} {
		if !strings.Contains(txt, s) {
			t.Errorf("template lacks %q:\n%s", s, txt)
		}
	}
	md := a.ModReportsMarkdown()
	for _, bad := range []string{"Jane", "0f1e2d3c"} {
		if strings.Contains(md, bad) {
			t.Errorf("mod-reports.md holds %q", bad)
		}
	}
	if !strings.Contains(md, "#enf_showcases") {
		t.Error("no hint to look for earlier reports")
	}

	a.SetLatestVersions(map[string]string{"AAAA000000000001": "1.10.0"})
	if r := a.Reports()[0]; r.State != ReportUpdate || !strings.Contains(r.Why, "1.10.0") {
		t.Errorf("newer version: %+v", r)
	}
	var js bytes.Buffer
	if err := a.JSON(&js); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(js.String(), `"state": "update_first"`) {
		t.Error("findings.json lacks mod_reports")
	}
	var out bytes.Buffer
	a.Text(&out)
	if !strings.Contains(out.String(), "UPDATE FIRST    Demo Mod 1.2.3") {
		t.Errorf("report.txt:\n%s", out.String())
	}
}

func TestVersionNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.10.0", "1.9.9", true}, {"1.0.5", "1.0.5", false}, {"1.0", "1.0.1", false}, {"1.0.1", "1.0", true}, {"0.3.0", "0.10.0", false}} {
		if got := versionNewer(c.a, c.b); got != c.want {
			t.Errorf("%s > %s: %v", c.a, c.b, got)
		}
	}
}

func TestRedactKeepsPunctuation(t *testing.T) {
	r := &redactor{names: []string{"Jane"}}
	if got := r.text("Unknown keyword/data '<<' at offset N(N), 'Jane Doe' said 'hello there'"); got !=
		"Unknown keyword/data '<<' at offset N(N), '…' said '…'" {
		t.Errorf("redacted: %q", got)
	}
}
