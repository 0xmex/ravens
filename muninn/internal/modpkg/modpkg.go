// Package modpkg reads downloaded mod packages (a folder <Name>_<GUID> with addon.gproj, ServerData.json and
// data.pak, as the game client and the dedicated server download them from the Workshop): the addon ID the engine
// uses, version, dependencies and the script files, so log messages with a script path can be mapped to a mod.
package modpkg

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"

	"github.com/ravens-arma/ravens/muninn/internal/pak"
)

// Package is one mod package.
type Package struct {
	GUID    string
	ID      string // addon ID (addon.gproj ID), the name the engine uses, e.g. in GetSourceAddons
	Title   string // addon.gproj TITLE
	Name    string // Workshop name (ServerData.json), empty without it
	Version string // Workshop version (ServerData.json), empty without it
	Deps    []Dep
	Scripts []string // script files (".c" below scripts/), as stored in the package
	Files   []string // all files, as stored in the package
	Problem string   // why something could not be read, empty if all was read
}

// Dep is a dependency.
type Dep struct {
	GUID    string
	Name    string // empty when only addon.gproj names it
	Version string
}

// DisplayName is the Workshop name, else the title, else the ID.
func (p Package) DisplayName() string {
	for _, s := range []string{p.Name, p.Title, p.ID} {
		if s != "" {
			return s
		}
	}
	return p.GUID
}

var (
	gprojKey  = regexp.MustCompile(`^\s*(ID|GUID|TITLE)\s+"([^"]*)"`)
	quotedHex = regexp.MustCompile(`"([0-9A-Fa-f]{16})"`)
)

// Gproj reads addon.gproj: ID, GUID, TITLE and the GUIDs in its Dependencies block.
func Gproj(r io.Reader) (id, guid, title string, deps []string, err error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	depth, inDeps, depsDepth := 0, false, 0
	for sc.Scan() {
		line := strings.TrimPrefix(sc.Text(), "\uFEFF")
		if depth == 1 {
			if m := gprojKey.FindStringSubmatch(line); m != nil {
				switch m[1] {
				case "ID":
					id = m[2]
				case "GUID":
					guid = strings.ToUpper(m[2])
				case "TITLE":
					title = m[2]
				}
			}
			if strings.HasPrefix(strings.TrimSpace(line), "Dependencies") {
				inDeps, depsDepth = true, depth+1
			}
		}
		if inDeps {
			for _, m := range quotedHex.FindAllStringSubmatch(line, -1) {
				deps = append(deps, strings.ToUpper(m[1]))
			}
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		if inDeps && depth < depsDepth {
			inDeps = false
		}
	}
	if err := sc.Err(); err != nil {
		return "", "", "", nil, err
	}
	if guid == "" {
		return "", "", "", nil, errors.New("addon.gproj: no GUID")
	}
	return id, guid, title, deps, nil
}

// serverData is the part of ServerData.json Muninn uses.
type serverData struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Revision struct {
		Version      string `json:"version"`
		Dependencies []struct {
			AssetID   string `json:"assetId"`
			AssetName string `json:"assetName"`
			Version   string `json:"version"`
		} `json:"dependencies"`
	} `json:"revision"`
}

// PakName is the name of a package's n-th archive: data.pak, then data001.pak, data002.pak, ... A large mod is split
// over several (BundeswehrMod: data.pak and data001.pak, 7 December 2026); its files are in all of them.
func PakName(n int) string {
	if n == 0 {
		return "data.pak"
	}
	return fmt.Sprintf("data%03d.pak", n)
}

// maxPaks bounds the archives looked for: PakName(1) .. PakName(maxPaks-1).
const maxPaks = 1000

// Load reads one package. serverData may be nil and paks empty (then name, version or scripts stay empty and Problem
// says why); paks are its archives in order (data.pak, data001.pak, ...). A broken ServerData.json or archive is noted
// in Problem, not returned as an error.
func Load(gproj io.Reader, serverDataFile io.Reader, paks ...io.ReaderAt) (Package, error) {
	return load(gproj, serverDataFile, func() ([]string, string) {
		if len(paks) == 0 || paks[0] == nil {
			return nil, "no data.pak"
		}
		var all []string
		for i, f := range paks {
			files, err := pak.Files(f)
			if err != nil {
				return all, PakName(i) + ": " + err.Error()
			}
			all = append(all, files...)
		}
		return all, ""
	})
}

// LoadUnpacked reads a package that is a project folder (no data.pak), with the file paths found in the folder,
// relative to it with "/" separators.
func LoadUnpacked(gproj io.Reader, serverDataFile io.Reader, files []string) (Package, error) {
	return load(gproj, serverDataFile, func() ([]string, string) { return files, "" })
}

