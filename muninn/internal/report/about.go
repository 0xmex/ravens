package report

import "fmt"

// jsonAbout is the first block of findings.json: what the file is and how to read it, for an AI that gets the file
// without any other context (Ben, 6 December 2026: other AIs made less of findings.json than Claude). It works
// offline; docs links point at the docs of this Muninn version for agents that can fetch them.
type jsonAbout struct {
	What   string            `json:"what"`
	Read   []string          `json:"how_to_read"`
	Terms  map[string]string `json:"terms"`
	Docs   []string          `json:"docs"`
	Prompt string            `json:"suggested_task"`
}

// docURL is a doc of this Muninn version, raw so that agents can fetch it.
func docURL(file string) string {
	return fmt.Sprintf("https://raw.githubusercontent.com/ravens-arma/ravens/v%s/docs/%s", Version, file)
}

func about(compare bool) jsonAbout {
	a := jsonAbout{
		What: "Findings of Muninn (Ravens) about an Arma Reforger dedicated server session, made from its console.log " +
			"to be read by an AI. Sources: the engine's -logStats lines (one sample per interval), Huginn's lines (a " +
			"server mod that measures every frame and logs hitches to the second; may be absent), the engine's " +
			"start-up and message lines, and other mods' log lines. No raw logs: player names, IDs, addresses and " +
			"passwords are removed, numbers in message texts are N.",
		Read: []string{
			"Start with findings (severity problem, then warning, then info); back every statement with its evidence (log line numbers or values) and mark guesses as guesses.",
			"Lists are cut to the lengths in limits; a missing entry is not proof of absence.",
			"mod \"unknown\" means the message could not be mapped to a mod, not that the game caused it; \"vanilla\" means a script path that no mod of the modset ships.",
			"A mod named near a hitch (huginn.mods_in_hitches, log_around) or in messages is a lead, not a verdict: suggest a test (start with and without it, then muninn compare).",
			"Memory (-logStats Mem) counts only what the engine tracks, several times less than the process uses: read the trend, not the value.",
			"Server FPS are the simulation rate, not what players see. Bohemia recommends -maxFPS 60 to 120; FPS above that are spare capacity, so a drop from a higher cap that stays at 120 or more is no problem. Players feel long frames: each long frame delays actions, vehicles and AI for everyone. Judge the server by frame_max_ms and hitches, not by the mean or median FPS.",
			"Weigh a finding by how often it happened over the session (duration_s): a few slow frames in many hours are negligible. Do not suggest settings a mod is not known to have.",
			"Say what the data cannot tell: without Huginn there are no exact hitch seconds; with mods_known false the messages were not mapped to mods; without -logStats there is no FPS timeline.",
		},
		Terms: map[string]string{
			"hitch":            "Huginn: a frame of 100 ms or more that is also at least 3 times the normal frame time (base_ms). -logStats only gives the worst frame per interval (frame_max_ms).",
			"frame_max_ms":     "worst frame of a -logStats interval; p50/p95/p99 over the session. 16.7 ms is 60 FPS.",
			"fps_median":       "server frames per second; max_fps is the -maxFPS cap: an idle server sits at it, so a lower median means load, not a problem by itself (120 FPS is 8.3 ms a frame).",
			"package":          "in modset: not_in_folder means the mod folder given to Muninn had no package for this mod; it says nothing about the server, which loaded the mod (it is in the log's addon list).",
			"ms_per_1000":      "extra average frame time per 1000 dynamic entities (linear fit over the session; r is its correlation).",
			"ai / ai_soldiers": "-logStats AI counts AI agents (groups, vehicles too); ai_soldiers and AI characters count soldiers.",
			"via":              "how a message was mapped to a mod: path (its script), stack (a deeper stack frame), addon ($Addon: prefix), resource (a resource the mod ships), tag ([Tag] at the line start matching a mod's script names; a guess by names), loading (the file the engine was loading, shipped by only that mod), referrer (the file is in no mod; a prefab or config of this mod, loaded right before, named it).",
			"mod_reports":      "per mod with exceptions or errors: a template for its author and a state: update_first (a newer Workshop version is out), check_first (the mod is inferred or the stack runs through other mods), report. Advise checking for earlier reports before reporting.",
			"load_errors":      "errors while the engine loaded a file, with the mods that ship that file in load order: one of them is usually written for another game version or misses a dependency.",
			"severity":         "problem: costs performance or breaks something now; warning: worth checking; info: context.",
		},
		Docs:   []string{docURL("AI.md"), docURL("ADMIN.md")},
		Prompt: "Explain where this server loses performance and which mods are most likely involved, rank the causes by evidence, and propose the next tests.",
	}
	if compare {
		a.What = "Muninn (Ravens) comparison of two or more Arma Reforger dedicated server sessions, made from their " +
			"console.log files to be read by an AI. The first session is the baseline; changes (modset, load, " +
			"performance) are against it. No raw logs; names, IDs, addresses and passwords are removed."
		a.Read = append([]string{"Compare like with like: sessions with different player counts, AI or durations differ for those reasons too; check the load before blaming a mod change."}, a.Read...)
		a.Prompt = "Explain what changed between the sessions and whether a mod change explains it, with the evidence, and propose the next test."
	}
	return a
}
