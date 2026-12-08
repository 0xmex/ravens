//go:build js && wasm

// Command muninn-web is Muninn for the browser (WebAssembly). It reads the files the user picked as streams, so the
// logs never leave the browser and large logs need little memory. It sets globalThis.muninn:
//
//	muninn.version, muninn.commit, muninn.go  strings (go: the Go version it was built with)
//	muninn.report({name, file})          Promise<string>, the report of one session
//	muninn.analyse({name, file}[, {intervals, hitches, messages}[, [{path, file}, ...]]])
//	                                     Promise<{report, findings, timeline, modreports}>, the report, findings.json, the
//	                                     timeline (JSON, for the charts) and the reports for mod authors (JSON, "null"
//	                                     without mod folder or errors) of one session;
//	                                     the optional numbers set the list lengths of findings.json (default 10);
//	                                     the optional files are a mod folder (path relative, "/" separators) whose
//	                                     packages map the log messages to mods (like muninn -addons)
//	muninn.compare([{name, file}, ...])  Promise<{report, findings}>, the comparison of two or more sessions
//
// file is a Blob (a File from a file picker or drag and drop); name is the path shown in the report.
package main

import (
	"errors"
	"io"
	"runtime"
	"strings"
	"syscall/js"

	"github.com/ravens-arma/ravens/muninn/internal/modpkg"
	"github.com/ravens-arma/ravens/muninn/internal/report"
)

// commit is set at build time (-ldflags "-X main.commit=<sha>").
var commit = "dev"

func main() {
	api := js.Global().Get("Object").New()
	api.Set("version", report.Version)
	api.Set("commit", commit)
	api.Set("go", runtime.Version())
	api.Set("report", js.FuncOf(func(_ js.Value, args []js.Value) any {
		return promise(func() (string, error) {
			if len(args) != 1 {
				return "", errors.New("report takes one session")
			}
			var out strings.Builder
			err := report.Run(input(args[0]), &out)
			return out.String(), err
		})
	}))
	api.Set("analyse", js.FuncOf(func(_ js.Value, args []js.Value) any {
		return promiseValue(func() (any, error) {
			if len(args) < 1 || len(args) > 3 {
				return nil, errors.New("analyse takes one session, optional limits and optional mod files")
			}
			opts := report.DefaultOptions
			if len(args) >= 2 && args[1].Type() == js.TypeObject {
				for key, n := range map[string]*int{"intervals": &opts.Intervals, "hitches": &opts.Hitches, "messages": &opts.Messages} {
					if v := args[1].Get(key); v.Type() == js.TypeNumber {
						*n = v.Int()
					}
				}
			}
			in := input(args[0])
			if len(args) == 3 && args[2].Type() == js.TypeObject && args[2].Length() > 0 {
				in.Mods = webMods(args[2])
			}
			a, err := report.AnalyseWith(in, opts)
			if err != nil {
				return nil, err
			}
			var txt, fj, tl, mr strings.Builder
			if err := a.Text(&txt); err != nil {
				return nil, err
			}
			if err := a.JSON(&fj); err != nil {
				return nil, err
			}
			if err := a.TimelineJSON(&tl); err != nil {
				return nil, err
			}
			if err := a.ModReportsJSON(&mr); err != nil {
				return nil, err
			}
			return map[string]any{"report": txt.String(), "findings": fj.String(), "timeline": tl.String(),
				"modreports": mr.String()}, nil
		})
	}))
	api.Set("compare", js.FuncOf(func(_ js.Value, args []js.Value) any {
		return promiseValue(func() (any, error) {
			if len(args) != 1 || args[0].Length() < 2 {
				return nil, errors.New("compare takes two or more sessions")
			}
			var ins []report.Input
			for i := 0; i < args[0].Length(); i++ {
				ins = append(ins, input(args[0].Index(i)))
			}
			c, err := report.AnalyseCompare(ins)
			if err != nil {
				return nil, err
			}
			var txt, fj strings.Builder
			if err := c.Text(&txt); err != nil {
				return nil, err
			}
			if err := c.JSON(&fj); err != nil {
				return nil, err
			}
			return map[string]any{"report": txt.String(), "findings": fj.String()}, nil
		})
	}))
	js.Global().Set("muninn", api)
	select {} // keep the Go runtime alive for later calls
}

