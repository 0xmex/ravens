// Package addons reads the addons from the gproj lines of console.log (ENGINE channel). The engine prints them under
// "Available addons:" (everything in -addonsDir) and again under "Loaded addons:" (the modset); the caller tells the
// blocks apart:
//
//	gproj: '/path/addons/MFDFramework_64EE818E08AFCF94/addon.gproj' guid: '64EE818E08AFCF94' (packed)
//	gproj: '/path/to/QM_Core/addon.gproj' guid: '6B036E23C9D5EFD9'
//
// Workshop downloads live in folders named <Name>_<GUID>; local projects use their own folder name. The game's own
// addons (core, data and the DLCs such as Rally) lie in the server's addons folder and are logged relative to it:
//
//	gproj: './addons/rally/RallyDLC.gproj' guid: '6566A2D70498DA6B' (packed)
package addons

import (
	"path"
	"regexp"
	"sort"
	"strings"
)

// Addon is one loaded addon.
type Addon struct {
	Name   string // folder name without the _<GUID> suffix
	GUID   string
	Packed bool // loaded from a packed Workshop download
	Order  int  // position in the Set, in the order added (the log's load order); set by Add
	// Official: one of the game's own addons (core, data, a DLC), from the server's ./addons folder. The game loads
	// them in every start, also without mods (Rally, 1.9.0.42), so they are part of what the game itself takes.
	Official bool
}

var gprojRe = regexp.MustCompile(`^gproj: '(.*)' guid: '([0-9A-Fa-f]+)'( \(packed\))?`)

// Parse reads the text of an ENGINE entry. It returns false if the text is not a gproj line.
func Parse(text string) (Addon, bool) {
	m := gprojRe.FindStringSubmatch(text)
	if m == nil {
		return Addon{}, false
	}
	p := strings.ReplaceAll(m[1], `\`, "/")
	dir := path.Base(path.Dir(p))
	if dir == "." || dir == "/" {
		dir = strings.TrimSuffix(path.Base(p), ".gproj")
	}
	guid := strings.ToUpper(m[2])
	name := dir
	if i := strings.LastIndexByte(dir, '_'); i > 0 && strings.EqualFold(dir[i+1:], guid) {
		name = dir[:i]
	}
	return Addon{Name: name, GUID: guid, Packed: m[3] != "", Official: strings.HasPrefix(p, "./addons/")}, true
}

// Set is a modset keyed by GUID.
type Set map[string]Addon

// Add inserts an addon; the first entry for a GUID wins.
func (s Set) Add(a Addon) {
	if _, ok := s[a.GUID]; !ok {
		a.Order = len(s)
		s[a.GUID] = a
	}
}

// Diff returns the addons in b that are not in a (added) and those in a that are not in b (removed), sorted by name.
func Diff(a, b Set) (added, removed []Addon) {
	for g, x := range b {
		if _, ok := a[g]; !ok {
			added = append(added, x)
		}
	}
	for g, x := range a {
		if _, ok := b[g]; !ok {
			removed = append(removed, x)
		}
	}
	byName := func(l []Addon) {
		sort.Slice(l, func(i, j int) bool { return strings.ToLower(l[i].Name) < strings.ToLower(l[j].Name) })
	}
	byName(added)
	byName(removed)
	return added, removed
}

// Mods returns the addons that are no official game addons.
func (s Set) Mods() int {
	n := 0
	for _, a := range s {
		if !a.Official {
			n++
		}
	}
	return n
}

// OfficialNames lists the official addons by name, in load order.
func (s Set) OfficialNames() []string {
	var l []Addon
	for _, a := range s {
		if a.Official {
			l = append(l, a)
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Order < l[j].Order })
	var out []string
	for _, a := range l {
		out = append(out, a.Name)
	}
	return out
}
