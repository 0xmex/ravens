package main

import (
	"os"
	"strings"
	"testing"
)

func TestConvert(t *testing.T) {
	md := "# Title\n\n*An example.*\n\nText with `a<b>` and **bold**, see [ADMIN.md](ADMIN.md) and [here](#how-to-switch-it-on).\n\n" +
		"- one\n  two\n- three\n\n1. first\n2. second\n\n| A | B |\n| --- | --- |\n| `x` | y |\n\n```\nHGN 1 <line>\n```\n" +
		"![A chart](player-chart.png)\n\n<picture>\n  <source media=\"(prefers-color-scheme: dark)\" srcset=\"d.png\">\n  <img src=\"l.png\" alt=\"x\">\n</picture>\n\n## How to switch it on\n\nhttps://ravens-arma.github.io/ravens/ or [PLAYER.de.md](PLAYER.de.md#wie-anonym-ist-das).\n"
	got := Convert(md)
	for _, want := range []string{
		`<h1 id="title">Title</h1>`,
		`<code>a&lt;b&gt;</code>`, `<strong>bold</strong>`, `<p><em>An example.</em></p>`,
		`<a href="https://github.com/ravens-arma/ravens/blob/main/docs/ADMIN.md">ADMIN.md</a>`,
		`<a href="#how-to-switch-it-on">here</a>`,
		"<li>one two</li>", "<li>three</li>", "<ol>\n<li>first</li>",
		"<tr><th>A</th><th>B</th></tr>", "<tr><td><code>x</code></td><td>y</td></tr>",
		"<pre><code>HGN 1 &lt;line&gt;\n</code></pre>",
		`<h2 id="how-to-switch-it-on">`,
		`<p class="guide-img"><img src="player-chart.png" alt="A chart"></p>`,
		`<p class="guide-img"><picture><source media="(prefers-color-scheme: dark)" srcset="d.png"><img src="l.png" alt="x"></picture></p>`,
		`<a href="https://ravens-arma.github.io/ravens/">https://ravens-arma.github.io/ravens/</a>`,
		`<a href="players.de.html#wie-anonym-ist-das">`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "---") {
		t.Errorf("table rule line in output:\n%s", got)
	}
}

// TestGuides converts the real guides: every in-page link must find its heading.
func TestGuides(t *testing.T) {
	for _, f := range []string{"../../../docs/PLAYER.md", "../../../docs/PLAYER.de.md"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		got := Convert(string(b))
		for _, m := range reLink.FindAllStringSubmatch(string(b), -1) {
			if strings.HasPrefix(m[2], "#") && !strings.Contains(got, `id="`+m[2][1:]+`"`) {
				t.Errorf("%s: link %s has no heading", f, m[2])
			}
		}
	}
}
