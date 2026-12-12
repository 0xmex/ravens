package report

import "strings"

// advice is Muninn's first step for each finding: what to check or do next. It is a starting point drawn from what
// the finding can tell, not a verdict; an AI reading findings.json can weigh it against the rest (docs/AI.md). Short,
// in the admin's terms, and only what the data supports. Findings without an entry carry no advice.
var advice = map[string]string{
	// requirements (the log or the start parameters)
	"no_header":                 "Keep the first lines of console.log: they carry the date and the UTC offset.",
	"timestamps_none":           "Start the server with -logTime datetime, so every line has a date and time.",
	"timestamps_no_date":        "Start the server with -logTime datetime: without the date, sessions past midnight are cut.",
	"no_command_line":           "Keep the log's first lines (CLI Params): they show the start parameters Muninn checks.",
	"logstats_missing":          "Add -logStats 10000 to the start parameters: one line of server performance every 10 seconds.",
	"logstats_off":              "Add -logStats 10000 to the start parameters: one line of server performance every 10 seconds.",
	"logstats_no_lines":         "The server was started with -logStats but logged no stats line: check -logLevel and that the session ran long enough.",
	"logstats_invalid":          "Give -logStats in milliseconds, e.g. -logStats 10000.",
	"logstats_coarse":           "Set -logStats to 10000 (10 s) or less if the host panel allows it; Huginn gives the exact hitch seconds either way.",
	"stats_interval_coarse":     "Set -logStats to 10000 (10 s) or less if the host panel allows it; Huginn gives the exact hitch seconds either way.",
	"log_level_quiet":           "Leave -logLevel out of the start parameters: a quieter level hides the lines Muninn reads.",
	"log_level_hides_all":       "Leave -logLevel out of the start parameters: this level hides the lines Muninn reads.",
	"max_fps_above_recommended": "Set -maxFPS to 60 to 120, as Bohemia recommends: higher caps only use CPU. When you judge the server's performance, a drop from a high cap to 120 or more is no problem; the frame times and hitches tell what players feel.",
	"max_fps_missing":           "Add -maxFPS 60 (Bohemia recommends 60 to 120): without a cap the server takes all the CPU it gets.",
	"no_huginn":                 "Add Huginn (6B0B5C75E278A8F2) to the server's mods for exact hitch times and events and entities per mod.",
	"mods_unknown":              "Run muninn with -addons <the server's mod folder>, or pick the mod folder on the page, so messages are mapped to mods.",
	"too_short":                 "Compare sessions of at least 30 stats intervals (5 minutes with -logStats 10000), with players if possible.",
	"load_differs":              "Compare sessions with similar player and AI numbers, or read the change together with the load.",
	"fps_from_other_mod":        "Add -logStats 10000 for the engine's own figures; the other mod's FPS are estimates.",

	// server performance
	"client_log":                     "For the server's view open the server's console.log of the same time; the client log helps with the player's own script errors and mods.",
	"game_slowed":                    "Find what loaded the server in those minutes (the charts' background and the hitch lines: AI, spawns, a mod's work); a higher -maxFPS does not help there, the server was below its cap. Less AI, fewer entities or the mod behind the load do.",
	"player_impact":                  "Look at the charts: the background marks the minutes players were likely to notice, and the client FPS show whether they did. Start with the darkest stretch and what happened in it.",
	"hitch_share":                    "Look at the worst intervals and Huginn's hitch lines: what spawned, which mod's entities, and whether hitches follow a pattern (every N minutes, with player numbers).",
	"hitches_with_spawns":            "Look at what spawns in the hitch frames (the mods named): an AI or spawn mod with too many units at once, or spawns near players.",
	"entity_load":                    "Fewer dynamic entities help most: lower AI counts, despawn and garbage settings of the mission and of spawn mods.",
	"entity_growth":                  "Entities of this mod keep growing: check its cleanup or despawn settings, and whether the growth stops in a longer session.",
	"slow_startup":                   "Look at the longest start-up phases and at the init cost per mod (muninn initcost) to find the mods that take the time.",
	"startup_failed":                 "Read the first error in the report: a mod written for another game version, a missing dependency, or a script limit (see the script budget).",
	"startup_errors":                 "Errors at start-up usually come from a mod written for another game version or a missing dependency: update or remove the named mod.",
	"load_errors":                    "The first mod named in load order that ships the file is usually the cause: update it, or check that its dependencies are loaded.",
	"script_exceptions":              "Script exceptions break features of the named mods. Check first that the server runs the mod's newest version; then report it to the mod's author once, unless it was reported already. The template per mod is in FOR MOD AUTHORS (mod-reports.md, the page's Mod authors tab).",
	"log_flood":                      "A mod that floods the log costs disk and some frame time: check its debug or log settings, or report it.",
	"disconnect_timeouts_widespread": "Ask the host about the network at those times (the timeouts line up with lag all players shared); a server hitch alone does not raise the round trip.",
	"disconnect_timeouts_own":        "Nothing to change on the server: ask the named players about their connection (Wi-Fi, route); the timeouts follow lag on their line alone.",
	"disconnect_timeouts":            "Ask the players who dropped whether their game crashed (their client's console.log and crash report); the server saw no lag before.",
	"disconnects_by_server":          "Look up the codes next to the kick or ban in the server's admin tools or BattlEye log; the line number points to the context.",
	"script_limit_crash":             "The modset has used up the shared room for functions and generic types: leave out a script-heavy mod (the script budget on Muninn's page shows the heavy ones), or add a mod that frees room.",
	"init_budget_exceeded":           "The modset has used up the shared room for static initializers: leave out a mod with many statics (the script budget on Muninn's page shows them).",

	// other mods' reports
	"mod_over_budget":      "The mod measures itself against its own budget; each report is one slow frame. A few in a long session are negligible. If they are frequent (several an hour) or long (100 ms or more), report them to the mod's author with the line; check its documentation for settings before suggesting any.",
	"other_mod_alerts":     "Read the alerts together with Huginn's hitch lines: the alert names the time, the hitch line what happened.",
	"bvd_no_network_limit": "Set a network limit in the mod's server config, as its warning says.",

	// clients (Huginn's opt-in client probe)
	"client_lag":                 "The server is not the cause for these minutes: look at the clients' hardware, graphics settings and client-side mods.",
	"client_low_fps":             "Compare with the other clients first: one slow client is its own hardware or settings.",
	"server_lag_seen_by_clients": "Fix the server hitches first: the clients stutter because of them.",
	"pc_struggle":                "Look at what PC players run more (view distance, client-side mods).",
	"consoles_struggle":          "Consoles have less headroom: look at view distance, AI and object counts of the mission.",
	"all_clients_struggle":       "All platforms struggle: look at the mission's load (AI, objects, view distance) and at the server hitches.",
	"client_reports_refused":     "A client sent values out of range or too often: usually another Huginn version; ask the player to update.",

	// network
	"packet_loss_widespread": "Ask the host about the network at those times (uplink load, other traffic, DDoS filtering, routing); if the server also hitched then, check whether the host machine was overloaded.",
	"lag_spikes_widespread":  "Ask the host about the network at those times (uplink load, DDoS filtering, routing); if the server also hitched then, check whether the host machine was overloaded (other servers or processes on it).",
	"net_widespread":         "Ask the host about the network at those times (uplink load, DDoS filtering, routing); if the server also hitched then, check whether the host machine was overloaded (other servers or processes on it).",
	"net_players":            "Nothing to change on the server: those players' connections (Wi-Fi, other downloads, the route). Ask them, by platform and time, whether they noticed lag.",
	"net_upload_loss":        "Those players lose packets on their way up (their game reports it): Wi-Fi, a busy upload (streaming, cloud sync) or their provider; nothing on the server.",
	"packet_loss_clients":    "Nothing to change on the server: single players' connections (Wi-Fi, other downloads, the route). The log does not say which player a connection index is; ask the players who report lag.",
}

// printAdvice prints the findings with Muninn's first step for each, problems first: the summary at the top of
// report.txt. The sections below give the details.
func (a *Analysis) printAdvice(p func(string, ...any)) {
	fs := a.allFindings(newRedactor(a.msgs))
	p("")
	p("WHAT TO DO (each finding with a first step; details in the sections below)")
	shown := 0
	for _, sev := range []string{"problem", "warning", "info"} {
		for _, f := range fs {
			if f.Severity != sev {
				continue
			}
			shown++
			p("  %-8s %s", sev, wrapText(f.Text, 98, "           "))
			if f.Advice != "" {
				p("           -> %s", wrapText(f.Advice, 95, "              "))
			}
		}
	}
	if shown == 0 {
		p("  nothing found that needs a step")
	}
}

// wrapText breaks s into lines of at most width characters, the following lines starting with indent.
func wrapText(s string, width int, indent string) string {
	var b strings.Builder
	n := 0
	for i, w := range strings.Fields(s) {
		if i > 0 && n+1+len(w) > width {
			b.WriteString("\n" + indent)
			n = 0
		} else if i > 0 {
			b.WriteByte(' ')
			n++
		}
		b.WriteString(w)
		n += len(w)
	}
	return b.String()
}
