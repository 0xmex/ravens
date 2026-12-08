package report

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/huginn"
)

// Each player's connection as Huginn's server side measured it every second (net and netwide lines, Huginn 0.11.10
// and later), plus the client's own way up from the opt-in client probe. Finer than -logStats (one snapshot per
// connection index every few seconds) and per player: the platform is known, the index is not reused. When these
// lines are there, the network findings come from them instead of from -logStats.

// Thresholds of the Huginn network findings.
const (
	netHgnWideMin     = 3   // netwide seconds (logged and suppressed) from which it is a finding
	netHgnLossyPct    = 10  // share of a player's seconds with 5 % loss or more from which the player is named
	netHgnSpikesPerH  = 30  // round trip spikes per hour from which a player is named
	netHgnUpLossPct   = 1.0 // mean loss on the way up (client probe) from which a player is named
	netHgnHitchWindow = 2 * time.Second
)

// netPlayer is one player's connection over the session.
type netPlayer struct {
	Alias, Plat string
	ID          int
	Seconds     int
	RttMean     float64
	RttMax      float64
	LossMean    float64 // % lost or late, server to player
	LossMax     float64
	Lossy       int // seconds with 5 % or more
	Spikes      int
	UpMinutes   int     // client probe minutes with connection values
	UpLoss      float64 // % lost or late, player to server, mean over those minutes
	UpLossMax   float64
	UpRttMean   float64
}

func (p netPlayer) lossyPct() float64 { return pct(p.Lossy, p.Seconds) }

func (p netPlayer) spikesPerHour() float64 {
	if p.Seconds == 0 {
		return 0
	}
	return float64(p.Spikes) * 3600 / float64(p.Seconds)
}

// netHuginn is the session's Huginn network data.
type netHuginn struct {
	Players   []netPlayer // most affected first
	Seconds   int
	Wide      []huginn.NetWide
	WideSup   int // netwide seconds Huginn counted but did not log
	WideHitch int // logged netwide seconds within netHgnHitchWindow of a Huginn hitch
}

func (n netHuginn) present() bool { return n.Seconds > 0 }

// summarizeNet folds the net lines per player; aliases continue the client probe's pseudonyms.
func summarizeNet(s *session, cl clientSummary) netHuginn {
	h := s.hgn
	var out netHuginn
	if len(h.Net) == 0 {
		return out
	}
	alias := map[int]string{}
	for _, r := range cl.Rows {
		alias[r.ID] = r.Alias
	}
	plat := map[int]string{}
	for _, p := range h.Players {
		plat[p.ID] = p.Plat
	}
	per := map[int]*netPlayer{}
	var order []int
	for _, m := range h.Net {
		out.WideSup += m.WideSup
		if m.Seconds <= 0 {
			continue
		}
		p := per[m.ID]
		if p == nil {
			if _, ok := alias[m.ID]; !ok {
				alias[m.ID] = huginnAlias(len(alias))
			}
			p = &netPlayer{Alias: alias[m.ID], Plat: plat[m.ID], ID: m.ID}
			if p.Plat == "" {
				p.Plat = "UNKNOWN"
			}
			per[m.ID] = p
			order = append(order, m.ID)
		}
		sec := float64(m.Seconds)
		p.RttMean += m.RttMs * sec
		p.LossMean += m.Loss * sec
		p.Seconds += m.Seconds
		p.RttMax = max(p.RttMax, m.RttMax)
		p.LossMax = max(p.LossMax, m.LossMax)
		p.Lossy += m.Lossy
		p.Spikes += m.Spikes
		out.Seconds += m.Seconds
	}
	for _, c := range h.Clients {
		p := per[c.ID]
		if p == nil || !c.HasNet {
			continue
		}
		p.UpMinutes++
		p.UpLoss += c.ULoss
		p.UpRttMean += c.RttMs
		p.UpLossMax = max(p.UpLossMax, c.ULossMx)
	}
	for _, id := range order {
		p := per[id]
		p.RttMean /= float64(p.Seconds)
		p.LossMean /= float64(p.Seconds)
		if p.UpMinutes > 0 {
			p.UpLoss /= float64(p.UpMinutes)
			p.UpRttMean /= float64(p.UpMinutes)
		}
		out.Players = append(out.Players, *p)
	}
	sort.SliceStable(out.Players, func(i, j int) bool {
		a, b := out.Players[i], out.Players[j]
		if a.lossyPct() != b.lossyPct() {
			return a.lossyPct() > b.lossyPct()
		}
		return a.spikesPerHour() > b.spikesPerHour()
	})
	out.Wide = h.NetWide
	for _, w := range out.Wide {
		for _, x := range h.Hitches {
			if !w.Time.IsZero() && !x.Time.IsZero() && absDur(w.Time.Sub(x.Time)) <= netHgnHitchWindow {
				out.WideHitch++
				break
			}
		}
	}
	return out
}

