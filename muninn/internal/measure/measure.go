// Package measure runs measurements for muninn-measure, the add-on to muninn-web: one at a time, the dedicated
// server kept up to date with steamcmd, the measurement itself by the muninn binary (muninn initcost -alone -limits),
// its progress read from Muninn's output ("start 3/20 ...") with an estimate of the time left.
package measure

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/community"
	"github.com/ravens-arma/ravens/muninn/internal/initcost"
)

// ServerApp is the Steam app of the Arma Reforger dedicated server.
const ServerApp = "1874900"

// MaxMods is the most mods one measurement takes.
const MaxMods = 300

// Mod is one mod to measure; Version "" is the newest.
type Mod struct {
	GUID    string `json:"guid"`
	Version string `json:"version,omitempty"`
}

// Request is what the page asks to measure.
type Request struct {
	Mods     []Mod  `json:"mods"`
	Scenario string `json:"scenario,omitempty"`
}

// States of a measurement.
const (
	Idle      = "idle"
	Updating  = "updating"  // steamcmd brings the server up to date
	Measuring = "measuring" // muninn initcost runs
	Done      = "done"
	Failed    = "failed"
	Cancelled = "cancelled"
)

// Status is what the page polls.
type Status struct {
	State    string    `json:"state"`
	Mods     int       `json:"mods,omitempty"`
	Started  time.Time `json:"started,omitzero"`
	Finished time.Time `json:"finished,omitzero"`
	Done     int       `json:"done"`  // starts finished
	Total    int       `json:"total"` // starts planned (0 while unknown)
	// ETA: seconds left, estimated from the starts so far; -1 while there is nothing to estimate from.
	ETA    int    `json:"eta_seconds"`
	Line   string `json:"line,omitempty"` // Muninn's last line of output
	Error  string `json:"error,omitempty"`
	Result bool   `json:"result"` // an initcost.json is there (/measure/result)
	// Submit: the filled-in issue form of ravens-data for the result; SubmitFits false means the measurement did
	// not fit into the link and Body is to be pasted into the form's Measurement field.
	Submit     string `json:"submit,omitempty"`
	SubmitFits bool   `json:"submit_fits,omitempty"`
}

// Runner runs one measurement at a time in Dir: server/ (the dedicated server), cache/ (downloaded mods, kept),
// runs/<time>/ (each measurement, the newest KeepRuns kept), last/initcost.json (the newest result), steamcmd/ and
// home/ (steamcmd updates itself and keeps its state there, so the image's own files can stay read-only).
type Runner struct {
	Dir    string
	Muninn string   // the muninn binary
	Update []string // the command that installs or updates the server into Dir/server; nil: not updated
	Log    io.Writer
	// Seed is a steamcmd folder (the image's /opt/steamcmd) copied to Dir/steamcmd when that has no steamcmd.sh.
	Seed string

	mu     sync.Mutex
	st     Status
	cancel context.CancelFunc
	starts []time.Time // when each "start i/n" line began
}

// Open prepares Dir and takes up the last result.
func Open(r *Runner) error {
	for _, d := range []string{"server", "cache", "runs", "last", "home"} {
		if err := os.MkdirAll(filepath.Join(r.Dir, d), 0o755); err != nil {
			return err
		}
	}
	if r.Seed != "" {
		if _, err := os.Stat(filepath.Join(r.Dir, "steamcmd", "steamcmd.sh")); errors.Is(err, os.ErrNotExist) {
			if err := copyTree(r.Seed, filepath.Join(r.Dir, "steamcmd")); err != nil {
				return fmt.Errorf("steamcmd: %w", err)
			}
		}
	}
	r.st = Status{State: Idle, ETA: -1}
	if raw, err := os.ReadFile(r.ResultPath()); err == nil {
		r.st.State = Done
		r.setResult(raw)
	}
	if r.Log == nil {
		r.Log = io.Discard
	}
	return nil
}

// KeepRuns is how many measurement folders stay in runs/ (each holds the server's logs of its starts).
const KeepRuns = 10

