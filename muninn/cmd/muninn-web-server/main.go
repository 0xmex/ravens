// Command muninn-web-server serves the Muninn web page and a copy of the community data, for the muninn-web image.
//
//	/                   the page (MUNINN_WEB_SITE)
//	/ravens-data/       the copy of ravens-arma/ravens-data, laid out like its GitHub page, with state.json; any other
//	                    instance can mirror it from here
//	/muninn-web.json    tells the page where its data is and where it came from
//	/healthz            for Docker's health check
//	/measure/           forwarded to the muninn-measure add-on when MUNINN_MEASURE names it
//
// The data is fetched at start and then every RAVENS_DATA_INTERVAL (default 6h) after the last successful fetch;
// a failed fetch is retried every RAVENS_DATA_RETRY (default 30m). GitHub is the source; RAVENS_DATA_SOURCE names
// another instance's /ravens-data/ to fall back to when GitHub cannot be reached.
//
// HTTPS: MUNINN_WEB_TLS_CERT and MUNINN_WEB_TLS_KEY name a certificate and its key (PEM); the files are reloaded
// when they change. Let's Encrypt itself is left to a tool outside (certbot, or a reverse proxy such as Caddy).
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"log"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"path"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/mirror"
	"github.com/ravens-arma/ravens/muninn/internal/report"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func duration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < time.Minute {
		log.Fatalf("%s=%q: want a duration of at least 1m, such as 6h", key, v)
	}
	return d
}

// config is /muninn-web.json, read by the page.
type config struct {
	Data   string        `json:"data"`   // base of the community data, relative to the page
	Repo   string        `json:"repo"`   // the single source of truth
	State  *mirror.State `json:"state"`  // nil while there is no copy yet; files left out
	Muninn string        `json:"muninn"` // version of this server
	// Measure: the muninn-measure add-on is connected (MUNINN_MEASURE); the page offers measuring on this server.
	Measure bool `json:"measure,omitempty"`
}

