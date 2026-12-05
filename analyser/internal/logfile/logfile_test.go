package logfile

import (
	"io"
	"strings"
	"testing"
)

func readAll(t *testing.T, text string) (*Reader, []Entry) {
	t.Helper()
	r := NewReader(strings.NewReader(text))
	var out []Entry
	for {
		e, err := r.Next()
		if err == io.EOF {
			return r, out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
}

const header = "\ufeff---------------------------------------------\r\n" +
	"Log /srv/My Games/profile/logs/logs_2026-12-05_23-59-58/console.log started at 2026-12-05 23:59:58 (2026-12-05 22:59:58 UTC)\r\n" +
	"\r\n"

func TestDefaultFormatWithRollover(t *testing.T) {
	r, es := readAll(t, header+
		"23:59:59.900 ENGINE       : CLI Params: -server x\r\n"+
		"23:59:59.950   SCRIPT    (W): @\"Scripts/Game/A.c,12\": 'X' is obsolete\r\n"+
		"23:59:59.940  ENGINE       : out of order by 10 ms\r\n"+
		"00:00:00.010 DEFAULT   (E): after midnight\r\n")
	h := r.Header()
	if !h.Found || h.Path != "/srv/My Games/profile/logs/logs_2026-12-05_23-59-58/console.log" {
		t.Fatalf("header: %+v", h)
	}
	if h.Offset().Hours() != 1 {
		t.Fatalf("offset %v", h.Offset())
	}
	if r.Format() != FormatTime || len(es) != 4 {
		t.Fatalf("format %v, %d entries", r.Format(), len(es))
	}
	if got := es[0].Time.Format("2006-01-02 15:04:05.000"); got != "2026-12-05 23:59:59.900" {
		t.Errorf("local time %s", got)
	}
	// 23:59:59.900 local at UTC+1 is 22:59:59.900 UTC
	if got := es[0].Time.UTC().Format("15:04:05.000"); got != "22:59:59.900" {
		t.Errorf("utc time %s", got)
	}
	if es[1].Depth != 2 || es[1].Channel != "SCRIPT" || es[1].Level != 'W' ||
		es[1].Text != `@"Scripts/Game/A.c,12": 'X' is obsolete` {
		t.Errorf("entry 1: %+v", es[1])
	}
	if got := es[2].Time.Format("2006-01-02"); got != "2026-12-05" {
		t.Errorf("small step back must not change the day, got %s", got)
	}
	if got := es[3].Time.Format("2006-01-02 15:04:05.000"); got != "2026-12-06 00:00:00.010" {
		t.Errorf("rollover: %s", got)
	}
	if es[3].Level != 'E' || es[3].Channel != "DEFAULT" {
		t.Errorf("entry 3: %+v", es[3])
	}
	if d := es[3].Time.UnixMilli() - es[0].Time.UnixMilli(); d != 110 {
		t.Errorf("unix ms difference %d", d)
	}
}

func TestDateTimeFormat(t *testing.T) {
	r, es := readAll(t, header+
		"2026-12-06 00:00:01.250 ENGINE       : FileSystem: x\n"+
		"2026-12-06 00:00:01.251  RESOURCES (E): y\n")
	if r.Format() != FormatDateTime || len(es) != 2 {
		t.Fatalf("format %v, %d entries", r.Format(), len(es))
	}
	if got := es[0].Time.UTC().Format("2006-01-02 15:04:05.000"); got != "2026-12-05 23:00:01.250" {
		t.Errorf("utc %s", got)
	}
	if es[1].Depth != 1 || es[1].Channel != "RESOURCES" || es[1].Level != 'E' || es[1].Text != "y" {
		t.Errorf("entry 1: %+v", es[1])
	}
}

func TestNoneFormatAndRawLines(t *testing.T) {
	r, es := readAll(t, header+
		"ENGINE       : CLI Params: -logTime none\n"+
		" ENGINE       : dir: './addons'\n"+
		"some continuation without channel\n")
	if r.Format() != FormatNone || len(es) != 3 {
		t.Fatalf("format %v, %d entries", r.Format(), len(es))
	}
	if es[0].HasTime || es[1].Depth != 1 || es[1].Text != "dir: './addons'" {
		t.Errorf("entries: %+v", es[:2])
	}
	if es[2].Channel != "" || es[2].Text != "some continuation without channel" {
		t.Errorf("raw line: %+v", es[2])
	}
}

func TestNoHeader(t *testing.T) {
	r, es := readAll(t, "12:00:00.000 ENGINE       : x\n")
	if r.Header().Found || len(es) != 1 || !es[0].HasTime {
		t.Fatalf("header %+v entries %+v", r.Header(), es)
	}
	if got := es[0].Time.Format("15:04:05.000"); got != "12:00:00.000" {
		t.Errorf("clock %s", got)
	}
}
