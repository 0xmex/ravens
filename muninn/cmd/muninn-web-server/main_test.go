package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	h := handler(site, m, nil, false)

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
	h = handler(site, m, nil, false)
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
	for _, k := range []string{"Content-Security-Policy", "X-Frame-Options", "Cross-Origin-Opener-Policy", "Permissions-Policy"} {
		if w.Header().Get(k) == "" {
			t.Errorf("no %s", k)
		}
	}
	if w.Header().Get("Strict-Transport-Security") != "" {
		t.Error("HSTS over plain HTTP")
	}

	// from the copy only the data and state.json, sandboxed: a mirror's page or script never runs on this origin
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<script>x</script>"), 0o644)
	os.WriteFile(filepath.Join(dir, "data", "evil.js"), []byte("x"), 0o644)
	for _, p := range []string{"/ravens-data/index.html", "/ravens-data/data/evil.js", "/ravens-data/"} {
		if w := get(t, h, "GET", p); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	if w := get(t, h, "GET", "/ravens-data/data/index.json"); !strings.HasPrefix(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("data CSP %q", w.Header().Get("Content-Security-Policy"))
	}
}

// TestMeasureProxy: /measure/ goes to the add-on, POST only there, and the page learns it is connected.
func TestMeasureProxy(t *testing.T) {
	add := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Write([]byte(r.Method + " " + r.URL.Path + " " + r.Header.Get("Authorization") + " " + string(b)))
	}))
	defer add.Close()
	u, _ := url.Parse(add.URL)
	m, _ := mirror.Open(t.TempDir())
	h := handler(t.TempDir(), m, u, true)
	req := httptest.NewRequest("POST", "/measure/start", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Body.String() != "POST /measure/start Bearer x {}" {
		t.Errorf("proxied: %d %q", w.Code, w.Body)
	}
	if ct, csp := w.Header().Get("Content-Type"), w.Header().Get("Content-Security-Policy"); ct != "application/json" || !strings.HasPrefix(csp, "sandbox") {
		t.Errorf("proxied answer: type %q, CSP %q", ct, csp)
	}
	if w.Header().Get("Strict-Transport-Security") == "" {
		t.Error("no HSTS over HTTPS")
	}
	// only the add-on's four paths, each with its method
	for _, c := range []struct{ method, path string }{{"GET", "/measure/start"}, {"POST", "/measure/status"}, {"GET", "/measure/debug"}, {"GET", "/measure/status?x=1"}} {
		if w := get(t, h, c.method, c.path); w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s: %d", c.method, c.path, w.Code)
		}
	}
	big := httptest.NewRequest("POST", "/measure/start", strings.NewReader(strings.Repeat("x", 100<<10)))
	w = httptest.NewRecorder()
	h.ServeHTTP(w, big)
	if strings.Contains(w.Body.String(), strings.Repeat("x", 70<<10)) {
		t.Error("a body over 64 KB reached the add-on")
	}
	if w := get(t, h, "POST", "/muninn-web.json"); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST elsewhere: %d", w.Code)
	}
	if w := get(t, h, "GET", "/muninn-web.json"); !strings.Contains(w.Body.String(), `"measure":true`) {
		t.Errorf("config: %s", w.Body)
	}
}
