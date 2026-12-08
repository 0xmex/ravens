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
       muninn data withdraw -data <folder> -issue N -reason <text> [-reply <file>]
       muninn data watch -watchlist <file> -index <index.json> [-game <version>] [-all] [-o <plan.json>]
       muninn data body <initcost.json>

Community data (github.com/ravens-arma/ravens-data): check a measurement of muninn initcost -alone -limits, or file it
into the data folder. The input is initcost.json or an issue body that carries it. With -reply, the text for the
issue (what was filed, or what is wrong) is written to that file; add exits with status 3 when the measurement
cannot be filed. withdraw takes back every submission of an issue (maintainer only, via the /withdraw comment):
they stay in the history and count nothing. built-for fills in, from the Workshop, the game version each measured
mod version was published for (where missing). watch (for the measuring workflow) resolves a watchlist on the
Workshop and plans the mods whose current versions the data lacks, in groups for one runner each; body writes the
issue text for a measurement (summary and encoded data, as the form would carry it).
`

// errRejected: the measurement was checked and cannot be filed (exit status 3, the reply says why).
var errRejected = errors.New("the measurement cannot be filed")

func runData(args []string, w io.Writer) error {
	if len(args) == 0 {
		io.WriteString(w, dataUsage)
		return errors.New("give check, add, index, built-for, withdraw, watch or body")
	}
	fs := flag.NewFlagSet("data "+args[0], flag.ContinueOnError)
	fs.SetOutput(w)
	dir := fs.String("data", "", "the data folder of ravens-data (data/)")
	by := fs.String("by", "", "the submitter's GitHub login")
	issue := fs.Int("issue", 0, "the issue the measurement came with")
	reply := fs.String("reply", "", "write the reply for the issue (Markdown) to this file")
	reason := fs.String("reason", "", "withdraw: why the submissions are taken back")
	watchlist := fs.String("watchlist", "", "watch: the watchlist (JSON)")
	indexPath := fs.String("index", "", "watch: the data's index.json")
	game := fs.String("game", "", "watch: the game version to plan for (default: the newest in the index)")
	all := fs.Bool("all", false, "watch: plan every watched mod (a new game version)")
	out := fs.String("o", "", "watch: write the plan (JSON) to this file instead of standard output")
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
		res, err := community.Withdraw(*dir, *issue, *reason, time.Now().UTC().Format("2006-01-02"))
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
		return dataWatch(*watchlist, *indexPath, *game, *all, *out, w)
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

// dataWatch writes the measuring plan for a watchlist.
func dataWatch(watchlist, indexPath, game string, all bool, out string, w io.Writer) error {
	wl, err := community.ReadWatchlist(watchlist)
	if err != nil {
		return err
	}
	f, err := os.Open(indexPath)
	if err != nil {
		return err
	}
	idx, err := community.ReadIndex(f)
	f.Close()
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
