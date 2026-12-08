// Package workshop reads public pages of the Arma Reforger Workshop (reforger.armaplatform.com): a mod's current
// version, size and dependencies, and the mods a search finds. The pages are Next.js pages that carry their data
// as JSON in a <script id="__NEXT_DATA__"> element; the field names were checked on 7 December 2026 (asset.id,
// currentVersionNumber, currentVersionSize, author.username, dependencies[].asset.id/version/dependencies, search
// results in assets.rows with assets.count). Nothing is sent but the page requests; one request per second.
package workshop

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Base is the Workshop's address.
const Base = "https://reforger.armaplatform.com/workshop"

// Mod is a Workshop mod as its page shows it now.
type Mod struct {
	GUID    string
	Name    string
	Author  string
	Version string
	Size    int64 // bytes of the current version
	Deps    []Dep // every mod it needs, transitively, with the versions the Workshop resolves now
	// Games: the game version each of the mod's last versions was published for (mod version -> game version).
	// The page lists only the last 10 versions (7 December 2026).
	Games map[string]string
}

// Dep is a needed mod.
type Dep struct {
	GUID, Name, Version string
	Size                int64
}

// Client fetches pages, at most one per Delay.
type Client struct {
	HTTP  *http.Client
	Delay time.Duration
	last  time.Time
	get   func(u string) ([]byte, error) // tests
}

// New returns a client with a 30 s timeout and one request per second.
func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 30 * time.Second}, Delay: time.Second}
}

var nextData = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__" type="application/json">(.*?)</script>`)

func (c *Client) page(u string) ([]byte, error) {
	if c.get != nil {
		return c.get(u)
	}
	if wait := c.Delay - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "muninn (github.com/ravens-arma/ravens)")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%s: %w", u, ErrNotFound) // a removed mod's page (7 December 2026: CIE Marder 1A3)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", u, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	m := nextData.FindSubmatch(b)
	if m == nil {
		return nil, fmt.Errorf("%s: no page data (the Workshop page changed?)", u)
	}
	return m[1], nil
}

type jsonDep struct {
	Version       string    `json:"version"`
	TotalFileSize int64     `json:"totalFileSize"`
	Asset         jsonRef   `json:"asset"`
	Dependencies  []jsonDep `json:"dependencies"`
}

type jsonRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type jsonAsset struct {
	ID                   string    `json:"id"`
	Name                 string    `json:"name"`
	Type                 string    `json:"type"`
	CurrentVersionNumber string    `json:"currentVersionNumber"`
	CurrentVersionSize   int64     `json:"currentVersionSize"`
	Author               jsonUser  `json:"author"`
	Dependencies         []jsonDep `json:"dependencies"`
	Private              bool      `json:"private"`
	Blocked              bool      `json:"blocked"`
	Versions             []struct {
		Version     string `json:"version"`
		GameVersion string `json:"gameVersion"`
	} `json:"versions"`
}

type jsonUser struct {
	Username string `json:"username"`
}

var guidRe = regexp.MustCompile(`^[0-9A-F]{16}$`)

// ErrNotFound: the Workshop has no page for the mod (removed, hidden or private).
var ErrNotFound = errors.New("not on the Workshop (removed or private?)")

// Mod reads a mod's page.
func (c *Client) Mod(guid string) (Mod, error) {
	if !guidRe.MatchString(guid) {
		return Mod{}, fmt.Errorf("%q is no mod GUID", guid)
	}
	b, err := c.page(Base + "/" + guid)
	if err != nil {
		return Mod{}, err
	}
	var d struct {
		Props struct {
			PageProps struct {
				Asset *jsonAsset `json:"asset"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return Mod{}, fmt.Errorf("%s: %w", guid, err)
	}
	a := d.Props.PageProps.Asset
	if a == nil || a.ID != guid {
		return Mod{}, fmt.Errorf("%s: %w", guid, ErrNotFound)
	}
	if a.CurrentVersionNumber == "" {
		return Mod{}, fmt.Errorf("%s: no current version", guid)
	}
	m := Mod{GUID: a.ID, Name: a.Name, Author: a.Author.Username, Version: a.CurrentVersionNumber, Size: a.CurrentVersionSize}
	for _, v := range a.Versions {
		if v.Version != "" && v.GameVersion != "" {
			if m.Games == nil {
				m.Games = map[string]string{}
			}
			m.Games[v.Version] = v.GameVersion
		}
	}
	seen := map[string]bool{guid: true}
	var walk func([]jsonDep)
	walk = func(ds []jsonDep) {
		for _, x := range ds {
			if x.Asset.ID == "" || seen[x.Asset.ID] {
				continue
			}
			seen[x.Asset.ID] = true
			m.Deps = append(m.Deps, Dep{GUID: x.Asset.ID, Name: x.Asset.Name, Version: x.Version, Size: x.TotalFileSize})
			walk(x.Dependencies)
		}
	}
	walk(a.Dependencies)
	return m, nil
}

// Hit is a search result.
type Hit struct {
	GUID, Name, Author, Version string
	Size                        int64
}

// maxPages bounds a search: a common word matches thousands of mods.
const maxPages = 40

// Search returns the mods a search for term finds, at most maxPages pages. The Workshop's search matches names,
// authors and GUIDs; the caller filters.
func (c *Client) Search(term string) ([]Hit, error) {
	var out []Hit
	seen := 0 // rows on the pages so far, filtered ones too
	for p := 1; p <= maxPages; p++ {
		b, err := c.page(fmt.Sprintf("%s?search=%s&page=%d", Base, url.QueryEscape(term), p))
		if err != nil {
			return out, err
		}
		var d struct {
			Props struct {
				PageProps struct {
					Assets struct {
						Count int         `json:"count"`
						Rows  []jsonAsset `json:"rows"`
					} `json:"assets"`
				} `json:"pageProps"`
			} `json:"props"`
		}
		if err := json.Unmarshal(b, &d); err != nil {
			return out, fmt.Errorf("search %q: %w", term, err)
		}
		rows := d.Props.PageProps.Assets.Rows
		for _, r := range rows {
			if r.Private || r.Blocked || r.Type != "addon" {
				continue
			}
			out = append(out, Hit{GUID: r.ID, Name: r.Name, Author: r.Author.Username, Version: r.CurrentVersionNumber,
				Size: r.CurrentVersionSize})
		}
		seen += len(rows)
		if len(rows) == 0 || seen >= d.Props.PageProps.Assets.Count {
			return out, nil
		}
	}
	return out, errors.New("search " + term + ": more results than " + fmt.Sprint(maxPages) + " pages, refine it")
}

// ByAuthor is every mod of an author (exact user name, case ignored).
func (c *Client) ByAuthor(author string) ([]Hit, error) {
	hits, err := c.Search(author)
	var out []Hit
	for _, h := range hits {
		if strings.EqualFold(h.Author, author) {
			out = append(out, h)
		}
	}
	return out, err
}

// ByName is every mod whose name contains term (case ignored).
func (c *Client) ByName(term string) ([]Hit, error) {
	hits, err := c.Search(term)
	var out []Hit
	for _, h := range hits {
		if strings.Contains(strings.ToLower(h.Name), strings.ToLower(term)) {
			out = append(out, h)
		}
	}
	return out, err
}
