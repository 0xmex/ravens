package modpkg

import (
	"io"
	"path"
	"strings"
)

// File is one file of a picked folder tree (the web page's mod folder picker): its path with "/" separators,
// relative to the picked folder's parent, and its content.
type File struct {
	Path string
	Size int64
	R    io.ReaderAt
}

// FromFiles reads the packages of the given GUIDs from a list of files: every folder holding an addon.gproj is a
// package (a Workshop download <Name>_<GUID> with data.pak, or an unpacked project). Folders named <Name>_<GUID>
// with a GUID outside the modset are skipped without reading; the first folder holding a GUID wins.
func FromFiles(files []File, guids []string) []Package {
	want := map[string]bool{}
	for _, g := range guids {
		want[g] = true
	}
	byPath := map[string]File{}
	var folders []string
	for _, f := range files {
		byPath[f.Path] = f
		if path.Base(f.Path) == "addon.gproj" {
			folders = append(folders, path.Dir(f.Path))
		}
	}
	var out []Package
	for _, dir := range folders {
		if len(want) == 0 {
			break
		}
		if g := FolderGUID(path.Base(dir)); g != "" && !want[g] {
			continue
		}
		p, ok := loadFiles(dir, files, byPath)
		if !ok || !want[p.GUID] {
			continue
		}
		delete(want, p.GUID)
		out = append(out, p)
	}
	return out
}

func loadFiles(dir string, files []File, byPath map[string]File) (Package, bool) {
	at := func(name string) (File, bool) {
		if dir == "." {
			f, ok := byPath[name]
			return f, ok
		}
		f, ok := byPath[dir+"/"+name]
		return f, ok
	}
	reader := func(f File) io.Reader { return io.NewSectionReader(f.R, 0, f.Size) }
	g, _ := at("addon.gproj")
	var sd io.Reader
	if f, ok := at("ServerData.json"); ok {
		sd = reader(f)
	}
	if f, ok := at("data.pak"); ok {
		p, err := Load(reader(g), sd, f.R)
		return p, err == nil
	}
	prefix := dir + "/"
	if dir == "." {
		prefix = ""
	}
	var rel []string
	for _, f := range files {
		if strings.HasPrefix(f.Path, prefix) {
			rel = append(rel, strings.TrimPrefix(f.Path, prefix))
		}
	}
	p, err := LoadUnpacked(reader(g), sd, rel)
	return p, err == nil
}
