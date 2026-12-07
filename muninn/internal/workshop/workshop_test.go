package workshop

import (
	"strings"
	"testing"
)

func TestModAndSearch(t *testing.T) {
	pages := map[string]string{
		Base + "/AAAA00000000000A": `{"props":{"pageProps":{"asset":{"id":"AAAA00000000000A","name":"Medical","type":"addon",
			"currentVersionNumber":"2.0","currentVersionSize":100,"author":{"username":"acemod"},
			"versions":[{"version":"2.0","gameVersion":"1.9.0.42"},{"version":"1.9","gameVersion":"1.8.0.13"}],
			"dependencies":[{"version":"1.0","totalFileSize":50,"asset":{"id":"CCCC00000000000C","name":"Core"},
			"dependencies":[{"version":"3","totalFileSize":5,"asset":{"id":"DDDD00000000000D","name":"Lib"},"dependencies":[]}]},
			{"version":"3","totalFileSize":5,"asset":{"id":"DDDD00000000000D","name":"Lib"},"dependencies":[]}]}}}}`,
		Base + "?search=acemod&page=1": `{"props":{"pageProps":{"assets":{"count":3,"rows":[
			{"id":"AAAA00000000000A","name":"Medical","type":"addon","author":{"username":"acemod"}},
			{"id":"BBBB00000000000B","name":"Not ACE","type":"addon","author":{"username":"other"}}]}}}}`,
		Base + "?search=acemod&page=2": `{"props":{"pageProps":{"assets":{"count":3,"rows":[
			{"id":"CCCC00000000000C","name":"Core","type":"addon","author":{"username":"AceMod"}}]}}}}`,
	}
	c := &Client{get: func(u string) ([]byte, error) {
		if p, ok := pages[u]; ok {
			return []byte(p), nil
		}
		return nil, &missing{u}
	}}
	m, err := c.Mod("AAAA00000000000A")
	if err != nil || m.Version != "2.0" || len(m.Deps) != 2 || m.Deps[1].GUID != "DDDD00000000000D" ||
		m.Games["1.9"] != "1.8.0.13" {
		t.Fatalf("mod: %v %+v", err, m)
	}
	h, err := c.ByAuthor("acemod")
	if err != nil || len(h) != 2 {
		t.Fatalf("by author: %v %+v", err, h)
	}
	if _, err := c.Mod("../x"); err == nil || !strings.Contains(err.Error(), "GUID") {
		t.Error("bad GUID accepted")
	}
}

type missing struct{ u string }

func (m *missing) Error() string { return "no page " + m.u }
