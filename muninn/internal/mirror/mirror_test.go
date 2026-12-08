package mirror

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeGitHub serves the commits, trees and raw endpoints for one commit of files; tamper changes a served file
// after the tree was computed.
type fakeGitHub struct {
	commit string
	files  map[string]string
	tamper map[string]string
	down   bool
	mu     sync.Mutex
	raws   int // raw downloads
}

func (f *fakeGitHub) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/repos/"+Repo+"/commits/main", func(w http.ResponseWriter, r *http.Request) {
		if f.down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintf(w, `{"sha":%q,"commit":{"committer":{"date":"2026-12-08T10:00:0%sZ"}}}`, f.commit, f.commit[1:])
	})
	mux.HandleFunc("/api/repos/"+Repo+"/git/trees/", func(w http.ResponseWriter, r *http.Request) {
		var tree []map[string]string
		for p, c := range f.files {
			tree = append(tree, map[string]string{"path": p, "type": "blob", "sha": BlobHash([]byte(c))})
		}
		tree = append(tree, map[string]string{"path": "data", "type": "tree", "sha": "x"})
		json.NewEncoder(w).Encode(map[string]any{"tree": tree})
	})
	mux.HandleFunc("/raw/", func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/raw/"+Repo+"/"+f.commit+"/")
		c, ok := f.files[p]
		if t, bad := f.tamper[p]; bad {
			c = t
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		f.mu.Lock()
		f.raws++
		f.mu.Unlock()
		fmt.Fprint(w, c)
	})
	return mux
}

func newMirror(t *testing.T, srv *httptest.Server) *Mirror {
	t.Helper()
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m.API, m.Raw = srv.URL+"/api", srv.URL+"/raw"
	return m
}

func read(t *testing.T, m *Mirror, p string) string {
	t.Helper()
	_, dir := m.Current()
	b, err := os.ReadFile(filepath.Join(dir, p))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestBlobHash(t *testing.T) {
	// git hash-object of an empty file and of "hello\n"
	if got := BlobHash(nil); got != "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391" {
		t.Errorf("empty: %s", got)
	}
	if got := BlobHash([]byte("hello\n")); got != "ce013625030ba8dba906f756967f9e9ca394464a" {
		t.Errorf("hello: %s", got)
	}
}

func TestSyncFromGitHub(t *testing.T) {
	gh := &fakeGitHub{commit: "c1", files: map[string]string{
		"index.html": "<html>", "data/index.json": "[1]", ".github/workflows/x.yml": "secret-ish", ".gitignore": "x",
	}}
	srv := httptest.NewServer(gh.handler())
	defer srv.Close()
	m := newMirror(t, srv)

	if err := m.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, dir := m.Current()
	if s.Commit != "c1" || !s.Verified || s.Source != "github" || len(s.Files) != 2 {
		t.Fatalf("state %+v", s)
	}
	if read(t, m, "data/index.json") != "[1]" {
		t.Error("index.json")
	}
	if _, err := os.Stat(filepath.Join(dir, ".github")); err == nil {
		t.Error("dot files copied")
	}

	// unchanged commit: no download at all
	n := gh.raws
	if err := m.Sync(context.Background()); err != nil || gh.raws != n {
		t.Errorf("resync: err %v, downloads %d", err, gh.raws-n)
	}

	// a new commit changes one file: only that one is downloaded, the old state is gone
	gh.commit, gh.files["data/index.json"] = "c2", "[1,2]"
	n = gh.raws
	if err := m.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if gh.raws-n != 1 || read(t, m, "data/index.json") != "[1,2]" {
		t.Errorf("update: downloads %d", gh.raws-n)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("old state kept")
	}

	// a restart finds the copy again
	m2, err := Open(m.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := m2.Current(); s == nil || s.Commit != "c2" {
		t.Errorf("reopen: %+v", s)
	}
}

func TestSyncRejectsTamperedFile(t *testing.T) {
	gh := &fakeGitHub{commit: "c1", files: map[string]string{"data/index.json": "[1]"}}
	srv := httptest.NewServer(gh.handler())
	defer srv.Close()
	m := newMirror(t, srv)
	if err := m.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	gh.commit, gh.files["data/index.json"] = "c2", "[2]"
	gh.tamper = map[string]string{"data/index.json": "[666]"}
	if err := m.Sync(context.Background()); err == nil || !strings.Contains(err.Error(), "hash") {
		t.Fatalf("tampered file accepted: %v", err)
	}
	if s, _ := m.Current(); s.Commit != "c1" || read(t, m, "data/index.json") != "[1]" {
		t.Error("the good copy was not kept")
	}
}

// TestFallbackMirror: GitHub down, another instance serves its copy; it is taken unverified, and the next sync
// from GitHub replaces it.
func TestFallbackMirror(t *testing.T) {
	gh := &fakeGitHub{commit: "c1", files: map[string]string{"data/index.json": "[1]", "index.html": "<script>x</script>", "data/x.js": "x"}}
	srv := httptest.NewServer(gh.handler())
	defer srv.Close()
	other := newMirror(t, srv)
	if err := other.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, dir := other.Current()
	inst := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer inst.Close()

	m := newMirror(t, srv)
	m.Fallback = inst.URL + "/"
	gh.down = true
	err := m.Sync(context.Background())
	if err == nil || !strings.Contains(err.Error(), "serving a copy") {
		t.Fatalf("want a note about the copy, got %v", err)
	}
	got, _ := m.Current()
	if got == nil || got.Verified || got.Source != inst.URL || got.Commit != s.Commit || read(t, m, "data/index.json") != "[1]" {
		t.Fatalf("mirror copy %+v", got)
	}
	// an unverified copy holds the data only: no page, no script
	if len(got.Files) != 1 || got.Files["data/index.json"] == "" {
		t.Errorf("mirror copy took %v", got.Files)
	}

	// GitHub back, a newer commit; then down again: the older mirror must not replace the newer verified copy
	gh.down = false
	gh.commit, gh.files["data/index.json"] = "c2", "[1,2]"
	if err := m.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	gh.down = true
	m.Sync(context.Background())
	if got, _ := m.Current(); got.Commit != "c2" || !got.Verified {
		t.Errorf("older mirror replaced the verified copy: %+v", got)
	}
	gh.down = false
	if err := m.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.Current(); !got.Verified || got.Source != "github" {
		t.Errorf("not replaced by GitHub: %+v", got)
	}
}

func TestFallbackRejectsBadPaths(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"commit":"c1","files":{"../../etc/x":"e69de29bb2d1d6434b8b29ae775ad8c2e48c5391"}}`)
	}))
	defer bad.Close()
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer down.Close()
	m := newMirror(t, down)
	m.Fallback = bad.URL
	if err := m.Sync(context.Background()); err == nil || !strings.Contains(err.Error(), "bad path") {
		t.Fatalf("bad path accepted: %v", err)
	}
	if s, _ := m.Current(); s != nil {
		t.Error("a copy was written")
	}
}
