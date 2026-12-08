package community

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/ravens-arma/ravens/muninn/internal/initcost"
	"github.com/ravens-arma/ravens/muninn/internal/workshop"
)

// Watchlist is ravens-data's watchlist.json: the mods the measuring workflow keeps measured.
type Watchlist struct {
	Authors []string `json:"authors"` // every mod of these Workshop users
	Names   []string `json:"names"`   // every mod whose name contains one of these
	Mods    []string `json:"mods"`    // these mods
	Lists   []string `json:"lists"`   // the mods these mod lists need (not the lists themselves)
	Exclude []string `json:"exclude"` // never these
}

// Group is one measuring job: mods that fit one runner's disk together with what they need.
type Group struct {
	ID    string   `json:"id"`
	Mods  string   `json:"mods"` // GUIDs, comma separated, for muninn initcost -mods
	Names []string `json:"names"`
	Bytes int64    `json:"bytes"` // download size with everything they need
	// Issues: the measurement requests the group's mods came from (request groups only), named in the review issue.
	Issues []int `json:"issues,omitempty"`
}

// Plan is what data watch found.
type Plan struct {
	Watched int     `json:"watched"`
	Due     int     `json:"due"`
	Groups  []Group `json:"groups"`
	// LeftOut: due mods not planned because a mod they need is not on the Workshop any more (its own page is gone,
	// while the pages of the mods that need it still list it): the server cannot download it, so the measurement
	// would fail. They come back by themselves once their author drops or replaces that mod.
	LeftOut []string `json:"left_out,omitempty"`
	Errors  []string `json:"errors,omitempty"`
}

// Group limits: a GitHub runner has about 14 GB free, about 40 GB after the workflow removes preinstalled tools
// (the server takes some of it; TODO: check with df in the first run), and a group should
// finish well within a job's 6 hours (a mod with needs takes two starts of about 2 minutes).
const (
	GroupBytes = 24 << 30
	GroupMods  = 40
)

