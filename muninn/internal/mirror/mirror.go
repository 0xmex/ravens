// Package mirror keeps a local copy of the community data (ravens-arma/ravens-data) for muninn-web.
//
// GitHub is the single source of truth. A sync asks GitHub's API for the commit of main and its file tree, then
// downloads the files that changed from raw.githubusercontent.com at exactly that commit and checks each against the
// tree's git blob hash. Only when GitHub cannot be reached does it fall back to another muninn-web instance (a
// mirror): it reads that instance's state.json and checks the files against the hashes listed there. Such a copy is
// marked unverified until the next sync from GitHub replaces it.
//
// The copy lives in a directory with one subdirectory per state and a state.json beside the files; a new state is
// written completely before it replaces the old one, so readers never see half a sync.
package mirror

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Repo is the community data's repository on GitHub, the single source of truth.
const Repo = "ravens-arma/ravens-data"

// State describes one copy of the community data. muninn-web serves it as state.json next to the files, so another
// instance can mirror it.
type State struct {
	Commit   string            `json:"commit"`          // commit of ravens-data the files belong to
	Date     time.Time         `json:"date"`            // the commit's date
	Fetched  time.Time         `json:"fetched"`         // when this copy was taken
	Source   string            `json:"source"`          // "github" or the mirror's URL
	Verified bool              `json:"verified"`        // true when taken from GitHub and checked against its tree
	Files    map[string]string `json:"files,omitempty"` // path -> git blob hash (hex)
}

// Mirror keeps the copy in Dir.
type Mirror struct {
	Dir      string       // holds the states, "current" names the one served
	API      string       // GitHub API base, default https://api.github.com
	Raw      string       // raw file base, default https://raw.githubusercontent.com
	Fallback string       // another instance's data URL (ending in /), used only when GitHub fails
	Client   *http.Client // default: 60 s timeout

	mu    sync.RWMutex
	state *State
	path  string // directory of the current state
}

// Open loads the copy a previous run left in dir, if any.
func Open(dir string) (*Mirror, error) {
	m := &Mirror{Dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	name, err := os.ReadFile(filepath.Join(dir, "current"))
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	p := filepath.Join(dir, strings.TrimSpace(string(name)))
	b, err := os.ReadFile(filepath.Join(p, "state.json"))
	if err != nil {
		return m, nil // a broken copy is fetched again
	}
	var s State
	if json.Unmarshal(b, &s) != nil || s.Commit == "" {
		return m, nil
	}
	m.state, m.path = &s, p
	return m, nil
}

// Current returns the state served now and its directory; nil when there is no copy yet.
func (m *Mirror) Current() (*State, string) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.state, m.path
}

func (m *Mirror) client() *http.Client {
	if m.Client != nil {
		return m.Client
	}
	return &http.Client{Timeout: 60 * time.Second}
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return strings.TrimRight(s, "/")
}

// Sync fetches the newest data from GitHub, or from the fallback when GitHub fails. It returns the error of GitHub
// (and of the fallback) when neither gave a copy; the old copy is kept then.
func (m *Mirror) Sync(ctx context.Context) error {
	errGitHub := m.syncGitHub(ctx)
	if errGitHub == nil {
		return nil
	}
	if m.Fallback == "" {
		return fmt.Errorf("github: %w", errGitHub)
	}
	if err := m.syncMirror(ctx); err != nil {
		return fmt.Errorf("github: %v; mirror %s: %w", errGitHub, m.Fallback, err)
	}
	return fmt.Errorf("github: %w (serving a copy from %s)", errGitHub, m.Fallback)
}

// served reports whether a path belongs to the copy: everything GitHub Pages serves for ravens-data, without the
// repository's own dot files (.github, .gitignore).
func served(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

func (m *Mirror) getJSON(ctx context.Context, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "muninn-web")
	resp, err := m.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(v)
}

func (m *Mirror) syncGitHub(ctx context.Context) error {
	api := or(m.API, "https://api.github.com")
	var commit struct {
		SHA    string `json:"sha"`
		Commit struct {
			Committer struct {
				Date time.Time `json:"date"`
			} `json:"committer"`
		} `json:"commit"`
	}
	if err := m.getJSON(ctx, api+"/repos/"+Repo+"/commits/main", &commit); err != nil {
		return err
	}
	if commit.SHA == "" {
		return errors.New("no commit for main")
	}
	if cur, _ := m.Current(); cur != nil && cur.Verified && cur.Commit == commit.SHA {
		m.touch(commit.SHA)
		return nil
	}
	var tree struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
			SHA  string `json:"sha"`
		} `json:"tree"`
		Truncated bool `json:"truncated"`
	}
	if err := m.getJSON(ctx, api+"/repos/"+Repo+"/git/trees/"+commit.SHA+"?recursive=1", &tree); err != nil {
		return err
	}
	if tree.Truncated {
		return errors.New("the file tree is truncated")
	}
	files := map[string]string{}
	for _, e := range tree.Tree {
		if e.Type == "blob" && served(e.Path) {
			files[e.Path] = e.SHA
		}
	}
	raw := or(m.Raw, "https://raw.githubusercontent.com") + "/" + Repo + "/" + commit.SHA + "/"
	s := &State{Commit: commit.SHA, Date: commit.Commit.Committer.Date, Source: "github", Verified: true, Files: files}
	return m.write(ctx, s, raw)
}

