package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/ravens-arma/ravens/muninn/internal/community"
	"github.com/ravens-arma/ravens/muninn/internal/initcost"
	"github.com/ravens-arma/ravens/muninn/internal/workshop"
)

const dataUsage = `usage: muninn data check <initcost.json | issue body>
       muninn data add -data <folder> -by <login> [-issue N] [-reply <file>] <initcost.json | issue body>
       muninn data index -data <folder>
       muninn data built-for -data <folder>
       muninn data withdraw -data <folder> -issue N [-mod <GUID>] -reason <text> [-reply <file>]
       muninn data watch -watchlist <file> -index <index.json> [-queue <requests.json> [-rules <rules.json>]]
                         [-game <version>] [-all] [-o <plan.json>]
       muninn data request -index <index.json> -queue <requests.json> [-rules <rules.json>] -by <login> -issue N
                           [-reply <file>] <issue body>
       muninn data body <initcost.json>

Community data (github.com/ravens-arma/ravens-data): check a measurement of muninn initcost -alone -limits, or file it
into the data folder. The input is initcost.json or an issue body that carries it. With -reply, the text for the
issue (what was filed, or what is wrong) is written to that file; add exits with status 3 when the measurement
cannot be filed. withdraw takes back every submission of an issue, or with -mod one mod's (maintainer only, via the /withdraw comment):
they stay in the history and count nothing. built-for fills in, from the Workshop, the game version each measured
mod version was published for (where missing). watch (for the measuring workflow) resolves a watchlist on the
Workshop and plans the mods whose current versions the data lacks, in groups for one runner each; body writes the
issue text for a measurement (summary and encoded data, as the form would carry it). With -queue, watch also plans
the requested mods due in this run (pinned to their versions) and marks them planned in the queue file. request
(for the request workflow) answers a measurement request: it queues the mod versions the data lacks, within the
rules, and writes the reply; it exits with status 3 when the request cannot be taken (the reply says why).
`

// errRejected: the measurement was checked and cannot be filed (exit status 3, the reply says why).
var errRejected = errors.New("the measurement cannot be filed")

func runData(args []string, w io.Writer) error {
	if len(args) == 0 {
		io.WriteString(w, dataUsage)
		return errors.New("give check, add, index, built-for, withdraw, watch, request or body")
	}
	fs := flag.NewFlagSet("data "+args[0], flag.ContinueOnError)
	fs.SetOutput(w)
	dir := fs.String("data", "", "the data folder of ravens-data (data/)")
	by := fs.String("by", "", "the submitter's GitHub login")
	issue := fs.Int("issue", 0, "the issue the measurement came with")
	reply := fs.String("reply", "", "write the reply for the issue (Markdown) to this file")
	reason := fs.String("reason", "", "withdraw: why the submissions are taken back")
	mod := fs.String("mod", "", "withdraw: only this mod's submissions (GUID), the issue's other mods stay")
	watchlist := fs.String("watchlist", "", "watch: the watchlist (JSON)")
	indexPath := fs.String("index", "", "watch: the data's index.json")
	game := fs.String("game", "", "watch: the game version to plan for (default: the newest in the index)")
	all := fs.Bool("all", false, "watch: plan every watched mod (a new game version)")
	out := fs.String("o", "", "watch: write the plan (JSON) to this file instead of standard output")
	queuePath := fs.String("queue", "", "watch, request: the request queue (ci/requests.json), rewritten")
	rulesPath := fs.String("rules", "", "watch, request: the request rules (ci/rules.json; defaults without)")
	fs.Usage = func() { io.WriteString(w, dataUsage); fs.PrintDefaults() }
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	writeReply := func(text string) error {
		if *reply == "" {
			_, err := io.WriteString(w, text)
			return err
		}
		return os.WriteFile(*reply, []byte(text), 0o644)
	}
	switch args[0] {
	case "index":
		if *dir == "" {
			return errors.New("give -data")
		}
		return community.Index(*dir)
	case "withdraw":
		if *dir == "" {
			return errors.New("give -data")
		}
		res, err := community.Withdraw(*dir, *issue, *mod, *reason, time.Now().UTC().Format("2006-01-02"))
		if err != nil {
			if werr := writeReply("Nothing was withdrawn: " + err.Error() + "\n"); werr != nil {
				return werr
			}
			return errRejected
		}
		return writeReply(community.WithdrawComment(res, strings.TrimSpace(*reason)))
	case "built-for":
		if *dir == "" {
			return errors.New("give -data")
		}
		c := workshop.New()
		n, err := community.BuiltFor(*dir, c.Mod, w)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "built-for: %d entries filled\n", n)
		return nil
	case "watch":
		if *watchlist == "" || *indexPath == "" {
			return errors.New("give -watchlist and -index")
		}
		return dataWatch(*watchlist, *indexPath, *game, *all, *out, *queuePath, *rulesPath, w)
	case "request":
		if *indexPath == "" || *queuePath == "" || *by == "" || *issue <= 0 || fs.NArg() != 1 {
			return errors.New("give -index, -queue, -by, -issue and the issue body")
		}
		return dataRequest(fs.Arg(0), *indexPath, *queuePath, *rulesPath, *by, *issue, writeReply)
	case "body":
		if fs.NArg() != 1 {
			return errors.New("give the initcost.json")
		}
		raw, err := os.ReadFile(fs.Arg(0))
		if err != nil {
			return err
		}
		var r initcost.Report
		if err := json.Unmarshal(raw, &r); err != nil {
			return fmt.Errorf("%s: %w", fs.Arg(0), err)
		}
		_, err = fmt.Fprintf(w, "### Measurement\n\n%s\n\n### Summary\n\n%s\n", community.Body(raw), community.Summary(&r))
		return err
	case "check", "add":
	default:
		fs.Usage()
		return fmt.Errorf("unknown data command %q", args[0])
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return errors.New("give one file")
	}
	b, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	r, err := community.Extract(string(b))
	if err != nil {
		if werr := writeReply(community.Problems([]string{err.Error()})); werr != nil {
			return werr
		}
		return errRejected
	}
	if bad := community.Check(r); len(bad) > 0 {
		if err := writeReply(community.Problems(bad)); err != nil {
			return err
		}
		return errRejected
	}
	if args[0] == "check" {
		fmt.Fprintf(w, "ok: %d mods, game %s\n", len(r.Mods), r.Game)
		return nil
	}
	if *dir == "" || *by == "" {
		return errors.New("add needs -data and -by")
	}
	res, err := community.Add(*dir, r, *issue, *by, time.Now().UTC().Format("2006-01-02"))
	if err != nil {
		return err
	}
	return writeReply(community.Comment(res))
}

