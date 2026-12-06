// Package pak reads the file list of an Enfusion package (data.pak) without reading its data.
//
// Layout (from enfusion_tools, MIT, crates/enfusion_pak/src/parser.rs, checked against Workshop packages on
// 6 December 2026): chunks of a 4-byte tag and a big-endian u32 length. "FORM" holds the file length and the type
// "PAC1" and is followed by the other chunks: "HEAD" (0x1c bytes), "DATA" (the file contents, skipped here) and
// "FILE", the directory tree in depth-first order. Each tree entry is a kind byte (0 folder, 1 file), a name length
// byte and the name; a folder is followed by its number of children (u32 little-endian), a file by 24 bytes of
// metadata (offset, sizes, compression, timestamp). The first entry is the root folder with an empty name.
package pak

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

// maxFileChunk caps the FILE chunk Files reads (a package with 100,000 files has a tree of a few MB).
const maxFileChunk = 64 << 20

// Files returns the paths of all files in the package, with "/" as separator and no leading slash, in the order of
// the tree. r must read the whole package; only the chunk headers and the FILE chunk are read.
func Files(r io.ReaderAt) ([]string, error) {
	var head [12]byte
	if _, err := r.ReadAt(head[:], 0); err != nil {
		return nil, fmt.Errorf("pak: %w", err)
	}
	if string(head[0:4]) != "FORM" || string(head[8:12]) != "PAC1" {
		return nil, errors.New("pak: not an Enfusion package (no FORM/PAC1 header)")
	}
	end := int64(binary.BigEndian.Uint32(head[4:8])) + 8
	off := int64(12)
	for off+8 <= end {
		var ch [8]byte
		if _, err := r.ReadAt(ch[:], off); err != nil {
			return nil, fmt.Errorf("pak: chunk at %d: %w", off, err)
		}
		n := int64(binary.BigEndian.Uint32(ch[4:8]))
		if string(ch[0:4]) == "FILE" {
			if n > maxFileChunk {
				return nil, fmt.Errorf("pak: file table of %d bytes", n)
			}
			buf := make([]byte, n)
			if _, err := r.ReadAt(buf, off+8); err != nil {
				return nil, fmt.Errorf("pak: file table: %w", err)
			}
			return tree(buf)
		}
		off += 8 + n
	}
	return nil, errors.New("pak: no file table")
}

// tree walks the FILE chunk.
func tree(b []byte) ([]string, error) {
	type dir struct {
		path string
		left uint32
	}
	var files []string
	var stack []dir
	pos := 0
	root := true
	for pos < len(b) {
		if pos+2 > len(b) {
			return nil, errors.New("pak: truncated entry")
		}
		kind, nameLen := b[pos], int(b[pos+1])
		pos += 2
		if pos+nameLen > len(b) {
			return nil, errors.New("pak: truncated name")
		}
		name := string(b[pos : pos+nameLen])
		pos += nameLen
		parent := ""
		if len(stack) > 0 {
			top := &stack[len(stack)-1]
			if top.left == 0 {
				return nil, errors.New("pak: more entries than the folder announced")
			}
			top.left--
			parent = top.path
		} else if !root {
			return nil, errors.New("pak: entry outside the root folder")
		}
		path := name
		if parent != "" {
			path = parent + "/" + name
		}
		switch kind {
		case 0:
			if pos+4 > len(b) {
				return nil, errors.New("pak: truncated folder")
			}
			n := binary.LittleEndian.Uint32(b[pos:])
			pos += 4
			if root {
				path = ""
				root = false
			}
			stack = append(stack, dir{path, n})
		case 1:
			if pos+24 > len(b) {
				return nil, errors.New("pak: truncated file entry")
			}
			pos += 24
			files = append(files, path)
		default:
			return nil, fmt.Errorf("pak: unknown entry kind %d", kind)
		}
		for len(stack) > 0 && stack[len(stack)-1].left == 0 {
			stack = stack[:len(stack)-1]
		}
	}
	return files, nil
}

// Scripts returns the script files (".c" below "scripts/", case ignored) of a file list.
func Scripts(files []string) []string {
	var out []string
	for _, f := range files {
		l := strings.ToLower(f)
		if strings.HasPrefix(l, "scripts/") && strings.HasSuffix(l, ".c") {
			out = append(out, f)
		}
	}
	return out
}
