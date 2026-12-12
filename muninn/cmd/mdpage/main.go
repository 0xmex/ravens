// Command mdpage turns a guide in docs/ (PLAYER.md, PLAYER.de.md) into a page of the Muninn web site, so the site
// shows the same text as GitHub without a second copy. It knows the Markdown the guides use: headings, paragraphs,
// lists, tables, fenced code, **bold**, `code` and links. Used by tools/build-web.sh; not part of the releases.
//
// Usage: mdpage -lang en|de -title <title> <file.md>  (writes the page to standard output)
package main

import (
	"bufio"
	"flag"
	"fmt"
	"html"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode"
)

// links maps the guides' relative links to the site's pages or to GitHub.
var links = map[string]string{
	"PLAYER.md":    "players.html",
	"PLAYER.de.md": "players.de.html",
	"ADMIN.md":     "https://github.com/ravens-arma/ravens/blob/main/docs/ADMIN.md",
}

func main() {
	lang := flag.String("lang", "en", "page language")
	title := flag.String("title", "Muninn", "page title")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: mdpage -lang en|de -title <title> <file.md>")
		os.Exit(2)
	}
	b, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "mdpage:", err)
		os.Exit(1)
	}
	if err := page(os.Stdout, *lang, *title, string(b)); err != nil {
		fmt.Fprintln(os.Stderr, "mdpage:", err)
		os.Exit(1)
	}
}

// page writes the whole HTML page around the converted guide.
func page(w io.Writer, lang, title, md string) error {
	bw := bufio.NewWriter(w)
	fmt.Fprintf(bw, head, lang, html.EscapeString(title))
	bw.WriteString(Convert(md))
	bw.WriteString(foot)
	return bw.Flush()
}

const head = `<!DOCTYPE html>
<html lang="%s">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'self'; script-src 'none'; img-src 'self' data:; style-src 'self'; form-action 'none'; base-uri 'none'; object-src 'none'">
<meta name="referrer" content="no-referrer">
<title>%s</title>
<link rel="icon" href="data:,">
<link rel="stylesheet" href="style.css">
</head>
<body>
<header class="topbar">
  <div class="wrap topbar-in">
    <a class="brand" href="./">
      <svg class="logo" viewBox="0 0 24 24" aria-hidden="true"><path d="M3 15c3-1 5-4 6-7 1-3 3-5 7-5 2 0 3 1 4 2l2 1-2 1c0 4-2 8-6 10l1 4h-2l-1-3-3 1v2H7v-2c-2 0-3-1-4-4z"/></svg>
      <span class="brand-name">Muninn</span>
      <span class="brand-sub">Arma Reforger server log analyser</span>
    </a>
    <nav class="nav">
      <a href="./">Analyse logs</a>
      <a href="players.html">For players</a>
      <a href="https://github.com/ravens-arma/ravens/blob/main/docs/ADMIN.md">Admin guide</a>
      <a href="https://github.com/ravens-arma/ravens">GitHub</a>
    </nav>
  </div>
</header>
<main class="wrap guide">
`

const foot = `</main>
<footer class="wrap">
  <p>MIT license. Font: <a href="OFL-JetBrainsMono.txt">JetBrains Mono</a> (SIL Open Font License 1.1). Arma Reforger is the property of Bohemia Interactive a.s.; Ravens is not affiliated with or endorsed
    by Bohemia Interactive.</p>
</footer>
</body>
</html>
`

var (
	reCode = regexp.MustCompile("`([^`]+)`")
	reBold = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reEm   = regexp.MustCompile(`(^|[\s(])\*([^*\s][^*]*[^*\s]|[^*\s])\*`)
	reImg  = regexp.MustCompile(`^!\[([^\]]*)\]\(([^)\s]+)\)$`)
	reLink = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
	reURL  = regexp.MustCompile(`(^|[\s(])(https://[^\s)<]+[^\s)<.,;:])`)
	reOL   = regexp.MustCompile(`^\d+\. `)
)

// inline converts one line of text: escape first, then code spans (their content stays as it is), bold and links.
func inline(s string) string {
	var codes []string
	s = reCode.ReplaceAllStringFunc(s, func(m string) string {
		codes = append(codes, "<code>"+html.EscapeString(m[1:len(m)-1])+"</code>")
		return fmt.Sprintf("\x00%d\x00", len(codes)-1)
	})
	s = html.EscapeString(s)
	s = reBold.ReplaceAllString(s, "<strong>$1</strong>")
	s = reEm.ReplaceAllString(s, "$1<em>$2</em>")
	s = reLink.ReplaceAllStringFunc(s, func(m string) string {
		p := reLink.FindStringSubmatch(m)
		return `<a href="` + href(html.UnescapeString(p[2])) + `">` + p[1] + `</a>`
	})
	s = reURL.ReplaceAllString(s, `$1<a href="$2">$2</a>`)
	for i, c := range codes {
		s = strings.Replace(s, fmt.Sprintf("\x00%d\x00", i), c, 1)
	}
	return s
}

