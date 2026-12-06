package main

import (
	"strings"
	"testing"

	"github.com/0xmex/ravens/analyser/internal/modpkg"
)

func TestWithDependents(t *testing.T) {
	pkgs := []modpkg.Package{
		{GUID: "CORE"},
		{GUID: "MID", Deps: []modpkg.Dep{{GUID: "core"}}},
		{GUID: "TOP", Deps: []modpkg.Dep{{GUID: "MID"}}},
		{GUID: "OTHER"},
	}
	mods := []string{"CORE", "MID", "TOP", "OTHER"}
	for g, want := range map[string]string{"CORE": "CORE,MID,TOP", "MID": "MID,TOP", "TOP": "TOP", "OTHER": "OTHER"} {
		if got := strings.Join(withDependents(g, mods, pkgs), ","); got != want {
			t.Errorf("%s: %s, want %s", g, got, want)
		}
	}
	if got := strings.Join(without(mods, []string{"MID", "TOP"}), ","); got != "CORE,OTHER" {
		t.Errorf("without: %s", got)
	}
}
