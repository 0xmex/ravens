package modpkg

import (
	"bytes"
	"io"
	"os"
	"path"
	"strings"
	"testing"
)

func file(p string, b []byte) File { return File{Path: p, Size: int64(len(b)), R: bytes.NewReader(b)} }

func TestFromFiles(t *testing.T) {
	other := strings.Replace(gproj, "AAAA00000000000A", "CCCC00000000000C", 1)
	files := []File{
		file("addons/DemoMod_AAAA00000000000A/addon.gproj", []byte(gproj)),
		file("addons/DemoMod_AAAA00000000000A/ServerData.json", []byte(serverDataJSON)),
		file("addons/DemoMod_AAAA00000000000A/data.pak", pakWith("scripts/Game/Demo/A.c")),
		// not in the modset, by folder name: never read (a broken reader would fail)
		{Path: "addons/Other_DDDD00000000000D/addon.gproj", Size: 10, R: bytes.NewReader(nil)},
		// an unpacked project
		file("addons/Project/addon.gproj", []byte(other)),
		file("addons/Project/Scripts/Game/X.c", nil),
		file("addons/Project/Scripts/Game/Y.c", nil),
	}
	pkgs := FromFiles(files, []string{"AAAA00000000000A", "CCCC00000000000C"})
	if len(pkgs) != 2 {
		t.Fatalf("%d packages: %+v", len(pkgs), pkgs)
	}
	if pkgs[0].GUID != "AAAA00000000000A" || pkgs[0].Version != "1.2.3" || len(pkgs[0].Scripts) != 1 {
		t.Errorf("packed %+v", pkgs[0])
	}
	if pkgs[1].GUID != "CCCC00000000000C" || len(pkgs[1].Scripts) != 2 || pkgs[1].Scripts[0] != "Scripts/Game/X.c" {
		t.Errorf("unpacked %+v", pkgs[1])
	}
	// a single package folder picked on its own
	one := FromFiles([]File{file("addon.gproj", []byte(gproj)), file("data.pak", pakWith("scripts/A.c"))}, []string{"AAAA00000000000A"})
	if len(one) != 1 || len(one[0].Scripts) != 1 {
		t.Errorf("single folder %+v", one)
	}
}

// Many Workshop mods name the project file after the project (ACE's dev builds: dev.gproj), 7 December 2026.
func TestOtherGprojName(t *testing.T) {
	files := []File{
		file("addons/ACECoreDev_AAAA00000000000A/dev.gproj", []byte(gproj)),
		file("addons/ACECoreDev_AAAA00000000000A/dev.gproj_1.5.42_manifest.json", []byte("{}")),
		file("addons/ACECoreDev_AAAA00000000000A/ServerData.json", []byte(serverDataJSON)),
		file("addons/ACECoreDev_AAAA00000000000A/data.pak", pakWith("scripts/Game/Demo/A.c")),
	}
	if p := FromFiles(files, []string{"AAAA00000000000A"}); len(p) != 1 || p[0].Version != "1.2.3" {
		t.Errorf("files: %+v", p)
	}
	dir := t.TempDir() + "/ACECoreDev_AAAA00000000000A"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, _ := io.ReadAll(io.NewSectionReader(f.R, 0, f.Size))
		if err := os.WriteFile(dir+"/"+path.Base(f.Path), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if p := Dirs([]string{path.Dir(dir)}).Packages([]string{"AAAA00000000000A"}); len(p) != 1 || p[0].Version != "1.2.3" {
		t.Errorf("dirs: %+v", p)
	}
}

// A large mod is split over several archives (BundeswehrMod: data.pak and data001.pak, 7 December 2026): the files
// of all of them belong to it, picked as files and read from a folder.
func TestSplitPackage(t *testing.T) {
	files := []File{
		file("BigMod_AAAA00000000000A/addon.gproj", []byte(gproj)),
		file("BigMod_AAAA00000000000A/ServerData.json", []byte(serverDataJSON)),
		file("BigMod_AAAA00000000000A/data.pak", pakWith("scripts/Game/A.c")),
		file("BigMod_AAAA00000000000A/data001.pak", pakWith("scripts/Game/B.c", "Prefabs/Items/BWAR_Radio.et")),
	}
	check := func(how string, p Package) {
		if len(p.Scripts) != 2 {
			t.Errorf("%s: scripts %v", how, p.Scripts)
		}
		if o := NewIndex([]Package{p}).Owners("Prefabs/Items/BWAR_Radio.et"); len(o) != 1 {
			t.Errorf("%s: the prefab in data001.pak has no owner: %v", how, o)
		}
	}
	pkgs := FromFiles(files, []string{"AAAA00000000000A"})
	if len(pkgs) != 1 {
		t.Fatalf("%d packages", len(pkgs))
	}
	check("files", pkgs[0])

	dir := t.TempDir()
	for _, f := range files {
		b, _ := io.ReadAll(io.NewSectionReader(f.R, 0, f.Size))
		p := path.Join(dir, f.Path)
		os.MkdirAll(path.Dir(p), 0o755)
		os.WriteFile(p, b, 0o644)
	}
	p, ok := LoadDir(path.Join(dir, "BigMod_AAAA00000000000A"))
	if !ok {
		t.Fatal("LoadDir failed")
	}
	check("folder", p)
}