// prune removes all but the newest KeepRuns folders in runs/ (their names sort by time).
func (r *Runner) prune() {
	ents, err := os.ReadDir(filepath.Join(r.Dir, "runs"))
	if err != nil {
		return
	}
	var dirs []string
	for _, e := range ents {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Strings(dirs)
	for len(dirs) > KeepRuns {
		os.RemoveAll(filepath.Join(r.Dir, "runs", dirs[0]))
		dirs = dirs[1:]
	}
}

// copyTree copies the regular files and folders of src into dst, with their permission bits; links and other
// files are skipped (the steamcmd tarball has none).
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(out, info.Mode().Perm()|0o700)
		case d.Type().IsRegular():
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			return os.WriteFile(out, b, info.Mode().Perm())
		}
		return nil
	})
}

// ResultPath is the newest initcost.json.
func (r *Runner) ResultPath() string { return filepath.Join(r.Dir, "last", "initcost.json") }

// Status returns the current state.
func (r *Runner) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.st
}

var (
	guidRe    = regexp.MustCompile(`^[0-9A-F]{16}$`)
	versionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]{0,31}$`)
	// a scenario resource: {GUID}path.conf
	scenarioRe = regexp.MustCompile(`^\{[0-9A-F]{16}\}[0-9A-Za-z_./ -]{1,200}\.conf$`)
	startRe    = regexp.MustCompile(`^start (\d+)/(\d+) `)
)

// ErrBusy: a measurement runs already.
var ErrBusy = errors.New("a measurement is running already")

// Check validates a request: GUIDs, versions and the scenario are passed to Muninn's command line.
func Check(q *Request) error {
	if len(q.Mods) == 0 {
		return errors.New("no mods")
	}
	if len(q.Mods) > MaxMods {
		return fmt.Errorf("%d mods, at most %d", len(q.Mods), MaxMods)
	}
	seen := map[string]bool{}
	for i := range q.Mods {
		m := &q.Mods[i]
		m.GUID = strings.ToUpper(strings.TrimSpace(m.GUID))
		m.Version = strings.TrimSpace(m.Version)
		if !guidRe.MatchString(m.GUID) {
			return fmt.Errorf("%q is no mod GUID", m.GUID)
		}
		if m.Version != "" && !versionRe.MatchString(m.Version) {
			return fmt.Errorf("%q is no version", m.Version)
		}
		if seen[m.GUID] {
			return fmt.Errorf("%s twice", m.GUID)
		}
		seen[m.GUID] = true
	}
	if q.Scenario != "" && !scenarioRe.MatchString(q.Scenario) {
		return fmt.Errorf("%q is no scenario resource", q.Scenario)
	}
	return nil
}

// Start begins a measurement in the background.
func (r *Runner) Start(q Request) error {
	if err := Check(&q); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.st.State == Updating || r.st.State == Measuring {
		return ErrBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.starts = nil
	r.st = Status{State: Updating, Mods: len(q.Mods), Started: time.Now().UTC(), ETA: -1}
	if r.Update == nil {
		r.st.State = Measuring
	}
	go r.run(ctx, q)
	return nil
}

// Cancel stops the running measurement (Muninn stops the server and ends).
func (r *Runner) Cancel() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel == nil || (r.st.State != Updating && r.st.State != Measuring) {
		return false
	}
	r.cancel()
	return true
}

func (r *Runner) finish(state, msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.st.State, r.st.Error, r.st.Finished, r.st.ETA = state, msg, time.Now().UTC(), -1
	r.cancel = nil
}

func (r *Runner) run(ctx context.Context, q Request) {
	if r.Update != nil {
		if err := r.exec(ctx, r.Update, nil); err != nil {
			if ctx.Err() != nil {
				r.finish(Cancelled, "")
			} else {
				r.finish(Failed, "updating the server: "+err.Error())
			}
			return
		}
		r.mu.Lock()
		r.st.State = Measuring
		r.mu.Unlock()
	}
	out := filepath.Join(r.Dir, "runs", time.Now().UTC().Format("20060102-150405"))
	mods := make([]string, len(q.Mods))
	for i, m := range q.Mods {
		mods[i] = m.GUID
		if m.Version != "" {
			mods[i] += "@" + m.Version
		}
	}
	args := []string{r.Muninn, "initcost", "-mods", strings.Join(mods, ","), "-alone", "-limits", "-skip-known",
		"-no-submit", "-server", filepath.Join(r.Dir, "server"), "-cache", filepath.Join(r.Dir, "cache"), "-o", out}
	if q.Scenario != "" {
		args = append(args, "-scenario", q.Scenario)
	}
	defer r.prune()
	err := r.exec(ctx, args, r.progress)
	if ctx.Err() != nil {
		r.finish(Cancelled, "")
		return
	}
	raw, rerr := os.ReadFile(filepath.Join(out, "initcost.json"))
	if rerr != nil {
		msg := "Muninn wrote no initcost.json"
		if err != nil {
			msg += ": " + err.Error()
		}
		if l := r.Status().Line; l != "" {
			msg += " (last line: " + l + ")"
		}
		r.finish(Failed, msg)
		return
	}
	if werr := os.WriteFile(r.ResultPath(), raw, 0o644); werr != nil {
		r.finish(Failed, werr.Error())
		return
	}
	r.mu.Lock()
	r.setResult(raw)
	r.st.Done = r.st.Total
	r.mu.Unlock()
	r.finish(Done, "")
}

// setResult fills Result and the submit link; r.mu held.
func (r *Runner) setResult(raw []byte) {
	r.st.Result = true
	var rep initcost.Report
	if json.Unmarshal(raw, &rep) == nil {
		r.st.Submit, r.st.SubmitFits = community.SubmitURL(&rep, raw)
	}
}

// exec runs a command, its output to Log and, line by line, to line. Cancelling sends SIGINT (Muninn and steamcmd
// stop cleanly), then kills after two minutes.
func (r *Runner) exec(ctx context.Context, args []string, line func(string)) error {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = r.Dir
	// a scrubbed environment, never the whole one: the measurement runs untrusted Workshop mod code through the
	// dedicated server, which inherits this, so MUNINN_MEASURE_TOKEN (the only auth key) must not be in it. HOME is
	// the volume (steamcmd keeps its state there, as the image is read-only); PATH lets the child find steamcmd's
	// helpers; the rest is dropped.
	cmd.Env = childEnv(filepath.Join(r.Dir, "home"))
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGINT) }
	cmd.WaitDelay = 2 * time.Minute
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		br := bufio.NewReader(pr)
		var cur []byte
		for {
			b, err := br.ReadByte()
			if err != nil {
				return
			}
			r.Log.Write([]byte{b})
			if b == '\n' || b == '\r' {
				if line != nil && len(cur) > 0 {
					line(string(cur) + "\n")
				}
				cur = cur[:0]
				continue
			}
			cur = append(cur, b)
			// "start 3/20 label (n mods) ... " stays open until the start ends: report it when it begins
			if line != nil && len(cur) > 6 && string(cur[len(cur)-4:]) == "... " {
				line(string(cur))
			}
		}
	}()
	err := cmd.Wait()
	pw.Close()
	<-done
	return err
}

// progress reads Muninn's output: a "start i/n" line begins start i of n; the time per start so far gives the time
// left. The first start downloads the mods, so it does not count while later ones are there.
func (r *Runner) progress(l string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s := strings.TrimSpace(l); s != "" {
		r.st.Line = s
	}
	m := startRe.FindStringSubmatch(l)
	if m == nil || strings.HasSuffix(l, "\n") {
		return
	}
	i, _ := strconv.Atoi(m[1])
	n, _ := strconv.Atoi(m[2])
	now := time.Now()
	r.starts = append(r.starts, now)
	r.st.Done, r.st.Total = i-1, n
	r.st.ETA = eta(r.starts, i, n)
}

// eta estimates the seconds left when start i of n begins at the last of starts.
func eta(starts []time.Time, i, n int) int {
	if len(starts) < 2 {
		return -1
	}
	from := 0
	if len(starts) >= 3 {
		from = 1 // leave out the first start (downloads)
	}
	per := starts[len(starts)-1].Sub(starts[from]) / time.Duration(len(starts)-1-from)
	return int((per * time.Duration(n-i+1)).Seconds())
}

// childEnv is the environment for the measurement subprocess: HOME in the volume, a plain PATH, and the few TERM/LANG
// variables a shell tool likes, but never the server's own secrets (the token above all). A fixed allowlist, so a
// new variable in the server's environment is not handed to untrusted mod code by accident.
func childEnv(home string) []string {
	env := []string{
		"HOME=" + home,
		"PATH=" + orEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"),
	}
	for _, k := range []string{"TERM", "LANG", "LC_ALL", "TZ"} {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

func orEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
