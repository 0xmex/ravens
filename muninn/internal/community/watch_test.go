package community

import (
	"errors"
	"testing"

	"github.com/ravens-arma/ravens/muninn/internal/workshop"
)

func TestNeededGone(t *testing.T) {
	m := workshop.Mod{GUID: "AAAA00000000000A", Deps: []workshop.Dep{{GUID: "BBBB00000000000B", Name: "Here"},
		{GUID: "CCCC00000000000C", Name: "Marder"}}}
	gone := func(g string) (bool, error) { return g == "CCCC00000000000C", nil }
	why, err := neededGone(m, gone)
	if err != nil || why != "needs Marder (CCCC00000000000C), not on the Workshop any more" {
		t.Fatalf("got %q, %v", why, err)
	}
	if why, _ := neededGone(workshop.Mod{}, gone); why != "" {
		t.Errorf("no deps: %q", why)
	}
	failing := func(string) (bool, error) { return false, errors.New("timeout") }
	if _, err := neededGone(m, failing); err == nil {
		t.Error("a failed lookup must not count as gone or present")
	}
}