// huginnAlias is the pseudonym of the i-th player: the client probe's scheme, continued.
func huginnAlias(i int) string { return alias(i) }

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func netPlayerText(p netPlayer) string {
	name, _, _ := platInfo(p.Plat)
	t := fmt.Sprintf("%s (%s): loss %.1f%% (%.0f%% of %d s with 5%% or more, up to %.0f%%), round trip %.0f ms (up to %.0f), %d %s",
		p.Alias, name, p.LossMean, p.lossyPct(), p.Seconds, p.LossMax, p.RttMean, p.RttMax, p.Spikes, plural(p.Spikes, "spike", "spikes"))
	if p.UpMinutes > 0 {
		t += fmt.Sprintf("; on the way up %.1f%% (up to %.0f%%, its game reported %d %s)", p.UpLoss, p.UpLossMax, p.UpMinutes,
			plural(p.UpMinutes, "minute", "minutes"))
	}
	return t
}

func netWideText(w huginn.NetWide, multiDay bool) string {
	t := ""
	if !w.Time.IsZero() {
		t = stamp(w.Time, multiDay) + " "
	}
	return fmt.Sprintf("%s%d of %d players spiking, %d losing, up to %.0f ms and %.0f%%", t, w.Spiking, w.Players, w.Lossy, w.RttMax, w.LossMax)
}

// printNetHuginn prints the Huginn lines of the network block.
func (a *Analysis) printNetHuginn(p func(string, ...any), multiDay bool) {
	n := a.hn
	if !n.present() {
		return
	}
	var loss, lossy, rtt float64
	spikes := 0
	for _, x := range n.Players {
		w := float64(x.Seconds)
		loss += x.LossMean * w
		lossy += float64(x.Lossy)
		rtt += x.RttMean * w
		spikes += x.Spikes
	}
	total := float64(n.Seconds)
	p("    huginn     %d %s measured every second (%d player seconds): loss server to player %.1f%%, %.1f%% of the seconds with 5%% or more; round trip mean %.0f ms; %d %s",
		len(n.Players), plural(len(n.Players), "player", "players"), n.Seconds, loss/total, 100*lossy/total, rtt/total, spikes,
		plural(spikes, "spike", "spikes"))
	if len(n.Wide)+n.WideSup == 0 {
		p("    at once    no second in which most of 3 or more players spiked or lost packets together")
	} else {
		var at []string
		for _, w := range n.Wide[:min(5, len(n.Wide))] {
			at = append(at, netWideText(w, multiDay))
		}
		more := ""
		if n.WideSup > 0 {
			more = fmt.Sprintf(", %d more not logged", n.WideSup)
		}
		p("    at once    %d %s in which most players spiked or lost packets together (%d within 2 s of a server hitch%s): %s",
			len(n.Wide), plural(len(n.Wide), "second", "seconds"), n.WideHitch, more, strings.Join(at, "; "))
	}
	for i, x := range n.Players {
		if i >= netClientsShown {
			p("    ...        %d more players", len(n.Players)-i)
			break
		}
		p("    %-10s %s", map[bool]string{true: "players", false: ""}[i == 0], netPlayerText(x))
	}
}

