package community

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ravens-arma/ravens/muninn/internal/workshop"
)

// Unknown is BuiltFor when the Workshop no longer lists the mod version (its page shows the last 10) or the mod.
const Unknown = "unknown"

// BuiltFor fills in every mod entry without one the game version its mod version was published for, as the
// Workshop lists it (muninn data built-for, run by the filing workflow after data add). It reads each mod's page
// at most once, only for mods with such an entry. A mod version built for an older game than the one it was
// measured on was not updated for it: the page marks such entries. A page that does not answer leaves the
// entry for the next call; it returns how many entries it filled.
func BuiltFor(dir string, mod func(guid string) (workshop.Mod, error), log io.Writer) (int, error) {
	paths, _ := filepath.Glob(filepath.Join(dir, "mods", "*.json"))
	filled := 0
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return filled, err
		}
		var f File
		if err := json.Unmarshal(b, &f); err != nil {
			return filled, fmt.Errorf("%s: %w", p, err)
		}
		var games map[string]string
		read, changed := false, false
		for i := range f.Entries {
			e := &f.Entries[i]
			if e.BuiltFor != "" || e.Version == "" {
				continue
			}
			if !read {
				read = true
				m, err := mod(f.GUID)
				switch {
				case err == nil:
					games = m.Games
					if games == nil {
						games = map[string]string{}
					}
				case errors.Is(err, workshop.ErrNotFound):
					games = map[string]string{}
				default:
					fmt.Fprintf(log, "%s (%s): %v; left for the next time\n", f.Name, f.GUID, err)
				}
			}
			if games == nil {
				continue
			}
			e.BuiltFor = games[e.Version]
			if e.BuiltFor == "" {
				e.BuiltFor = Unknown
			}
			changed = true
			filled++
		}
		if !changed {
			continue
		}
		out, err := json.MarshalIndent(f, "", " ")
		if err != nil {
			return filled, err
		}
		if err := os.WriteFile(p, append(out, '\n'), 0o644); err != nil {
			return filled, err
		}
	}
	return filled, Index(dir)
}
