package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/measure"
)

func TestHandler(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(t.TempDir(), "muninn")
	os.WriteFile(fake, []byte("#!/bin/sh\nout=\"\"\nwhile [ $# -gt 0 ]; do [ \"$1\" = -o ] && out=\"$2\"; shift; done\nmkdir -p \"$out\"; echo '{\"game\":\"1.6\"}' > \"$out/initcost.json\"\n"), 0o755)
	r := &measure.Runner{Dir: dir, Muninn: fake}
	if err := measure.Open(r); err != nil {
		t.Fatal(err)
	}
	h := handler(r, "correct horse battery")
	do := func(method, path, auth, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	const pw = "correct horse battery"
	if w := do("GET", "/measure/status", "", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("status without token: %d", w.Code)
	}
	if w := do("GET", "/measure/result", "wrong", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("result with a wrong token: %d", w.Code)
	}
	if w := do("GET", "/measure/result", pw, ""); w.Code != http.StatusNotFound {
		t.Errorf("result before a measurement: %d", w.Code)
	}
	if w := do("GET", "/healthz", "", ""); w.Code != 200 {
		t.Errorf("healthz: %d", w.Code)
	}
	if w := do("GET", "/measure/status", pw, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"idle"`) {
		t.Errorf("status: %d %s", w.Code, w.Body)
	}
	body := `{"mods":[{"guid":"595F2BF2F44836FB"}]}`
	if w := do("POST", "/measure/start", "wrong", body); w.Code != http.StatusUnauthorized {
		t.Errorf("wrong token: %d", w.Code)
	}
	if w := do("POST", "/measure/start", "", body); w.Code != http.StatusUnauthorized {
		t.Errorf("no token: %d", w.Code)
	}
	if w := do("POST", "/measure/start", "correct horse battery", `{"mods":[{"guid":"x"}]}`); w.Code != http.StatusBadRequest {
		t.Errorf("bad GUID: %d", w.Code)
	}
	if w := do("POST", "/measure/start", "correct horse battery", `{"mods":[],"cmd":"x"}`); w.Code != http.StatusBadRequest {
		t.Errorf("unknown field: %d", w.Code)
	}
	if w := do("GET", "/measure/start", "correct horse battery", ""); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET start: %d", w.Code)
	}
	if w := do("POST", "/measure/start", "correct horse battery", body); w.Code != http.StatusAccepted {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	for i := 0; i < 100 && r.Status().State != measure.Done; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if w := do("GET", "/measure/result", pw, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"game"`) {
		t.Errorf("result: %d %s", w.Code, w.Body)
	}
}
