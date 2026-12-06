package pak

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"
)

// build makes a package: FORM/PAC1, HEAD, DATA and the FILE chunk from entries.
func build(entries []byte, data int) []byte {
	chunk := func(tag string, body []byte) []byte {
		var h [8]byte
		copy(h[:], tag)
		binary.BigEndian.PutUint32(h[4:], uint32(len(body)))
		return append(h[:], body...)
	}
	var body []byte
	body = append(body, "PAC1"...)
	body = append(body, chunk("HEAD", make([]byte, 0x1c))...)
	body = append(body, chunk("DATA", bytes.Repeat([]byte{0xAB}, data))...)
	body = append(body, chunk("FILE", entries)...)
	var form [8]byte
	copy(form[:], "FORM")
	binary.BigEndian.PutUint32(form[4:], uint32(len(body)))
	return append(form[:], body...)
}

func folder(name string, children uint32) []byte {
	b := []byte{0, byte(len(name))}
	b = append(b, name...)
	return binary.LittleEndian.AppendUint32(b, children)
}

func file(name string) []byte {
	b := []byte{1, byte(len(name))}
	b = append(b, name...)
	return append(b, make([]byte, 24)...)
}

func TestFiles(t *testing.T) {
	var e []byte
	e = append(e, folder("", 3)...)
	e = append(e, folder("scripts", 1)...)
	e = append(e, folder("Game", 2)...)
	e = append(e, file("A.c")...)
	e = append(e, folder("Sub", 1)...)
	e = append(e, file("B.c")...)
	e = append(e, file("addon.gproj")...)
	e = append(e, folder("Prefabs", 1)...)
	e = append(e, file("X.et")...)
	got, err := Files(bytes.NewReader(build(e, 5000)))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"scripts/Game/A.c", "scripts/Game/Sub/B.c", "addon.gproj", "Prefabs/X.et"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if s := Scripts(got); !reflect.DeepEqual(s, []string{"scripts/Game/A.c", "scripts/Game/Sub/B.c"}) {
		t.Errorf("scripts %q", s)
	}
}

func TestBroken(t *testing.T) {
	good := append(folder("", 1), file("a.c")...)
	cases := map[string][]byte{
		"no header":   []byte("not a pak at all"),
		"truncated":   build(good[:len(good)-5], 10),
		"bad kind":    build(append(folder("", 1), 7, 1, 'x'), 10),
		"extra entry": build(append(folder("", 0), file("a.c")...), 10),
	}
	for name, b := range cases {
		if _, err := Files(bytes.NewReader(b)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
