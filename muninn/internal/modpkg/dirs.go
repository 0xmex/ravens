package modpkg

import (
	"io"
	"os"
	"path/filepath"
)

// Dirs finds mod packages in folders (muninn -addons): the server's addons folder or the game's Workshop
// download folder (one subfolder <Name>_<GUID> per mod), or a single package folder.
type Dirs []string

// Packages reads the packages of the given GUIDs; the first folder holding a GUID wins.
func (d Dirs) Packages(guids []string) []Package {
	want := map[string]bool{}
	for _, g := range guids {
		want[g] = true
	}
	var out []Package
	for _, folder := range d.candidates() {
		if len(want) == 0 {
			break
		}
		g := FolderGUID(filepath.Base(folder))
		if g != "" && !want[g] {
			continue // named <Name>_<GUID> and not in the modset: skip without reading
		}
		p, ok := loadDir(folder)
		if !ok || !want[p.GUID] {
			continue
		}
		delete(want, p.GUID)
		out = append(out, p)
	}
	return out
}

// candidates lists the package folders: each -addons folder itself if it holds a .gproj, else its subfolders.
func (d Dirs) candidates() []string {
	var out []string
	for _, dir := range d {
		if gprojIn(dir) != "" {
			out = append(out, dir)
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
	}
	return out
}

// gprojIn is the project file of a package folder: addon.gproj, else the first *.gproj by name ("" when none).
// Many Workshop mods name it after the project (dev.gproj of ACE's dev builds, BetterViewDistance.gproj, ...).
func gprojIn(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	best := ""
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !IsGproj(n) {
			continue
		}
		if n == "addon.gproj" {
			return n
		}
		if best == "" || n < best {
			best = n
		}
	}
	return best
}

// LoadDir reads the package in dir: a Workshop package folder or an unpacked Workbench project.
func LoadDir(dir string) (Package, bool) { return loadDir(dir) }

func loadDir(dir string) (Package, bool) {
	name := gprojIn(dir)
	if name == "" {
		return Package{}, false
	}
	g, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return Package{}, false
	}
	defer g.Close()
	var sd io.Reader
	if f, err := os.Open(filepath.Join(dir, "ServerData.json")); err == nil {
		defer f.Close()
		sd = f
	}
	if f, err := os.Open(filepath.Join(dir, PakName(0))); err == nil {
		defer f.Close()
		paks := []io.ReaderAt{f}
		for n := 1; n < maxPaks; n++ {
			more, err := os.Open(filepath.Join(dir, PakName(n)))
			if err != nil {
				break
			}
			defer more.Close()
			paks = append(paks, more)
		}
		p, err := Load(g, sd, paks...)
		return p, err == nil
	}
	// a project folder (e.g. Huginn loaded unpacked from -addonsDir): its files lie in the folder
	var files []string
	filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			if rel, err := filepath.Rel(dir, path); err == nil {
				files = append(files, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	p, err := LoadUnpacked(g, sd, files)
	return p, err == nil
}
