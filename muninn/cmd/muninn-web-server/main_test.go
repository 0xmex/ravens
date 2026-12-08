package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ravens-arma/ravens/muninn/internal/mirror"
)

func get(t *testing.T, h http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}

func TestHandler(t *testing.T) {
	site := t.TempDir()
	os.WriteFile(filepath.Join(site, "index.html"), []byte("<html>page"), 0o644)
	os.WriteFile(filepath.Join(site, "muninn.wasm"), []byte("\x00asm"), 0o644)
	os.Mkdir(filepath.Join(site, "sub"), 0o755)
	data := t.TempDir()
	m, err := mirror.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	h := handler(site, m)

	// before the first fetch: the page runs, the data is not there yet
	if w := get(t, h, "GET", "/"); w.Code != 200 || !strings.Contains(w.Body.String(), "page") {
		t.Errorf("page: %d", w.Code)
	}
	if w := get(t, h, "GET", "/ravens-data/data/index.json"); w.Code != http.StatusServiceUnavailable {
		t.Errorf("data before fetch: %d", w.Code)
	}
	var c config
	w := get(t, h, "GET", "/muninn-web.json")
	if json.Unmarshal(w.Body.Bytes(), &c) != nil || c.Data != "ravens-data/" || c.State != nil || !strings.HasSuffix(c.Repo, mirror.Repo) {
		t.Errorf("config before fetch: %s", w.Body)
	}

	// a copy as a sync leaves it
	dir := filepath.Join(data, "state-x")
	os.MkdirAll(filepath.Join(dir, "data"), 0o755)
	os.WriteFile(filepath.Join(dir, "data", "index.json"), []byte("[]"), 0o644)
	os.WriteFile(filepath.Join(dir, "state.json"), []byte(`{"commit":"abc","source":"github","verified":true,"files":{"data/index.json":"x"}}`), 0o644)
	os.WriteFile(filepath.Join(data, "current"), []byte("state-x\n"), 0o644)
	if m, err = mirror.Open(data); err != nil {
		t.Fatal(err)
	}
	h = handler(site, m)
	if w := get(t, h, "GET", "/ravens-data/data/index.json"); w.Code != 200 || w.Body.String() != "[]" {
		t.Errorf("data: %d %q", w.Code, w.Body)
	}
	if w := get(t, h, "GET", "/ravens-data/state.json"); w.Code != 200 || !strings.Contains(w.Body.String(), `"files"`) {
		t.Errorf("state.json for mirrors: %d", w.Code)
	}
	w = get(t, h, "GET", "/muninn-web.json")
	if json.Unmarshal(w.Body.Bytes(), &c) != nil || c.State == nil || c.State.Commit != "abc" || !c.State.Verified || strings.Contains(w.Body.String(), `"files"`) {
		t.Errorf("config: %s", w.Body)
	}

	// no listings, no writes, the right type for the WebAssembly file, headers everywhere
	for _, p := range []string{"/sub/", "/ravens-data/data/"} {
		if w := get(t, h, "GET", p); w.Code != http.StatusNotFound {
			t.Errorf("listing %s: %d", p, w.Code)
		}
	}
	if w := get(t, h, "POST", "/"); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", w.Code)
	}
	w = get(t, h, "GET", "/muninn.wasm")
	if ct := w.Header().Get("Content-Type"); ct != "application/wasm" {
		t.Errorf("wasm type %q", ct)
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("headers %v", w.Header())
	}
	if w := get(t, h, "GET", "/healthz"); w.Code != 200 {
		t.Errorf("healthz: %d", w.Code)
	}
}
