// Package cliparams parses the server command line that the engine writes to console.log:
//
//	ENGINE       : CLI Params: -server {C41618FD18E9D714}Missions/23_Campaign_Arland.conf -bindPort 2021 -logStats 10000
//
// The engine drops quotes, so values may contain spaces (for example "My Games" in -addonsDir). A token that starts
// with '-' followed by a letter begins a new parameter; every other token belongs to the current value.
package cliparams

import "strings"

// Prefix is the text that starts the command line entry (ENGINE channel).
const Prefix = "CLI Params:"

// Param is one start parameter. Value is empty for switches without a value.
type Param struct {
	Name  string // without the leading '-'
	Value string
}

// Params is the command line in the order it was given.
type Params []Param

// Parse reads the text of a "CLI Params:" entry. It accepts the text with or without the prefix.
func Parse(text string) Params {
	text = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), Prefix))
	var ps Params
	var value []string
	flush := func() {
		if len(ps) > 0 {
			ps[len(ps)-1].Value = strings.Join(value, " ")
		}
		value = value[:0]
	}
	for _, tok := range strings.Fields(text) {
		if isName(tok) {
			flush()
			ps = append(ps, Param{Name: tok[1:]})
			continue
		}
		value = append(value, tok)
	}
	flush()
	return ps
}

func isName(tok string) bool {
	if len(tok) < 2 || tok[0] != '-' {
		return false
	}
	c := tok[1]
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// Get returns the value of the first parameter with that name (case-insensitive, without '-') and whether it exists.
func (ps Params) Get(name string) (string, bool) {
	for _, p := range ps {
		if strings.EqualFold(p.Name, name) {
			return p.Value, true
		}
	}
	return "", false
}

// Redacted returns a copy with the values of secret parameters replaced by "***". A parameter counts as secret if
// its name contains "password", "passwd", "token", "secret" or "address", or ends in "ip" (case-insensitive), e.g.
// -adminPassword, -rconPassword, -publicAddress, -bindIP: passwords and the server's addresses stay out of reports
// that admins share.
func (ps Params) Redacted() Params {
	out := make(Params, len(ps))
	for i, p := range ps {
		if p.Value != "" && isSecret(p.Name) {
			p.Value = "***"
		}
		out[i] = p
	}
	return out
}

func isSecret(name string) bool {
	n := strings.ToLower(name)
	for _, s := range []string{"password", "passwd", "token", "secret", "address"} {
		if strings.Contains(n, s) {
			return true
		}
	}
	return strings.HasSuffix(n, "ip")
}

// Shareable returns Redacted with every path shortened to its last element ("…/addons"), so that user and folder
// names stay out of files meant to be shared (findings.json). A value counts as a path if it contains a slash or a
// backslash and no resource GUID ({...}).
func (ps Params) Shareable() Params {
	out := ps.Redacted()
	for i, p := range out {
		v := strings.TrimRight(p.Value, `/\`)
		if !strings.ContainsAny(v, `/\`) || strings.HasPrefix(v, "{") {
			continue
		}
		var parts []string
		for _, el := range strings.Split(v, ",") {
			el = strings.TrimRight(el, `/\`)
			if j := strings.LastIndexAny(el, `/\`); j >= 0 {
				el = "…/" + el[j+1:]
			}
			parts = append(parts, el)
		}
		out[i].Value = strings.Join(parts, ",")
	}
	return out
}

// String formats the parameters back into one command line.
func (ps Params) String() string {
	var b strings.Builder
	for i, p := range ps {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteByte('-')
		b.WriteString(p.Name)
		if p.Value != "" {
			b.WriteByte(' ')
			b.WriteString(p.Value)
		}
	}
	return b.String()
}
