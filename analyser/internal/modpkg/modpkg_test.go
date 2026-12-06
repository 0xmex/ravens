package modpkg

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"strings"
	"testing"
)

const gproj = `GameProject {
 ID "DemoMod"
 GUID "AAAA00000000000A"
 TITLE "Demo Mod"
 Dependencies {
  "58D0FB3206B6F859" "BBBB00000000000B"
 }
 Configurations {
  GameProjectConfig PC {
  }
 }
}`

const serverDataJSON = "\uFEFF" + `{
    "id": "AAAA00000000000A",
    "name": "Demo Mod (Workshop)",
    "revision": {"version":"1.2.3","dependencies":[{"assetId":"BBBB00000000000B","assetName":"Demo Core","version":"1.0.0"}],"env":7
    }
}`

// pakWith builds a minimal package holding the given files below one root.
func pakWith(paths ...string) []byte {
	var e []byte
	folder := func(name string, n int) {
		e = append(e, 0, byte(len(name)))
		e = append(e, name...)
		e = binary.LittleEndian.AppendUint32(e, uint32(n))
	}
	file := func(name string) {
		e = append(e, 1, byte(len(name)))
		e = append(e, name...)
		e = append(e, make([]byte, 24)...)
	}
	folder("", len(paths))
	for _, p := range paths {
		parts := strings.Split(p, "/")
		for _, d := range parts[:len(parts)-1] {
			folder(d, 1)
		}
		file(parts[len(parts)-1])
	}
	chunk := func(tag string, body []byte) []byte {
		h := []byte(tag)
		h = binary.BigEndian.AppendUint32(h, uint32(len(body)))
		return append(h, body...)
	}
	body := append([]byte("PAC1"), chunk("HEAD", make([]byte, 0x1c))...)
	body = append(body, chunk("FILE", e)...)
	return chunk("FORM", body)
}

func TestLoad(t *testing.T) {
	p, err := Load(strings.NewReader(gproj), strings.NewReader(serverDataJSON),
		bytes.NewReader(pakWith("scripts/Game/Demo/A.c", "Prefabs/X.et", "Scripts/Game/Demo/B.c")))
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "DemoMod" || p.GUID != "AAAA00000000000A" || p.Name != "Demo Mod (Workshop)" || p.Version != "1.2.3" || p.Problem != "" {
		t.Errorf("%+v", p)
	}
	wantDeps := []Dep{{"BBBB00000000000B", "Demo Core", "1.0.0"}, {"58D0FB3206B6F859", "", ""}}
	if !reflect.DeepEqual(p.Deps, wantDeps) {
		t.Errorf("deps %+v", p.Deps)
	}
	if !reflect.DeepEqual(p.Scripts, []string{"scripts/Game/Demo/A.c", "Scripts/Game/Demo/B.c"}) {
		t.Errorf("scripts %q", p.Scripts)
	}
	ix := NewIndex([]Package{p})
	if o := ix.Owners("Scripts/Game/Demo/A.c"); !reflect.DeepEqual(o, []string{"DemoMod"}) {
		t.Errorf("owners %q", o)
	}
	if o := ix.Owners("Scripts/Game/UI/Vanilla.c"); o != nil {
		t.Errorf("vanilla owners %q", o)
	}
}

func TestLoadPartial(t *testing.T) {
	p, err := Load(strings.NewReader(gproj), nil, bytes.NewReader([]byte("broken")))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Problem, "data.pak") || len(p.Deps) != 2 || p.Version != "" {
		t.Errorf("%+v", p)
	}
	if _, err := Load(strings.NewReader("GameProject {\n}"), nil, nil); err == nil {
		t.Error("gproj without GUID accepted")
	}
}

func TestFolderGUID(t *testing.T) {
	for in, want := range map[string]string{
		"DCO_AIReforger_5EDAAE0D3CC60D6B": "5EDAAE0D3CC60D6B",
		"Huginn":                          "",
		"Mod_5EDAAE0D3CC60D6":             "",
		"Mod_XYZAAE0D3CC60D6B":            "",
	} {
		if got := FolderGUID(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}

func TestLoadUnpacked(t *testing.T) {
	p, err := LoadUnpacked(strings.NewReader(gproj), nil, []string{"Scripts/Game/Demo/A.c", "addon.gproj", "Scripts/Game/Demo/readme.txt"})
	if err != nil || p.Problem != "" || len(p.Scripts) != 1 {
		t.Errorf("%+v %v", p, err)
	}
}

func TestIndexOrderTagsBase(t *testing.T) {
	core := Package{ID: "MCF_Core", GUID: "C000000000000001", Files: []string{"Configs/X.conf", "scripts/Game/MCF_Map.c"},
		Scripts: []string{"scripts/Game/MCF_Map.c"}}
	intel := Package{ID: "MCF_Intel", GUID: "C000000000000002", Deps: []Dep{{GUID: "C000000000000001"}},
		Files: []string{"Configs/X.conf", "scripts/Game/MCF_Intel_Source.c"}, Scripts: []string{"scripts/Game/MCF_Intel_Source.c"}}
	other := Package{ID: "Alpha", GUID: "C000000000000003", Files: []string{"Configs/X.conf", "scripts/Game/MCFX.c"},
		Scripts: []string{"scripts/Game/MCFX.c"}}
	ix := NewIndex([]Package{core, intel, other}) // load order: Alpha last
	if o := ix.Owners("configs/x.conf"); !reflect.DeepEqual(o, []string{"MCF_Core", "MCF_Intel", "Alpha"}) {
		t.Errorf("owners not in load order: %q", o)
	}
	if o := ix.ScriptPrefixOwners("mcf"); !reflect.DeepEqual(o, []string{"MCF_Core", "MCF_Intel"}) {
		t.Errorf("prefix owners %q (MCFX.c must not match)", o)
	}
	if o := ix.ScriptPrefixOwners("MCF_Intel"); !reflect.DeepEqual(o, []string{"MCF_Intel"}) {
		t.Errorf("full tag owners %q", o)
	}
	if b := ix.Base([]string{"MCF_Core", "MCF_Intel"}); b != "MCF_Core" {
		t.Errorf("base %q", b)
	}
	if b := ix.Base([]string{"MCF_Intel", "Alpha"}); b != "" {
		t.Errorf("base of unrelated mods %q", b)
	}
}
