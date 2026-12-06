package modpkg

import (
	"bytes"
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