func main() {
	addr := env("MUNINN_WEB_ADDR", ":8080")
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck(addr)) // the image has no shell and no curl
	}
	site := env("MUNINN_WEB_SITE", "/srv/site")
	data := env("MUNINN_WEB_DATA", "/var/lib/muninn-web")
	interval := duration("RAVENS_DATA_INTERVAL", 6*time.Hour)
	retry := duration("RAVENS_DATA_RETRY", 30*time.Minute)

	m, err := mirror.Open(data)
	if err != nil {
		log.Fatalf("data folder %s: %v", data, err)
	}
	m.Fallback = os.Getenv("RAVENS_DATA_SOURCE")
	if m.Fallback != "" && !strings.HasSuffix(m.Fallback, "/") {
		m.Fallback += "/"
	}
	if s, _ := m.Current(); s != nil {
		log.Printf("community data: copy of %s from %s (commit %.7s, %s)", s.Date.Format("2006-01-02"), s.Source, s.Commit, verified(s))
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go keep(ctx, m, interval, retry)

	var measure *url.URL
	if v := os.Getenv("MUNINN_MEASURE"); v != "" {
		if measure, err = url.Parse(v); err != nil || (measure.Scheme != "http" && measure.Scheme != "https") || measure.Host == "" {
			log.Fatalf("MUNINN_MEASURE=%q: want the add-on's address, such as http://muninn-measure:8080", v)
		}
		log.Printf("measuring: forwarded to %s", measure.Redacted())
	}
	cert, key := os.Getenv("MUNINN_WEB_TLS_CERT"), os.Getenv("MUNINN_WEB_TLS_KEY")
	if (cert == "") != (key == "") {
		log.Fatal("HTTPS needs both MUNINN_WEB_TLS_CERT and MUNINN_WEB_TLS_KEY")
	}
	// timeouts against clients that hold connections open; the write timeout leaves a slow line minutes for the
	// WebAssembly file (a few MB)
	srv := &http.Server{Addr: addr, Handler: handler(site, m, measure, cert != ""), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 5 * time.Minute, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(c)
	}()
	scheme := "http"
	if cert != "" {
		kp := &keyPair{cert: cert, key: key}
		if _, err := kp.get(nil); err != nil {
			log.Fatalf("HTTPS: %v", err)
		}
		srv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: kp.get}
		scheme = "https"
	}
	log.Printf("muninn-web %s on %s (%s), page from %s, data in %s", report.Version, addr, scheme, site, data)
	if scheme == "https" {
		err = srv.ListenAndServeTLS("", "")
	} else {
		err = srv.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// keyPair serves the certificate from files and reloads them when they change, so a renewal from outside (certbot,
// acme.sh, a proxy's certificate store) takes effect without a restart. Checked at most once a minute.
type keyPair struct {
	cert, key string
	mu        sync.Mutex
	loaded    *tls.Certificate
	mod       time.Time
	checked   time.Time
}

func (k *keyPair) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.loaded != nil && time.Since(k.checked) < time.Minute {
		return k.loaded, nil
	}
	k.checked = time.Now()
	mod := time.Time{}
	for _, f := range []string{k.cert, k.key} {
		st, err := os.Stat(f)
		if err != nil {
			if k.loaded != nil {
				return k.loaded, nil // keep serving the last good pair during a renewal
			}
			return nil, err
		}
		if st.ModTime().After(mod) {
			mod = st.ModTime()
		}
	}
	if k.loaded != nil && !mod.After(k.mod) {
		return k.loaded, nil
	}
	c, err := tls.LoadX509KeyPair(k.cert, k.key)
	if err != nil {
		if k.loaded != nil {
			log.Printf("HTTPS: %v; keeping the certificate loaded before", err)
			return k.loaded, nil
		}
		return nil, err
	}
	if k.loaded != nil {
		log.Printf("HTTPS: certificate reloaded")
	}
	k.loaded, k.mod = &c, mod
	return k.loaded, nil
}

// healthcheck asks the running server's /healthz; 0 when it answers.
func healthcheck(addr string) int {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	scheme, c := "http", http.Client{Timeout: 3 * time.Second}
	if os.Getenv("MUNINN_WEB_TLS_CERT") != "" {
		// the certificate names the public host, not 127.0.0.1: only liveness is checked here
		scheme = "https"
		c.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	}
	resp, err := c.Get(scheme + "://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func verified(s *mirror.State) string {
	if s.Verified {
		return "verified against GitHub"
	}
	return "not verified, a mirror's copy"
}

// keep syncs at start, then after interval, or after retry when a sync failed or only a mirror answered.
func keep(ctx context.Context, m *mirror.Mirror, interval, retry time.Duration) {
	for {
		c, cancel := context.WithTimeout(ctx, 10*time.Minute)
		err := m.Sync(c)
		cancel()
		next := interval
		if s, _ := m.Current(); err != nil {
			next = retry
			log.Printf("community data: %v; next try in %s", err, next)
		} else if s != nil {
			log.Printf("community data: commit %.7s of %s from %s (%s), next fetch in %s", s.Commit, s.Date.Format("2006-01-02"), s.Source, verified(s), next)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(next):
		}
	}
}

func handler(site string, m *mirror.Mirror, measure *url.URL, https bool) http.Handler {
	mime.AddExtensionType(".wasm", "application/wasm")
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/muninn-web.json", func(w http.ResponseWriter, r *http.Request) {
		c := config{Data: "ravens-data/", Repo: "https://github.com/" + mirror.Repo, Muninn: report.Version, Measure: measure != nil}
		if s, _ := m.Current(); s != nil {
			st := *s
			st.Files = nil
			c.State = &st
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(c)
	})
	mux.HandleFunc("/ravens-data/", func(w http.ResponseWriter, r *http.Request) {
		s, dir := m.Current()
		if s == nil {
			http.Error(w, "the community data has not been fetched yet", http.StatusServiceUnavailable)
			return
		}
		// only the data and state.json: the copy may come from another instance and is not trusted with pages or
		// scripts on this origin (the GitHub page's own index.html stays on GitHub)
		p := strings.TrimPrefix(r.URL.Path, "/ravens-data/")
		if p != "state.json" && !mirror.DataFile(p) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Security-Policy", sandboxCSP)
		http.StripPrefix("/ravens-data", http.FileServer(noDirs{http.Dir(dir)})).ServeHTTP(w, r)
	})
	mux.Handle("/", http.FileServer(noDirs{http.Dir(site)}))
	if measure != nil {
		mux.Handle("/measure/", measureProxy(measure))
	}
	return headers(mux, https)
}