// netHuginnFindings judges Huginn's network data.
func (a *Analysis) netHuginnFindings() []Finding {
	n := a.hn
	if !n.present() {
		return nil
	}
	var out []Finding
	if k := len(n.Wide) + n.WideSup; k >= netHgnWideMin {
		var ev []string
		for _, w := range n.Wide[:min(5, len(n.Wide))] {
			ev = append(ev, fmt.Sprintf("line %d: %s", w.LineNo, netWideText(w, false)))
		}
		text := fmt.Sprintf("%d seconds in which most players had a lag spike or lost packets at the same time (Huginn, every "+
			"second): a cause they share, the host's network or the route to it (a server frame hitch alone does not raise "+
			"the round trip)", k)
		if n.WideHitch > 0 {
			text += fmt.Sprintf("; %d of them within 2 s of a server hitch: the host as a whole may have been overloaded", n.WideHitch)
		}
		out = append(out, Finding{ID: "net_widespread", Severity: "warning", Text: text, Evidence: ev})
	}
	var named []string
	for _, x := range n.Players {
		if x.Seconds >= 300 && (x.lossyPct() >= netHgnLossyPct || x.spikesPerHour() >= netHgnSpikesPerH) {
			named = append(named, netPlayerText(x))
		}
	}
	if len(named) > 0 {
		out = append(out, Finding{ID: "net_players", Severity: "info", Evidence: named[:min(netClientsShown, len(named))],
			Text: fmt.Sprintf("%d %s lost packets or had lag spikes often (%d%% of the seconds or %d spikes an hour) while "+
				"the others rarely did together: the cause is on those connections, not the server", len(named),
				plural(len(named), "player", "players"), netHgnLossyPct, netHgnSpikesPerH)})
	}
	var up []string
	for _, x := range n.Players {
		if x.UpMinutes >= 5 && x.UpLoss >= netHgnUpLossPct {
			up = append(up, netPlayerText(x))
		}
	}
	if len(up) > 0 {
		out = append(out, Finding{ID: "net_upload_loss", Severity: "info", Evidence: up[:min(netClientsShown, len(up))],
			Text: fmt.Sprintf("%d %s lost %.0f%% or more of their packets on the way to the server (their game reports it, "+
				"opt-in): their connection's way up", len(up), plural(len(up), "player", "players"), netHgnUpLossPct)})
	}
	return out
}

type jsonNetHuginn struct {
	Players     []jsonNetPlayer `json:"players"`
	Seconds     int             `json:"player_seconds"`
	AtOnce      []jsonNetWide   `json:"at_once,omitempty"` // seconds in which most players spiked or lost packets
	AtOnceUnlog int             `json:"at_once_not_logged,omitempty"`
	AtOnceHitch int             `json:"at_once_near_server_hitch"`
}

type jsonNetPlayer struct {
	Player     string  `json:"player"` // pseudonym, as in clients
	Platform   string  `json:"platform"`
	Seconds    int     `json:"seconds"`
	LossPct    float64 `json:"loss_pct"` // server to player, lost or late
	LossMaxPct float64 `json:"loss_max_pct"`
	LossyPct   float64 `json:"lossy_seconds_pct"` // seconds with 5 % or more
	RttMs      float64 `json:"rtt_ms"`
	RttMaxMs   float64 `json:"rtt_max_ms"`
	Spikes     int     `json:"spikes"`
	UpLossPct  float64 `json:"up_loss_pct,omitempty"` // player to server, from the client probe
	UpLossMax  float64 `json:"up_loss_max_pct,omitempty"`
	UpMinutes  int     `json:"up_minutes,omitempty"`
}

type jsonNetWide struct {
	Time     string  `json:"time,omitempty"`
	Line     int     `json:"line"`
	Players  int     `json:"players"`
	Spiking  int     `json:"spiking"`
	Lossy    int     `json:"lossy"`
	RttMaxMs float64 `json:"rtt_max_ms"`
	LossMax  float64 `json:"loss_max_pct"`
}

func (a *Analysis) jsonNetHuginn() *jsonNetHuginn {
	n := a.hn
	if !n.present() {
		return nil
	}
	j := &jsonNetHuginn{Seconds: n.Seconds, AtOnceUnlog: n.WideSup, AtOnceHitch: n.WideHitch}
	for _, x := range n.Players[:min(20, len(n.Players))] {
		j.Players = append(j.Players, jsonNetPlayer{Player: x.Alias, Platform: x.Plat, Seconds: x.Seconds, LossPct: r1(x.LossMean),
			LossMaxPct: x.LossMax, LossyPct: r1(x.lossyPct()), RttMs: r1(x.RttMean), RttMaxMs: x.RttMax, Spikes: x.Spikes,
			UpLossPct: r1(x.UpLoss), UpLossMax: x.UpLossMax, UpMinutes: x.UpMinutes})
	}
	for _, w := range n.Wide[:min(10, len(n.Wide))] {
		t := ""
		if !w.Time.IsZero() {
			t = w.Time.Format("2006-01-02 15:04:05")
		}
		j.AtOnce = append(j.AtOnce, jsonNetWide{Time: t, Line: w.LineNo, Players: w.Players, Spiking: w.Spiking, Lossy: w.Lossy,
			RttMaxMs: w.RttMax, LossMax: w.LossMax})
	}
	return j
}
