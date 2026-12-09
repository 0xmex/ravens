// The runner starts processes, which WebAssembly cannot (the CI also tests ./internal/... as js/wasm).

//go:build !js

package measure

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeMuninn writes a script that acts like muninn initcost: start lines, then initcost.json in -o.
func fakeMuninn(t *testing.T, dir string, ok bool) string {
	t.Helper()
	body := `#!/bin/sh
out=""
while [ $# -gt 0 ]; do [ "$1" = "-o" ] && out="$2"; shift; done
echo "args ok"
for i in 1 2 3; do printf 'start %d/3 alone-%d (1 mods) ... ' $i $i; sleep 0.05; echo "1s"; done
`
	if ok {
		body += `mkdir -p "$out"; echo '{"game":"1.6","mods":[],"version":"test"}' > "$out/initcost.json"` + "\n"
	} else {
		body += "echo 'the full modset did not start'; exit 2\n"
	}
	p := filepath.Join(dir, "muninn")
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func wait(t *testing.T, r *Runner) Status {
	t.Helper()
	for i := 0; i < 200; i++ {
		if s := r.Status(); s.State != Updating && s.State != Measuring {
			return s
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("measurement did not end")
	return Status{}
}

func TestCheck(t *testing.T) {
	good := Request{Mods: []Mod{{GUID: "595f2bf2f44836fb", Version: "0.17.5281"}}, Scenario: "{ECC61978EDCC2B5A}Missions/23_Campaign.conf"}
	if err := Check(&good); err != nil || good.Mods[0].GUID != "595F2BF2F44836FB" {
		t.Errorf("good: %v", err)
	}
	for _, q := range []Request{
		{},
		{Mods: []Mod{{GUID: "595F2BF2F44836FB -server /"}}},
		{Mods: []Mod{{GUID: "595F2BF2F44836FB", Version: "1;rm"}}},
		{Mods: []Mod{{GUID: "595F2BF2F44836FB"}, {GUID: "595F2BF2F44836FB"}}},
		{Mods: []Mod{{GUID: "595F2BF2F44836FB"}}, Scenario: "-config /etc/passwd"},
	} {
		if Check(&q) == nil {
			t.Errorf("accepted %+v", q)
		}
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	upd := filepath.Join(dir, "update.sh")
	os.WriteFile(upd, []byte("#!/bin/sh\necho updated\n"), 0o755)
	r := &Runner{Dir: dir, Muninn: fakeMuninn(t, t.TempDir(), true), Update: []string{upd}}
	if err := Open(r); err != nil {
		t.Fatal(err)
	}
	if err := r.Start(Request{Mods: []Mod{{GUID: "595F2BF2F44836FB"}}}); err != nil {
		t.Fatal(err)
	}
	if err := r.Start(Request{Mods: []Mod{{GUID: "595F2BF2F44836FB"}}}); err != ErrBusy {
		t.Errorf("second start: %v", err)
	}
	s := wait(t, r)
	if s.State != Done || !s.Result || s.Done != 3 || s.Total != 3 || !strings.Contains(s.Submit, "ravens-data/issues/new") {
		t.Errorf("status %+v", s)
	}
	// a new runner takes up the last result
	r2 := &Runner{Dir: dir, Muninn: r.Muninn}
	if err := Open(r2); err != nil || r2.Status().State != Done || !r2.Status().Result {
		t.Errorf("reopen: %v %+v", err, r2.Status())
	}

	r3 := &Runner{Dir: t.TempDir(), Muninn: fakeMuninn(t, t.TempDir(), false)}
	Open(r3)
	r3.Start(Request{Mods: []Mod{{GUID: "595F2BF2F44836FB"}}})
	if s := wait(t, r3); s.State != Failed || !strings.Contains(s.Error, "did not start") {
		t.Errorf("failed run: %+v", s)
	}
}

func TestCancel(t *testing.T) {
	dir := t.TempDir()
	slow := filepath.Join(dir, "slow.sh")
	os.WriteFile(slow, []byte("#!/bin/sh\ntrap 'echo interrupted; exit 130' INT\nprintf 'start 1/9 full-1 (1 mods) ... '\nwhile :; do sleep 0.05; done\n"), 0o755)
	r := &Runner{Dir: dir, Muninn: slow}
	Open(r)
	r.Start(Request{Mods: []Mod{{GUID: "595F2BF2F44836FB"}}})
	for i := 0; i < 100 && r.Status().Total == 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if !r.Cancel() {
		t.Fatal("cancel refused")
	}
	if s := wait(t, r); s.State != Cancelled {
		t.Errorf("status %+v", s)
	}
}

func TestETA(t *testing.T) {
	t0 := time.Unix(0, 0)
	at := func(s ...int) []time.Time {
		var out []time.Time
		for _, x := range s {
			out = append(out, t0.Add(time.Duration(x)*time.Second))
		}
		return out
	}
	if eta(at(0), 1, 10) != -1 {
		t.Error("nothing to estimate from")
	}
	// first start took 100 s (downloads), the next ones 10 s: start 4 of 10 begins, 7 starts left
	if got := eta(at(0, 100, 110, 120), 4, 10); got != 70 {
		t.Errorf("eta %d", got)
	}
}

func TestSeedAndPrune(t *testing.T) {
	seed := t.TempDir()
	os.MkdirAll(filepath.Join(seed, "linux32"), 0o755)
	os.WriteFile(filepath.Join(seed, "steamcmd.sh"), []byte("#!/bin/sh\n"), 0o755)
	os.WriteFile(filepath.Join(seed, "linux32", "steamcmd"), []byte("x"), 0o755)
	dir := t.TempDir()
	r := &Runner{Dir: dir, Muninn: "true", Seed: seed}
	if err := Open(r); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(dir, "steamcmd", "steamcmd.sh"))
	if err != nil || st.Mode().Perm()&0o100 == 0 {
		t.Fatalf("steamcmd.sh not copied executable: %v %v", err, st)
	}
	// a steamcmd that updated itself is not overwritten
	os.WriteFile(filepath.Join(dir, "steamcmd", "steamcmd.sh"), []byte("updated"), 0o755)
	if err := Open(r); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "steamcmd", "steamcmd.sh")); string(b) != "updated" {
		t.Error("the updated steamcmd was replaced by the seed")
	}
	for i := 0; i < KeepRuns+3; i++ {
		os.MkdirAll(filepath.Join(dir, "runs", fmt.Sprintf("20261209-%06d", i)), 0o755)
	}
	r.prune()
	ents, _ := os.ReadDir(filepath.Join(dir, "runs"))
	if len(ents) != KeepRuns || ents[0].Name() != "20261209-000003" {
		t.Errorf("after prune: %d runs, first %s", len(ents), ents[0].Name())
	}
}

func TestChildEnvHasNoSecrets(t *testing.T) {
	t.Setenv("MUNINN_MEASURE_TOKEN", "super-secret-token")
	t.Setenv("PATH", "/usr/bin")
	env := childEnv("/data/home")
	for _, e := range env {
		if strings.Contains(e, "super-secret-token") || strings.HasPrefix(e, "MUNINN_MEASURE_TOKEN") {
			t.Fatalf("the token reached the child environment: %q", e)
		}
	}
	var home, path bool
	for _, e := range env {
		home = home || e == "HOME=/data/home"
		path = path || e == "PATH=/usr/bin"
	}
	if !home || !path {
		t.Fatalf("child env missing HOME or PATH: %v", env)
	}
}