func load(gproj io.Reader, serverDataFile io.Reader, list func() ([]string, string)) (Package, error) {
	id, guid, title, gdeps, err := Gproj(gproj)
	if err != nil {
		return Package{}, err
	}
	p := Package{GUID: guid, ID: id, Title: title}
	var problems []string
	named := map[string]bool{}
	if serverDataFile != nil {
		b, err := io.ReadAll(serverDataFile)
		var sd serverData
		if err == nil {
			err = json.Unmarshal(bytes.TrimPrefix(b, []byte("\uFEFF")), &sd)
		}
		if err != nil {
			problems = append(problems, "ServerData.json: "+err.Error())
		} else {
			p.Name, p.Version = sd.Name, sd.Revision.Version
			for _, d := range sd.Revision.Dependencies {
				g := strings.ToUpper(d.AssetID)
				p.Deps = append(p.Deps, Dep{GUID: g, Name: d.AssetName, Version: d.Version})
				named[g] = true
			}
		}
	}
	for _, g := range gdeps {
		if !named[g] {
			p.Deps = append(p.Deps, Dep{GUID: g})
			named[g] = true
		}
	}
	var problem string
	p.Files, problem = list()
	p.Scripts = pak.Scripts(p.Files)
	if problem != "" {
		problems = append(problems, problem)
	}
	p.Problem = strings.Join(problems, "; ")
	return p, nil
}

// Index maps file paths to the mods that ship them.
type Index struct {
	owners map[string][]string // lower-case path without leading slash -> addon IDs
	ids    map[string]bool     // addon IDs of the packages
	pkgs   []Package
}

// NewIndex builds the index of the packages' files. Give the packages in load order: Owners keeps it, so the last
// owner of a file is the mod loaded last (whose file wins).
func NewIndex(pkgs []Package) *Index {
	ix := &Index{owners: map[string][]string{}, ids: map[string]bool{}, pkgs: pkgs}
	for _, p := range pkgs {
		ix.ids[p.ID] = true
		for _, s := range p.Files {
			k := normPath(s)
			if o := ix.owners[k]; len(o) == 0 || o[len(o)-1] != p.ID {
				ix.owners[k] = append(o, p.ID)
			}
		}
	}
	return ix
}

// Packages returns the packages of the index.
func (ix *Index) Packages() []Package { return ix.pkgs }

// Empty tells whether the index has no script files (no packages read).
func (ix *Index) Empty() bool { return ix == nil || len(ix.owners) == 0 }

// HasAddon tells whether a package with this addon ID was read.
func (ix *Index) HasAddon(id string) bool { return ix != nil && ix.ids[id] }

// Owners returns the addon IDs of the mods that ship the file (usually one; several when a mod replaces
// another mod's file), nil when no mod ships it (vanilla or unknown).
func (ix *Index) Owners(path string) []string {
	if ix == nil {
		return nil
	}
	return ix.owners[normPath(path)]
}

// ScriptPrefixOwners returns, in load order, the addon IDs of the mods with a script file named prefix.c or
// prefix_<anything>.c (case ignored): mods name their classes and files with a short tag, which their log lines
// often carry too ("[MCF] ..." from MCF_*.c).
func (ix *Index) ScriptPrefixOwners(prefix string) []string {
	if ix == nil || prefix == "" {
		return nil
	}
	pre := strings.ToLower(prefix)
	var out []string
	for _, p := range ix.pkgs {
		for _, s := range p.Scripts {
			base := strings.ToLower(path.Base(strings.ReplaceAll(s, `\`, "/")))
			base = strings.TrimSuffix(base, ".c")
			if base == pre || strings.HasPrefix(base, pre+"_") {
				out = append(out, p.ID)
				break
			}
		}
	}
	return out
}

// Base returns the one mod of ids that all the others depend on directly (a framework and its add-ons sharing a
// tag, e.g. MCF Core and MCF Intel), "" if there is none.
func (ix *Index) Base(ids []string) string {
	if ix == nil || len(ids) == 0 {
		return ""
	}
	byID := map[string]Package{}
	for _, p := range ix.pkgs {
		byID[p.ID] = p
	}
	for _, cand := range ids {
		base, ok := byID[cand]
		if !ok {
			continue
		}
		all := true
		for _, other := range ids {
			if other == cand {
				continue
			}
			dep := false
			for _, d := range byID[other].Deps {
				if strings.EqualFold(d.GUID, base.GUID) {
					dep = true
					break
				}
			}
			if !dep {
				all = false
				break
			}
		}
		if all {
			return cand
		}
	}
	return ""
}

func normPath(p string) string {
	p = strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
	return strings.TrimLeft(p, "/")
}

// FolderGUID returns the GUID at the end of a package folder name (<Name>_<GUID>), "" if there is none.
func FolderGUID(name string) string {
	i := strings.LastIndexByte(name, '_')
	if i < 0 || len(name)-i-1 != 16 {
		return ""
	}
	g := strings.ToUpper(name[i+1:])
	for _, c := range g {
		if !strings.ContainsRune("0123456789ABCDEF", c) {
			return ""
		}
	}
	return g
}

// Summary describes what was read, for the report.
func Summary(pkgs []Package) string {
	scripts := 0
	for _, p := range pkgs {
		scripts += len(p.Scripts)
	}
	return fmt.Sprintf("%d mod packages, %d script files", len(pkgs), scripts)
}

// IsGproj tells a project file (<name>.gproj) of a mod package; the Workshop's manifests end in _manifest.json.
func IsGproj(name string) bool { return strings.HasSuffix(name, ".gproj") && name != ".gproj" }