// sandboxCSP is for answers that are data, not pages: a document served with it has no origin and runs nothing.
const sandboxCSP = "sandbox; default-src 'none'; frame-ancestors 'none'"

// pageCSP allows the page what it uses and nothing else: its own scripts and the WebAssembly build of Muninn, its
// styles and fonts, requests to itself (logs are read in the browser and never sent anywhere), downloads as blob:.
const pageCSP = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; font-src 'self'; " +
	"img-src 'self' data: blob:; connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'none'; " +
	"frame-ancestors 'none'"

// measurePaths are the add-on's paths; anything else under /measure/ does not reach it.
var measurePaths = map[string]string{
	"/measure/status": http.MethodGet, "/measure/result": http.MethodGet,
	"/measure/start": http.MethodPost, "/measure/cancel": http.MethodPost,
}

// measureProxy forwards the add-on's four paths and treats its answers as data: JSON only, no cookies, sandboxed,
// so a compromised add-on cannot put a page or a script on this origin.
func measureProxy(to *url.URL) http.Handler {
	p := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(to)
			r.Out.Header.Del("Cookie")
		},
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Del("Set-Cookie")
			resp.Header.Set("Content-Type", "application/json")
			resp.Header.Set("Content-Security-Policy", sandboxCSP)
			resp.Header.Set("Cache-Control", "no-store")
			resp.Body = http.MaxBytesReader(nil, resp.Body, 64<<20)
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			log.Printf("measuring: %v", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			w.Write([]byte(`{"error":"muninn-measure does not answer"}` + "\n"))
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, ok := measurePaths[r.URL.Path]
		if !ok || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		if r.Method != method && !(method == http.MethodGet && r.Method == http.MethodHead) {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		w.Header().Del("Content-Security-Policy") // the page's; ModifyResponse sets the sandbox
		p.ServeHTTP(w, r)
	})
}

// headers adds what a static page needs behind any reverse proxy: no sniffing, no referrer, no framing, no access
// for other origins, a content security policy, HSTS over HTTPS, and revalidation so a new release shows at once
// (the files are small; unchanged ones come back as 304).
func headers(h http.Handler, https bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Cache-Control", "no-cache")
		hd.Set("Content-Security-Policy", pageCSP) // the data and the add-on's answers replace it with sandboxCSP
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("Cross-Origin-Opener-Policy", "same-origin")
		hd.Set("Cross-Origin-Resource-Policy", "same-origin")
		hd.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), usb=(), serial=(), hid=(), payment=(), interest-cohort=()")
		if https {
			hd.Set("Strict-Transport-Security", "max-age=31536000")
		}
		post := r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/measure/")
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !post {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// noDirs hides directory listings: a directory without index.html is a 404.
type noDirs struct{ fs http.FileSystem }

func (n noDirs) Open(name string) (http.File, error) {
	f, err := n.fs.Open(name)
	if err != nil {
		return nil, err
	}
	if st, err := f.Stat(); err == nil && st.IsDir() {
		idx, err := n.fs.Open(path.Join(name, "index.html"))
		if err != nil {
			f.Close()
			return nil, os.ErrNotExist
		}
		idx.Close()
	}
	return f, nil
}