func input(v js.Value) report.Input {
	return report.Input{Name: v.Get("name").String(), R: &blobReader{blob: v.Get("file")}}
}

// promise runs fn in a goroutine (a js.Func callback must not block) and returns a JS Promise for its result.
func promise(fn func() (string, error)) js.Value {
	return promiseValue(func() (any, error) { return fn() })
}

// promiseValue is promise for any value js.ValueOf accepts.
func promiseValue(fn func() (any, error)) js.Value {
	var handler js.Func
	handler = js.FuncOf(func(_ js.Value, args []js.Value) any {
		resolve, reject := args[0], args[1]
		go func() {
			defer handler.Release()
			s, err := fn()
			if err != nil {
				reject.Invoke(js.Global().Get("Error").New(err.Error()))
				return
			}
			resolve.Invoke(s)
		}()
		return nil
	})
	return js.Global().Get("Promise").New(handler)
}

// await blocks the calling goroutine (never a callback) until the JS promise settles.
func await(p js.Value) (js.Value, error) {
	done := make(chan js.Value, 1)
	failed := make(chan js.Value, 1)
	onDone := js.FuncOf(func(_ js.Value, a []js.Value) any { done <- a[0]; return nil })
	onFail := js.FuncOf(func(_ js.Value, a []js.Value) any { failed <- a[0]; return nil })
	defer onDone.Release()
	defer onFail.Release()
	p.Call("then", onDone, onFail)
	select {
	case v := <-done:
		return v, nil
	case e := <-failed:
		return js.Undefined(), errors.New(e.Call("toString").String())
	}
}

// blobReader reads a Blob chunk by chunk through its stream, opened on the first Read.
// webMods is a mod folder picked on the page.
type webMods js.Value

func (w webMods) Packages(guids []string) []modpkg.Package {
	v := js.Value(w)
	files := make([]modpkg.File, 0, v.Length())
	for i := 0; i < v.Length(); i++ {
		f := v.Index(i)
		blob := f.Get("file")
		files = append(files, modpkg.File{Path: f.Get("path").String(), Size: int64(blob.Get("size").Float()), R: blobAt{blob}})
	}
	return modpkg.FromFiles(files, guids)
}

// blobAt reads byte ranges of a Blob (Blob.slice), so a large data.pak is never read as a whole.
type blobAt struct{ blob js.Value }

func (b blobAt) ReadAt(p []byte, off int64) (int, error) {
	size := int64(b.blob.Get("size").Float())
	if off >= size {
		return 0, io.EOF
	}
	end := off + int64(len(p))
	if end > size {
		end = size
	}
	buf, err := await(b.blob.Call("slice", float64(off), float64(end)).Call("arrayBuffer"))
	if err != nil {
		return 0, err
	}
	n := js.CopyBytesToGo(p, js.Global().Get("Uint8Array").New(buf))
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

type blobReader struct {
	blob   js.Value
	reader js.Value
	buf    []byte
	eof    bool
}

func (r *blobReader) Read(p []byte) (int, error) {
	for len(r.buf) == 0 {
		if r.eof {
			return 0, io.EOF
		}
		if r.reader.IsUndefined() {
			r.reader = r.blob.Call("stream").Call("getReader")
		}
		res, err := await(r.reader.Call("read"))
		if err != nil {
			return 0, err
		}
		if res.Get("done").Bool() {
			r.eof = true
			continue
		}
		chunk := res.Get("value")
		r.buf = make([]byte, chunk.Get("length").Int())
		js.CopyBytesToGo(r.buf, chunk)
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}
