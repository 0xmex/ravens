package main

import (
	"strings"
	"testing"

	"github.com/0xmex/ravens/analyser/internal/cliparams"
	"github.com/0xmex/ravens/analyser/internal/logfile"
)

func TestHintsLogStats(t *testing.T) {
	tests := []struct {
		name string
		cli  string
		want string // substring of a hint, empty for no -logStats hint
	}{
		{"missing", "-server x -logTime datetime", "-logStats is missing"},
		{"off", "-server x -logStats 0 -logTime datetime", "-logStats 0 switches the stats lines off"},
		{"negative", "-server x -logStats -1 -logTime datetime", "-logStats -1 switches the stats lines off"},
		{"empty", "-server x -logStats -logTime datetime", `-logStats "" is not a number`},
		{"text", "-server x -logStats fast -logTime datetime", `-logStats "fast" is not a number`},
		{"coarse", "-server x -logStats 60000 -logTime datetime", "-logStats 60000 gives a coarse timeline"},
		{"recommended", "-server x -logStats 10000 -logTime datetime", ""},
		{"finer", "-server x -logStats 1000 -logTime datetime", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &session{header: logfile.Header{Found: true}, params: cliparams.Parse(tc.cli), hasCLI: true}
			var got []string
			for _, h := range hints(s) {
				if strings.Contains(h, "-logStats") {
					got = append(got, h)
				}
			}
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no -logStats hint, got %q", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], tc.want) {
				t.Fatalf("want one hint containing %q, got %q", tc.want, got)
			}
		})
	}
}