func readIndexFile(path string) ([]community.IndexEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return community.ReadIndex(f)
}

// requestMods is the mod list of a request issue: the form's "Mods" section, or the whole body without one.
func requestMods(body string) string {
	i := strings.Index(body, "### Mods")
	if i < 0 {
		return body
	}
	body = body[i+len("### Mods"):]
	if j := strings.Index(body, "\n### "); j >= 0 {
		body = body[:j]
	}
	return body
}

// dataRequest answers a measurement request and rewrites the queue.
func dataRequest(bodyPath, indexPath, queuePath, rulesPath, by string, issue int, reply func(string) error) error {
	b, err := os.ReadFile(bodyPath)
	if err != nil {
		return err
	}
	idx, err := readIndexFile(indexPath)
	if err != nil {
		return err
	}
	rules := community.DefaultRules
	if rulesPath != "" {
		if rules, err = community.ReadRules(rulesPath); err != nil {
			return err
		}
	}
	q, err := community.ReadQueue(queuePath)
	if err != nil {
		return err
	}
	wanted, err := community.ParseWanted(requestMods(string(b)), rules.ModsPerRequest)
	if err != nil {
		if werr := reply("The request cannot be read: " + err.Error() + ".\n\nOne mod per line: `GUID` or `GUID version`.\n"); werr != nil {
			return werr
		}
		return errRejected
	}
	ws := workshop.New()
	answers, nq, err := community.Request(ws.Mod, q, community.RequestInput{Wanted: wanted, By: by, Issue: issue,
		Game: community.NewestGame(idx), Index: idx, Rules: rules, Now: time.Now()})
	if errors.Is(err, community.ErrWeekly) {
		if werr := reply(fmt.Sprintf("Not taken: %v. Try again later, or measure the mods yourself "+
			"(`muninn initcost -mods <GUID@version,...> -alone -limits`).\n", err)); werr != nil {
			return werr
		}
		return errRejected
	}
	if err != nil {
		return err
	}
	if err := community.WriteQueue(queuePath, nq); err != nil {
		return err
	}
	return reply(community.Reply(answers, rules))
}

// dataWatch writes the measuring plan for a watchlist, with the requests due in this run when queuePath is given.
func dataWatch(watchlist, indexPath, game string, all bool, out, queuePath, rulesPath string, w io.Writer) error {
	wl, err := community.ReadWatchlist(watchlist)
	if err != nil {
		return err
	}
	idx, err := readIndexFile(indexPath)
	if err != nil {
		return err
	}
	if game == "" {
		game = community.NewestGame(idx)
	}
	log := w
	if out == "" {
		log = os.Stderr
	}
	p := community.Watch(workshop.New(), wl, idx, game, all || game == "", log)
	if queuePath != "" {
		rules := community.DefaultRules
		if rulesPath != "" {
			if rules, err = community.ReadRules(rulesPath); err != nil {
				return err
			}
		}
		q, err := community.ReadQueue(queuePath)
		if err != nil {
			return err
		}
		due, nq := community.Due(q, rules, idx, game, time.Now())
		groups := community.RequestGroups(due)
		p.Groups = append(p.Groups, groups...)
		p.Due += len(due)
		fmt.Fprintf(log, "requests: %d queued, %d due in this run, %d groups\n", len(q.Queue), len(due), len(groups))
		if err := community.WriteQueue(queuePath, nq); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(p, "", " ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	fmt.Fprintf(log, "game %s: %d mods watched, %d due, %d groups, %d left out, %d errors\n", game, p.Watched, p.Due,
		len(p.Groups), len(p.LeftOut), len(p.Errors))
	for _, e := range p.Errors {
		fmt.Fprintln(log, "  error:", e)
	}
	if out == "" {
		_, err = w.Write(b)
		return err
	}
	return os.WriteFile(out, b, 0o644)
}