// href maps a link of the guide: other guides to their page or GitHub, anchors and web addresses as they are.
func href(u string) string {
	if strings.HasPrefix(u, "#") || strings.HasPrefix(u, "https://") {
		return html.EscapeString(u)
	}
	file, frag, _ := strings.Cut(u, "#")
	if to, ok := links[file]; ok {
		if frag != "" {
			to += "#" + frag
		}
		return html.EscapeString(to)
	}
	return html.EscapeString("https://github.com/ravens-arma/ravens/blob/main/docs/" + u)
}

// anchor makes a heading's id the way GitHub does: lower case, spaces to dashes, other punctuation dropped.
func anchor(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

// Convert turns the guide's Markdown into HTML.
func Convert(md string) string {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out strings.Builder
	var para []string
	list := "" // "ul" or "ol" while a list is open
	var item []string
	flushItem := func() {
		if len(item) > 0 {
			out.WriteString("<li>" + inline(strings.Join(item, " ")) + "</li>\n")
			item = nil
		}
	}
	closeList := func() {
		flushItem()
		if list != "" {
			out.WriteString("</" + list + ">\n")
			list = ""
		}
	}
	flushPara := func() {
		if len(para) > 0 {
			out.WriteString("<p>" + inline(strings.Join(para, " ")) + "</p>\n")
			para = nil
		}
	}
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "```"):
			flushPara()
			closeList()
			out.WriteString("<pre><code>")
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				out.WriteString(html.EscapeString(lines[i]) + "\n")
			}
			out.WriteString("</code></pre>\n")
		case strings.HasPrefix(t, "<picture"):
			// light and dark picture (GitHub's way); the guides are ours, so the block goes through as it is
			flushPara()
			closeList()
			out.WriteString("<p class=\"guide-img\">")
			for ; i < len(lines); i++ {
				out.WriteString(strings.TrimSpace(lines[i]))
				if strings.HasPrefix(strings.TrimSpace(lines[i]), "</picture>") {
					break
				}
			}
			out.WriteString("</p>\n")
		case reImg.MatchString(t):
			// an image on a line of its own; the file sits next to the page (build-web.sh copies it)
			flushPara()
			closeList()
			m := reImg.FindStringSubmatch(t)
			fmt.Fprintf(&out, "<p class=\"guide-img\"><img src=\"%s\" alt=\"%s\"></p>\n", html.EscapeString(m[2]), html.EscapeString(m[1]))
		case t == "":
			flushPara()
			closeList()
		case strings.HasPrefix(t, "#"):
			flushPara()
			closeList()
			n := len(t) - len(strings.TrimLeft(t, "#"))
			text := strings.TrimSpace(t[n:])
			fmt.Fprintf(&out, "<h%d id=\"%s\">%s</h%d>\n", n, anchor(text), inline(text), n)
		case strings.HasPrefix(t, "|"):
			flushPara()
			closeList()
			out.WriteString("<div class=\"guide-table\"><table>\n")
			row := 0
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				cells := strings.Split(strings.Trim(strings.TrimSpace(lines[i]), "|"), "|")
				if row == 1 { // the --- line
					row++
					continue
				}
				tag := "td"
				if row == 0 {
					tag = "th"
				}
				out.WriteString("<tr>")
				for _, c := range cells {
					out.WriteString("<" + tag + ">" + inline(strings.TrimSpace(c)) + "</" + tag + ">")
				}
				out.WriteString("</tr>\n")
				row++
			}
			i--
			out.WriteString("</table></div>\n")
		case strings.HasPrefix(t, "- ") || reOL.MatchString(t):
			flushPara()
			kind, text := "ul", strings.TrimPrefix(t, "- ")
			if !strings.HasPrefix(t, "- ") {
				kind, text = "ol", reOL.ReplaceAllString(t, "")
			}
			if list != kind {
				closeList()
				out.WriteString("<" + kind + ">\n")
				list = kind
			}
			flushItem()
			item = []string{text}
		case list != "" && strings.HasPrefix(l, "  "):
			item = append(item, t) // continuation of a list item
		default:
			closeList()
			para = append(para, t)
		}
	}
	flushPara()
	closeList()
	return out.String()
}