func (m *Mirror) syncMirror(ctx context.Context) error {
	base := strings.TrimRight(m.Fallback, "/") + "/"
	var s State
	if err := m.getJSON(ctx, base+"state.json", &s); err != nil {
		return err
	}
	if s.Commit == "" || len(s.Files) == 0 {
		return errors.New("state.json lists no data")
	}
	if cur, _ := m.Current(); cur != nil && (cur.Commit == s.Commit || !s.Date.After(cur.Date)) {
		return nil // nothing newer: the own copy stays, a verified one stays verified
	}
	// another instance's copy is not verified: take only the data files, never pages or scripts
	files := map[string]string{}
	for p, h := range s.Files {
		if !fs(p) {
			return fmt.Errorf("state.json lists a bad path %q", p)
		}
		if DataFile(p) {
			files[p] = h
		}
	}
	if _, ok := files["data/index.json"]; !ok {
		return errors.New("state.json lists no data/index.json")
	}
	if len(files) > maxFiles {
		return fmt.Errorf("state.json lists %d data files, more than %d", len(files), maxFiles)
	}
	s.Files = files
	s.Source, s.Verified = strings.TrimRight(m.Fallback, "/"), false
	return m.write(ctx, &s, base)
}

// DataFile reports whether p is one of the community data's files (data/..., JSON): what muninn-web serves from a
// copy, and all a copy from another instance may hold.
func DataFile(p string) bool {
	return fs(p) && served(p) && strings.HasPrefix(p, "data/") && strings.HasSuffix(p, ".json")
}

// maxFiles and maxBytes bound a copy from another instance (the real data: about 330 files, 2 MB).
const (
	maxFiles = 20000
	maxBytes = 512 << 20
)

// fs reports whether p is a clean relative path that stays inside the copy.
func fs(p string) bool {
	return p != "" && !strings.HasPrefix(p, "/") && path.Clean(p) == p && !strings.HasPrefix(p, "../") && p != ".."
}

// touch records that GitHub still has the commit served (a sync without changes).
func (m *Mirror) touch(commit string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state == nil || m.state.Commit != commit {
		return
	}
	s := *m.state
	s.Fetched = time.Now().UTC()
	if b, err := json.MarshalIndent(&s, "", " "); err == nil && os.WriteFile(filepath.Join(m.path, "state.json"), b, 0o644) == nil {
		m.state = &s
	}
}

// write builds the state s in a new directory: files unchanged against the current copy are copied, the others
// downloaded from base and checked against their blob hash. Then it becomes current and older states are removed.
func (m *Mirror) write(ctx context.Context, s *State, base string) error {
	cur, curPath := m.Current()
	dir, err := os.MkdirTemp(m.Dir, "state-")
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(dir)
		}
	}()
	paths := make([]string, 0, len(s.Files))
	for p := range s.Files {
		if !fs(p) {
			return fmt.Errorf("bad path %q", p)
		}
		paths = append(paths, p)
	}
	sort.Strings(paths)
	// unchanged files come from the current copy, the others are downloaded, a few at a time
	jobs := make(chan string)
	errs := make(chan error, len(paths))
	var total atomic.Int64 // bytes of the copy, against a source that never ends
	var wg sync.WaitGroup
	for range downloads {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				errs <- m.place(ctx, dir, base, p, s.Files[p], cur, curPath, &total)
			}
		}()
	}
	for _, p := range paths {
		jobs <- p
	}
	close(jobs)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			return err
		}
	}
	s.Fetched = time.Now().UTC()
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), b, 0o644); err != nil {
		return err
	}
	tmp := filepath.Join(m.Dir, "current.tmp")
	if err := os.WriteFile(tmp, []byte(filepath.Base(dir)+"\n"), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(m.Dir, "current")); err != nil {
		return err
	}
	ok = true
	m.mu.Lock()
	m.state, m.path = s, dir
	m.mu.Unlock()
	m.cleanup(dir)
	return nil
}

// downloads is how many files are fetched at the same time.
const downloads = 8

// place writes the file p with blob hash want into dir: copied from the current copy when unchanged there, else
// downloaded from base and checked.
func (m *Mirror) place(ctx context.Context, dir, base, p, want string, cur *State, curPath string, total *atomic.Int64) error {
	var b []byte
	if cur != nil && cur.Files[p] == want {
		if c, err := os.ReadFile(filepath.Join(curPath, filepath.FromSlash(p))); err == nil && BlobHash(c) == want {
			b = c
		}
	}
	if b == nil {
		var err error
		if b, err = m.get(ctx, base+p); err != nil {
			return err
		}
		if got := BlobHash(b); got != want {
			return fmt.Errorf("%s: hash %s, expected %s", p, got, want)
		}
	}
	if total.Add(int64(len(b))) > maxBytes {
		return fmt.Errorf("the copy is larger than %d MB", maxBytes>>20)
	}
	out := filepath.Join(dir, filepath.FromSlash(p))
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return os.WriteFile(out, b, 0o644)
}

// cleanup removes every state but keep. Readers of the old state are served from memory paths they already opened;
// a request in flight for a removed file gets a 404 at worst.
func (m *Mirror) cleanup(keep string) {
	entries, err := os.ReadDir(m.Dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "state-") && filepath.Join(m.Dir, e.Name()) != keep {
			os.RemoveAll(filepath.Join(m.Dir, e.Name()))
		}
	}
}

func (m *Mirror) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "muninn-web")
	resp, err := m.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}

// BlobHash is git's object hash of a file's content: SHA-1 over "blob <length>\0" and the content.
func BlobHash(b []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}
