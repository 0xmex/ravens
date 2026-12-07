package addons

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		text string
		want Addon
	}{
		{`gproj: '/srv/addons/MFDFramework_64EE818E08AFCF94/addon.gproj' guid: '64EE818E08AFCF94' (packed)`,
			Addon{"MFDFramework", "64EE818E08AFCF94", true, 0, false}},
		{`gproj: '/home/u/mods/QM_Core/addon.gproj' guid: '6B036E23C9D5EFD9'`,
			Addon{"QM_Core", "6B036E23C9D5EFD9", false, 0, false}},
		{`gproj: 'C:\Server\addons\My Mod_6A53544AB569AFF1\addon.gproj' guid: '6a53544ab569aff1' (packed)`,
			Addon{"My Mod", "6A53544AB569AFF1", true, 0, false}},
		{`gproj: '/game/addons/data/ArmaReforger.gproj' guid: '58D0FB3206B6F859'`,
			Addon{"data", "58D0FB3206B6F859", false, 0, false}},
		// the game's own addons, relative to the server folder (Linux and Windows servers)
		{`gproj: './addons/rally/RallyDLC.gproj' guid: '6566A2D70498DA6B' (packed)`,
			Addon{"rally", "6566A2D70498DA6B", true, 0, true}},
		{`gproj: '.\addons\core\core.gproj' guid: '5614BBCCBB55ED1C'`,
			Addon{"core", "5614BBCCBB55ED1C", false, 0, true}},
	}
	for _, tc := range tests {
		got, ok := Parse(tc.text)
		if !ok || got != tc.want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", tc.text, got, ok, tc.want)
		}
	}
	if _, ok := Parse("CLI Params: -server x"); ok {
		t.Error("accepted a non-gproj line")
	}
}

func TestDiff(t *testing.T) {
	a, b := Set{}, Set{}
	a.Add(Addon{Name: "Keep", GUID: "1"})
	a.Add(Addon{Name: "Gone", GUID: "2"})
	b.Add(Addon{Name: "Keep", GUID: "1"})
	b.Add(Addon{Name: "zNew", GUID: "4"})
	b.Add(Addon{Name: "New", GUID: "3"})
	added, removed := Diff(a, b)
	if len(added) != 2 || added[0].Name != "New" || added[1].Name != "zNew" {
		t.Errorf("added %+v", added)
	}
	if len(removed) != 1 || removed[0].Name != "Gone" {
		t.Errorf("removed %+v", removed)
	}
}

func TestSetOrder(t *testing.T) {
	s := Set{}
	s.Add(Addon{GUID: "B"})
	s.Add(Addon{GUID: "A"})
	s.Add(Addon{GUID: "B"}) // the first entry wins
	if s["B"].Order != 0 || s["A"].Order != 1 || len(s) != 2 {
		t.Errorf("%+v", s)
	}
}