// Watch resolves the watchlist on the Workshop and returns the mods whose current version (with the current
// versions of what they need) the data does not hold yet for game, grouped for measuring. With all, every
// watched mod is due (a new game version).
func Watch(c *workshop.Client, wl Watchlist, idx []IndexEntry, game string, all bool, log io.Writer) Plan {
	var p Plan
	exclude := map[string]bool{}
	for _, g := range wl.Exclude {
		exclude[strings.ToUpper(g)] = true
	}
	want := map[string]bool{}
	var order []string
	add := func(g string) {
		g = strings.ToUpper(strings.TrimSpace(g))
		if g != "" && !want[g] && !exclude[g] {
			want[g] = true
			order = append(order, g)
		}
	}
	for _, a := range wl.Authors {
		hits, err := c.ByAuthor(a)
		if err != nil {
			p.Errors = append(p.Errors, err.Error())
		}
		fmt.Fprintf(log, "author %s: %d mods\n", a, len(hits))
		for _, h := range hits {
			add(h.GUID)
		}
	}
	for _, n := range wl.Names {
		hits, err := c.ByName(n)
		if err != nil {
			p.Errors = append(p.Errors, err.Error())
		}
		fmt.Fprintf(log, "name %q: %d mods\n", n, len(hits))
		for _, h := range hits {
			add(h.GUID)
		}
	}
	for _, g := range wl.Mods {
		add(g)
	}
	for _, l := range wl.Lists {
		m, err := c.Mod(strings.ToUpper(l))
		if err != nil {
			p.Errors = append(p.Errors, err.Error())
			continue
		}
		fmt.Fprintf(log, "list %s: %d mods\n", m.Name, len(m.Deps))
		for _, d := range m.Deps {
			add(d.GUID)
		}
	}
	p.Watched = len(order)

	known := Known(idx, false)
	type due struct {
		m     workshop.Mod
		bytes int64
	}
	var dues []due
	gone := map[string]bool{} // needed mods checked: true when their page is gone
	isGone := func(g string) (bool, error) {
		if v, ok := gone[g]; ok {
			return v, nil
		}
		_, err := c.Mod(g)
		if errors.Is(err, workshop.ErrNotFound) {
			gone[g] = true
			return true, nil
		}
		if err != nil {
			return false, err // not cached: a failed lookup is no verdict
		}
		gone[g] = false
		return false, nil
	}
	for _, g := range order {
		m, err := c.Mod(g)
		if err != nil {
			p.Errors = append(p.Errors, err.Error())
			continue
		}
		var needs []initcost.Dep
		bytes := m.Size
		for _, d := range m.Deps {
			needs = append(needs, initcost.Dep{GUID: d.GUID, Name: d.Name, Version: d.Version})
			bytes += d.Size
		}
		if !all && game != "" && known(game, m.GUID, m.Version, needs) != "" {
			continue
		}
		if why, err := neededGone(m, isGone); err != nil {
			p.Errors = append(p.Errors, err.Error())
		} else if why != "" {
			p.LeftOut = append(p.LeftOut, fmt.Sprintf("%s (%s): %s", m.Name, m.GUID, why))
			fmt.Fprintf(log, "left out: %s (%s): %s\n", m.Name, m.GUID, why)
			continue
		}
		dues = append(dues, due{m, bytes})
	}
	p.Due = len(dues)
	// by author and name, so that mods that share what they need land in one group (downloaded once)
	sort.SliceStable(dues, func(i, j int) bool {
		a, b := dues[i].m, dues[j].m
		if !strings.EqualFold(a.Author, b.Author) {
			return strings.ToLower(a.Author) < strings.ToLower(b.Author)
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	var cur *Group
	var have map[string]bool
	var mods []string
	flush := func() {
		if cur != nil && len(mods) > 0 {
			cur.Mods = strings.Join(mods, ",")
			p.Groups = append(p.Groups, *cur)
		}
		cur, have, mods = nil, map[string]bool{}, nil
	}
	flush()
	for _, d := range dues {
		extra := int64(0) // what this mod adds to the group's download
		if !have[d.m.GUID] {
			extra += d.m.Size
		}
		for _, x := range d.m.Deps {
			if !have[x.GUID] {
				extra += x.Size
			}
		}
		if d.bytes > GroupBytes {
			p.Errors = append(p.Errors, fmt.Sprintf("%s (%s): %.1f GB with what it needs, more than a runner holds", d.m.Name, d.m.GUID, float64(d.bytes)/(1<<30)))
			continue
		}
		if cur != nil && (cur.Bytes+extra > GroupBytes || len(mods) >= GroupMods) {
			flush()
		}
		if cur == nil {
			cur = &Group{ID: fmt.Sprint(len(p.Groups) + 1)}
		}
		cur.Bytes += extra
		have[d.m.GUID] = true
		for _, x := range d.m.Deps {
			have[x.GUID] = true
		}
		mods = append(mods, d.m.GUID)
		cur.Names = append(cur.Names, d.m.Name+" "+d.m.Version)
	}
	flush()
	return p
}

// neededGone tells which mods m needs are not on the Workshop any more, "" when none.
func neededGone(m workshop.Mod, isGone func(string) (bool, error)) (string, error) {
	var miss []string
	for _, d := range m.Deps {
		g, err := isGone(d.GUID)
		if err != nil {
			return "", err
		}
		if g {
			miss = append(miss, d.Name+" ("+d.GUID+")")
		}
	}
	if len(miss) == 0 {
		return "", nil
	}
	return "needs " + strings.Join(miss, ", ") + ", not on the Workshop any more", nil
}

// ReadWatchlist reads watchlist.json.
func ReadWatchlist(path string) (Watchlist, error) {
	var wl Watchlist
	b, err := os.ReadFile(path)
	if err != nil {
		return wl, err
	}
	if err := json.Unmarshal(b, &wl); err != nil {
		return wl, fmt.Errorf("%s: %w", path, err)
	}
	return wl, nil
}

// NewestGame is the newest game version the data holds a vanilla measurement for, "" when none.
func NewestGame(idx []IndexEntry) string {
	best := ""
	for _, e := range idx {
		if e.GUID == "vanilla" && e.Status != Withdrawn && (best == "" || versionLess(best, e.Game)) {
			best = e.Game
		}
	}
	return best
}

func versionLess(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		var p, q int
		fmt.Sscan(x[i], &p)
		fmt.Sscan(y[i], &q)
		if p != q {
			return p < q
		}
	}
	return len(x) < len(y)
}
