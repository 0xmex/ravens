package community

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/ravens-arma/ravens/muninn/internal/workshop"
)

func TestBuiltFor(t *testing.T) {
	dir := t.TempDir()
	write := func(f File) {
		b, _ := json.Marshal(f)
		os.MkdirAll(filepath.Join(dir, "mods"), 0o755)
		os.WriteFile(filepath.Join(dir, "mods", f.GUID+".json"), b, 0o644)
	}
	write(File{GUID: "AAAA00000000000A", Name: "A", Entries: []Entry{
		{Game: "1.9.0.42", Version: "2.0"}, {Game: "1.9.0.42", Version: "0.1"}, {Game: "1.9.0.42", Version: "3", BuiltFor: "1.8.0.13"}}})
	write(File{GUID: "BBBB00000000000B", Name: "B", Entries: []Entry{{Game: "1.9.0.42", Version: "1"}}})
	write(File{GUID: "CCCC00000000000C", Name: "C", Entries: []Entry{{Game: "1.9.0.42", Version: "1"}}})
	write(File{GUID: "DDDD00000000000D", Name: "D", Entries: []Entry{{Game: "1.9.0.42", Version: "1", BuiltFor: "1.9.0.42"}}})
	calls := map[string]int{}
	mod := func(g string) (workshop.Mod, error) {
		calls[g]++
		switch g {
		case "AAAA00000000000A":
			return workshop.Mod{Games: map[string]string{"2.0": "1.6.0.119"}}, nil
		case "BBBB00000000000B":
			return workshop.Mod{}, workshop.ErrNotFound
		}
		return workshop.Mod{}, errors.New("no answer")
	}
	n, err := BuiltFor(dir, mod, io.Discard)
	if err != nil || n != 3 {
		t.Fatalf("filled %d, %v", n, err)
	}
	if calls["AAAA00000000000A"] != 1 || calls["DDDD00000000000D"] != 0 {
		t.Errorf("pages read: %v", calls)
	}
	read := func(g string) File {
		var f File
		b, _ := os.ReadFile(filepath.Join(dir, "mods", g+".json"))
		json.Unmarshal(b, &f)
		return f
	}
	a := read("AAAA00000000000A")
	if a.Entries[0].BuiltFor != "1.6.0.119" || a.Entries[1].BuiltFor != Unknown || a.Entries[2].BuiltFor != "1.8.0.13" {
		t.Errorf("A: %+v", a.Entries)
	}
	if b := read("BBBB00000000000B"); b.Entries[0].BuiltFor != Unknown {
		t.Errorf("B (gone): %+v", b.Entries)
	}
	if c := read("CCCC00000000000C"); c.Entries[0].BuiltFor != "" {
		t.Errorf("C (no answer) must wait: %+v", c.Entries)
	}
	var idx []IndexEntry
	b, _ := os.ReadFile(filepath.Join(dir, "index.json"))
	if json.Unmarshal(b, &idx); len(idx) != 6 || idx[0].BuiltFor != "1.6.0.119" {
		t.Errorf("index: %+v", idx)
	}
}
