// Command muninn-measure-server measures modsets for muninn-web, in the muninn-measure image. It is reached only
// through muninn-web (MUNINN_MEASURE), which forwards /measure/ to it:
//
//	GET  /measure/status   the state, progress and estimated time left
//	POST /measure/start    {"mods":[{"guid":..,"version":..}],"scenario":..}
//	POST /measure/cancel
//	GET  /measure/result   the newest initcost.json
//	GET  /healthz          the only path without the token
//
// MUNINN_MEASURE_TOKEN is the password (sent as "Authorization: Bearer <token>", at least 16 characters) for every
// /measure/ path: the page may face the internet, and the modset an admin measures is nobody else's business. The
// server refuses to run without one. A wrong password waits a second, one at a time, so guessing gets one try a
// second at most. The data folder (MUNINN_MEASURE_DATA, a volume) holds the dedicated server, the downloaded mods,
// the results and steamcmd. Before each measurement steamcmd brings the server up to date (MUNINN_MEASURE_UPDATE=0
// leaves it as it is, for a server mounted from outside).
package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/measure"
	"github.com/ravens-arma/ravens/muninn/internal/report"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	addr := env("MUNINN_MEASURE_ADDR", ":8080")
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		resp, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://127.0.0.1" + addr[strings.LastIndex(addr, ":"):] + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		os.Exit(0)
	}
	token := os.Getenv("MUNINN_MEASURE_TOKEN")
	if len(token) < minToken {
		log.Fatalf("MUNINN_MEASURE_TOKEN: set a password of at least %d characters (openssl rand -base64 24 makes one)", minToken)
	}
	dir := env("MUNINN_MEASURE_DATA", "/data")
	// steamcmd runs from the volume (it updates itself), seeded from the image's copy
	r := &measure.Runner{Dir: dir, Muninn: env("MUNINN_MEASURE_MUNINN", "/usr/local/bin/muninn"), Log: os.Stdout,
		Seed: env("MUNINN_MEASURE_STEAMCMD_SEED", "/opt/steamcmd")}
	if os.Getenv("MUNINN_MEASURE_UPDATE") != "0" {
		r.Update = []string{env("MUNINN_MEASURE_STEAMCMD", filepath.Join(dir, "steamcmd", "steamcmd.sh")),
			"+force_install_dir", filepath.Join(dir, "server"), "+login", "anonymous",
			"+app_update", measure.ServerApp, "+quit"}
	}
	if err := measure.Open(r); err != nil {
		log.Fatalf("data folder %s: %v", dir, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Addr: addr, Handler: handler(r, token), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 2 * time.Minute, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10}
	go func() {
		<-ctx.Done()
		r.Cancel()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(c)
	}()
	log.Printf("muninn-measure %s on %s, data in %s", report.Version, addr, dir)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// minToken is the shortest password accepted.
const minToken = 16

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func handler(r *measure.Runner, token string) http.Handler {
	want := sha256.Sum256([]byte(token))
	var slow sync.Mutex // wrong passwords wait one at a time, a second each
	authorized := func(req *http.Request) bool {
		got, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
		h := sha256.Sum256([]byte(got))
		if ok && subtle.ConstantTimeCompare(h[:], want[:]) == 1 {
			return true
		}
		slow.Lock()
		time.Sleep(time.Second)
		slow.Unlock()
		return false
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
	mux.HandleFunc("GET /measure/status", func(w http.ResponseWriter, req *http.Request) {
		if !authorized(req) {
			fail(w, http.StatusUnauthorized, "wrong password")
			return
		}
		writeJSON(w, http.StatusOK, r.Status())
	})
	mux.HandleFunc("GET /measure/result", func(w http.ResponseWriter, req *http.Request) {
		if !authorized(req) {
			fail(w, http.StatusUnauthorized, "wrong password")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="initcost.json"`)
		w.Header().Set("Cache-Control", "no-store")
		f, err := os.Open(r.ResultPath())
		if err != nil {
			fail(w, http.StatusNotFound, "no measurement yet")
			return
		}
		defer f.Close()
		io.Copy(w, f)
	})
	mux.HandleFunc("POST /measure/start", func(w http.ResponseWriter, req *http.Request) {
		if !authorized(req) {
			fail(w, http.StatusUnauthorized, "wrong password")
			return
		}
		var q measure.Request
		dec := json.NewDecoder(http.MaxBytesReader(w, req.Body, 64<<10)) // 300 mods are about 20 KB
		dec.DisallowUnknownFields()
		if err := dec.Decode(&q); err != nil {
			fail(w, http.StatusBadRequest, "the request cannot be read: "+err.Error())
			return
		}
		switch err := r.Start(q); {
		case errors.Is(err, measure.ErrBusy):
			fail(w, http.StatusConflict, err.Error())
		case err != nil:
			fail(w, http.StatusBadRequest, err.Error())
		default:
			writeJSON(w, http.StatusAccepted, r.Status())
		}
	})
	mux.HandleFunc("POST /measure/cancel", func(w http.ResponseWriter, req *http.Request) {
		if !authorized(req) {
			fail(w, http.StatusUnauthorized, "wrong password")
			return
		}
		if !r.Cancel() {
			fail(w, http.StatusConflict, "no measurement is running")
			return
		}
		writeJSON(w, http.StatusOK, r.Status())
	})
	return mux
}
