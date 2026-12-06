package cliparams

import "testing"

func TestParse(t *testing.T) {
	ps := Parse("CLI Params: -server {C41618FD18E9D714}Missions/23_Campaign_Arland.conf -bindPort 2021 " +
		"-addonsDir /srv/a,/home/x/Documents/My Games/ArmaReforger/addons -addons A,B -maxFPS 60 " +
		"-logStats 10000 -logTime datetime -adminPassword hunter2 -rconPassword abc -noSound -offset -5 ")
	want := []Param{
		{"server", "{C41618FD18E9D714}Missions/23_Campaign_Arland.conf"},
		{"bindPort", "2021"},
		{"addonsDir", "/srv/a,/home/x/Documents/My Games/ArmaReforger/addons"},
		{"addons", "A,B"},
		{"maxFPS", "60"},
		{"logStats", "10000"},
		{"logTime", "datetime"},
		{"adminPassword", "hunter2"},
		{"rconPassword", "abc"},
		{"noSound", ""},
		{"offset", "-5"},
	}
	if len(ps) != len(want) {
		t.Fatalf("got %d params: %+v", len(ps), ps)
	}
	for i := range want {
		if ps[i] != want[i] {
			t.Errorf("param %d: got %+v want %+v", i, ps[i], want[i])
		}
	}
	if v, ok := ps.Get("LOGSTATS"); !ok || v != "10000" {
		t.Errorf("Get logstats: %q %v", v, ok)
	}
	if _, ok := ps.Get("config"); ok {
		t.Errorf("config must be missing")
	}
	r := ps.Redacted()
	if v, _ := r.Get("adminPassword"); v != "***" {
		t.Errorf("adminPassword not redacted: %q", v)
	}
	if v, _ := r.Get("rconPassword"); v != "***" {
		t.Errorf("rconPassword not redacted: %q", v)
	}
	if v, _ := ps.Get("adminPassword"); v != "hunter2" {
		t.Errorf("Redacted must not change the original")
	}
	if got := r[len(r)-4:].String(); got != "-adminPassword *** -rconPassword *** -noSound -offset -5" {
		t.Errorf("String: %q", got)
	}
}

func TestParseEmpty(t *testing.T) {
	if ps := Parse("CLI Params: "); len(ps) != 0 {
		t.Errorf("got %+v", ps)
	}
}

func TestRedactAddresses(t *testing.T) {
	ps := Parse("CLI Params: -server x -publicAddress 1.2.3.4 -bindIP 0.0.0.0 -a2sAddress 5.6.7.8 -maxFPS 60")
	got := ps.Redacted().String()
	want := "-server x -publicAddress *** -bindIP *** -a2sAddress *** -maxFPS 60"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestShareable(t *testing.T) {
	ps := Parse(`CLI Params: -server {C41618FD18E9D714}Missions/23_Campaign_Arland.conf -profile /home/someone/profile/ -addonsDir /home/someone/My Games/addons,C:\Users\someone\addons -adminPassword x -maxFPS 60`)
	got := ps.Shareable().String()
	want := `-server {C41618FD18E9D714}Missions/23_Campaign_Arland.conf -profile …/profile -addonsDir …/addons,…/addons -adminPassword *** -maxFPS 60`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
