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

// candidates lists the package folders: each -addons folder itself if it holds addon.gproj, else its subfolders.
func (d Dirs) candidates() []string {
	var out []string
	for _, dir := range d {
		if _, err := os.Stat(filepath.Join(dir, "addon.gproj")); err == nil {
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

func loadDir(dir string) (Package, bool) {
	g, err := os.Open(filepath.Join(dir, "addon.gproj"))
	if err != nil {
		return Package{}, false
	}
	defer g.Close()
	var sd io.Reader
	if f, err := os.Open(filepath.Join(dir, "ServerData.json")); err == nil {
		defer f.Close()
		sd = f
	}
	if f, err := os.Open(filepath.Join(dir, "data.pak")); err == nil {
		defer f.Close()
		p, err := Load(g, sd, f)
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
